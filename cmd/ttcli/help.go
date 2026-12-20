package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiCyan   = "\033[36m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
)

func colorEnabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func paint(w io.Writer, enabled bool, code, s string) string {
	if !enabled {
		return s
	}
	return code + s + ansiReset
}

func printHelp(w io.Writer) {
	c := colorEnabled(w)
	title := paint(w, c, ansiBold+ansiCyan, "ttcli") + " — TickTick from the terminal\n\n"

	sections := []struct {
		head  string
		lines []string
	}{
		{
			head: "getting started",
			lines: []string{
				"ttcli login              mint session (1Password or --password-stdin)",
				"ttcli status [--ping]    version + auth health",
				"ttcli tree               folder → list tree",
			},
		},
		{
			head: "lists & folders",
			lines: []string{
				"ttcli ls [--tree]        flat or tree project list",
				"ttcli folder add|rename|rm <name>",
				"ttcli project add|rename|move|rm|order",
				"ttcli folder order F --after G   order lists/folders (--before, --first, --last)",
				"ttcli snapshot LIST -o F save a list as JSON; restore-list F [--into LIST] --yes",
				"ttcli backup DIR [--keep N]   the whole account in DIR/dd-mm-yyyy (nightly timer)",
				"ttcli renumber LIST      [N] titles 1..N (--yes; --watch keeps them so)",
			},
		},
		{
			head: "tasks",
			lines: []string{
				"ttcli today [--until 21:30]   overdue + today, planned focus vs time left",
				"ttcli review [--all]     done this week, overdue, no date, no plan",
				"ttcli review --time      planned vs actual time per task, factor per list",
				"ttcli tasks <list|all> [--completed]   (--json on tasks, show, find, history, today, review)",
				"ttcli note TASK          edit the note in nvim (--print to show it)",
				"ttcli show TASK          one task (TASK = number, id or title; -p LIST when a number is in several lists)",
				"ttcli find TEXT          search open tasks in every list [--notes]",
				"ttcli add <title> [-p LIST] [--plan 1h] [-d DATE] [--at HH:MM] [--remind 15m] [--repeat R]",
				"ttcli edit TASK [--title T] [--plan 1h] [-d DATE] [--at] [--for] [--remind] [--repeat] [--parent] [--no-…]",
				"ttcli done TASK          done (a repeating task: this time)",
				"ttcli reopen TASK        open again    ttcli wontdo TASK   close as won't do",
				"ttcli trash              the trash     ttcli restore TASK  take it back",
				"ttcli trash empty --yes  delete the trash forever (purge TASK: one task)",
				"ttcli history [DATE]     done that day [--days N] [-p LIST]",
				"ttcli habits [done|undo|rename]   habits for today",
				"ttcli done|wontdo|rm N N N [-p LIST]   several at once",
				"ttcli move N N [-p L] --to LIST   move tasks to another list (--all -p L: every task, done ones keep their date)",
				"ttcli due --undo         undo the last date change",
				"ttcli doctor [--yes]     find and repair broken subtask links",
			},
		},
		{
			head: "focus & misc",
			lines: []string{
				"ttcli tui                tasks · calendar · pomo · habits",
				"ttcli mcp                AI tools: search, read, retitle, rewrite notes",
				"ttcli focus [DATE]       pomodoro summary",
				"ttcli focus add TASK --from HH:MM --for 2h30 [-d DATE]   log focus time afterwards",
				"ttcli focus start TASK [-p LIST]   timer on a task, logged to it (also stop|repeat)",
				"ttcli focus sync         send focus time that waited for the network",
				"ttcli focus records [DATE]      focus records; focus rename ID TITLE",
				"ttcli pomo               short focus line (tmux)",
				"ttcli help gum|bt        interactive help menus",
				"ttcli shell              interactive REPL",
				"ttcli raw <path>         debug API GET",
				"ttcli version",
			},
		},
	}

	fmt.Fprint(w, title)
	for _, sec := range sections {
		fmt.Fprintf(w, "%s\n", paint(w, c, ansiBold+ansiYellow, sec.head))
		for _, line := range sec.lines {
			parts := strings.SplitN(line, "  ", 2)
			cmd := paint(w, c, ansiGreen, parts[0])
			if len(parts) == 2 {
				fmt.Fprintf(w, "  %s  %s\n", cmd, parts[1])
			} else {
				fmt.Fprintf(w, "  %s\n", cmd)
			}
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintf(w, "%s\n", paint(w, c, ansiDim, "tips:  ttcli tui | ttcli help tasks | ttcli help gum | ttcli shell"))
	fmt.Fprintln(w)
}
