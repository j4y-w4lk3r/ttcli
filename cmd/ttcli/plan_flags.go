package main

// plan_flags.go (06/12/2026): the planned focus and date flags of `ttcli add` and `ttcli edit`.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var planPattern = regexp.MustCompile(`^(?:(\d+)h)?(?:(\d+)m?)?$`)

// parsePlanMinutes reads a planned focus time: 30m, 45, 1h, 1h30, 1h30m, 2h.
func parsePlanMinutes(s string) (int, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	m := planPattern.FindStringSubmatch(v)
	if v == "" || m == nil || (m[1] == "" && m[2] == "") {
		return 0, fmt.Errorf("planned time %q: use 30m, 45, 1h, 1h30 or 2h", s)
	}
	h, _ := strconv.Atoi("0" + m[1])
	min, _ := strconv.Atoi("0" + m[2])
	total := h*60 + min
	if total <= 0 || total > 24*60 {
		return 0, fmt.Errorf("planned time %q: must be between 1 minute and 24 hours", s)
	}
	return total, nil
}

// parseDayArg reads a day: today, tomorrow, DD/MM, DD/MM/YYYY or YYYY-MM-DD (local time).
func parseDayArg(s string, now time.Time) (time.Time, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	y, mo, d := now.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	switch v {
	case "today":
		return today, nil
	case "tomorrow":
		return today.AddDate(0, 0, 1), nil
	}
	for _, layout := range []string{"02/01/2006", "2/1/2006", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, v, now.Location()); err == nil {
			return t, nil
		}
	}
	for _, layout := range []string{"02/01", "2/1"} {
		if t, err := time.ParseInLocation(layout, v, now.Location()); err == nil {
			return time.Date(y, t.Month(), t.Day(), 0, 0, 0, 0, now.Location()), nil
		}
	}
	return time.Time{}, fmt.Errorf("date %q: use today, tomorrow, DD/MM, DD/MM/YYYY or YYYY-MM-DD", s)
}

// parseClockArg reads HH:MM (24h).
func parseClockArg(s string) (int, int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, 0, fmt.Errorf("time %q: use HH:MM (24h)", s)
	}
	return t.Hour(), t.Minute(), nil
}
