package reminders

import (
	"context"
	"log/slog"
	"time"
)

// Sink receives one claimed reminder. The queue has already persisted the
// claim, so implementations must not assume the reminder will be retried.
type Sink interface {
	Deliver(Reminder)
}

// Run checks the durable queue immediately and then every 500 ms. It remains
// active while the window is hidden because it belongs to the desktop process,
// not the WebView lifecycle.
func (q *Queue) Run(ctx context.Context, sink Sink, log *slog.Logger) {
	if sink == nil { return }
	if log == nil { log = slog.Default() }
	// Wait for the first complete schedule from the web app. This prevents
	// stale persisted reminders from firing before startup reconciliation.
	select {
	case <-ctx.Done():
		return
	case <-q.ready:
	}
	if ctx.Err() != nil { return }
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	deliver := func() {
		if ctx.Err() != nil { return }
		due, err := q.ClaimDue(time.Now())
		if err != nil {
			log.Error("desktop reminders: could not claim due reminders", "error", err)
			return
		}
		for _, reminder := range due {
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						log.Error("desktop reminders: delivery panicked", "reminder_id", reminder.ID, "panic", recovered)
					}
				}()
				sink.Deliver(reminder)
			}()
		}
	}
	deliver()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			deliver()
		}
	}
}
