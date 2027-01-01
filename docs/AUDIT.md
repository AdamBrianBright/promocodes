# Architecture and maintenance audit

Reviewed January 1, 2027. The main risks were duplicate alerts, stale listings, lost edits during a scan, and tool dependencies leaking into the desktop build.

| Principle | Finding | Change |
| --- | --- | --- |
| KISS | Source order and the first duplicate row could determine what a player copied. | Compare the game and case-folded token. Keep a published spelling and one reward description. An explicit deadline outweighs an undated guide. |
| DRY | Guide headings, region labels, reward text and source validation were mixed into traversal and transport code. | Share guide parsing, GFL2 server names, the two JSON row formats, and the final game and token checks. Use the same activity and description rules in the diagnostic command. |
| YAGNI | Adding a source should take a catalog entry and a parser or a small fixture. | Keep the catalog fixed. Avoid a scripting engine, user-provided fetch URLs, a database, and a dependency injection framework. |
| SOLID | The merge routine also formatted notifications. The source package also managed HTTP. Copying one code built a snapshot of every entry. | Separate collection, reconciliation, alert decisions, storage and transport. Look up one visible record by ID for clipboard actions. Keep the two existing consumer-owned interfaces small. |
| Hexagonal architecture | Network and desktop integration can make domain behavior difficult to test deterministically. | The desktop connects the HTTP scanner to `tracker.Scanner`. The tracker accepts results and emits alerts. Wails handles windows, system notifications, startup and clipboard operations. The updater uses `update.Engine`. |

## Boundaries

- [Catalog and parsers](../internal/source) own the fixed HTTPS destinations and turn response bytes into listings. They reject unknown layouts and results outside a source's games. Embedded JSON is decoded as data. The desktop never runs third-party scripts.
- [HTTP scanner](../internal/scan/fetch.go) owns request deadlines, redirects, the body limit and conditional requests. It serializes requests per host and allows four concurrent requests overall. A response earns cache validators only after successful parsing.
- [Tracker](../internal/tracker) owns identity, settings, scheduling and reminders. [Collection](../internal/tracker/merge.go) handles duplicate rows, source health and absences. [Reconciliation](../internal/tracker/reconcile.go) resolves conflicts across cached and fresh evidence. Source order breaks ties after spelling and reward quality.
- [Storage](../internal/tracker/storage.go) loads version-one libraries and replaces the file after the pending state has been written and synced. Evidence maps are copied on change. A failed save cannot publish an alert or mutate the last successful state. The concrete file store stays local to the package because there is one persistence mechanism.
- [Desktop](../cmd/promocodes) connects the platform services. The UI sends a saved code ID or a catalog ID for clipboard and browser actions. [Update](../internal/update) handles release selection, download verification and restart separately from promo-code scans.

## Decisions worth preserving

1. A successful empty single-game response can start an absence check. A missing section on a multi-game page clears a pending absence so a subsequent HTTP 304 cannot confirm a partial page. A second successful absence at least an hour later withdraws that source's evidence. RSS and errors cannot withdraw evidence.
2. Current listings take precedence over a duplicate archived row from the same source. Across sources, past deadlines defeat undated claims. A later explicit deadline can represent an extension. Differences under one minute cannot revive a code or trigger an extra reminder.
3. New sources inherit their catalog defaults on upgrade. Existing opt-outs, discovery times, used status and reminder history survive. Pausing all sources for an entry keeps its last displayed state. Known deadlines still apply offline.
4. Only the game-scoped identity is case-insensitive. A player copies an actual source spelling. Region and cloud-save conditions survive when a separate source has better reward details. A code reused for a different promotion within the same game still shares its history. The data does not provide a reliable campaign identity.
5. The [tool module](../tooling/go.mod) and [release module](../tooling/release/go.mod) isolate incompatible transitive dependencies. The release module builds only on demand. Generated binaries and vendor trees are disposable. The tracked inputs are the tagged imports, module files and checksums.

## Verification

Run `task verify` for module consistency, Mockery regeneration, formatting, BetterAlign, golangci-lint and offline tests. `task verify:all` adds race checks, browser tests, the native window smoke test and a disposable update. Use `task check:sources -- -details` to investigate upstream changes. Live counts vary, so CI uses reduced fixtures and a local HTTPS server.

The [merge tests](../internal/tracker/merge_test.go) cover order independence, archive conflicts, withdrawals, disabled sources, partial pages, rounding, reward quantities and restrictions. The [scanner tests](../internal/scan/fetch_test.go) exercise request bounds, cancellation, redirects, response limits and cache safety. The [UI tests](../tests/ui.mjs) cover filtering, scoped controls, archives, offline expiry and the update flow.
