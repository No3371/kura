# Walkthrough: Kura Market Surfaces

> **Execution Date:** 2026-12-26
> **Completed By:** Claude
> **Source Plan:** 2612262131-kura-market-surfaces-plan.md
> **Parent:** 2612262131-kura-market-surfaces-plan.md
> **Log:** 2612262131-kura-market-surfaces-log.md
> **Audit:** 2612262231-kura-market-surfaces-audit.md
> **Result:** Success (7/7 criteria, on synthetic data)

---

## Summary

Built from crawl data: `/models` 型號目錄, Home 近期降價, Browse `drops` / `group` filters, a gated 30-day asking-price trend, phone header search that focuses on the first tap. Audit found seven defects, all fixed before close. Never run on real crawl history.

---

## Execution

| Step | Actual | Deviation |
|---|---|---|
| 1 Radar | `trend.go`: per shop × grade, one computation per index build; `Filter.GroupKey` / `OnlyDrops`; sort `drop` | None |
| 2 API | `GET /api/directory`; `drops`, `group`, `group_name` on `/api/listings`; `trend_pct` on `/api/wanted`; 4 `method` keys | None |
| 3 `/models` | Brand filter, 3 sorts, URL paging | 看更多型號 sits under the list, not in the section head: the hero's 鑑定卡 covered it and took clicks at ≥768 px. Pager links have a border |
| 4 Home, Browse, model page | Shelf, switch, group line; 看全部 N 件 → Browse | None |
| 5 Trend tile, `search.js` | Tile always present; 資料不足 states its reason | None |
| 6 Methodology, README | Numbers from `ov.method`; README § Asking-price trend | None |
| Audit fixes | Tile columns ≥300 px; the two meanings of 行情 stated; ¥0 no longer counts as a price in cuts or trend; 4 minor | ¥0 rule not in plan |

**Change log:** 19 files outside `.projex/`, +1178 / −112. Created: `internal/radar/{trend,trend_test}.go`, `internal/web/{directory,directory_test}.go`, `static/js/{models,search}.js`. None planned was left out.

---

## Success Criteria

| Criterion | Evidence | Result |
|---|---|---|
| `/models` filter, sorts, paging, gated days, Home link | API tests; browser on 34-day, 3-day and 87–105-model DBs | Pass |
| 近期降價 iff a recent cut; link count = Browse | 42 = 42; absent on a DB without cuts | Pass |
| 看全部 N 件 = Browse count | 23 = 23 (`M41108`); API: all 17 models | Pass |
| One trend computation; model page always a tile; Home only up / down | 漲 12% in both and in the API; 資料不足 on 3-day DB | Pass |
| Trend robust to mix, dear arrivals, any one listing | `trend_test.go`; each guard mutated, its case fails | Pass |
| Phone: one tap focuses the field | Browser, 375 px (not a real iOS device) | Pass |
| vet + tests, themes, widths | below | Pass |

**Re-run at close:** base merged in first (content slice). Conflicts: `README.md` API table, `app.js` imports; both sides kept. `gofmt -l` empty; `go vet` clean; `go test ./...` ok; `node --check` ok. 11 pages × 2 DBs × 1280 / 375 × light / dark in Chromium: no overflow, no console error.

---

## Open

- Definition § Canvas deviations still says no trend, no 看更多型號: updated after all slices land.
- Exposing `ModelStats.Trend` to the advisor: not done.
- With `-refresh-every` on (default off), a refresh counts as "seen", so a shop whose full crawls fail stays eligible for the trend.
- Not verified: real iOS keyboard and zoom | real crawl data and shop photos | web fonts.
- Minor items: audit § Open.

---

## Key Insights

**Rationale promoted:** README § Asking-price trend.

- A raw "median then vs now" moves with stock mix alone; stratify, then require the result to survive losing any one listing.
- A stored price of 0 means "not shown": every price comparison must skip it.
