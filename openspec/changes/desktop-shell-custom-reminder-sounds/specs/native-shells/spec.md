## ADDED Requirements

### Requirement: Windows desktop shell stays available from the tray
The Windows desktop shell SHALL run the embedded OpenTodo server and show its web app in the system WebView. Closing the main window SHALL hide it to the notification area without stopping the server or the local reminder scheduler. An explicit Quit action SHALL stop the scheduler and server cleanly. The shell SHALL expose the existing optional, versioned bridge only to the embedded app's configured origin and SHALL preserve browser behavior when the bridge is absent.

#### Scenario: Close the main window
- **WHEN** a user closes the desktop window while reminders are scheduled
- **THEN** the window is hidden, the tray icon remains, and the embedded server and reminder scheduler continue running

#### Scenario: Quit from the tray
- **WHEN** a user chooses Quit from the tray menu
- **THEN** pending in-process timers are stopped and the embedded server shuts down cleanly

#### Scenario: Restart after quit
- **WHEN** the desktop shell is launched again after a clean quit
- **THEN** it restores valid, persisted future reminders and resumes scheduling them

### Requirement: Desktop reminder schedules are local and replaceable
A desktop shell that advertises the `reminders` capability SHALL accept the existing `ShellReminderSchedule` payload, validate it, persist it locally, and replace its previous schedule atomically. It SHALL support withdrawals and repeated publications without duplicate delivery. It SHALL restore valid future reminders after restart and reconcile schedules whenever the web app republishes them. It SHALL NOT claim to schedule reminders beyond the bounded horizon actually published by the web app.

#### Scenario: Schedule replacement
- **WHEN** the web app publishes a new reminder schedule
- **THEN** the shell replaces the previous schedule and does not leave superseded reminders armed

#### Scenario: App is closed to the tray
- **WHEN** a scheduled reminder becomes due while the main window is hidden
- **THEN** the shell delivers the reminder without requiring a visible WebView

#### Scenario: Schedule withdrawal
- **WHEN** the web app withdraws a reminder that has become obsolete
- **THEN** the shell cancels the matching pending delivery and does not show it later

#### Scenario: Restart with an expired reminder
- **WHEN** the shell restarts after a reminder's fire time has passed
- **THEN** it applies the documented missed-reminder policy and does not replay an unbounded backlog

#### Scenario: Offline scheduling
- **WHEN** the desktop shell has a valid persisted reminder schedule and the network is unavailable
- **THEN** reminders already in that schedule can still be delivered locally; new or changed reminders wait until the web app can publish an updated schedule

### Requirement: Desktop reminder sound is locally configurable
The Windows desktop shell SHALL let a user choose the default notification sound, mute ordinary reminders, or import a supported local audio file as the ordinary reminder sound. It SHALL provide a preview using the same playback mechanism used for delivery. The imported file and preference SHALL be stored locally in the user's application data directory, and SHALL remain available offline. The shell SHALL preserve the existing urgent-reminder sound policy independently of the ordinary reminder mute setting.

#### Scenario: Choose a local sound
- **WHEN** a user imports a supported audio file and selects it as the reminder sound
- **THEN** the shell copies it into managed local storage, saves the selection, and uses it for subsequent ordinary reminders

#### Scenario: Preview selected sound
- **WHEN** a user previews the selected sound
- **THEN** the shell plays that sound through the same audio path used for reminder delivery without creating a reminder notification

#### Scenario: Mute ordinary reminders
- **WHEN** a user selects mute for ordinary reminder sounds
- **THEN** ordinary reminder notifications remain visible but produce no audio

#### Scenario: Urgent reminder remains audible
- **WHEN** an urgent reminder is delivered while ordinary reminders are muted
- **THEN** the urgent reminder follows the existing urgent-notification policy and is not silenced by the ordinary mute preference

#### Scenario: Invalid sound file
- **WHEN** a user selects an unsupported, malformed, or oversized audio file
- **THEN** the shell refuses the file with a clear error and keeps the previously selected sound

#### Scenario: Sound settings while offline
- **WHEN** a user changes or previews the selected sound without a network connection
- **THEN** the setting and preview work locally and do not require a server request
