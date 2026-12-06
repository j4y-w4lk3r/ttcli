package tui

import (
	"testing"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// parentSet must agree with the per-row rule for every task.
func TestParentSetMatchesTaskHasChildren(t *testing.T) {
	m := fixtureModel(100, 30)
	m.tasks = []ticktick.Task{
		{ID: "a", ChildIDs: []string{"b"}},
		{ID: "b", ParentID: "a"},
		{ID: "c"},
		{ID: "d", ParentID: "c"},              // child known only by its ParentID
		{ID: "e", ChildIDs: []string{"gone"}}, // child not loaded
		{ID: "f", ChildIDs: []string{"g"}},    // stale: g belongs to a
		{ID: "g", ParentID: "a"},
		{ID: "h", ChildIDs: []string{"i"}}, {ID: "i"}, // child without ParentID
	}
	set := parentSet(m.tasks)
	for _, task := range m.tasks {
		want := m.taskHasChildren(task) // per-row rule (m.parents is nil)
		if set[task.ID] != want {
			t.Fatalf("%s: parentSet %v, taskHasChildren %v", task.ID, set[task.ID], want)
		}
	}
}
