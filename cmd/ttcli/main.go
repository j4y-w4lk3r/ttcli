// ttcli — a terminal client for TickTick (tasks, lists, pomodoros).
//
// Authenticated via a captured browser session (see internal/ticktick).
// This is a personal automation tool built on TickTick's private web API;
// it is not affiliated with TickTick and may break when their app changes.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/secrets"
	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
	"github.com/j4y-w4lk3r/ttcli/internal/version"
	"github.com/j4y-w4lk3r/ttcli/internal/webhook"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"tui"}
	}
	if err := runCommand(args); err != nil {
		fmt.Fprintf(os.Stderr, "ttcli: %v\n", err)
		os.Exit(1)
	}
}

func client() (*ticktick.Client, error) {
	return ticktick.New("", ticktick.CredentialOptions{})
}

func cmdLogin(args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	vault := fs.String("vault", "", "1Password vault (default Private, or $TTCLI_OP_VAULT)")
	item := fs.String("item", "", "1Password Login item title or id (default TickTick, or $TTCLI_OP_ITEM)")
	email := fs.String("email", "", "TickTick email (skip 1Password; requires --password)")
	pass := fs.String("password", "", "TickTick password (visible to other programs in ps; prefer --password-stdin)")
	passStdin := fs.Bool("password-stdin", false, "read the password from a pipe, e.g. keyhole get ... | ttcli login --email E --password-stdin (requires --email)")
	out := fs.String("out", "", "path to write the session file (default ~/.ticktick_auth.json)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	password := *pass
	if *passStdin {
		if *pass != "" {
			return fmt.Errorf("use either --password or --password-stdin, not both")
		}
		if *email == "" {
			return fmt.Errorf("--password-stdin requires --email")
		}
		p, err := passwordFromStdin()
		if err != nil {
			return err
		}
		password = p
	} else if *pass != "" {
		fmt.Fprintln(os.Stderr, "ttcli: warning: --password is visible to other programs (ps); prefer --password-stdin")
	}
	opts := ticktick.CredentialOptions{
		Vault: *vault, Item: *item, Email: *email, Password: password,
	}
	c, err := ticktick.Login(opts, *out)
	if err != nil {
		return err
	}
	fmt.Printf("✓ logged in — session saved to %s\n", c.AuthPath)
	return nil
}

func cmdLists(args []string) error {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	namesOnly := fs.Bool("names", false, "print list names only (one per line)")
	tree := fs.Bool("tree", false, "print folder tree (TickTick project groups)")
	all := fs.Bool("all", false, "include closed and NOTE lists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	ps, err := c.ListProjects()
	if err != nil {
		return err
	}
	if !*all {
		ps = ticktick.OpenProjects(ps, false)
	}
	if *tree {
		gs, err := c.ListProjectGroups()
		if err != nil {
			return err
		}
		inboxID, _ := c.InboxID()
		fmt.Print(ticktick.FormatProjectTree(ticktick.ProjectTreeWithInbox(inboxID, gs, ps)))
		return nil
	}
	if *namesOnly {
		for _, p := range ps {
			fmt.Println(p.Name)
		}
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tKIND")
	for _, p := range ps {
		kind := p.Kind
		if kind == "" {
			kind = "TASK"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", p.ID, p.Name, kind)
	}
	return w.Flush()
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	ping := fs.Bool("ping", false, "also verify API connectivity")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	st := c.Status()
	fmt.Println(version.String())
	fmt.Printf("session  %s", st.AuthPath)
	if st.SessionSaved != "" {
		fmt.Printf("  (saved %s)", st.SessionSaved)
	}
	fmt.Println()

	switch {
	case *ping:
		if err := c.Ping(); err != nil {
			fmt.Printf("api      ✗ %v\n", err)
		} else {
			fmt.Println("api      ✓ connected")
		}
	default:
		fmt.Println("api      (run with --ping to verify)")
	}

	if b := secrets.Default(); b.Available() == nil {
		switch b.CheckSignedIn() {
		case nil:
			fmt.Println("1pass    ✓ signed in (auto-refresh ok)")
		default:
			fmt.Println("1pass    · available (run `op signin` for auto-refresh)")
		}
	} else {
		fmt.Println("1pass    · not installed")
	}
	return nil
}

func cmdTasks(args []string) error {
	asJSON, args := takeJSON(args)
	if asJSON {
		jsonOut = true
	}
	fs := flag.NewFlagSet("tasks", flag.ContinueOnError)
	completed := fs.Bool("completed", false, "show completed tasks (account-wide)")
	done := fs.Bool("done", false, "alias for --completed")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if *completed || *done {
		c, err := client()
		if err != nil {
			return err
		}
		tasks, err := c.CompletedTasks()
		if err != nil {
			return err
		}
		printTasks(tasks)
		return nil
	}
	if len(rest) < 1 {
		return fmt.Errorf("usage: ttcli tasks <project-id|project-name|all> [--completed]")
	}
	c, err := client()
	if err != nil {
		return err
	}
	if strings.EqualFold(rest[0], "all") {
		tasks, err := c.AllOpenTasks()
		if err != nil {
			return err
		}
		printTasks(tasks)
		return nil
	}
	pid, err := c.ResolveProject(rest[0])
	if err != nil {
		return err
	}
	tasks, err := c.ProjectTasks(pid)
	if err != nil {
		return err
	}
	printTasks(tasks)
	return nil
}

// jsonOut: --json was given; printTasks then prints JSON (06/12/2026).
var jsonOut bool

func printTasks(tasks []ticktick.Task) {
	if jsonOut {
		names := map[string]string{}
		if c, err := client(); err == nil {
			names = listNames(c)
		}
		out := make([]taskJSON, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, toJSON(t, names, false))
		}
		_ = printJSON(out)
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "STATUS\tPRIO\tDUE\tID\tTITLE")
	for _, t := range tasks {
		status := "open"
		if t.Done() {
			status = "done"
		}
		due := dueLabel(t.DueDate, t.IsAllDay, time.Local)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", status, t.PriorityLabel(), due, t.ID, t.Title)
	}
	w.Flush()
}

func cmdDue(args []string) error {
	date, at, project, query := "", "10:00", "", ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch a {
		case "-d", "--date":
			date = next()
		case "-t", "--time":
			at = next()
		case "-p", "--project":
			project = next()
		default:
			if query == "" {
				query = a
			} else {
				query += " " + a
			}
		}
	}
	if date == "" || query == "" {
		return fmt.Errorf("usage: ttcli due <task-id|title> -d YYYY-MM-DD [-t HH:MM] [-p PROJECT]")
	}
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return fmt.Errorf("invalid date %q: %w", date, err)
	}
	parts := strings.Split(at, ":")
	if len(parts) != 2 {
		return fmt.Errorf("invalid time %q (use HH:MM)", at)
	}
	hh, err1 := strconv.Atoi(parts[0])
	mm, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return fmt.Errorf("invalid time %q (use HH:MM)", at)
	}
	d = d.Add(time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute)

	c, err := client()
	if err != nil {
		return err
	}
	var task map[string]any
	if looksLikeTaskID(query) {
		task, err = c.FindTaskByID(query)
	} else {
		task, err = c.FindTask(query)
	}
	if err != nil {
		return err
	}
	if id, _ := task["id"].(string); id != "" {
		if t, err := c.TaskByID(id); err == nil {
			rememberDate(t)
		}
	}
	if project != "" {
		pid, err := c.ResolveProject(project)
		if err != nil {
			return err
		}
		if got, _ := task["projectId"].(string); got != pid {
			return fmt.Errorf("task %q is not in project %q", query, project)
		}
	}
	if err := c.RescheduleTask(task, d); err != nil {
		return err
	}
	title, _ := task["title"].(string)
	fmt.Printf("✓ rescheduled %q → %s\n", title, d.Format("02/01/2006 15:04"))
	return nil
}

func looksLikeTaskID(s string) bool {
	return len(s) >= 20 && !strings.Contains(s, " ")
}

func cmdAdd(args []string) error {
	// Hand-rolled parse so flags may appear before OR after the title
	// (Go's flag pkg stops at the first positional arg, which would
	// otherwise swallow trailing flags into the title).
	project, prio, note := "", "none", ""
	planStr, pomosStr, dateStr, atStr := "", "", "", ""
	repeatStr, repeatFrom, remindStr, forStr, parentQ := "", "", "", "", ""
	var titleParts []string
	endOfFlags := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		if endOfFlags {
			titleParts = append(titleParts, a)
			continue
		}
		switch a {
		case "--":
			endOfFlags = true
		case "-p", "--project":
			project = next()
		case "-P", "--priority":
			prio = next()
		case "-n", "--note":
			note = next()
		case "--plan", "--est":
			planStr = next()
		case "--pomos":
			pomosStr = next()
		case "-d", "--date":
			dateStr = next()
		case "--at", "-t", "--time":
			atStr = next()
		case "--repeat":
			repeatStr = next()
		case "--repeat-from":
			repeatFrom = next()
		case "--remind":
			remindStr = next()
		case "--for":
			forStr = next()
		case "--parent":
			parentQ = next()
		default:
			// An unknown flag is a typo, not part of the title.
			if strings.HasPrefix(a, "-") && len(a) > 1 {
				return fmt.Errorf("unknown flag %q for add (a title starting with '-' goes after --: ttcli add -- %s)", a, a)
			}
			titleParts = append(titleParts, a)
		}
	}
	title := strings.TrimSpace(strings.Join(titleParts, " "))
	if title == "" {
		return fmt.Errorf("usage: %s", addUsage)
	}
	plan, err := focusPlanFromFlags(planStr, pomosStr)
	if err != nil {
		return err
	}
	sched, err := scheduleFromFlags(dateStr, atStr)
	if err != nil {
		return err
	}
	if err := addScheduleExtras(sched, forStr, remindStr); err != nil {
		return err
	}
	var anchor time.Time
	if sched != nil {
		anchor = sched.Start
	}
	rec, err := repeatFromFlags(repeatStr, repeatFrom, anchor)
	if err != nil {
		return err
	}
	if rec != nil && sched == nil {
		return fmt.Errorf("a repeat needs a date: add -d DATE")
	}
	c, err := client()
	if err != nil {
		return err
	}
	id, err := c.CreateTask(ticktick.TaskCreateInput{
		Title: title, Content: note, ProjectID: project, Priority: priorityValue(prio),
		Schedule: sched, FocusPlan: plan, Recurrence: rec,
	})
	if err != nil {
		return err
	}
	if parentQ != "" {
		if err := setParent(c, id, parentQ, false); err != nil {
			return fmt.Errorf("task %s added, but: %v", id, err)
		}
	}
	fmt.Printf("✓ added task %s%s\n", id, describePlan(plan, sched))
	if t, err := c.TaskByID(id); err == nil {
		autoRenumber(c, t.ProjectID)
	}
	return nil
}

func cmdRm(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: ttcli rm <project-id|name> <task-id>")
	}
	c, err := client()
	if err != nil {
		return err
	}
	if err := c.DeleteTask(args[0], args[1]); err != nil {
		return err
	}
	fmt.Printf("✓ deleted %s\n", args[1])
	if pid, err := c.ResolveProject(args[0]); err == nil {
		autoRenumber(c, pid)
	}
	return nil
}

func cmdPomo(args []string) error {
	all := append([]string{"--short"}, args...)
	return cmdFocus(all)
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("TTCLI_WEBHOOK_ADDR", "127.0.0.1:8787"), "listen address")
	secret := fs.String("secret", os.Getenv("TTCLI_WEBHOOK_SECRET"), "optional bearer token")
	push := fs.String("push-script", envOr("TTCLI_POMO_PUSH_SCRIPT", ""), "script to update tmux (default ~/.config/zsh/ttcli-pomo-push.sh)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := webhook.Config{Addr: *addr, Secret: *secret, PushScript: *push}
	return webhook.Serve(cfg)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseFocusDay(args []string) (time.Time, error) {
	if len(args) >= 1 {
		d, err := time.Parse("2006-01-02", args[0])
		if err != nil {
			return time.Time{}, fmt.Errorf("bad date %q (want YYYY-MM-DD): %w", args[0], err)
		}
		return d, nil
	}
	return time.Time{}, nil
}

func pomoGoal() int {
	if g := os.Getenv("TTCLI_POMO_GOAL"); g != "" {
		if n, err := strconv.Atoi(g); err == nil && n > 0 {
			return n
		}
	}
	return 30
}

func formatPomoStatus(count int) string {
	return fmt.Sprintf("%d/%d", count, pomoGoal())
}

func writePomoCache(count int) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, "ttcli")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "pomo-status")
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%d %d\n", count, time.Now().Unix())
}

func runPomoPush(count int) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	script := os.Getenv("TTCLI_POMO_PUSH_SCRIPT")
	if script == "" {
		script = filepath.Join(home, ".config", "zsh", "ttcli-pomo-push.sh")
	}
	if _, err := os.Stat(script); err != nil {
		return
	}
	cmd := exec.Command("/bin/bash", script, strconv.Itoa(count))
	_ = cmd.Run()
}

func cmdRaw(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ttcli raw <api-path>  (e.g. /api/v2/projects)")
	}
	c, err := client()
	if err != nil {
		return err
	}
	b, err := c.GetRaw(args[0])
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func priorityValue(s string) int {
	switch strings.ToLower(s) {
	case "high":
		return 5
	case "medium", "med":
		return 3
	case "low":
		return 1
	default:
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
		return 0
	}
}
