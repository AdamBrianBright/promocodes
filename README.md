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

The installer adds a Start menu shortcut and installs under `%LocalAppData%\Programs\Promocodes` for the current user. For portable use, save the executable in a writable folder before launching. Both editions require the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/en-us/microsoft-edge/webview2/).

The original v0.1.0 downloads are unsigned. The current release workflow requires a timestamped Windows signature on each download. Check **Properties → Digital Signatures** and compare the SHA-256 hash against `checksums.txt` from the same release.

GitHub releases and in-app updates are Windows-only. On macOS 13 or later, [build locally](#build-locally) for Apple silicon and Intel. The local bundle has an ad hoc signature and is not notarized.

On first launch the packaged app enables startup at login, checks for codes and requests system notification access where needed. The default check interval is one hour. The first alert may include many existing codes. Open **Settings → General** to change the interval (15–1440 minutes), login startup, background behavior, new-code alerts and 24-hour expiry reminders. Use **Send test notification** to check OS permissions.

## Everyday use

- Pick a game or **All games**. Press `/` or Ctrl/Cmd+F to search games, codes and rewards. The earliest known deadlines appear first. Use **Sort by** to switch to newest first or alphabetical order.
- Click the code to copy it. Click its game name or reward text to see all rewards, discovery time and links to the source records. Dates use the computer's time zone.
- **Mark used** hides a code immediately. **Undo** or **Used → Restore** reverses the action. The **Used** view shows the most recently marked codes first. The **Expired** view includes expired codes and listings removed by their sources. Restoring a used code does not override its deadline.
- **Refresh** checks enabled sources now. Click the check status to inspect failures. **Settings → Games** pauses a game's checks and hides its records. **Settings → Sources** controls each endpoint separately. Disabling a source preserves history. The extra lists are optional because they can include older codes.
- Closing the main window keeps checking in the system tray or menu bar by default. Use the tray menu to reopen, check now, adjust settings or quit. On Windows, right-click the icon for the menu. A second launch focuses the existing instance.

## App updates

Both installed and portable Windows builds check this repository's [latest stable release](https://docs.github.com/en/rest/releases/releases#get-the-latest-release) at launch and every 24 hours. The updater replaces the program with the matching portable executable. An **Update available** button appears in the library. Open **Settings → Updates** or **App updates…** from the tray to check manually, review releases or choose **Update & restart**. Save or cancel any pending settings changes before restarting. Used codes, history and preferences stay in your profile.

**Install updates in the background** is off by default. Enabling it requires automatic checks and **Keep running when closed**. Promocodes installs only when the library and settings are both hidden. Reopening a window during the download pauses the restart. After an automatic update Promocodes returns to the tray or menu bar. Turning automatic checks off still allows manual updates.

The app accepts a newer stable version with the expected filename for this machine. It downloads over HTTPS and verifies the file size and [SHA-256 digest from GitHub](https://docs.github.com/en/rest/releases/assets#get-a-release-asset) before staging. The release workflow checks publisher signatures before publication. The updater itself relies on the GitHub repository and release metadata. A failed check or verification leaves the current installation in place. If the folder is read-only, quit the app and install the new download manually. A manual update is also necessary for builds that predate the updater.

## Games and sources

Honkai Impact 3rd · Honkai: Star Rail · Genshin Impact · Zenless Zone Zero · Arknights: Endfield · Neverness to Everness · Girls' Frontline 2: Exilium · Silver Palace · Wuthering Waves · Blue Archive · Reverse: 1999 · Idle Obelisk Miner

The [plan and source matrix](docs/PLAN.md) explains the selection and verification criteria. The [catalog](internal/source/catalog.go) defines 23 public endpoints, including community JSON APIs, game guides, and RSS feeds. Nineteen are enabled by default. A combined page is requested once if any covered game is enabled. Results for disabled games are ignored. RSS only accepts recent, explicitly labelled offers. It cannot catch image-only announcements, closed Discord posts or every regional event.

**Unknown** means the source supplied no reliable deadline. When current sources disagree, the earliest known deadline wins. A past deadline expires a code even while offline. Without a deadline, an explicit expired listing or repeated absence from a complete list can archive it. At least two successful checks an hour apart are needed for removal. A still-active list can keep it visible. A feed rolling over or a failed request never counts as removal. Sources can lag the game, and account eligibility, region or usage caps can affect redemption.

## Local data and removal

Settings and the library live in a per-user JSON file. The app sends HTTPS requests directly to the configured publishers and contacts GitHub for app updates. No account, telemetry server, browser extension or background service is required.

| Platform | File |
| --- | --- |
| Windows | `%AppData%\Promocodes\library.json` |
| macOS | `~/Library/Application Support/Promocodes/library.json` |

To uninstall, turn off **Start at login**, save and quit from the tray. For an installed copy, open **Settings → Apps → Installed apps** in Windows and uninstall Promocodes. For a portable or local build, remove the executable or app. Remove the data file only if you also want to delete history. To back up or repair a file, quit the app first. An unreadable file is left intact.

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

Run `task dev` or `go run ./cmd/promocodes` for development with a separate **Promocodes Dev** profile. Development builds skip login registration, system notification registration and in-place updates. Use a packaged build to test those integrations.

## Publishing a release

Complete the [one-time Windows signing setup](docs/WINDOWS_SIGNING.md) before pushing a new release tag. Missing credentials, an invalid signature or a missing timestamp stops publication.

The [Release workflow](.github/workflows/release.yml) runs on pushed version tags like `v1.2.3` or `v1.2.3-rc.1`. Each numeric component must be in the range 0–65535 for Windows version resources. Use canonical semantic versions with three numeric components and no build metadata. Prerelease tags publish a GitHub prerelease and are excluded from in-app updates.

1. Run `task verify:all` on a desktop. On Windows with PowerShell 7, [Inno Setup](https://jrsoftware.org/isinfo.php) 6.3 or later and [GoReleaser](https://goreleaser.com/install/) v2.20.7, use `task release:snapshot` for a rehearsal with publishing disabled. This builds both executables and both installers under `dist/packages/` and verifies `dist/goreleaser/checksums.txt`.
2. Push the reviewed commit and wait for the Desktop checks. Create and push a new version tag on that commit. For example, the following commands publish version 1.2.3.

   ```sh
   git tag -a v1.2.3 -m "Promocodes 1.2.3"
   git push origin v1.2.3
   ```

3. After the Windows and browser checks, the signing job signs both portable executables. [Inno Setup](build/windows.iss) packages those exact bytes and signs the installers and uninstallers. A separate Windows runner checks signatures, installs the native package, compares its payload and uninstalls it. [GoReleaser](.goreleaser.yml) rechecks the signed downloads and publishes them with release notes and `checksums.txt`. Only the publish job requests `contents: write`.
4. Verify the downloads on the release page. Compare the output of `Get-FileHash .\Promocodes.exe -Algorithm SHA256` with the corresponding entry in `checksums.txt`. To verify all four downloads together, run `shasum -a 256 -c checksums.txt` in the download directory with a shell that provides `shasum`.

To publish an existing tag after a packaging fix, open **Actions → Release → Run workflow** on `main` and supply the tag. Select **Test production signing without publishing a release** for a signing rehearsal. The workflow uses the packaging tools from the selected commit on `main`, tests and builds the tagged application source, and verifies the tag still points to the tested commit before publication.

Branch and pull request builds only upload CI artifacts. To build for a specific version locally, set `PROMOCODES_TAG` to a valid tag before running `task build`.

## Tests and verification

The Go tests use [Testify](https://github.com/stretchr/testify) assertions and [Mockery](https://github.com/vektra/mockery) mocks for the scanner and updater. Mockery is pinned as a Go tool. After changing `tracker.Scanner` or `update.Engine`, run `task mocks` (or `go tool mockery`) and commit the regenerated test files with the interface. The [configuration](.mockery.yml) keeps generated code out of the application binaries.

| Command | What it checks |
| --- | --- |
| `task test` | Offline Go tests |
| `task test:race -- -count=3` | Repeat source, tracker and updater tests under the race detector |
| `task verify` | Module checks, mock regeneration, Go formatting, vet and offline tests |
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

The source check makes live requests without writing library data. It reports parse and HTTP failures and exits nonzero on errors. Zero matches on an announcement feed is normal. The native smoke command opens and closes real windows using temporary fixtures. It checks used status, settings, hiding in the tray, reopening through a second launch and quitting on close. Run it in an interactive desktop session. Ordinary Go tests use offline fixtures and a local HTTPS server.

The Windows CI job also tests first-launch registration, opt-out, clipboard contents and native toast dispatch on a disposable GitHub runner. Local smoke tests leave login settings, the clipboard and notification permissions alone. Actual sign-in behavior and visible alerts depend on the machine and OS permissions.

The optional browser tests require Node.js and Bun. They use a mock bridge and never contact game sites.

```sh
cd tests
bun install --frozen-lockfile --ignore-scripts
bunx playwright install chromium webkit
node ui.mjs
```
