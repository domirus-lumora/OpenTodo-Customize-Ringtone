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

The Windows GitHub Actions run
[51579622440](https://github.com/domirus-lumora/OpenTodo-Customize-Ringtone/actions/runs/51579622440)
passed dependency resolution, all desktop Go package tests, and the Windows
executable build. This verifies compilation and unit tests on the hosted
Windows runner; it does not replace testing on a real Windows desktop.

Still outstanding before a production release:

- Verify reminder scheduling and cancellation against the web app's real
  schedule publisher, including resume and system clock changes.
- Verify toast delivery and WAV playback while the window is hidden and after
  the display sleeps.
- Add toast activation that navigates to the matching task.
- Package an installer and produce signed release artifacts.

Do not treat the binary as production-ready until these manual integration
checks and release tasks are complete.
