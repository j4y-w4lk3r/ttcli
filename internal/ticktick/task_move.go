package ticktick

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// MoveResult is returned when a task is moved between lists. The task keeps
// its id; NewTaskID and PreviousID are the same.
type MoveResult struct {
	NewTaskID  string
	PreviousID string
}

// MoveTask moves a task to another list. TickTick ignores projectId on a
// batch update. The web client moves with POST /api/v2/batch/taskProject.
// Copying and then deleting the original lands the original in Trash,
// because that delete is TickTick's move-to-trash.
func (c *Client) MoveTask(taskID, fromProjectRef, destProjectRef string) (MoveResult, error) {
	task, err := c.findTaskRawByID(taskID, fromProjectRef)
	if err != nil {
		return MoveResult{}, err
	}
	return c.moveTaskMap(task, fromProjectRef, destProjectRef)
}

// MoveTasks moves every task in one taskProject request. Done and won't-do
// tasks are reopened, moved, then closed again with their original
// completedTime, so history and stats keep the day they were closed.
// The list feed only returns open tasks, so closed ones are reopened from the
// raw task found by id (an old done task is not in the list feed).
// Returns the number moved.
func (c *Client) MoveTasks(taskIDs []string, fromProjectRef, destProjectRef string) (int, error) {
	if len(taskIDs) == 0 {
		return 0, fmt.Errorf("no tasks to move")
	}
	fromPID, err := c.ResolveProject(fromProjectRef)
	if err != nil {
		return 0, err
	}
	toPID, err := c.ResolveProject(destProjectRef)
	if err != nil {
		return 0, err
	}
	if fromPID == toPID {
		return len(taskIDs), nil
	}
	type closed struct {
		status    int
		completed string
	}
	restore := map[string]closed{}
	var reopen []map[string]any
	items := make([]map[string]string, 0, len(taskIDs))
	for _, id := range taskIDs {
		task, err := c.findTaskRawByID(id, fromPID)
		if err != nil {
			return 0, err
		}
		if st := taskMapStatus(task); st != 0 {
			done, _ := task["completedTime"].(string)
			restore[id] = closed{status: st, completed: done}
			task["status"] = 0
			task["completedTime"] = ""
			reopen = append(reopen, task)
		}
		items = append(items, map[string]string{
			"taskId":        id,
			"fromProjectId": fromPID,
			"toProjectId":   toPID,
		})
	}
	if len(reopen) > 0 {
		if err := c.patchTasks(reopen); err != nil {
			return 0, fmt.Errorf("reopen closed tasks before the move: %w", err)
		}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return 0, err
	}
	raw, err := c.do(http.MethodPost, "/api/v2/batch/taskProject", b)
	if err != nil {
		return 0, err
	}
	var resp struct {
		ID2Error map[string]any `json:"id2error"`
	}
	if len(strings.TrimSpace(string(raw))) > 0 && json.Unmarshal(raw, &resp) == nil && len(resp.ID2Error) > 0 {
		return 0, fmt.Errorf("move failed: %v", resp.ID2Error)
	}
	if err := c.confirmTasksMoved(fromPID, toPID, taskIDs); err != nil {
		return 0, err
	}
	if len(restore) > 0 {
		ids := make([]string, 0, len(restore))
		for _, id := range taskIDs {
			if _, ok := restore[id]; ok {
				ids = append(ids, id)
			}
		}
		targets, err := c.findProjectTasks(toPID, ids)
		if err != nil {
			return len(taskIDs), fmt.Errorf("moved tasks but could not close them again: %w", err)
		}
		now := time.Now().UTC().Format(ticktickTimeLayout)
		for _, t := range targets {
			id, _ := t["id"].(string)
			r := restore[id]
			t["status"] = r.status
			if r.completed == "" {
				r.completed = now
			}
			t["completedTime"] = r.completed
		}
		if err := c.patchTasks(targets); err != nil {
			return len(taskIDs), fmt.Errorf("moved tasks but could not close them again: %w", err)
		}
	}
	return len(taskIDs), nil
}

func (c *Client) moveTaskMap(task map[string]any, fromProjectRef, destProjectRef string) (MoveResult, error) {
	taskID, _ := task["id"].(string)
	if taskID == "" {
		return MoveResult{}, fmt.Errorf("task has no id")
	}
	fromPID, err := c.resolveSourceProject(task, fromProjectRef)
	if err != nil {
		return MoveResult{}, err
	}
	toPID, err := c.ResolveProject(destProjectRef)
	if err != nil {
		return MoveResult{}, err
	}
	if fromPID == toPID {
		return MoveResult{NewTaskID: taskID, PreviousID: taskID}, nil
	}

	status := taskMapStatus(task)
	wasCompleted := status == 2
	wasAbandoned := status == -1
	if wasAbandoned {
		if err := c.ReopenAbandonedTasks(fromPID, []string{taskID}); err != nil {
			return MoveResult{}, fmt.Errorf("reopen won't do task: %w", err)
		}
	} else if status != 0 {
		if err := c.ReopenTask(fromPID, taskID); err != nil {
			return MoveResult{}, fmt.Errorf("reopen completed task: %w", err)
		}
		task, err = c.findTaskRawByID(taskID, fromProjectRef)
		if err != nil {
			return MoveResult{}, fmt.Errorf("reload task after reopen: %w", err)
		}
	}

	items := []map[string]string{{
		"taskId":        taskID,
		"fromProjectId": fromPID,
		"toProjectId":   toPID,
	}}
	b, err := json.Marshal(items)
	if err != nil {
		return MoveResult{}, err
	}
	raw, err := c.do(http.MethodPost, "/api/v2/batch/taskProject", b)
	if err != nil {
		return MoveResult{}, err
	}
	var resp struct {
		ID2Error map[string]any `json:"id2error"`
	}
	if len(strings.TrimSpace(string(raw))) > 0 && json.Unmarshal(raw, &resp) == nil && len(resp.ID2Error) > 0 {
		return MoveResult{}, fmt.Errorf("move failed: %v", resp.ID2Error)
	}
	if err := c.confirmTaskMoved(fromPID, toPID, taskID); err != nil {
		return MoveResult{}, err
	}

	if wasCompleted {
		if err := c.CompleteTask(toPID, taskID); err != nil {
			return MoveResult{NewTaskID: taskID, PreviousID: taskID},
				fmt.Errorf("moved task but could not mark completed: %w", err)
		}
	}
	if wasAbandoned {
		if err := c.AbandonTasks(toPID, []string{taskID}); err != nil {
			return MoveResult{NewTaskID: taskID, PreviousID: taskID},
				fmt.Errorf("moved task but could not mark won't do: %w", err)
		}
	}

	return MoveResult{NewTaskID: taskID, PreviousID: taskID}, nil
}

func (c *Client) confirmTaskMoved(fromPID, toPID, taskID string) error {
	return c.confirmTasksMoved(fromPID, toPID, []string{taskID})
}

func (c *Client) confirmTasksMoved(fromPID, toPID string, taskIDs []string) error {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		dest, err := c.projectTaskMap(toPID)
		if err != nil {
			return err
		}
		src, err := c.projectTaskMap(fromPID)
		if err != nil {
			return err
		}
		lastErr = nil
		for _, taskID := range taskIDs {
			inDest := false
			if task, ok := dest[taskID]; ok {
				inDest = deletedNum(task["deleted"]) == 0
			}
			inSrc := false
			if task, ok := src[taskID]; ok {
				inSrc = deletedNum(task["deleted"]) == 0
			}
			if !inDest || inSrc {
				lastErr = fmt.Errorf("move did not apply to task %s", taskID)
				break
			}
		}
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

func (c *Client) projectHasLiveTask(projectID, taskID string) (bool, error) {
	byID, err := c.projectTaskMap(projectID)
	if err != nil {
		return false, err
	}
	task, ok := byID[taskID]
	if !ok {
		return false, nil
	}
	return deletedNum(task["deleted"]) == 0, nil
}

func taskMapStatus(task map[string]any) int {
	switch v := task["status"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		i, _ := v.Int64()
		return int(i)
	default:
		return 0
	}
}

func (c *Client) resolveSourceProject(task map[string]any, fromProjectRef string) (string, error) {
	if fromProjectRef != "" {
		return c.ResolveProject(fromProjectRef)
	}
	if pid, _ := task["projectId"].(string); pid != "" {
		return pid, nil
	}
	return "", fmt.Errorf("source list unknown — pass fromProjectRef")
}

// SetCompletedTime sets when a done or won't-do task was closed (TickTick
// time layout, UTC). It only changes completedTime; an open task is refused.
func (c *Client) SetCompletedTime(taskID, completedTime string) error {
	task, err := c.findTaskRawByID(taskID, "")
	if err != nil {
		return err
	}
	if taskMapStatus(task) == 0 {
		return fmt.Errorf("task %s is open; only a closed task has a completed time", taskID)
	}
	if _, err := time.Parse(ticktickTimeLayout, completedTime); err != nil {
		return fmt.Errorf("completed time %q: %w", completedTime, err)
	}
	task["completedTime"] = completedTime
	return c.patchTasks([]map[string]any{task})
}

// WaitTasksClosed waits (up to ~3 s) until the list feed no longer shows the
// tasks as open. The feed can lag a close by a moment, and a renumber that
// reads it too early would save the stale copy and reopen the task.
func (c *Client) WaitTasksClosed(projectID string, taskIDs []string) error {
	for attempt := 0; attempt < 10; attempt++ {
		if attempt > 0 {
			time.Sleep(300 * time.Millisecond)
		}
		byID, err := c.projectTaskMap(projectID)
		if err != nil {
			return err
		}
		stale := 0
		for _, id := range taskIDs {
			if t, ok := byID[id]; ok && taskMapStatus(t) == 0 {
				stale++
			}
		}
		if stale == 0 {
			return nil
		}
	}
	return fmt.Errorf("the list still shows a closed task as open")
}
