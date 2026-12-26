# Audit: Kura Content Pages, 資料管線, Refresh Cadence

> **Audit Date:** 2026-12-26 | **Auditor:** Claude | **Work Period:** 2026-12-26
> **Parent:** 2612262132-kura-content-pipeline-plan.md
> **Subject:** `7802dbf..e670be4` | **Related:** 2612262132-kura-content-pipeline-log.md | 2610130449-kura-mock-def.md § Boundaries

---

## Audit Summary

**Claim:** plan complete: five content pages, `/pipeline` + API, footer read time, optional first-pages refresh.

**Verdict:** Verified, with one false label fixed here and one merge gate open.

**Assessment:** Completeness: High | Correctness: High | Quality: High | Value: High

**Top Issues:**
1. Privacy / FAQ copy describes merged member + advisor behaviour; false on this branch alone (declared by executor)
2. `/pipeline` said 「完整」 of rounds that were partial (fixed)
3. Refresh and full crawl never run against live shops (rule of this work: shops not contacted)

---

## Claims vs Evidence

| Claim | Evidence | Status |
|---|---|---|
| Tests, vet, gofmt clean | `go test -race -count=1 -p 2 ./...` re-run after the fix: all ok | ✓ |
| Tests are meaningful | 4 mutations, each fails a test: refresh allowed to be complete; refresh wins tie; overview error unmasked; `LastRead` accepts failed runs | ✓ |
| No stored error leaks | Run errors with a marked URL inserted: 0 hits in `/api/pipeline` and `/api/overview` | ✓ |
| Hostile rows | HTML in brand and source key renders as text; no dialog; 0 page overflow at 375 | ✓ |
| 7 routes × 1280/375 × light/dark | h1, title, `aria-current` right; 0 px page overflow; no console / page error; lowest contrast 4.93:1 | ✓ |
| Keyboard | Tables and `<details>` reached by Tab, 2px ring; opened table focusable; h1 focused after in-app navigation | ✓ |
| Failure states | `/api/pipeline` or `/api/overview` at 500 → 「暫時無法載入資料，請稍後再試。」; empty DB → no tables, no footer read time | ✓ |
| Schedule guards | `-refresh-every` without, or not shorter than, `-crawl-every` refuses to start | ✓ |
| Cadence sentence | Real server, `24h` / `90m` / `-max-pages 1` → 24 小時, 90 分鐘, 1 頁 (executor had only a mocked response) | ✓ |
| `railway.toml` unchanged | empty diff | ✓ |

## Copy truth check

Checked against source:
- Reach per shop: `Sweep` in the three adapters. True while `-max-pages` is 0 (it is, in `railway.toml`).
- User agent, robots.txt, one request per host at a time, gap: `Fetcher`.
- Gate sends at most 3 earlier messages: `gateRecent`. Provider gets recent turns only: `maxTurns`.
- No message text or IP in logs except `chat ban`: every `Log.` call in `internal/web`, `internal/advisor`; judge error decoding drops echoed input.
- No cookie: none set or read. Image hosts see Kura's origin: `Referrer-Policy: strict-origin-when-cross-origin`.
- Thresholds: from `ov.method`.
- Not true on this branch: storage and `POST /api/watch` sentences → Findings, Significant.

---

## Source Hygiene

**Scope:** Diff only (`7802dbf..e670be4`)
**Rules 1–5:** none found. **Rule 6 gaps / vacuity:** none; `Schedule`, `RefreshAll`, `LastRead`, `MarkGone` name rejected alternatives.
**Rationale promotion:** README § Keeping it fresh.
**Commit composition:** 7/7 source commits carry `Projex:`.
**Trailer survival on base:** 2/30 recent commits. Low, predates this work; informational.

---

## Findings

### Critical (Must Address)
None.

### Significant (Should Address)
- **Merge gate** — 隱私權政策 「留在你的瀏覽器裡」, FAQ 「需要註冊嗎」: member state is in `sessionStorage` here, the advisor conversation in memory, and `POST /api/watch` absent. `/methodology` 哪些是示範 still says 「這個分頁」, so the two pages disagree until the member slice lands → recheck plan Step 7 table on the merged tree.

### Fixed in this audit
- **「最近完整巡一輪」 / 「每 N 小時完整巡一輪」 were untrue** — the time is the newest error-free full-mode run of any brand. ALLU runs are normally 部分, and one failed brand did not change it: the table said 完整 where the log below said 部分 or 讀取失敗. Now 「最近巡一輪」 and 「每 N 小時把各店的品牌巡一輪」 (`pipeline.js`). Rechecked in the browser. No test: copy only.

### Minor (open notes)
- 「最近巡一輪」 moves as soon as the first brand of a round finishes, not when the round ends.
- `pipelineData`: if a restart left an unfinished run, it shows 進行中 for the few seconds before a new crawl records its first run.
- A brand or shop removed from the flags keeps its last status: 「讀取失敗」 and the shop's name in 「資料來自」 persist.
- At 375 the 狀態 column of both tables needs sideways scroll; same pattern as the price-distribution table.
- `POST /api/crawl` during a refresh answers 409 「a crawl is already running」 (operator-only; disabled on the deploy).
- Footer nav has 7 links in 3 columns, so one sits alone.

### Positive
- Executor stated its own unverified items accurately; none was hidden.

---

## Not verified
Live shops | real web fonts (blocked in the test browser) | public state of the GitHub repo and its Issues page | 進行中 with a real crawl running.

## Final Verdict

**Status:** Accept with Conditions

**Conditions:**
- [ ] Plan Step 7 integration table rechecked on the merged tree

**Closed with the plan, condition still open:** carried in 2612262132-kura-content-pipeline-walkthrough.md § Open.

**Sign-off:** Yes — criteria hold on this branch; the condition can only be met after the merge.
