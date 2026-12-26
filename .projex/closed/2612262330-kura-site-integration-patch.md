# Patch: Kura site integration

> **Status:** Complete
> **Author:** Claude
> **Directive:** Make the four merged slices agree: copy against code, the trend in the advisor, Mock comparison / brands / untracked answers, a limiter on `POST /api/watch`, notification promises, and a walk of the whole site.
> **Source Plan:** Direct
> **Parent:** Orchestrator
> **Result:** Success
> **Related Projex:** 2612262133-kura-advisor-completion-plan.md | 2612262130-kura-member-layer-plan.md | 2610130449-kura-mock-def.md
> **Commits:** `8bc821e` feat(web) | `76a9d26` feat(advisor) | `2129efc` fix(web)

---

## Summary

The slices were merged separately; this patch removes what contradicted between them. The advisor states the same 30-day trend as the model page, the rule-based Mock compares listings it has shown, `POST /api/watch` has its own rate limit and is about 6x cheaper on 15,000 listings, and six layout defects found on the walk are fixed.

---

## Changes

### Watch queries

**File:** `internal/web/limit.go`, `internal/web/server.go`, `internal/web/watch.go`, `cmd/kura/main.go`
**Change Type:** Modified
**What Changed:** `ChatLimiter` is now `ClientLimiter`, used by chat and watch with separate buckets. `-watch-rate` (default 60 a minute per client, half at once, 0 = none). Past it: 429, `rate_limited`, `Retry-After`.
**Why:** The endpoint is public and does real work per request.

**File:** `internal/radar/radar.go`, `internal/radar/watch.go`
**Change Type:** Modified
**What Changed:** `value` reads each listing's price and state through a `standing` function, so a past valuation no longer clones the model's listings. `ModelSince.ImageURL` gives a tracked model a photo.
**Why:** The model lookup was already indexed; the cost was cloning. Worst case (100 tracked, 15,000 listings, 2,000 in one model): 4.48 s and 9.5 GB allocated before, about 0.75 s and 0.55 GB after.

**File:** `internal/radar/watch_bench_test.go`
**Change Type:** Created
**What Changed:** `BenchmarkListingSince`, that worst case.

### Advisor

**File:** `internal/advisor/tools.go`, `internal/advisor/prompt.go`
**Change Type:** Modified
**What Changed:** `model_price_stats` returns `asking_price_trend` from `radar.ModelStats.Trend`; `change_pct` only when up or down. One prompt bullet.

**File:** `internal/advisor/mock.go`, `internal/advisor/mock_parse.go`
**Change Type:** Modified
**What Changed:** Trend sentence; questions about rising or falling prices; 「有哪些品牌」; 錢包 and other things or brands Kura has no data on.

**File:** `internal/advisor/mock_compare.go`
**Change Type:** Created
**What Changed:** Compares listings already shown (or pasted ids) on price, distance from 行情, grade, accessories and shop notes. Grades of different shops are not ranked, an anomalous price is a warning, and two listings that print the same percentage are called level.

### Copy

**File:** `internal/web/static/js/info.js`, `model.js`, `detail.js`, `watch.js`, `README.md`
**Change Type:** Modified
**What Changed:** Model page: a name-only model promises 新上架 only, since the feed never reports 低於行情 for it. Detail page: 降價 or 售出, as 站內通知. FAQ names the four kinds and what the advisor answers from. Privacy covers IP use for watch queries. A watch query that failed is retried when the tab is shown again. README documents the flag and the 429.
**Why:** Every sentence on privacy, FAQ, terms, methodology, about and pipeline was read against the code. Methodology, terms, about and pipeline needed no edit.

### Layout

**File:** `internal/web/static/kura.css`, `dist.js`, `detail.js`, `browse.js`
**Change Type:** Modified
**What Changed:**
- 768 px: the hero's 鑑定卡 covered the first 大家都在找 price; it is shorter and hangs higher.
- 375 px: chart grade names broke one or two characters to a line; the axis shows the shop's short codes. 此件 in the last column was cut off.
- 售價變化: a price after a cut was printed on top of the line.
- 375 px: header buttons touched the rule below them.
- Footer: seven links in four columns; on a page shorter than the window it sits at the bottom edge.
- Browse: the keyword placeholder was cut off at 1280.

---

## Verification

| Method | Result | Status |
|---|---|---|
| `gofmt -l`, `go vet ./...`, `go test -race ./...`, `node --check` on every module | clean | Pass |
| `FuzzMockChat`, 21 s | 45,003 runs, no failure | Pass |
| Scripted walk, 996 page loads: 34-day and 3-day data at 1280/768/375, light/dark, as guest, guest with tracked items and persona; empty data as guest | no horizontal overflow, contrast under 4.5, duplicate id, `href="#"`, unknown internal route or console error | Pass |
| Controls on 11 pages, each kind clicked once as a persona | every one changes something; the current gallery thumbnail is a no-op by nature | Pass |
| Keyboard and state flow: sign-in, account menu, bell, watchlist, join, settings, blocked and corrupt storage | all checks pass | Pass |
| Advisor flow at 1280/375, light/dark, both data sets | all pass; the only console errors are from the request the script aborts on purpose | Pass |
| スピーディ30 trend, model page against Mock | both 漲 12%, 16 件 | Pass |

The walk is a script; screenshots were looked at by eye for a sample (Home, model, listing, watchlist, advisor, browse, models, settings, join, pipeline, methodology, empty states), not for all 996. It leaves out links inside running text from the 24 px target check. `/advisor` was in the walk and the advisor flow, not in the click sweep.

---

## Impact on Related Projex

| Document | Relationship | Update |
|---|---|---|
| 2610130449-kura-mock-def.md | Canvas deviations | Not edited: phone header padding, short axis codes and footer columns differ from the canvas |
| 2610130420-kura-roadmap-nav.md | Roadmap | Not edited |

---

## Notes

Open:
- The Claude and OpenAI backends have not been run with the new trend field: no key.
- Data was synthetic, with one placeholder photo, and web fonts were blocked. Chromium only; no real phone or screen reader.
- At 768 px, rows of five cards leave one empty cell. On a phone the floating 找包顧問 button can cover content until scrolled.
- Pipeline tables scroll sideways at 375.
- 清除全部資料 keeps the 外觀 choice.
- The empty-shop page says new bags arrive soon, also when no refresh is scheduled.
- Whether GitHub Issues, named on the contact page, is open to the public was not checked.
- Mock comparison needs listings already shown or pasted ids; two models or brands by name are not compared.
