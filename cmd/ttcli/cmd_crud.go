package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

func cmdTree(args []string) error {
	return cmdLists(append([]string{"--tree"}, args...))
}

func cmdFolder(args []string) error {
	if len(args) == 0 {
		args = []string{"ls"}
	}
	sub := args[0]
	rest := args[1:]
	c, err := client()
	if err != nil {
		return err
	}
	switch sub {
	case "ls", "list":
		gs, err := c.ListProjectGroups()
		if err != nil {
			return err
		}
		ps, err := c.ListProjects()
		if err != nil {
			return err
		}
		inboxID, _ := c.InboxID()
		fmt.Print(ticktick.FormatProjectTree(ticktick.ProjectTreeWithInbox(inboxID, gs, ps)))
		return nil
	case "add", "mkdir", "create":
		if len(rest) < 1 {
			return fmt.Errorf("usage: ttcli folder add <name>")
		}
		name := strings.Join(rest, " ")
		id, err := c.CreateProjectGroup(name)
		if err != nil {
			return err
		}
		fmt.Printf("✓ created folder %q (%s)\n", name, id)
		return nil
	case "rename", "mv":
		if len(rest) < 2 {
			return fmt.Errorf("usage: ttcli folder rename <folder> <new-name>")
		}
		newName := rest[len(rest)-1]
		oldRef := strings.Join(rest[:len(rest)-1], " ")
		if err := c.RenameProjectGroup(oldRef, newName); err != nil {
			return err
		}
		fmt.Printf("✓ renamed folder %q → %q\n", oldRef, newName)
		return nil
	case "rm", "delete":
		if len(rest) < 1 {
			return fmt.Errorf("usage: ttcli folder rm <folder>")
		}
		ref := strings.Join(rest, " ")
		if err := c.DeleteProjectGroup(ref); err != nil {
			return err
		}
		fmt.Printf("✓ deleted folder %q\n", ref)
		return nil
	default:
		return fmt.Errorf("usage: ttcli folder [ls|add|rename|rm]")
	}
}

func cmdProject(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf(`usage:
  ttcli project add <name> [--folder FOLDER] [--color #hex]
  ttcli project rename <list> <new-name>
  ttcli project move <list> --folder FOLDER|none
  ttcli project rm <list>`)
	}
	sub := args[0]
	rest := args[1:]
	c, err := client()
	if err != nil {
		return err
	}
	switch sub {
	case "add", "create":
		name, folder, color := "", "", ""
		var nameParts []string
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			next := func() string {
				if i+1 < len(rest) {
					i++
					return rest[i]
				}
				return ""
			}
			switch a {
			case "--folder", "-f":
				folder = next()
			case "--color":
				color = next()
			default:
				nameParts = append(nameParts, a)
			}
		}
		name = strings.TrimSpace(strings.Join(nameParts, " "))
		if name == "" {
			return fmt.Errorf("usage: ttcli project add <name> [--folder FOLDER]")
		}
		id, err := c.CreateProject(name, folder, color, "TASK")
		if err != nil {
			return err
		}
		fmt.Printf("✓ created list %q (%s)\n", name, id)
		return nil
	case "rename":
		if len(rest) < 2 {
			return fmt.Errorf("usage: ttcli project rename <list> <new-name>")
		}
		newName := rest[len(rest)-1]
		ref := strings.Join(rest[:len(rest)-1], " ")
		if err := c.RenameProject(ref, newName); err != nil {
			return err
		}
		fmt.Printf("✓ renamed list %q → %q\n", ref, newName)
		return nil
	case "move", "mv":
		ref, folder := "", ""
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch a {
			case "--folder", "-f":
				if i+1 < len(rest) {
					i++
					folder = rest[i]
				}
			default:
				if ref == "" {
					ref = a
				}
			}
		}
		if ref == "" || folder == "" {
			return fmt.Errorf("usage: ttcli project move <list> --folder FOLDER|none")
		}
		if err := c.MoveProject(ref, folder); err != nil {
			return err
		}
		fmt.Printf("✓ moved list %q → folder %q\n", ref, folder)
		return nil
	case "rm", "delete":
		if len(rest) < 1 {
			return fmt.Errorf("usage: ttcli project rm <list>")
		}
		ref := strings.Join(rest, " ")
		if err := c.DeleteProject(ref); err != nil {
			return err
		}
		fmt.Printf("✓ deleted list %q\n", ref)
		return nil
	default:
		return fmt.Errorf("unknown project subcommand %q", sub)
	}
}

func cmdEdit(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: %s", editUsage)
	}
	query := args[0]
	var title, note, project, prio string
	planStr, pomosStr, dateStr, atStr := "", "", "", ""
	setTitle, noPlan, noDate := false, false, false
	repeatStr, repeatFrom, remindStr, forStr, parentQ := "", "", "", "", ""
	noRepeat, noRemind, noParent := false, false, false
	for i := 1; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch a {
		case "--title", "-t":
			title = next()
			setTitle = true
		case "-n", "--note":
			note = next()
		case "-P", "--priority":
			prio = next()
		case "-p", "--project", "--list":
			project = next()
		case "--plan", "--est":
			planStr = next()
		case "--pomos":
			pomosStr = next()
		case "--no-plan":
			noPlan = true
		case "-d", "--date":
			dateStr = next()
		case "--at", "--time":
			atStr = next()
		case "--no-date":
			noDate = true
		case "--repeat":
			repeatStr = next()
		case "--repeat-from":
			repeatFrom = next()
		case "--no-repeat":
			noRepeat = true
		case "--remind":
			remindStr = next()
		case "--no-remind":
			noRemind = true
		case "--for":
			forStr = next()
		case "--parent":
			parentQ = next()
		case "--no-parent":
			noParent = true
		default:
			return fmt.Errorf("unknown flag %q (see: ttcli help edit)", a)
		}
	}
	edit := ticktick.TaskEdit{Project: project}
	if setTitle {
		edit.Title = &title
	}
	if note != "" {
		edit.Content = &note
	}
	if prio != "" {
		p := priorityValue(prio)
		edit.Priority = &p
	}
	if noPlan && (planStr != "" || pomosStr != "") {
		return fmt.Errorf("--no-plan and --plan/--pomos together: pick one")
	}
	if noDate && (dateStr != "" || atStr != "") {
		return fmt.Errorf("--no-date and -d/--at together: pick one")
	}
	plan, err := focusPlanFromFlags(planStr, pomosStr)
	if err != nil {
		return err
	}
	if noPlan {
		plan = &ticktick.TaskFocusPlan{Clear: true}
	}
	sched, err := scheduleFromFlags(dateStr, atStr)
	if err != nil {
		return err
	}
	if err := addScheduleExtras(sched, forStr, remindStr); err != nil {
		return err
	}
	for _, both := range [][3]any{{noRepeat, repeatStr != "", "--no-repeat and --repeat"}, {noRemind, remindStr != "", "--no-remind and --remind"}, {noParent, parentQ != "", "--no-parent and --parent"}} {
		if both[0].(bool) && both[1].(bool) {
			return fmt.Errorf("%s together: pick one", both[2])
		}
	}
	var anchor time.Time
	if sched != nil {
		anchor = sched.Start
	}
	rec, err := repeatFromFlags(repeatStr, repeatFrom, anchor)
	if err != nil {
		return err
	}
	edit.FocusPlan, edit.Schedule, edit.ClearDue = plan, sched, noDate
	edit.Recurrence, edit.ClearRecurrence, edit.ClearReminder = rec, noRepeat || noDate, noRemind
	parentChange := parentQ != "" || noParent
	if edit.Title == nil && edit.Content == nil && edit.Priority == nil && edit.Project == "" &&
		edit.FocusPlan == nil && edit.Schedule == nil && !edit.ClearDue &&
		edit.Recurrence == nil && !edit.ClearRecurrence && !edit.ClearReminder && !parentChange {
		return fmt.Errorf("nothing to edit (see: ttcli help edit)")
	}
	c, err := client()
	if err != nil {
		return err
	}
	onlyParent := parentChange && edit.Title == nil && edit.Content == nil && edit.Priority == nil &&
		edit.Project == "" && edit.FocusPlan == nil && edit.Schedule == nil && !edit.ClearDue &&
		edit.Recurrence == nil && !edit.ClearRecurrence && !edit.ClearReminder
	if edit.Schedule != nil || edit.ClearDue {
		if t, err := openTask(c, query); err == nil {
			rememberDate(t)
		}
	}
	if !onlyParent {
		if err := c.EditTask(query, edit); err != nil {
			return err
		}
	}
	if parentChange {
		t, err := openTask(c, query)
		if err != nil {
			return err
		}
		if err := setParent(c, t.ID, parentQ, noParent); err != nil {
			return err
		}
	}
	fmt.Printf("✓ updated task %q\n", query)
	return nil
}
