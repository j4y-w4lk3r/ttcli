package main

// renumber.go (06/12/2026): keep "[N] " titles at 1..N, closing the gaps.
// The lists to keep numbered are named in ~/.config/ttcli/renumber-lists.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

type retitle struct{ ID, Old, New string }

// renumberPlan closes the gaps: open tasks keep the order of their current
// numbers (23 < 23a < 24); tasks without a number go to the end, in custom order.
func renumberPlan(tasks []ticktick.Task) []retitle {
	var open []ticktick.Task
	for _, t := range tasks {
		if t.Status.Int() == 0 && t.Deleted.Int() == 0 {
			open = append(open, t)
		}
	}
	key := func(t ticktick.Task) (bool, int, string) {
		n := titleNum(t.Title)
		if n == "" {
			return false, 0, ""
		}
		digits := strings.TrimRight(n, "abcdefghijklmnopqrstuvwxyz")
		v, _ := strconv.Atoi(digits)
		return true, v, n[len(digits):]
	}
	sort.SliceStable(open, func(i, j int) bool {
		hi, vi, si := key(open[i])
		hj, vj, sj := key(open[j])
		switch {
		case hi != hj:
			return hi
		case hi && vi != vj:
			return vi < vj
		case hi && si != sj:
			return si < sj
		case open[i].SortOrder != open[j].SortOrder:
			return open[i].SortOrder < open[j].SortOrder
		}
		return open[i].ID < open[j].ID
	})
	var out []retitle
	for i, t := range open {
		bare := strings.TrimSpace(titleNumber.ReplaceAllString(t.Title, ""))
		if want := fmt.Sprintf("[%d] %s", i+1, bare); want != t.Title {
			out = append(out, retitle{t.ID, t.Title, want})
		}
	}
	return out
}

func renumberListsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "ttcli", "renumber-lists")
}

// renumberLists reads the list names to keep numbered (one per line, # comments).
func renumberLists() []string {
	b, err := os.ReadFile(renumberListsFile())
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

func renumberOne(c *ticktick.Client, pid string, apply bool) ([]retitle, error) {
	tasks, err := c.ProjectTasks(pid)
	if err != nil {
		return nil, err
	}
	plan := renumberPlan(tasks)
	if !apply || len(plan) == 0 {
		return plan, nil
	}
	titles := map[string]string{}
	for _, r := range plan {
		titles[r.ID] = r.New
	}
	_, err = c.RetitleTasks(pid, titles)
	return plan, err
}

// autoRenumberAfterClose renumbers once the list feed shows the closed tasks;
// renumbering a stale feed would save a closed task back as open.
func autoRenumberAfterClose(c *ticktick.Client, pid string, closed []string) {
	if err := c.WaitTasksClosed(pid, closed); err != nil {
		fmt.Fprintf(os.Stderr, "renumber skipped (%v); run: ttcli renumber --yes\n", err)
		return
	}
	autoRenumber(c, pid)
}

// autoRenumber renumbers pid right away when it is one of the kept lists. Never fatal.
func autoRenumber(c *ticktick.Client, pid string) {
	for _, name := range renumberLists() {
		id, err := resolveListLoose(c, name)
		if err != nil || id != pid {
			continue
		}
		if plan, err := renumberOne(c, pid, true); err != nil {
			fmt.Fprintf(os.Stderr, "renumber: %v\n", err)
		} else if len(plan) > 0 {
			fmt.Printf("  renumbered %d task(s) in %s\n", len(plan), name)
		}
		return
	}
}

// ttcli renumber [LIST...] [--yes] [--watch [--every 60s]]
func cmdRenumber(args []string) error {
	yes, watch := false, false
	every := 60 * time.Second
	var lists []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--yes", "-y":
			yes = true
		case "--watch":
			watch = true
		case "--every":
			if i+1 >= len(args) {
				return fmt.Errorf("--every needs a duration (60s, 5m)")
			}
			i++
			d, err := time.ParseDuration(args[i])
			if err != nil || d < 30*time.Second {
				return fmt.Errorf("--every: at least 30s")
			}
			every = d
		default:
			lists = append(lists, args[i])
		}
	}
	if len(lists) == 0 {
		lists = renumberLists()
	}
	if len(lists) == 0 {
		return fmt.Errorf("which list? ttcli renumber LIST, or name lists in %s", renumberListsFile())
	}
	c, err := client()
	if err != nil {
		return err
	}
	pids := make([]string, len(lists))
	for i, l := range lists {
		if pids[i], err = resolveListLoose(c, l); err != nil {
			return err
		}
	}
	if !watch {
		for i, pid := range pids {
			plan, err := renumberOne(c, pid, yes)
			if err != nil {
				return err
			}
			for _, r := range plan {
				fmt.Printf("  %s  ->  %s\n", r.Old, r.New)
			}
			switch {
			case len(plan) == 0:
				fmt.Printf("%s: already 1..N\n", lists[i])
			case yes:
				fmt.Printf("✓ %s: renumbered %d task(s)\n", lists[i], len(plan))
			default:
				fmt.Printf("%s: would rename %d task(s). Nothing changed. Add --yes to do it.\n", lists[i], len(plan))
			}
		}
		return nil
	}
	fmt.Printf("%s watching %s every %s\n", time.Now().Format("02/01/2006 15:04"), strings.Join(lists, ", "), every)
	for {
		for i, pid := range pids {
			plan, err := renumberOne(c, pid, true)
			stamp := time.Now().Format("02/01/2006 15:04")
			if err != nil {
				fmt.Printf("%s %s: %v\n", stamp, lists[i], err)
				continue
			}
			for _, r := range plan {
				fmt.Printf("%s %s: %s -> %s (%s)\n", stamp, lists[i], r.Old, r.New, r.ID)
			}
		}
		time.Sleep(every)
	}
}
