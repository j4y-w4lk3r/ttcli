package ticktick

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

type batchProjectGroupPayload struct {
	Add    []any    `json:"add"`
	Update []any    `json:"update"`
	Delete []string `json:"delete"`
}

type batchProjectPayload struct {
	Add    []any    `json:"add"`
	Update []any    `json:"update"`
	Delete []string `json:"delete"`
}

// ResolveProjectGroup finds a folder by exact name (case-insensitive) or id.
func (c *Client) ResolveProjectGroup(q string) (ProjectGroup, error) {
	gs, err := c.ListProjectGroups()
	if err != nil {
		return ProjectGroup{}, err
	}
	for _, g := range gs {
		if g.ID == q || strings.EqualFold(g.Name, q) {
			return g, nil
		}
	}
	return ProjectGroup{}, fmt.Errorf("no folder matching %q (try `ttcli ls --tree`)", q)
}

// CreateProjectGroup adds a new folder.
func (c *Client) CreateProjectGroup(name string) (string, error) {
	id := generateID()
	payload := batchProjectGroupPayload{
		Add: []any{map[string]any{
			"id":        id,
			"name":      name,
			"list_type": "group",
		}},
		Update: []any{},
		Delete: []string{},
	}
	b, _ := json.Marshal(payload)
	rb, err := c.do(http.MethodPost, "/api/v2/batch/projectGroup", b)
	if err != nil {
		return "", err
	}
	got, err := canonicalID(rb, id)
	if err != nil {
		return got, err
	}
	if got == "" {
		return id, nil
	}
	return got, nil
}

// RenameProjectGroup renames a folder.
func (c *Client) RenameProjectGroup(groupRef, newName string) error {
	g, err := c.ResolveProjectGroup(groupRef)
	if err != nil {
		return err
	}
	payload := batchProjectGroupPayload{
		Update: []any{map[string]any{
			"id":        g.ID,
			"name":      newName,
			"list_type": "group",
		}},
		Add:    []any{},
		Delete: []string{},
	}
	b, _ := json.Marshal(payload)
	_, err = c.do(http.MethodPost, "/api/v2/batch/projectGroup", b)
	return err
}

// DeleteProjectGroup removes a folder (lists inside become ungrouped).
func (c *Client) DeleteProjectGroup(groupRef string) error {
	g, err := c.ResolveProjectGroup(groupRef)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]any{"delete": []string{g.ID}})
	_, err = c.do(http.MethodPost, "/api/v2/batch/projectGroup", b)
	return err
}

// GetProject returns the full project record for updates.
func (c *Client) GetProject(projectRef string) (map[string]any, error) {
	pid, err := c.ResolveProject(projectRef)
	if err != nil {
		return nil, err
	}
	ps, err := c.ListProjects()
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.ID == pid {
			b, _ := json.Marshal(p)
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				return nil, err
			}
			// ListProjects is a subset; fetch raw list for full fields.
			raw, err := c.GetRaw("/api/v2/projects")
			if err != nil {
				return m, nil
			}
			var all []map[string]any
			if json.Unmarshal(raw, &all) == nil {
				for _, item := range all {
					if id, _ := item["id"].(string); id == pid {
						return item, nil
					}
				}
			}
			return m, nil
		}
	}
	return nil, fmt.Errorf("project %q not found", projectRef)
}

// CreateProject adds a new list.
func (c *Client) CreateProject(name, folder, color, kind string) (string, error) {
	id := generateID()
	item := map[string]any{
		"id":       id,
		"name":     name,
		"viewMode": "list",
		"kind":     "TASK",
	}
	if kind != "" {
		item["kind"] = strings.ToUpper(kind)
	}
	if color != "" {
		item["color"] = color
	}
	if folder != "" {
		if strings.EqualFold(folder, "none") || folder == "-" {
			item["groupId"] = "NONE"
		} else {
			g, err := c.ResolveProjectGroup(folder)
			if err != nil {
				return "", err
			}
			item["groupId"] = g.ID
		}
	}
	payload := batchProjectPayload{Add: []any{item}, Update: []any{}, Delete: []string{}}
	b, _ := json.Marshal(payload)
	rb, err := c.do(http.MethodPost, "/api/v2/batch/project", b)
	if err != nil {
		return "", err
	}
	return canonicalID(rb, id)
}

// RenameProject renames a list.
func (c *Client) RenameProject(projectRef, newName string) error {
	proj, err := c.GetProject(projectRef)
	if err != nil {
		return err
	}
	proj["name"] = newName
	return c.updateProject(proj)
}

// MoveProject moves a list into a folder (or ungrouped with folder "none").
func (c *Client) MoveProject(projectRef, folder string) error {
	proj, err := c.GetProject(projectRef)
	if err != nil {
		return err
	}
	if strings.EqualFold(folder, "none") || folder == "-" || folder == "" {
		proj["groupId"] = "NONE"
	} else {
		g, err := c.ResolveProjectGroup(folder)
		if err != nil {
			return err
		}
		proj["groupId"] = g.ID
	}
	return c.updateProject(proj)
}

// DeleteProject removes a list.
func (c *Client) DeleteProject(projectRef string) error {
	pid, err := c.ResolveProject(projectRef)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]any{"delete": []string{pid}})
	_, err = c.do(http.MethodPost, "/api/v2/batch/project", b)
	return err
}

// ApplyProjectOrders writes sidebar positions. TickTick stores that order on
// each list as sortOrder, and the folder as groupId.
func (c *Client) ApplyProjectOrders(place ProjectPlacement) error {
	if !place.Active() {
		return fmt.Errorf("nothing to reorder")
	}
	raw, err := c.GetRaw("/api/v2/projects")
	if err != nil {
		return err
	}
	var all []map[string]any
	if err := json.Unmarshal(raw, &all); err != nil {
		return err
	}
	byID := make(map[string]map[string]any, len(all))
	for _, item := range all {
		id, _ := item["id"].(string)
		if id != "" {
			byID[id] = item
		}
	}
	ids := make([]string, 0, len(place.Orders))
	for id := range place.Orders {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	update := make([]any, 0, len(ids))
	for _, id := range ids {
		item, ok := byID[id]
		if !ok {
			return fmt.Errorf("list %s not found", id)
		}
		item["sortOrder"] = place.Orders[id]
		if place.SetGroup && id == place.MovedID {
			item["groupId"] = place.GroupID
		}
		update = append(update, item)
	}
	payload := batchProjectPayload{Update: update, Add: []any{}, Delete: []string{}}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.do(http.MethodPost, "/api/v2/batch/project", b)
	return err
}

// ApplyGroupOrders writes folder sidebar positions.
func (c *Client) ApplyGroupOrders(place GroupPlacement) error {
	if !place.Active() {
		return fmt.Errorf("nothing to reorder")
	}
	groups, err := c.ListProjectGroups()
	if err != nil {
		return err
	}
	byID := make(map[string]ProjectGroup, len(groups))
	for _, group := range groups {
		byID[group.ID] = group
	}
	ids := make([]string, 0, len(place.Orders))
	for id := range place.Orders {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	update := make([]any, 0, len(ids))
	for _, id := range ids {
		group, ok := byID[id]
		if !ok {
			return fmt.Errorf("folder %s not found", id)
		}
		update = append(update, map[string]any{
			"id":        group.ID,
			"name":      group.Name,
			"sortOrder": place.Orders[id],
			"list_type": "group",
		})
	}
	payload := batchProjectGroupPayload{Update: update, Add: []any{}, Delete: []string{}}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = c.do(http.MethodPost, "/api/v2/batch/projectGroup", b)
	return err
}

func (c *Client) updateProject(proj map[string]any) error {
	id, _ := proj["id"].(string)
	if id == "" {
		return fmt.Errorf("project has no id")
	}
	payload := batchProjectPayload{Update: []any{proj}, Add: []any{}, Delete: []string{}}
	b, _ := json.Marshal(payload)
	_, err := c.do(http.MethodPost, "/api/v2/batch/project", b)
	return err
}

// TaskEdit holds optional task field updates.
type TaskEdit struct {
	Title    *string
	Content  *string
	Priority *int
	Project  string // move to list
	// 06/12/2026: planned focus and date, set only when not nil / true
	FocusPlan *TaskFocusPlan
	Schedule  *TaskSchedule
	ClearDue  bool
	// [125]: repeat and reminders. A new date keeps the old reminders unless the
	// schedule brings its own or ClearReminder is set.
	Recurrence      *TaskRecurrence
	ClearRecurrence bool
	ClearReminder   bool
}

// EditTask updates a task by id or title search.
func (c *Client) EditTask(query string, edit TaskEdit) error {
	var task map[string]any
	var err error
	if looksLikeTaskID(query) {
		task, err = c.FindTaskByID(query)
	} else {
		task, err = c.FindTask(query)
	}
	if err != nil {
		return err
	}
	if edit.Title != nil {
		task["title"] = *edit.Title
	}
	if edit.Content != nil {
		task["content"] = *edit.Content
	}
	if edit.Priority != nil {
		task["priority"] = *edit.Priority
	}
	changed := edit.Title != nil || edit.Content != nil || edit.Priority != nil
	if edit.ClearDue {
		clearScheduleOnMap(task)
		changed = true
	} else if edit.Schedule != nil && edit.Schedule.HasDue {
		oldReminder, oldReminders := task["reminder"], task["reminders"]
		if err := applyScheduleToMap(task, *edit.Schedule); err != nil {
			return err
		}
		if !edit.Schedule.HasReminder && !edit.ClearReminder {
			task["reminder"], task["reminders"] = oldReminder, oldReminders
		}
		changed = true
	}
	if edit.ClearReminder {
		task["reminder"] = ""
		task["reminders"] = []any{}
		changed = true
	}
	if edit.Recurrence != nil || edit.ClearRecurrence {
		if edit.Recurrence != nil {
			start, _ := task["startDate"].(string)
			due, _ := task["dueDate"].(string)
			if start == "" && due == "" {
				return fmt.Errorf("a repeat needs a date: add -d DATE")
			}
		}
		if err := applyRecurrenceToMap(task, edit.Recurrence, edit.ClearRecurrence); err != nil {
			return err
		}
		changed = true
	}
	if edit.FocusPlan != nil {
		if err := applyFocusPlanToMap(task, edit.FocusPlan); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		if err := c.patchTaskMap(task); err != nil {
			return err
		}
	}
	// Move last, from a fresh copy: a move used to return early and drop the other edits.
	if edit.Project != "" {
		toPID, err := c.ResolveProject(edit.Project)
		if err != nil {
			return err
		}
		fromPID, _ := task["projectId"].(string)
		if fromPID != toPID {
			if changed {
				id, _ := task["id"].(string)
				if task, err = c.FindTaskByID(id); err != nil {
					return err
				}
			}
			_, err := c.moveTaskMap(task, fromPID, edit.Project)
			return err
		}
	}
	return nil
}

func looksLikeTaskID(s string) bool {
	return len(s) >= 20 && !strings.Contains(s, " ")
}
