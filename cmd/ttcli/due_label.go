package main

// due_label.go (06/12/2026, task [56]): dates in `ttcli tasks` in local time,
// DD/MM/YYYY HH:MM, and no clock for all-day tasks. The list used to cut the
// UTC string, so every time was an hour early in Warsaw winter time.

import (
	"strings"
	"time"
)

var ticktickLayouts = []string{"2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700", time.RFC3339}

func dueLabel(raw string, allDay bool, loc *time.Location) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "-"
	}
	for _, layout := range ticktickLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			if allDay {
				return t.In(loc).Format("02/01/2006") // all day: midnight or the day-start hour, same day
			}
			return t.In(loc).Format("02/01/2006 15:04")
		}
	}
	if len(raw) >= 10 {
		if t, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return t.Format("02/01/2006")
		}
	}
	return raw
}

// localClock: a TickTick timestamp as local HH:MM (focus records were printed in UTC too).
func localClock(raw string, loc *time.Location) string {
	raw = strings.TrimSpace(raw)
	for _, layout := range ticktickLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.In(loc).Format("15:04")
		}
	}
	if len(raw) >= 16 {
		return raw[11:16]
	}
	return raw
}
