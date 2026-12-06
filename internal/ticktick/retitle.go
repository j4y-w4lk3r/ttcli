package ticktick

// retitle.go (06/12/2026): rename many tasks of one list in one batch call.

import (
	"encoding/json"
	"fmt"
)

// RetitleTasks sets new titles (task id -> title) on open tasks of one list.
// Only the title changes; every other field is sent back as TickTick gave it.
func (c *Client) RetitleTasks(projectID string, titles map[string]string) (int, error) {
	if len(titles) == 0 {
		return 0, nil
	}
	raw, err := c.GetRaw("/api/v2/project/" + projectID + "/tasks")
	if err != nil {
		return 0, err
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		return 0, err
	}
	var targets []map[string]any
	for _, t := range items {
		id, _ := t["id"].(string)
		if title, ok := titles[id]; ok {
			t["title"] = title
			targets = append(targets, t)
		}
	}
	if len(targets) != len(titles) {
		return 0, fmt.Errorf("found %d of %d tasks to rename; the list changed, nothing renamed", len(targets), len(titles))
	}
	done := 0
	for start := 0; start < len(targets); start += 50 {
		end := start + 50
		if end > len(targets) {
			end = len(targets)
		}
		if err := c.patchTasks(targets[start:end]); err != nil {
			return done, err
		}
		done = end
	}
	return done, nil
}
