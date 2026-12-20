package main

// ttcli backup DIR [--keep N] (20/12/2026, [77]): the whole account in one dated
// folder, for a nightly timer. Each list file has the snapshot format, so
// `ttcli restore-list FILE` takes it.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
	"github.com/j4y-w4lk3r/ttcli/internal/version"
)

const backupDayLayout = "02-01-2006"

type backupManifest struct {
	Made         string         `json:"made"`
	Version      string         `json:"ttcli"`
	Lists        int            `json:"lists"`
	Tasks        int            `json:"tasks"`
	FocusRecords int            `json:"focusRecords"`
	Habits       int            `json:"habits"`
	PerList      map[string]int `json:"tasksPerList"`
}

func cmdBackup(args []string) error {
	dir, keep, quiet := "", 0, false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--keep":
			if i+1 >= len(args) {
				return fmt.Errorf("--keep needs a number of backups")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return fmt.Errorf("--keep needs a number >= 1, got %q", args[i])
			}
			keep = n
		case a == "-q" || a == "--quiet":
			quiet = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s (usage: ttcli backup DIR [--keep N] [--quiet])", a)
		case dir == "":
			dir = a
		default:
			return fmt.Errorf("one folder only (usage: ttcli backup DIR [--keep N] [--quiet])")
		}
	}
	if dir == "" {
		return fmt.Errorf("usage: ttcli backup DIR [--keep N] [--quiet]")
	}
	c, err := client()
	if err != nil {
		return err
	}
	now := time.Now()
	b, err := c.BackupAccount(func(name string) {
		if !quiet {
			fmt.Fprintf(os.Stderr, "  %s\n", name)
		}
	})
	if err != nil {
		return fmt.Errorf("backup not written: %w", err)
	}
	dest, m, err := writeBackup(dir, now, b)
	if err != nil {
		return err
	}
	fmt.Printf("✓ %s: %d lists, %d tasks, %d focus records, %d habits\n", dest, m.Lists, m.Tasks, m.FocusRecords, m.Habits)
	if keep > 0 {
		removed, err := pruneBackups(dir, keep)
		if err != nil {
			return err
		}
		for _, r := range removed {
			fmt.Printf("  removed old backup %s\n", r)
		}
	}
	return nil
}

// writeBackup writes DIR/dd-mm-yyyy (a second run the same day replaces it).
// It is built next to its final name and renamed, so a half-written backup
// never has a dated name.
func writeBackup(dir string, now time.Time, b *ticktick.AccountBackup) (string, backupManifest, error) {
	m := backupManifest{Made: now.Format("02/01/2006 15:04"), Version: version.Version, PerList: map[string]int{}}
	if len(b.Lists) == 0 {
		return "", m, fmt.Errorf("backup not written: TickTick returned no lists")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", m, err
	}
	dest := filepath.Join(dir, now.Format(backupDayLayout))
	tmp := dest + ".part"
	if err := os.RemoveAll(tmp); err != nil {
		return "", m, err
	}
	if err := os.MkdirAll(filepath.Join(tmp, "lists"), 0o700); err != nil {
		return "", m, err
	}
	for _, l := range b.Lists {
		id, _ := l.Project["id"].(string)
		name, _ := l.Project["name"].(string)
		tasks, err := json.Marshal(l.Tasks)
		if err != nil {
			return "", m, err
		}
		if len(l.Tasks) == 0 {
			tasks = []byte("[]")
		}
		body, err := json.MarshalIndent(snapshotFile{Made: m.Made, Project: l.Project, Tasks: tasks}, "", " ")
		if err != nil {
			return "", m, err
		}
		if err := os.WriteFile(filepath.Join(tmp, "lists", backupFileName(name, id)), append(body, '\n'), 0o600); err != nil {
			return "", m, err
		}
		m.Lists++
		m.Tasks += len(l.Tasks)
		m.PerList[name] += len(l.Tasks)
	}
	m.FocusRecords = jsonArrayLen(b.Focus)
	m.Habits = jsonArrayLen(b.Habits)
	for name, raw := range map[string]json.RawMessage{"folders.json": b.Folders, "focus-records.json": b.Focus, "habits.json": b.Habits} {
		if !json.Valid(raw) {
			return "", m, fmt.Errorf("backup not written: %s from TickTick is not JSON", name)
		}
		if err := os.WriteFile(filepath.Join(tmp, name), raw, 0o600); err != nil {
			return "", m, err
		}
	}
	mb, _ := json.MarshalIndent(m, "", " ")
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), append(mb, '\n'), 0o600); err != nil {
		return "", m, err
	}
	if err := os.RemoveAll(dest); err != nil {
		return "", m, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", m, err
	}
	return dest, m, nil
}

func jsonArrayLen(raw json.RawMessage) int {
	var arr []json.RawMessage
	_ = json.Unmarshal(raw, &arr)
	return len(arr)
}

var backupUnsafe = regexp.MustCompile(`[^\p{L}\p{N}._-]+`)

// backupFileName is "<list name>-<id>.json": readable, and unique by the id.
func backupFileName(name, id string) string {
	n := strings.Trim(backupUnsafe.ReplaceAllString(name, "_"), "_.")
	if len(n) > 60 {
		n = n[:60]
	}
	if n == "" {
		n = "list"
	}
	return n + "-" + id + ".json"
}

// pruneBackups keeps the newest keep dated folders in dir and removes the
// rest. Only folders named dd-mm-yyyy that hold a manifest.json are touched.
func pruneBackups(dir string, keep int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type day struct {
		name string
		t    time.Time
	}
	var days []day
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t, err := time.Parse(backupDayLayout, e.Name())
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "manifest.json")); err != nil {
			continue
		}
		days = append(days, day{e.Name(), t})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].t.After(days[j].t) })
	var removed []string
	for i := keep; i < len(days); i++ {
		if err := os.RemoveAll(filepath.Join(dir, days[i].name)); err != nil {
			return removed, err
		}
		removed = append(removed, days[i].name)
	}
	return removed, nil
}
