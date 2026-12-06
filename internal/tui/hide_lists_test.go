package tui

import "testing"

func TestHideListsGivesTasksFullWidth(t *testing.T) {
	m := model{view: viewTasks, width: 130, height: 30}
	shown := m.layout()
	m.hideLists = true
	hidden := m.layout()
	if hidden.rightBoxW != hidden.termW || hidden.rightBoxW <= shown.rightBoxW {
		t.Fatalf("hidden lists: right pane %d, term %d (shown: %d)", hidden.rightBoxW, hidden.termW, shown.rightBoxW)
	}
	m.view = viewCalendar
	if m.layout().rightBoxW != shown.rightBoxW {
		t.Fatal("other views keep their layout")
	}
}
