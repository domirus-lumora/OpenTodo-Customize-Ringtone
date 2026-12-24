# Windows desktop shell with customizable reminder sounds

## Why

OpenTodo's browser notification path delegates notification audio to the browser and operating system. The existing `reminder_sound` preference is a mute switch; it does not let a user select an audio file. A browser tab or installed web app also cannot reliably keep reminder scheduling alive after its window is closed.

The roadmap already names `desktop-shell`: a desktop app for Windows and macOS with the embedded server, a window, a tray icon and native notifications. The archived `native-shells` design chose a Go shell around the embedded server and a system WebView. This change advances that roadmap item with a Windows-first implementation and adds user-selectable reminder sounds to the desktop shell.

## What changes

- Add a Windows desktop shell around the existing Go server and embedded web app, following the existing optional, versioned `window.opentodoShell` bridge contract.
- Keep the shell running in the system tray when its main window is closed; provide an explicit Quit action.
- Schedule reminders locally from the existing `ShellReminderSchedule` bridge data so reminders already received by the shell can fire while the window is closed and without a live browser tab.
- Add desktop reminder sound preferences: use the default sound, mute ordinary reminders, or choose and preview a local audio file. Preserve the existing silent and urgent semantics; urgent reminders must not be accidentally muted by the ordinary reminder setting.
- Persist the schedule and sound selection in the user's application data directory. Reconcile replacements, withdrawals, completed tasks and stale entries when the web app publishes an updated schedule.
- Avoid duplicate notifications when the desktop shell owns device reminders; browser push remains unchanged outside the shell.

## Out of scope

- Replacing or changing the server's reminder engine, sync log, task model or web-push protocol.
- Changing Android or iOS notification behavior.
- A separate always-running companion process that duplicates the planned desktop shell.
- Guaranteeing delivery while Windows is shut down. Delivery after sleep depends on Windows wake/timer capabilities and will be documented and tested separately.
- Arbitrary executable scripts, network-fetched sounds or sound files outside user-selected local files.
- macOS implementation in this first Windows-focused increment; the bridge contract and package layout should not prevent a later macOS shell.

## Compatibility and data

- The bridge remains optional; browsers without a desktop shell behave exactly as before.
- No mandatory environment variables, server API changes, task/op-log format changes or database migrations.
- Existing `reminder_sound` behavior remains the default when no desktop-specific sound is selected.
- Sound files are referenced by local application-managed copies, not absolute paths to transient removable locations.

## Acceptance criteria

- A Windows user can launch the desktop app, close its window, and still receive reminders already scheduled by the shell.
- The shell offers a sound picker and preview, plus a mute/default option.
- Ordinary reminder mute is respected; urgent reminders follow the established urgent-notification policy.
- Updating or withdrawing a reminder schedule does not leave stale alarms or create duplicate notifications.
- Quitting the tray application stops local reminder delivery; restarting it restores persisted, still-valid schedules.
- A browser without the shell bridge has no behavior change.
- Tests cover schedule parsing, replacement, withdrawal, restart recovery, sound preference semantics and duplicate suppression.
