package main

import (
	"testing"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func TestFmtMinutes(t *testing.T) {
	for in, want := range map[int]string{0: "0m", 45: "45m", 60: "1h", 90: "1h30", 125: "2h05"} {
		if got := fmtMinutes(in); got != want {
			t.Fatalf("%d: %q want %q", in, got, want)
		}
	}
}

func TestLocalTimeParsesTickTick(t *testing.T) {
	got, ok := localTime("2026-12-09T11:30:00.000+0000")
	if !ok || !got.Equal(time.Date(2026, 12, 9, 11, 30, 0, 0, time.UTC)) {
		t.Fatalf("got %v %v", got, ok)
	}
	if _, ok := localTime(""); ok {
		t.Fatal("empty must not parse")
	}
}

func TestToJSONNumberAndPlan(t *testing.T) {
	task := ticktick.Task{ID: "x", Title: "[7] Meeting", ProjectID: "p", FocusSummaries: []ticktick.FocusSummary{{EstimatedDuration: 3600, PomoDuration: 1500}}}
	j := toJSON(task, map[string]string{"p": "school"}, false)
	if j.Number != "7" || j.List != "school" || j.PlanMinutes != 60 || j.DoneMinutes != 25 || j.Status != "open" {
		t.Fatalf("%+v", j)
	}
}
