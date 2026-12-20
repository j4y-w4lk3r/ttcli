package main

// task_lookup.go (06/12/2026): find a task the way a person names it, by its
// number ("[56]" or "56"), its id, or (part of) its title.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

var taskNumberQuery = regexp.MustCompile(`^\[?(\d+[a-z]?)\]?$`)
var titleNumber = regexp.MustCompile(`^\[(\d+[a-z]?)\]\s*`)
var idInText = regexp.MustCompile(`(?:^|[^0-9a-f])([0-9a-f]{24})(?:$|[^0-9a-f])`)

// refID returns the task id inside a pasted "title · list · id" reference, or "".
func refID(q string) string {
	if m := idInText.FindStringSubmatch(q); m != nil {
		return m[1]
	}
	return ""
}

func isTaskID(s string) bool {
	if len(s) < 20 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// titleNum returns the "[N]" number at the start of a title, or "".
func titleNum(title string) string {
	if m := titleNumber.FindStringSubmatch(title); m != nil {
		return m[1]
	}
	return ""
}

// pickTask chooses one task from a set: by id, by number, by exact title, by part of the title.
func pickTask(tasks []ticktick.Task, query string, names map[string]string) (ticktick.Task, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return ticktick.Task{}, fmt.Errorf("which task? give its number, id or title")
	}
	var hits []ticktick.Task
	if id := refID(q); id != "" && !isTaskID(q) {
		q = id
	}
	if isTaskID(q) {
		for _, t := range tasks {
			if t.ID == q {
				return t, nil
			}
		}
	}
	if m := taskNumberQuery.FindStringSubmatch(q); m != nil {
		for _, t := range tasks {
			if titleNum(t.Title) == m[1] {
				hits = append(hits, t)
			}
		}
	}
	if len(hits) == 0 {
		for _, t := range tasks {
			if strings.EqualFold(strings.TrimSpace(t.Title), q) {
				hits = append(hits, t)
			}
		}
	}
	if len(hits) == 0 {
		lq := strings.ToLower(q)
		for _, t := range tasks {
			if strings.Contains(strings.ToLower(t.Title), lq) {
				hits = append(hits, t)
			}
		}
	}
	switch len(hits) {
	case 0:
		return ticktick.Task{}, fmt.Errorf("no task matches %q", q)
	case 1:
		return hits[0], nil
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Title < hits[j].Title })
	var lines []string
	for i, t := range hits {
		if i == 10 {
			lines = append(lines, fmt.Sprintf("… and %d more", len(hits)-10))
			break
		}
		lines = append(lines, fmt.Sprintf("%s  %s  (%s)", t.ID, t.Title, names[t.ProjectID]))
	}
	return ticktick.Task{}, fmt.Errorf("%d tasks match %q; add -p LIST (each list has its own numbers) or use the id:\n  %s", len(hits), q, strings.Join(lines, "\n  "))
}

// takeListFlag pulls "-p LIST" / "--list LIST" out of args.
func takeListFlag(args []string) (string, []string, error) {
	list := ""
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "-p" || args[i] == "--list" {
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("%s needs a list name", args[i])
			}
			i++
			list = args[i]
			continue
		}
		rest = append(rest, args[i])
	}
	return list, rest, nil
}

// inList keeps the tasks of one list ("" keeps all).
func inList(c *ticktick.Client, tasks []ticktick.Task, list string) ([]ticktick.Task, error) {
	if strings.TrimSpace(list) == "" {
		return tasks, nil
	}
	pid, err := resolveListLoose(c, list)
	if err != nil {
		return nil, err
	}
	var out []ticktick.Task
	for _, t := range tasks {
		if t.ProjectID == pid {
			out = append(out, t)
		}
	}
	return out, nil
}

// openTask finds an open task anywhere.
func openTask(c *ticktick.Client, query string) (ticktick.Task, error) {
	return openTaskIn(c, query, "")
}

// openTaskIn finds an open task, only in list when list is set.
func openTaskIn(c *ticktick.Client, query, list string) (ticktick.Task, error) {
	if id := refID(query); id != "" {
		query = id
	}
	if isTaskID(strings.TrimSpace(query)) {
		if t, err := c.TaskByID(strings.TrimSpace(query)); err == nil {
			return t, nil
		}
	}
	tasks, err := c.AllOpenTasks()
	if err != nil {
		return ticktick.Task{}, err
	}
	if tasks, err = inList(c, tasks, list); err != nil {
		return ticktick.Task{}, err
	}
	return pickTask(tasks, query, listNames(c))
}

// listNames maps list id to name ("" if the lists can't be read).
func listNames(c *ticktick.Client) map[string]string {
	out := map[string]string{}
	if ps, err := c.ListProjects(); err == nil {
		for _, p := range ps {
			out[p.ID] = p.Name
		}
	}
	if id, err := c.InboxID(); err == nil && id != "" {
		out[id] = "Inbox"
	}
	return out
}

// resolveListLoose: an exact list name or id, else the one list whose name contains the text ("uni").
func resolveListLoose(c *ticktick.Client, list string) (string, error) {
	if pid, err := c.ResolveProject(list); err == nil {
		return pid, nil
	}
	ps, err := c.ListProjects()
	if err != nil {
		return "", err
	}
	q := strings.ToLower(strings.TrimSpace(list))
	var hits []ticktick.Project
	for _, p := range ps {
		if strings.Contains(strings.ToLower(p.Name), q) {
			hits = append(hits, p)
		}
	}
	if len(hits) == 1 {
		return hits[0].ID, nil
	}
	if len(hits) == 0 {
		return "", fmt.Errorf("no list named like %q (see: ttcli ls)", list)
	}
	var names []string
	for _, p := range hits {
		names = append(names, p.Name)
	}
	return "", fmt.Errorf("%q fits several lists: %s", list, strings.Join(names, ", "))
}

// cachedOpenTask finds a task in the cached open-task list (no network).
func cachedOpenTask(c *ticktick.Client, query string) (ticktick.Task, bool) {
	if c == nil {
		return ticktick.Task{}, false
	}
	tasks, _, ok := ticktick.NewRepository(c).CachedOpenTasks()
	if !ok {
		return ticktick.Task{}, false
	}
	if id := refID(query); id != "" {
		query = id
	}
	query = strings.TrimSpace(query)
	for _, t := range tasks {
		if t.ID == query {
			return t, true
		}
	}
	t, err := pickTask(tasks, query, map[string]string{})
	return t, err == nil
}
