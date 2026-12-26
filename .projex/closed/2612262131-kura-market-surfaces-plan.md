# Kura Market Surfaces — 型號目錄, 近期降價, Browse Filters, 30-Day Asking Trend, Mobile Search

> **Status:** Complete
> **Created:** 2026-12-26
> **Author:** Claude (planner)
> **Parent:** 2610130420-kura-roadmap-nav.md
> **Source:** Orchestrated slice "market" of the human request "Complete the whole site"
> **Related Projex:** 2610130449-kura-mock-def.md (Boundaries binding; § Canvas gaps) | parallel slices: member, content, advisor (own plans)
> **Worktree:** Yes
> **Completed:** 2026-12-26
> **Walkthrough:** 2612262131-kura-market-surfaces-walkthrough.md
> **Log:** 2612262131-kura-market-surfaces-log.md
> **Audit:** 2612262231-kura-market-surfaces-audit.md

---

## Summary

Adds the missing market surfaces, all from crawl data: `/models` directory | Home 近期降價 shelf | Browse `drops` + `group` filters | gated 30-day asking-price trend | usable mobile header search. Demand (「這週 N 人在找」) stays the only seeded figure.

**Scope:** `internal/radar`, `internal/web` (market handlers + views), matching CSS, tests, methodology sentences these changes affect, one README section.
**Estimated Changes:** ~18 files; 6 new (`radar/trend.go`, `radar/trend_test.go`, `web/directory.go`, `web/directory_test.go`, `js/models.js`, `js/search.js`).

---

## Objective

### Problem / Gap / Need
- Home 大家都在找 omits 看更多型號: no model list exists.
- 近期降價 (HANDOFF §4.A) absent; `Item.Drop` computed, surfaced only on cards.
- Model page 看全部 N 件 reveals hidden cards: Browse cannot filter by group.
- 30-day trend (def: Real-derived) not built.
- Mobile `.k-search-icon` opens `/browse` with nothing focused: visitor must find and tap a second field.

### Success Criteria
- [x] `/models`: brand filter, 3 sorts, paging in URL; each tile = photo or bag icon, median, in-sale count, days-to-sell only when `SoldStatsReady`; Home 大家都在找 links to it.
- [x] Home 近期降價 appears iff ≥1 recent drop; its link opens `/browse?drops=1` listing the same first items; total on link = Browse count.
- [x] Model page 看全部 N 件 opens Browse whose count = N.
- [x] Trend: one computation (`radar.ModelStats.Trend`); model page always shows value or 資料不足 + reason; Home tile shows it only for up/down.
- [x] Trend not moved by grade/shop mix shift, by a few expensive arrivals, or by any single listing (unit tests).
- [x] 375 px: one tap on header search icon → text field focused, typing works; no navigation needed first.
- [x] `go vet ./... && go test ./...` green; light/dark × 1280/375 no horizontal page scroll, no console error.

### Out of Scope
- `internal/advisor/*` (advisor slice). `ModelStats.Trend` is available there; exposing it is that slice's call.
- `GET /api/drops`, `Engine.Drops`, `Overview.Drops`, `/api/models` array response, `/legacy/`: unchanged (member feed + legacy depend on them).
- Footer/header links to `/models`; keyword search inside directory; trend chart; trend per listing.

---

## Context

### Current State (verified)
- `radar.go`: `build` → items, groups (`brand|group_key`); `stats(g)` → `ModelStats` (used by `Get`, `Model`, `Models`); `Search(Filter)`; `sortItems` unknown sort = deal. `Item.Drop` = latest price change was a cut, no age limit.
- `store.Onboarded` = finish of each source+target's first complete sweep; pairs never completely swept (GALLERY RARE brands > 40 bags, ALLU brands > 10 pages) are absent.
- `price_points` hold only changes; price at time t = last point ≤ t. `gone_at` cleared if a listing reappears.
- `Engine.latest` = last observation; used instead of wall clock for history span.
- `browse.js`: URL = state, two forms mirrored by `syncControls`, whose checkbox branch hardcodes `st.deals`.
- `GET /api/models` returns bare array, limit 40; consumed by `/legacy/` + tests.
- `app.js` router intercepts `<a href="/…">` unless `defaultPrevented`; imported modules' document listeners register before its own.

### Key Files

| File | Change |
|------|--------|
| `internal/radar/trend.go` (new) | Trend type, constants, computation |
| `internal/radar/radar.go` | `build`: eligibility + trends; `ModelStats.Trend`; `Filter.OnlyDrops/GroupKey`; sort `drop` |
| `internal/radar/trend_test.go` (new), `radar_test.go` | trend cases; filter/sort cases |
| `internal/web/directory.go` (new), `directory_test.go` (new) | `GET /api/directory`, shared `modelTile` |
| `internal/web/wanted.go`, `wanted_test.go` | reuse `modelTile`; `trend_pct` |
| `internal/web/server.go`, `server_test.go` | 1 route; 2 listing params + `group_name`; `method` keys; static-route cases |
| `static/js/models.js`, `static/js/search.js` (new) | directory view; mobile search toggle |
| `static/js/home.js`, `browse.js`, `model.js`, `app.js` | shelf + links; filters; tile + link; route + import |
| `static/kura.css` | next to `.k-search`, `.k-want`, `.k-mstats`, Browse blocks + their mobile rules |
| `static/js/pages.js` | 3 sentences/paragraphs only |
| `README.md` | trend method section |

### Dependencies
- **Requires:** none.
- **Blocks:** optional advisor exposure of `Trend`.

### Constraints
- No framework/build/dependency; CSP intact; `esc()` on all data; no projex references in source; comments in existing rationale style; stale comments in touched code corrected (home.js "看更多型號 left out", "30-day trend not drawn"; model.js 看全部 rationale and crumb rationale).
- Never display Kura's internal rank. Median labels keep meaning "all in-sale listings".
- Direction never by colour alone; keep it neutral ink (red/green conventions differ between Taiwan and the West).
- Shared files: small local hunks. `index.html`: **no edit** (header belongs to member slice).

### Assumptions
- Real models with ≥10 comparable bags at both ends may be few; many pages will say 資料不足. Accepted: absence beats a false trend.
- `python3 …/dev/seed.py` DB: 34 days; at planning time only `LOUIS VUITTON/M41108` clears sample gates (13 → 12 bags, 16 distinct, +12%).

### Impact Analysis
- **Direct:** Home, Browse, model page, new `/models`, `/api/listings`, `/api/wanted`, `/api/overview` (added keys only).
- **Adjacent:** `/api/listings/{id}` `model` and `/api/models*` gain `trend` (additive). Detail page ignores it.
- **Downstream:** advisor slice (`model.js` 問顧問 button), content slice (`pages.js`), member slice (header CSS nearby).

---

## Implementation

### Overview

Engine first (trend, filters), then API, then views, then copy/docs.

### Trend method (decision)

Question answered: "for bags of the same condition at the same shop, is asking price now different from 30 days ago?"

| Candidate | Verdict |
|---|---|
| Median of all in-sale now vs then | ✗ grade/shop mix alone moves it. Planning simulation (no price rise, 35% turnover, 10% of kept bags cut) → read ≥3% movement in 7–52% of runs |
| Same listing now vs then | ✗ survivors only: sold bags drop out, sellers mostly cut → reads down for structural reasons |
| Rank-adjusted prices pooled across grades | ✗ internal factors are guesses; a mix shift leaks their error into the result |
| **Stratified by shop × shop grade, fixed strata, robust to any one listing** | ✓ below |

Algorithm (`end` = `Engine.latest`, `start` = `end − TrendWindow`):
1. Groups keyed `name:` → `no_code` (one name spans leathers/sizes; composition cannot be separated).
2. Eligible listing: its source+target finished first complete sweep ≤ `start` **and** was last observed (max first/last seen/gone over the pair) ≥ `end − 3 days`. No eligible listing in group → `short_history`. Reason: before onboarding, "on sale at start" is only the part Kura had read; a silent shop would read as unchanged prices.
3. Per stratum {source, condition code; skip empty code}: S = on sale at `start` (`first_seen ≤ start`, not gone or `gone_at > start`) at price as of `start`; E = active now at current price. Keep stratum if both ≥ `MinComps` (3) and `dispersion` of each ≤ 0.4 (the valuation's existing mixed-group limit; extract the literal to a const used by both).
4. Sum of S and sum of E across kept strata must each be ≥ `TrendMinListings` (10), else `few_listings`.
5. `log r = Σ w·ln(median E / median S) / Σ w`, `w = |S||E| / (|S|+|E|)`; `pct = r − 1`.
6. `|pct| < TrendMinPct` (0.05) → `flat`. Otherwise recompute with each compared listing left out of both ends (steps 3 + 5, not 4): if any run has no stratum left, changes sign, or falls under `TrendMinPct` → `flat`. Else `up`/`down`.

Same simulation, final gate: spurious up+down ≤6% of runs in every no-rise layout tested (worst: two grades of 6, σ 13%, mix shift). Cost accepted: +15% on new arrivals alone is reported in only 3–24% of runs; UI therefore says "no *clear* change", never "price unchanged".

Known limit, state in comment: a listing that left and came back counts as on sale throughout (`gone_at` is cleared).

### Step 1: Trend + filters in radar

**Verify-Projex:** Encouraged
**Confidence:** High | **Depends on:** None
**Files:** `internal/radar/trend.go` (new), `radar.go`, `trend_test.go` (new), `radar_test.go`

**Changes:**

```go
const (
    TrendWindow      = 30 * 24 * time.Hour
    TrendMinListings = 10
    TrendMinPct      = 0.05
    DropWindow       = 30 * 24 * time.Hour // how recent a cut must be for 近期降價
)

// Trend: State = up | down | flat | short_history | few_listings | no_code
type Trend struct {
    State    string  `json:"state"`
    Pct      float64 `json:"pct,omitempty"`      // signed; only for up/down, so no client can print noise
    Listings int     `json:"listings,omitempty"` // distinct listings compared; up/down/flat
}
```

- `ModelStats` += `Trend Trend json:"trend"`. `build`: after the row loop knows `latest`, derive per-pair last observation, set unexported eligibility on items, compute one Trend per group into an `Engine` map swapped under the same lock; `stats(g)` reads the map. Do not compute in `stats`: `Models("")` runs it for every group per request.
- `Filter` += `GroupKey string json:"group_key,omitempty"` (exact match) and `OnlyDrops bool json:"only_drops,omitempty"`. Predicate: active-status rule as today, `Drop != nil`, `Drop.At` within `DropWindow` of `e.now()`. Wall clock, not `latest`: "近期" is relative to the reader.
- `sortItems` += `"drop"`: items with Drop first, latest `Drop.At` first, ties by ID; items without Drop after, in `newer` order. Update `Filter.Sort` comment.

**Tests** (`row()` leaves `LastSeen` zero: set it; onboard the test pair at/before `start`; build with controlled `latest`):

| Case | Expect |
|---|---|
| 12 same-grade bags unchanged | `flat`, Listings 12 |
| all 12 repriced +10% after `start` | `up`, Pct ≈ 0.10; −10% → `down` |
| 6 grade A @100k + 6 grade C @50k, then 6 more A @100k arrive | `flat` (raw median would rise) |
| 10 @100k, then 6 @125k same grade arrive | `flat` (median still 100k) |
| 10 @100k, then 6 @200k same grade arrive, only stratum | `few_listings` (end dispersion 1.0 > 0.4 drops the stratum) |
| start 6@100k + 5@106k; one 100k gone, one 106k arrives | `flat` (raw +6%; leaving out the arrival gives +3%) |
| pair absent from `onboarded` / onboarded 29 days before end / silent > 3 days | `short_history` |
| 9 bags at one end | `few_listings` |
| `name:` group | `no_code` |
| second source reusing same grade code at other price level | not pooled: `flat` |
| price point after `start` on a since-gone listing | start uses price as of `start` |

Filters: `GroupKey`+brand total = `Model().Active`; `OnlyDrops` excludes 31-day-old cut, price rise, gone listing; `drop` order and paging total.

**Verification:** `go test ./internal/radar`.
**If this fails:** trend is additive; drop `trend.go` + map, keep filters.

### Step 2: API

**Confidence:** High | **Depends on:** Step 1
**Files:** `internal/web/directory.go` (new), `directory_test.go` (new), `wanted.go`, `wanted_test.go`, `server.go`, `server_test.go`

**Changes:**
- `modelTile` struct + builder in `directory.go`: `brand, group_key, model_name, model_code?, image_url?, median_twd, active, median_days_to_sell?` — moved out of `wantedModel` (first non-pending photo via `Radar.Model`; days gated on `SoldStatsReady`). `wantedModel` embeds it, keeps `rank`, `seekers`; adds `trend_pct *float64 omitempty` set only for up/down. Existing `/api/wanted` keys unchanged.
- `GET /api/directory?brand=&sort=&limit=&offset=` → `{"total": n, "models": [modelTile]}`.
  - Only models with `Active > 0`; total counts all matches.
  - `sort`: `listed` (default/unknown: Active desc) | `price_asc` | `price_desc` (median). Ties: brand, then group key.
  - limit default 24, max 100; negative offset → 0; offset past end → `models: []`, not null. Unknown non-empty brand → total 0 (`canonicalBrand` returns "" = all: check explicitly). Build photos only for the returned page.
  - Rejected for comment: extending `/api/models` (array shape is consumed by `/legacy/`); a days-to-sell sort (one sale can carry the median, so the top would be noise).
- `/api/listings`: `drops=1` → `OnlyDrops`; `group=KEY` → `GroupKey`. With `group` set and brand+group known, response adds `group_name` (`ModelName` | `ModelCode` | key).
- `/api/overview` `method` += `drop_days`, `trend_days`, `trend_min_listings`, `trend_min_pct` (from the constants).

**Tests:** directory: brand filter, sold-out model excluded, sorts, two pages without overlap/gap, days absent before gate, placeholder photo skipped, unknown brand, past-end offset. Listings: `group` total = model `active` over HTTP, including a key with `/` or `name:`; same key in two brands separated by brand; `drops=1`. Overview: 4 new keys. Static routes: `/models`, `/js/models.js`, `/js/search.js`. Wanted: `trend_pct` absent on short history.

**Verification:** `go test ./internal/web`; curl each endpoint on the seeded DB.
**If this fails:** revert `server.go` route/params; radar unaffected.

### Step 3: `/models` directory view

**Confidence:** High | **Depends on:** Step 2
**Files:** `js/models.js` (new), `js/app.js`, `js/home.js` (exports), `kura.css`

**Changes:**
- Route `[/^\/models$/, renderModels, "型號目錄 · Kura 蔵"]` after `/browse`.
- URL state `brand, sort, page`; defaults omitted; whitelisted as in `browse.js` `readState` (brand = brands with active listings, no listing counts in labels: they are not model counts; page = positive integer ≤ 6 digits). 24 per page.
- Structure: crumb 首頁 / 型號目錄 | h1 + `{total} 個型號在售` (`aria-live="polite"`) | one form, 2 selects | `<ol>` of tiles | pager.

| Element | Copy |
|---|---|
| lead | 依型號看行情：每個型號的在售件數、中位數，都從店家的在售商品算出來。 |
| selects | 品牌：全部品牌 … · 排序：在售最多 / 行情 ↑ / 行情 ↓ |
| tile facts | `行情 NT$x` · `{speed}在售 N 件` (same wording/order as 大家都在找) |
| pager | `上一頁` · `第 2 / 12 頁` · `下一頁` (`<nav aria-label="分頁">`) |
| no match | 沒有符合條件的型號。 |

- Tile = one link to the model page: mat, brand, model name, model code (when it differs from name), facts. Export the bag icon + days phrase from `home.js`; reuse `.k-want__mat/__brand/__model/__facts/__price`; new `.k-mdir*` rules directly after the `.k-want` block: grid `repeat(auto-fill, minmax(260px, 1fr))` with mat left, text right; one column ≤767px with 1px rule separators. Code/name use `overflow-wrap: anywhere`.
- Pager: real links (`/models?…&page=n`), so router gives history, scroll and heading focus; absent end = plain text not link; hidden when 1 page; targets ≥44px high. Page > last → fetch and show last page.
- Select change: reset page, `replaceURL`, replace results + count in place with a `seq` guard and `aria-busy` as in `browse.js`; focus stays on the select. One document-level listener at module load. Failure → `.k-error` text used by Browse.
- `overview.active === 0` → `EMPTY_HTML`.

**Verification:** Playwright: filter + page 2 + Back restores page 1; reload keeps state; invalid `?brand=x&sort=y&page=999` renders safely.
**If this fails:** remove route + Home link; other steps independent.

### Step 4: Home shelf + Browse filters + model page link

**Confidence:** High | **Depends on:** Step 2 (看更多型號 link: Step 3)
**Files:** `js/home.js`, `js/browse.js`, `js/model.js`, `kura.css`

**Home:**
- 大家都在找 head += `<a href="/models">看更多型號 →</a>` (`.k-sec__more k-link`).
- New shelf between 最新上架 and 價格最美: h2 `近期降價`, `/api/listings?drops=1&sort=drop&limit=5`, rendered with `row()`, omitted when total 0; link `/browse?drops=1` 「看全部近期降價 N 件 →」. Cards already show 已降價，原價.
- `rowHTML` facts: third line only when `trend_pct` present: `近 30 天開價漲 6%` / `近 30 天開價跌 6%`. No line for flat/insufficient; no colour, icon or chart.

**Browse:**
- State += `drops`, `group`. `group` kept only with a valid brand; max 200 chars; key order `deals, drops, brand, group, …`.
- `SORTS` += `["drop", "最近降價"]`. Default sort = `drop` when `drops` is on, else `deal`; `readState`/`stateQuery` both use that rule. Flipping the drops switch while sort is the old default moves to the new default; an explicitly chosen other sort stays.
- Switch 「只看近期降價」: wide form next to 只看低於行情; narrow form inside the 篩選與排序 panel (two switches + button do not fit 343px). Fix `syncControls` checkbox branch to `st[el.name]`. Reduce `.k-bf__q` basis so wide form stays one row at 1280.
- Heading: group → `在售的 {group_name}`; else drops → `近期降價`; else existing rules.
- Group line under the h1 (hidden otherwise): link `看 {group_name} 的行情 →` to the model page + button `看所有型號` (drops group, keeps brand and other filters; focus moves to h1). `group_name` from the response, fallback to key without `name:`. Update line and heading whenever results arrive.
- Group is not a form control: `apply` carries `view.st.group` unless brand changed, then drops it. Load-more/restore already share `apiURL`; confirm `group` + `drops` are in every page request.

**Model page:** render only `CAP` cards; `看全部 N 件 →` becomes `<a href="/browse?brand=…&group=…&sort=price_asc">` (same order as the shelf); delete the `data-model-more` listener and now-unused `.k-more`. Crumb: 首頁 / 型號目錄 (`/models`) / {brand name}.

**Verification:** count on model link = Browse count for an ASCII, a dotted and a `name:` group; filter changes keep group, brand change drops it, 看所有型號 clears it; Back from a listing restores >40 cards with drops on.
**If this fails:** model page can return to in-place reveal; Home shelf independent.

### Step 5: Trend tile + mobile search

**Confidence:** High | **Depends on:** Steps 1–2
**Files:** `js/model.js`, `js/search.js` (new), `js/app.js` (one import), `kura.css`

**Trend tile** in `tilesHTML`, last, always present, dt `近 30 天開價`:

| state | value | note |
|---|---|---|
| up / down | `漲 6%` / `跌 6%` | `同店同等級，比較 N 件` |
| flat | `沒有明顯變化` | same |
| short_history | `資料不足` (is-na) | `需要滿 30 天的完整記錄` |
| few_listings | `資料不足` (is-na) | `可比較的商品不夠多` |
| no_code | `資料不足` (is-na) | `沒有型號編號，無法確定是同一款` |

`30` from `ov.method.trend_days`. Percent = `pct(Math.abs(t.pct))`. Unknown state → 資料不足. Odd tile count: last tile spans the grid (`.k-mstats > :last-child:nth-child(odd) { grid-column: 1 / -1 }`).

**Mobile search** (`search.js`): plain primary click on `.k-search-icon` → `preventDefault`, then **synchronously in the same click**: on a page with a visible Browse narrow form, focus its `[name=q]` (scroll into view); otherwise toggle `.k-header.is-searching`, `aria-expanded` on the icon, and focus the header input. Synchronous because iOS opens the keyboard only for a focus made inside the tap; rejected: navigate to `/browse` and focus after render. Escape in the header field closes and returns focus to the icon; submitting closes (existing `app.js` submit handler navigates). Icon keeps `href="/browse"`: modified clicks still work. Set `aria-expanded="false"` at load from JS, not in `index.html`.

CSS inside the ≤767px block: `.is-searching` wraps the header; `.k-search` displays on its own full-width row (`order`), height 44px, bottom margin; header input and `.k-bf--narrow` fields `font-size: 16px` (below that iOS zooms the page on focus). At ≥768px the class changes nothing.

**Verification:** Playwright 375 px: tap icon → `document.activeElement` is the field → type `ネヴァーフル`, Enter → `/browse?q=…`; same tap on `/browse` focuses the page's keyword field; Escape; guest + signed-in header; theme pair.
**If this fails:** remove import; icon falls back to link.

### Step 6: Methodology, README

**Do-Projex:** Encouraged
**Confidence:** High | **Depends on:** Steps 1–5
**Files:** `js/pages.js`, `README.md`

`pages.js` (numbers from `ov.method`, never typed):
- `#badges`, after the 價格最美 paragraph: 「近期降價」收錄 Kura 記錄到最近一次調價是降價、而且發生在 {drop_days} 天內的在售商品，最近降的排在前面。Kura 開始記錄之前的降價不在裡面。
- `#history`, new last paragraph: 型號頁的「近 {trend_days} 天開價」比的是店家開的價，不是成交價。Kura 只拿同一家店、同一個等級的商品，比較 {trend_days} 天前在架的與現在在售的中位數，再合成一個百分比，所以多進幾件貴的等級不會變成漲價。兩邊各要有 {trend_min_listings} 件以上可以比較，店家的記錄也要滿 {trend_days} 天，否則顯示「資料不足」；只有名稱、沒有型號編號的也不比較。變化不到 {trend_min_pct}%，或拿掉其中任何一件就不成立時，寫「沒有明顯變化」。首頁只在有明顯漲跌時才顯示。
- `#demo` 大家都在找: 卡片上的行情、在售件數與找到新主人的天數 → 行情、在售件數、近 30 天開價與找到新主人的天數 (day count from method).

`README.md`: short section after *Condition grades stay the shop's* / valuation text: measure, gates, rejected raw median and same-listing comparison, limits. No simulation claims beyond "checked on synthetic data, not on Kura's crawl history".

**Verification:** `/methodology` renders all numbers; no `undefined`/`NaN`.
**If this fails:** text-only revert.

---

## Verification Plan

### Automated Checks
- [ ] `gofmt -l .` empty; `go vet ./...`; `go test ./...`
- [ ] `git status`: no DB, screenshot or synthetic data

### Manual Verification (Playwright, seeded 34-day DB and `--young` DB, `-advisor mock`)
- [ ] `/`, `/models`, `/models?page=2`, `/browse?drops=1`, `/browse?brand=…&group=…`, `/model/LOUIS%20VUITTON/M41108`, a `name:` model, `/methodology` × light/dark × 1280/375 (header search open too): `scrollWidth ≤ innerWidth`, no console/CSP error
- [ ] Keyboard: visible focus on tiles, pager, switches, 看所有型號; targets ≥24px; text contrast AA
- [ ] Young DB: trend tile 資料不足 with record note (coded models); no Home trend line; days hidden in directory
- [ ] DB with no price cuts: Home 近期降價 absent, `/browse?drops=1` shows 沒有符合條件的包。

### Acceptance Criteria Validation
| Criterion | How to Verify | Expected |
|---|---|---|
| Directory | API tests + UI walk | totals, order, pages agree |
| Drops shelf | compare Home first 5 ids and N with Browse | identical |
| Group count | model link N vs Browse count | equal |
| Trend honesty | Step 1 table; Home/model/API for M41108 | same percent everywhere |
| Mobile search | activeElement right after tap | input focused, no navigation |

---

## Rollback Plan
1. Discard the worktree branch before merge; or revert its squash commit. No schema or stored-data change.

---

## Notes

### Risks
- `pages.js` / `kura.css` / `server.go` merge conflicts with parallel slices → additive local hunks; keep both sides.
- Seed data can only show up/few/no-code states → flat and down verified by unit tests, tile text by a stubbed response in Playwright.
- Pair eligibility excludes shops never completely swept, so trends come mostly from BRAND OFF → stated by the note, not hidden.

### Split Decision
No split — single scope, within size budget.

### Open Questions
None.
