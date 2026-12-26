# Execution Log: Kura Market Surfaces

> **Status:** Complete
> **Started:** 20261226 21:33
> **Author:** Claude (executor)
> **Repo Root:** kura/.projexwt/2612262131-kura-market-surfaces (worktree; precheck run here)
> **Plan File:** .projex/2612262131-kura-market-surfaces-plan.md
> **Parent:** 2612262131-kura-market-surfaces-plan.md
> **Base Branch:** claude/sharp-bohr-uhk1on
> **Worktree Path:** kura/.projexwt/2612262131-kura-market-surfaces

## Pre-Check Results
```
PASS  Plan is committed (7802dbf)
PASS  Working tree is clean
PRE-CHECK PASSED
```

## Orchestrator Decisions
- No footer link to `/models`.
- `internal/advisor` untouched; exposing the trend there is a follow-up after merge.

## Steps

### [20261226 21:50] - Step 1: Trend + filters in radar
**Action:** `radar/trend.go` (stratified trend, computed once per index build); `ModelStats.Trend`; `Filter.GroupKey` / `OnlyDrops`; sort `drop`; shared `mixedDispersion`. Tests: every row of the plan's trend table + sold-out + price-as-of-start; filter / order / paging cases.
**Result:** `go test ./internal/...` ok. Mutating each guard (leave-one-out, shop key, grade key, price-as-of-start, dispersion) fails exactly the case written for it.
**Status:** Success

### [20261226 21:57] - Step 2: API
**Action:** `GET /api/directory` + shared `modelTile` (`web/directory.go`); `/api/wanted` reuses it, adds `trend_pct`; `/api/listings` takes `drops`, `group`, returns `group_name`; `/api/overview` `method` + 4 keys.
**Result:** `go test ./internal/web` ok. Seeded 34-day DB: 17 models, 42 drops, only `M41108` has a trend (up 12.3%, 16 listings), same value on `/api/wanted`, `/api/models`. 3-day DB: only `short_history` / `no_code`.
**Status:** Success

### [20261226 22:15] - Step 3: `/models` directory view
**Action:** `js/models.js`, route, `.k-mdir*` / `.k-models*` / `.k-mpager` styles, 看更多型號 link on Home; `BAG` + `soldSpeed` exported from `home.js`.
**Result:** Playwright on an 87-model copy of the seed DB: filter, page 2, Back, reload, sort reset, `?brand=x&sort=y&page=999` (→ page 4 / 4), failed request → error line. 1280 / 800 / 375 × light / dark: `scrollWidth` = viewport.
**Status:** Success

### [20261226 22:35] - Step 4: Home shelf + Browse filters + model page link
**Action:** Home 近期降價 shelf, trend line; Browse `drops` / `group` state, 最近降價 sort, group line; model page 看全部 → Browse, crumb via 型號目錄; `.k-more` + its listener removed.
**Result:** Playwright: Home shelf = Browse first 5, 42 = 42. Load-more to 42 cards survives a listing visit + Back. Model link N = Browse count for `M41108` (23), `322.30.S21` (10), `name:ガーデンパーティPM` (15). Condition filter keeps the group, brand change and 看所有型號 drop it. DB with no cuts: no shelf, 沒有符合條件的包。 Unknown / markup-shaped group key renders escaped. No console error; form on one row at 1280; 375 no overflow.
**Status:** Success

### [20261226 22:55] - Step 5: Trend tile + mobile search
**Action:** 近 30 天開價 tile in `model.js`; `js/search.js`; ≤767 px header search row and 16 px fields.
**Result:** Playwright: up / few / no-code from the seed DB, short-history from the 3-day DB, down / flat / unknown via stubbed responses. `M41108` reads 漲 12% on Home and its model page (16 listings). At 375 px, `document.activeElement` is the field in the same task as the icon's click; typing + Enter → `/browse?q=ネヴァーフル`; on `/browse` the page's own field gets focus; Escape returns to the icon; guest and signed-in header fit. 1280 header unchanged by the class.
**Status:** Success

### [20261226 23:10] - Step 6: Methodology, README
**Action:** `pages.js` 近期降價, 近 30 天開價, 哪些是示範 copy (numbers from `ov.method`); README trend section, API rows, test line.
**Result:** `/methodology` renders every number; no `NaN` / `undefined`.
**Status:** Success

### [20261226 23:15] - Post-execution verification
**Action:** `gofmt -l .`, `go vet ./...`, `go test -p 2 ./...`; Playwright walk of 8 routes × light / dark × 1280 / 375 (header search open on 375) on three DBs: 34-day, 3-day, 87 models without price cuts.
**Result:** All green. No horizontal scroll, console error, target under 24 px, or text under 4.5:1 among the elements added. Focus ring visible on tiles, pager, switches, 看所有型號. Not checked: a real iOS device (keyboard, zoom), real crawl data, real shop photos.
**Status:** Success

| Criterion | Proof |
|---|---|
| `/models` | Steps 2, 3; days withheld on the 3-day DB |
| Home 近期降價 | Step 4: same first 5, 42 = 42; absent without cuts |
| 看全部 N 件 = Browse count | Step 4: three groups, incl. dotted and `name:` keys |
| One trend computation, always a tile, Home only up / down | Steps 2, 5 |
| Trend robust to mix, dear arrivals, any one listing | Step 1 table + mutations |
| Phone search | Step 5 |
| Tests, themes, widths | this entry |

**Clean-up:** servers stopped; nothing left in the worktree. Scratch lived outside the repo.

## Deviations
- Worktree and branch were created by the orchestrator before execution, so the plan's In Progress status is committed here, not on base.
- Step 3: 看更多型號 sits under the 大家都在找 list, right-aligned, not in the section head. At ≥768 px the hero's hanging 鑑定卡 covers that corner and took the clicks (found by Playwright).
- Step 3: pager links have a border, so the available direction differs from the plain-text end by more than shade.
