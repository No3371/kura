# Walkthrough: Kura advisor completion

> **Execution Date:** 2026-12-26
> **Completed By:** Claude
> **Source Plan:** 2612262133-kura-advisor-completion-plan.md
> **Parent:** 2612262133-kura-advisor-completion-plan.md
> **Log:** 2612262133-kura-advisor-completion-log.md
> **Audit:** 2612262233-kura-advisor-completion-audit.md
> **Result:** Success (9/9 criteria; no real AI backend or real gate exercised)

---

## Summary

Advisor panel has a designed end for every turn, keeps its conversation across a reload, opens at `/advisor` and from listing and model pages. Without an API key, or once the daily AI budget is spent, a rule-based advisor answers from the same tools and is labelled 示範模式. Audit found six defects in the rule-based advisor, all fixed before close.

---

## Execution

| Step | Actual | Deviation |
|---|---|---|
| 1 Stand-in, errors, sessions | `Switch` inside `Gated`; `session` event; `chatError` codes; `Retryable`; `overview.chat` | One commit with Step 2: `Switch` needs the memo Step 2 adds |
| 2 Rule-based advisor | `mock.go` rewritten, `mock_parse.go` new | Extra intents (推薦, thanks); small wording changes, see log |
| 3–5 Panel | Badge button, 新對話, 停止, 重試, length line; `sessionStorage["kura.adv"]` | One commit; a demo answer scrolls to its question, not its end |
| 6 Entry points | `advisorpage.js`, route, 問顧問這件, 問顧問這個型號 | None |
| 7 README | Also corrected: hosted demo runs the gate with `-judge enforce`, not shadow | Correction not in plan |
| Audit fixes | 「不要超過 N」 direction, sort wording, dropped parts of a question, 「5萬多」, 「成色不限」; `FuzzMockChat` | Not in plan |
| Merge at close | Base (content, market, member slices) merged in; see below | Not in plan |

**Change log:** 27 files outside `.projex/`, +3308 / −244. Created: `internal/advisor/{demo,demo_test,mock_parse,mock_test}.go`, `static/js/advisorpage.js`. None planned was left out.

**Merge:** `README.md`, `main_test.go`, `app.js`, `kura.css` conflicted; both sides kept. Beyond the conflicts:

- `.k-pending a` dropped: base deleted the page that used it.
- README client-route list gains `/models`, `/advisor`, `/watchlist`, `/settings`, `/join`.
- `info.js`: 隱私權政策 says 新對話 also clears the conversation; 服務條款 says the daily total applies to AI replies and 示範模式 answers after it.

---

## Success Criteria

| Criterion | Evidence | Result |
|---|---|---|
| Every end state: copy + control, one-click resend, partial text kept | executor + audit browser runs | Pass |
| No 重試 on gate blocks, refusals, bans, over-length | `Retryable` test; block stream | Pass |
| Budget spent → rule-based, HTTP 200, notice, gate still applies; mock never capped | `chat_test`, `demo_test`; local fake endpoint | Pass |
| Badge opens by click and keyboard | browser | Pass |
| Reload restores ≤ 10 turns; lost server session is said | browser | Pass |
| `/advisor`, `?q=` fills, never sends | browser: 0 chat requests | Pass |
| Listing / model buttons: editable, unsent prompt | browser | Pass |
| Mock table; every NT$ figure from a tool result or the stated conditions | `mock_test.go` | Pass |
| vet + tests; gate and prompt unmodified | below | Pass |

**Re-run on the merged slice:** `gofmt -l` empty; `go vet` clean; `go test ./...` ok; `node --check` ok; `gate.go`, `prompt.go`, `go.mod` unchanged against base. Chromium, 34-day and 3-day DBs × 1280 / 375 × light / dark: 17 paths without overflow or bad text; prefill, answer, badge, reload, 問顧問這件 beside 追蹤, model reply signed in, 新對話, bell after the panel, failure → 重試. No console error apart from the logged warning for the connection failure the test forced. Member slice's keyboard and header scripts still pass. Budget walk not repeated.

**Content slice's open recheck** (localStorage / sessionStorage, `/api/watch`, chat and IP sentences, FAQ, 每日總量): checked against the merged code; settled by the two `info.js` edits above.

---

## Open

- Not verified: a real Claude or OpenAI backend, the real Jev gate, Firefox, Safari, real phone, screen reader.
- Rule-based advisor limits (audit § Open Notes): compares no two listings; 「超過 5 萬的不要」 reads as a minimum; 「有哪些品牌」 lists deals.
- On phones 問顧問這件 wraps to its own row, and the floating 找包顧問 button can overlap it until the page is scrolled.

---

## Key Insights

**Rationale promoted:** README § The advisor agent, § Chat gate.

- The stand-in sits inside the gate: a second gate around it would keep its own strike count, so spending the budget would lift a cooldown.
- A stream without `done` is a broken stream; treating it as finished hid failures.
