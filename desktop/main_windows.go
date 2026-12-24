//go:build windows

// OpenTodo Desktop is a Windows-first native host for the existing OpenTodo
// server and web application. It lives in a nested Go module so Wails and its
// platform dependencies do not enter the server/container build.
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	"github.com/OpenTodoApp/opentodo/internal/config"
	"github.com/OpenTodoApp/opentodo/internal/tenant"
	"github.com/OpenTodoApp/opentodo/desktop/reminders"
	"github.com/OpenTodoApp/opentodo/desktop/sounds"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/icons"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

const appVersion = "0.1.0"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if os.Getenv("OPENTODO_DATA_DIR") == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return fmt.Errorf("find the Windows user config directory: %w", err)
		}
		if err := os.Setenv("OPENTODO_DATA_DIR", filepath.Join(base, "OpenTodo", "data")); err != nil {
			return fmt.Errorf("configure the OpenTodo data directory: %w", err)
		}
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load OpenTodo configuration: %w", err)
	}
	if cfg.Host != nil {
		return fmt.Errorf("desktop mode cannot be started with OPENTODO_HOST_URL; unset host mode first")
	}
	if cfg.Demo {
		return fmt.Errorf("desktop mode cannot be started with OPENTODO_DEMO=true")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create OpenTodo data directory: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var app *application.App
	t, err := tenant.Open(ctx, cfg, tenant.Options{
		Version: appVersion,
		Restart: func() bool {
			if app != nil {
				app.Quit()
			}
			return false
		},
	})
	if err != nil {
		return fmt.Errorf("open OpenTodo data: %w", err)
	}
	defer t.Close()

	stopJobs := t.StartJobs(ctx, nil)
	defer stopJobs()

	queue, err := reminders.Open(filepath.Join(cfg.DataDir, "desktop-reminders.json"))
	if err != nil { return fmt.Errorf("open desktop reminder queue: %w", err) }
	soundStore, err := sounds.Open(cfg.DataDir)
	if err != nil { return fmt.Errorf("open desktop reminder sounds: %w", err) }
	notifier := notifications.New()
	desktopService := NewDesktopService(queue, soundStore, notifier)
	app = application.New(application.Options{
		Name:        "OpenTodo",
		Description: "OpenTodo desktop application",
		Services: []application.Service{
			application.NewService(notifier),
			application.NewService(desktopService),
		},
		Assets: application.AssetOptions{
			// Existing handler serves the embedded web app and API on one
			// origin. No second frontend copy or localhost port is required.
			Handler: t.Handler,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "OpenTodo",
		Width:     1180,
		Height:    780,
		MinWidth:  760,
		MinHeight: 520,
	})
	window.Center()

	// A toast's default activation opens the task it represents. OpenTodo's
	// existing deep-link contract is /?task=<id>; keep the native notification
	// metadata to an opaque task ID rather than putting task content in the URL.
	notifier.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			slog.Warn("desktop notification activation failed", "error", result.Error)
			return
		}
		if result.Response.ActionIdentifier != notifications.DefaultActionIdentifier {
			return
		}
		taskID, _ := result.Response.UserInfo["taskId"].(string)
		if taskID == "" {
			return
		}
		window.SetURL("http://wails.localhost/?task=" + url.QueryEscape(taskID))
		window.Show()
		window.Focus()
	})

	// Start the local scheduler only after Wails has started its native
	// notification service and the WebView runtime is ready.
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(_ *application.WindowEvent) {
		go queue.Run(ctx, desktopService, slog.Default())
	})

	// Closing the window hides it; it does not stop the server or jobs.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		window.Hide()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(icons.SystrayLight)
	tray.SetTooltip("OpenTodo is running")
	tray.OnClick(func() {
		window.Show()
		window.Focus()
	})

	menu := app.NewMenu()
	menu.Add("Show OpenTodo").OnClick(func(_ *application.Context) {
		window.Show()
		window.Focus()
	})
	menu.AddSeparator()
	menu.Add("Quit OpenTodo").OnClick(func(_ *application.Context) {
		app.Quit()
	})
	tray.SetMenu(menu)

	window.Show()
	runErr := app.Run()
	cancel()
	desktopService.Stop()
	if runErr != nil {
		return fmt.Errorf("run OpenTodo desktop shell: %w", runErr)
	}
	return nil
}
