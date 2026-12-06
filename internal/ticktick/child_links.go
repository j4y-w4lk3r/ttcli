package ticktick

// child_links.go (06/12/2026): a parent that still lists children which exist but
// have no parent of their own (they were moved out). ForgetStaleChildIDs only
// handles children with another parent, DropMissingChildIDs only deleted ones.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// DetachListedChildren removes ids from parentID's child list when those tasks
// exist and have no parent. The tasks themselves are not changed.
func (c *Client) DetachListedChildren(parentID string, ids []string) error {
	parent, err := c.TaskByID(strings.TrimSpace(parentID))
	if err != nil {
		return err
	}
	listed := map[string]bool{}
	for _, id := range parent.ChildIDs {
		listed[id] = true
	}
	var items []map[string]string
	for _, id := range ids {
		if !listed[id] {
			continue
		}
		child, err := c.TaskByID(id)
		if err != nil || child.ID == "" || child.ParentID != "" || child.ProjectID == "" {
			continue
		}
		items = append(items, map[string]string{"taskId": id, "projectId": child.ProjectID, "oldParentId": parent.ID})
	}
	if len(items) == 0 {
		return nil
	}
	body, err := json.Marshal(items)
	if err != nil {
		return err
	}
	raw, err := c.do(http.MethodPost, "/api/v2/batch/taskParent", body)
	if err != nil {
		return err
	}
	var resp struct {
		ID2Error map[string]any `json:"id2error"`
	}
	if json.Unmarshal(raw, &resp) == nil && len(resp.ID2Error) > 0 {
		return fmt.Errorf("TickTick refused: %v", resp.ID2Error)
	}
	// TickTick may keep the list on the parent; then patch the parent's childIds directly.
	updated, err := c.TaskByID(parent.ID)
	if err != nil {
		return err
	}
	drop := map[string]bool{}
	for _, it := range items {
		drop[it["taskId"]] = true
	}
	still := false
	for _, id := range updated.ChildIDs {
		if drop[id] {
			still = true
		}
	}
	if !still {
		return nil
	}
	m, err := c.findTaskRawByID(parent.ID, parent.ProjectID)
	if err != nil {
		return err
	}
	var keep []any
	for _, id := range updated.ChildIDs {
		if !drop[id] {
			keep = append(keep, id)
		}
	}
	if keep == nil {
		keep = []any{}
	}
	m["childIds"] = keep
	return c.patchTaskMap(m)
}
