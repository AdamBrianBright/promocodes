# Promocodes implementation plan

## Goal and scope

Deliver a local Go desktop application for Windows first and macOS alongside it. One running instance watches public redemption-code sources after sign-in. A player should be able to open the tray, find an unused code, check its game, reward, source and remaining time, copy the exact code, and dismiss it as used without entering game credentials. Redemption stays in the player's hands.

Ship Windows x64 and ARM64 executables and per-user installers with embedded UI assets. Keep macOS available for local builds. Keep binaries and personal state out of Git. Target English-language, global sources first. Preserve region and server qualifications in reward text. A listing is a source's report, never a guarantee of eligibility.

## 1. Research and qualify sources

Inspect unauthenticated HTTPS responses, access rules, content structure and empty states. Prefer structured records to guide prose. Test candidate URLs with the same user agent and parsers as the product. Record last attempt, last success, count and error independently for each endpoint. Keep a reproducible, opt-in live check separate from offline CI. Do not copy entire articles into the repository.

The [catalog](../internal/source/catalog.go) has 42 endpoints across the twelve games. An asterisk marks an optional source. Combined pages count once across games.

| Game | Default and optional lists | Announcements |
| --- | --- | --- |
| Honkai Impact 3rd | [Ennead](https://api.ennead.cc/mihoyo/honkai/codes), [Gachafeed](https://gachafeed.moe/hi3/codes/) | [Steam](https://store.steampowered.com/feeds/news/app/1671200/?l=english) |
| Honkai: Star Rail | [Open Gacha Codes](https://api.ennead.cc/codes/starrail), [Gachafeed](https://gachafeed.moe/hsr/codes/), [HoYo Codes](https://hoyo-codes.seria.moe/codes?game=hkrpg), [Tooltip][tooltip], [GachaFans][fans] | |
| Genshin Impact | [Open Gacha Codes](https://api.ennead.cc/codes/genshin), [Gachafeed](https://gachafeed.moe/genshin/codes/), [HoYo Codes](https://hoyo-codes.seria.moe/codes?game=genshin), [Tooltip][tooltip], [GachaFans][fans] | |
| Zenless Zone Zero | [Open Gacha Codes](https://api.ennead.cc/codes/zenless), [Gachafeed](https://gachafeed.moe/zzz/codes/), [HoYo Codes](https://hoyo-codes.seria.moe/codes?game=nap), [Tooltip][tooltip], [GachaFans][fans] | |
| Arknights: Endfield | [Open Gacha Codes](https://api.ennead.cc/codes/endfield), [Beebom](https://beebom.com/arknights-endfield-codes/), [Gachafeed](https://gachafeed.moe/endfield/codes/), [GachaFans][fans], [Mafi.gg](https://mafi.gg/endfield/)\* | |
| Neverness to Everness | [Open Gacha Codes](https://api.ennead.cc/codes/nte), [Gachafeed](https://gachafeed.moe/nte/codes/), [GachaFans][fans], [Beebom](https://beebom.com/neverness-to-everness-codes/)\* | |
| Girls' Frontline 2: Exilium | [GFL2 Help](https://gfl2.help/en/redeem-codes), [Gachafeed](https://gachafeed.moe/gfl2/codes/), [Pocket Gamer](https://www.pocketgamer.com/gfl2-exilium/codes/), [Mafi.gg](https://mafi.gg/gfl2/)\* | [Steam](https://store.steampowered.com/feeds/news/app/3347400/?l=english) |
| Silver Palace | [Gachafeed](https://gachafeed.moe/silverpalace/codes/), [Tooltip][tooltip], [GachaFans][fans], [Mafi.gg](https://mafi.gg/silver-palace/)\*, [Beebom](https://beebom.com/silver-palace-codes/)\* | |
| Wuthering Waves | [Open Gacha Codes](https://api.ennead.cc/codes/wuwa), [Gachafeed](https://gachafeed.moe/wuwa/codes/), [Tooltip][tooltip], [GachaFans][fans] | [Steam](https://store.steampowered.com/feeds/news/app/3513350/?l=english) |
| Blue Archive | [Gachafeed](https://gachafeed.moe/bluearchive/codes/), [Beebom](https://beebom.com/blue-archive-codes/)\* | [BlueArchive.gg](https://bluearchive.gg/feed/), [Steam](https://store.steampowered.com/feeds/news/app/3557620/?l=english) |
| Reverse: 1999 | [Gachafeed](https://gachafeed.moe/r1999/codes/), [Pocket Tactics](https://www.pockettactics.com/reverse-1999/codes) | [Steam](https://store.steampowered.com/feeds/news/app/3092660/?l=english) |
| Idle Obelisk Miner | [Obelisk Guide](https://obeliskguide.com/codes), [Pocket Gamer](https://www.pocketgamer.com/idle-obelisk-miner/codes/)\*, [Beebom](https://beebom.com/idle-obelisk-miner-codes/)\* | |

[tooltip]: https://tooltip.gg/gacha-games/codes/
[fans]: https://gachafans.com/codes

### Findings from live checks

On January 1, 2027 the scanner read all 42 endpoints successfully. The original Girls' Frontline 2 Steam feed returned HTTP 404. The replacement uses the Darkwinter application ID and retains the original settings key. A successful response may have zero current offers.

With the same captured responses, the original 19 default sources listed 148 distinct active codes. The 34 current defaults added 9 discoveries and supplied past deadlines for 32 previously undated entries. That left 125 active codes, including 13 with exact deadlines, up from 8 dated codes. The numbers describe that scan. They are neither a target count nor a guarantee that a publisher will accept a code.

- Read active and inactive entries separately from [Open Gacha Codes](https://github.com/torikushiii/OpenGachaCodes). The [HoYo Codes API](https://github.com/seriaati/hoyo-codes) provides another check on spelling and reward quantities for three games.
- Extract only the expected game section from Gachafeed. Use explicit expiry fields. A page update, first sighting or last sighting is not a deadline.
- Read GFL2 Help's server-specific records from embedded JSON. A zero deadline is open-ended. Preserve the Haoplay and Darkwinter restrictions when another source supplies a reward.
- Keep Mafi.gg and the extra Beebom and Pocket Gamer guides optional. Skip suggestions awaiting review. Some maintained lists still contain older entries.
- Read only explicitly labelled recent offers from RSS. BlueArchive.gg also uses separate coupon and reward table rows. Steam announcements can roll off the feed while a code remains valid.
- Retain individual evidence across HTTP 304 responses. Some sources differ by up to 59 seconds. Use the earliest current deadline and suppress duplicate reminders for sub-minute rounding.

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

Use Testify for assertions and Mockery-generated scanner and update engine mocks to exercise background work offline. Pin the generator in the dedicated tooling module, keep generated mocks in test-only files, and check regeneration in CI. Use the same [Taskfile](../Taskfile.yml) for local and hosted verification. Keep live source requests opt-in through `task check:sources`.

| Gate | Acceptance criteria |
| --- | --- |
| Parser tests | Representative JSON, HTML and RSS, empty responses, malformed pages, archived sections, unrelated text, time zones and repeated codes |
| Tracker tests | Cross-source and cross-game identity, first scan, repeated scan, expiry at the boundary, failure recovery, reminder suppression, settings changes, restart and concurrent use |
| UI tests | Exercise copy, archive, undo, filters, settings, scan failures and empty states with deterministic data. Inspect the layout at default and minimum window sizes |
| Live check | Print each source status and coverage for all twelve titles without persisting user data. Investigate every failed endpoint. Zero currently active codes is a valid result |
| Packaging | Run formatting, BetterAlign, golangci-lint including vet, unit tests and the race detector. Verify Windows architecture, resources and metadata. Compare the installed executable with the portable download and exercise uninstall on a disposable runner |
| Updates | Test version and architecture selection, redirects, file size, digest mismatches, failure recovery and safe restarts. Exercise the real swap helper with a disposable app |
| Releases | Rehearse all four Windows packages and verify their checksums. Gate GoReleaser publication on Windows and browser checks. Offer only newer stable Windows releases to users |
| Native acceptance | On each available OS check tray, startup opt-out, notification permission and delivery, clipboard and second launch. Document checks that still require another OS, a signed build or user interaction |
| Handoff | Document installation, source limitations, state location, removal, development and test commands. Review the diff, commit in logical units, push to origin/main and compare the remote commit with local HEAD |

If a source breaks, isolate it in Settings, keep the last successful data and add a reduced regression fixture before changing its parser. If OS registration or notification permissions fail, the list, manual scans and persisted history must continue to work. Publisher signing, notarization, store distribution, account access, automatic redemption and cloud sync are outside this first release.
