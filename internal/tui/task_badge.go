package tui

// task_badge.go (06/12/2026, [125]): a title's "[N] " number shows as its own dim
// column next to the dot; the title itself (in TickTick) keeps the [N].

import (
	"regexp"
	"strings"
)

var taskBadgeRe = regexp.MustCompile(`^\[(\d{1,4}[a-z]?)\]\s+`)

// splitTaskBadge returns the number and the title without it ("" and the title when none).
func splitTaskBadge(title string) (string, string) {
	m := taskBadgeRe.FindStringSubmatchIndex(title)
	if m == nil {
		return "", title
	}
	return title[m[2]:m[3]], title[m[1]:]
}

// renderTaskBadge right-aligns n in a w-wide dim column plus one space ("" when w is 0).
func renderTaskBadge(n string, w int) string {
	if w <= 0 {
		return ""
	}
	pad := w - len(n)
	if pad < 0 {
		pad = 0
	}
	return hintStyle.Render(strings.Repeat(" ", pad)+n) + " "
}
