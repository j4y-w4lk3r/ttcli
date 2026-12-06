package tui

import (
	"strings"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// taskReference is what yy copies: "title · list · id". The id never changes,
// so the line still finds the task after a rename or renumber.
func taskReference(t ticktick.Task, list string) string {
	parts := []string{strings.TrimSpace(t.Title)}
	if l := strings.TrimSpace(list); l != "" {
		parts = append(parts, l)
	}
	return strings.Join(append(parts, t.ID), " · ")
}
