# Kura Content Pages, 資料管線, Refresh Cadence

> **Status:** Complete
> **Author:** Claude (planner)
> **Parent:** 2610130420-kura-roadmap-nav.md
> **Source:** Direct request (slice "content" of the whole-site completion)
> **Related Projex:** 2610130449-kura-mock-def.md (boundaries, L1 cadence) | 2610131104-kura-methodology-footer-plan.md (built `/methodology` + pending view) | 2610131134-kura-methodology-footer-audit.md
> **Worktree:** Yes
> **Completed:** 2026-12-26
> **Walkthrough:** 2612262132-kura-content-pipeline-walkthrough.md
> **Log:** 2612262132-kura-content-pipeline-log.md
> **Audit:** 2612262232-kura-content-pipeline-audit.md

---

## Summary

Replace the pending view with five real pages, add `/pipeline` + `GET /api/pipeline`, show last-read time in the footer, add an optional first-pages refresh between full crawls.

**Scope:** `internal/store`, `internal/crawl`, `cmd/kura/main.go`, `internal/web` (new `pipeline.go`, small edits to `server.go`), static `pages.js` + new `info.js` / `pipeline.js`, footer, `kura.css`, README.
**Estimated Changes:** ~18 files (7 new), 1 additive DB column.

---

## Objective

### Problem
- 5 footer links render 「這一頁的內容還在準備中」 (`renderPending`, `pages.js`).
- HANDOFF 4.E pipeline page exists only in `/legacy/`. Data age invisible. `GET /api/overview` `runs[].Error` exposes raw crawl errors.
- Def L1: hourly new listings + price changes, daily full. Crawler has full sweeps only.

### Success Criteria
- [x] `/about /faq /contact /privacy /terms /pipeline` render real content; no 「還在準備中」 on any footer route; `renderPending` gone
- [x] `/pipeline`: two explainer columns, per-shop freshness, crawl log; linked from footer and `/methodology`
- [x] `/api/pipeline` and `/api/overview` never carry a stored crawl error or a DB error string (tests)
- [x] Footer line shows FX rate + date + last successful read; nothing about the last read when there is none
- [x] `-refresh-every` default 0 = off; refresh never counts a miss, never onboards, fetches no product page, never overlaps a full crawl, never makes one skip (tests)
- [x] 1280 + 375 px, light + dark: no page-level horizontal scroll, AA, visible focus, targets ≥ 24px
- [x] `railway.toml` unchanged; `go vet ./... && go test -race ./...` pass

### Out of Scope
- `railway.toml` (suggested line: Notes) | `/legacy/` UI | og.png | header markup | member / advisor / market behaviour
- Rate, robots, pacing or per-shop page caps | prices for non-crawled channels | reviewer intro page

---

## Context

### Current State (verified in source)
- `Crawler.RunAll`: `SweepTarget` for every source × target, then `FetchDetails` per source. `run.Complete` → `SweepMissing`; `Crawler.MaxPages` caps pages. `DetailBudget` is per source **per run**.
- `Server.RunCrawl` / `POST /api/crawl` share `s.crawling` (CAS); losers skip. `runServe`: `-crawl-on-start` goroutine + independent ticker for `-crawl-every`.
- `store.Onboarded` = first `complete=1` finish per pair → `radar.watched`. `store.ScanStarts` = all run starts → `radar.scanOf` → 最新上架. `RecordSeen` resets `missed_sweeps`, reactivates gone rows.
- `app.js`: `#fx` written once from first overview. `routes[]` takes `view(el, ov)`. `go()` always scrolls to top: in-app `/x#frag` links do **not** reach the fragment → link pages, not fragments.
- `listing.Schemes()` is process-wide: also holds schemes of sources with no data.

### Refresh effects (checked)

| Area | Effect | Handling |
|---|---|---|
| Sold by absence | First pages can't tell sold from unread; two hourly misses would mark a bag sold in 2 h | Record `complete=0`, never call `SweepMissing`, **even when the source reports the last page reached** |
| Sold rows on list pages | Explicit shop signal, not absence | Still `MarkGone` |
| Onboarded | A small brand's 1-page "complete" refresh would become its baseline | `complete=0` → no effect |
| ScanStarts / 最新上架 | Refresh = one more scan; its new bags lead, in shop list order | Wanted; no radar change. A bag deeper than the refresh pages is found by the next full crawl and then leads as newer: README notes it |
| `-details` budget | Per run: 24 refreshes would allow 24 × 150 product pages per shop per day | Refresh fetches **no** product pages, no re-checks. New bags wait for the next full crawl's budget; one without a code in its title has no 行情 until then |
| Relist flap | `MarkGone` comment's hazard (sold per product page, still listed) is re-activated by the next refresh and stays active until the next full crawl | Accept; extend that comment. Rejected: refresh refusing to reactivate (a real relist would wait a day) |
| Collision | 1 h and 24 h timers coincide exactly; with two tickers the refresh can win the CAS and the full crawl is skipped for a day | One scheduler goroutine owns both |
| Load | Defaults, 2 pages: BRAND OFF 12 + GALLERY RARE 5 + ALLU 12 ≈ 29 list pages per refresh, same fetchers (≥ 3 s, robots) | README states it |
| DB growth | 17 runs per refresh ≈ 408 rows/day; `ScanStarts` reads all | Acceptable for a demo |

### Key Files

| File | Change |
|---|---|
| `internal/store/schema.sql`, `store.go`, `store_test.go` | `crawl_runs.mode`, queries |
| `internal/crawl/crawler.go`, `crawler_test.go` | `RefreshAll` |
| `internal/crawl/schedule.go`, `schedule_test.go` (new) | serial scheduler |
| `cmd/kura/main.go`, `main_test.go` | flags, wiring |
| `internal/web/pipeline.go`, `pipeline_test.go` (new) | API |
| `internal/web/server.go`, `server_test.go` | route, `RunRefresh`, overview fields |
| `static/js/info.js`, `static/js/pipeline.js` (new) | six views |
| `static/js/{app,pages,util}.js`, `index.html` (footer), `kura.css`, `README.md` | wiring |

### Dependencies
- **Requires:** none for build. **Integration:** 隱私權政策 describes the merged behaviour of member and advisor slices (Step 7 table).
- **Blocks:** none.

### Constraints
- CSP intact; no framework, build step or dependency. No projex references in source; comment style = rationale + rejected alternative.
- No invented identity, company, e-mail, jurisdiction, response time. Only contact: `https://github.com/No3371/kura/issues` (checked: repo public, issues enabled).
- Repo has no LICENSE → say 「原始碼公開在 GitHub」, never 開源授權.
- Thresholds in copy come from `ov.method` / API, never typed.
- Shared-file edits local; new CSS directly after the `.k-method` block, its mobile rules next to `.k-method h1` in the 767px query.

### Assumptions
- Executor's Go ≥ 1.26 (`testing/synctest` is in the standard library).
- Member slice lands with watchlist, read state, demo-member state in `localStorage` and unstored `POST /api/watch`; advisor slice with the conversation in `sessionStorage`. Verify at integration.

### Impact
- **Adjacent:** `/legacy/` reads `ov.runs[].Error` as text (stays working with a fixed string); radar index rebuilds after each refresh (same path as a crawl).
- **Downstream:** existing DBs gain `mode='full'` on open.

---

## Implementation

Order 1 → 7. Steps 1–4 backend, 5–6 frontend, 7 docs + verification.

### Step 1: Store

**Confidence:** High | **Depends on:** None

**Files:** `internal/store/schema.sql`, `internal/store/store.go`, `internal/store/store_test.go`

**Changes:**
- `crawl_runs` += `mode TEXT NOT NULL DEFAULT 'full'` — comment: `full | refresh (first pages only: never complete, never counts a miss)`.
- `migrate()`: same pragma-check + `ALTER TABLE` pattern as `listings.grade` (extract a small `addColumn(table, col, ddl)`; both use it).
- Exported consts `ModeFull = "full"`, `ModeRefresh = "refresh"`; `Run` += `Mode string`.
- `StartRun(ctx, source, target, at)` signature unchanged (called by other packages' tests), writes `ModeFull`; new `StartRefresh` with the same signature writes `ModeRefresh`. Mode is set at start so an interrupted refresh is still known as one.
- `RecentRuns` selects `mode`; share the row scan with:
  - `RunsByMode(ctx, mode string, limit int) ([]Run, error)` — newest id first
  - `LatestRuns(ctx) ([]Run, error)` — newest **finished** run per source + target, any mode
- `ShopStates(ctx) (map[string]ShopState, error)`; `ShopState{LastRead, LastFull time.Time; Active int}`: `MAX(finished_at)` of runs with `error=''` (LastFull: also `mode='full'`), active count from `listings`. A source with either appears.
- `LastRead(ctx) (time.Time, error)`: `finished_at` of the highest id with `error='' AND finished_at IS NOT NULL ORDER BY id DESC LIMIT 1`; zero time when none. Runs are serial so id order is time order; comment why not `MAX()`: `/api/overview` runs per navigation and would scan the whole log.
- Extend `MarkGone` hazard comment with the refresh case (table above).

**Verification:** tests — old-schema DB (create `crawl_runs` without `mode`, one row) opens, row reads `full`; `StartRefresh` + finish: `Onboarded` ignores it, `ScanStarts` includes it; `LatestRuns` / `ShopStates` / `LastRead` with failed-newest, unfinished, and empty DB.
**If this fails:** revert the three files; column is additive, older binaries ignore it.

### Step 2: Crawler refresh + scheduler

**Confidence:** High | **Depends on:** 1
**Verify-Projex:** Encouraged

**Files:** `internal/crawl/crawler.go`, `crawler_test.go`, new `schedule.go`, `schedule_test.go`

**Changes:**
- `Crawler` += `RefreshPages int`.
- `SweepTarget(ctx, src, target)` keeps signature → calls unexported `sweep(ctx, src, target, mode, maxPages)` holding today's body. In refresh mode: `StartRefresh`; `run.Complete = false` whatever the source reports; no `SweepMissing`. Log line += `mode`.
- `RefreshAll(ctx) error`: every source × target with `RefreshPages` (lower of it and `MaxPages` when `MaxPages > 0`); errors logged and continued, `ctx.Err()` returned as in `RunAll`; no `FetchDetails`. Doc comment carries the two rejected alternatives (complete refresh counts misses; product pages per refresh).
- `schedule.go`:

```go
// Schedule runs full crawls and first-pages refreshes one after another.
type Schedule struct {
	Every, RefreshEvery time.Duration // 0 = never; a refresh needs Every
	OnStart             bool          // one full crawl before anything else
	Crawl, Refresh      func(context.Context)
}
func (s Schedule) Run(ctx context.Context) // returns when ctx is done, or at once when nothing is left to run
```
  - `start = now`; `OnStart` → `Crawl`. `Every <= 0` → return.
  - `nextFull = start + Every`; `nextRefresh = now + RefreshEvery`. Loop: earliest wins, **full wins ties**; run it in this goroutine; then `nextFull` advances by `Every` past now (only after a full); `nextRefresh = now + RefreshEvery` after either kind.
  - Comment: rejected two tickers (consequence: collision row above).

**Verification:**
- crawler tests: refresh over a `fakeSource` that returns complete, twice, with a held bag absent → still active, `missed_sweeps` unchanged (a following single full sweep doesn't mark it gone), not onboarded; list sold row → gone; price change recorded; `details` empty; page cap passed = min rule (`fakeSource` records `maxPages`); one failing target doesn't stop others.
- `schedule_test.go` with `testing/synctest`: Every 24h, Refresh 1h, OnStart → full at 0; a full at 24h exactly once and no refresh at the same instant; refresh running when full falls due → full runs right after, not skipped; `RefreshEvery 0` → fulls only; cancel returns.
**If this fails:** revert; `RunAll` path unchanged by construction.

### Step 3: Flags + server wiring

**Confidence:** High | **Depends on:** 2

**Files:** `cmd/kura/main.go`, `cmd/kura/main_test.go`, `internal/web/server.go`

**Changes:**
- serve-only flags: `-refresh-every` (duration, 0 = never) "between full crawls, re-read each brand's first list pages on this interval for new bags and price changes; never counts unseen items toward sold (needs -crawl-every)"; `-refresh-pages` (int, 2) "list pages per brand in a refresh".
- `checkSchedule(c config) error` in `runServe` before serving. When `-refresh-every > 0`: `-crawl-every` must be > 0 (a refresh-only server never finds sold items), refresh must be < crawl interval, pages ≥ 1. Table test. Negative durations read as off.
- `web.Server` += `Refresh func(context.Context) error`; `Cadence Cadence`. New `RunRefresh(ctx)`; `RunCrawl` and `RunRefresh` share an unexported `runExclusive(ctx, name, f)` on `s.crawling`. `POST /api/crawl` unchanged: 409 during a refresh.
- `runServe`: replace the on-start goroutine and ticker with `go crawl.Schedule{…, Crawl: srv.RunCrawl, Refresh: srv.RunRefresh}.Run(ctx)`. `Refresh: d.crawler.RefreshAll` — no FX fetch (source updates daily; the full crawl fetches it).

**Verification:** `main_test.go` table for `checkSchedule`; web test: `RunRefresh` while `crawling` is set does not call `Refresh`. `kura serve -h` lists both flags.
**If this fails:** revert the three files.

### Step 4: `GET /api/pipeline` + overview

**Confidence:** High | **Depends on:** 1, 3

**Files:** new `internal/web/pipeline.go`, `pipeline_test.go`; `internal/web/server.go`, `server_test.go`

**Contract** (`Cadence` type also lives in `pipeline.go`):

```jsonc
{
  "crawling": false,
  "cadence": {"full_s": 86400, "refresh_s": 3600, "refresh_pages": 2}, // 0 = not scheduled
  "gone_after_missed": 2,                       // store.GoneAfterMissedSweeps
  "shops": [{"source":"brandoff","shop":"BRAND OFF","active":123,
             "last_read":"RFC3339|null","last_full":"RFC3339|null",
             "brands":6,"failing":0}],
  "runs": [ /* latest 36 full */ ], "refreshes": [ /* latest 36 refresh */ ]
}
// run: {"started_at","finished_at":"…|null","shop","brand","pages","seen","new","price_changes","gone","status"}
```

- `shops`: only sources in `ShopStates`, sorted by source; name = `SchemeFor(source).Shop`, else the source key. `brands` / `failing` from `LatestRuns` (failing = status `failed`). All arrays `[]`, never null.
- `status`, first match: `running` (unfinished, highest id over both lists, `s.crawling`) → `interrupted` (unfinished, or stored error contains `context.Canceled.Error()`: shutdown mid-sweep, not a shop failure) → `failed` (error non-empty) → `refresh` (mode) → `complete` → `partial`.
- Stored error text never leaves this file. Store failure: log the cause, return 500 with fixed text `暫時無法讀取記錄` (the `api` wrapper writes `err.Error()` to the client).
- `server.go`: one route line; in `overview`: `"updated_at"` = `Store.LastRead` or null; `runs[i].Error`, when non-empty, → `讀取失敗` (keeps `/legacy/` working).

**Verification:** tests — body of both endpoints lacks a seeded secret-looking error (`http status 503 https://shop/x`); each status incl. unfinished with `crawling` true/false; empty DB → `[]`, `updated_at` null; closed store → 500 without driver text.
**If this fails:** remove route + file, revert the overview lines.

### Step 5: `/pipeline` view, footer, status line

**Confidence:** High | **Depends on:** 4

**Files:** new `static/js/pipeline.js`; `app.js`, `util.js`, `pages.js`, `index.html`, `kura.css`, `server_test.go`

**Changes:**
- `util.js` += `ymdhm(iso)` → `2026/12/26 08:12`, Taiwan time, built from existing `YMD` + `HM`.
- `index.html` footer nav: `<a href="/pipeline" class="k-link">資料管線</a>` after 行情怎麼算.
- `app.js`: replace the one-off `overview().then` FX block with `paintStatus(ov)`, called in `render()` right after the overview resolves (refreshes per navigation). Text in existing `#fx`: ` · 匯率 1 JPY = 0.2018 TWD（2026/10/12）` + ` · 資料更新於 2026/12/26 08:12` only when `ov.updated_at`. Absolute time: a relative one goes stale on an open page. Routes: `/pipeline` → title `資料管線 · Kura 蔵`.
- `pages.js` methodology: link after the source paragraph (copy below); header comment: drop the "makes no claim about how fresh the data is" clause, state that reading times live on 資料管線.
- `pipeline.js` `renderPipeline(el, ov)`: `api("/api/pipeline")`; `.k-method.k-pipe` shell with crumb.
- CSS (after `.k-method` block): `.k-pipe` max-width 1080px; `.k-pipe__cols` two equal columns, gap 48px, one column ≤ 767px; table wrapper `.k-pipe__log` reusing `.k-dist__table` rules by grouped selectors (min-width 760px log, 480px shops). Wrapper: `role="region" tabindex="0" aria-label` = table name, focus ring visible; only the wrapper scrolls sideways.

**Copy:**

- h1 資料管線 | lead: 「這一頁說明 Kura 的資料從哪裡來、多久看一次，並附上每次讀取的記錄。」
- Column 1, h2 資料從哪裡來:
  - 「資料來自 {shops[].shop 、} 線上商店公開的頁面。Kura 用自己的名義讀取，不假扮成一般瀏覽器；遵守網站的 robots.txt，同一家店一次只送一個請求，兩次之間留間隔。不接受機器人的店，Kura 不讀。」
  - 「每家店能讀的範圍不同：BRAND OFF 逐頁讀；GALLERY RARE 只讀每個品牌的第一頁；ALLU 由新到舊讀最前面幾頁，而且只收 ALLU 自己賣的（ALLU公式）。」 (render each clause only for a source in `shops`)
  - Cadence: both on → 「每 {full} 完整巡一輪；中間每 {refresh} 再看一次各品牌最前面 {p} 頁（店家能讀的頁數較少時以店家為準），找新上架和調價。」 | full only → 「每 {full} 完整巡一輪。」 | none → 「這個網站目前沒有排定自動讀取，下面是已經做過的記錄。」 Duration: whole hours → 「N 小時」 else 「N 分鐘」.
  - 「商品連續 {gone_after_missed} 次在完整讀完的清單上都找不到，或店家的頁面已移除、標示售出，Kura 才標為「已找到新主人」。只讀前幾頁時，沒看到的商品不會算進去。」
- Column 2, h2 數字怎麼算:
  - 「行情是同型號商品售價的中位數，優先比較同一家店、同一個等級。樣本不夠時不估計，也不猜。」
  - 「日圓售價用 open.er-api.com 的匯率換算成新台幣；使用中的匯率與日期寫在每一頁的頁尾。」 (`ov.fx.Provider === "fallback"` → 「目前還沒有取得匯率，先用預設匯率換算。」 instead)
  - 「信心、異常低價、售出天數與示範內容的完整說明，在<a href="/methodology">行情怎麼算</a>。」
- h2 各店的最近讀取 — table 店家 | 在售 | 最近讀取 | 最近完整巡一輪 | 狀態. Null time 「還沒有」. State: `failing === 0` 「正常」, else 「⚠ {failing} 個品牌最近一次讀取失敗」.
- h2 讀取記錄 — table 開始時間 | 店家 | 品牌 | 頁數 | 包款 | 新發現 | 價格變動 | 標為已售出 | 狀態. Numbers right-aligned. Status: complete 「✓ 完整」 | partial 「部分」 | refresh 「前幾頁」 | failed 「⚠ 讀取失敗」 | running 「進行中」 | interrupted 「中斷」.
  - Note under the table: 「「部分」表示這次沒有讀到清單的最後一頁，沒看到的商品不會因此算作售出。」
  - `refreshes` non-empty: second table in `<details>`, summary 「前幾頁的更新記錄（最近 {n} 筆）」, min-height 32px.
  - Both lists empty: 「還沒有讀取記錄。」
- Methodology link: `<p>每次讀取店家的時間與結果，列在<a href="/pipeline" class="k-link">資料管線</a>。</p>`

**Rationale:** 新發現 not 新上架: a first crawl counts a shop's whole catalogue. Refresh runs apart: 17/hour would push the daily crawl out of the log.
**Verification:** `TestStaticRoutes` += `/pipeline`, `/js/pipeline.js`; browser check in Step 7.
**If this fails:** drop route + link; Steps 1–4 stand alone.

### Step 6: Five content pages

**Confidence:** High | **Depends on:** 5 (link target)

**Files:** new `static/js/info.js`; `app.js`, `pages.js`, `kura.css`, `server_test.go`

**Changes:**
- `info.js` exports `renderAbout, renderFAQ, renderContact, renderPrivacy, renderTerms` (`(el, ov)`), one shared `page(title, lead, sections)` helper → `.k-method` shell, crumb 首頁 / {title}, `k-dsec` sections (`--last` on the last). `shops` = unique `ov.schemes[].shop` joined 、, escaped. External links as in `pages.js`: `target="_blank" rel="noopener noreferrer"` + `k-sr` （另開視窗）.
- `app.js`: five route rows, titles `{h1} · Kura 蔵`. Delete `renderPending`, its comment, its import, `.k-pending`.
- CSS: `.k-method h3` (17px, weight 600, margin 20px 0 6px) for FAQ questions.

**Copy** (final; [x] = value from `ov`):

**關於 Kura** — lead 「Kura（蔵，日文的倉庫）把日本二手精品店正在賣的包整理在一起，幫台灣買家看懂價格與成色。」
- *Kura 做什麼*: 「Kura 讀取 [shops] 的線上商店，記下在售的包、售價與成色等級，再和同型號的商品比較，算出參考行情。你可以搜尋型號、看同型號的價格分布，也可以請找包顧問幫你挑。」
- *Kura 不做什麼*: 「不賣包：每件商品都連到店家的商品頁，購買、付款與寄送都在店家完成。」 | 「不代表店家：等級與說明都是店家的，Kura 只附上中文翻譯。」 | 「不鑑定真偽：真偽與商品狀況以店家的說明為準。」
- *這是一個示範*: 「Kura 是非商業的作品展示。商品、售價與行情來自店家的真實資料；會員、通知與「這週 N 人在找」是示範，哪些是真的、哪些是示範，寫在[行情怎麼算]。原始碼公開在 [GitHub]。」

**常見問題** — lead 「關於價格、成色和顧問，最常想知道的幾件事。」
- *價格與行情*
  - 可以在 Kura 買包嗎？ 「不行。Kura 只整理資料。看到喜歡的包，從商品頁的「到店家商品頁」連結過去，向店家購買。」
  - 價格包含運費和稅嗎？ 「沒有。新台幣價格是店家的日圓售價依頁尾匯率換算，未含國際運費與進口稅費。」
  - 為什麼有些包沒有行情？ 「同型號可以比較的商品不到 [min_comps] 件，或店家沒有標出型號，Kura 就不估計。算法寫在[行情怎麼算]。」
  - 低於行情就值得買嗎？ 「不一定。行情只是估計；皮革、尺寸、配件和瑕疵都會影響價格。低超過 [anomaly]% 的，Kura 會標示「異常低價」，請先看清楚店家的照片與備註。」
- *商品與成色*
  - 成色等級是 Kura 評的嗎？ 「不是。等級由各店家自己評，標準也不同；同樣是 A，在兩家店不一定一樣。」
  - Kura 會鑑定真偽嗎？ 「不會。真偽與商品狀況以店家的說明為準。」
  - 點過去發現已經賣掉或改價了？ 「Kura 隔一段時間才讀一次店家，中間的變動還看不到，請以店家的商品頁為準。最近的讀取時間在頁尾和[資料管線]。」
- *顧問與會員*
  - 顧問是真人嗎？ 「不是，是程式。它先查 Kura 的商品資料再回答；標示「示範模式」時，只依規則搜尋，沒有使用 AI 模型。回答可能有錯，下單前請再看一次商品頁。」
  - 需要註冊嗎？ 「不用。Kura 沒有帳號系統，登入後看到的是示範會員。你追蹤的商品只留在這台裝置的瀏覽器裡。」
  - 降價會通知我嗎？ 「不會寄信或推播。追蹤商品的變動，只有打開 Kura 時會出現在站內通知。」

**聯絡我們** — lead 「Kura 是公開在 GitHub 上的作品，問題和建議都在那裡處理。」
- *回報問題*: 「請到 [GitHub 的 Issues 頁面] 開一則 issue（需要 GitHub 帳號）。適合回報：」 ul 「價格、型號或等級看起來不對：請附上 Kura 的頁面網址」 | 「頁面壞掉或看不清楚」 | 「你是店家，希望調整或移除自己的內容」; then 「issue 是公開的，請不要寫個人資料或訂單內容。」
- *商品與訂單*: 「商品狀況、真偽、購買、寄送與退貨，請直接問店家：Kura 沒有經手交易，也查不到訂單。每件商品的頁面都有店家的連結。」

**隱私權政策** — lead 「Kura 沒有帳號系統，程式不使用 cookie，也沒有流量分析工具。下面是你使用時實際會發生的資料往來。」
- *留在你的瀏覽器裡*: 「外觀設定、示範會員的登入狀態、追蹤清單和通知的已讀狀態，存在這台裝置的瀏覽器裡，清除網站資料就會消失。目前的顧問對話只留在這個分頁，關掉分頁就清掉。」 / 「要顯示追蹤的商品有什麼變動時，瀏覽器會把追蹤的商品與型號代碼送到 Kura 的伺服器查詢。伺服器回覆後不保存這份清單。」
- *和顧問說話時*: 「你的訊息和這段對話最近的內容，會由 Kura 的伺服器送到 AI 模型的服務商（Anthropic 或 OpenAI，依網站當時的設定）產生回答。標示「示範模式」時不會送給模型服務商。」 / 「網站開啟濫用檢查時，這則訊息和同一段對話中你先前最多三則訊息，也會送到 TypeSafe 判斷是否濫用或離題。」 / 「這些請求裡沒有你的 IP 位址。服務商如何保留內容，依它們自己的政策。請不要在對話裡寫姓名、電話、地址或付款資料。」 / 「Kura 的伺服器只把對話放在記憶體裡，用來接續你的問題，重新啟動就清掉。伺服器記錄裡有處理時間、用量和檢查結果，不寫訊息內容。」
- *IP 位址*: 「使用顧問時，Kura 用你的 IP 位址限制詢問頻率，並在多次違規時暫停使用。這些只放在記憶體裡；位址被暫停時，會連同暫停時間寫進伺服器記錄。Kura 的程式不記錄其他瀏覽行為的 IP。網站的主機服務可能另有自己的連線記錄。」
- *你的瀏覽器會直接連到*: ul 「店家的圖片主機：商品照片直接從店家載入，店家會看到你的 IP，以及請求來自 Kura 網站。」 | 「Google Fonts：網頁字型從 Google 載入，Google 會看到你的 IP。」; 「點到店家或 GitHub 之後，適用那個網站自己的政策。」
- *有疑問*: 「請看[聯絡我們]。」

**服務條款** — lead 「Kura 是非商業的示範網站，可以免費使用。使用前，請先知道這幾件事。」
- *資料與行情*: 「商品資料抄自店家的公開頁面，可能過時或有錯；行情與信心是程式算出來的估計，不是報價，也不是購買建議。售價、存貨、成色與真偽，請以店家的商品頁為準。」
- *顧問*: 「顧問的回答由程式產生，可能有錯。請用它找二手精品包；其他用途可能被婉拒。為了讓大家都能用，詢問有頻率、長度與每日總量的限制，多次違規會暫停使用。」
- *店家的內容*: 「商品標題、照片與等級說明屬於各店家或其權利人。Kura 附上店名與連結，用於這個非商業的示範。權利人希望調整或移除時，請從[聯絡我們]告訴我們。」
- *交易*: 「Kura 不販售商品、不收款，也不是你和店家之間交易的一方。」
- *變動*: 「這個網站可能隨時修改、暫停或關閉，示範會員與追蹤清單不保證保留。」

**Rationale:** `info.js` separate from `pages.js`: other slices correct methodology sentences there, prose pages stay out of their merges. `ov.advisor` is not printed: the gate's state isn't in the overview, so conditional wording is the one that is always true.
**Verification:** `TestStaticRoutes` += five routes + `/js/info.js`; `grep -rn '準備中' internal/web/static/js` → only `EMPTY_HTML` and photo captions.
**If this fails:** restore `renderPending` route.

### Step 7: README + whole-slice verification

**Confidence:** High | **Depends on:** 1–6

**Files:** `README.md`

**Changes:**
- Flags table: `-refresh-every` (off), `-refresh-pages` (`2`). API table: `GET /api/pipeline`; overview row += last read time.
- New `### Keeping it fresh` after *Knowing when something sold*: what a refresh reads (≈ 29 list pages at defaults), what it never does and why (table above, condensed), one serial scheduler, example `-crawl-every 24h -refresh-every 1h`. *Newest listings*: a refresh is a scan; the deeper-page note. *Tests* bullet: refresh + scheduler.
- UI routes sentence: `/pipeline` + content pages; stored crawl errors stay in the DB and server log.

**Integration table — recheck each sentence against merged code (integrator, after all slices):**

| Sentence | Check |
|---|---|
| 隱私 留在你的瀏覽器裡 | `grep -rn 'localStorage\|sessionStorage' static/js`: every key named, right storage |
| 隱私 伺服器回覆後不保存 | `POST /api/watch` handler: no store write, no key logging |
| 隱私 和顧問說話時, IP | `gate.go` recent-message count = 3; `s.Log` calls in chat path carry no text; IP only in `chat ban` |
| FAQ 顧問 / 會員 / 通知; 條款 每日總量 | demo-mode label, budget-spent behaviour, sign-in, notification feed |

---

## Verification Plan

### Automated Checks
- [x] `gofmt -l .` empty | `go vet ./...` | `go test -race ./...`
- [x] `git diff --stat <base> -- railway.toml` empty

### Manual Verification
Synthetic DBs in the scratchpad (never committed): `python3 …/dev/seed.py <worktree> <out.db> [--young]`, then `go run ./cmd/kura serve -db <out.db> -addr 127.0.0.1:<port> -advisor mock`. No `-crawl-*` flags against the real shops.
- [x] Playwright over 6 routes × {1280, 375} × {light, dark}: `documentElement.scrollWidth <= innerWidth`; no console / CSP error (blocked external fonts aside); h1, title, footer `aria-current`; screenshots read by eye
- [x] Tab reaches table regions and `<details>` with a visible ring; at 375 the log scrolls inside its wrapper
- [x] `/pipeline` shows every status the seed holds (✓ / 部分 / ⚠) + an empty DB (no table, 「還沒有讀取記錄。」); refresh rows by inserting `mode='refresh'` rows into the scratch DB
- [x] Footer time equals the newest error-free `finished_at` in Taiwan time; absent on an empty DB

### Acceptance Criteria Validation
| Criterion | How | Expected |
|---|---|---|
| No pending page | visit footer links | content on all 7 |
| No error leak | API tests | fixed strings only |
| Refresh safe | crawler + synctest tests | bag stays active, no onboarding, no details, full never skipped |
| Copy true | Step 7 table on merged tree | every row holds |

---

## Rollback Plan
1. Revert the slice's merge commit. Extra `mode` column stays, harmless to the older binary (named-column inserts, default value).
2. Refresh only: remove the flag from the start command; default is off.

---

## Notes

**Split verdict:** No split — one projex scope; 7 steps coupled through the `/api/pipeline` contract and one release of copy.

**Suggested deploy line (owner's decision, not applied):** append `-refresh-every 1h -refresh-pages 2` to `railway.toml` `startCommand`. Until then `/pipeline` truthfully states the 24 h cadence only.

### Risks
- Merge order: privacy text is ahead of the code until member + advisor land → Step 7 table is a merge gate.
- Hourly requests vs shop terms (ALLU 第18条 (12) 必要以上の繰り返し): ≤ 2 pages per brand, paced, default off; owner enables.
- `/api/overview` conflict with other slices: two-line edit, keep local.

### Open Questions
None.
