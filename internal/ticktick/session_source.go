package ticktick

// session_source.go (06/12/2026): take the session from a command instead of a
// file, e.g. from a secrets store such as OpenBao on a trusted host, so no machine but
// the store keeps a session file.
//
//	TICKTICK_AUTH_CMD       prints the session JSON on stdout
//	TICKTICK_AUTH_SAVE_CMD  gets a new session JSON on stdin (after login/refresh)
//
// or the same two in ~/.config/ttcli/session-cmd as lines "get CMD" and "put CMD".

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SessionCmdFile is where the get/put commands can be configured.
func SessionCmdFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "ttcli", "session-cmd")
}

// SessionCmds returns the get and put commands ("" when not configured).
func SessionCmds() (get, put string) {
	get, put = os.Getenv("TICKTICK_AUTH_CMD"), os.Getenv("TICKTICK_AUTH_SAVE_CMD")
	if get != "" {
		return get, put
	}
	b, err := os.ReadFile(SessionCmdFile())
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "get "):
			get = strings.TrimSpace(line[4:])
		case strings.HasPrefix(line, "put "):
			put = strings.TrimSpace(line[4:])
		}
	}
	return get, put
}

func sessionCmd(ctx context.Context, cmd string) *exec.Cmd {
	c := exec.CommandContext(ctx, "/bin/sh", "-c", cmd)
	c.Stderr = os.Stderr
	return c
}

func runSessionGet(cmd string) (authFile, error) {
	var a authFile
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := sessionCmd(ctx, cmd).Output()
	if err != nil {
		return a, fmt.Errorf("session command failed: %v", err)
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &a); err != nil || len(a.Cookies) == 0 {
		return authFile{}, fmt.Errorf("session command gave no usable session (run `ttcli login` to make one)")
	}
	return a, nil
}

func runSessionPut(cmd string, a authFile) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := sessionCmd(ctx, cmd)
	c.Stdin = bytes.NewReader(b)
	return c.Run()
}

// persist stores a fresh session where it came from: the put command or the file.
func (c *Client) persist(a authFile) {
	if c.fromCmd {
		if c.saveCmd == "" {
			fmt.Fprintln(os.Stderr, "ttcli: warning: new session kept in memory only (no put command)")
			return
		}
		if err := runSessionPut(c.saveCmd, a); err != nil {
			fmt.Fprintf(os.Stderr, "ttcli: warning: could not store the new session: %v\n", err)
		}
		return
	}
	if err := saveAuth(c.AuthPath, a); err != nil {
		// Non-fatal: we can still operate this session in-memory.
		fmt.Fprintf(os.Stderr, "ttcli: warning: could not save session to %s: %v\n", c.AuthPath, err)
	}
}
