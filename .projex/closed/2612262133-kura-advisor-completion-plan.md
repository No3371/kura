# Kura advisor completion (顧問)

> **Status:** Complete
> **Author:** Claude (planner, subagent)
> **Parent:** 2610130420-kura-roadmap-nav.md
> **Source:** Orchestrator slice "advisor"; user request "Complete the whole site."
> **Related Projex:** 2610130449-kura-mock-def.md (Boundaries; Canvas gaps "Advisor: error state, spend-cap-reached state"; L3 advisor modes / badge copy) | 2610130815-kura-advisor-panel-plan.md (built the panel) | 2610130846-kura-advisor-panel-audit.md
> **Log:** 2612262133-kura-advisor-completion-log.md
> **Worktree:** Yes
> **Completed:** 2026-12-26
> **Walkthrough:** 2612262133-kura-advisor-completion-walkthrough.md
> **Audit:** 2612262233-kura-advisor-completion-audit.md

---

## Summary

Finish the advisor's states and connect it to the site: designed failure / limit / stop states, budget-spent fallback to the rule-based advisor (labelled), conversation that survives reload, 新對話, `/advisor` URL, 問顧問 entry points on listing + model pages, and a rule-based Mock good enough to be the keyless showcase.

**Scope:** `internal/advisor/*`, chat path of `internal/web`, `advisor.js`, `.k-adv` markup/CSS, two buttons, one route.
**Estimated Changes:** 5 new files, ~19 edited (7 steps).

---

## Objective

### Problem (verified against running code, `-advisor mock`, synthetic DB)

| # | Now | Where |
|---|---|---|
| P1 | All failures = one text line, no retry, question lost from composer. HTTP 503 text dropped (only 429/400/403 read) | `advisor.js` `events()` |
| P2 | Stream that ends without `done` is shown as a finished answer | `advisor.js` `events()` / `ask()` |
| P3 | 429 text claims 「目前詢問的人較多」; the limit is per client. No wait time sent | `server.go` `chat`, `limit.go` |
| P4 | Budget spent → 503 refusal. With `-advisor mock` the budget still counts, so the free advisor also refuses after 300 turns | `server.go`, `cmd/kura/main.go` `serve` |
| P5 | Badge tooltip says 以範例資料回答 (false: real listings, rule search); `title`-only, unreadable by touch / keyboard | `index.html` |
| P6 | No stop; reload drops conversation; no reset; no URL; no entry points | — |
| P7 | Mock parse bugs: 「肩背包」 → 後背包 (map iteration, 「背包」 substring); 「80,000」 → no budget; 「5萬到8萬」 → only max | `mock.go` |
| P8 | Mock: 「第二個呢」, 行情, ids, off-topic all return the same whole-shop list; copy names `ANTHROPIC_API_KEY` to shoppers | `mock.go` |

### Success Criteria

- [x] Each state in Step 5's table renders its stated copy + control; failed question can be resent with one click; partial answer stays visible
- [x] Gate blocks, refusals, bans, over-length never offer 重試 (a resend would add a strike)
- [x] Budget spent + a real backend: turn answered by Mock, HTTP 200, visible notice; gate, strikes, cooldown, rate limit, ban still apply. Mock as primary backend: never budget-limited
- [x] Badge explanation opens by click / tap / keyboard and states what the mode does
- [x] Reload in the same tab restores ≤10 turns; when the server no longer has the session, the next answer says so
- [x] `/advisor` opens full page on direct load and in-app; `/advisor?q=…` fills the composer, never sends
- [x] Listing / model page buttons open the panel with an editable, unsent prompt
- [x] Step 2's Mock table passes as Go tests; every price / count in a Mock reply comes from a tool result
- [x] `go vet ./... && go test ./... -race` green; gate, prompt and `TestGateWordingPinned` tests unmodified

### Out of Scope

- Fallback to Mock on provider errors (budget only); token-based spend cap; `KURA_JUDGE` defaults; prompt / gate wording
- Real Claude / OpenAI run (no key here) — stays open on the roadmap
- Site-wide spend display, server-side conversation storage, sharing a conversation

---

## Context

### Current State

`POST /api/chat`: ban → rate limit → decode / rune cap → `Budget.Take()` → SSE from `s.Advisor` = `Gated{Inner: Claude|OpenAI|Mock}`. Gate runs inner turn speculatively and **holds its first event** until Jev's verdict; a backend must not emit anything before its first real work, or the speculative start is lost. Claude / OpenAI keep history per session id in `sessionStore` (500 LRU, last 10 turns), roll back failed or cancelled turns. Mock keeps nothing. Client: one `crypto.randomUUID()` per page load, everything in memory.

### Key Files

| File | Change |
|---|---|
| `internal/advisor/demo.go` (new) | `Switch`, demo ctx flag, `HasDemo`, `Remembers` |
| `internal/advisor/mock.go` | conversation flow + replies; `mock_parse.go` (new) = message → query |
| `internal/advisor/agent.go`, `openai.go`, `sessions.go`, `errors.go` | `Event` fields, retryable errors, short session-lock wait, `Remembers` |
| `internal/web/server.go`, `limit.go` | chat handler, `chatError`, `overview.chat`, `Wait`, `Spent` |
| `cmd/kura/main.go` | wire `Switch`; no budget for Mock |
| `static/index.html`, `kura.css`, `js/advisor.js` | panel markup / states |
| `static/js/advisorpage.js` (new), `js/app.js` | `/advisor` route |
| `static/js/detail.js`, `js/model.js` | one button each |
| `static/legacy/app.js` | budget notice, one branch |
| `README.md` | Mock mode, Chat gate budget sentence, API row, `-chat-daily` row |
| tests | `mock_test.go`, `demo_test.go` (new); `errors_test.go`, `sessions_test.go`, `chat_test.go`, `main_test.go`, `server_test.go` |

### Dependencies

- **Requires:** nothing. Seams with sibling slices (merge order free): `model.js` (market), `detail.js` track button (member), `app.js` routes, `index.html`, `kura.css`, `server.go` — edits below are single local blocks.
- **Blocks:** content slice's privacy copy should use Notes § Data facts.

### Constraints

- CSP unchanged: no inline script / handler. No dependency, no build step. Comments: rationale + rejected alternative, no projex references.
- Def: advisor numbers = same tools as the UI; shop grade label shown as-is, Kura rank never printed; 資料不足 while `sold_stats: insufficient_history`.
- Keep `[data-adv-open]` on the dock (Home's hero clicks it) and `overview.advisor` (legacy + `TestOverviewReportsInnerAdvisorMode`).
- Mock text must fit the panel's markdown subset: paragraphs, `- ` lists, `**bold**`, `[[id]]`. No links, no tables.

### Assumptions (verify early)

- `Gated` derives `innerCtx` from the request ctx, so ctx values reach the inner advisor (true at `gate.go` `Chat`).
- Aborting the browser `fetch` cancels `r.Context()` → Claude / OpenAI roll back. Mock must do the same check itself.
- `spaFallback` already serves `index.html` for `/advisor` (no such embedded file / dir).

### Impact Analysis

- **Adjacent:** Home hero button → dock click; `data-track` listener in the panel; `STEP` labels; notification panel unaffected (modal makes it inert).
- **Downstream:** API consumers get new event types `session`, `suggest`; new optional JSON error fields. Unknown event types are ignored by both existing clients.

---

## Implementation

### Contracts (used by all steps)

**HTTP refusal** (before stream): `{"error": "<zh-TW>", "code": "<code>", "retry_after": <secs, omitted if 0>}` + `Retry-After` header when `retry_after` set.

| Status | code | error text |
|---|---|---|
| 429 | `rate_limited` | 訊息送得太快了，請稍等一下再試 |
| 403 | `banned` | `BannedText` (unchanged) |
| 400 | `too_long` | unchanged |
| 400 | `bad_request` | unchanged (English, operator-facing) |
| 503 | `budget` | unchanged; only when the advisor has no demo stand-in |

**SSE events** — additions to `advisor.Event`:

- `{"type":"session","demo":"rules"|"budget"|absent,"fresh":true|absent}` — first event of every stream, written by the web handler, not through the gate. `demo` = who answers: `rules` no AI backend configured, `budget` today's budget spent. `fresh` = answering advisor holds no earlier turn of this session.
- `{"type":"suggest","prompts":["…"]}` — 2–3 follow-ups; Mock only.
- `{"type":"error","text":"…","retry":true|absent}` — `retry` only when resending the same text can succeed.
- `done` always last (unchanged). **No `done` = broken stream.**

**`GET /api/overview`** gains `"chat": {"max_runes": 1000, "demo": "rules"|"budget"|""}`; `advisor` stays.

**`sessionStorage["kura.adv"]`** = `{v:1, session, turns:[{q, md, steps:[{tool, summary}], listings:[…], state, note, demo, fresh, retry}]}`; `state`: `running | ok | partial | failed | stopped`.

---

### Step 1: Demo stand-in, retryable errors, session helpers (Go)

**Objective:** budget-spent turns answered by Mock behind the same gate.
**Confidence:** High
**Depends on:** None
**Verify-Projex:** Encouraged

**Files:** `internal/advisor/{demo,agent,openai,sessions,errors}.go`, `internal/web/{server,limit}.go`, `cmd/kura/main.go`, `static/legacy/app.js`

**Changes:**

1. `demo.go`:
   ```go
   type Switch struct { Primary Advisor; Demo *Mock } // sits INSIDE Gated
   func WithDemo(ctx context.Context) context.Context // this turn → Demo
   func HasDemo(a Advisor) bool                       // walks Unwrap() for a *Switch
   func Remembers(a Advisor, session string, demo bool) bool
   ```
   `Switch.Chat`: demo ctx → `Demo.Chat`; else `Primary.Chat` with `emit` wrapped to collect text, and after a nil error `Demo.Remember(session, ids)` with the `[[id]]`s cited in order, so 「第二個」 still works on the turn the budget runs out. `Mode()` / `Unwrap()` → `Primary` (keeps `BaseMode` right).
   Comment must name the rejected alternatives: a second `Gated` around the Mock (own strike record → switching backends would lift a cooldown); a Mock outside the gate (abusive turns stop counting toward bans).
2. `Remembers`: walk `Unwrap()`; at a `*Switch` with `demo` → its Mock; leaf implementing `remembers(session) bool` → ask it; other leaf → `true` (never claim a loss it cannot know). `Claude`, `OpenAI`, `Mock` implement via `sessionStore.has(id)`: looks up without creating; `TryLock` fails → `true` (turn in flight); else `len(turns) > 0`.
3. `sessions.go`: `func (s *conversation[M]) lock(ctx context.Context) bool` — `TryLock`, retry every 50 ms up to 2 s or ctx end. Replaces bare `TryLock` in Claude / OpenAI; used by Mock. Why: 停止 then an immediate new question arrives while the cancelled turn is still rolling back.
4. `errors.go`: `shopperError` gains `retry bool`; `retryErr(msg, cause)` constructor; `Retryable(err) bool`: shopperError → its flag; any other error → true. Use `retryErr` for: session busy, 401/403, 429, 529, OpenAI `rate_limit_exceeded` and the matching `describeOpenAIError` cases. Leave `shopperErr` (no retry): refusals, truncated, too many rounds, all of `gate.go` (file unchanged).
5. `limit.go`: `ChatLimiter.Wait(client) time.Duration` — time until one token, reading only. `TurnBudget.Spent() bool` — peek with the same Taipei day rollover. Factor the shared clock read.
6. `server.go` `chat`: order unchanged. `chatError(w, code, id, msg, wait)` per contract. Budget:
   ```go
   demo := s.Budget != nil && !s.Budget.Take()
   if demo && !advisor.HasDemo(s.Advisor) { /* existing 503 */ }
   ```
   After SSE headers, emit the `session` event at once (panel gets a byte before the gate's verdict), then `ctx = advisor.WithDemo(ctx)` when `demo`. Error event sets `Retry: advisor.Retryable(err)`. Log line adds `"demo", demo`. `overview` gains `chat`; helper `chatDemo()`: `BaseMode == "mock"` → `rules`; `Budget.Spent() && HasDemo` → `budget`; else `""`.
7. `main.go` `serve`: after `newAdvisor`, if `BaseMode(adv) != "mock"` and `-chat-daily > 0` → `adv = &advisor.Switch{Primary: adv, Demo: &advisor.Mock{Tools: tools}}`, **then** `gateAdvisor`. `budget` only built in that same case. `-chat-daily` help text: append `; past it the rule-based advisor answers`.
   Small pure function `demoBehind(adv, tools, daily) advisor.Advisor` so it is testable.
8. `legacy/app.js`: `session` event with `demo === "budget"` → insert the budget notice line (Step 5 copy) above the text; otherwise the undisclosed switch would show there.

**Rationale:** `Take` stays last and in the web layer; a turn blocked by the gate has already started speculatively, so it still counts. Turns after the cap cost no advisor tokens; Jev cost stays bounded by the per-IP limit.

**Verification** — `demo_test.go`, `chat_test.go`, `errors_test.go`, `sessions_test.go`, `main_test.go`:
- budget 1 + `Switch{counting, Mock}`: turn 1 primary, turn 2 → 200, first event `session` `demo=budget`, primary calls stay 1; next Taipei day → primary again. Existing `TestChatDailyBudget` (no stand-in → 503) stays as is
- same through `Gated` enforce with block verdict on the demo turn → error event, no Mock text, block hook called; strikes from primary turns + demo turns add up to one cooldown
- `Remember`: primary cites 3 ids → demo turn 「第二個」 calls `get_listing` with the 2nd
- `fresh`: absent session → true; after a committed turn → absent; after a failed turn → true
- `Retryable` table: gate block / ban / refusal false; busy / provider 429 / deadline / plain error true
- lock: second turn after a cancelled one succeeds; still-running turn → busy error after the wait (use a short test wait)
- `TestChatRateLimit`: update only the expected text; add `code`, `retry_after` in 1..10, `Retry-After`
- mock primary: 5 turns with `-chat-daily 1` all answered

**If this fails:** revert step; Steps 2–7 do not depend on `Switch` except the `budget` notice.

---

### Step 2: Rule-based advisor

**Objective:** keyless demo answers the questions the site invites, from tools only.
**Confidence:** Medium (breadth of zh-TW phrasing)
**Depends on:** Step 1 (`Event.Prompts`, `lock`, `has`)
**Verify-Projex:** Encouraged

**Files:** `internal/advisor/mock.go`, `mock_parse.go` (new), `mock_test.go` (new)

**Parsing** (`parseMock(msg) mockQuery`, pure; ordered slices, never map iteration; longest alias first, each match consumed so 「肩背包」 cannot also hit 「背包」; full-width digits / latin folded; latin aliases need word boundaries):

- **Brand:** `listing.Brands` names + zh + katakana, plus table in `mock_parse.go`: LV, 路易・威登, 香奈爾, 愛瑪仕, BV, 葆蝶家, YSL, 聖羅蘭, Miumiu, Hermès, and Simplified forms (爱马仕, 迪奥, 普拉达, 圣罗兰, 罗意威).
- **Model:** existing `zhModels` as a slice with brand attached (柏金 → HERMES + バーキン); add at least 花園派對/Garden Party → ガーデンパーティ, Trio → トリオ, Hammock → ハンモック, Saint Louis → サンルイ, Pochette Métis → ポシェット・メティス, 2.55/CF 口蓋包 → マトラッセ. Any katakana run ≥3 in the message is a keyword as typed.
- **Model code:** token of latin/digits/`.`/`-`, ≥5 chars, ≥4 digits. All-digit tokens count as a code only if a silent `Radar.Search{ModelCode}` finds one and no money word touches it; else money.
- **Category:** all `listing.Categories` ZH labels + aliases (托特, 肩背, 後背/雙肩, 手提, 斜背/側背, 兩用/2way, 手拿/晚宴, 腰包/胸包, 公事, 旅行, 波士頓, 籃子, 化妝).
- **Money:** `80,000` | `8萬` `八萬` `八萬五` `十萬` | `8w` `80k` `3千`. `A–B萬` / `A萬到B萬` → min+max; `以上/起` → min; `左右/上下/大約` → ±20 %; else → max. 日圓/日幣/円/JPY → `FX.TWD`, reply says it converted. Ignored: cm / 公分 / 吋, A4, ids, codes, years, values < 3,000.
- **Condition** (minimum): 全新 → N; 未使用 → S; 近新 / 狀況好 / 成色好 → A; 有使用感也可以 → none. Shown in words only: 全新 | 未使用以上 | 輕微使用感以上.
- **Sort / deals:** 低於行情 / 划算 / 撿便宜 → `only_deals`; 最便宜 → `price_asc`; 最貴 → `price_desc`; 最新 / 剛上架 → `newest`; else `deal`.
- **Listing id:** `source:id` where source is a registered scheme's `Source`, or a pasted `/listing/<id>` URL (percent-decoded).

**Session memo** (one per session via `sessionStore[mockMemo]`): last `searchInput`, shown ids in order, focused id. Commit only when `ctx.Err() == nil` at the end; check ctx before each tool call. `Remember(session, ids)` sets shown ids and clears the query.

**Intent, first match wins:**

| Intent | Trigger | Does |
|---|---|---|
| owned bag | 我的包 / 我有一個 + 賣 / 寄賣 / 估價 / 維修 | fixed text |
| listing | id in message, no 類似 / 同款 / 更便宜 | `get_listing`, then `model_price_stats` when it has a group |
| similar | id or focus + 類似 / 相似 / 同款 | `search_listings` same brand + model code (else model name), excluding that id; none → same brand + category, price ±30 % |
| follow-up | memo exists + 第N(個/件/款/隻) / 最後一個 / 這件 / 那件 | that shown item → listing reply. N out of range → says how many were shown |
| adjust | memo exists + 便宜一點 / 更便宜 / 太貴 → max = lowest shown − 1 (or focus price − 1); 貴一點 / 預算可以再高 → min = highest shown + 1, no max; 成色更好 → next minimum (none→A→S→N); 還有嗎 / 其他 / 再看 → same query, shown ids excluded | `search_listings` |
| authenticity | 真的嗎 / 真偽 / 正品 / 假貨 | fixed text |
| logistics | 運費 / 關稅 / 稅 / 付款 / 怎麼買 / 寄到 | fixed text + current FX line |
| price | 行情 / 多少錢 / 價位 / 合理 / 保值 + model, code or focus | `search_listings` (limit 10) → most frequent group → `model_price_stats` |
| market | same words + brand only, or nothing | `market_overview`: active count, ≤5 models (在售 n 件, 中位數) |
| find | any brand / category / model / money / condition / deals | `search_listings` |
| hello | 你好 / 嗨 / 謝謝 / 你會什麼 | what it can do |
| unclear | nothing recognised | says what it recognises; **no search** (today: lists the whole shop) |

Merge rule: a find message with no brand and no model, or starting 那 / 換 / 改 / 如果, keeps the memo's other filters; naming a new brand drops the old model. The reply's condition line then ends 「（沿用上一輪的條件）」.

**Zero results:** relax one filter at a time, real tool call each, max 3: condition → category → price cap (`price_asc`). First hit is shown under 「照「…」找不到在售商品。拿掉{成色|包型|預算}條件後有這幾件：」. Still none: 「目前沒有符合的在售商品。」 + suggestions.

**Replies:**
- `tool_call` / `tool_result` / `listings` before `text`; ≤4 listings (the panel's figure cap).
- List: condition line 「條件：LOUIS VUITTON、托特包、NT$80,000 以內。共 N 件，依低於行情的幅度排列，先看這 4 件：」 (N from the tool; wording follows sort), then `- [[id]] {shop} {grade label}，NT$…，比行情 NT$… 低 X%（低信心）`. Anomaly: 「價格異常低，請先確認狀況」 instead of the %. No fair: 「樣本不足，暫不估行情」.
- Listing: price + jpy; shop grade + shop's definition; valuation sentence (行情, ±%, 樣本 n, 信心) or anomaly warning; last price cut; accessories, shop notes (「店家備註：…」); days listed; sold → 「已找到新主人」 + similar suggestion; ≤2 cheaper active same-model `[[id]]`.
- Price: 在售 n 件, overall median, one bullet per shop grade (≤4, most listings first: median, range, count), sold count + median days only when the tool returned them else 「已售出件數與天數：資料不足」, 3 cheapest `[[id]]`. 0 active → 「目前沒有在售」.
- Money replies end with the existing FX / 未含國際運費與進口稅費 line.
- 用途 words it cannot judge (A4, 通勤, 顏色, 尺寸) → one line 「用途、顏色和尺寸我不會判斷，請看商品頁的尺寸與照片。」 (naming only those found).
- Remove the `ANTHROPIC_API_KEY` line; disclosure is the panel's job (Step 5).

Fixed copy:
- authenticity: 「Kura 不提供真偽鑑定，真偽與商品狀況以店家說明為準。每件商品頁都附店家的等級與連結，購買前可以直接向店家確認。」
- logistics: 「價格未含國際運費與進口稅費，實際金額要看寄送方式和報關結果，Kura 沒有這些資料。Kura 不販售商品，購買、付款與寄送都在店家的商品頁完成。」
- owned: 「Kura 只協助找包，不替已經擁有的包估價、寄賣或維修。想找新的包，可以告訴我預算和喜歡的牌子。」
- hello: 「你好。告訴我品牌、包型、型號、預算或成色，我會搜尋目前的在售商品，也可以查某個型號的行情，或看某一件的細節。」
- unclear: 「這句話我沒有讀懂。示範模式依規則搜尋，只認得品牌、包型、型號或編號、預算和成色。」

`suggest` after every reply, ≤3, valid in the new memo: after a list 「第一件詳細說明」「有沒有更便宜的」「成色更好的」; listing 「這個型號的行情」「有沒有類似的」; price 「這個型號最便宜的幾件」; otherwise two of the intro prompts. Add triggers as needed so each one parses.

**Verification:** `mock_test.go`
- parse table ≥25 rows incl. P7's three, `八萬五`, `10萬日圓`, `M40156`, `35公分 5萬`, `肩背包`, `後背包`, four intro prompts; run with `-count=20` for determinism
- conversation tests on a seeded store with ≥2 brands / 3 grades (extend `testTools` locally, do not alter it): list → 第二個 → 這個型號的行情 → 更便宜; new brand after model; zero-result relaxation; id not found; sold listing; cancelled ctx leaves no memo
- every `suggest` prompt sent back resolves to an intent other than `unclear`
- every NT$ figure in replies ∈ figures of that turn's tool results (regex over text vs JSON)
- no reply contains `ANTHROPIC`, `rank`, or 「AI」 as a self-description

**If this fails:** cut intents bottom-up (adjust, similar) and keep parsing + list + price; record the cut in the log and drop the matching suggestions.

---

### Step 3: Panel markup and CSS

**Objective:** controls the states need.
**Confidence:** High
**Depends on:** None
**Do-Projex:** Encouraged

**Files:** `static/index.html`, `static/kura.css` (inside the existing `.k-adv` block; ≤767px rules in its media block)

**Changes** in `<dialog class="k-adv">`:
1. Badge `<span … title>` → `<button type="button" class="k-adv__demo" aria-expanded="false" aria-controls="k-adv-demo" hidden>示範模式</button>`; after `.k-adv__head`: `<p id="k-adv-demo" class="k-adv__demonote" hidden></p>`. Min height 24px, keeps dashed pill look.
2. Before the maximise button: `<button type="button" class="k-adv__new" data-adv-new hidden>新對話</button>` (text, not icon; ≥24px high). Must fit 375px with badge wrapped under the title.
3. Row: beside `.k-adv__send`, `<button type="button" class="k-adv__stop" aria-label="停止回覆" title="停止回覆" hidden>` with a square SVG; same 44px circle, outline style.
4. Under the row: `.k-adv__hint` stays; add `<p class="k-adv__len" id="k-adv-len" hidden></p>`, textarea `aria-describedby="k-adv-len"`.
5. CSS: `.k-adv__note` (13px, `--k-ink-2`, left rule `--k-rule-strong`), `.k-adv__fail` (flex wrap: text + `.k-adv__btn`), `.k-adv__len` 12px, over limit `--k-accent-ink`; textarea `field-sizing: content; max-height: 9em` so a prefilled prompt is readable (browsers without it keep 2 rows).

**Verification:** 1280 + 375, light + dark: no horizontal scroll, header on ≤2 lines, focus ring on every new control.

---

### Step 4: Conversation store, reload, 新對話

**Objective:** conversation belongs to the tab, not the page load.
**Confidence:** High
**Depends on:** Step 3

**Files:** `static/js/advisor.js`, comment in `static/js/app.js` (search submit: conversation no longer "lives only in memory"; a reload would still cut a running turn and flash)

**Changes:**
1. Replace `const session` with a store loaded from `kura.adv` (contract above); storage blocked / malformed / other `v` → fresh in-memory state, as `member.js` does. Rewrite the "One session per page load" comment: why the id may now be reused — the panel redraws the turns it belongs to.
2. Bounds: last 10 turns (the server's `maxTurns`; older ones it no longer remembers either); per turn only listings cited in `md`, without `history`; on quota error drop oldest turns until it fits, else stay in memory.
3. Save at send (`running`) and at end. On load `running` → `partial` (has text) or `failed`, note 「重新整理頁面時，這則回覆中斷了。」, `retry: true`.
4. Turn drawing moves into one function used by live end-of-turn and restore. Restore on first open, not at module load (figures fetch model data and photos), refill `known`, no `aria-live` on restored answers, above them once: 「這個分頁先前的對話。價格與在售狀態可能已經改變，以商品頁為準。」 Suggestions are not restored.
5. 新對話: visible once a turn exists. Click → abort running turn, new UUID, clear storage + `known`, restore intro + prompts (cloned from the initial markup), keep an unsent draft, focus as on open. No confirm: ≤10 turns, nothing else is lost.
6. `session` event with `fresh` and an earlier `ok` turn on screen → note above the answer: 「顧問已經沒有前面對話的記錄（伺服器重新啟動或閒置過久），這一則會當成新的問題回答。需要的話，請把預算或型號再說一次。」

**Verification (Playwright):** 2 turns → reload → open: both turns, chips, figures; follow-up 「第二個」 works. Restart server, reload, ask → note shown. 新對話 → intro back, storage cleared, next request has a new `session`. 12 turns → 10 stored. `sessionStorage` disabled → panel still works.

---

### Step 5: Turn states

**Objective:** every way a turn can end has a designed end.
**Confidence:** High
**Depends on:** Steps 1, 3, 4
**Verify-Projex:** Encouraged

**Files:** `static/js/advisor.js`

| State | Detected by | Copy (`.k-adv__fail` / note) | Control |
|---|---|---|---|
| connection failed | `fetch` rejects | 連不上顧問，請檢查網路後再試一次。 | 重試 |
| server error, no `code` | other non-2xx | 顧問暫時無法回覆，請稍後再試。 | 重試 |
| rate limited | 429 | 訊息送得太快了，{n} 秒後可以再送一次。 → 0: 可以再送一次了。 | 重試, disabled until 0; 送出 also locked |
| banned | 403 `banned` | server text + 「網站其他頁面照常可以使用。」 | none; 送出 locked for `retry_after` |
| budget, no stand-in | 503 `budget` | server text | none |
| too long (server) | 400 `too_long` | server text; question put back in the composer | none |
| advisor error | `error` event | event text | 重試 only if `retry` |
| broken stream | read throws, or ends without `done` | with text: 回覆中斷了，上面是已經收到的部分。 / without: as connection failed | 重試 |
| stopped | user abort | 已停止。這一則不會列入顧問的記憶。 | 重新回答 |
| budget demo | `session.demo === "budget"` | note above answer: 今天的 AI 回覆額度已經用完，這一則由示範模式依規則搜尋回答，沒有經過 AI 分析。 | — |
| no-AI demo | `session.demo === "rules"` | note above answer: 示範模式：依規則搜尋，沒有經過 AI 分析。 | — |

Rules:
- Error text comes from the body whenever it has `code` other than `bad_request`; not from a status list (fixes P1).
- Partial text always stays. Retry: failed turn without text is replaced in place; with text it stays and the question is asked again below. Only the newest turn keeps its retry button.
- Demo notes appear on the first turn of a run with that `demo` value, not on each.
- Stop: one `AbortController` per turn; 停止 replaces 送出 while busy. Enter while busy does nothing (must not stop). Move focus send ↔ stop only if the swapped-out button had it. Closing the panel does not stop a turn; 新對話 does.
- Countdown: visible seconds `aria-hidden`; screen readers get one static sentence, since the answer region is live and would announce every tick.
- Length: `[...text.trim()].length` (code points = Go runes) vs `overview.chat.max_runes`. From 80 %: 「還可以輸入 {n} 字」; over: 「超過 {n} 字，請精簡後再送出」 + 送出 disabled, Enter refused, text kept. Overview missing → no counter, server decides.
- Badge: `overview.chat.demo` at load, then each `session` event. Its text:
  - `rules`: 這裡沒有接上 AI。顧問依你寫的品牌、包型、型號、預算和成色，用固定規則搜尋 Kura 目前的在售商品；商品、價格與行情和網站其他頁面是同一份資料。
  - `budget`: 今天的 AI 回覆額度已經用完，台灣時間午夜後恢復。在那之前由示範模式依固定規則搜尋；商品、價格與行情和網站其他頁面是同一份資料，但沒有經過 AI 分析。
- `suggest` → `.k-adv__prompts` with `data-adv-prompt` buttons after the turn; removed on next send (existing behaviour).

**Verification (Playwright, `page.route` for the failures):** each row's copy + control; mid-stream case via a small local server that closes the socket after two events; stop then immediately ask again → answered; Tab / Enter / Space operate badge, stop, retry; block verdict stream (`error` without `retry`) → no button.

---

### Step 6: `/advisor` and entry points

**Objective:** link to the advisor; ask about what is on screen.
**Confidence:** High
**Depends on:** Steps 4, 5

**Files:** `static/js/advisorpage.js` (new), `js/app.js`, `js/advisor.js`, `js/detail.js`, `js/model.js`, `kura.css` (next to `.k-dtrack` only if needed)

**Changes:**
1. `advisor.js` exports `openAdvisor({ full = false, prompt = "" } = {})` and `closeRouted()`; dock uses it. Document-level click on `[data-adv-ask]` → `openAdvisor({ prompt: el.dataset.advAsk })`; closing returns focus to the opener, or the dock if it left the page.
   Prefill: fills the composer, **never sends**. Empty or untouched earlier prefill → replaced; user's own draft → prompt appended on a new line. Comment why not sent / hidden: the shopper sees and edits what the advisor gets, and a crafted link cannot spend turns or earn strikes.
2. Route `[/^\/advisor$/, renderAdvisor, "找包顧問 · Kura 蔵"]`. View behind the panel (`k-empty` vocabulary), for when it is closed: h1 找包顧問; 「跟顧問說預算、用途或喜歡的牌子，他會從 Kura 目前的在售商品裡挑幾件，說明價格和行情差多少、要注意什麼。」; button 開啟顧問 (`data-adv-full`); link 先看看價格最美 → `/browse`.
   `app.js` `render()`, inside the `mine === seq` block after `focusView`: on this route call `openAdvisor({ full: true, prompt: q })`, else `closeRouted()` (Back from `/advisor` must not leave the full page over Home). Not from the view itself: a superseded render would open the panel. After taking `?q=`, `replaceURL("/advisor")` so a reload does not refill it.
3. `detail.js` `actionsHTML`, after the track button: `<button type="button" class="k-dtrack" data-adv-ask="…">問顧問這件</button>`.
   - on sale: `想了解這件 {brand} {name}（商品編號 {id}）：價格合理嗎？有什麼要注意的？`
   - sold: `{brand} {name}（商品編號 {id}）已經售出，有沒有類似的在售商品？`
4. `model.js`, in `.k-mtrack` after its hint span: button 問顧問這個型號: `{brand} {name}（型號 {code}）現在的行情大概多少？哪幾件值得看？`; no code → without the parenthesis (group keys like `name:…` are internal).
   All interpolations through `esc()`.

**Verification:** direct load `/advisor` and `/advisor?q=5萬以內的托特包` (full page, text present, zero `/api/chat` requests); Home → `/advisor` → Back (panel gone, focus on heading); listing + model button → editable prompt → Mock answers with `get_listing` / `model_price_stats` steps; sold listing → similar items; 375px buttons wrap without scroll. Go: `/advisor` added to the SPA-route table in `server_test.go`.

---

### Step 7: Docs

**Objective:** no false sentence left.
**Confidence:** High
**Depends on:** 1–6
**Do-Projex:** Encouraged

**Files:** `README.md`, `internal/web/static/js/pages.js` (check only)

- README: Mock mode bullet (what it understands, session memo, rules not AI); Chat gate: budget → rule-based stand-in behind the same gate, spend cap holds; `-chat-daily` row; `/api/chat` row (events, error codes); route `/advisor`; Tests bullet.
- `/methodology`: 「顧問標示「示範模式」時，回答是依規則搜尋的結果，沒有經過 AI 分析」 stays true → no edit. Grep `顧問` once more after merging siblings.

**Verification:** each README claim points at code that does it.

---

## Verification Plan

### Automated Checks
- [x] `gofmt -l internal cmd` empty; `go vet ./...`; `go test ./... -race`; `go test ./internal/advisor -run Mock -count=20`
- [x] `git diff <base> -- internal/advisor/gate.go internal/advisor/prompt.go internal/advisor/gate_test.go internal/advisor/gated_test.go` empty
- [x] `node --check` on changed JS

### Manual Verification
- [x] Seeded DB + `-advisor mock`: full walk at 1280 / 375 × light / dark; also `--young` (資料不足 in price replies)
- [x] Budget path in a browser: a fake OpenAI Responses endpoint in the scratchpad via `OPENAI_BASE_URL` + dummy key, `-advisor openai -chat-daily 1`; turn 1 streamed, turn 2 notice + badge. Never point it at the environment's `ANTHROPIC_BASE_URL`
- [x] No console errors / CSP reports; contrast of new text ≥4.5:1 in both themes

### Acceptance Criteria Validation

| Criterion | How | Expected |
|---|---|---|
| States | Step 5 Playwright run | every row's copy + control |
| No retry on blocks | `Retryable` test + block stream | no 重試 |
| Budget fallback | `chat_test` + fake endpoint walk | 200, notice, primary calls = cap |
| Badge | keyboard + touch emulation | text visible, `aria-expanded` toggles |
| Reload | Step 4 run | turns restored; fresh note after server restart |
| Entry points | Step 6 run | prompt editable, nothing sent |
| Mock | `mock_test.go` | table green; figures ⊆ tool results |

---

## Rollback Plan

One commit per step on the ephemeral branch; revert from the last. `Switch` can be disabled alone in `main.go` (503 path still present). Full abandon: drop worktree + branch; no schema, data or flag-name change.

---

## Notes

### Data facts for the content slice (privacy copy)
Conversation text stays in the tab's `sessionStorage` until the tab closes or 新對話; the server keeps the last 10 turns in memory, never on disk; messages go to the configured provider (Anthropic or OpenAI) and, when the gate is on, to TypeSafe; client IP is held in memory for limits / bans, and a ban logs it. In 示範模式 without a gate key nothing leaves the server.

### Risks
- **Four slices edit `model.js` / `detail.js` / `index.html`:** each edit here is one line or one block; re-run Step 6 checks after merge.
- **Duplicated tab copies `sessionStorage`** → two tabs share one server session. Accepted: worst case the advisor sees both threads; 新對話 separates them. Web Locks detection rejected: a reload can race its own old page and drop a valid session.
- **Conversation crossing midnight:** AI returns without the demo turns' content. If it has no earlier turn the `fresh` note shows; if it has, those demo turns are simply unknown to it. Accepted.
- **Rule parser misreads:** the condition line shows what was understood, so the shopper can correct it.
- **Kura rank in wording:** filter words are plain descriptions (輕微使用感以上 …), never rank letters; grades in replies are the shop's labels.

### Split decision
`No split — heuristic tripped on steps only (7 > 5; under 500 lines / 50 KB) and steps share advisor.js and the event contract.`

### Open Questions
None.
