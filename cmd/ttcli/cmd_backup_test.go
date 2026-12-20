package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func testBackup() *ticktick.AccountBackup {
	return &ticktick.AccountBackup{
		Lists: []ticktick.ProjectSnapshot{
			{Project: map[string]any{"id": "inbox1", "name": "Inbox"}, Tasks: []json.RawMessage{json.RawMessage(`{"id":"a","title":"one"}`)}},
			{Project: map[string]any{"id": "p2", "name": "claude ops / x"}, Tasks: nil},
		},
		Folders: json.RawMessage(`[]`),
		Focus:   json.RawMessage(`[{"id":"f1"},{"id":"f2"}]`),
		Habits:  json.RawMessage(`[{"id":"h1"}]`),
	}
}

func TestWriteBackupLayoutAndRestoreFormat(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 20, 3, 30, 0, 0, time.Local)
	dest, m, err := writeBackup(dir, now, testBackup())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dest) != "20-12-2026" {
		t.Fatalf("folder %q, want 20-12-2026", dest)
	}
	if m.Lists != 2 || m.Tasks != 1 || m.FocusRecords != 2 || m.Habits != 1 {
		t.Fatalf("manifest %+v", m)
	}
	for _, f := range []string{"manifest.json", "folders.json", "focus-records.json", "habits.json", "lists/Inbox-inbox1.json", "lists/claude_ops_x-p2.json"} {
		if _, err := os.Stat(filepath.Join(dest, f)); err != nil {
			t.Fatalf("missing %s: %v", f, err)
		}
	}
	// restore-list reads this format.
	raw, _ := os.ReadFile(filepath.Join(dest, "lists/Inbox-inbox1.json"))
	var sf snapshotFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		t.Fatal(err)
	}
	var tasks []map[string]any
	if err := json.Unmarshal(sf.Tasks, &tasks); err != nil || len(tasks) != 1 || sf.Project["name"] != "Inbox" {
		t.Fatalf("list file: %v %+v", err, sf)
	}
	// An empty list is "[]", not null.
	raw, _ = os.ReadFile(filepath.Join(dest, "lists/claude_ops_x-p2.json"))
	_ = json.Unmarshal(raw, &sf)
	if string(sf.Tasks) != "[]" {
		t.Fatalf("empty list tasks = %s", sf.Tasks)
	}
	// Same day again: replaced, no .part left.
	if _, _, err := writeBackup(dir, now, testBackup()); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("%d entries after a second run, want 1", len(entries))
	}
}

func TestWriteBackupRefusesAnEmptyAccount(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := writeBackup(dir, time.Now(), &ticktick.AccountBackup{}); err == nil {
		t.Fatal("no lists: want an error, not an empty backup")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("left %d entries behind", len(entries))
	}
}

func TestPruneBackupsKeepsNewestAndLeavesOtherFolders(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, manifest bool) {
		_ = os.MkdirAll(filepath.Join(dir, name), 0o700)
		if manifest {
			_ = os.WriteFile(filepath.Join(dir, name, "manifest.json"), []byte("{}"), 0o600)
		}
	}
	// 31-12-2025 sorts last by name but is the oldest by date.
	for _, d := range []string{"31-12-2025", "01-01-2026", "19-12-2026", "20-12-2026"} {
		mk(d, true)
	}
	mk("notes", true)       // not a date
	mk("02-01-2026", false) // a date, but not a backup of ours
	removed, err := pruneBackups(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 || removed[0] != "01-01-2026" || removed[1] != "31-12-2025" {
		t.Fatalf("removed %v", removed)
	}
	for _, keep := range []string{"19-12-2026", "20-12-2026", "notes", "02-01-2026"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Fatalf("%s should be kept: %v", keep, err)
		}
	}
}
