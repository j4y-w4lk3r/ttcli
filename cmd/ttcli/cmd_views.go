package main

// cmd_views.go (06/12/2026): today, review, note, --json output, shell completion data.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// ---- --json

// takeJSON pulls --json out of args.
func takeJSON(args []string) (bool, []string) {
	var rest []string
	j := false
	for _, a := range args {
		if a == "--json" {
			j = true
			continue
		}
		rest = append(rest, a)
	}
	return j, rest
}

// taskJSON is the stable --json shape (dates local, dd/mm/yyyy HH:MM; raw UTC in *_utc).
type taskJSON struct {
	ID          string   `json:"id"`
	Number      string   `json:"number,omitempty"`
	Title       string   `json:"title"`
	List        string   `json:"list"`
	ListID      string   `json:"list_id"`
	Status      string   `json:"status"`
	Priority    string   `json:"priority"`
	Due         string   `json:"due,omitempty"`
	DueUTC      string   `json:"due_utc,omitempty"`
	AllDay      bool     `json:"all_day,omitempty"`
	PlanMinutes int      `json:"plan_minutes,omitempty"`
	DoneMinutes int      `json:"done_minutes,omitempty"`
	Repeat      string   `json:"repeat,omitempty"`
	ParentID    string   `json:"parent_id,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Completed   string   `json:"completed,omitempty"`
	Note        string   `json:"note,omitempty"`
}

func planMinutes(t ticktick.Task) (plan, done int) {
	for _, f := range t.FocusSummaries {
		if m := int(f.EstimatedDuration / 60); m > plan {
			plan = m
		}
		done += int((f.PomoDuration + f.StopwatchDuration) / 60)
	}
	return plan, done
}

func toJSON(t ticktick.Task, names map[string]string, withNote bool) taskJSON {
	plan, done := planMinutes(t)
	j := taskJSON{
		ID: t.ID, Number: titleNum(t.Title), Title: t.Title, List: names[t.ProjectID], ListID: t.ProjectID,
		Status: statusWord(t), Priority: t.PriorityLabel(), DueUTC: t.DueDate, AllDay: t.IsAllDay,
		PlanMinutes: plan, DoneMinutes: done, Repeat: t.RepeatFlag, ParentID: t.ParentID, Tags: t.Tags,
	}
	if t.DueDate != "" {
		j.Due = dueLabel(t.DueDate, t.IsAllDay, time.Local)
	}
	if t.CompletedT != "" {
		j.Completed = dueLabel(t.CompletedT, false, time.Local)
	}
	if withNote {
		j.Note = t.Content
	}
	return j
}

func printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(b, '\n'))
	return err
}

func printTasksJSON(c *ticktick.Client, tasks []ticktick.Task, withNote bool) error {
	names := listNames(c)
	out := make([]taskJSON, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, toJSON(t, names, withNote))
	}
	return printJSON(out)
}

// ---- today

func localTime(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700", time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Local(), true
		}
	}
	return time.Time{}, false
}

func fmtMinutes(m int) string {
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh%02d", m/60, m%60)
}

// ttcli today [--until HH:MM] [-p LIST] [--json]
func cmdToday(args []string) error {
	asJSON, args := takeJSON(args)
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	now := time.Now()
	until := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, time.Local)
	for i := 0; i < len(args); i++ {
		if args[i] == "--until" && i+1 < len(args) {
			h, m, err := parseClockArg(args[i+1])
			if err != nil {
				return err
			}
			until = time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, time.Local)
			i++
			continue
		}
		return fmt.Errorf("usage: ttcli today [--until HH:MM] [-p LIST] [--json]")
	}
	c, err := client()
	if err != nil {
		return err
	}
	tasks, err := c.AllOpenTasks()
	if err != nil {
		return err
	}
	if tasks, err = inList(c, tasks, list); err != nil {
		return err
	}
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	dayEnd := dayStart.AddDate(0, 0, 1)
	var overdue, today []ticktick.Task
	for _, t := range tasks {
		due, ok := localTime(t.DueDate)
		if !ok {
			continue
		}
		switch {
		case due.Before(dayStart):
			overdue = append(overdue, t)
		case due.Before(dayEnd):
			today = append(today, t)
		}
	}
	byDue := func(ts []ticktick.Task) {
		sort.SliceStable(ts, func(i, j int) bool { return ts[i].DueDate < ts[j].DueDate })
	}
	byDue(overdue)
	byDue(today)
	if asJSON {
		names := listNames(c)
		o, t := []taskJSON{}, []taskJSON{}
		for _, x := range overdue {
			o = append(o, toJSON(x, names, false))
		}
		for _, x := range today {
			t = append(t, toJSON(x, names, false))
		}
		return printJSON(map[string]any{"date": now.Format("02/01/2006"), "overdue": o, "today": t})
	}
	names := listNames(c)
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	// section prints tasks (at most max, newest last) and returns their planned focus left
	section := func(head string, ts []ticktick.Task, max int) int {
		left := 0
		for _, t := range ts {
			plan, done := planMinutes(t)
			if plan > done {
				left += plan - done
			}
		}
		if len(ts) == 0 {
			return 0
		}
		fmt.Fprintf(w, "%s (%d, focus left %s)\n", head, len(ts), fmtMinutes(left))
		shown := ts
		if max > 0 && len(ts) > max {
			fmt.Fprintf(w, "  … %d older (ttcli review lists them all)\n", len(ts)-max)
			shown = ts[len(ts)-max:]
		}
		for _, t := range shown {
			plan, done := planMinutes(t)
			p := "-"
			if plan > 0 {
				rest := plan - done
				if rest < 0 {
					rest = 0
				}
				p = fmtMinutes(rest) + " left"
			}
			when := dueLabel(t.DueDate, t.IsAllDay, time.Local)
			if head == "today" {
				when = localClock(t.DueDate, time.Local)
				if t.IsAllDay {
					when = "all day"
				}
			}
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", when, p, names[t.ProjectID], t.Title)
		}
		return left
	}
	fmt.Fprintf(w, "today %s\n", now.Format("02/01/2006 15:04"))
	section("overdue", overdue, 10)
	left := section("today", today, 0)
	w.Flush()
	free := int(until.Sub(now).Minutes())
	if free < 0 {
		free = 0
	}
	verdict := "fits"
	if left > free {
		verdict = fmt.Sprintf("%s too much", fmtMinutes(left-free))
	}
	fmt.Printf("\ntoday's focus left %s · time until %s %s · %s\n", fmtMinutes(left), until.Format("15:04"), fmtMinutes(free), verdict)
	return nil
}

// ---- review

// ttcli review [--days N] [--all] [--json]
func cmdReview(args []string) error {
	for _, a := range args {
		if a == "--time" {
			return cmdReviewTime(args)
		}
	}
	asJSON, args := takeJSON(args)
	days, all := 7, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--all":
			all = true
		case "--days":
			if i+1 >= len(args) {
				return fmt.Errorf("--days needs a number")
			}
			i++
			if _, err := fmt.Sscanf(args[i], "%d", &days); err != nil || days < 1 || days > 366 {
				return fmt.Errorf("--days: 1 to 366")
			}
		default:
			return fmt.Errorf("usage: ttcli review [--days N] [--all] [--json]")
		}
	}
	c, err := client()
	if err != nil {
		return err
	}
	now := time.Now()
	done, err := c.TasksCompletedBetween(now.AddDate(0, 0, -(days-1)), now)
	if err != nil {
		return err
	}
	open, err := c.AllOpenTasks()
	if err != nil {
		return err
	}
	names := listNames(c)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var overdue, noDate, noPlan []ticktick.Task
	for _, t := range open {
		if due, ok := localTime(t.DueDate); !ok {
			noDate = append(noDate, t)
		} else if due.Before(dayStart) {
			overdue = append(overdue, t)
		}
		if plan, _ := planMinutes(t); plan == 0 {
			noPlan = append(noPlan, t)
		}
	}
	if asJSON {
		conv := func(ts []ticktick.Task) []taskJSON {
			out := []taskJSON{}
			for _, t := range ts {
				out = append(out, toJSON(t, names, false))
			}
			return out
		}
		return printJSON(map[string]any{"days": days, "done": conv(done), "overdue": conv(overdue), "no_date": conv(noDate), "no_plan": conv(noPlan)})
	}
	perList := func(ts []ticktick.Task) string {
		n := map[string]int{}
		for _, t := range ts {
			n[names[t.ProjectID]]++
		}
		var parts []string
		for k, v := range n {
			parts = append(parts, fmt.Sprintf("%s %d", k, v))
		}
		sort.Strings(parts)
		return strings.Join(parts, " · ")
	}
	from := now.AddDate(0, 0, -(days - 1))
	fmt.Printf("review %s to %s\n\n", from.Format("02/01/2006"), now.Format("02/01/2006"))
	fmt.Printf("done (%d): %s\n", len(done), perList(done))
	fmt.Printf("overdue (%d): %s\n", len(overdue), perList(overdue))
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	sort.SliceStable(overdue, func(i, j int) bool { return overdue[i].DueDate < overdue[j].DueDate })
	for _, t := range overdue {
		fmt.Fprintf(w, "  %s\t%s\t%s\n", dueLabel(t.DueDate, t.IsAllDay, time.Local), names[t.ProjectID], t.Title)
	}
	w.Flush()
	fmt.Printf("no date (%d): %s\n", len(noDate), perList(noDate))
	fmt.Printf("no plan (%d): %s\n", len(noPlan), perList(noPlan))
	if all {
		for _, grp := range []struct {
			head string
			ts   []ticktick.Task
		}{{"no date", noDate}, {"no plan", noPlan}} {
			fmt.Printf("\n%s:\n", grp.head)
			for _, t := range grp.ts {
				fmt.Fprintf(w, "  %s\t%s\n", names[t.ProjectID], t.Title)
			}
			w.Flush()
		}
	} else {
		fmt.Println("(ttcli review --all lists them)")
	}
	return nil
}

// ---- note in $EDITOR

// ttcli note TASK [-p LIST] [--print]
func cmdNote(args []string) error {
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	printOnly := false
	var q []string
	for _, a := range args {
		if a == "--print" {
			printOnly = true
			continue
		}
		q = append(q, a)
	}
	if len(q) == 0 {
		return fmt.Errorf("usage: ttcli note <number|id|title> [-p LIST] [--print]")
	}
	c, err := client()
	if err != nil {
		return err
	}
	t, err := openTaskIn(c, strings.Join(q, " "), list)
	if err != nil {
		return err
	}
	if printOnly {
		fmt.Println(t.Content)
		return nil
	}
	dir := os.Getenv("XDG_RUNTIME_DIR") // RAM, only this user
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, "ttcli-note-*.md")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.WriteString(t.Content); err != nil {
		f.Close()
		return err
	}
	f.Close()
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "nvim"
	}
	cmd := exec.Command("/bin/sh", "-c", editor+` "$1"`, "editor", path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor: %v (note not changed)", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimRight(b, "\n"), bytes.TrimRight([]byte(t.Content), "\n")) {
		fmt.Println("note unchanged")
		return nil
	}
	note := strings.TrimRight(string(b), "\n")
	if err := c.EditTask(t.ID, ticktick.TaskEdit{Content: &note}); err != nil {
		return err
	}
	fmt.Printf("✓ note saved: %s\n", t.Title)
	return nil
}

// ---- completion data: ttcli __complete commands|lists|habits|tasks [LIST]

func completeCacheFile(what string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	return filepath.Join(dir, "ttcli", "complete-"+what)
}

func cmdComplete(args []string) error {
	if len(args) == 0 {
		return nil
	}
	if args[0] == "commands" {
		for _, c := range allCommands() {
			fmt.Printf("%s:%s\n", c.Name, strings.ReplaceAll(c.Summary, ":", " "))
		}
		return nil
	}
	key := strings.Join(args, "-")
	key = strings.Map(func(r rune) rune {
		if r == '/' || r == ' ' {
			return '_'
		}
		return r
	}, key)
	cache := completeCacheFile(key)
	if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 10*time.Minute {
		b, _ := os.ReadFile(cache)
		_, _ = os.Stdout.Write(b)
		return nil
	}
	c, err := client()
	if err != nil {
		return nil // never break the shell
	}
	var lines []string
	switch args[0] {
	case "lists":
		ps, err := c.ListProjects()
		if err != nil {
			return nil
		}
		for _, p := range ps {
			if p.Closed == nil || !*p.Closed {
				lines = append(lines, p.Name)
			}
		}
	case "habits":
		hs, err := c.ListHabits()
		if err != nil {
			return nil
		}
		for _, h := range hs {
			if h.Status.Int() == 0 {
				lines = append(lines, h.Name)
			}
		}
	case "tasks":
		tasks, err := c.AllOpenTasks()
		if err != nil {
			return nil
		}
		if len(args) > 1 {
			if tasks, err = inList(c, tasks, args[1]); err != nil {
				return nil
			}
		}
		names := listNames(c)
		for _, t := range tasks {
			if n := titleNum(t.Title); n != "" {
				bare := strings.TrimSpace(titleNumber.ReplaceAllString(t.Title, ""))
				lines = append(lines, n+":"+strings.ReplaceAll(bare+" ("+names[t.ProjectID]+")", ":", " "))
			}
		}
	default:
		return nil
	}
	out := strings.Join(lines, "\n")
	if out != "" {
		out += "\n"
	}
	_ = os.MkdirAll(filepath.Dir(cache), 0o700)
	_ = os.WriteFile(cache, []byte(out), 0o600)
	fmt.Print(out)
	return nil
}
