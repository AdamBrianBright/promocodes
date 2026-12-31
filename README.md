# Promocodes

A local desktop tracker for game redemption codes on Windows and macOS. Promocodes checks public lists and announcements, groups new discoveries into system notifications, and keeps track of what you've used. It never signs into a game or redeems anything for you.

![Promocodes library using example data](docs/library.png)

*The screenshot uses test codes. The app starts with an empty library and loads real listings from enabled sources.*

## Get started

Download the artifact for your platform from a successful [Desktop build](https://github.com/AdamBrianBright/promocodes/actions/workflows/desktop.yml) or [build locally](#build-locally). Extract the download and put the app in its permanent location before launching.

- **Windows** — Run `Promocodes.exe` on x64 or `Promocodes-arm64.exe` on ARM64. The app uses the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/).
- **macOS 13 or later** — Unzip `Promocodes-macOS.zip` and move `Promocodes.app` to Applications. The universal build supports Apple silicon and Intel.

The Windows builds are unsigned. The macOS app has a local ad-hoc signature and is not notarized. OS security checks may restrict downloaded builds. You can build from a trusted checkout instead.

On first launch the packaged app enables startup at login, checks for codes and requests system notification access where needed. The default check interval is one hour. The first alert may include many existing codes. Open **Settings → General** to change the interval (15–1440 minutes), login startup, background behavior, new-code alerts and 24-hour expiry reminders. Use **Send test notification** to check OS permissions.

## Everyday use

- Pick a game or **All games**. Press `/` or Ctrl/Cmd+F to search games, codes and rewards. The earliest known deadlines appear first. Use **Sort by** to switch to newest first or alphabetical order.
- Click the code to copy it. Click its game name or reward text to see all rewards, discovery time and links to the source records. Dates use the computer's time zone.
- **Mark used** hides a code immediately. **Undo** or **Used → Restore** reverses the action. The **Used** view shows the most recently marked codes first. The **Expired** view includes expired codes and listings removed by their sources. Restoring a used code does not override its deadline.
- **Refresh** checks enabled sources now. Click the check status to inspect failures. **Settings → Games** pauses a game's checks and hides its records. **Settings → Sources** controls each endpoint separately. Disabling a source preserves history. The extra lists are optional because they can include older codes.
- Closing the main window keeps checking in the system tray or menu bar by default. Use the tray menu to reopen, check now, adjust settings or quit. On Windows, right-click the icon for the menu. A second launch focuses the existing instance.

## Games and sources

Honkai Impact 3rd · Honkai: Star Rail · Genshin Impact · Zenless Zone Zero · Arknights: Endfield · Neverness to Everness · Girls' Frontline 2: Exilium · Silver Palace · Wuthering Waves · Blue Archive · Reverse: 1999 · Idle Obelisk Miner

The [plan and source matrix](docs/PLAN.md) explains the selection and verification criteria. The [catalog](internal/source/catalog.go) defines 23 public endpoints, including community JSON APIs, game guides, and RSS feeds. Nineteen are enabled by default. A combined page is requested once if any covered game is enabled. Results for disabled games are ignored. RSS only accepts recent, explicitly labelled offers. It cannot catch image-only announcements, closed Discord posts or every regional event.

**Unknown** means the source supplied no reliable deadline. When current sources disagree, the earliest known deadline wins. A past deadline expires a code even while offline. Without a deadline, an explicit expired listing or repeated absence from a complete list can archive it. At least two successful checks an hour apart are needed for removal. A still-active list can keep it visible. A feed rolling over or a failed request never counts as removal. Sources can lag the game, and account eligibility, region or usage caps can affect redemption.

## Local data and removal

Settings and the library live in a per-user JSON file. The app sends HTTPS requests directly to the configured publishers. No account, telemetry server, browser extension or background service is required.

| Platform | File |
| --- | --- |
| Windows | `%AppData%\Promocodes\library.json` |
| macOS | `~/Library/Application Support/Promocodes/library.json` |

To uninstall, turn off **Start at login**, save, quit from the tray, then remove the executable or app. Remove the data file only if you also want to delete history. To back up or repair a file, quit the app first. An unreadable file is left intact.

## Build locally

Use Go 1.27.5 as specified in [go.mod](go.mod). Run from the repository root. The [Wails](https://v3.wails.io/getting-started/installation/) runtime and static frontend are embedded. No JavaScript build step is needed. The [Taskfile](Taskfile.yml) uses [Task v3](https://taskfile.dev/docs/installation) and CI runs Task 3.55.0.

```sh
task setup
task verify
task build
```

`task build` creates the universal app on macOS and both Windows executables elsewhere. Use `task build:windows` to cross-compile from a Mac or `task build:all` to produce all three packages on macOS. Run `task` to see every command.

To build Windows binaries with Go alone, run the following commands.

```sh
go mod download
go run ./build windows
go run ./build windows-arm64
```

On macOS with Xcode Command Line Tools, build the universal bundle and ZIP with `go run ./build macos`. All outputs are in `dist/`. Packaging verifies the Windows GUI subsystem, architecture, resources and macOS signature. The original icon sources are [mark.svg](cmd/promocodes/ui/mark.svg) and [tray.svg](build/tray.svg).

Run `task dev` or `go run ./cmd/promocodes` for development with a separate **Promocodes Dev** profile. Development builds skip login registration and system notification registration. Use a packaged build to test those integrations.

## Tests and verification

The Go tests use [Testify](https://github.com/stretchr/testify) assertions and a [Mockery](https://github.com/vektra/mockery) mock for the scanner. Mockery is pinned as a Go tool. After changing `tracker.Scanner`, run `task mocks` (or `go tool mockery`) and commit the regenerated [test file](internal/tracker/mock_scanner_test.go) with the interface. The [configuration](.mockery.yml) keeps generated code out of the application binaries.

| Command | What it checks |
| --- | --- |
| `task test` | Offline Go tests |
| `task test:race -- -count=3` | Repeat source and tracker tests under the race detector |
| `task verify` | Module checks, mock regeneration, Go formatting, vet and offline tests |
| `task setup:ui` | Install the optional Playwright browsers with Bun |
| `task test:ui` | UI flows, offline expiry and layout in Chromium and WebKit |
| `task test:native` | Real windows and single-instance behavior with an isolated profile |
| `task verify:all` | All offline checks, including races and both desktop and browser tests |
| `task check:sources -- -details` | Live source coverage and reported rewards and deadlines |

Use `task fmt` to apply Go formatting. The race detector requires a working C toolchain. The native test needs a desktop session. To run individual checks without Task, use the commands below.

```sh
go mod verify
go vet ./...
go test ./...
go test -race ./internal/...
go run ./cmd/checksources -details
go run -tags production,nativesmoke ./cmd/promocodes
```

The source check makes live requests without writing library data. It reports parse and HTTP failures and exits nonzero on errors. Zero matches on an announcement feed is normal. The native smoke command opens and closes real windows using temporary fixtures. It checks used status, settings, hiding in the tray, reopening through a second launch and quitting on close. Run it in an interactive desktop session. Ordinary Go tests use offline fixtures and a local HTTPS server.

The Windows CI job also tests first-launch registration, opt-out, clipboard contents and native toast dispatch on a disposable GitHub runner. Local smoke tests leave login settings, the clipboard and notification permissions alone. Actual sign-in behavior and visible alerts depend on the machine and OS permissions.

The optional browser tests require Node.js and Bun. They use a mock bridge and never contact game sites.

```sh
cd tests
bun install --frozen-lockfile --ignore-scripts
bunx playwright install chromium webkit
node ui.mjs
```
