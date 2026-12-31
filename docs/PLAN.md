# Promocodes implementation plan

## Goal and scope

Deliver a local Go desktop application for Windows first and macOS alongside it. One running instance watches public redemption-code sources after sign-in. A player should be able to open the tray, find an unused code, check its game, reward, source and remaining time, copy the exact code, and dismiss it as used without entering game credentials. Redemption stays in the player's hands.

Ship Windows x64 and ARM64 executables and per-user installers with embedded UI assets. Keep macOS available for local builds. Keep binaries and personal state out of Git. Target English-language, global sources first. Preserve region and server qualifications in reward text. A listing is a source's report, never a guarantee of eligibility.

## 1. Research and qualify sources

Inspect unauthenticated HTTPS responses, access rules, content structure and empty states. Prefer structured records to guide prose. Test candidate URLs with the same user agent and parsers as the product. Record last attempt, last success, count and error independently for each endpoint. Keep a reproducible, opt-in live check separate from offline CI. Do not copy entire articles into the repository.

| Game in the app | Starting sources | What to verify |
| --- | --- | --- |
| Honkai Impact 3rd | [Ennead](https://api.ennead.cc/mihoyo/honkai/codes), [Steam](https://store.steampowered.com/feeds/news/app/1671200/?l=english) | Separate active and inactive arrays |
| Honkai: Star Rail | [Open Gacha Codes](https://api.ennead.cc/codes/starrail), [Tooltip](https://tooltip.gg/gacha-games/codes/) | Compare spelling and timestamps |
| Genshin Impact | [Open Gacha Codes](https://api.ennead.cc/codes/genshin), [Tooltip](https://tooltip.gg/gacha-games/codes/) | Expiring and open-ended entries |
| Zenless Zone Zero | [Open Gacha Codes](https://api.ennead.cc/codes/zenless), [Tooltip](https://tooltip.gg/gacha-games/codes/) | Short livestream deadlines |
| Arknights: Endfield | [Open Gacha Codes](https://api.ennead.cc/codes/endfield), [Beebom](https://beebom.com/arknights-endfield-codes/) | Handle an empty active list |
| Neverness to Everness | [Open Gacha Codes](https://api.ennead.cc/codes/nte), [Beebom](https://beebom.com/neverness-to-everness-codes/) | Deduplicate across publishers |
| Girls' Frontline 2: Exilium | [Pocket Gamer](https://www.pocketgamer.com/gfl2-exilium/codes/), [Steam](https://store.steampowered.com/feeds/news/app/3308670/?l=english) | Retain Haoplay and Darkwinter notes |
| Silver Palace | [Beebom](https://beebom.com/silver-palace-codes/), [Tooltip](https://tooltip.gg/gacha-games/codes/) | Mixed case and expired lists |
| Wuthering Waves | [Open Gacha Codes](https://api.ennead.cc/codes/wuwa), [Tooltip](https://tooltip.gg/gacha-games/codes/), [Steam](https://store.steampowered.com/feeds/news/app/3513350/?l=english) | No codes in unrelated patch notes |
| Blue Archive | [BlueArchive.gg RSS](https://bluearchive.gg/feed/), [Beebom](https://beebom.com/blue-archive-codes/), [Steam](https://store.steampowered.com/feeds/news/app/3557620/?l=english) | Explicit expired section |
| Reverse: 1999 | [Pocket Tactics](https://www.pockettactics.com/reverse-1999/codes), [Steam](https://store.steampowered.com/feeds/news/app/3092660/?l=english) | Ignore redemption instructions |
| Idle Obelisk Miner | [Obelisk Guide](https://obeliskguide.com/codes), [Beebom](https://beebom.com/idle-obelisk-miner-codes/) | Support long alphabetic codes |

[Open Gacha Codes](https://github.com/torikushiii/OpenGachaCodes/blob/main/README.md) lists active codes and rewards. Its response has no required expiration field. Tooltip's combined HTML has game-specific sections and optional offset-aware timestamps. A Steam announcement feed can have no code for weeks. Parse only explicitly labelled redeem codes in recent items. Treat disappearance from a rolling feed differently from removal from a maintained active list. Skip ambiguous dates and report that the deadline is unknown. Reject unexpected schemas before they affect existing records. Recheck sources when a layout changes.

### Findings from live checks

All 22 endpoints returned usable responses on December 31, 2026. Six records included exact deadlines. Support two-letter mining codes and timestamps with and without seconds. Prefer the smaller active list from Pocket Tactics for Reverse because the alternative guide mixed hundreds of older entries into the active list. Keep the extra Beebom lists for Blue Archive, Idle Obelisk Miner, Silver Palace and Neverness to Everness available as opt-in fallbacks. Some entries in those lists conflicted with dated notices or more selective sources. Steam announcements supplement the other sources and can return zero matches. For Blue Archive, read the regular news feed and extract coupon table rows and UTC deadlines.

A follow-up check added [GachaFans](https://gachafans.com/codes) as the 23rd endpoint. Its combined page covers Genshin, Star Rail, Zenless, Endfield, Neverness to Everness, Wuthering Waves and Silver Palace. Read only cards marked active and use the explicit expiry time. This added deadlines for Endfield and Neverness to Everness. All 23 sources passed the follow-up check. The two combined pages differed by up to 59 seconds on some deadlines. Retain each source's evidence across conditional requests, take the earliest active deadline and suppress duplicate reminders for sub-minute changes.

## 2. Establish the data model and scanner

1. Define stable game and endpoint IDs. A multi-game page is fetched once, with results limited to enabled games. Toggling a game or endpoint must survive restart.
2. Use Go's HTTP client with cancellation, deadlines, size and concurrency limits, conditional requests and bounded retries on later scans. Accept only configured HTTPS destinations. Never load a third-party page, script or image in the webview.
3. Parse JSON, HTML and RSS independently. Reduce each observation to a game, code, reward description, optional deadline, origin and active or expired status. Normalize case only for identity within a game. Validate tokens and sanitize displayed text.
4. Save versioned local state with a temporary file and atomic replacement. Keep data available offline. Reject a corrupt or unsupported file without overwriting it. Serialize updates so a scan finishing after a user action cannot revert the action.
5. Record first discovery, source evidence, used state and sent reminders. A deadline reached on the local clock expires the code even if offline or resuming from sleep. Reconcile explicit expiry and repeated absence from successful complete lists. Preserve the reason for archival. Failed fetches, toggles and missing feed items must never count as expiry.
6. Start a scan on launch, then use an adjustable interval and a manual refresh. Coalesce concurrent requests. Store changes before publishing events. Group discoveries, exclude used and expired codes, include the deadline when available and send at most one advance reminder per known deadline.

## 3. Build the desktop experience

Use [Wails v3](https://v3.wails.io/getting-started/installation/) with Go services and an embedded HTML, CSS and JavaScript frontend. Keep the tracker testable without a window. Use native window controls, the OS clipboard, the [notification service](https://v3.wails.io/features/notifications/overview/) and [single instance handling](https://v3.wails.io/guides/single-instance/).

- Open on active, unused codes. Show game filters with counts, text search, sorting, last check, source failures and a refresh button. Keep copy and mark-used distinct. Confirm copy, allow undo, and provide separate Used and Expired views.
- Show a precise local date when available, emphasize imminent deadlines, and distinguish unlisted dates from expired codes. Handle very long codes, missing rewards, no games selected, no matches, first scan and offline use. Support keyboard navigation and readable contrast.
- Provide a settings window with general, game and source controls, cancel and save. Allow independent control of startup, tray behavior, alerts, expiry reminders, scan frequency, games and individual endpoints. Surface permission errors and provide a test notification.
- Register the packaged app for per-user login on first launch, with a persistent opt-out. Make the tray usable to show the window, scan, open settings and quit. Closing to tray must leave the scheduler running. Explicit quit cancels outstanding requests. Keep development and local tests from changing login settings. Exercise registration and removal on a disposable Windows CI runner.

## 4. Verify and deliver

Use Testify for assertions and Mockery-generated scanner and update engine mocks to exercise background work offline. Pin the generator in the Go module, keep generated mocks in test-only files, and check regeneration in CI. Use the same [Taskfile](../Taskfile.yml) for local and hosted verification. Keep live source requests opt-in through `task check:sources`.

| Gate | Acceptance criteria |
| --- | --- |
| Parser tests | Representative JSON, HTML and RSS, empty responses, malformed pages, archived sections, unrelated text, time zones and repeated codes |
| Tracker tests | Cross-source and cross-game identity, first scan, repeated scan, expiry at the boundary, failure recovery, reminder suppression, settings changes, restart and concurrent use |
| UI tests | Exercise copy, archive, undo, filters, settings, scan failures and empty states with deterministic data. Inspect the layout at default and minimum window sizes |
| Live check | Print each source status and coverage for all twelve titles without persisting user data. Investigate every failed endpoint. Zero currently active codes is a valid result |
| Packaging | Run formatting, unit tests, race detector and vet. Verify Windows architecture, resources and metadata. Compare the installed executable with the portable download and exercise uninstall on a disposable runner |
| Updates | Test version and architecture selection, redirects, file size, digest mismatches, failure recovery and safe restarts. Exercise the real swap helper with a disposable app |
| Releases | Rehearse all four Windows packages and verify their checksums. Require Windows and browser checks and timestamped Authenticode signatures before GoReleaser publication. Offer only newer stable Windows releases to users |
| Native acceptance | On each available OS check tray, startup opt-out, notification permission and delivery, clipboard and second launch. Document checks that still require another OS, a signed build or user interaction |
| Handoff | Document installation, source limitations, state location, removal, development and test commands. Review the diff, commit in logical units, push to origin/main and compare the remote commit with local HEAD |

If a source breaks, isolate it in Settings, keep the last successful data and add a reduced regression fixture before changing its parser. If OS registration or notification permissions fail, the list, manual scans and persisted history must continue to work. Windows publisher signing follows the unsigned v0.1.0 release. Notarization, store distribution, account access, automatic redemption and cloud sync remain out of scope.
