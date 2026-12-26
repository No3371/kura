# Walkthrough: Kura Member Layer

> **Execution Date:** 2026-12-26
> **Completed By:** Claude
> **Source Plan:** 2612262130-kura-member-layer-plan.md
> **Parent:** 2612262130-kura-member-layer-plan.md
> **Log:** 2612262130-kura-member-layer-log.md
> **Audit:** 2612262230-kura-member-layer-audit.md
> **Result:** Success (10/10 criteria, on synthetic data)

---

## Summary

Every header control works: sign-in picker with three demo personas, 加入會員 as a profile kept only in this browser, account menu, `/watchlist`, `/settings`. Notifications are computed by a stateless `POST /api/watch` from changes the crawl recorded after each entry was tracked. Audit found seven defects, all fixed before close.

---

## Execution

| Step | Actual | Deviation |
|---|---|---|
| 1 Radar | `watch.go`: `ListingSince`, `ModelSince`, `markAppeared`; `NewestActive` deleted | A pair without a complete sweep compares with the first scan that found stock, not the first scan start |
| 2 API | `POST /api/watch`, tests for every limit | Key ≤ 512 bytes, body ≤ 64 KiB (plan 200 / 32): Japanese model names are 3 bytes a character |
| 3 Personas | `GET /api/member` → 3 personas, no feed | Models with an event come first across brands too |
| 4–7 UI | `localStorage["kura.profiles"]`; new `watch`, `popover`, `account`, `watchlist`, `profile` modules | One commit: any split leaves a page that does not load |
| 8 Copy, README | 哪些是示範, API table, *Newest listings* | None |
| Audit fixes | Header at 768 px; one bad stored key no longer blanks the list; undo keeps read marks; `/settings` and `/join` state; copy | Not in plan |
| Merge at close | Base (content + market slices) merged in; see below | Not in plan |

**Change log:** 25 files outside `.projex/`, +2166 / −495. Created: `internal/radar/{watch,watch_test}.go`, `internal/web/{watch,watch_test,member_test}.go`, `static/js/{account,popover,profile,watch,watchlist}.js`. None planned was left out.

**Merge:** six files conflicted (`README.md`, `radar.go`, `server_test.go`, `app.js`, `pages.js`, `kura.css`), both sides kept. Beyond the conflicts:

- Both slices had a `priceAt`; this one is now `pointAt`.
- A stored price of 0 means "not shown" (market slice's rule), so `/watchlist` no longer compares it.
- `info.js`: 隱私權政策 now names the join name, notification settings and tracked-at time; 常見問題 names both the picker and 加入會員.

---

## Success Criteria

| Criterion | Evidence | Result |
|---|---|---|
| No `href="#"`; header works by mouse and keyboard | grep; keyboard flow | Pass |
| Picker: 3 personas + own profile, demonstration, no password | flow, screenshots | Pass |
| `/join` device-only; name in no request | request capture | Pass |
| Profile survives reload and new tab; lists separate; guest's list unchanged | flow | Pass |
| `/watchlist` contents, undo, empty, guest | flow | Pass |
| `/api/watch`: recorded changes only, writes nothing | 134 events vs stored rows, 0 mismatches; `Store.Version` test | Pass |
| `/settings` toggles act at once; in Kura only | flow | Pass |
| vet + tests | below | Pass |
| Widths, themes, contrast, targets | matrix | Pass |
| `/methodology`, README match | read against behaviour | Pass |

**Re-run on the merged slice:** `gofmt -l` empty; `go vet` clean; `go test ./...` ok; `node --check` ok. Chromium, 34-day and 3-day DBs: keyboard flow, 11 states × 1280 / 375 × light / dark, header and panels at 320–1280 px as guest and member (768 px included), phone search beside the bell, and the market slice's own 11 pages: no failure, overflow or console error. The 134-event comparison was not repeated.

---

## Open

- `POST /api/watch` has no rate limit (audit O2: 0.38 s worst case measured on 14,550 listings).
- `model.js` promises 低於行情 notices that a name-only model never gets (audit O1).
- 隱私權政策 says the advisor conversation stays in this tab: true once the advisor slice lands; recheck then.
- 新上架 on a real first catalogue: unit tests only.
- Not verified: Firefox, Safari, real phone, screen reader, real photos and web fonts.
- Minor items: audit § Open.

---

## Key Insights

**Rationale promoted:** README § Newest listings (what 新上架 leaves out), § API (`/api/watch` is stateless).

- Sending only key + tracked-at and deriving the rest on the server keeps a notice's figures equal to the listing page's.
- One malformed stored entry must cost that entry only: validate when reading storage, not when the server refuses the batch.
