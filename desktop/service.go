package main

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/OpenTodoApp/opentodo/desktop/reminders"
	"github.com/OpenTodoApp/opentodo/desktop/sounds"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// DesktopService is the narrow native bridge used by the existing web app.
// The browser implementation remains untouched when Wails is not present.
type DesktopService struct {
	queue  *reminders.Queue
	sounds *sounds.Store
	player        sounds.Player
	notifications *notifications.NotificationService
	log           *slog.Logger
}

func NewDesktopService(queue *reminders.Queue, soundStore *sounds.Store, notifier *notifications.NotificationService) *DesktopService {
	return &DesktopService{queue: queue, sounds: soundStore, player: sounds.Player{}, notifications: notifier, log: slog.Default()}
}

// ScheduleReminders implements bridge v1 scheduleReminders. It replaces the
// complete local queue, rather than accumulating stale alarms from old pages.
func (s *DesktopService) ScheduleReminders(raw string) (string, error) {
	if s.queue == nil { return "denied", errors.New("desktop reminder queue is unavailable") }
	if err := s.queue.Replace([]byte(raw)); err != nil { return "denied", err }
	return "granted", nil
}

// ImportReminderSound opens the native file picker, validates the selected WAV,
// copies it into managed storage, and selects it as the ordinary reminder sound.
func (s *DesktopService) ImportReminderSound() (string, error) {
	path, err := application.Get().Dialog.OpenFile().
		SetTitle("Choose an OpenTodo reminder sound").
		AddFilter("PCM WAV audio", "*.wav").
		PromptForSingleSelection()
	if err != nil { return "", err }
	if path == "" { return "", nil }
	id, err := s.sounds.Import(path)
	if err != nil { return "", err }
	if err := s.sounds.SetPreference(sounds.Preference{Mode:sounds.Custom, SoundID:id}); err != nil { return "", err }
	return id, nil
}

// SetReminderSound selects system default, muted, or a previously imported WAV.
func (s *DesktopService) SetReminderSound(mode string, soundID string) error {
	return s.sounds.SetPreference(sounds.Preference{Mode:sounds.Mode(strings.TrimSpace(mode)), SoundID:soundID})
}

func (s *DesktopService) GetReminderSound() (sounds.Preference, error) {
	return s.sounds.Preference()
}

// TestReminderSound previews the currently selected ordinary reminder sound.
func (s *DesktopService) TestReminderSound() error {
	return s.playOrdinary()
}

func (s *DesktopService) playOrdinary() error {
	pref, err := s.sounds.Preference()
	if err != nil { return err }
	switch pref.Mode {
	case sounds.Muted:
		return errors.New("reminder sound is muted")
	case sounds.Custom:
		path, err := s.sounds.Path(pref.SoundID)
		if err != nil { return err }
		return s.player.Play(path)
	default:
		return s.player.PlayDefault()
	}
}

// Deliver is called by the persistent scheduler. Urgent reminders bypass the
// ordinary mute/custom policy and always use the Windows system alarm cue.
func (s *DesktopService) Deliver(r reminders.Reminder) {
	title := r.Title
	if title == "" { title = "OpenTodo reminder" }
	body := r.Due
	if body == "" { body = "A task reminder is due." }

	priority := notifications.InterruptionLevelActive
	if r.Urgent { priority = notifications.InterruptionLevelTimeSensitive }
	if s.notifications != nil {
		err := s.notifications.SendNotification(notifications.NotificationOptions{
			ID: "opentodo-reminder-" + r.ID,
			Title: title,
			Body: body,
			Data: map[string]interface{}{"taskId": r.TaskID},
			ThreadID: "opentodo-reminders",
			InterruptionLevel: priority,
			// The shell plays the selected local WAV itself. Keeping the toast
			// silent avoids a second OS sound; silent reminders still show.
			Sound: &notifications.NotificationSound{Silent: true},
		})
		if err != nil { s.log.Warn("desktop reminder notification could not be shown", "reminder_id", r.ID, "error", err) }
	}

	var err error
	if r.Urgent {
		err = s.player.PlayDefault()
	} else if r.Silent {
		return
	} else {
		err = s.playOrdinary()
	}
	if err != nil { s.log.Warn("desktop reminder sound could not be played", "reminder_id", r.ID, "error", err) }
}

 
// Stop ends asynchronous audio playback when the desktop process quits.
func (s *DesktopService) Stop() {
	s.player.Stop()
}
