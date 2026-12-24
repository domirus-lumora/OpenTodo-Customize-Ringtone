package reminders

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

type testSink chan Reminder

func (s testSink) Deliver(r Reminder) { s <- r }

func TestRunWaitsForFirstScheduleReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(path)
	if err != nil { t.Fatal(err) }

	dueAt := time.Now().Add(-time.Second).UnixMilli()
	raw, _ := json.Marshal([]Reminder{{ID: "stale", TaskID: "deleted-task", FireAt: dueAt}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }

	// Reopen to simulate a process restart: the persisted schedule must not
	// be considered reconciled merely because it was valid in the last run.
	q, err = Open(path)
	if err != nil { t.Fatal(err) }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delivered := make(testSink, 2)
	go q.Run(ctx, delivered, nil)

	select {
	case got := <-delivered:
		t.Fatalf("stale reminder delivered before schedule reconciliation: %#v", got)
	case <-time.After(75 * time.Millisecond):
	}

	// The web app's complete schedule no longer contains that deleted task.
	if err := q.Replace([]byte("[]")); err != nil { t.Fatal(err) }
	select {
	case got := <-delivered:
		t.Fatalf("stale reminder delivered after empty replacement: %#v", got)
	case <-time.After(75 * time.Millisecond):
	}
}

func TestRunDeliversOverdueReminderAfterFirstSchedule(t *testing.T) {
	q, err := Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil { t.Fatal(err) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delivered := make(testSink, 1)
	go q.Run(ctx, delivered, nil)

	raw, _ := json.Marshal([]Reminder{{ID: "current", TaskID: "task", FireAt: time.Now().Add(-time.Second).UnixMilli()}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }

	select {
	case got := <-delivered:
		if got.ID != "current" { t.Fatalf("delivered %q, want current", got.ID) }
	case <-time.After(2 * time.Second):
		t.Fatal("current overdue reminder was not delivered after schedule publication")
	}
}
