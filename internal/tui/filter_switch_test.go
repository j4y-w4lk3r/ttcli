package tui

import "testing"

func TestSwitchingListClearsTheSearch(t *testing.T) {
	m := fixtureModel(120, 40)
	row, ok := m.currentListRow()
	if !ok {
		t.Skip("fixture has no list row")
	}
	m.projectID = "some-other-list"
	m.filterInput.SetValue("exam")
	m, _ = m.beginListLoad()
	if v := m.filterInput.Value(); v != "" {
		t.Fatalf("search kept after switching to %q: %q", row.node.Name, v)
	}
}

func TestReloadingTheSameListKeepsTheSearch(t *testing.T) {
	m := fixtureModel(120, 40)
	row, ok := m.currentListRow()
	if !ok {
		t.Skip("fixture has no list row")
	}
	m.projectID = row.node.ID
	m.filterInput.SetValue("exam")
	m, _ = m.beginListLoad()
	if v := m.filterInput.Value(); v != "exam" {
		t.Fatalf("search lost on reload: %q", v)
	}
}
