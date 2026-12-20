package focus

import (
	"errors"
	"testing"
	"time"

	"github.com/j4y-w4lk3r/ttcli/internal/ticktick"
)

// fakeSender stands in for TickTick: down while offline is true.
type fakeSender struct {
	offline bool
	got     []ticktick.LogPomodoroInput
}

func (f *fakeSender) install(t *testing.T) {
	t.Helper()
	old := sendPomodoro
	sendPomodoro = func(_ *ticktick.Client, in ticktick.LogPomodoroInput) (string, error) {
		if f.offline {
			return "", errors.New("dial tcp: network is unreachable")
		}
		f.got = append(f.got, in)
		return in.ID, nil
	}
	t.Cleanup(func() { sendPomodoro = old })
}

func TestLogQueuesWhenOfflineAndFlushSendsTheSameRecord(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &fakeSender{offline: true}
	f.install(t)
	c := &ticktick.Client{}
	start := time.Date(2026, 12, 14, 10, 16, 0, 0, time.UTC)
	in := ticktick.LogPomodoroInput{TaskID: "t1", TaskTitle: "[62] VPS", StartedAt: start, Elapsed: 55 * time.Minute, PauseDuration: time.Minute}

	id, queued, err := Log(c, in)
	if !queued || err == nil || id == "" {
		t.Fatalf("offline: queued=%v err=%v id=%q, want queued with the reason", queued, err, id)
	}
	// Still offline: nothing sent, nothing dropped.
	if sent, left, err := FlushOutbox(c); sent != 0 || left != 1 || err == nil {
		t.Fatalf("offline flush: sent=%d left=%d err=%v", sent, left, err)
	}
	items, _ := Outbox()
	if len(items) != 1 || items[0].Attempts != 2 || items[0].Elapsed != 55*time.Minute {
		t.Fatalf("outbox after failed flush: %+v", items)
	}

	f.offline = false
	if sent, left, err := FlushOutbox(c); sent != 1 || left != 0 || err != nil {
		t.Fatalf("online flush: sent=%d left=%d err=%v", sent, left, err)
	}
	if len(f.got) != 1 {
		t.Fatalf("sent %d records, want 1", len(f.got))
	}
	g := f.got[0]
	if g.ID != id || g.TaskID != "t1" || !g.StartedAt.Equal(start) || g.Elapsed != 55*time.Minute || g.PauseDuration != time.Minute {
		t.Fatalf("sent record differs from the queued one: %+v", g)
	}
	if items, _ := Outbox(); len(items) != 0 {
		t.Fatalf("outbox not empty after send: %+v", items)
	}
}

func TestLogWithoutClientQueues(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, queued, _ := Log(nil, ticktick.LogPomodoroInput{TaskID: "t1", StartedAt: time.Now(), Elapsed: time.Minute})
	if !queued {
		t.Fatal("no client: the record must be queued")
	}
	if items, _ := Outbox(); len(items) != 1 {
		t.Fatalf("outbox: %+v", items)
	}
}

func TestFlushKeepsLaterRecordsWhenOneFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &fakeSender{offline: true}
	f.install(t)
	c := &ticktick.Client{}
	for i := 0; i < 3; i++ {
		Log(c, ticktick.LogPomodoroInput{TaskID: "t", StartedAt: time.Now(), Elapsed: time.Duration(i+1) * time.Minute})
	}
	if _, left, _ := FlushOutbox(c); left != 3 {
		t.Fatalf("left=%d, want all 3 kept", left)
	}
	f.offline = false
	if sent, left, _ := FlushOutbox(c); sent != 3 || left != 0 {
		t.Fatalf("sent=%d left=%d", sent, left)
	}
}

// A timer that ends while TickTick is down: dismiss clears the session, and the
// planned time must be in the outbox, not gone.
func TestFinalizeDismissOfflineKeepsPlannedTime(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := &fakeSender{offline: true}
	f.install(t)
	c := &ticktick.Client{}
	s, err := Start(30*time.Minute, "t1", "Task", "p1", "Proj")
	if err != nil {
		t.Fatal(err)
	}
	s.StartedAt = time.Now().UTC().Add(-30 * time.Minute)
	s.SegmentStartedAt = s.StartedAt
	if err := s.EnterAwaitingDismiss(); err != nil {
		t.Fatal(err)
	}
	if err := FinalizeDismiss(c); err != nil {
		t.Fatalf("FinalizeDismiss: %v", err)
	}
	if after, _ := Load(); after.Active() {
		t.Fatal("session still active after dismiss")
	}
	items, _ := Outbox()
	if len(items) != 1 || items[0].Elapsed != 30*time.Minute || items[0].TaskID != "t1" {
		t.Fatalf("outbox: %+v", items)
	}
}
