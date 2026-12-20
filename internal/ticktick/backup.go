package ticktick

// backup.go (20/12/2026, [77]): everything a full backup needs, read strictly.
// SnapshotProject forgives a failed sub-request (it runs just before a delete);
// a backup that silently lacks the completed tasks is worse than one that fails.

import (
	"encoding/json"
	"fmt"
)

// AccountBackup is every list with its tasks, plus the raw account objects.
type AccountBackup struct {
	Lists   []ProjectSnapshot // Inbox first, then every list (closed ones too)
	Folders json.RawMessage   // /api/v2/projectGroups
	Focus   json.RawMessage   // every focus record
	Habits  json.RawMessage   // /api/v2/habits
}

// BackupAccount reads the whole account. Any failed request is an error.
// progress (may be nil) is called with each list name before it is read.
func (c *Client) BackupAccount(progress func(name string)) (*AccountBackup, error) {
	raw, err := c.GetRaw("/api/v2/projects")
	if err != nil {
		return nil, fmt.Errorf("lists: %w", err)
	}
	var projects []map[string]any
	if err := json.Unmarshal(raw, &projects); err != nil {
		return nil, fmt.Errorf("lists: %w", err)
	}
	inbox, err := c.InboxID()
	if err != nil {
		return nil, fmt.Errorf("inbox id: %w", err)
	}
	if inbox != "" {
		projects = append([]map[string]any{{"id": inbox, "name": "Inbox"}}, projects...)
	}
	abandoned, err := c.AccountAbandonedTasks()
	if err != nil {
		return nil, fmt.Errorf("won't-do tasks: %w", err)
	}
	trashed, err := c.AccountTrashTasks()
	if err != nil {
		return nil, fmt.Errorf("trash: %w", err)
	}
	out := &AccountBackup{}
	for _, p := range projects {
		id, _ := p["id"].(string)
		name, _ := p["name"].(string)
		if id == "" {
			continue
		}
		if progress != nil {
			progress(name)
		}
		tasks, err := c.rawProjectTasks(id)
		if err != nil {
			return nil, fmt.Errorf("list %q: %w", name, err)
		}
		completed, err := c.ProjectCompletedTasks(id)
		if err != nil {
			return nil, fmt.Errorf("list %q, completed tasks: %w", name, err)
		}
		tasks = mergeRawTasks(tasks, completed)
		tasks = mergeRawTasks(tasks, tasksInProject(abandoned, id))
		tasks = mergeRawTasks(tasks, tasksInProject(trashed, id))
		out.Lists = append(out.Lists, ProjectSnapshot{Project: p, Tasks: tasks})
	}
	if out.Folders, err = c.GetRaw("/api/v2/projectGroups"); err != nil {
		return nil, fmt.Errorf("folders: %w", err)
	}
	// One request returns the whole focus history (checked 20/12/2026: 5066 records).
	if out.Focus, err = c.GetRaw("/api/v2/pomodoros?from=0&to=4102444800000"); err != nil {
		return nil, fmt.Errorf("focus records: %w", err)
	}
	if out.Habits, err = c.GetRaw("/api/v2/habits"); err != nil {
		return nil, fmt.Errorf("habits: %w", err)
	}
	return out, nil
}
