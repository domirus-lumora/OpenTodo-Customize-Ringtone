# OpenTodo Desktop (Windows)

A separate Go module keeps Wails and its platform dependencies out of the
server's go.mod, Docker image, and existing CLI release.

## Implemented in this branch

- Starts the existing OpenTodo tenant and serves its existing HTTP handler
  through the Wails WebView asset server.
- Uses the per-user config directory for the default database
  (%APPDATA%/OpenTodo/data), unless OPENTODO_DATA_DIR is set.
- Adds a system-tray entry. Closing the main window hides it; choosing
  **Quit OpenTodo** stops the app and its background jobs.
- Connects the web app's optional reminder bridge to Wails service bindings.
- Persists a bounded replacement schedule (500 entries, eight-day validation
  horizon). After restart, delivery waits for the web app's first complete
  schedule so stale persisted reminders cannot fire before reconciliation;
  after that, checks continue while the window is hidden.
- Sends native Windows toast notifications. Toast audio is deliberately silent;
  the desktop process plays the selected WAV separately to avoid double sound.
- Clicking a toast opens the matching task through OpenTodo's existing `?task=` route.
- Stores imported sound files locally and supports PCM WAV only: mono/stereo,
  8/16-bit, 8–192 kHz, up to 30 seconds and 10 MiB.
- Offers system-default/custom WAV selection and preview in the reminder sound
  settings. Account-level ordinary mute is respected; urgent reminders use the
  Windows system cue independently.
- Rejects host and demo modes rather than silently starting an unsupported
  desktop configuration.

On startup the runner does not deliver the restored queue until the web app has
published its current complete schedule. This avoids firing reminders for tasks
that were completed or deleted while OpenTodo was closed.

The scheduler uses an at-most-once claim persisted before playback. This avoids
replaying a reminder after a restart, but a process crash between claiming and showing the toast can lose that one
delivery. This at-most-once trade-off is deliberate for duplicate suppression.

## Build and test

Requires Go 1.27.5 and the Windows desktop prerequisites documented by Wails
v3.2.0, including WebView2. From the repository root on Windows:

```powershell
cd desktop
go mod tidy
go test ./...
go build -trimpath -o ..\\dist\\opentodo-desktop-windows-amd64.exe .
```

The repository also has a `desktop-windows` Make target and a Windows GitHub
Actions workflow. Successful workflow runs upload
`opentodo-desktop-windows-amd64.exe` as a 14-day Actions artifact. The existing
server-only `opentodo-windows-amd64.exe` artifact remains separate.

## Verification status

Windows GitHub Actions run
[51584769990](https://github.com/domirus-lumora/OpenTodo-Customize-Ringtone/actions/runs/51584769990)
passed dependency resolution, all desktop Go package tests, the web TypeScript
check, and the Windows executable build on implementation commit `3399891a060b5ccd511bb69feba6a09164ecad1c`.
The queue tests cover forward and backward wall-clock adjustments, persisted
claims across restart, retry after a queue-write failure, malformed and
oversized persisted queues, and the startup gate that waits for the first
complete schedule before delivery. These are queue-level tests, not Windows
sleep/wake integration tests. Hosted CI does not replace testing on a real
Windows desktop.

In the desktop shell, Notifications settings use the native reminder route
instead of the browser Web Push settings, and the desktop bridge does not expose
the `push` capability. This prevents the desktop app itself from registering a
second browser-push subscription. It does not disable or coordinate a separate
browser installation's push subscription for the same account; if that browser
also has reminders enabled, both clients can still notify.

Still outstanding before a production release:

- Manually verify toast activation and task navigation on Windows 10/11.
- Verify toast delivery and WAV playback while the window is hidden and after
the display sleeps.
- Package an installer and produce signed release artifacts.

Do not treat the binary as production-ready until these manual integration
checks and release tasks are complete.
