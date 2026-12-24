# OpenTodo Desktop (Windows)

A separate Go module keeps Wails and its platform dependencies out of the
server's go.mod, Docker image, and existing CLI release.

## Current scope

- Starts the existing OpenTodo tenant and serves its existing HTTP handler
  through the Wails WebView asset server.
- Uses the per-user config directory for the default database
  (%APPDATA%/OpenTodo/data), unless OPENTODO_DATA_DIR is set.
- Adds a system-tray entry. Closing the main window hides it; choosing
  **Quit OpenTodo** stops the app and its background jobs.
- Rejects host and demo modes rather than silently starting an unsupported
  desktop configuration.

## Build

Requires Go 1.27.5 and the Windows desktop prerequisites documented by Wails
v3.2.0, including WebView2. From the repository root on Windows:

```powershell
cd desktop
go mod tidy
go build -trimpath -o ..\dist\opentodo-desktop-windows-amd64.exe .
```

This is the desktop-host foundation, not the completed custom reminder-sound
feature. The desktop reminder bridge, durable local scheduler, sound
import/preview, and packaged Windows notification/audio delivery remain
separate implementation steps. Do not advertise custom sounds as available
until those steps and Windows integration tests pass.
