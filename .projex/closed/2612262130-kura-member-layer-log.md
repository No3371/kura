# Execution Log: Kura Member Layer

> **Status:** Complete
> **Started:** 20261226 21:32
> **Author:** Claude
> **Repo Root:** work-root itself (worktree created by the orchestrator before execution)
> **Plan File:** 2612262130-kura-member-layer-plan.md
> **Parent:** 2612262130-kura-member-layer-plan.md
> **Base Branch:** claude/sharp-bohr-uhk1on
> **Worktree Path:** kura/.projexwt/2612262130-kura-member-layer

## Pre-Check Results

PASS  Plan is committed (7802dbf projex: plans to complete the site (member, market, content, advisor))
PASS  Working tree is clean
PRE-CHECK PASSED

Assumptions checked: `AllRows` orders price points by `observed_at` ✓ | `go vet` + `go test ./...` green on base ✓ | `GET /api/member` callers: `notify.js`, tests, README only ✓. Orchestrator approved the surname-only demo personas.

## Steps

### [20261226 21:34] - Step 1: Radar "since tracked" queries
**Action:** `Item.appeared` set in `build` via `markAppeared`; `NewestActive` assertions dropped (the function itself goes in step 3 with its last caller, so every commit builds); `IsDeal`/`newer` comments corrected; `internal/radar/watch.go` + `watch_test.go` added.
**Result:** `go vet`, `go test ./internal/radar` ok. Tests cover drop/gone/below/new conditions and boundaries, two cuts, cut then raise, relist, `below` date through group movement, already-a-deal, one flagged `drop`, cap 3, as-of figures, shared items unchanged, unknown ids.
**Status:** Success
### [20261226 21:35] - Step 2: `POST /api/watch`
**Action:** `internal/web/watch.go` + `watch_test.go`; one route line; `modelKey` moved from `member.go`.
**Result:** `go vet`, `go test ./internal/web` ok. Every limit row, malformed + unknown keys beside good ones, `/` in a group key, before/after an event, future `at`, `[]`/`[]`, item equal to `/api/listings/{id}` minus history, `Store.Version` unchanged, GET 404.
**Status:** Success
### [20261226 21:36] - Step 3: Personas in `GET /api/member`
**Action:** `member.go` rewritten (three personas, watchlists with tracked-at, no events); `NewestActive` removed; `TestMemberAPI` moved to new `member_test.go` and rewritten.
**Result:** `go vet`, `go test ./internal/web ./internal/radar` ok. Both seeds: 2 models + 2 listings each, within brand + budget, at most one model per brand first; `/api/watch` on them returns recorded drops/sales/arrivals.
**Status:** Success
### [20261226 21:44] - Steps 4–7: Profile store, header, `/watchlist`, `/settings` + `/join`
**Action:** `member.js` rewritten (`localStorage["kura.profiles"]`); new `watch.js`, `popover.js`, `account.js`, `watchlist.js`, `profile.js`; `notify.js` reduced to bell + panel; `util.js` `api(path, init)`; header markup, routes, `nav.js` comments, `kura.css` blocks, `TestStaticRoutes` rows.
**Result:** `go test ./internal/web` ok. Playwright (scratch, not committed), 34-day + young seeds:
- Flow 1280: keyboard walk 登入 → pick → menu → page → 登出; Escape/focus return; guest list and dates intact across sign-in/out; un-track, undo with original date, empty state; join moves the entry; name shown as text and in no request; four toggles change badge + list and survive reload; clear removes the key; second tab follows; five damaged storage values → guest; blocked `setItem` → works for the page and says so. No console error.
- Manual 375: listing with an old cut → no notice; appended lower price → 降價 with the page's own figures; set gone → 已找到新主人 replaces it, row marked sold; unknown keys → own row; 230 entries → batches of 100; failed `/api/watch` and `/api/member` → stated, bell retries.
- Matrix {1280, 375} × {light, dark} × both seeds × 11 states: `scrollWidth <= innerWidth`, text ≥ 4.5:1, targets ≥ 24 px, no console error. Pre-existing card model links on Browse are 22 px high at 375 (`.k-card__model`, untouched).
- No `href="#"` outside `/legacy`.
**Status:** Success
### [20261226 21:46] - Step 8: Disclosure and docs
**Action:** three 哪些是示範 bullets in `pages.js`; README `GET /api/member`, `POST /api/watch`, *Newest listings*.
**Result:** each sentence checked against the running app; no stale 分頁 claim; `/methodology` 1280 + 375 without overflow or console error.
**Status:** Success

### [20261226 21:46] - Final verification
**Action:** `gofmt -l`, `go vet ./...`, `go test -race -p 2 ./...`; Playwright flow + matrix rerun on the final build; every event for all 291 seeded listings and all models compared with `price_points`, `gone_at`, `first_seen`.
**Result:** all green; 134 events, 0 mismatches; server log holds the startup line only (no key logged). `detail.js`, `model.js`, `advisor.js`, `card.js` unchanged.

| Criterion | Status | Evidence |
|---|---|---|
| No `href="#"`; header controls work by mouse + keyboard | met | grep; keyboard walk |
| Picker: 3 personas + device profile, demonstration, no password | met | flow script, screenshots |
| `/join` device-only; name in no request | met | request capture (URLs + bodies) |
| Reload + new tab keep profile; separate lists; guest's unchanged | met | flow script |
| `/watchlist` contents, undo, empty, guest | met | flow + manual scripts |
| `/api/watch` recorded changes only; writes nothing | met | tests; 134-event comparison; `Store.Version` |
| `/settings` toggles at once; states in-Kura only | met | flow script |
| vet + tests green | met | `-race` run |
| 1280/375, light/dark checks | met | matrix script |
| `/methodology`, README match | met | Step 8 |

Clean-up: scratch servers stopped by pid; nothing untracked in the worktree.
**Status:** Success

## Deviations

- Start-of-execution status commit made on the ephemeral branch, not on base: the worktree already existed and the main checkout is off limits while sibling slices run.
- Step 1: never-onboarded pairs compare with the first scan that *found stock*, not the first scan start. A failed first scan would otherwise turn the second scan's whole catalogue into 新上架 (contradicts D7).
- Step 1: `ThenTWD` uses the index's stored TWD of the price point rather than converting at query time; a rate refreshed after the index build would show a price change the shop never made.
- Step 2: key limit 512 bytes (plan 200) and body 64 KiB (plan 32 KiB). Code-less models are keyed by Japanese name at 3 bytes/char; one key over the limit would 400 a visitor's whole list.
- Step 3: across brands, models with an event are taken before those without (plan stated the preference within a brand only); matters for 王小姐, who follows every brand.
- Steps 4–7 land in one commit: the new store drops exports the old `notify.js` uses and `app.js` imports every view, so any split leaves a commit whose page does not load.
- Step 5: `.k-tools`, `.k-guest`, `.k-member` sit in one `.k-user` wrapper; as separate flex items the header's `space-between` spread them apart.
- Step 5: `savedCount(id)` added to `member.js` (picker counts, join line). Persona rows show the saved profile's count once one exists.
- Step 5: a 降價/新上架 notice kept only by the 低於行情 toggle is labelled 低於行情, and an empty list caused by switched-off kinds says so (「有些通知關掉了，其他的還沒有新的變動。」); the planned texts would have been untrue there.
- Step 6: the 只存在這台裝置 line shows for the device profile too.
- Step 7: what is sent is worded 「追蹤了哪些商品和型號、從何時開始追蹤」 instead of 「商品編號和追蹤時間」: model keys are sent as well. Step 8's 通知 bullet follows.

## Issues Encountered
- Synthetic seeds finish the first sweep 200 s *before* the first `first_seen`, so their initial catalogue reads as watched and `--young` shows many 新上架. Seed artefact; the real crawler's `first_seen` precedes the sweep's end, and D7 is covered by unit tests.

## User Interventions

None.
