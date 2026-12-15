package main

// focus_add.go (15/12/2026): ttcli focus add — log focus time that already
// happened (the CLI form of the TUI's add-focus form).

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// focusAddSpan works out start and end from --from plus --to or --for.
func focusAddSpan(day time.Time, from, to, dur string, now time.Time) (time.Time, time.Time, error) {
	if from == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("--from HH:MM is required")
	}
	if (to == "") == (dur == "") {
		return time.Time{}, time.Time{}, fmt.Errorf("give one of --to HH:MM or --for 2h30")
	}
	h, m, err := parseClockArg(from)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, day.Location())
	var end time.Time
	if to != "" {
		h2, m2, err := parseClockArg(to)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		end = time.Date(day.Year(), day.Month(), day.Day(), h2, m2, 0, 0, day.Location())
		if !end.After(start) {
			end = end.AddDate(0, 0, 1) // 23:30 to 00:30 runs past midnight
		}
	} else {
		mins, err := parsePlanMinutes(dur)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("--for: %v", err)
		}
		end = start.Add(time.Duration(mins) * time.Minute)
	}
	if end.Sub(start) > 24*time.Hour {
		return time.Time{}, time.Time{}, fmt.Errorf("focus longer than 24 hours")
	}
	if end.After(now.Add(time.Minute)) {
		return time.Time{}, time.Time{}, fmt.Errorf("the focus would end at %s, in the future; use ttcli focus start for a live timer", end.Format("02/01/2006 15:04"))
	}
	return start, end, nil
}

// ttcli focus add TASK [-p LIST] --from HH:MM (--to HH:MM | --for 2h30) [-d DATE] [--dry-run]
func cmdFocusAdd(args []string) error {
	listRef, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	var words []string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		words, args = append(words, args[0]), args[1:]
	}
	fs := flag.NewFlagSet("focus add", flag.ContinueOnError)
	from := fs.String("from", "", "start HH:MM (24h)")
	to := fs.String("to", "", "end HH:MM (24h)")
	dur := fs.String("for", "", "length: 25m, 1h, 2h30")
	date := fs.String("d", "today", "day: today, DD/MM, DD/MM/YYYY")
	dry := fs.Bool("dry-run", false, "show what would be logged, change nothing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	words = append(words, fs.Args()...)
	ref := strings.TrimSpace(strings.Join(words, " "))
	if ref == "" {
		return fmt.Errorf("usage: ttcli focus add TASK [-p LIST] --from HH:MM (--to HH:MM | --for 2h30) [-d DATE] [--dry-run]")
	}
	now := time.Now()
	day, err := parseDayArg(*date, now)
	if err != nil {
		return err
	}
	start, end, err := focusAddSpan(day, *from, *to, *dur, now)
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	// openTaskIn also finds a done task by its id, so time can be logged after closing it.
	t, err := openTaskIn(c, ref, listRef)
	if err != nil {
		return err
	}
	project := listNames(c)[t.ProjectID]
	span := fmt.Sprintf("%s %s-%s (%s)", start.Format("02/01/2006"), start.Format("15:04"), end.Format("15:04"), formatDuration(end.Sub(start)))
	if *dry {
		fmt.Printf("would log %s on %q (%s); nothing changed\n", span, t.Title, project)
		return nil
	}
	id, err := c.LogPomodoro(ticktick.LogPomodoroInput{
		TaskID:      t.ID,
		TaskTitle:   t.Title,
		ProjectName: project,
		StartedAt:   start,
		Elapsed:     end.Sub(start),
	})
	if err != nil {
		return err
	}
	fmt.Printf("✓ logged %s on %q (%s) · record %s\n", span, t.Title, project, id)
	return nil
}
