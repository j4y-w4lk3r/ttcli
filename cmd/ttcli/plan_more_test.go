package main

import (
	"testing"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func TestParseRemind(t *testing.T) {
	ok := map[string]time.Duration{"0": 0, "now": 0, "15m": 15 * time.Minute, "2h": 2 * time.Hour, "1d": 24 * time.Hour}
	for in, want := range ok {
		if got, err := parseRemind(in); err != nil || got != want {
			t.Fatalf("%q: got %v %v, want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "15", "x", "40d"} {
		if _, err := parseRemind(in); err == nil {
			t.Fatalf("%q: want an error", in)
		}
	}
}

func TestRepeatFromFlags(t *testing.T) {
	mon := time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local) // a Monday
	cases := map[string]string{
		"daily":    "RRULE:FREQ=DAILY;INTERVAL=1",
		"weekly":   "RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=MO",
		"weekdays": "RRULE:FREQ=WEEKLY;INTERVAL=1;WKST=MO;BYDAY=MO,TU,WE,TH,FR",
		"monthly":  "RRULE:FREQ=MONTHLY;INTERVAL=1",
	}
	for in, want := range cases {
		r, err := repeatFromFlags(in, "", mon)
		if err != nil || r.Rule != want || r.RepeatFrom != ticktick.RepeatFromDue {
			t.Fatalf("%q: got %+v %v, want %s", in, r, err, want)
		}
	}
	if r, err := repeatFromFlags("daily", "done", mon); err != nil || r.RepeatFrom != ticktick.RepeatFromCompletion {
		t.Fatalf("repeat from done: %+v %v", r, err)
	}
	for _, bad := range [][2]string{{"sometimes", ""}, {"daily", "later"}, {"", "done"}} {
		if _, err := repeatFromFlags(bad[0], bad[1], mon); err == nil {
			t.Fatalf("%v: want an error", bad)
		}
	}
}

func TestScheduleExtrasNeedADate(t *testing.T) {
	if err := addScheduleExtras(nil, "1h", ""); err == nil {
		t.Fatal("--for without a date should fail")
	}
	day := &ticktick.TaskSchedule{HasDue: true, AllDay: true}
	if err := addScheduleExtras(day, "1h", ""); err == nil {
		t.Fatal("--for on an all-day task should fail")
	}
	at := &ticktick.TaskSchedule{HasDue: true}
	if err := addScheduleExtras(at, "1h30", "15m"); err != nil || at.Duration != 90*time.Minute || !at.HasReminder || at.ReminderBefore != 15*time.Minute {
		t.Fatalf("got %+v %v", at, err)
	}
}

func TestPickTaskByNumberIDAndTitle(t *testing.T) {
	tasks := []ticktick.Task{
		{ID: "000000000000000000000c1c", Title: "[56] ttcli: show local due times"},
		{ID: "000000000000000000000c1d", Title: "[5] Team meeting"},
		{ID: "000000000000000000000c1e", Title: "[57] laptop: USB-C controller never sleeps"},
	}
	for q, want := range map[string]string{"56": "[56]", "[5]": "[5] Team", "000000000000000000000c1e": "[57]", "usb-c": "[57]"} {
		got, err := pickTask(tasks, q, nil)
		if err != nil || len(got.Title) < len(want) || got.Title[:len(want)] != want {
			t.Fatalf("%q: got %q %v, want %s…", q, got.Title, err, want)
		}
	}
	if _, err := pickTask(tasks, "ttcli zzz", nil); err == nil {
		t.Fatal("want no match")
	}
	if _, err := pickTask(tasks, "s", nil); err == nil {
		t.Fatal("an ambiguous query should list the matches, not pick one")
	}
}
