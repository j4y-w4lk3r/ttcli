package tui

import (
	"strings"
	"testing"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func TestSplitTaskBadge(t *testing.T) {
	cases := map[string][2]string{
		"[125] ttcli: expose everything": {"125", "ttcli: expose everything"},
		"[5] Team meeting":               {"5", "Team meeting"},
		"[12a] part two":                 {"12a", "part two"},
		"no number here":                 {"", "no number here"},
		"[x] not a number":               {"", "[x] not a number"},
		"[7]glued":                       {"", "[7]glued"},
	}
	for in, want := range cases {
		n, rest := splitTaskBadge(in)
		if n != want[0] || rest != want[1] {
			t.Fatalf("%q: got %q %q, want %q %q", in, n, rest, want[0], want[1])
		}
	}
}

func TestBadgeColumnAlignsTitles(t *testing.T) {
	rows := []taskListRow{
		{Task: ticktick.Task{Title: "[125] long number"}},
		{Task: ticktick.Task{Title: "[5] short"}},
		{Task: ticktick.Task{Title: "plain"}},
	}
	l := computeTaskRowLayout(rows, 120, 0)
	if l.NumColW != 3 {
		t.Fatalf("NumColW = %d, want 3", l.NumColW)
	}
	a := stripANSI(renderTaskBadge("125", l.NumColW))
	b := stripANSI(renderTaskBadge("5", l.NumColW))
	c := stripANSI(renderTaskBadge("", l.NumColW))
	if len(a) != len(b) || len(b) != len(c) || !strings.HasSuffix(b, "5 ") {
		t.Fatalf("badges not aligned: %q %q %q", a, b, c)
	}
	none := computeTaskRowLayout([]taskListRow{{Task: ticktick.Task{Title: "plain"}}}, 120, 0)
	if none.NumColW != 0 || renderTaskBadge("", 0) != "" {
		t.Fatal("no numbers: no column")
	}
}
