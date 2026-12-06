package main

import (
	"testing"
	"time"
)

func TestParsePlanMinutes(t *testing.T) {
	ok := map[string]int{"30m": 30, "45": 45, "1h": 60, "1h30": 90, "1h30m": 90, "2h": 120, " 90m ": 90}
	for in, want := range ok {
		got, err := parsePlanMinutes(in)
		if err != nil || got != want {
			t.Fatalf("%q: got %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "h", "0", "abc", "1x", "25h"} {
		if _, err := parsePlanMinutes(in); err == nil {
			t.Fatalf("%q: want an error", in)
		}
	}
}

func TestParseDayArg(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)
	cases := map[string]string{
		"today": "06/12/2026", "tomorrow": "07/12/2026", "08/12": "08/12/2026",
		"8/12": "08/12/2026", "10/12/2026": "10/12/2026", "2026-12-24": "24/12/2026",
	}
	for in, want := range cases {
		got, err := parseDayArg(in, now)
		if err != nil || got.Format("02/01/2006") != want {
			t.Fatalf("%q: got %s, %v; want %s", in, got.Format("02/01/2006"), err, want)
		}
	}
	if _, err := parseDayArg("next week", now); err == nil {
		t.Fatal("want an error for an unknown date")
	}
}

func TestParseClockArg(t *testing.T) {
	if h, m, err := parseClockArg("09:30"); err != nil || h != 9 || m != 30 {
		t.Fatalf("got %d:%d %v", h, m, err)
	}
	if _, _, err := parseClockArg("25:00"); err == nil {
		t.Fatal("want an error")
	}
}
