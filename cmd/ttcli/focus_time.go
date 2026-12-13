package main

// focus_time.go (13/12/2026): planned vs actual time per task.
// Actual time = the focus records (pomodoros) linked to the task, overtime
// included. TickTick does not add logged records to the task's own
// focusSummaries, so the records are the only source of truth.

import (
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

type timeRow struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	List          string  `json:"list"`
	Status        string  `json:"status"`
	PlanMinutes   int     `json:"plan_minutes"`
	ActualMinutes int     `json:"actual_minutes"`
	Ratio         float64 `json:"ratio,omitempty"`
}

type timeGroup struct {
	List          string  `json:"list"`
	Tasks         int     `json:"tasks"`
	PlanMinutes   int     `json:"plan_minutes"`
	ActualMinutes int     `json:"actual_minutes"`
	Factor        float64 `json:"factor"`
}

// focusSecondsByTask adds up record lengths per linked task id.
func focusSecondsByTask(recs []ticktick.FocusRecord) map[string]int64 {
	out := map[string]int64{}
	for _, r := range recs {
		if len(r.Tasks) == 0 || r.Tasks[0].TaskID == "" {
			continue
		}
		out[r.Tasks[0].TaskID] += int64(ticktick.RecordDuration(r).Seconds() + 0.5)
	}
	return out
}

// timeFactors: per list, done tasks that have both a plan and logged time.
// Factor = actual / plan (1.5 = took 50% longer than planned).
func timeFactors(rows []timeRow) []timeGroup {
	by := map[string]*timeGroup{}
	all := &timeGroup{List: "all"}
	for _, r := range rows {
		if r.Status != "done" || r.PlanMinutes == 0 || r.ActualMinutes == 0 {
			continue
		}
		g := by[r.List]
		if g == nil {
			g = &timeGroup{List: r.List}
			by[r.List] = g
		}
		for _, x := range []*timeGroup{g, all} {
			x.Tasks++
			x.PlanMinutes += r.PlanMinutes
			x.ActualMinutes += r.ActualMinutes
		}
	}
	var out []timeGroup
	for _, g := range by {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].List < out[j].List })
	if all.Tasks > 0 {
		out = append(out, *all)
	}
	for i := range out {
		out[i].Factor = float64(out[i].ActualMinutes) / float64(out[i].PlanMinutes)
	}
	return out
}

func hm(min int) string {
	if min < 60 {
		return fmt.Sprintf("%dm", min)
	}
	return fmt.Sprintf("%dh%02dm", min/60, min%60)
}

// ttcli review --time [--days N] [-p LIST] [--json]
func cmdReviewTime(args []string) error {
	asJSON, args := takeJSON(args)
	list, args, err := takeListFlag(args)
	if err != nil {
		return err
	}
	days := 30
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--time":
		case "--days":
			if i+1 >= len(args) {
				return fmt.Errorf("--days needs a number")
			}
			i++
			if _, err := fmt.Sscanf(args[i], "%d", &days); err != nil || days < 1 || days > 366 {
				return fmt.Errorf("--days: 1 to 366")
			}
		default:
			return fmt.Errorf("usage: ttcli review --time [--days N] [-p LIST] [--json]")
		}
	}
	c, err := client()
	if err != nil {
		return err
	}
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -(days - 1))
	var recs []ticktick.FocusRecord
	for s := from; s.Before(now); s = s.AddDate(0, 0, 30) {
		e := s.AddDate(0, 0, 30)
		if e.After(now) {
			e = now
		}
		r, err := c.FocusForRange(s, e)
		if err != nil {
			return err
		}
		recs = append(recs, r...)
	}
	seen := map[string]bool{}
	var uniq []ticktick.FocusRecord
	for _, r := range recs {
		if !seen[r.ID] {
			seen[r.ID] = true
			uniq = append(uniq, r)
		}
	}
	secs := focusSecondsByTask(uniq)

	open, err := c.AllOpenTasks()
	if err != nil {
		return err
	}
	done, err := c.TasksCompletedBetween(from, now)
	if err != nil {
		return err
	}
	tasks := append(open, done...)
	if tasks, err = inList(c, tasks, list); err != nil {
		return err
	}
	names := listNames(c)
	var rows []timeRow
	untimed := 0
	for _, t := range tasks {
		plan, _ := planMinutes(t)
		actual := int((secs[t.ID] + 30) / 60)
		if actual == 0 {
			if t.Done() && plan > 0 {
				untimed++
			}
			continue
		}
		r := timeRow{ID: t.ID, Title: t.Title, List: names[t.ProjectID], Status: statusWord(t), PlanMinutes: plan, ActualMinutes: actual}
		if plan > 0 {
			r.Ratio = float64(actual) / float64(plan)
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].List != rows[j].List {
			return rows[i].List < rows[j].List
		}
		return rows[i].Title < rows[j].Title
	})
	groups := timeFactors(rows)
	if asJSON {
		return printJSON(map[string]any{"days": days, "tasks": rows, "factors": groups, "done_without_focus": untimed})
	}
	fmt.Printf("time %s to %s: focus records linked to tasks\n\n", from.Format("02/01/2006"), now.Format("02/01/2006"))
	if len(rows) == 0 {
		fmt.Println("no focus records linked to tasks yet (ttcli focus start TASK -p LIST)")
	} else {
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "LIST\tTASK\tPLAN\tACTUAL\t×\tSTATUS")
		for _, r := range rows {
			ratio := "-"
			if r.Ratio > 0 {
				ratio = fmt.Sprintf("%.2f", r.Ratio)
			}
			title := r.Title
			if len([]rune(title)) > 48 {
				title = string([]rune(title)[:47]) + "…"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", r.List, title, hm(r.PlanMinutes), hm(r.ActualMinutes), ratio, r.Status)
		}
		w.Flush()
	}
	if len(groups) > 0 {
		fmt.Println("\nfactor per list (done tasks with a plan and logged time; 1.50 = 50% longer than planned):")
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		for _, g := range groups {
			fmt.Fprintf(w, "  %s\t%d tasks\tplan %s\tactual %s\t×%.2f\n", g.List, g.Tasks, hm(g.PlanMinutes), hm(g.ActualMinutes), g.Factor)
		}
		w.Flush()
	}
	if untimed > 0 {
		fmt.Printf("\n%d task(s) with a plan were done without any focus record (not in the factors)\n", untimed)
	}
	return nil
}
