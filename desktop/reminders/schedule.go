// Package reminders implements the durable, local reminder queue used by the
// Windows desktop shell. Its JSON input follows bridge v1 ShellReminder exactly.
package reminders

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	MaxReminders = 500
	Horizon      = 8 * 24 * time.Hour
	grace        = time.Minute
	maxID        = 100
	maxQueueFileBytes = 1 << 20
)

type Reminder struct {
	ID     string `json:"id"`
	TaskID string `json:"taskId"`
	FireAt int64  `json:"fireAt"` // Unix milliseconds, matching the native-shell bridge.
	Title  string `json:"title,omitempty"`
	Due    string `json:"due,omitempty"`
	Urgent bool   `json:"urgent,omitempty"`
	Silent bool   `json:"silent,omitempty"`
}

type Queue struct {
	mu        sync.Mutex
	path      string
	entries   []Reminder
	claimed   map[string]int64
	now       func() time.Time
	ready     chan struct{}
	readyOnce sync.Once
}

func Open(path string) (*Queue, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("reminder queue path is empty")
	}
	q := &Queue{path: path, claimed: make(map[string]int64), now: time.Now, ready: make(chan struct{})}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create reminder queue directory: %w", err)
	}
	if err := q.load(); err != nil {
		return nil, err
	}
	return q, nil
}

// Replace validates and atomically replaces the complete schedule. Invalid JSON
// is an error (unlike Android's tolerant parser), so a broken handover never
// silently erases a previously working schedule.
func (q *Queue) Replace(raw []byte) error {
	var incoming []Reminder
	if err := json.Unmarshal(raw, &incoming); err != nil {
		return fmt.Errorf("decode reminder schedule: %w", err)
	}
	now := q.now().UnixMilli()
	seen := make(map[string]bool)
	valid := make([]Reminder, 0, len(incoming))
	for _, r := range incoming {
		if len(r.ID) == 0 || len(r.ID) > maxID || len(r.TaskID) == 0 || len(r.TaskID) > maxID || r.FireAt < 0 {
			continue
		}
		if r.FireAt < now-int64(grace/time.Millisecond) || r.FireAt > now+int64(Horizon/time.Millisecond) {
			continue
		}
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		r.Title = truncateUTF8(r.Title, 200)
		r.Due = truncateUTF8(r.Due, 100)
		// Urgent reminders always ring; account-level ordinary reminder mute
		// must never suppress an explicitly urgent alarm.
		if r.Urgent { r.Silent = false }
		valid = append(valid, r)
	}
	sort.SliceStable(valid, func(i, j int) bool { return valid[i].FireAt < valid[j].FireAt })
	if len(valid) > MaxReminders { valid = valid[:MaxReminders] }

	q.mu.Lock()
	defer q.mu.Unlock()
	q.pruneClaimsLocked(now)
	old := q.entries
	q.entries = valid
	if err := q.persistLocked(); err != nil {
		q.entries = old
		return err
	}
	// A restored disk schedule may contain reminders for tasks that were
	// completed or deleted while the desktop app was closed. Do not deliver
	// it until the web app has published its current complete schedule.
	q.readyOnce.Do(func() { close(q.ready) })
	return nil
}

// Snapshot returns a defensive copy of the currently armed reminders.
func (q *Queue) Snapshot() []Reminder {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Reminder, len(q.entries))
	copy(out, q.entries)
	return out
}

// ClaimDue removes due entries and persists that removal before returning them.
// This gives at-most-once delivery across restarts: a reminder is never replayed
// after it has been claimed, even if the process exits while playing its sound.
func (q *Queue) ClaimDue(now time.Time) ([]Reminder, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	ms := now.UnixMilli()
	q.pruneClaimsLocked(ms)
	var due, pending []Reminder
	previousClaims := make(map[string]int64)
	changed := false
	for _, r := range q.entries {
		if r.FireAt <= ms {
			changed = true
			if q.claimed[r.ID] != r.FireAt {
				due = append(due, r)
				if previous, ok := q.claimed[r.ID]; ok {
					previousClaims[r.ID] = previous
				}
				q.claimed[r.ID] = r.FireAt
			}
		} else {
			pending = append(pending, r)
		}
	}
	if !changed { return nil, nil }
	oldEntries := q.entries
	q.entries = pending
	if err := q.persistLocked(); err != nil {
		q.entries = oldEntries
		for _, r := range due {
			if previous, ok := previousClaims[r.ID]; ok {
				q.claimed[r.ID] = previous
			} else {
				delete(q.claimed, r.ID)
			}
		}
		return nil, err
	}
	return due, nil
}

func (q *Queue) load() error {
	info, err := os.Stat(q.path)
	if errors.Is(err, os.ErrNotExist) { return nil }
	if err != nil { return fmt.Errorf("stat reminder queue: %w", err) }
	if !info.Mode().IsRegular() { return errors.New("reminder queue must be a regular file") }
	if info.Size() < 0 || info.Size() > maxQueueFileBytes {
		return fmt.Errorf("reminder queue file exceeds %d bytes", maxQueueFileBytes)
	}
	file, err := os.Open(q.path)
	if err != nil { return fmt.Errorf("open reminder queue: %w", err) }
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxQueueFileBytes+1))
	if err != nil { return fmt.Errorf("read reminder queue: %w", err) }
	if len(data) > maxQueueFileBytes {
		return fmt.Errorf("reminder queue file exceeds %d bytes", maxQueueFileBytes)
	}
	var disk struct {
		Version int `json:"version"`
		Entries []Reminder `json:"entries"`
		Claimed map[string]int64 `json:"claimed"`
	}
	if err := json.Unmarshal(data, &disk); err != nil { return fmt.Errorf("decode saved reminder queue: %w", err) }
	if disk.Version != 1 { return fmt.Errorf("unsupported reminder queue version %d", disk.Version) }
	if len(disk.Entries) > MaxReminders {
		return fmt.Errorf("saved reminder queue contains more than %d entries", MaxReminders)
	}
	seen := make(map[string]bool, len(disk.Entries))
	q.entries = make([]Reminder, 0, len(disk.Entries))
	for _, r := range disk.Entries {
		if len(r.ID) == 0 || len(r.ID) > maxID || len(r.TaskID) == 0 || len(r.TaskID) > maxID {
			return errors.New("saved reminder queue contains an invalid reminder identity")
		}
		if r.FireAt < 0 {
			return fmt.Errorf("saved reminder queue contains a negative fire time for reminder %q", r.ID)
		}
		if seen[r.ID] {
			return fmt.Errorf("saved reminder queue contains duplicate reminder ID %q", r.ID)
		}
		seen[r.ID] = true
		r.Title = truncateUTF8(r.Title, 200)
		r.Due = truncateUTF8(r.Due, 100)
		if r.Urgent { r.Silent = false }
		q.entries = append(q.entries, r)
	}
	sort.SliceStable(q.entries, func(i, j int) bool { return q.entries[i].FireAt < q.entries[j].FireAt })
	q.claimed = disk.Claimed
	if q.claimed == nil { q.claimed = make(map[string]int64) }
	for id := range q.claimed {
		if len(id) == 0 || len(id) > maxID {
			delete(q.claimed, id)
		}
	}
	q.pruneClaimsLocked(time.Now().UnixMilli())
	return nil
}

func (q *Queue) persistLocked() error {
	data, err := json.Marshal(struct {
		Version int `json:"version"`
		Entries []Reminder `json:"entries"`
		Claimed map[string]int64 `json:"claimed"`
	}{1, q.entries, q.claimed})
	if err != nil { return fmt.Errorf("encode reminder queue: %w", err) }
	dir := filepath.Dir(q.path)
	tmp, err := os.CreateTemp(dir, ".reminders-*.tmp")
	if err != nil { return fmt.Errorf("create reminder queue temp file: %w", err) }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil { tmp.Close(); return err }
	if _, err := tmp.Write(data); err != nil { tmp.Close(); return fmt.Errorf("write reminder queue: %w", err) }
	if err := tmp.Sync(); err != nil { tmp.Close(); return fmt.Errorf("sync reminder queue: %w", err) }
	if err := tmp.Close(); err != nil { return fmt.Errorf("close reminder queue: %w", err) }
	if err := os.Rename(tmpName, q.path); err != nil { return fmt.Errorf("replace reminder queue: %w", err) }
	return nil
}


// truncateUTF8 limits a string by bytes without cutting a multi-byte rune.
func truncateUTF8(s string, max int) string {
	if len(s) <= max { return s }
	s = s[:max]
	for !utf8.ValidString(s) { s = s[:len(s)-1] }
	return s
}

// Keep only recent delivery keys; this bounds the persisted deduplication map.
func (q *Queue) pruneClaimsLocked(now int64) {
	cutoff := now - int64(24*time.Hour/time.Millisecond)
	for id, at := range q.claimed {
		if at < cutoff { delete(q.claimed, id) }
	}
	if len(q.claimed) <= 1000 { return }
	type claim struct { id string; at int64 }
	all := make([]claim, 0, len(q.claimed))
	for id, at := range q.claimed { all = append(all, claim{id, at}) }
	sort.Slice(all, func(i, j int) bool { return all[i].at > all[j].at })
	for _, old := range all[1000:] { delete(q.claimed, old.id) }
}
