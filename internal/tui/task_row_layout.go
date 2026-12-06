package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	minTaskTitleColW = 12
	taskSuffixGap    = 2
)

// taskRowLayout holds column metrics for one visible task block so due dates
// and focus stats align without sizing the title column to the longest title
// in the entire project.
type taskRowLayout struct {
	TitleColW  int // title text width at the deepest prefix in the window
	SuffixCol  int // visual column where focus+due block starts
	FocusColW  int
	MaxPrefixW int
	NumColW    int // [125]: width of the [N] number column (0: no task here has one)
}

func taskPrefixWidth(depth int) int {
	return lipgloss.Width(taskTreePrefix(depth)) + 2 // marker + space
}

func computeTaskRowLayout(rows []taskListRow, contentW, focusColW int) taskRowLayout {
	return computeTaskRowLayoutNamed(rows, contentW, focusColW, nil)
}

func computeTaskRowLayoutNamed(rows []taskListRow, contentW, focusColW int, listName func(projectID string) string) taskRowLayout {
	if contentW < 20 {
		contentW = 20
	}
	maxPrefixW := taskPrefixWidth(0)
	maxTitleW := 0
	numColW := 0
	for _, r := range rows {
		if n, _ := splitTaskBadge(r.Task.Title); len(n) > numColW {
			numColW = len(n)
		}
	}
	for _, r := range rows {
		if pw := taskPrefixWidth(r.Depth); pw > maxPrefixW {
			maxPrefixW = pw
		}
		_, bare := splitTaskBadge(r.Task.Title)
		title := displayText(bare)
		if listName != nil {
			if name := strings.TrimSpace(listName(r.Task.ProjectID)); name != "" {
				title += " · " + name
			}
		}
		if tw := lipgloss.Width(title); tw > maxTitleW {
			maxTitleW = tw
		}
	}

	if numColW > 0 {
		maxPrefixW += numColW + 1
	}

	suffixW := dueColWidth
	if focusColW > 0 {
		suffixW = focusColW + taskSuffixGap + dueColWidth
	}

	avail := contentW - maxPrefixW - suffixW - taskSuffixGap
	if avail < minTaskTitleColW {
		avail = minTaskTitleColW
	}

	// 05/12/2026: titles may use all the free width (they were capped at 42
	// columns / 55%, which cut most titles on a wide terminal)
	cap := avail

	titleColW := maxTitleW
	if titleColW < minTaskTitleColW {
		titleColW = minTaskTitleColW
	}
	if titleColW > cap {
		titleColW = cap
	}
	if titleColW > avail {
		titleColW = avail
	}

	return taskRowLayout{
		TitleColW:  titleColW,
		SuffixCol:  maxPrefixW + titleColW + taskSuffixGap,
		FocusColW:  focusColW,
		MaxPrefixW: maxPrefixW,
		NumColW:    numColW,
	}
}

func formatTaskRow(prefix, styledTitle, focusPart, due string, layout taskRowLayout, contentW int) string {
	leftTarget := layout.SuffixCol - taskSuffixGap
	if leftTarget < lipgloss.Width(prefix)+4 {
		leftTarget = lipgloss.Width(prefix) + 4
	}

	titleSlot := leftTarget - lipgloss.Width(prefix)
	if titleSlot < 4 {
		titleSlot = 4
	}
	title := styledTitle
	if lipgloss.Width(title) > titleSlot {
		title = truncateRenderedWidth(title, titleSlot)
	}

	left := prefix + title
	left = padToWidth(left, leftTarget)
	suffix := focusPart + due
	line := left + strings.Repeat(" ", taskSuffixGap) + suffix
	return truncateRenderedWidth(line, contentW)
}
