package main

import (
	"testing"
	"time"
)

func TestDueLabel(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Skip("no tzdata")
	}
	cases := []struct {
		raw    string
		allDay bool
		want   string
	}{
		{"2026-12-10T11:30:00.000+0000", false, "10/12/2026 12:30"}, // 11:30 UTC is 12:30 in CET
		{"2026-07-01T10:00:00.000+0000", false, "01/07/2026 12:00"}, // summer time
		{"2026-12-07T23:00:00.000+0000", true, "08/12/2026"},        // all day, midnight Warsaw
		{"2026-12-08T05:00:00.000+0000", true, "08/12/2026"},        // all day, day-start hour
		{"", false, "-"},
	}
	for _, c := range cases {
		if got := dueLabel(c.raw, c.allDay, loc); got != c.want {
			t.Fatalf("%q allDay=%v: got %q, want %q", c.raw, c.allDay, got, c.want)
		}
	}
}

func TestLocalClock(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Skip("no tzdata")
	}
	if got := localClock("2026-12-06T08:15:00.000+0000", loc); got != "09:15" {
		t.Fatalf("got %q, want 09:15", got)
	}
}
