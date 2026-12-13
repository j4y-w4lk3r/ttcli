package main

import (
	"encoding/json"
	"testing"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func TestFocusSecondsByTask(t *testing.T) {
	var recs []ticktick.FocusRecord
	raw := `[
	 {"id":"a","startTime":"2026-12-14T08:00:00.000+0000","endTime":"2026-12-14T08:30:00.000+0000","tasks":[{"taskId":"t1"}]},
	 {"id":"b","startTime":"2026-12-14T08:31:00.000+0000","endTime":"2026-12-14T08:41:00.000+0000","tasks":[{"taskId":"t1","title":"Unclaimed · x"}]},
	 {"id":"c","startTime":"2026-12-14T09:00:00.000+0000","endTime":"2026-12-14T09:25:00.000+0000","tasks":[]}]`
	if err := json.Unmarshal([]byte(raw), &recs); err != nil {
		t.Fatal(err)
	}
	got := focusSecondsByTask(recs)
	if got["t1"] != 40*60 || len(got) != 1 {
		t.Fatalf("got %v, want t1=2400 only (overtime counts, untitled skipped)", got)
	}
}

func TestTimeFactors(t *testing.T) {
	rows := []timeRow{
		{List: "ops", Status: "done", PlanMinutes: 60, ActualMinutes: 90},
		{List: "ops", Status: "done", PlanMinutes: 60, ActualMinutes: 60},
		{List: "ops", Status: "open", PlanMinutes: 60, ActualMinutes: 200}, // open: not counted
		{List: "boox", Status: "done", PlanMinutes: 0, ActualMinutes: 30},  // no plan: not counted
		{List: "learn", Status: "done", PlanMinutes: 100, ActualMinutes: 50},
	}
	g := timeFactors(rows)
	if len(g) != 3 || g[0].List != "learn" || g[1].List != "ops" || g[2].List != "all" {
		t.Fatalf("groups %+v", g)
	}
	if g[1].Factor != 1.25 || g[0].Factor != 0.5 || g[2].PlanMinutes != 220 || g[2].ActualMinutes != 200 {
		t.Fatalf("factors %+v", g)
	}
}
