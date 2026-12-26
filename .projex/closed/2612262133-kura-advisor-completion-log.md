# Execution Log: Kura advisor completion

> **Status:** Complete
> **Author:** Claude
> **Started:** 20261226 21:31
> **Repo Root:** kura/.projexwt/2612262133-kura-advisor-completion (worktree created by the orchestrator)
> **Plan File:** .projex/2612262133-kura-advisor-completion-plan.md
> **Parent:** 2612262133-kura-advisor-completion-plan.md
> **Base Branch:** claude/sharp-bohr-uhk1on
> **Worktree Path:** kura/.projexwt/2612262133-kura-advisor-completion

## Pre-Check Results
```
PASS  Plan is committed (7802dbf projex: plans to complete the site (member, market, content, advisor))
PASS  Working tree is clean
PRE-CHECK PASSED
```

Worktree and branch were created before this execution started, so the plan's status change is committed here, not on base: the main checkout is off limits while sibling slices run.

## Steps

### [20261226 21:46] - Step 1: Demo stand-in, retryable errors, session helpers

**Action:** `demo.go` (`Switch`, `WithDemo`, `HasDemo`, `Remembers`), `sessionStore.has` and `conversation.lock`, `retryErr`/`Retryable`, `ChatLimiter.Wait`, `TurnBudget.Spent`, the `session` opening event, `chatError` with `code`/`retry_after`, `overview.chat`, `demoBehind` in `main.go`, and the budget notice in `/legacy/`.
**Result:** `go test ./internal/advisor ./internal/web ./cmd/...` passes. New tests cover: budget 1 then stand-in, next Taipei day back to the primary; the gate blocking demo turns, the block hook, one strike count across both backends; `Remember` handing over 「第二個」; `fresh`; `Retryable`; the lock wait; `demoBehind`. `gate.go`, `prompt.go`, `gate_test.go`, `gated_test.go` unmodified.
**Status:** Success

### [20261226 21:46] - Step 2: Rule-based advisor

**Action:** Rewrote `mock.go`, added `mock_parse.go` and `mock_test.go`.
**Result:** 52-row parse table, intent table with and without a memo, conversation, relaxation, listing and suggestion tests pass; `-run 'Mock|Parse|Switch' -count=20` passes. Every test reply is checked: each NT$ figure appears in that turn's re-run tool JSON or tool input, no `ANTHROPIC`/`rank`/「AI」, at most 4 listings, event order, 1 to 3 suggestions. About 50 further phrasings were read by hand on the 34-day synthetic DB; fixes from that: 「不要 LV」 no longer searches LV, both spellings of ポシェットメティス, 「推薦」, "Picotan".
**Status:** Success

### [20261226 21:50] - Steps 3, 4 and 5: Panel markup, conversation store, turn states

**Action:** Badge as a disclosure button, 新對話, 停止, length line and their CSS; `advisor.js` keeps the tab's conversation in `sessionStorage["kura.adv"]`, restores it on first open, and gives every way a turn can end its own line and control.
**Result:** Playwright run (scratch, 1280, mock and `page.route`): badge toggles; reload restores turns, figures and note, and 「第三個」 still resolves on the server; server restart → the "no record" note; 新對話 → intro back, storage cleared, draft kept, new session id; 12 turns → 10 stored; storage blocked or malformed → panel works. Network failure, 502, 429 with countdown, 403, 503, 400 too long, advisor error with and without `retry`, cut stream with and without text, stop: each shows the planned copy and control; no 重試 on a gate block. Length line at 80 % and over. No console errors. 375 and 320 px, light and dark: no horizontal scroll, header on two lines.
**Status:** Success

### [20261226 21:51] - Step 6: `/advisor` and entry points

**Action:** `advisorpage.js` and the route; `openAdvisor`/`closeRouted` called by the router; 問顧問這件 and 問顧問這個型號 buttons; `/advisor` in the SPA-route test.
**Result:** Playwright run (scratch): direct load of `/advisor` and `/advisor?q=…` opens full-page with the text in the composer, URL cleaned, zero `/api/chat` requests, reload does not refill; Back to Home closes the panel and focuses the heading; Esc returns focus to the opening button; a shopper's draft is kept above the prefilled question; listing → `get_listing` step, sold listing → similar items, both model kinds (with and without a code) → price reply. 375 and 320 px: no horizontal scroll.
**Status:** Success

### [20261226 21:52] - Step 7: Docs

**Action:** README: mock mode, panel and `/advisor`, daily budget, `-chat-daily`, `/api/overview`, `/api/chat`, tests; and the gate-mode sentences. `railway.toml` starts the server with `-judge enforce`, so "shadow mode only" and "before the hosted demo switches" were false and now say the gate is enforced on the 48-message numbers.
**Result:** `pages.js` checked: its two sentences about the advisor stay true; not edited.
**Status:** Success

### [20261226 21:57] - Final verification

**Action:** Full checks and the budget walk; two fixes from them.
**Result:** `gofmt -l internal cmd` empty; `go vet ./...` clean; `go test ./... -race` passes; `-run Mock -count=20` passes; `node --check` on all UI scripts; `gate.go`, `prompt.go`, `gate_test.go`, `gated_test.go` unchanged against base. Budget walk with a local fake Responses endpoint and `-advisor openai -chat-daily 2`: AI turns have no badge, the next turn shows the notice and badge, 「第二個呢」 resolves to the listing the AI turn cited, the notice is shown once, `/legacy/` shows it too. Streaming against the same endpoint: Enter while busy neither stops nor sends, stop then an immediate question is answered, a socket closed mid-stream ends as 「回覆中斷了」 with 重試. Young database: 「已售出件數與天數：資料不足」. New text contrast 7.6:1 or better in both themes. No console errors or CSP reports on the walked pages.
**Status:** Success

## Deviations

- **Steps 1 and 2 share one commit.** `Switch` needs `Mock.Remember`, which needs the memo Step 2 introduces; a Step 1 commit alone would not build.
- **`demoBehind` also returns the budget,** so the rule "no cap when the mock is primary" is in the tested function too.
- **Reply wording, small changes:** a relaxed search reads 「拿掉成色條件後共 N 件，依…排列，先看這 4 件：」 rather than 「後有這幾件：」, so the count stays visible; 「不要 X」 gets one line saying exclusion is not supported; limits line names only what was asked.
- **Intents widened:** 「推薦」 lists the best deals; a listing id with 「更便宜」 lists cheaper same-model items; 謝謝 has its own line.

- **Steps 3 to 5 share one commit:** the store, the drawing function and the states are one rewrite of the same part of `advisor.js`.
- **A demo answer scrolls to its question, not to its end.** It arrives in one piece with up to four figures, so following it to the bottom hid the text. AI answers still follow the stream.
- **`fresh` when the kind of advisor just changed** says 「回答的方式換了…」 instead of blaming a restart, which would be a wrong reason.

## Issues Encountered

- **A reload mid-answer was blamed on the network:** the browser fails the stream before `pagehide`, so the turn was stored with the generic line. A `beforeunload` listener for the length of a turn now tells the two apart.
- **「還有嗎」 with few results** claimed to look only at the first 10; it now says so only when there are more.
- Page screenshots timed out twice waiting for web fonts in the sandbox; blocking the font host in the test script fixed the run. Not a site fault.

## Data Gathered

- Not exercised: a real AI backend and the real Jev gate (no keys here). The gate in front of demo turns is covered by `TestGateCoversDemoTurns` with a fake Jev.
- Screen-reader behaviour was checked by markup only (live region, hidden countdown), not with a screen reader; browser runs were Chromium only.

## User Interventions

None. Orchestrator decisions received with the task: correct the README sentence on the hosted demo's gate mode if `railway.toml` contradicts it; `/legacy/` budget disclosure approved.
