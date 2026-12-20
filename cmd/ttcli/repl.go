package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/j4y-w4lk3r/ttcli/internal/version"
)

func cmdShell(_ []string) error {
	os.Setenv("TTCLI_SHELL", "1")
	defer os.Unsetenv("TTCLI_SHELL")
	in := bufio.NewReader(os.Stdin)
	fmt.Println("ttcli shell — interactive mode (type help, exit to quit)")
	fmt.Println("  tab-completion: install with  make install-completions")
	for {
		fmt.Print("ttcli> ")
		line, err := in.ReadString('\n')
		if err != nil {
			return nil
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch strings.ToLower(line) {
		case "exit", "quit", "q":
			return nil
		case "help", "?":
			printHelp(os.Stdout)
			continue
		}
		if err := dispatchLine(line); err != nil {
			fmt.Fprintf(os.Stderr, "ttcli: %v\n", err)
		}
	}
}

// dispatchLine parses one REPL line and runs it like a shell command.
func dispatchLine(line string) error {
	fields := splitShellLine(line)
	if len(fields) == 0 {
		return nil
	}
	return runCommand(fields)
}

func runCommand(args []string) error {
	if len(args) == 0 {
		return nil
	}
	// `ttcli <cmd> --help` (or -h) anywhere before a literal "--" shows that
	// command's help and never runs it. Without this, `ttcli add --help`
	// created a task titled "--help".
	if args[0] != "help" && wantsHelp(args[1:]) {
		if _, ok := lookupCommand(args[0]); ok {
			return cmdHelp(args[:1])
		}
	}
	switch args[0] {
	case "help", "-h", "--help":
		return cmdHelp(args[1:])
	case "login":
		return cmdLogin(args[1:])
	case "ls", "lists", "projects":
		return cmdLists(args[1:])
	case "tree":
		return cmdTree(args[1:])
	case "folders":
		return cmdFolder(args[1:])
	case "folder":
		if len(args) > 1 && args[1] == "order" {
			return cmdFolderOrder(args[2:])
		}
		return cmdFolder(args[1:])
	case "project", "list":
		if len(args) > 1 && args[1] == "order" {
			return cmdProjectOrder(args[2:])
		}
		return cmdProject(args[1:])
	case "edit":
		return cmdEdit(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "tasks":
		return cmdTasks(args[1:])
	case "due", "schedule":
		for _, a := range args[1:] {
			if a == "--undo" {
				return cmdDueUndo()
			}
		}
		return cmdDue(args[1:])
	case "add":
		return cmdAdd(args[1:])
	case "done":
		if refs, _, ok := bulkRefs(args[1:]); ok && len(refs) > 1 {
			return cmdBulk("done", args[1:])
		}
		return cmdDone(args[1:])
	case "rm", "delete":
		// old form "rm LIST ID": only when LIST is not itself a task id or number
		oldForm := len(args) == 3 && isTaskID(args[2]) && !isTaskID(args[1]) && !taskNumberQuery.MatchString(args[1])
		if _, _, ok := bulkRefs(args[1:]); ok && !oldForm {
			return cmdBulk("rm", args[1:])
		}
		return cmdRm(args[1:])
	case "move", "mv":
		return cmdMove(args[1:])
	case "today", "agenda":
		return cmdToday(args[1:])
	case "review":
		return cmdReview(args[1:])
	case "note", "notes":
		return cmdNote(args[1:])
	case "__complete":
		return cmdComplete(args[1:])
	case "doctor":
		return cmdDoctor(args[1:])
	case "show", "info":
		return cmdShow(args[1:])
	case "find", "search":
		return cmdFind(args[1:])
	case "reopen", "undone":
		return cmdReopen(args[1:])
	case "wontdo", "won't-do", "skip":
		if refs, _, ok := bulkRefs(args[1:]); ok && len(refs) > 1 {
			return cmdBulk("wontdo", args[1:])
		}
		return cmdWontDo(args[1:])
	case "trash":
		return cmdTrash(args[1:])
	case "restore":
		return cmdRestore(args[1:])
	case "history", "log":
		return cmdHistory(args[1:])
	case "habits", "habit":
		return cmdHabits(args[1:])
	case "snapshot":
		return cmdSnapshot(args[1:])
	case "backup":
		return cmdBackup(args[1:])
	case "renumber":
		return cmdRenumber(args[1:])
	case "restore-list":
		return cmdRestoreList(args[1:])
	case "focus":
		if len(args) > 1 && (args[1] == "records" || args[1] == "rename") {
			return cmdFocusRecords(args[1:])
		}
		return cmdFocus(args[1:])
	case "pomo":
		return cmdPomo(args[1:])
	case "tui", "ui":
		return cmdTui(args[1:])
	case "mcp":
		return cmdMCP(args[1:])
	case "shell", "repl":
		if isNestedShell() {
			fmt.Println("(already in shell)")
			return nil
		}
		return cmdShell(args[1:])
	case "serve", "webhook":
		return cmdServe(args[1:])
	case "raw":
		return cmdRaw(args[1:])
	case "debug":
		return cmdDebug(args[1:])
	case "version", "-v", "--version", "-version":
		fmt.Println(version.String())
		return nil
	default:
		return fmt.Errorf("unknown command: %s (type help)", args[0])
	}
}

func isNestedShell() bool {
	return os.Getenv("TTCLI_SHELL") == "1"
}

// splitShellLine splits on spaces but respects single/double quotes.
func splitShellLine(line string) []string {
	var out []string
	var cur strings.Builder
	inQuote := rune(0)
	for _, r := range line {
		switch {
		case inQuote != 0:
			if r == inQuote {
				inQuote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			inQuote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// wantsHelp reports whether -h or --help appears before a "--" end-of-flags marker.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}
