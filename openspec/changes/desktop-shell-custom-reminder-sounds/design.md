# Design: Windows desktop shell and reminder sounds

## Status

Proposal-stage design. The implementation must be validated against the current Wails release, Windows WebView2 behavior, Windows notification APIs and the repository's existing desktop-shell decision before code is considered complete.

## Architecture

Follow the archived native-shells decision: a Go desktop process embeds and starts the existing OpenTodo server, then presents the server origin in the system WebView. Do not introduce Electron, a second web frontend, or a separate companion daemon.

The desktop process owns:
1. the embedded Go server lifecycle (it is not a wrapper around an arbitrary remote server URL);
2. the desktop window and tray lifecycle;
3. the versioned `window.opentodoShell` bridge, exposed only to the configured server origin;
4. local reminder scheduling and notification delivery;
5. local sound-file management and preview.

Use the repository's generated bridge contract as the source of truth. Extend `mobile/contract/schema` and regenerate `web/src/generated/bridge.ts` with `make bridge-contract`; never hand-edit the generated file.

## Reminder lifecycle

- The web app continues to publish the existing `ShellReminderSchedule` through `scheduleReminders()`.
- The shell validates and normalizes the schedule, stores it atomically in the user's application data directory, and replaces its prior schedule rather than appending duplicates.
- The shell restores valid future reminders on startup and re-arms timers after system time changes or resume from sleep.
- Withdrawals and full schedule replacement cancel matching pending reminders.
- The scheduler must bound the in-memory horizon and count, reject malformed input, and define behavior for missed reminders after a long shutdown.
- A local delivery identifier must make repeated timer callbacks idempotent. The shell must not deliver both a shell reminder and a browser-push reminder for the same event.

The current web publisher sends a rolling, bounded schedule, not an infinite recurrence definition. The shell therefore needs refreshes while OpenTodo is running; it must not claim to know future reminders that have never been published.

## Sound model

The first implementation should keep sound selection in desktop-local preferences rather than adding a synced task or account field.

Represent the choice as a small enum plus an optional managed-file identifier:
- system default;
- muted for ordinary reminders;
- selected local sound.

Copy imported files into an application-managed sounds directory, validate supported formats and size limits, and store a stable identifier rather than relying on the original path. Preview must use the same playback path as reminder delivery. Urgent reminders retain the existing urgent policy and must not inherit ordinary mute unless the product's existing semantics explicitly say otherwise.

Windows notification sound behavior differs between packaged and unpackaged desktop applications. Before implementation, verify whether the chosen shell packaging supports custom notification audio URI. If not, keep the system notification silent and play the selected local audio from the desktop process, clearly separating notification display from audio playback. Do not claim that Windows toast itself uses the custom sound unless verified on a packaged release build.

## Security and privacy

- Accept sound files only through an explicit user file-picker action.
- Copy files into the app-owned data directory; never execute or interpret them as code.
- Do not fetch sounds from the network.
- Expose bridge methods only to the configured OpenTodo origin.
- Keep all schedule and sound data local; no telemetry or new outbound destinations.
- The desktop shell must not weaken server authentication or add unauthenticated network-facing routes.

## Data model and migrations

No server database, task entity, sync operation or op-log changes. Desktop preferences, imported sound files and pending reminders are local shell state, versioned independently and written atomically. They do not participate in cross-device sync; the web app remains the source of the schedule and republishes it when available. Define a migration path before changing the local format.

## Dependencies and packaging

The archived design says to choose Wails if v3 is stable when desktop-shell work begins. That condition is now met: Wails v3.0.0 reached stable desktop support in October 2026, and v3.2.0 was released on 23 December 2026. Pin an exact stable version (initial candidate v3.2.0), then verify the Windows amd64 build, tray behavior, WebView2 integration, notification support and licence before implementation. Do not use a nightly build. Wails v3 is MIT-licensed; the shell remains part of OpenTodo under AGPL-3.0. The Wails binary-size impact must be measured against the archived 10–15 MB estimate with a minimal build before accepting the dependency.

The current Makefile builds the server as a cross-platform Go binary and release CI already cross-compiles Windows CLI/server targets. A desktop shell needs its own Windows packaging/release job and must not silently change the existing `opentodo-windows-amd64.exe` server artifact. Keep Wails and any Windows-only dependencies out of the server/container build.

## Verification

- Unit tests for schedule parsing, bounded horizon, replacement, withdrawals, missed reminders, persistence and idempotent delivery.
- Unit tests for sound preference defaults, ordinary mute and urgent behavior.
- Windows integration tests for tray close-versus-quit, restart recovery, file import/preview and notification/audio delivery.
- Manual tests with the window closed, app restarted, device asleep/resumed, system sound muted and audio device changed.
- Existing checks: `make bridge-contract`, `go test ./...`, web tests/build, and `make check`.
