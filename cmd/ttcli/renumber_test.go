package main

import (
	"testing"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func TestRenumberPlanClosesGaps(t *testing.T) {
	tasks := []ticktick.Task{
		{ID: "a", Title: "[1] first", SortOrder: 50},
		{ID: "b", Title: "[3] second", SortOrder: 10},
		{ID: "c", Title: "no number", SortOrder: 30},
		{ID: "d", Title: "[23a] after 23", SortOrder: 1},
		{ID: "f", Title: "[23] twenty-three", SortOrder: 2},
		{ID: "e", Title: "[2] done one", Status: 2},
		{ID: "g", Title: "[10] ten", SortOrder: 3},
	}
	want := map[string]string{"b": "[2] second", "g": "[3] ten", "f": "[4] twenty-three", "d": "[5] after 23", "c": "[6] no number"}
	plan := renumberPlan(tasks)
	if len(plan) != len(want) {
		t.Fatalf("plan %+v", plan)
	}
	for _, r := range plan {
		if want[r.ID] != r.New {
			t.Fatalf("%s: got %q want %q", r.ID, r.New, want[r.ID])
		}
	}
	if len(renumberPlan([]ticktick.Task{{ID: "a", Title: "[1] ok"}, {ID: "b", Title: "[2] ok"}})) != 0 {
		t.Fatal("already 1..N: no changes")
	}
}
