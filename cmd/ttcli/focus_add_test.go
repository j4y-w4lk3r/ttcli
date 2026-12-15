package main

import (
	"testing"
	"time"
)

func TestFocusAddSpan(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, loc)
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, loc)
	s, e, err := focusAddSpan(day, "07:40", "", "2h30", now)
	if err != nil || s.Format("15:04") != "07:40" || e.Format("15:04") != "10:10" {
		t.Fatalf("for: %v %v %v", s, e, err)
	}
	s, e, err = focusAddSpan(day, "07:40", "10:10", "", now)
	if err != nil || e.Sub(s) != 150*time.Minute {
		t.Fatalf("to: %v %v %v", s, e, err)
	}
	yesterday := day.AddDate(0, 0, -1)
	if _, e, err = focusAddSpan(yesterday, "23:30", "00:30", "", now); err != nil || e.Day() != 15 {
		t.Fatalf("past midnight: %v %v", e, err)
	}
	for _, c := range []struct{ from, to, dur string }{
		{"", "", "1h"}, {"07:40", "", ""}, {"07:40", "08:00", "1h"},
		{"11:30", "", "1h"}, {"25:00", "", "1h"}, {"07:40", "", "abc"},
	} {
		if _, _, err := focusAddSpan(day, c.from, c.to, c.dur, now); err == nil {
			t.Fatalf("want an error for %+v", c)
		}
	}
}
