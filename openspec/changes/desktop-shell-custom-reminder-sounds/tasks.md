## 1. Contract and proposal
- [ ] 1.1 Validate the desktop-shell approach against the archived native-shells decision and current Wails/WebView2 support; record the exact versions and licensing.
- [ ] 1.2 Extend the bridge schema only where desktop-specific sound selection or lifecycle methods are required; verify with `make bridge-contract`.
- [ ] 1.3 Specify schedule replacement, withdrawal, missed-reminder and duplicate-suppression behavior with tests before wiring OS APIs.

## 2. Windows desktop shell
- [ ] 2.1 Implement the Go desktop host around the embedded server and configured server origin; verify a Windows amd64 build.
- [ ] 2.2 Implement tray lifecycle: closing the window hides it, explicit Quit exits; verify with a Windows manual test.
- [ ] 2.3 Expose the optional versioned bridge only to the configured server origin; verify bridge capability and origin-restriction tests.
- [ ] 2.4 Add Windows packaging without changing the existing server-only release artifact; verify both artifacts in CI.

## 3. Reminder scheduling
- [ ] 3.1 Parse, validate and persist bounded reminder schedules; verify replacement and restart-recovery unit tests.
- [ ] 3.2 Implement withdrawal, cancellation, missed-reminder handling and idempotent delivery; verify unit tests for each case.
- [ ] 3.3 Reconcile shell-owned reminders with browser push to prevent duplicate delivery; verify a Windows end-to-end test.

## 4. Custom sounds
- [ ] 4.1 Add local sound import, validation, managed storage and removal; verify invalid-format and file-lifecycle tests.
- [ ] 4.2 Add default, mute and selected-sound preferences with preview; verify preview and preference tests.
- [ ] 4.3 Implement reminder playback and preserve urgent semantics; verify ordinary-muted and urgent-not-muted cases.
- [ ] 4.4 Verify actual Windows notification behavior on a packaged build; document whether sound comes from the toast API or the shell audio player.

## 5. Quality and documentation
- [ ] 5.1 Run `make bridge-contract`, `go test ./...`, web tests and web build.
- [ ] 5.2 Run Windows integration/manual tests for close-to-tray, quit, restart, sleep/resume, schedule replacement and sound playback.
- [ ] 5.3 Run `make check`; update the desktop-shell and notification documentation and add the changelog entry.
