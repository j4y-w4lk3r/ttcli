package main

// cmd_bulk.go (06/12/2026): bulk done/wontdo/rm/move, habits delete, focus records
// and rename, list/folder order, date undo, doctor.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// bulkRefs: every argument besides -p LIST is a number or an id.
func bulkRefs(args []string) (refs []string, list string, ok bool) {
	list, rest, err := takeListFlag(args)
	if err != nil || len(rest) == 0 {
		return nil, "", false
	}
	for _, a := range rest {
		if !taskNumberQuery.MatchString(a) && !isTaskID(a) && refID(a) == "" {
			return nil, "", false
		}
	}
	return rest, list, true
}

func pickOpenMany(c *ticktick.Client, refs []string, list string) ([]ticktick.Task, error) {
	tasks, err := c.AllOpenTasks()
	if err != nil {
		return nil, err
	}
	if tasks, err = inList(c, tasks, list); err != nil {
		return nil, err
	}
	names := listNames(c)
	seen := map[string]bool{}
	var out []ticktick.Task
	for _, r := range refs {
		if id := refID(r); id != "" {
			r = id
		}
		t, err := pickTask(tasks, r, names)
		if err != nil {
			return nil, err
		}
		if !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// pickMoveMany finds open tasks like pickOpenMany; an id that is not open may
// also be a done or won't-do task (numbers and titles match open tasks only).
func pickMoveMany(c *ticktick.Client, refs []string, list string) ([]ticktick.Task, error) {
	open, err := c.AllOpenTasks()
	if err != nil {
		return nil, err
	}
	if open, err = inList(c, open, list); err != nil {
		return nil, err
	}
	names := listNames(c)
	pid := ""
	if strings.TrimSpace(list) != "" {
		if pid, err = resolveListLoose(c, list); err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	var out []ticktick.Task
	for _, r := range refs {
		if id := refID(r); id != "" {
			r = id
		}
		t, err := pickTask(open, r, names)
		if err != nil && isTaskID(strings.TrimSpace(r)) {
			ct, cerr := c.TaskByID(strings.TrimSpace(r))
			if cerr == nil && ct.ID != "" && ct.Done() && (pid == "" || ct.ProjectID == pid) {
				t, err = ct, nil
			}
		}
		if err != nil {
			return nil, err
		}
		if !seen[t.ID] {
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// everyTaskIn returns every task in a list: open, done and won't do.
func everyTaskIn(c *ticktick.Client, list string) ([]ticktick.Task, error) {
	pid, err := resolveListLoose(c, list)
	if err != nil {
		return nil, err
	}
	open, err := c.AllOpenTasks()
	if err != nil {
		return nil, err
	}
	done, err := c.ProjectCompletedTasks(pid)
	if err != nil {
		return nil, fmt.Errorf("read done tasks: %w", err)
	}
	wont, err := c.AccountAbandonedTasks()
	if err != nil {
		return nil, fmt.Errorf("read won't-do tasks: %w", err)
	}
	seen := map[string]bool{}
	var out []ticktick.Task
	for _, group := range [][]ticktick.Task{open, done, wont} {
		for _, t := range group {
			if t.ProjectID == pid && t.Deleted.Int() == 0 && !seen[t.ID] {
				seen[t.ID] = true
				out = append(out, t)
			}
		}
	}
	return out, nil
}

func byProject(ts []ticktick.Task) map[string][]string {
	out := map[string][]string{}
	for _, t := range ts {
		out[t.ProjectID] = append(out[t.ProjectID], t.ID)
	}
	return out
}

// cmdBulk: ttcli done|wontdo|rm N N N [-p LIST]. All tasks are found before anything changes.
func cmdBulk(verb string, args []string) error {
	refs, list, _ := bulkRefs(args)
	c, err := client()
	if err != nil {
		return err
	}
	ts, err := pickOpenMany(c, refs, list)
	if err != nil {
		return fmt.Errorf("%v\nnothing changed", err)
	}
	var plain []ticktick.Task
	for _, t := range ts {
		if verb == "done" && strings.TrimSpace(t.RepeatFlag) != "" {
			if err := c.CompleteTaskOccurrence(t.ProjectID, t.ID); err != nil {
				return err
			}
			fmt.Printf("✓ done (this time; it repeats): %s\n", t.Title)
			continue
		}
		plain = append(plain, t)
	}
	for pid, ids := range byProject(plain) {
		switch verb {
		case "done":
			err = c.CompleteTasks(pid, ids)
		case "wontdo":
			err = c.AbandonTasks(pid, ids)
		default:
			err = c.TrashTasks(pid, ids)
		}
		if err != nil {
			return err
		}
	}
	word := map[string]string{"done": "done", "wontdo": "won't do", "rm": "to the trash"}[verb]
	for _, t := range plain {
		fmt.Printf("✓ %s: %s\n", word, t.Title)
	}
	closedBy := byProject(plain)
	for pid := range byProject(ts) {
		autoRenumberAfterClose(c, pid, closedBy[pid])
	}
	return nil
}

// ttcli move N N [-p FROM] --to LIST
func cmdMove(args []string) error {
	to := ""
	all := false
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--all" {
			all = true
			continue
		}
		if args[i] == "--to" {
			if i+1 >= len(args) {
				return fmt.Errorf("--to needs a list")
			}
			i++
			to = args[i]
			continue
		}
		rest = append(rest, args[i])
	}
	usage := fmt.Errorf("usage: ttcli move <number|id>... [-p FROM] --to LIST   |   ttcli move --all -p FROM --to LIST")
	var refs []string
	var list string
	if all {
		l, extra, err := takeListFlag(rest)
		if err != nil || l == "" || len(extra) > 0 || to == "" {
			return usage
		}
		list = l
	} else {
		r, l, ok := bulkRefs(rest)
		if to == "" || !ok {
			return usage
		}
		refs, list = r, l
	}
	c, err := client()
	if err != nil {
		return err
	}
	dest, err := resolveListLoose(c, to)
	if err != nil {
		return err
	}
	var ts []ticktick.Task
	if all {
		ts, err = everyTaskIn(c, list)
	} else {
		ts, err = pickMoveMany(c, refs, list)
	}
	if err != nil {
		return fmt.Errorf("%v\nnothing changed", err)
	}
	if len(ts) == 0 {
		fmt.Println("nothing to move")
		return nil
	}
	for pid, ids := range byProject(ts) {
		if pid == dest {
			continue
		}
		if _, err := c.MoveTasks(ids, pid, dest); err != nil {
			return err
		}
	}
	// a moved "[3] x" would push into slot 3 of the new list: it goes to the end instead
	bare := map[string]string{}
	for _, t := range ts {
		if t.ProjectID != dest && !t.Done() && titleNum(t.Title) != "" {
			bare[t.ID] = strings.TrimSpace(titleNumber.ReplaceAllString(t.Title, ""))
		}
	}
	if _, err := c.RetitleTasks(dest, bare); err != nil {
		fmt.Fprintf(os.Stderr, "moved, but could not drop the old numbers: %v\n", err)
	}
	for _, t := range ts {
		state := ""
		switch {
		case t.WontDo():
			state = " (won't do, kept)"
		case t.Done():
			state = " (done, date kept)"
		}
		fmt.Printf("✓ moved to %s: %s%s\n", to, t.Title, state)
	}
	autoRenumber(c, dest)
	for pid := range byProject(ts) {
		if pid != dest {
			autoRenumber(c, pid)
		}
	}
	return nil
}

// ttcli habits delete NAME [--yes]
func habitDelete(c *ticktick.Client, h ticktick.Habit, yes bool) error {
	if !yes {
		fmt.Printf("would delete the habit %q and its %d check-ins FOREVER. Nothing changed. Add --yes to do it.\n", h.Name, h.TotalCheckIns.Int())
		return nil
	}
	if err := c.DeleteHabit(h.ID); err != nil {
		return err
	}
	fmt.Printf("✓ habit deleted: %s\n", h.Name)
	return nil
}

func focusTitle(r ticktick.FocusRecord) string {
	if len(r.Tasks) > 0 && strings.TrimSpace(r.Tasks[0].Title) != "" {
		return r.Tasks[0].Title
	}
	if n := strings.TrimSpace(r.Note); n != "" {
		return n
	}
	return "(no task)"
}

// ttcli focus records [DATE] | ttcli focus rename ID "title"
func cmdFocusRecords(args []string) error {
	c, err := client()
	if err != nil {
		return err
	}
	now := time.Now()
	if args[0] == "records" {
		day := now
		if len(args) > 1 {
			if day, err = parseDayArg(args[1], now); err != nil {
				return err
			}
		}
		start, end := ticktick.LocalDayBounds(day)
		recs, err := c.FocusForRange(start, end)
		if err != nil {
			return err
		}
		sort.Slice(recs, func(i, j int) bool { return recs[i].StartTime < recs[j].StartTime })
		fmt.Printf("focus %s: %d record(s)\n", day.Format("02/01/2006"), len(recs))
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		for _, r := range recs {
			fmt.Fprintf(w, "  %s-%s\t%s\t%s\n", localClock(r.StartTime, time.Local), localClock(r.EndTime, time.Local), r.ID, focusTitle(r))
		}
		return w.Flush()
	}
	if len(args) != 3 {
		return fmt.Errorf(`usage: ttcli focus rename <record-id> "new title"   (ids: ttcli focus records [DATE])`)
	}
	recs, err := c.FocusForRange(now.AddDate(0, 0, -60), now.Add(time.Hour))
	if err != nil {
		return err
	}
	var hit []ticktick.FocusRecord
	for _, r := range recs {
		if r.ID == args[1] || (len(args[1]) >= 6 && strings.HasPrefix(r.ID, args[1])) {
			hit = append(hit, r)
		}
	}
	if len(hit) != 1 {
		return fmt.Errorf("%d focus records match %q in the last 60 days (see: ttcli focus records DATE)", len(hit), args[1])
	}
	if err := c.UpdatePomodoroTitle(hit[0], args[2]); err != nil {
		return err
	}
	fmt.Printf("✓ focus record renamed: %q -> %q\n", focusTitle(hit[0]), args[2])
	return nil
}

// orderFlags: --before X | --after X | --first | --last
func orderFlags(args []string) (name, where, other string, err error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--before", "--after":
			if i+1 >= len(args) {
				return "", "", "", fmt.Errorf("%s needs a name", args[i])
			}
			where, other = args[i], args[i+1]
			i++
		case "--first", "--last":
			where = args[i]
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) == 0 || where == "" {
		return "", "", "", fmt.Errorf("usage: ... order NAME --before X | --after X | --first | --last")
	}
	return strings.Join(rest, " "), where, other, nil
}

// placeInOrder moves id to its new spot in ids.
func placeInOrder(ids []string, id, where, other string) ([]string, error) {
	var out []string
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	switch where {
	case "--first":
		return append([]string{id}, out...), nil
	case "--last":
		return append(out, id), nil
	}
	for i, x := range out {
		if x == other {
			if where == "--after" {
				i++
			}
			return append(out[:i], append([]string{id}, out[i:]...)...), nil
		}
	}
	return nil, fmt.Errorf("the other one is not in the same folder")
}

// reorderValues gives the new order the same sort values the items had (sorted);
// if two are equal, evenly spaced ones instead.
func reorderValues(old []int64) []int64 {
	vals := append([]int64{}, old...)
	sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
	for i := 1; i < len(vals); i++ {
		if vals[i] == vals[i-1] {
			for k := range vals {
				vals[k] = vals[0] + int64(k)*(1<<26)
			}
			break
		}
	}
	return vals
}

// ttcli project order LIST --after OTHER
func cmdProjectOrder(args []string) error {
	name, where, other, err := orderFlags(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	ps, err := c.ListProjects()
	if err != nil {
		return err
	}
	id, err := resolveListLoose(c, name)
	if err != nil {
		return err
	}
	otherID := ""
	if other != "" {
		if otherID, err = resolveListLoose(c, other); err != nil {
			return err
		}
	}
	var group string
	for _, p := range ps {
		if p.ID == id {
			group = p.GroupID
		}
	}
	var before []ticktick.Project
	for _, p := range ps {
		if p.GroupID == group {
			before = append(before, p)
		}
	}
	sort.SliceStable(before, func(i, j int) bool { return before[i].SortOrder < before[j].SortOrder })
	byID := map[string]ticktick.Project{}
	var ids []string
	for _, p := range before {
		byID[p.ID] = p
		ids = append(ids, p.ID)
	}
	order, err := placeInOrder(ids, id, where, otherID)
	if err != nil {
		return fmt.Errorf("%v (move it first: ttcli project move LIST --folder F)", err)
	}
	olds := make([]int64, len(before))
	for i, p := range before {
		olds[i] = p.SortOrder
	}
	vals := reorderValues(olds)
	after := make([]ticktick.Project, len(order))
	for i, x := range order {
		after[i] = byID[x]
		after[i].SortOrder = vals[i]
	}
	place := ticktick.PlacementFromProjects(before, after, id)
	if !place.Active() {
		fmt.Println("already there")
		return nil
	}
	if err := c.ApplyProjectOrders(place); err != nil {
		return err
	}
	fmt.Printf("✓ %s moved (%s %s)\n", byID[id].Name, strings.TrimPrefix(where, "--"), other)
	return nil
}

// ttcli folder order NAME --after OTHER
func cmdFolderOrder(args []string) error {
	name, where, other, err := orderFlags(args)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	gs, err := c.ListProjectGroups()
	if err != nil {
		return err
	}
	g, err := c.ResolveProjectGroup(name)
	if err != nil {
		return err
	}
	otherID := ""
	if other != "" {
		og, err := c.ResolveProjectGroup(other)
		if err != nil {
			return err
		}
		otherID = og.ID
	}
	var before []ticktick.ProjectGroup
	for _, x := range gs {
		if x.Deleted == 0 {
			before = append(before, x)
		}
	}
	sort.SliceStable(before, func(i, j int) bool { return before[i].SortOrder < before[j].SortOrder })
	byID := map[string]ticktick.ProjectGroup{}
	var ids []string
	for _, x := range before {
		byID[x.ID] = x
		ids = append(ids, x.ID)
	}
	order, err := placeInOrder(ids, g.ID, where, otherID)
	if err != nil {
		return err
	}
	olds := make([]int64, len(before))
	for i, g := range before {
		olds[i] = g.SortOrder
	}
	vals := reorderValues(olds)
	after := make([]ticktick.ProjectGroup, len(order))
	for i, x := range order {
		after[i] = byID[x]
		after[i].SortOrder = vals[i]
	}
	place := ticktick.PlacementFromGroups(before, after, g.ID)
	if !place.Active() {
		fmt.Println("already there")
		return nil
	}
	if err := c.ApplyGroupOrders(place); err != nil {
		return err
	}
	fmt.Printf("✓ folder %s moved (%s %s)\n", g.Name, strings.TrimPrefix(where, "--"), other)
	return nil
}

// ---- date undo: the task as it was before the last date change

func lastDateFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	return filepath.Join(dir, "ttcli", "last-date.json")
}

func rememberDate(t ticktick.Task) {
	b, err := json.Marshal(t)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(lastDateFile()), 0o700)
	_ = os.WriteFile(lastDateFile(), b, 0o600)
}

// ttcli due --undo
func cmdDueUndo() error {
	b, err := os.ReadFile(lastDateFile())
	if err != nil {
		return fmt.Errorf("no date change to undo")
	}
	var t ticktick.Task
	if err := json.Unmarshal(b, &t); err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	if err := c.RestoreTaskDue(t); err != nil {
		return err
	}
	_ = os.Remove(lastDateFile())
	fmt.Printf("✓ date back to %s: %s\n", dueLabel(t.DueDate, t.IsAllDay, time.Local), t.Title)
	return nil
}

// ---- doctor: broken subtask links

func cmdDoctor(args []string) error {
	yes := len(args) > 0 && (args[0] == "--yes" || args[0] == "-y")
	c, err := client()
	if err != nil {
		return err
	}
	tasks, err := c.AllOpenTasks()
	if err != nil {
		return err
	}
	open := map[string]ticktick.Task{}
	for _, t := range tasks {
		open[t.ID] = t
	}
	names := listNames(c)
	var unknown []string
	for _, t := range tasks {
		for _, id := range t.ChildIDs {
			if _, ok := open[id]; !ok {
				unknown = append(unknown, id)
			}
		}
		if t.ParentID != "" {
			if _, ok := open[t.ParentID]; !ok {
				unknown = append(unknown, t.ParentID)
			}
		}
	}
	found, missing := c.ClassifyTaskIDs(unknown)
	known := map[string]ticktick.Task{}
	for _, t := range found {
		known[t.ID] = t
	}
	for id, t := range open {
		known[id] = t
	}
	gone := map[string]bool{}
	for _, id := range missing {
		gone[id] = true
	}
	stale, dead, loose := map[string][]string{}, map[string][]string{}, map[string][]string{}
	var orphans []ticktick.TaskParentLink
	problems := 0
	for _, t := range tasks {
		for _, id := range t.ChildIDs {
			if gone[id] {
				dead[t.ID] = append(dead[t.ID], id)
				problems++
				fmt.Printf("  %s: lists a subtask that no longer exists (%s)\n", t.Title, id)
			} else if ch, ok := known[id]; ok && ch.ParentID == "" {
				loose[t.ID] = append(loose[t.ID], id)
				problems++
				fmt.Printf("  %s: lists %q, which is a normal task now (%s)\n", t.Title, ch.Title, names[ch.ProjectID])
			} else if ok && ch.ParentID != t.ID {
				stale[t.ID] = append(stale[t.ID], id)
				problems++
				fmt.Printf("  %s: lists %q, which belongs to another task now\n", t.Title, ch.Title)
			}
		}
		if t.ParentID != "" && gone[t.ParentID] {
			orphans = append(orphans, ticktick.TaskParentLink{TaskID: t.ID, OldParentID: t.ParentID})
			problems++
			fmt.Printf("  %s: its parent task no longer exists\n", t.Title)
		}
	}
	if problems == 0 {
		fmt.Printf("✓ %d open tasks, no broken subtask links\n", len(tasks))
		return nil
	}
	if !yes {
		fmt.Printf("%d problem(s). Nothing changed. Run ttcli doctor --yes to repair (titles and notes are not touched).\n", problems)
		return nil
	}
	for p, ids := range stale {
		if err := c.ForgetStaleChildIDs(p, ids); err != nil {
			return err
		}
	}
	for p, ids := range dead {
		if err := c.DropMissingChildIDs(p, ids); err != nil {
			return err
		}
	}
	for p, ids := range loose {
		if err := c.DetachListedChildren(p, ids); err != nil {
			return err
		}
	}
	if len(orphans) > 0 {
		if _, err := c.MakeTasksNormal(orphans); err != nil {
			return err
		}
	}
	// check again instead of trusting the calls
	fmt.Println("checking again:")
	return cmdDoctor(nil)
}
