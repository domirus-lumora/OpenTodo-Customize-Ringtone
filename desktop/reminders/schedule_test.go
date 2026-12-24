package reminders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReplaceFiltersSortsAndPreservesUrgentSound(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	q, err := Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil { t.Fatal(err) }
	q.now = func() time.Time { return now }
	input := []Reminder{
		{ID:"later", TaskID:"t2", FireAt:now.Add(time.Hour).UnixMilli()},
		{ID:"urgent", TaskID:"t3", FireAt:now.Add(time.Minute).UnixMilli(), Urgent:true, Silent:true},
		{ID:"duplicate", TaskID:"t4", FireAt:now.Add(2*time.Minute).UnixMilli()},
		{ID:"duplicate", TaskID:"t5", FireAt:now.Add(3*time.Minute).UnixMilli()},
		{ID:"expired", TaskID:"t6", FireAt:now.Add(-2*time.Minute).UnixMilli()},
	}
	raw, _ := json.Marshal(input)
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	got := q.Snapshot()
	if len(got) != 3 { t.Fatalf("got %d reminders, want 3", len(got)) }
	if got[0].ID != "urgent" || got[0].Silent { t.Fatalf("urgent reminder should be first and audible: %#v", got[0]) }
	if got[1].ID != "duplicate" { t.Fatalf("first duplicate must win: %#v", got[1]) }
}

func TestReplaceInvalidJSONDoesNotErasePreviousSchedule(t *testing.T) {
	q, err := Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil { t.Fatal(err) }
	now := time.Now()
	q.now = func() time.Time { return now }
	raw, _ := json.Marshal([]Reminder{{ID:"keep", TaskID:"task", FireAt:now.Add(time.Hour).UnixMilli()}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	if err := q.Replace([]byte("{")); err == nil { t.Fatal("expected invalid JSON error") }
	if got := q.Snapshot(); len(got) != 1 || got[0].ID != "keep" { t.Fatalf("previous schedule lost: %#v", got) }
}

func TestOpenRejectsDuplicatePersistedReminderIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	disk := struct {
		Version int `json:"version"`
		Entries []Reminder `json:"entries"`
		Claimed map[string]int64 `json:"claimed"`
	}{Version: 1, Entries: []Reminder{
		{ID: "duplicate", TaskID: "task-a", FireAt: time.Now().Add(time.Hour).UnixMilli()},
		{ID: "duplicate", TaskID: "task-b", FireAt: time.Now().Add(2*time.Hour).UnixMilli()},
	}}
	raw, err := json.Marshal(disk)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, raw, 0o600); err != nil { t.Fatal(err) }
	if _, err := Open(path); err == nil {
		t.Fatal("expected duplicate persisted reminder IDs to be rejected")
	}
}

func TestOpenRejectsNegativePersistedFireTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	disk := struct {
		Version int `json:"version"`
		Entries []Reminder `json:"entries"`
		Claimed map[string]int64 `json:"claimed"`
	}{Version: 1, Entries: []Reminder{
		{ID: "negative-time", TaskID: "task", FireAt: -1},
	}}
	raw, err := json.Marshal(disk)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, raw, 0o600); err != nil { t.Fatal(err) }
	if _, err := Open(path); err == nil {
		t.Fatal("expected negative persisted fire time to be rejected")
	}
}

func TestSameReminderCanFireAtUpdatedTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(path)
	if err != nil { t.Fatal(err) }
	now := time.Now()
	q.now = func() time.Time { return now }
	firstAt := now.Add(-time.Minute).UnixMilli()
	first, _ := json.Marshal([]Reminder{{ID: "repeat", TaskID: "task", FireAt: firstAt}})
	if err := q.Replace(first); err != nil { t.Fatal(err) }
	if due, err := q.ClaimDue(now); err != nil || len(due) != 1 {
		t.Fatalf("first firing was not claimed: %#v, %v", due, err)
	}

	// A repeating reminder retains its identity but advances to a new firing time.
	secondAt := now.Add(time.Minute).UnixMilli()
	second, _ := json.Marshal([]Reminder{{ID: "repeat", TaskID: "task", FireAt: secondAt}})
	if err := q.Replace(second); err != nil { t.Fatal(err) }
	if due, err := q.ClaimDue(now.Add(2*time.Minute)); err != nil || len(due) != 1 || due[0].FireAt != secondAt {
		t.Fatalf("updated firing was incorrectly suppressed: %#v, %v", due, err)
	}
}

func TestOpenRejectsOversizedPersistedQueue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	if err := os.WriteFile(path, make([]byte, maxQueueFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("expected oversized persisted queue to be rejected")
	}
}

func TestClaimDueRestoresStateWhenPersistenceFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(path)
	if err != nil { t.Fatal(err) }
	now := time.Now()
	q.now = func() time.Time { return now }
	raw, _ := json.Marshal([]Reminder{{ID: "retry", TaskID: "task", FireAt: now.Add(-time.Second).UnixMilli()}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	if err := os.Remove(path); err != nil { t.Fatal(err) }
	if err := os.Mkdir(path, 0o700); err != nil { t.Fatal(err) }
	if due, err := q.ClaimDue(now); err == nil || len(due) != 0 { t.Fatalf("expected persistence failure, got %#v, %v", due, err) }
	if got := q.Snapshot(); len(got) != 1 || got[0].ID != "retry" { t.Fatalf("failed claim removed reminder: %#v", got) }
	if err := os.Remove(path); err != nil { t.Fatal(err) }
	if due, err := q.ClaimDue(now); err != nil || len(due) != 1 || due[0].ID != "retry" { t.Fatalf("claim was not retryable after persistence recovered: %#v, %v", due, err) }
}

func TestClaimDuePersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(path)
	if err != nil { t.Fatal(err) }
	now := time.Now()
	q.now = func() time.Time { return now }
	raw, _ := json.Marshal([]Reminder{{ID:"due", TaskID:"task", FireAt:now.Add(-time.Second).UnixMilli()}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	due, err := q.ClaimDue(now)
	if err != nil { t.Fatal(err) }
	if len(due) != 1 || due[0].ID != "due" { t.Fatalf("unexpected due: %#v", due) }
	reopened, err := Open(path)
	if err != nil { t.Fatal(err) }
	due, err = reopened.ClaimDue(now.Add(time.Second))
	if err != nil { t.Fatal(err) }
	if len(due) != 0 { t.Fatalf("claimed reminder replayed after restart: %#v", due) }
	if _, err := os.Stat(path); err != nil { t.Fatal(err) }
}

func TestScheduleBoundedAt500(t *testing.T) {
	q, err := Open(filepath.Join(t.TempDir(), "queue.json"))
	if err != nil { t.Fatal(err) }
	now := time.Now()
	q.now = func() time.Time { return now }
	input := make([]Reminder, MaxReminders+1)
	for i := range input { input[i] = Reminder{ID: string(rune('a'+i%26))+string(rune(i+1)), TaskID:"t", FireAt:now.Add(time.Duration(i)*time.Second).UnixMilli()} }
	raw, _ := json.Marshal(input)
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	if got := len(q.Snapshot()); got != MaxReminders { t.Fatalf("got %d, want %d", got, MaxReminders) }
}

func TestClaimDueTracksWallClockChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(path)
	if err != nil { t.Fatal(err) }
	fireAt := time.Date(2026, 12, 24, 13, 0, 0, 0, time.UTC)
	raw, _ := json.Marshal([]Reminder{{ID:"clock", TaskID:"task", FireAt:fireAt.UnixMilli()}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }

	// A backward clock adjustment must not fire an alarm before its wall-clock due time.
	if due, err := q.ClaimDue(fireAt.Add(-time.Hour)); err != nil || len(due) != 0 {
		t.Fatalf("reminder fired before wall-clock due time: %#v, %v", due, err)
	}
	// A forward adjustment (or waking after sleep) must deliver it on the next scheduler tick.
	if due, err := q.ClaimDue(fireAt.Add(time.Hour)); err != nil || len(due) != 1 || due[0].ID != "clock" {
		t.Fatalf("overdue reminder was not claimed after wall-clock advanced: %#v, %v", due, err)
	}
}

func TestAlreadyClaimedReminderIsRemovedWhenRepublished(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	q, err := Open(path)
	if err != nil { t.Fatal(err) }
	now := time.Now()
	q.now = func() time.Time { return now }
	raw, _ := json.Marshal([]Reminder{{ID:"same", TaskID:"task", FireAt:now.Add(-time.Second).UnixMilli()}})
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	if _, err := q.ClaimDue(now); err != nil { t.Fatal(err) }
	// A delayed web publication may hand the same firing over again.
	if err := q.Replace(raw); err != nil { t.Fatal(err) }
	if due, err := q.ClaimDue(now.Add(time.Second)); err != nil || len(due) != 0 {
		t.Fatalf("already claimed firing was replayed: %#v, %v", due, err)
	}
	if got := q.Snapshot(); len(got) != 0 {
		t.Fatalf("stale claimed reminder remained armed: %#v", got)
	}
}
