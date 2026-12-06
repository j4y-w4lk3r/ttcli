package ticktick

import "testing"

func TestApplyFocusPlanClearsBothSummaries(t *testing.T) {
	task := map[string]any{
		"focusSummaries":    []any{map[string]any{"estimatedPomo": 4, "estimatedDuration": 5400, "pomoCount": 2}},
		"pomodoroSummaries": []any{map[string]any{"estimatedPomo": 4, "count": 2, "duration": 50}},
	}
	if err := applyFocusPlanToMap(task, &TaskFocusPlan{Clear: true}); err != nil {
		t.Fatal(err)
	}
	f := task["focusSummaries"].([]any)[0].(map[string]any)
	p := task["pomodoroSummaries"].([]any)[0].(map[string]any)
	if f["estimatedPomo"] != 0 || f["estimatedDuration"] != 0 || p["estimatedPomo"] != 0 {
		t.Fatalf("plan not cleared: focus %v, pomodoro %v", f, p)
	}
	if f["pomoCount"] != 2 || p["count"] != 2 || p["duration"] != 50 {
		t.Fatalf("recorded focus was changed: focus %v, pomodoro %v", f, p)
	}
}
