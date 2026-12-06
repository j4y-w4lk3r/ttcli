package main

// plan_more.go (06/12/2026, [125]): --repeat, --remind, --for and --parent for add/edit.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

var remindPattern = regexp.MustCompile(`^(\d+)(m|h|d)$`)

// parseRemind: 0 or "now" = at the time; 15m, 2h, 1d before.
func parseRemind(s string) (time.Duration, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "0" || v == "now" || v == "at" {
		return 0, nil
	}
	m := remindPattern.FindStringSubmatch(v)
	if m == nil {
		return 0, fmt.Errorf("reminder %q: use 0 (at the time), 15m, 2h or 1d (before)", s)
	}
	n, _ := strconv.Atoi(m[1])
	unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	d := time.Duration(n) * unit
	if d > 30*24*time.Hour {
		return 0, fmt.Errorf("reminder %q: at most 30 days before", s)
	}
	return d, nil
}

// repeatFromFlags: daily, weekdays, weekly, monthly, yearly or an RRULE:/ERULE: rule.
func repeatFromFlags(repeatStr, fromStr string, anchor time.Time) (*ticktick.TaskRecurrence, error) {
	if repeatStr == "" {
		if fromStr != "" {
			return nil, fmt.Errorf("--repeat-from needs --repeat")
		}
		return nil, nil
	}
	rule := ""
	switch v := strings.ToLower(strings.TrimSpace(repeatStr)); v {
	case "daily", "weekdays", "weekly":
		rule = ticktick.RecurrencePresetRule(v, anchor)
	case "monthly":
		rule = "RRULE:FREQ=MONTHLY;INTERVAL=1"
	case "yearly":
		rule = "RRULE:FREQ=YEARLY;INTERVAL=1"
	default:
		rule = repeatStr
	}
	norm, err := ticktick.NormalizeRecurrenceRule(rule)
	if err != nil || norm == "" {
		return nil, fmt.Errorf("--repeat %q: use daily, weekdays, weekly, monthly, yearly or an RRULE: rule", repeatStr)
	}
	rec := &ticktick.TaskRecurrence{Rule: norm, RepeatFrom: ticktick.RepeatFromDue}
	switch strings.ToLower(strings.TrimSpace(fromStr)) {
	case "", "due":
	case "done", "completion":
		rec.RepeatFrom = ticktick.RepeatFromCompletion
	default:
		return nil, fmt.Errorf("--repeat-from %q: due or done", fromStr)
	}
	return rec, nil
}

// addScheduleExtras puts --for and --remind on a schedule from -d/--at.
func addScheduleExtras(s *ticktick.TaskSchedule, forStr, remindStr string) error {
	if forStr == "" && remindStr == "" {
		return nil
	}
	if s == nil {
		return fmt.Errorf("--for and --remind need a date: add -d DATE (and --at HH:MM)")
	}
	if forStr != "" {
		if s.AllDay {
			return fmt.Errorf("--for needs a start time: add --at HH:MM")
		}
		m, err := parsePlanMinutes(forStr)
		if err != nil {
			return fmt.Errorf("--for: %v", err)
		}
		s.Duration = time.Duration(m) * time.Minute
	}
	if remindStr != "" {
		d, err := parseRemind(remindStr)
		if err != nil {
			return err
		}
		s.HasReminder, s.ReminderBefore = true, d
	}
	return nil
}

// setParent makes a task a subtask of another open task in the same list (or a normal task again).
func setParent(c *ticktick.Client, childID, parentQuery string, clear bool) error {
	child, err := c.TaskByID(childID)
	if err != nil {
		return err
	}
	in := ticktick.TaskUpdateInput{Title: child.Title, Content: child.Content, Priority: child.Priority.Int(), OldParentID: child.ParentID}
	if clear {
		if child.ParentID == "" {
			return nil
		}
		in.ClearParent = true
		return c.UpdateTask(child.ID, child.ProjectID, in)
	}
	parent, err := openTask(c, parentQuery)
	if err != nil {
		return fmt.Errorf("--parent: %v", err)
	}
	if parent.ID == child.ID {
		return fmt.Errorf("--parent: a task can't be its own parent")
	}
	if parent.ProjectID != child.ProjectID {
		return fmt.Errorf("--parent: %q is in another list; move one of them first (-p LIST)", parent.Title)
	}
	in.ParentID = parent.ID
	return c.UpdateTask(child.ID, child.ProjectID, in)
}
