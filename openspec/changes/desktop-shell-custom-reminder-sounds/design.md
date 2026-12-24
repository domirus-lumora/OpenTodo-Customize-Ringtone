# Design: Windows desktop shell and reminder sounds

## Status

Implementation in progress. The Windows host, Wails service bindings, local queue and PCM WAV storage/playback are on the feature branch. Windows GitHub Actions has passed the web TypeScript check, desktop Go tests and Windows amd64 build (run [51582892371](https://github.com/domirus-lumora/OpenTodo-Customize-Ringtone/actions/runs/51582892371)); a documentation-only follow-up is running separately. Implementation commit `3399891a060b5ccd511bb69feba6a09164ecad1c` also passed the web TypeScript check, desktop Go tests and Windows amd64 build in run [51584769990](https://github.com/domirus-lumora/OpenTodo-Customize-Ringtone/actions/runs/51584769990). This is hosted build/test evidence, not a substitute for manual Windows device testing. Installer packaging, real notification activation, sleep/resume and audio playback checks remain outstanding.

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
- The queue restores its persisted schedule on startup, but the runner waits until the web app publishes its first complete schedule before delivering anything. This prevents reminders for tasks completed or deleted while the app was closed from firing before startup reconciliation. After that first publication, the runner continues while the window is hidden.
- The runner checks wall-clock time every 500 ms, so overdue entries are noticed after a time change or resume; this is not a guarantee that Windows will wake the machine for a reminder.
- Withdrawals and full schedule replacement cancel matching pending reminders.
- The scheduler must bound the in-memory horizon and count, reject malformed input, and define behavior for missed reminders after a long shutdown.
- A local delivery identifier makes repeated timer callbacks idempotent. The queue persists a claim before playback (at-most-once): this prevents replay after restart, with a small crash window where a claimed sound could be lost. The desktop bridge exposes `reminders` but not `push`; `NotificationsSettings` therefore selects the native `ShellNotifications` screen instead of the browser Web Push controls while running in this shell. The desktop app does not create its own browser-push subscription. It also does not coordinate with a separate browser installation already subscribed to the same account, so that other client may still deliver its own notifications.

The current web publisher sends a rolling, bounded schedule, not an infinite recurrence definition. The shell therefore needs refreshes while OpenTodo is running; it must not claim to know future reminders that have never been published.

## Sound model

The first implementation should keep sound selection in desktop-local preferences rather than adding a synced task or account field.

Represent the choice as a small enum plus an optional managed-file identifier:
- system default;
- muted for ordinary reminders;
- selected local sound.

The first implementation accepts PCM WAV only (mono/stereo, 8/16-bit, 8–192 kHz, at most 30 seconds and 10 MiB), copies it into an application-managed sounds directory, and stores a SHA-256 identifier rather than relying on the original path. Preview and delivery use the same Windows PlaySound path. System default and custom WAV are desktop-local preferences; the existing account-level mute remains authoritative for ordinary reminders. Urgent reminders bypass the ordinary mute flag and use the Windows system sound cue. The web publisher's `silent` flag is honored for ordinary reminders.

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

- Windows GitHub Actions run [51584769990](https://github.com/domirus-lumora/OpenTodo-Customize-Ringtone/actions/runs/51584769990) passed `npm run typecheck`, `go test ./...`, and the Windows amd64 executable build. It does not run `make bridge-contract`, the complete web test/build suite, or `make check`.
- Queue unit tests cover filtering, bounded count, complete schedule replacement, restart persistence, duplicate suppression, wall-clock changes, malformed/oversized persisted state, persistence-failure retry, and the startup gate that prevents restored reminders from firing before the current schedule arrives. The publisher supplies the complete schedule; there is no separate withdrawal method in this Windows bridge.
- WAV tests cover format/container validation, import and preference persistence. They do not exercise the Windows audio device or prove audible playback.
- The native toast activation callback and task deep-link compile in CI, but have not been verified by clicking a real Windows toast.
- Still required: manual tray close-versus-quit, restart recovery, file import/preview, toast activation, sound playback, window-hidden delivery, and sleep/resume tests on Windows 10/11.
