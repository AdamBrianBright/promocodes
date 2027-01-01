# Promocodes

A local desktop tracker for game redemption codes on Windows and macOS. Promocodes checks public lists and announcements, groups new discoveries into system notifications, and keeps track of what you've used. It never signs into a game or redeems anything for you.

![Promocodes library using example data](docs/library.png)

*The screenshot uses test codes. The app starts with an empty library and loads real listings from enabled sources.*

## Get started

Download one Windows file from [GitHub Releases](https://github.com/AdamBrianBright/promocodes/releases/latest). Choose the architecture shown under **Settings → System → About → System type** in Windows.

| Windows PC | Installer | Portable executable |
| --- | --- | --- |
| x64 | `Promocodes-Setup-x64.exe` | `Promocodes.exe` |
| ARM64 | `Promocodes-Setup-arm64.exe` | `Promocodes-arm64.exe` |

The installer adds a Start menu shortcut and installs under `%LocalAppData%\Programs\Promocodes` for the current user. For portable use, save the executable in a writable folder before launching. Both editions require the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/). These Windows files are unsigned. Check the SHA-256 hash against `checksums.txt` from the same release.

GitHub releases and in-app updates are Windows-only. On macOS 13 or later, [build locally](#build-locally) for Apple silicon and Intel. The local bundle has an ad hoc signature and is not notarized.

On first launch the packaged app enables startup at login, checks for codes and requests system notification access where needed. The default check interval is one hour. The first alert may include many existing codes. Open **Settings → General** to change the interval (15–1440 minutes), login startup, background behavior, new-code alerts and 24-hour expiry reminders. Use **Send test notification** to check OS permissions.

## Everyday use

- Pick a game or **All games**. Press `/` or Ctrl/Cmd+F to search games, codes and rewards. The earliest known deadlines appear first. Use **Sort by** to switch to newest first or alphabetical order.
- Click the code to copy it. Click its game name or reward text to see all rewards, discovery time and links to the source records. Dates use the computer's time zone.
- **Mark used** hides a code immediately. **Undo** or **Used → Restore** reverses the action. The **Used** view shows the most recently marked codes first. The **Expired** view includes expired codes and listings removed by their sources. Restoring a used code does not override its deadline.
- **Refresh** checks enabled sources now. Click the check status to inspect failures. **Settings → Games** pauses a game's checks and hides its records. In **Settings → Sources**, filter by game, publisher or type. **Enable shown** and **Disable shown** affect only matching endpoints. A shared endpoint's switch applies to every game it covers. Disabling it preserves history.
- Closing the main window keeps checking in the system tray or menu bar by default. Use the tray menu to reopen, check now, adjust settings or quit. On Windows, right-click the icon for the menu. A second launch focuses the existing instance.

## App updates

Both installed and portable Windows builds check this repository's [latest stable release](https://docs.github.com/en/rest/releases/releases#get-the-latest-release) at launch and every 24 hours. The updater replaces the program with the matching portable executable. An **Update available** button appears in the library. Open **Settings → Updates** or **App updates…** from the tray to check manually, review releases or choose **Update & restart**. Save or cancel any pending settings changes before restarting. Used codes, history and preferences stay in your profile.

**Install updates in the background** is off by default. Enabling it requires automatic checks and **Keep running when closed**. Promocodes installs only when the library and settings are both hidden. Reopening a window during the download pauses the restart. After an automatic update Promocodes returns to the tray or menu bar. Turning automatic checks off still allows manual updates.

The app accepts a newer stable version with the expected filename for this machine. It downloads over HTTPS and verifies the file size and [SHA-256 digest from GitHub](https://docs.github.com/en/rest/releases/assets#get-a-release-asset) before staging. This relies on the security of the GitHub repository and release metadata. There is no separate publisher signature. A failed check or verification leaves the current installation in place. If the folder is read-only, quit the app and install the new download manually. A manual update is also necessary for builds that predate the updater.

## Games and sources

Honkai Impact 3rd · Honkai: Star Rail · Genshin Impact · Zenless Zone Zero · Arknights: Endfield · Neverness to Everness · Girls' Frontline 2: Exilium · Silver Palace · Wuthering Waves · Blue Archive · Reverse: 1999 · Idle Obelisk Miner

The [source matrix](docs/PLAN.md) covers **42 public endpoints** including community JSON APIs, game guides and RSS feeds. The [catalog](internal/source/catalog.go) enables 34 by default. Eight extra lists are opt-in because they can include older codes. The app requests each combined page once and ignores results for disabled games. RSS accepts recent, explicitly labelled offers. It cannot catch image-only announcements, closed Discord posts or every regional event.

The tracker matches codes within one game, ignoring case for comparison. It copies a published spelling, prefers descriptions with item quantities, and keeps server or cloud-save requirements. It never adds two publishers' reward totals together. More sources for a saved code do not trigger another discovery alert.

**Unknown** means the source supplied no reliable deadline. The earliest current deadline wins and expires the code even while offline. A past deadline takes precedence over an undated guide. A new explicit deadline can extend an offer. Differences under one minute do not trigger another reminder.

Without a deadline, a report of expiry or repeated absence can archive a code unless another enabled list still carries it. Removal takes two successful checks at least an hour apart. A failed request, a missing game section or an item rolling off RSS cannot remove a code. Eligibility, region and usage caps can still affect redemption.

## Local data and removal

Settings and the library live in a per-user JSON file. The app sends HTTPS requests directly to the configured publishers and contacts GitHub for app updates. No account, telemetry server, browser extension or background service is required.

| Platform | File |
| --- | --- |
| Windows | `%AppData%\Promocodes\library.json` |
| macOS | `~/Library/Application Support/Promocodes/library.json` |

To uninstall, turn off **Start at login**, save and quit from the tray. For an installed copy, open **Settings → Apps → Installed apps** in Windows and uninstall Promocodes. For a portable or local build, remove the executable or app. Remove the data file only if you also want to delete history. To back up or repair a file, quit the app first. An unreadable file is left intact.

## Build locally

Use Go 1.27.5 as specified in [go.mod](go.mod). Run from the repository root. The [Wails](https://v3.wails.io/getting-started/installation/) runtime and static frontend are embedded. No JavaScript build step is needed. To bootstrap the pinned [Task](https://taskfile.dev/) runner using just Go, run the following commands. On Windows, use `./tooling/bin/task.exe`.

```sh
go -C tooling mod vendor
go -C tooling build -mod=vendor -trimpath -o ./bin/ github.com/go-task/task/v3/cmd/task
./tooling/bin/task setup
./tooling/bin/task verify
```

In the rest of this guide, `task` stands for the local executable or an existing Task v3 installation. If Task is already available, start here.

```sh
task setup
task verify
task build
```

`task build` creates the universal app on macOS and both Windows executables elsewhere. Use `task build:windows` to cross-compile from a Mac or `task build:all` to produce all three packages on macOS. Run `task` to see every command.

### Local Go tools

The [tooling module](tooling/go.mod) pins Task, [BetterAlign](https://github.com/dkorunic/betteralign), [golangci-lint](https://golangci-lint.run/) and Mockery. The [tooling build tag](tooling/tooling.go) keeps their command packages visible to `go mod vendor`. The [Taskfile](Taskfile.yml) runs `go build -mod=vendor` on those packages without enabling the tag. Binaries live in `tooling/bin/`. No global installation or PATH change is needed.

GoReleaser builds on demand from [tooling/release](tooling/release/go.mod) into the same bin directory. It needs a different version of a transitive glob library than golangci-lint. The two module graphs keep the application dependencies small. The generated vendor trees and binaries stay out of Git. The first run needs network access or a populated Go module cache. After vendoring, the builds use local source files.

To update a command, change its version in the owning module, run `go mod tidy` there and commit the module files. Run `task tooling` or `task tooling:release` to regenerate the affected vendor tree and binaries. Run `task verify` and `task release:check` before shipping tool changes.

### Building without Task

To build Windows binaries with Go alone, run the following commands.

```sh
go mod download
go run ./build windows
go run ./build windows-arm64
```

On macOS with Xcode Command Line Tools, build the universal bundle and ZIP with `go run ./build macos`. All outputs are in `dist/`. Packaging verifies the Windows GUI subsystem, architecture, resources and macOS signature. The original icon sources are [mark.svg](cmd/promocodes/ui/mark.svg) and [tray.svg](build/tray.svg).

Run `task dev` or `go run ./cmd/promocodes` for development with a separate **Promocodes Dev** profile. Development builds skip login registration, system notification registration and in-place updates. Use a packaged build to test those integrations.

## Publishing a release

The [Release workflow](.github/workflows/release.yml) runs on pushed version tags like `v1.2.3` or `v1.2.3-rc.1`. Each numeric component must be in the range 0–65535 for Windows version resources. Use canonical semantic versions with three numeric components and no build metadata. Prerelease tags publish a GitHub prerelease and are excluded from in-app updates.

1. Run `task verify:all` on a desktop. On Windows with PowerShell 7 and [Inno Setup](https://jrsoftware.org/isinfo.php) 6.3 or later, use `task release:snapshot` for a rehearsal with publishing disabled. This builds the pinned GoReleaser, both executables and both installers, then verifies `dist/goreleaser/checksums.txt` against all four files in `dist/packages/`.
2. Push the reviewed commit and wait for the Desktop checks. Create and push a new version tag on that commit. For example, the following commands publish version 1.2.3.

   ```sh
   git tag -a v1.2.3 -m "Promocodes 1.2.3"
   git push origin v1.2.3
   ```

3. The workflow runs Windows and browser checks on the tagged source. A Windows job runs [GoReleaser](.goreleaser.yml) and the [installer build](build/windows-release.ps1), including a silent installation, payload comparison and uninstall on the runner's architecture. It publishes four Windows files, release notes and `checksums.txt`. Only the publish job requests `contents: write` with the built-in `GITHUB_TOKEN`.
4. Verify the downloads on the release page. Compare the output of `Get-FileHash .\Promocodes.exe -Algorithm SHA256` with the corresponding entry in `checksums.txt`. To verify all four downloads together, run `shasum -a 256 -c checksums.txt` in the download directory with a shell that provides `shasum`.

To publish an existing tag after a packaging fix, open **Actions → Release → Run workflow** on `main` and supply the tag. The workflow uses the packaging tools from the selected commit on `main`, tests and builds the tagged application source, and verifies the tag still points to the tested commit.

Branch and pull request builds only upload CI artifacts. To build for a specific version locally, set `PROMOCODES_TAG` to a valid tag before running `task build`.

## Tests and verification

The Go tests use [Testify](https://github.com/stretchr/testify) assertions and [Mockery](https://github.com/vektra/mockery) mocks for the scanner and updater. After changing `tracker.Scanner` or `update.Engine`, run `task mocks` and commit the regenerated test files with the interface. The [configuration](.mockery.yml) keeps generated code out of the application binaries. The [architecture audit](docs/AUDIT.md) describes the boundaries and the behavior each suite protects.

| Command | What it checks |
| --- | --- |
| `task test` | Offline Go tests |
| `task test:race -- -count=3` | Repeat source, tracker and updater tests under the race detector |
| `task tooling` | Vendor and build the pinned Go development commands |
| `task lint` | Validate the [lint configuration](.golangci.yml) and run golangci-lint on regular and smoke builds |
| `task lint:fix` | Apply available lint fixes and format Go files |
| `task align:check` | Report struct layout issues without editing files |
| `task align` | Apply BetterAlign's safe fixes and recheck |
| `task verify` | Check modules, mocks, formatting, alignment, lint including vet, and offline tests |
| `task setup:ui` | Install the optional Playwright browsers with Bun |
| `task test:ui` | UI flows, offline expiry and layout in Chromium and WebKit |
| `task test:native` | Real windows and single-instance behavior with an isolated profile |
| `task test:update` | Verify, swap and relaunch a disposable app on Windows or macOS with an offline release fixture |
| `task release:check` | Check GoReleaser configuration |
| `task release:snapshot` | Build Windows executables and installers and verify all four checksums on Windows |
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

The source check makes one pass over all endpoints without writing library data. It reports raw active counts per endpoint, then applies the desktop merge rules to a fresh default profile and reports unique active codes, deadlines and overlap. It exits nonzero on HTTP or parsing failures. A feed with no current announcements is normal.

The native smoke command opens and closes real windows using temporary fixtures. It checks used status, settings, hiding in the tray, reopening through a second launch and quitting on close. Run it in an interactive desktop session. Ordinary Go tests use offline fixtures and a local HTTPS server.

The Windows CI job also tests first-launch registration, opt-out, clipboard contents and native toast dispatch on a disposable GitHub runner. Local smoke tests leave login settings, the clipboard and notification permissions alone. Actual sign-in behavior and visible alerts depend on the machine and OS permissions.

The optional browser tests require Node.js and Bun. They use a mock bridge and never contact game sites.

```sh
cd tests
bun install --frozen-lockfile --ignore-scripts
bunx playwright install chromium webkit
node ui.mjs
```
