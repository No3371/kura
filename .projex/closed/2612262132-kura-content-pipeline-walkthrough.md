# Walkthrough: Kura Content Pages, 資料管線, Refresh Cadence

> **Execution Date:** 2026-12-26
> **Completed By:** Claude
> **Source Plan:** 2612262132-kura-content-pipeline-plan.md
> **Parent:** 2612262132-kura-content-pipeline-plan.md
> **Log:** 2612262132-kura-content-pipeline-log.md
> **Audit:** 2612262232-kura-content-pipeline-audit.md
> **Result:** Success (7/7 criteria on this branch); copy recheck on the merged tree open

---

## Summary

Five placeholder footer pages now hold real content. `/pipeline` + `GET /api/pipeline` show where data comes from, per-shop freshness and the crawl log. Footer shows last-read time. Optional first-pages refresh (`-refresh-every`, default off) runs between full crawls. Audit found one untrue label, fixed before close. Refresh never run against the live shops.

---

## Execution

| Step | Actual | Deviation |
|---|---|---|
| 1 Store | `crawl_runs.mode` + migration; `StartRefresh`, `RunsByMode`, `LatestRuns`, `ShopStates`, `LastRead` | None |
| 2 Crawler | `RefreshPages`, `RefreshAll`, shared `sweep`; `crawl.Schedule`: one goroutine, full crawl wins ties | None |
| 3 Flags | `-refresh-every`, `-refresh-pages`, `checkSchedule`; `RunRefresh` / `runExclusive` | `Cadence.RefreshPages` carries the `-max-pages` cap, so the page never overstates it |
| 4 API | `/api/pipeline` per contract; overview `updated_at`; stored errors → 「讀取失敗」 | `/api/overview` also answers a crawl-log read failure with fixed text |
| 5 `/pipeline` | `pipeline.js`, footer link, `paintStatus` per navigation | Never-read shop shows 還沒有, not 正常; tables carry `.k-dist__table` + `.k-pipe__log` instead of grouped selectors |
| 6 Content pages | `info.js`, five routes; `renderPending` + `.k-pending` deleted | FAQ quotes the shop button by its real label |
| 7 README | *Keeping it fresh*, flags, API, routes, tests | None |
| Audit fix | 「最近完整巡一輪」 → 「最近巡一輪」; 「每 N 小時完整巡一輪」 → 「每 N 小時把各店的品牌巡一輪」 | Replaces plan copy: many full-mode runs are partial |

## Change Log

21 files outside `.projex/`, +1274 / −80.

| Files | Change |
|---|---|
| `internal/crawl/schedule.go`, `internal/web/pipeline.go` + tests; `static/js/info.js`, `static/js/pipeline.js` | Created |
| `internal/store/{schema.sql,store.go}`, `internal/crawl/crawler.go`, `cmd/kura/main.go`, `internal/web/server.go` + tests | Modified |
| `internal/web/static/{index.html,kura.css}`, `static/js/{app,pages,util}.js`, `README.md` | Modified |

All in plan; none planned was left out. `railway.toml` unchanged.

---

## Success Criteria

| Criterion | Evidence | Result |
|---|---|---|
| Six routes real, no pending view | Browser, every footer route; `renderPending` gone | Pass |
| `/pipeline` content + links | Browser; linked from footer and `/methodology` | Pass |
| No stored or DB error text in either API | `internal/web` tests; audit re-seeded marked errors, 0 hits | Pass |
| Footer FX + last read; absent when none | Browser, seeded and empty DB | Pass |
| Refresh off by default; no miss, onboarding, product page, overlap or skipped full crawl | `internal/crawl`, `internal/store` tests; 4 audit mutations all killed | Pass |
| 1280 / 375, light / dark, AA, focus | No page overflow; lowest contrast 4.93:1; 2px ring | Pass |
| `railway.toml` unchanged; vet + race tests | Empty diff; all ok | Pass |

**Re-run at close:** base had not moved, no merge needed. `gofmt -l` empty; `go vet` clean; `go test -race -count=1 ./...` ok; `node --check` ok on 5 files; home + 7 footer routes × 1280 / 375 in Chromium (light): no overflow, no console error.

---

## Open

- [ ] **Copy recheck on the merged tree** (plan Step 7 table; audit condition). 隱私權政策, FAQ and 服務條款 describe the member and advisor slices: `localStorage`, `POST /api/watch`, `sessionStorage` conversation. Not true until both land.
- [ ] Owner's decision: enable the refresh on the deploy (plan § Notes has the line). Until then `/pipeline` states the full-crawl cadence only.
- Not verified: live shops | real web fonts | 進行中 with a real crawl running.
- Minor notes left as they are: audit § Minor.

---

## Key Insights

**Rationale promoted:** README § Keeping it fresh.

- `complete` is a claim about one run, not a round: copy built on it must say so.
- Two tickers whose intervals divide each other collide; one scheduler owning both kinds avoids a full crawl skipped for a day.
