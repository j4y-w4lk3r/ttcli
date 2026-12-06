package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDoubleYCopiesTheReference(t *testing.T) {
	prev := clipboardWrite
	var got string
	clipboardWrite = func(text string) error { got = text; return nil }
	t.Cleanup(func() { clipboardWrite = prev })

	m := fixtureModel(100, 30)
	m.paneFocus = paneTasks
	m.taskCursor = 0
	task := m.tasks[0]
	y := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}

	m1, cmd := m.updateTasksKey(y)
	cmd()
	if got != task.Title {
		t.Fatalf("first y: %q", got)
	}
	m2, cmd := m1.updateTasksKey(y)
	msg := cmd().(taskTitleCopiedMsg)
	if !msg.ref || !strings.HasSuffix(got, " · "+task.ID) || !strings.HasPrefix(got, task.Title) {
		t.Fatalf("yy copied %q (ref=%v)", got, msg.ref)
	}
	updated, _ := m2.Update(msg)
	if toast := updated.(model).toast; !strings.Contains(toast, "reference") {
		t.Fatalf("yy toast %q should say reference", toast)
	}
	// a third y starts over: title again
	_, cmd = m2.updateTasksKey(y)
	cmd()
	if got != task.Title {
		t.Fatalf("third y: %q", got)
	}
}
