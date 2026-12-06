package main

// plan_build.go (06/12/2026): turn the add/edit flags into ticktick inputs.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

const addUsage = `ttcli add <title> [-p LIST] [-P prio] [-n NOTE] [--plan 1h30] [-d DATE] [--at HH:MM] [--for 1h] [--remind 15m] [--repeat R] [--parent TASK]
  --plan 1h30     planned focus (30m, 45, 1h, 2h)      --pomos N     planned pomodoros (default: from --plan)
  -d DATE         today, tomorrow, DD/MM, DD/MM/YYYY   --at HH:MM    time of day (without it: all day)
  --for 1h        a time block from --at               --remind 15m  reminder before (0 = at the time, 2h, 1d)
  --repeat R      daily, weekdays, weekly, monthly, yearly or RRULE:...   --repeat-from due|done
  --parent TASK   make it a subtask of TASK (number, id or title; same list)`

const editUsage = `ttcli edit <task> [--title T] [-n NOTE] [-P prio] [-p LIST] [--plan 1h30] [-d DATE] [--at HH:MM] [--for 1h] [--remind 15m] [--repeat R] [--parent TASK]
  <task>          number ([56] or 56), id or title
  --plan 1h30     planned focus          --no-plan     remove it
  -d DATE         today, tomorrow, DD/MM, DD/MM/YYYY   --at HH:MM   --for 1h   --no-date   remove date (and repeat)
  --remind 15m    reminder before (0 = at the time)    --no-remind   remove reminders (a new date keeps the old ones)
  --repeat R      daily, weekdays, weekly, monthly, yearly or RRULE:...   --repeat-from due|done   --no-repeat
  --parent TASK   make it a subtask      --no-parent   make it a normal task again`

func focusPlanFromFlags(planStr, pomosStr string) (*ticktick.TaskFocusPlan, error) {
	if planStr == "" && pomosStr == "" {
		return nil, nil
	}
	plan := &ticktick.TaskFocusPlan{}
	if planStr != "" {
		m, err := parsePlanMinutes(planStr)
		if err != nil {
			return nil, err
		}
		plan.Minutes = m
	}
	if pomosStr != "" {
		n, err := strconv.Atoi(strings.TrimSpace(pomosStr))
		if err != nil || n < 1 || n > 60 {
			return nil, fmt.Errorf("--pomos %q: a number from 1 to 60", pomosStr)
		}
		plan.Pomos = n
		if plan.Minutes == 0 {
			plan.Minutes = n * ticktick.StandardPomoMinutes
		}
	}
	return plan, nil
}

func scheduleFromFlags(dateStr, atStr string) (*ticktick.TaskSchedule, error) {
	if dateStr == "" && atStr == "" {
		return nil, nil
	}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if dateStr != "" {
		d, err := parseDayArg(dateStr, now)
		if err != nil {
			return nil, err
		}
		day = d
	}
	s := &ticktick.TaskSchedule{Start: day, Due: day, HasDue: true, AllDay: true}
	if atStr != "" {
		h, m, err := parseClockArg(atStr)
		if err != nil {
			return nil, err
		}
		t := day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
		s.Start, s.Due, s.AllDay = t, t, false
	}
	return s, nil
}

// describePlan: " · plan 1h30 · 09/12/2026 09:00" for the confirmation line.
func describePlan(plan *ticktick.TaskFocusPlan, sched *ticktick.TaskSchedule) string {
	out := ""
	if plan != nil && plan.Minutes > 0 {
		h, m := plan.Minutes/60, plan.Minutes%60
		switch {
		case h == 0:
			out += fmt.Sprintf(" · plan %dm", m)
		case m == 0:
			out += fmt.Sprintf(" · plan %dh", h)
		default:
			out += fmt.Sprintf(" · plan %dh%02d", h, m)
		}
	}
	if sched != nil && sched.HasDue {
		if sched.AllDay {
			out += " · " + sched.Start.Format("02/01/2006")
		} else {
			out += " · " + sched.Start.Format("02/01/2006 15:04")
		}
	}
	return out
}
