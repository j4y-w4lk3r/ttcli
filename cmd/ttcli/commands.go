package main

import "strings"

// commandHelp documents one ttcli subcommand for help, completions, and TUIs.
type commandHelp struct {
	Name     string
	Summary  string
	Usage    string
	Examples []string
	Group    string
	Aliases  []string
}

var commandGroups = []struct {
	Name string
}{
	{Name: "getting started"},
	{Name: "lists & folders"},
	{Name: "tasks"},
	{Name: "focus & misc"},
}

func allCommands() []commandHelp {
	return []commandHelp{
		{Name: "login", Group: "getting started", Summary: "Mint session via 1Password or a password pipe", Usage: "ttcli login [--vault V] [--item I] | ttcli login --email E --password-stdin", Examples: []string{"ttcli login", "ttcli login --vault Employee --item TickTick", "keyhole get VAULT -i ID ticktick | ttcli login --email you@example.com --password-stdin"}},
		{Name: "status", Group: "getting started", Summary: "Version + session health", Usage: "ttcli status [--ping]", Examples: []string{"ttcli status", "ttcli status --ping"}},
		{Name: "tree", Group: "lists & folders", Summary: "Folder → list tree", Usage: "ttcli tree", Aliases: []string{"folders"}, Examples: []string{"ttcli tree", "ttcli ls --tree"}},
		{Name: "ls", Group: "lists & folders", Summary: "List projects (flat)", Usage: "ttcli ls [--tree] [--names] [--all]", Aliases: []string{"lists", "projects"}, Examples: []string{"ttcli ls", "ttcli ls --names"}},
		{Name: "folder", Group: "lists & folders", Summary: "Manage folders", Usage: "ttcli folder [ls|add|rename|rm] ...  |  ttcli folder order NAME --before X|--after X|--first|--last", Examples: []string{"ttcli folder add personal", "ttcli folder rename x work"}},
		{Name: "project", Group: "lists & folders", Summary: "Manage lists", Usage: "ttcli project [add|rename|move|rm] ...  |  ttcli project order LIST --before X|--after X|--first|--last", Aliases: []string{"list"}, Examples: []string{"ttcli project add Ideas --folder personal", "ttcli project move PXC --folder x"}},
		{Name: "tasks", Group: "tasks", Summary: "List tasks in a project", Usage: "ttcli tasks <list|all> [--completed] [--json]", Examples: []string{"ttcli tasks PXC", "ttcli tasks all", "ttcli tasks --completed"}},
		{Name: "add", Group: "tasks", Summary: "Create a task", Usage: addUsage, Examples: []string{`ttcli add "buy milk" -p Home -P high`, `ttcli add "[3] Slides for the exam" -p "school" --plan 2h -d 09/12 --at 09:00`}},
		{Name: "edit", Group: "tasks", Summary: "Edit task fields", Usage: editUsage, Examples: []string{`ttcli edit "🔟 - CLI" --title "CLI tools"`, `ttcli edit TASK --plan 1h30 -d tomorrow --at 14:00`, `ttcli edit TASK --no-plan --no-date`}},
		{Name: "due", Group: "tasks", Summary: "Reschedule a task", Usage: "ttcli due <task> -d YYYY-MM-DD [-t HH:MM]   |   ttcli due --undo   (undo the last date change from due or edit)", Aliases: []string{"schedule"}, Examples: []string{`ttcli due "🔟 - CLI" -d 2026-07-03 -t 10:00`}},
		{Name: "done", Group: "tasks", Summary: "Complete a task (a repeating one: this time only)", Usage: "ttcli done <number|id|title> [-p LIST]   |   ttcli done N N N [-p LIST]   (old form: ttcli done <list> <id>)", Examples: []string{"ttcli done 56", `ttcli done "[3] laptop: ready"`}},
		{Name: "show", Group: "tasks", Summary: "One task: list, dates, plan, repeat, reminders, note", Usage: "ttcli show <number|id|title> [-p LIST] [--json]", Aliases: []string{"info"}, Examples: []string{"ttcli show 125", "ttcli show exam"}},
		{Name: "find", Group: "tasks", Summary: "Search open tasks in every list", Usage: "ttcli find <text> [--notes] [--json]", Aliases: []string{"search"}, Examples: []string{"ttcli find milk", "ttcli find dentist --notes"}},
		{Name: "reopen", Group: "tasks", Summary: "Open a done or won't-do task again (done in the last 90 days)", Usage: "ttcli reopen <number|id|title> [-p LIST]", Aliases: []string{"undone"}, Examples: []string{"ttcli reopen 56"}},
		{Name: "wontdo", Group: "tasks", Summary: "Close a task as won't do", Usage: "ttcli wontdo <number|id|title> [-p LIST]   |   ttcli wontdo N N N [-p LIST]", Aliases: []string{"skip"}, Examples: []string{"ttcli wontdo 54"}},
		{Name: "trash", Group: "tasks", Summary: "The trash: list, back up, delete forever", Usage: "ttcli trash [--json] | ttcli trash empty [--yes] | ttcli trash purge <task> [-p LIST] [--yes]", Examples: []string{"ttcli trash", "ttcli trash --json > trash.json", "ttcli trash empty --yes"}},
		{Name: "restore", Group: "tasks", Summary: "Take a task back out of the trash", Usage: "ttcli restore <number|id|title> [-p LIST]", Examples: []string{"ttcli restore 42"}},
		{Name: "history", Group: "tasks", Summary: "Tasks done on a day or in a range", Usage: "ttcli history [DATE | --days N | --from D --to D] [-p LIST] [--json]", Aliases: []string{"log"}, Examples: []string{"ttcli history", "ttcli history yesterday", "ttcli history --days 7 -p \"work\""}},
		{Name: "habits", Group: "tasks", Summary: "Habits: list, tick, untick, rename", Usage: "ttcli habits [ls [DATE] [--all] | done NAME [-d DATE] | undo NAME [-d DATE] | rename NAME NEW | delete NAME --yes]", Aliases: []string{"habit"}, Examples: []string{"ttcli habits", "ttcli habits done read", `ttcli habits rename "read" "read 20 min"`}},
		{Name: "snapshot", Group: "lists & folders", Summary: "Save a list and its tasks as JSON (before big edits)", Usage: "ttcli snapshot <list> [-o FILE]   (or: ttcli snapshot LIST > file.json)", Examples: []string{`ttcli snapshot "school" -o school-06-12-2026.json`}},
		{Name: "backup", Group: "lists & folders", Summary: "Save the whole account (every list, focus records, habits, folders) in DIR/dd-mm-yyyy", Usage: "ttcli backup DIR [--keep N] [--quiet]   (--keep N: remove dated backups beyond the newest N)", Examples: []string{"ttcli backup ~/ttcli-backup", "ttcli backup /srv/data/backups/ttcli --keep 30 --quiet"}},
		{Name: "restore-list", Group: "lists & folders", Summary: "Copy a snapshot back (dry run unless --yes)", Usage: "ttcli restore-list FILE [--into LIST] [--yes]", Examples: []string{"ttcli restore-list school-06-12-2026.json", `ttcli restore-list school-06-12-2026.json --into "school" --yes`}},
		{Name: "renumber", Group: "lists & folders", Summary: "Keep [N] titles at 1..N in custom order (dry run unless --yes)", Usage: "ttcli renumber [LIST...] [--yes] | ttcli renumber --watch [--every 60s]   (lists: ~/.config/ttcli/renumber-lists)", Examples: []string{"ttcli renumber school", "ttcli renumber school --yes", "ttcli renumber --watch"}},
		{Name: "move", Group: "tasks", Summary: "Move tasks to another list (old numbers dropped, renumbered there)", Usage: "ttcli move <number|id>... [-p FROM] --to LIST   |   ttcli move --all -p FROM --to LIST   (done/won't-do tasks move by id or with --all, keeping their date)", Aliases: []string{"mv"}, Examples: []string{"ttcli move 3 5 -p school --to ops", `ttcli move --all -p tech --to "claude ops"`}},
		{Name: "doctor", Group: "tasks", Summary: "Find and repair broken subtask links (dry run unless --yes)", Usage: "ttcli doctor [--yes]", Examples: []string{"ttcli doctor", "ttcli doctor --yes"}},
		{Name: "today", Group: "tasks", Summary: "Overdue and today's tasks, planned focus against the time left", Usage: "ttcli today [--until HH:MM] [-p LIST] [--json]", Aliases: []string{"agenda"}, Examples: []string{"ttcli today", "ttcli today --until 21:30"}},
		{Name: "review", Group: "tasks", Summary: "Weekly review: done, overdue, no date, no plan", Usage: "ttcli review [--days N] [--all] [--json]   ttcli review --time [--days N] [-p LIST] [--json]: planned vs actual per task", Examples: []string{"ttcli review", "ttcli review --all", `ttcli review --time -p "claude ops"`}},
		{Name: "note", Group: "tasks", Summary: "Edit a task's note in $EDITOR (nvim)", Usage: "ttcli note <number|id|title> [-p LIST] [--print]", Aliases: []string{"notes"}, Examples: []string{"ttcli note 5 -p school", "ttcli note 5 -p school --print"}},
		{Name: "rm", Group: "tasks", Summary: "Move tasks to the trash", Usage: "ttcli rm N N N [-p LIST]   (old form: ttcli rm <list> <task-id>)", Aliases: []string{"delete"}, Examples: []string{"ttcli rm 4 -p school", "ttcli rm 3 5 7 -p ops"}},
		{Name: "focus", Group: "focus & misc", Summary: "Pomodoro summary or live timer", Usage: "ttcli focus [DATE] | start [TASK] [-p LIST] [--duration MIN] | add TASK [-p LIST] --from HH:MM (--to HH:MM | --for 2h30) [-d DATE] [--dry-run] | stop | delete-range | records [DATE] | rename ID TITLE | …   (start TASK: the time is logged to that task; length defaults to its plan)", Examples: []string{"ttcli focus", `ttcli focus start 7 -p "claude ops"`, `ttcli focus add 12 -p home --from 07:40 --for 2h30`, "ttcli focus start --duration 5 --title test", `ttcli focus delete-range --task breakfast --from 12:08 --to 13:00 --dry-run`}},
		{Name: "pomo", Group: "focus & misc", Summary: "Short pomodoro line (tmux)", Usage: "ttcli pomo", Examples: []string{"ttcli pomo"}},
		{Name: "tui", Group: "focus & misc", Summary: "Interactive browser (tasks, calendar, pomo, habits)", Usage: "ttcli tui", Aliases: []string{"ui"}, Examples: []string{"ttcli tui"}},
		{Name: "mcp", Group: "focus & misc", Summary: "MCP server for task title and notes", Usage: "ttcli mcp", Examples: []string{"ttcli mcp"}},
		{Name: "shell", Group: "focus & misc", Summary: "Interactive REPL", Usage: "ttcli shell", Aliases: []string{"repl"}, Examples: []string{"ttcli shell"}},
		{Name: "help", Group: "focus & misc", Summary: "Help ([cmd] | gum | bt)", Usage: "ttcli help [command|gum|bt]", Examples: []string{"ttcli help tasks", "ttcli help gum", "ttcli help bt"}},
		{Name: "raw", Group: "focus & misc", Summary: "Debug API GET", Usage: "ttcli raw <api-path>", Examples: []string{"ttcli raw /api/v2/projects"}},
		{Name: "version", Group: "focus & misc", Summary: "Print version", Usage: "ttcli version", Aliases: []string{"-v", "--version"}},
	}
}

func lookupCommand(name string) (commandHelp, bool) {
	for _, c := range allCommands() {
		if stringsEqual(name, c.Name) {
			return c, true
		}
		for _, a := range c.Aliases {
			if stringsEqual(name, a) {
				return c, true
			}
		}
	}
	return commandHelp{}, false
}

func stringsEqual(a, b string) bool {
	return strings.EqualFold(a, b)
}
