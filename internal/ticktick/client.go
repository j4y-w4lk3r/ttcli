// Package ticktick is a thin client for TickTick's private web API
// (api.ticktick.com), authenticated with a captured browser session
// (cookies + headers) rather than the official OAuth Open API.
//
// The session is persisted as JSON shaped like
//
//	{"cookies": {"k": "v", ...}, "headers": {"k": "v", ...}, "saved_at": "..."}
//
// Cookies are joined into a Cookie header, the _csrf_token cookie is echoed
// back as x-csrftoken, and any extra headers are merged over browser-like
// defaults. Credentials come from 1Password by default (see CredentialOptions);
// when present the client can mint a fresh session (ttcli login) and silently
// re-authenticate when the API answers 401 — which is what makes it usable
// headless.
package ticktick

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	// DefaultBaseURL is the private API host (NOT the OAuth Open API).
	DefaultBaseURL = "https://api.ticktick.com"
	webURL         = "https://ticktick.com"

	// xDevice mirrors the web client's device descriptor; signon rejects
	// requests without a plausible X-Device header.
	xDevice = `{"platform":"web","os":"macOS 10.15.7","device":"Chrome 138.0.0.0","name":"","version":8020,"id":"68983d411ca57e044a5fa842","channel":"website","campaign":"","websocket":""}`

	ticktickTimeLayout = "2006-01-02T15:04:05.000-0700"
)

type authFile struct {
	Cookies map[string]string `json:"cookies"`
	Headers map[string]string `json:"headers"`
	SavedAt string            `json:"saved_at"`
}

// Credentials are the TickTick login email + password used to mint or
// refresh a session.
type Credentials struct {
	Email    string
	Password string
}

// Valid reports whether both fields are present.
func (c Credentials) Valid() bool { return c.Email != "" && c.Password != "" }

// Client talks to the TickTick private API with a captured session.
type Client struct {
	BaseURL  string
	AuthPath string
	SavedAt  string

	creds    Credentials
	credOpts CredentialOptions
	http     *http.Client
	headers  map[string]string
	fromCmd  bool   // session came from TICKTICK_AUTH_CMD / session-cmd
	saveCmd  string // where a refreshed session goes then
}

func defaultHeaders() map[string]string {
	return map[string]string{
		"User-Agent":       "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36",
		"X-Requested-With": "XMLHttpRequest",
		"Accept":           "application/json, text/plain, */*",
		"Accept-Language":  "en-US,en;q=0.9",
		"Content-Type":     "application/json;charset=UTF-8",
		"Origin":           webURL,
		"Referer":          webURL + "/",
		"Sec-Fetch-Dest":   "empty",
		"Sec-Fetch-Mode":   "cors",
		"Sec-Fetch-Site":   "same-site",
	}
}

// ResolveAuthPath finds the session file, matching the Python client's
// search order: $TICKTICK_AUTH_FILE, then ~/.ticktick_auth.json, then
// ./ticktick_auth.json.
func ResolveAuthPath() string {
	if p := os.Getenv("TICKTICK_AUTH_FILE"); p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		h := filepath.Join(home, ".ticktick_auth.json")
		if _, err := os.Stat(h); err == nil {
			return h
		}
	}
	return "ticktick_auth.json"
}

// DefaultAuthSavePath is where a freshly minted session is written when no
// explicit path is given: $TICKTICK_AUTH_FILE, else ~/.ticktick_auth.json.
func DefaultAuthSavePath() string {
	if p := os.Getenv("TICKTICK_AUTH_FILE"); p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ticktick_auth.json")
	}
	return "ticktick_auth.json"
}

// New loads the session at authPath (or the resolved default if empty).
// If no session file exists but credentials can be resolved (1Password by
// default), it logs in and writes one.
func New(authPath string, credOpts CredentialOptions) (*Client, error) {
	explicit := authPath != ""
	if authPath == "" {
		authPath = ResolveAuthPath()
	}
	c := &Client{
		BaseURL:  DefaultBaseURL,
		AuthPath: authPath,
		credOpts: credOpts,
		http:     &http.Client{Timeout: 30 * time.Second},
		headers:  defaultHeaders(),
	}
	if get, put := SessionCmds(); get != "" && !explicit {
		c.fromCmd, c.saveCmd, c.AuthPath = true, put, "command ("+SessionCmdFile()+" or TICKTICK_AUTH_CMD)"
		a, err := runSessionGet(get)
		if err != nil {
			return nil, err
		}
		c.applyAuth(a)
		c.SavedAt = a.SavedAt
		if creds, err := credOpts.Resolve(); err == nil && creds.Valid() {
			c.creds = creds
		}
		return c, nil
	}
	if err := c.loadAuthFile(authPath); err != nil {
		creds, rerr := credOpts.Resolve()
		if rerr != nil {
			return nil, fmt.Errorf("%w\n  also: %v", err, rerr)
		}
		c.creds = creds
		if c.creds.Valid() {
			// No session on disk: mint one and persist it to the home
			// path (not the cwd fallback) unless the caller was explicit.
			if !explicit {
				c.AuthPath = DefaultAuthSavePath()
			}
			return c, c.refresh()
		}
		return nil, err
	}
	if creds, err := credOpts.Resolve(); err == nil && creds.Valid() {
		c.creds = creds
	}
	return c, nil
}

// Login mints a fresh session with credOpts, writes it to authPath (or the
// default save path if empty), and returns a ready client.
func Login(credOpts CredentialOptions, authPath string) (*Client, error) {
	creds, err := credOpts.Resolve()
	if err != nil {
		return nil, err
	}
	if !creds.Valid() {
		return nil, fmt.Errorf("missing credentials: run `op signin`, then ensure a TickTick Login item exists in 1Password (or pass --vault/--item)")
	}
	if authPath == "" {
		authPath = DefaultAuthSavePath()
	}
	c := &Client{
		BaseURL:  DefaultBaseURL,
		AuthPath: authPath,
		credOpts: credOpts,
		creds:    creds,
		http:     &http.Client{Timeout: 30 * time.Second},
		headers:  defaultHeaders(),
	}
	if get, put := SessionCmds(); get != "" && authPath == DefaultAuthSavePath() {
		if put == "" {
			return nil, fmt.Errorf("a session command is set but no put command: the new session would be lost")
		}
		c.fromCmd, c.saveCmd, c.AuthPath = true, put, "command ("+SessionCmdFile()+" or TICKTICK_AUTH_CMD)"
	}
	if err := c.refresh(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) loadAuthFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read auth file %s: %w\n  run `ttcli login` to create it (reads credentials from 1Password)", path, err)
	}
	var a authFile
	if err := json.Unmarshal(raw, &a); err != nil {
		return fmt.Errorf("parse auth file %s: %w", path, err)
	}
	c.applyAuth(a)
	c.SavedAt = a.SavedAt
	return nil
}

func (c *Client) applyAuth(a authFile) {
	h := defaultHeaders()
	if len(a.Cookies) > 0 {
		parts := make([]string, 0, len(a.Cookies))
		for k, v := range a.Cookies {
			parts = append(parts, k+"="+v)
		}
		sort.Strings(parts)
		h["Cookie"] = strings.Join(parts, "; ")
		if csrf := a.Cookies["_csrf_token"]; csrf != "" {
			h["x-csrftoken"] = csrf
		}
	}
	for k, v := range a.Headers {
		h[k] = v
	}
	c.headers = h
}

// refresh performs a fresh signon and persists the resulting session.
func (c *Client) refresh() error {
	if !c.creds.Valid() {
		creds, err := c.credOpts.Resolve()
		if err != nil {
			return err
		}
		c.creds = creds
	}
	cookies, err := doSignon(c.creds)
	if err != nil {
		return err
	}
	a := authFile{
		Cookies: cookies,
		Headers: map[string]string{"x-csrftoken": cookies["_csrf_token"]},
		SavedAt: time.Now().UTC().Format(time.RFC3339),
	}
	c.applyAuth(a)
	c.SavedAt = a.SavedAt
	c.persist(a)
	return nil
}

// doSignon warms a session against the web signin page, posts credentials
// to /api/v2/user/signon, and harvests the resulting cookies.
func doSignon(creds Credentials) (map[string]string, error) {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Timeout: 30 * time.Second, Jar: jar}

	// Warm-up GET to seed _csrf_token and friends.
	if req, err := http.NewRequest(http.MethodGet, webURL+"/signin", nil); err == nil {
		req.Header.Set("User-Agent", defaultHeaders()["User-Agent"])
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		if resp, err := hc.Do(req); err == nil {
			resp.Body.Close()
		}
	}

	body, _ := json.Marshal(map[string]any{
		"username": creds.Email,
		"password": creds.Password,
		"remember": true,
	})
	req, err := http.NewRequest(http.MethodPost, DefaultBaseURL+"/api/v2/user/signon?wc=true&remember=true", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultHeaders()["User-Agent"])
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-GB,en-US;q=0.9,en;q=0.8")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", webURL+"/")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("X-Device", xDevice)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("signon request: %w", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("login failed: HTTP %d: %s", resp.StatusCode, truncate(string(rb), 300))
	}

	cookies := map[string]string{}
	for _, u := range []string{webURL, DefaultBaseURL} {
		pu, _ := url.Parse(u)
		for _, ck := range jar.Cookies(pu) {
			cookies[ck.Name] = ck.Value
		}
	}
	if len(cookies) == 0 {
		return nil, fmt.Errorf("login returned 200 but no session cookies were set")
	}
	return cookies, nil
}

func saveAuth(path string, a authFile) error {
	if dir := filepath.Dir(path); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// ---- request helpers (with one-shot 401 auto-refresh) ----

func (c *Client) do(method, path string, body []byte) ([]byte, error) {
	rb, status, err := c.doWithRetry(method, path, body)
	if err != nil {
		return nil, err
	}
	if (status == http.StatusUnauthorized || status == http.StatusForbidden) && c.creds.Valid() {
		if rerr := c.refresh(); rerr != nil {
			return nil, fmt.Errorf("session expired and re-login failed: %w", rerr)
		}
		rb, status, err = c.doWithRetry(method, path, body)
		if err != nil {
			return nil, err
		}
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, fmt.Errorf("auth rejected (HTTP %d) — the session has expired; run `ttcli login` (1Password credentials are used for auto-refresh)", status)
	}
	if status >= 300 {
		return nil, fmt.Errorf("%s %s: HTTP %d: %s", method, path, status, truncate(string(rb), 300))
	}
	return rb, nil
}

func (c *Client) doWithRetry(method, path string, body []byte) ([]byte, int, error) {
	const maxAttempts = 3
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
		}
		rb, status, err := c.do1(method, path, body)
		if err == nil {
			return rb, status, nil
		}
		lastErr = err
		if !isRetryableNetErr(err) || attempt+1 >= maxAttempts {
			return nil, 0, err
		}
	}
	return nil, 0, lastErr
}

func isRetryableNetErr(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := err.Error()
	if strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "broken pipe") {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		if sys, ok := opErr.Err.(*syscall.Errno); ok {
			switch *sys {
			case syscall.ECONNRESET, syscall.ECONNREFUSED, syscall.EPIPE:
				return true
			}
		}
	}
	return false
}

func (c *Client) do1(method, path string, body []byte) ([]byte, int, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Device", xDevice)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	if os.Getenv("TTCLI_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "[ttcli] %s %s -> %d: %s\n", method, path, resp.StatusCode, truncate(string(rb), 600))
	}
	return rb, resp.StatusCode, nil
}

func (c *Client) getJSON(path string, out any) error {
	rb, err := c.do(http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(rb, out); err != nil {
			return fmt.Errorf("decode %s: %w", path, err)
		}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// GetRaw fetches an arbitrary API path and returns the raw JSON.
func (c *Client) GetRaw(path string) ([]byte, error) {
	return c.do(http.MethodGet, path, nil)
}

// ---- typed reads ----

// ListProjects returns all lists/projects.
func (c *Client) ListProjects() ([]Project, error) {
	var ps []Project
	if err := c.getJSON("/api/v2/projects", &ps); err != nil {
		return nil, err
	}
	return ps, nil
}

// AccountStatus is a quick health snapshot for `ttcli status`.
type AccountStatus struct {
	AuthPath     string
	SessionSaved string
}

// Status returns session metadata (call Ping separately to verify API).
func (c *Client) Status() *AccountStatus {
	return &AccountStatus{AuthPath: c.AuthPath, SessionSaved: c.SavedAt}
}

// OpenProjects returns non-closed TASK lists (excludes NOTE lists unless
// includeNotes is true).
func OpenProjects(ps []Project, includeNotes bool) []Project {
	out := ps[:0]
	for _, p := range ps {
		if p.Closed != nil && *p.Closed {
			continue
		}
		kind := p.Kind
		if kind == "" {
			kind = "TASK"
		}
		if !includeNotes && kind == "NOTE" {
			continue
		}
		out = append(out, p)
	}
	return out
}

// InboxID resolves the user's Inbox project id from the sync endpoint.
func (c *Client) InboxID() (string, error) {
	var data struct {
		InboxID string `json:"inboxId"`
	}
	if err := c.getJSON("/api/v3/batch/check/0", &data); err != nil {
		return "", err
	}
	if data.InboxID == "" {
		return "", fmt.Errorf("could not resolve inbox id from sync")
	}
	return data.InboxID, nil
}

// ResolveProject turns a project id or name into an id. Empty input
// resolves to the Inbox.
func (c *Client) ResolveProject(q string) (string, error) {
	if q == "" || strings.EqualFold(q, "inbox") {
		return c.InboxID()
	}
	if strings.HasPrefix(q, "inbox") || LooksLikeID(q) {
		return q, nil
	}
	ps, err := c.ListProjects()
	if err != nil {
		return "", err
	}
	for _, p := range ps {
		if strings.EqualFold(p.Name, q) {
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("no project named %q (try `ttcli ls`)", q)
}

// ProjectTasks returns all tasks in a project, including trashed ones (deleted != 0).
func (c *Client) ProjectTasks(projectID string) ([]Task, error) {
	raw, err := c.GetRaw("/api/v2/project/" + projectID + "/tasks")
	if err != nil {
		return nil, err
	}
	return parseTasks(raw), nil
}

func parseTasks(raw []byte) []Task {
	var arr []Task
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		return arr
	}
	var obj struct {
		Tasks        []Task `json:"tasks"`
		SyncTaskBean struct {
			Update []Task `json:"update"`
		} `json:"syncTaskBean"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		if len(obj.Tasks) > 0 {
			return obj.Tasks
		}
		if len(obj.SyncTaskBean.Update) > 0 {
			return obj.SyncTaskBean.Update
		}
	}
	return nil
}

// ---- typed writes ----

// AddTask creates a task in projectID (Inbox if empty) and returns its id.
func (c *Client) AddTask(title, projectID string, priority int, content string) (string, error) {
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC().Format(ticktickTimeLayout)
	id := generateID()
	item := map[string]any{
		"id":           id,
		"projectId":    pid,
		"title":        title,
		"content":      content,
		"priority":     priority,
		"status":       0,
		"progress":     0,
		"tags":         []string{},
		"items":        []any{},
		"exDate":       []any{},
		"sortOrder":    -time.Now().UnixMicro(),
		"isAllDay":     nil,
		"isFloating":   false,
		"timeZone":     localTZ(),
		"createdTime":  now,
		"modifiedTime": now,
	}
	payload := map[string]any{
		"add": []any{item}, "update": []any{}, "delete": []any{},
		"addAttachments": []any{}, "updateAttachments": []any{}, "deleteAttachments": []any{},
	}
	b, _ := json.Marshal(payload)
	rb, err := c.do(http.MethodPost, "/api/v2/batch/task", b)
	if err != nil {
		return "", err
	}
	return canonicalID(rb, id)
}

// canonicalID parses a batch response ({"id2etag":{...},"id2error":{...}})
// and returns the server's id for the (single) item, failing if the item
// reported an error. TickTick assigns its own ObjectId when the client id
// isn't a valid 24-hex ObjectId, so the response is the source of truth.
func canonicalID(rb []byte, fallback string) (string, error) {
	var resp struct {
		ID2Etag  map[string]string `json:"id2etag"`
		ID2Error map[string]any    `json:"id2error"`
	}
	if err := json.Unmarshal(rb, &resp); err != nil {
		return fallback, nil
	}
	if len(resp.ID2Error) > 0 {
		return "", fmt.Errorf("server rejected task: %v", resp.ID2Error)
	}
	for id := range resp.ID2Etag {
		return id, nil
	}
	return fallback, nil
}

// DeleteTask permanently removes a task.
func (c *Client) DeleteTask(projectID, taskID string) error {
	return c.DeleteTasks(projectID, []string{taskID})
}

// TaskSnapshot returns the full private-API task object for archival.
// Trashed tasks are absent from the project task list; the single-task read
// still returns them, including deleted:1.
func (c *Client) TaskSnapshot(projectID, taskID string) (json.RawMessage, error) {
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return nil, err
	}
	task, err := c.findProjectTask(pid, taskID)
	if err == nil {
		raw, merr := json.Marshal(task)
		if merr != nil {
			return nil, fmt.Errorf("encode task snapshot: %w", merr)
		}
		return raw, nil
	}
	raw, gerr := c.GetRaw("/api/v2/task/" + url.PathEscape(taskID) + "?projectId=" + url.QueryEscape(pid))
	if gerr != nil {
		return nil, err
	}
	var parsed map[string]any
	if json.Unmarshal(raw, &parsed) != nil {
		return nil, err
	}
	if id, _ := parsed["id"].(string); id != taskID {
		return nil, err
	}
	return raw, nil
}

// PurgeTrashTasks permanently deletes tasks that are already in Trash.
// TickTick's web client sends DELETE /api/v2/task?deleteforever=true with
// [{taskId, projectId}]. The batch delete array only moves a live task into
// Trash, and DELETE /trash/cleanUp empties the entire Trash.
func (c *Client) PurgeTrashTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	items := make([]map[string]string, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		items = append(items, map[string]string{"taskId": taskID, "projectId": pid})
	}
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	if _, err := c.do(http.MethodDelete, "/api/v2/task?deleteforever=true", b); err != nil {
		return err
	}
	trashed, err := c.AccountTrashTasks()
	if err != nil {
		return err
	}
	present := make(map[string]struct{}, len(trashed))
	for _, task := range trashed {
		if task.ID != "" {
			present[task.ID] = struct{}{}
		}
	}
	var still []string
	for _, taskID := range taskIDs {
		if _, ok := present[taskID]; ok {
			still = append(still, taskID)
		}
	}
	if len(still) > 0 {
		return fmt.Errorf("permanent delete did not apply to task %s", strings.Join(still, ", "))
	}
	return nil
}

// TrashTasks moves tasks to Trash.
// A batch update that sets deleted to 1 returns a new etag and leaves the task
// live. TickTick moves a task to Trash when the batch lists it under delete.
// That response's id2etag is empty even when the task does land in Trash.
func (c *Client) TrashTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	if err := c.DeleteTasks(pid, taskIDs); err != nil {
		return err
	}
	byID, err := c.projectTaskMap(pid)
	if err != nil {
		return err
	}
	var still []string
	for _, taskID := range taskIDs {
		task, ok := byID[taskID]
		if !ok || deletedNum(task["deleted"]) != 0 {
			continue
		}
		still = append(still, taskID)
	}
	if len(still) > 0 {
		return fmt.Errorf("trash did not apply to task %s", strings.Join(still, ", "))
	}
	return nil
}

func deletedNum(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}

// RestoreTasks puts trashed tasks back in their list.
// TickTick's web client uses POST /api/v2/trash/restore. A batch update that
// only sets deleted to 0 can return HTTP 200 and leave the task in Trash.
func (c *Client) RestoreTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	items := make([]map[string]string, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		items = append(items, map[string]string{
			"fromProjectId": pid,
			"taskId":        taskID,
			"toProjectId":   pid,
		})
	}
	b, err := json.Marshal(items)
	if err != nil {
		return err
	}
	raw, err := c.do(http.MethodPost, "/api/v2/trash/restore", b)
	if err != nil {
		return err
	}
	var resp struct {
		ID2Etag  map[string]any `json:"id2etag"`
		ID2Error map[string]any `json:"id2error"`
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &resp); err != nil {
			return fmt.Errorf("decode trash restore: %w", err)
		}
	}
	if len(resp.ID2Error) > 0 {
		return fmt.Errorf("restore failed: %v", resp.ID2Error)
	}
	var missing []string
	for _, taskID := range taskIDs {
		if _, ok := resp.ID2Etag[taskID]; !ok {
			missing = append(missing, taskID)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("restore did not apply to task %s", strings.Join(missing, ", "))
	}
	return nil
}

// DeleteTasks permanently removes tasks from one project in one batch.
func (c *Client) DeleteTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	deletes := make([]any, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		deletes = append(deletes, map[string]string{"taskId": taskID, "projectId": pid})
	}
	payload := map[string]any{
		"add": []any{}, "update": []any{},
		"delete":         deletes,
		"addAttachments": []any{}, "updateAttachments": []any{}, "deleteAttachments": []any{},
	}
	b, _ := json.Marshal(payload)
	_, err = c.do(http.MethodPost, "/api/v2/batch/task", b)
	return err
}

// RecreateTaskSnapshot creates a new live task from an archived raw snapshot.
func (c *Client) RecreateTaskSnapshot(raw json.RawMessage, fallbackProjectID string) (string, error) {
	var task map[string]any
	if err := json.Unmarshal(raw, &task); err != nil {
		return "", fmt.Errorf("decode archived task: %w", err)
	}
	projectID, _ := task["projectId"].(string)
	if projectID == "" {
		projectID = fallbackProjectID
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return "", err
	}
	id := generateID()
	now := time.Now().UTC().Format(ticktickTimeLayout)
	task["id"] = id
	task["projectId"] = pid
	task["status"] = 0
	task["progress"] = 0
	task["deleted"] = 0
	task["createdTime"] = now
	task["modifiedTime"] = now
	task["sortOrder"] = -time.Now().UnixMicro()
	delete(task, "etag")
	delete(task, "completedTime")
	delete(task, "completedUserId")
	delete(task, "repeatTaskId")
	delete(task, "repeatFirstDate")
	delete(task, "exDate")
	delete(task, "parentId")
	delete(task, "childIds")
	if items, ok := task["items"].([]any); ok {
		for _, value := range items {
			if item, ok := value.(map[string]any); ok {
				item["id"] = generateID()
			}
		}
	}
	payload := map[string]any{
		"add": []any{task}, "update": []any{}, "delete": []any{},
		"addAttachments": []any{}, "updateAttachments": []any{}, "deleteAttachments": []any{},
	}
	body, _ := json.Marshal(payload)
	response, err := c.do(http.MethodPost, "/api/v2/batch/task", body)
	if err != nil {
		return "", err
	}
	return canonicalID(response, id)
}

// CompleteTask marks a task done by patching its raw JSON status to 2 and
// sending it back in the update batch (preserving all other fields).
func (c *Client) CompleteTask(projectID, taskID string) error {
	return c.CompleteTasks(projectID, []string{taskID})
}

// CompleteTaskOccurrence completes the current occurrence of a recurring
// task. TickTick advances the series server-side; the raw task map is patched
// so undocumented recurrence fields are preserved.
func (c *Client) CompleteTaskOccurrence(projectID, taskID string) error {
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	target, err := c.findProjectTask(pid, taskID)
	if err != nil {
		return err
	}
	repeatFlag, _ := target["repeatFlag"].(string)
	if strings.TrimSpace(repeatFlag) == "" {
		return fmt.Errorf("task %s is not recurring", taskID)
	}
	target["status"] = 2
	target["completedTime"] = time.Now().UTC().Format(ticktickTimeLayout)
	return c.patchTask(pid, target)
}

// CompleteTasks marks tasks done with one project fetch and one update batch.
func (c *Client) CompleteTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	targets, err := c.findProjectTasks(pid, taskIDs)
	if err != nil {
		return err
	}
	completedAt := time.Now().UTC().Format(ticktickTimeLayout)
	for _, target := range targets {
		target["status"] = 2
		target["completedTime"] = completedAt
	}
	return c.patchTasks(targets)
}

// AbandonTasks marks tasks won't-do (TickTick status -1, Abandoned).
func (c *Client) AbandonTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	abandonedAt := time.Now().UTC().Format(ticktickTimeLayout)
	targets := make([]map[string]any, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		target, err := c.findTaskRawByID(taskID, pid)
		if err != nil {
			return err
		}
		target["status"] = -1
		target["completedTime"] = abandonedAt
		targets = append(targets, target)
	}
	return c.patchTasks(targets)
}

// ReopenAbandonedTasks marks won't-do tasks open again. The project task list
// omits some abandoned tasks, so this looks them up by id.
func (c *Client) ReopenAbandonedTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	targets := make([]map[string]any, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		target, err := c.findTaskRawByID(taskID, pid)
		if err != nil {
			return err
		}
		target["status"] = 0
		target["completedTime"] = ""
		targets = append(targets, target)
	}
	return c.patchTasks(targets)
}

// ReopenTask marks a completed task as open again.
func (c *Client) ReopenTask(projectID, taskID string) error {
	return c.ReopenTasks(projectID, []string{taskID})
}

// ReopenTasks marks completed tasks open with one project fetch and one batch.
func (c *Client) ReopenTasks(projectID string, taskIDs []string) error {
	if len(taskIDs) == 0 {
		return nil
	}
	pid, err := c.ResolveProject(projectID)
	if err != nil {
		return err
	}
	targets, err := c.findProjectTasks(pid, taskIDs)
	if err != nil {
		return err
	}
	for _, target := range targets {
		target["status"] = 0
		target["completedTime"] = ""
	}
	return c.patchTasks(targets)
}

func (c *Client) findProjectTask(projectID, taskID string) (map[string]any, error) {
	targets, err := c.findProjectTasks(projectID, []string{taskID})
	if err != nil {
		return nil, err
	}
	return targets[0], nil
}

func (c *Client) findProjectTasks(projectID string, taskIDs []string) ([]map[string]any, error) {
	byID, err := c.projectTaskMap(projectID)
	if err != nil {
		return nil, err
	}
	targets := make([]map[string]any, 0, len(taskIDs))
	for _, taskID := range taskIDs {
		target, ok := byID[taskID]
		if !ok {
			return nil, fmt.Errorf("task %s not found in project %s", taskID, projectID)
		}
		targets = append(targets, target)
	}
	return targets, nil
}

func (c *Client) projectTaskMap(projectID string) (map[string]map[string]any, error) {
	raw, err := c.GetRaw("/api/v2/project/" + projectID + "/tasks")
	if err != nil {
		return nil, err
	}
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil {
		var obj struct {
			Tasks []map[string]any `json:"tasks"`
		}
		if err2 := json.Unmarshal(raw, &obj); err2 != nil {
			return nil, fmt.Errorf("decode tasks: %w", err)
		}
		arr = obj.Tasks
	}
	byID := make(map[string]map[string]any, len(arr))
	for _, task := range arr {
		if id, _ := task["id"].(string); id != "" {
			byID[id] = task
		}
	}
	return byID, nil
}

func (c *Client) patchTask(projectID string, target map[string]any) error {
	return c.patchTasks([]map[string]any{target})
}

func (c *Client) patchTasks(targets []map[string]any) error {
	updates := make([]any, len(targets))
	for i, target := range targets {
		updates[i] = target
	}
	payload := map[string]any{
		"add": []any{}, "update": updates, "delete": []any{},
		"addAttachments": []any{}, "updateAttachments": []any{}, "deleteAttachments": []any{},
	}
	b, _ := json.Marshal(payload)
	_, err := c.do(http.MethodPost, "/api/v2/batch/task", b)
	return err
}

// FocusStats summarises pomodoro/focus records for a local calendar day.
type FocusStats struct {
	Date          string
	PomoCount     int // all logged focus records today
	FullPomoCount int // standard-length sessions (excludes unclaimed / short slices)
	TotalSeconds  int64
	Records       []FocusRecord
}

// FocusRecord is one pomodoro/focus session.
type FocusRecord struct {
	ID        string `json:"id"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Status    int    `json:"status"`
	Note      string `json:"note"`
	Tasks     []struct {
		TaskID      string `json:"taskId"`
		Title       string `json:"title"`
		ProjectName string `json:"projectName"`
		StartTime   string `json:"startTime"`
		EndTime     string `json:"endTime"`
	} `json:"tasks"`
}

func (r *FocusRecord) TaskTitle() string {
	return r.taskTitle()
}

func (r *FocusRecord) SetTaskTitle(title string) {
	r.setTaskTitle(title)
}

func (r *FocusRecord) taskTitle() string {
	if len(r.Tasks) > 0 && r.Tasks[0].Title != "" {
		return r.Tasks[0].Title
	}
	return ""
}

// TaskID returns the linked TickTick task id when present.
func (r *FocusRecord) TaskID() string {
	if len(r.Tasks) > 0 {
		return r.Tasks[0].TaskID
	}
	return ""
}

func (r *FocusRecord) setTaskTitle(title string) {
	if len(r.Tasks) == 0 {
		r.Tasks = append(r.Tasks, struct {
			TaskID      string `json:"taskId"`
			Title       string `json:"title"`
			ProjectName string `json:"projectName"`
			StartTime   string `json:"startTime"`
			EndTime     string `json:"endTime"`
		}{Title: title, StartTime: r.StartTime, EndTime: r.EndTime})
		return
	}
	r.Tasks[0].Title = title
}

// DeletePomodoro removes a logged pomodoro/focus record by id.
func (c *Client) DeletePomodoro(id string) error {
	if id == "" {
		return fmt.Errorf("pomodoro id required")
	}
	// POST /api/v2/batch/pomodoro {"delete":[id]} returns 200 but does not remove
	// the record; the web client uses DELETE /api/v2/pomodoro/{id}.
	_, err := c.do(http.MethodDelete, "/api/v2/pomodoro/"+id, nil)
	return err
}

// UpdatePomodoro saves changes to an existing pomodoro record.
func (c *Client) UpdatePomodoro(record FocusRecord) error {
	if record.ID == "" {
		return fmt.Errorf("pomodoro id required")
	}
	payload := map[string]any{"update": []any{record}}
	b, _ := json.Marshal(payload)
	_, err := c.do(http.MethodPost, "/api/v2/batch/pomodoro", b)
	return err
}

// UpdatePomodoroTitle changes the linked task title on a focus record.
func (c *Client) UpdatePomodoroTitle(record FocusRecord, newTitle string) error {
	record.SetTaskTitle(newTitle)
	return c.UpdatePomodoro(record)
}

// FocusForRange fetches pomodoro records between start and end (UTC, inclusive).
func (c *Client) FocusForRange(start, end time.Time) ([]FocusRecord, error) {
	start = start.UTC()
	end = end.UTC()
	path := fmt.Sprintf("/api/v2/pomodoros?from=%d&to=%d", start.UnixMilli(), end.UnixMilli())
	var recs []FocusRecord
	if err := c.getJSON(path, &recs); err != nil {
		return nil, err
	}
	sort.Slice(recs, func(i, j int) bool {
		return recs[i].StartTime < recs[j].StartTime
	})
	return recs, nil
}

// FocusForDay fetches pomodoro records for the given local calendar day.
// A zero day means today.
func (c *Client) FocusForDay(day time.Time) (*FocusStats, error) {
	day = localDateOnly(day)
	start, end := LocalDayBounds(day)
	recs, err := c.FocusForRange(start, end)
	if err != nil {
		return nil, err
	}
	recs = FocusRecordsOnDay(recs, day)
	stats := &FocusStats{Date: day.Format("2006-01-02"), Records: recs}
	for _, r := range recs {
		stats.PomoCount++
		if IsFullPomoRecord(r) {
			stats.FullPomoCount++
		}
		st, e1 := time.Parse(ticktickTimeLayout, r.StartTime)
		et, e2 := time.Parse(ticktickTimeLayout, r.EndTime)
		if e1 == nil && e2 == nil && et.After(st) {
			stats.TotalSeconds += int64(et.Sub(st).Seconds())
		}
	}
	return stats, nil
}

// ---- helpers ----

// generateID returns a MongoDB-style 24-hex ObjectId (4-byte timestamp +
// 8 random bytes), which is the id shape TickTick's batch API expects.
func generateID() string {
	b := make([]byte, 12)
	binary.BigEndian.PutUint32(b[:4], uint32(time.Now().Unix()))
	_, _ = rand.Read(b[4:])
	return hex.EncodeToString(b)
}

func localTZ() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	return "Europe/Warsaw"
}

// LooksLikeID reports whether s looks like a TickTick object id.
func LooksLikeID(s string) bool {
	return looksLikeID(s)
}

func looksLikeID(s string) bool {
	if len(s) < 16 {
		return false
	}
	for _, r := range s {
		ok := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return false
		}
	}
	return true
}

// ParseAPITime parses TickTick private API date-time strings.
func ParseAPITime(s string) (time.Time, error) {
	return time.Parse(ticktickTimeLayout, s)
}
