package ticktick

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionFromCommandAndBack(t *testing.T) {
	dir := t.TempDir()
	store := filepath.Join(dir, "store.json")
	if err := os.WriteFile(store, []byte(`{"cookies":{"t":"abc","_csrf_token":"x"},"saved_at":"2026-12-06T12:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("TICKTICK_AUTH_FILE", "")
	t.Setenv("TICKTICK_AUTH_CMD", "cat "+store)
	t.Setenv("TICKTICK_AUTH_SAVE_CMD", "cat > "+store+".new")
	c, err := New("", CredentialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !c.fromCmd || c.headers["Cookie"] == "" {
		t.Fatalf("session not taken from the command: %+v", c.headers)
	}
	c.persist(authFile{Cookies: map[string]string{"t": "new"}})
	b, err := os.ReadFile(store + ".new")
	if err != nil || len(b) == 0 {
		t.Fatalf("put command got nothing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".ticktick_auth.json")); err == nil {
		t.Fatal("a session file was written to HOME")
	}
	t.Setenv("TICKTICK_AUTH_CMD", "echo nope")
	if _, err := New("", CredentialOptions{}); err == nil {
		t.Fatal("bad command output must fail, not fall back to a file")
	}
}
