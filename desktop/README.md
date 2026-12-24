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
  horizon) and checks it in the background while the window is hidden.
- Sends native Windows toast notifications. Toast audio is deliberately silent;
  the desktop process plays the selected WAV separately to avoid double sound.
- Stores imported sound files locally and supports PCM WAV only: mono/stereo,
  8/16-bit, 8–192 kHz, up to 30 seconds and 10 MiB.
- Offers system-default/custom WAV selection and preview in the reminder sound
  settings. Account-level ordinary mute is respected; urgent reminders use the
  Windows system cue independently.
- Rejects host and demo modes rather than silently starting an unsupported
  desktop configuration.

The scheduler uses an at-most-once claim persisted before playback. This avoids
replaying a reminder after a restart, but a process crash between claiming and
playing can lose that one sound; this trade-off is covered by tests and should
be reconsidered if a native notification delivery path is added.

## Build and test

Requires Go 1.27.5 and the Windows desktop prerequisites documented by Wails
v3.2.0, including WebView2. From the repository root on Windows:

```powershell
cd desktop
go mod tidy
go test ./...
go build -trimpath -o ..\dist\opentodo-desktop-windows-amd64.exe .
```

The repository also has a `desktop-windows` Make target and a Windows GitHub
Actions workflow. The existing server-only `opentodo-windows-amd64.exe`
artifact remains separate.

## Not yet verified / remaining work

The code has been written to the feature branch, but a successful Windows
build and real-device test have not yet been observed. The first increment
does not yet provide native Windows toast notifications, schedule withdrawal
messages, resume/time-change rearming tests, installer packaging, or signed
release artifacts. Do not treat the desktop binary as production-ready until
the Windows workflow and manual tests pass.
