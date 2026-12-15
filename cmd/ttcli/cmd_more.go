package main

// cmd_more.go (06/12/2026, task [125]): what the TickTick layer could already do,
// now on the command line: show, find, done/reopen/wontdo/restore by number or
// title, trash, history, habits, snapshot and restore of a list.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func stdoutIsTerminal() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func statusWord(t ticktick.Task) string {
	switch {
	case t.Deleted.Int() != 0:
		return "in trash"
	case t.Status.Int() == 2:
		return "done"
	case t.Status.Int() == -1:
		return "won't do"
	default:
		return "open"
	}
}

func planText(t ticktick.Task) string {
	mins, pomos := 0, 0
	for _, f := range t.FocusSummaries {
		if int(f.EstimatedDuration/60) > mins {
			mins = int(f.EstimatedDuration / 60)
		}
		if f.EstimatedPomo > pomos {
			pomos = f.EstimatedPomo
		}
	}
	if mins == 0 && pomos == 0 {
		return "-"
	}
	p := describePlan(&ticktick.TaskFocusPlan{Minutes: mins}, nil)
	return strings.TrimPrefix(p, " · plan ") + fmt.Sprintf(" (%d pomos)", pomos)
}

func repeatText(t ticktick.Task) string {
	if strings.TrimSpace(t.RepeatFlag) == "" {
		return "-"
	}
	from := "from the due date"
	if t.RepeatFrom.Int() == ticktick.RepeatFromCompletion {
		from = "from completion"
	}
	return ticktick.RecurrencePreset(t.RepeatFlag) + ", " + from + "  (" + t.RepeatFlag + ")"
}

func remindText(t ticktick.Task) string {
	var out []string
	for _, r := range t.Reminders {
		out = append(out, reminderWords(r.Trigger))
	}
	if len(out) == 0 && t.Reminder != "" {
		out = append(out, reminderWords(t.Reminder))
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, ", ")
}

// reminderWords: TRIGGER:-PT15M -> "15m before", TRIGGER:PT0S -> "at the time".
func reminderWords(trigger string) string {
	v := strings.TrimPrefix(strings.TrimSpace(trigger), "TRIGGER:")
	if v == "PT0S" || v == "-PT0S" || v == "P0D" {
		return "at the time"
	}
	v = strings.TrimPrefix(v, "-")
	v = strings.TrimPrefix(v, "P")
	v = strings.Replace(v, "T", "", 1)
	return strings.ToLower(v) + " before"
}

// ttcli show TASK
func cmdShow(args []string) error {
	asJSON, args := takeJSON(args)
	if len(args) == 0 {
		return fmt.Errorf("usage: ttcli show <number|id|title> [-p LIST]")
	}
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	t, err := openTaskIn(c, strings.Join(args, " "), list)
	if err != nil {
		return err
	}
	names := listNames(c)
	if asJSON {
		return printJSON(toJSON(t, names, true))
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	row := func(k, v string) { fmt.Fprintf(w, "%s\t%s\n", k, v) }
	row("title", t.Title)
	row("list", names[t.ProjectID])
	row("status", statusWord(t))
	row("priority", t.PriorityLabel())
	if t.StartDate != "" && t.DueDate != "" && t.StartDate != t.DueDate && !t.IsAllDay {
		row("when", dueLabel(t.StartDate, false, time.Local)+" to "+localClock(t.DueDate, time.Local))
	} else {
		row("when", dueLabel(t.DueDate, t.IsAllDay, time.Local))
	}
	row("plan", planText(t))
	row("repeat", repeatText(t))
	row("remind", remindText(t))
	if t.ParentID != "" {
		if p, err := c.TaskByID(t.ParentID); err == nil {
			row("parent", p.Title)
		}
	}
	if len(t.ChildIDs) > 0 {
		row("subtasks", fmt.Sprintf("%d", len(t.ChildIDs)))
	}
	if len(t.Tags) > 0 {
		row("tags", strings.Join(t.Tags, ", "))
	}
	for _, it := range t.Items {
		mark := "[ ]"
		if it.Status.Int() != 0 {
			mark = "[x]"
		}
		row("checklist", mark+" "+it.Title)
	}
	row("id", t.ID)
	w.Flush()
	if note := strings.TrimSpace(t.Content); note != "" {
		fmt.Printf("\n%s\n", note)
	}
	return nil
}

// ttcli find TEXT [--notes]
func cmdFind(args []string) error {
	asJSON, args := takeJSON(args)
	notes := false
	var parts []string
	for _, a := range args {
		if a == "--notes" || a == "-n" {
			notes = true
			continue
		}
		parts = append(parts, a)
	}
	q := strings.ToLower(strings.TrimSpace(strings.Join(parts, " ")))
	if q == "" {
		return fmt.Errorf("usage: ttcli find <text> [--notes]")
	}
	c, err := client()
	if err != nil {
		return err
	}
	tasks, err := c.AllOpenTasks()
	if err != nil {
		return err
	}
	names := listNames(c)
	var hits []ticktick.Task
	for _, t := range tasks {
		if strings.Contains(strings.ToLower(t.Title), q) || (notes && strings.Contains(strings.ToLower(t.Content), q)) {
			hits = append(hits, t)
		}
	}
	if asJSON {
		return printTasksJSON(c, hits, notes)
	}
	if len(hits) == 0 {
		fmt.Printf("no open task contains %q\n", q)
		return nil
	}
	sort.Slice(hits, func(i, j int) bool {
		return names[hits[i].ProjectID]+hits[i].Title < names[hits[j].ProjectID]+hits[j].Title
	})
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "LIST\tDUE\tID\tTITLE")
	for _, t := range hits {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", names[t.ProjectID], dueLabel(t.DueDate, t.IsAllDay, time.Local), t.ID, t.Title)
	}
	return w.Flush()
}

// ttcli done TASK   (old form: ttcli done LIST ID)
func cmdDone(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ttcli done <number|id|title>   (or: ttcli done <list> <id>)")
	}
	list, rest, err := takeListFlag(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	if list == "" && len(args) == 2 && isTaskID(args[1]) {
		if err := c.CompleteTask(args[0], args[1]); err != nil {
			return err
		}
		fmt.Printf("✓ completed %s\n", args[1])
		return nil
	}
	t, err := openTaskIn(c, strings.Join(rest, " "), list)
	if err != nil {
		return err
	}
	if t.Done() {
		return fmt.Errorf("%q is already closed; nothing changed (its completed date stays)", t.Title)
	}
	if strings.TrimSpace(t.RepeatFlag) != "" {
		if err := c.CompleteTaskOccurrence(t.ProjectID, t.ID); err != nil {
			return err
		}
		fmt.Printf("✓ done (this time; it repeats): %s\n", t.Title)
		return nil
	}
	if err := c.CompleteTask(t.ProjectID, t.ID); err != nil {
		return err
	}
	fmt.Printf("✓ done: %s\n", t.Title)
	autoRenumberAfterClose(c, t.ProjectID, []string{t.ID})
	return nil
}

// ttcli wontdo TASK
func cmdWontDo(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ttcli wontdo <number|id|title>")
	}
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	t, err := openTaskIn(c, strings.Join(args, " "), list)
	if err != nil {
		return err
	}
	if t.Done() {
		return fmt.Errorf("%q is already closed; nothing changed", t.Title)
	}
	if err := c.AbandonTasks(t.ProjectID, []string{t.ID}); err != nil {
		return err
	}
	fmt.Printf("✓ won't do: %s\n", t.Title)
	autoRenumberAfterClose(c, t.ProjectID, []string{t.ID})
	return nil
}

// closedTasks: done in the last 90 days, won't do, or (trash=true) the trash.
func closedTasks(c *ticktick.Client, trash bool) ([]ticktick.Task, error) {
	if trash {
		return c.AccountTrashTasks()
	}
	now := time.Now()
	done, err := c.TasksCompletedBetween(now.AddDate(0, 0, -90), now)
	if err != nil {
		return nil, err
	}
	abandoned, err := c.AccountAbandonedTasks()
	if err != nil {
		return nil, err
	}
	return append(done, abandoned...), nil
}

// ttcli reopen TASK   (done or won't do -> open again)
func cmdReopen(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ttcli reopen <number|id|title>   (done in the last 90 days, or won't do)")
	}
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	tasks, err := closedTasks(c, false)
	if err != nil {
		return err
	}
	if tasks, err = inList(c, tasks, list); err != nil {
		return err
	}
	t, err := pickTask(tasks, strings.Join(args, " "), listNames(c))
	if err != nil {
		return err
	}
	if t.Status.Int() == -1 {
		err = c.ReopenAbandonedTasks(t.ProjectID, []string{t.ID})
	} else {
		err = c.ReopenTask(t.ProjectID, t.ID)
	}
	if err != nil {
		return err
	}
	fmt.Printf("✓ open again: %s\n", t.Title)
	autoRenumber(c, t.ProjectID)
	return nil
}

// ttcli trash [--json] | trash empty [--yes] | trash purge TASK [-p LIST] [--yes]
func cmdTrash(args []string) error {
	c, err := client()
	if err != nil {
		return err
	}
	tasks, err := closedTasks(c, true)
	if err != nil {
		return err
	}
	names := listNames(c)
	if len(args) > 0 {
		return trashSub(c, tasks, names, args)
	}
	if len(tasks) == 0 {
		fmt.Println("the trash is empty")
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "LIST\tID\tTITLE")
	for _, t := range tasks {
		fmt.Fprintf(w, "%s\t%s\t%s\n", names[t.ProjectID], t.ID, t.Title)
	}
	return w.Flush()
}

func cmdRestore(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ttcli restore <number|id|title>   (from the trash; see: ttcli trash)")
	}
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	tasks, err := closedTasks(c, true)
	if err != nil {
		return err
	}
	if tasks, err = inList(c, tasks, list); err != nil {
		return err
	}
	t, err := pickTask(tasks, strings.Join(args, " "), listNames(c))
	if err != nil {
		return err
	}
	if err := c.RestoreTasks(t.ProjectID, []string{t.ID}); err != nil {
		return err
	}
	fmt.Printf("✓ restored: %s\n", t.Title)
	autoRenumber(c, t.ProjectID)
	return nil
}

// ttcli history [DATE | --from D --to D | --days N] [-p LIST]
func cmdHistory(args []string) error {
	asJSON, args := takeJSON(args)
	now := time.Now()
	from, to := now, now
	list := ""
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		var err error
		switch a := args[i]; a {
		case "--from":
			from, err = parseDayArg(next(), now)
		case "--to":
			to, err = parseDayArg(next(), now)
		case "--days":
			var n int
			if _, e := fmt.Sscanf(next(), "%d", &n); e != nil || n < 1 || n > 366 {
				return fmt.Errorf("--days: a number from 1 to 366")
			}
			from = now.AddDate(0, 0, -(n - 1))
		case "-p", "--list":
			list = next()
		default:
			from, err = parseDayArg(a, now)
			to = from
		}
		if err != nil {
			return err
		}
	}
	if to.Before(from) {
		from, to = to, from
	}
	c, err := client()
	if err != nil {
		return err
	}
	pid := ""
	if list != "" {
		if pid, err = c.ResolveProject(list); err != nil {
			return err
		}
	}
	tasks, err := c.TasksCompletedBetween(from, to)
	if err != nil {
		return err
	}
	names := listNames(c)
	var rows []ticktick.Task
	for _, t := range tasks {
		if pid == "" || t.ProjectID == pid {
			rows = append(rows, t)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CompletedT < rows[j].CompletedT })
	if asJSON {
		return printTasksJSON(c, rows, false)
	}
	span := from.Format("02/01/2006")
	if to.Format("02/01/2006") != span {
		span += " to " + to.Format("02/01/2006")
	}
	fmt.Printf("done %s: %d task(s)\n", span, len(rows))
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	for _, t := range rows {
		fmt.Fprintf(w, "  %s\t%s\t%s\n", dueLabel(t.CompletedT, false, time.Local), names[t.ProjectID], t.Title)
	}
	return w.Flush()
}

// ttcli habits [ls [DATE] [--all]] | done NAME [-d DATE] | undo NAME [-d DATE] | rename NAME NEW
func cmdHabits(args []string) error {
	sub := "ls"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	c, err := client()
	if err != nil {
		return err
	}
	habits, err := c.ListHabits()
	if err != nil {
		return err
	}
	now := time.Now()
	day := now
	all := false
	var rest []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-d", "--date":
			if i+1 >= len(args) {
				return fmt.Errorf("-d needs a date")
			}
			i++
			if day, err = parseDayArg(args[i], now); err != nil {
				return err
			}
		case "--all":
			all = true
		default:
			rest = append(rest, args[i])
		}
	}
	find := func(q string) (ticktick.Habit, error) {
		q = strings.ToLower(strings.TrimSpace(q))
		var hits []ticktick.Habit
		for _, h := range habits {
			if strings.ToLower(h.Name) == q {
				return h, nil
			}
			if strings.Contains(strings.ToLower(h.Name), q) {
				hits = append(hits, h)
			}
		}
		if len(hits) == 1 {
			return hits[0], nil
		}
		if len(hits) == 0 {
			return ticktick.Habit{}, fmt.Errorf("no habit matches %q (see: ttcli habits)", q)
		}
		var ns []string
		for _, h := range hits {
			ns = append(ns, h.Name)
		}
		return ticktick.Habit{}, fmt.Errorf("%d habits match %q: %s", len(hits), q, strings.Join(ns, ", "))
	}
	switch sub {
	case "ls", "list":
		if len(rest) == 1 {
			if day, err = parseDayArg(rest[0], now); err != nil {
				return err
			}
		}
		var ids []string
		for _, h := range habits {
			ids = append(ids, h.ID)
		}
		checks, err := c.HabitCheckinsForDay(ids, day)
		if err != nil {
			return err
		}
		fmt.Printf("habits %s\n", day.Format("02/01/2006"))
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		for _, h := range habits {
			if h.Status.Int() != 0 && !all {
				continue // archived
			}
			ck := checks[h.ID]
			mark := "·"
			if ck.Status.Int() == 2 {
				mark = "✓"
			} else if ck.Status.Int() == 1 {
				mark = "✗"
			}
			fmt.Fprintf(w, "  %s\t%s\t%d/%d today\t%d in total\n", mark, h.Name, ck.Value.Int(), h.GoalValue(), h.TotalCheckIns.Int())
		}
		return w.Flush()
	case "done", "undo":
		if len(rest) == 0 {
			return fmt.Errorf("usage: ttcli habits %s <name> [-d DATE]", sub)
		}
		h, err := find(strings.Join(rest, " "))
		if err != nil {
			return err
		}
		if err := c.UpsertHabitCheckin(h.ID, day, sub == "done", h.GoalValue()); err != nil {
			return err
		}
		word := "done"
		if sub == "undo" {
			word = "not done"
		}
		fmt.Printf("✓ %s: %s on %s\n", word, h.Name, day.Format("02/01/2006"))
		return nil
	case "delete", "rm":
		yes := false
		var q []string
		for _, a := range rest {
			if a == "--yes" || a == "-y" {
				yes = true
				continue
			}
			q = append(q, a)
		}
		if len(q) == 0 {
			return fmt.Errorf("usage: ttcli habits delete <name> --yes")
		}
		h, err := find(strings.Join(q, " "))
		if err != nil {
			return err
		}
		return habitDelete(c, h, yes)
	case "rename":
		if len(rest) != 2 {
			return fmt.Errorf(`usage: ttcli habits rename "<name>" "<new name>"`)
		}
		h, err := find(rest[0])
		if err != nil {
			return err
		}
		if err := c.UpdateHabitName(h.ID, rest[1]); err != nil {
			return err
		}
		fmt.Printf("✓ renamed %q to %q\n", h.Name, rest[1])
		return nil
	}
	return fmt.Errorf("habits: ls, done, undo, rename or delete (see: ttcli help habits)")
}

// snapshotFile is what `ttcli snapshot` writes.
type snapshotFile struct {
	Made    string          `json:"made"`
	Project map[string]any  `json:"project"`
	Tasks   json.RawMessage `json:"tasks"`
}

// ttcli snapshot LIST [-o FILE]
func cmdSnapshot(args []string) error {
	out := ""
	var parts []string
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" || args[i] == "--out" {
			if i+1 >= len(args) {
				return fmt.Errorf("-o needs a file name")
			}
			i++
			out = args[i]
			continue
		}
		parts = append(parts, args[i])
	}
	list := strings.TrimSpace(strings.Join(parts, " "))
	if list == "" {
		return fmt.Errorf("usage: ttcli snapshot <list> [-o FILE]   (or pipe it: ttcli snapshot LIST > file.json)")
	}
	if out == "" && stdoutIsTerminal() {
		return fmt.Errorf("snapshot is JSON: write it to a file with -o FILE or a pipe")
	}
	c, err := client()
	if err != nil {
		return err
	}
	snap, err := c.SnapshotProject(list)
	if err != nil {
		return err
	}
	tasks, err := json.Marshal(snap.Tasks)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(snapshotFile{Made: time.Now().Format("02/01/2006 15:04"), Project: snap.Project, Tasks: tasks}, "", " ")
	if err != nil {
		return err
	}
	if out == "" {
		_, err = os.Stdout.Write(append(b, '\n'))
		return err
	}
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("%v (snapshot never overwrites a file)", err)
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "✓ %s: %d tasks saved to %s\n", list, len(snap.Tasks), out)
	return nil
}

// ttcli restore-list FILE [--into LIST] [--yes]
func cmdRestoreList(args []string) error {
	file, into, yes := "", "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--into":
			if i+1 >= len(args) {
				return fmt.Errorf("--into needs a list")
			}
			i++
			into = args[i]
		case "--yes", "-y":
			yes = true
		default:
			file = args[i]
		}
	}
	if file == "" {
		return fmt.Errorf("usage: ttcli restore-list FILE [--into LIST] [--yes]")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var sf snapshotFile
	if err := json.Unmarshal(b, &sf); err != nil {
		return fmt.Errorf("%s is not a ttcli snapshot: %v", file, err)
	}
	snap := ticktick.ProjectSnapshot{Project: sf.Project}
	if err := json.Unmarshal(sf.Tasks, &snap.Tasks); err != nil {
		return fmt.Errorf("%s: tasks: %v", file, err)
	}
	name, _ := sf.Project["name"].(string)
	target := fmt.Sprintf("a NEW list named %q", name)
	if into != "" {
		target = fmt.Sprintf("the existing list %q (its current tasks stay; copies are added)", into)
	}
	if !yes {
		fmt.Printf("would copy %d tasks from the snapshot of %q (%s) into %s.\nNothing changed. Run again with --yes to do it.\n", len(snap.Tasks), name, sf.Made, target)
		return nil
	}
	c, err := client()
	if err != nil {
		return err
	}
	if into != "" {
		pid, err := c.ResolveProject(into)
		if err != nil {
			return err
		}
		n, err := c.RestoreProjectTasks(pid, snap)
		if err != nil {
			return err
		}
		fmt.Printf("✓ %d tasks copied into %s\n", n, into)
		return nil
	}
	_, n, err := c.RestoreProjectSnapshot(snap)
	if err != nil {
		return err
	}
	fmt.Printf("✓ new list %q with %d tasks\n", name, n)
	return nil
}

func trashSub(c *ticktick.Client, tasks []ticktick.Task, names map[string]string, args []string) error {
	yes := false
	var rest []string
	for _, a := range args {
		if a == "--yes" || a == "-y" {
			yes = true
			continue
		}
		rest = append(rest, a)
	}
	switch rest[0] {
	case "--json":
		b, err := json.MarshalIndent(tasks, "", " ")
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(append(b, '\n'))
		return err
	case "empty":
		if len(tasks) == 0 {
			fmt.Println("the trash is already empty")
			return nil
		}
		if !yes {
			fmt.Printf("would delete %d tasks in the trash FOREVER (no undo).\nNothing changed. Back them up first (ttcli trash --json > file), then run: ttcli trash empty --yes\n", len(tasks))
			return nil
		}
		return purgeTasks(c, tasks)
	case "purge":
		list, q, err := takeListFlag(rest[1:])
		if err != nil {
			return err
		}
		if len(q) == 0 {
			return fmt.Errorf("usage: ttcli trash purge <number|id|title> [-p LIST] --yes")
		}
		if tasks, err = inList(c, tasks, list); err != nil {
			return err
		}
		t, err := pickTask(tasks, strings.Join(q, " "), names)
		if err != nil {
			return err
		}
		if !yes {
			fmt.Printf("would delete %q FOREVER (no undo). Nothing changed. Add --yes to do it.\n", t.Title)
			return nil
		}
		return purgeTasks(c, []ticktick.Task{t})
	}
	return fmt.Errorf("trash: --json, empty or purge (see: ttcli help trash)")
}

// purgeTasks deletes trashed tasks forever, one call per list.
func purgeTasks(c *ticktick.Client, tasks []ticktick.Task) error {
	byList := map[string][]string{}
	for _, t := range tasks {
		if t.Deleted.Int() == 0 {
			return fmt.Errorf("%q is not in the trash; nothing deleted", t.Title)
		}
		byList[t.ProjectID] = append(byList[t.ProjectID], t.ID)
	}
	n := 0
	for pid, ids := range byList {
		if err := c.PurgeTrashTasks(pid, ids); err != nil {
			return fmt.Errorf("after %d deleted: %v", n, err)
		}
		n += len(ids)
	}
	fmt.Printf("✓ deleted forever: %d task(s)\n", n)
	return nil
}
