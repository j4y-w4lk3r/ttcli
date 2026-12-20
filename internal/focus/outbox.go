package focus

// outbox.go (20/12/2026, [65]): focus time must survive a network or Tailscale
// restart. A record TickTick did not take is kept in an outbox file and sent
// again on the next focus command, under the same record id.

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/sessionlog"
	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// Pending is one focus record that still has to reach TickTick.
type Pending struct {
	ID            string        `json:"id"`
	TaskID        string        `json:"taskId,omitempty"`
	TaskTitle     string        `json:"taskTitle,omitempty"`
	ProjectName   string        `json:"projectName,omitempty"`
	StartedAt     time.Time     `json:"startedAt"`
	Elapsed       time.Duration `json:"elapsedNs"`
	PauseDuration time.Duration `json:"pauseNs,omitempty"`
	QueuedAt      time.Time     `json:"queuedAt"`
	Attempts      int           `json:"attempts"`
	LastError     string        `json:"lastError,omitempty"`
}

func (p Pending) input() ticktick.LogPomodoroInput {
	return ticktick.LogPomodoroInput{
		ID:            p.ID,
		TaskID:        p.TaskID,
		TaskTitle:     p.TaskTitle,
		ProjectName:   p.ProjectName,
		StartedAt:     p.StartedAt,
		Elapsed:       p.Elapsed,
		PauseDuration: p.PauseDuration,
	}
}

var outboxMu sync.Mutex

// sendPomodoro is the one network call here (a test replaces it).
var sendPomodoro = func(c *ticktick.Client, in ticktick.LogPomodoroInput) (string, error) {
	return c.LogPomodoro(in)
}

// OutboxPath returns ~/.local/state/ttcli/focus-outbox.json (state, not cache:
// clearing the cache must not drop unsent focus time).
func OutboxPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "ttcli", "focus-outbox.json"), nil
}

// Outbox returns the records waiting to be sent.
func Outbox() ([]Pending, error) {
	outboxMu.Lock()
	defer outboxMu.Unlock()
	return readOutbox()
}

func readOutbox() ([]Pending, error) {
	path, err := OutboxPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var items []Pending
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func writeOutbox(items []Pending) error {
	path, err := OutboxPath()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newRecordID() string {
	b := make([]byte, 12)
	binary.BigEndian.PutUint32(b[:4], uint32(time.Now().Unix()))
	_, _ = rand.Read(b[4:])
	return hex.EncodeToString(b)
}

// Queue saves a record for a later send. cause is why it could not go now.
func Queue(in ticktick.LogPomodoroInput, cause error) (string, error) {
	outboxMu.Lock()
	defer outboxMu.Unlock()
	if in.ID == "" {
		in.ID = newRecordID()
	}
	items, err := readOutbox()
	if err != nil {
		// An unreadable outbox must not swallow the new record: keep the old file aside.
		if path, perr := OutboxPath(); perr == nil {
			_ = os.Rename(path, path+".broken-"+time.Now().Format("20060102-150405"))
		}
		items = nil
	}
	p := Pending{
		ID:            in.ID,
		TaskID:        in.TaskID,
		TaskTitle:     in.TaskTitle,
		ProjectName:   in.ProjectName,
		StartedAt:     in.StartedAt.UTC(),
		Elapsed:       in.Elapsed,
		PauseDuration: in.PauseDuration,
		QueuedAt:      time.Now().UTC(),
		Attempts:      1,
	}
	if cause != nil {
		p.LastError = cause.Error()
	}
	items = append(items, p)
	if err := writeOutbox(items); err != nil {
		return in.ID, err
	}
	sessionlog.Appendf("focus_queued", "task=%q elapsed=%s id=%s err=%q", in.TaskTitle, in.Elapsed, in.ID, p.LastError)
	return in.ID, nil
}

// Log sends a focus record to TickTick. When that fails (no network, no session,
// c == nil) the record goes to the outbox instead and queued is true; err is
// then the reason it was queued. Only when the outbox cannot be written either
// is the time at risk: queued is false and err is set.
func Log(c *ticktick.Client, in ticktick.LogPomodoroInput) (id string, queued bool, err error) {
	if in.ID == "" {
		in.ID = newRecordID()
	}
	var sendErr error
	if c == nil {
		sendErr = errNoClient
	} else {
		got, err := sendPomodoro(c, in)
		if err == nil {
			return got, false, nil
		}
		sendErr = err
	}
	if _, qerr := Queue(in, sendErr); qerr != nil {
		sessionlog.Appendf("focus_lost", "task=%q start=%s elapsed=%s err=%q outbox=%q",
			in.TaskTitle, in.StartedAt.Format(time.RFC3339), in.Elapsed, sendErr, qerr)
		return in.ID, false, qerr
	}
	return in.ID, true, sendErr
}

type outboxError string

func (e outboxError) Error() string { return string(e) }

const errNoClient = outboxError("no TickTick session")

// logOrQueue is Log for callers that only need "is the time safe": nil when the
// record was sent or queued.
func logOrQueue(c *ticktick.Client, in ticktick.LogPomodoroInput) error {
	_, queued, err := Log(c, in)
	if queued {
		return nil
	}
	return err
}

// FlushOutbox sends the waiting records. A record that fails stays, with its
// error; nothing is ever dropped without reaching TickTick.
func FlushOutbox(c *ticktick.Client) (sent, left int, err error) {
	outboxMu.Lock()
	defer outboxMu.Unlock()
	items, rerr := readOutbox()
	if rerr != nil {
		return 0, 0, rerr
	}
	if len(items) == 0 || c == nil {
		return 0, len(items), nil
	}
	var keep []Pending
	for i, p := range items {
		if _, serr := sendPomodoro(c, p.input()); serr != nil {
			p.Attempts++
			p.LastError = serr.Error()
			keep = append(keep, p)
			err = serr
			// Offline: the rest would fail the same way after the same timeouts.
			keep = append(keep, items[i+1:]...)
			break
		}
		sent++
		sessionlog.Appendf("focus_queue_sent", "task=%q elapsed=%s id=%s", p.TaskTitle, p.Elapsed, p.ID)
	}
	if werr := writeOutbox(keep); werr != nil {
		return sent, len(keep), werr
	}
	return sent, len(keep), err
}
