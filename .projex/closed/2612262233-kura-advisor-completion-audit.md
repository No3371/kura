# Audit: Kura advisor completion

> **Status:** Complete (Accepted)
> **Walkthrough:** 2612262133-kura-advisor-completion-walkthrough.md
> **Audit Date:** 2026-12-26 | **Author:** Claude | **Work Period:** 2026-12-26
> **Parent:** 2612262133-kura-advisor-completion-plan.md
> **Subject:** execution of 2612262133-kura-advisor-completion-plan.md (55ed8bf..5288298) | **Related:** 2612262133-kura-advisor-completion-log.md

## Audit Summary

**Claim:** panel states, budget fallback, stored conversation, `/advisor`, entry buttons and a rule-based advisor good enough for the keyless showcase.

**Verdict:** Verified, after six fixes in the rule-based advisor (commit 6dcb783).

**Assessment:** Completeness: High | Correctness: High after fixes (Medium before) | Quality: High | Value: High

**Top issues (all fixed):**
1. 「不要超過 5 萬」 searched for bags **above** NT$50,000.
2. Lists claimed to be sorted by how far below 行情 they are, while visibly out of that order.
3. Parts of a question were dropped without a word (customs tax beside a brand; a second brand in a price question).

## Claims vs Evidence

| Claim | Evidence | Status |
|---|---|---|
| Tests green | `go test ./... -race -p 2`, `go vet`, `gofmt -l`, `node --check` run after the fixes | ✓ |
| Gate, prompt and their tests unmodified; no dependency added | empty diff against base, `go.mod` / `go.sum` included | ✓ |
| Every failure has its own line and control | browser: 502, connection failure, 429 countdown, 400 too long (text returned to the composer), gate block (no 重試), cut stream, stop, resend | ✓ |
| Budget spent → rule-based answer, disclosed | `-advisor openai -chat-daily 1` against a local endpoint returning 500: turn 2 answered by rule, note and badge shown. After a successful AI turn: Go tests only | ✓ |
| Reload keeps the conversation; a new tab starts empty; 新對話 clears it and keeps the draft | browser | ✓ |
| `/advisor?q=` fills, never sends | browser: 0 chat requests; an HTML payload in `q` stays text; Back closes the panel and focuses the heading | ✓ |
| Entry buttons work | prompts for all 291 listings and 17 models of the seeded database sent to the API: each reached its own listing or model; focus returns to the button | ✓ |
| Figures come from the tools | `checkMock` in `mock_test.go`; replies read against tool output | ✓ |
| 「1280 / 375 × light / dark」 walk (log, plan) | the executor later said it was narrower; this audit covered all four combinations | ✓ now |

## Defects Found and Fixed (6dcb783)

| # | Severity | Defect | Fix | Test |
|---|---|---|---|---|
| 1 | Significant | 「不要超過 / 不超過 / 別超過 N」 read as a minimum; 「不要低於 N」 as a maximum | `maxBefore`, wider `minBefore` | `TestParseMock` |
| 2 | Significant | 「依低於行情的幅度排列」 was false: the order discounts low-confidence estimates (seen: 21% before 27%, 18% before 33%) | wording adds 「估價信心較低的往後排」 | `TestMockConversation` |
| 3 | Significant | 「從日本買 LV 要付關稅嗎」 listed bags and ignored the question | shipping text added to any reply lacking it | `TestMockAnswersTheRest` |
| 4 | Minor | 「LV 和 Chanel 哪個保值」 silently answered LV only | same "one brand at a time" line as searches | `TestMockAnswersTheRest` |
| 5 | Minor | 「成色不限」 as a follow-up: not understood | drops the condition, as 「預算不限」 does the price | `TestParseMock`, `TestMockAnswersTheRest` |
| 6 | Minor | 「5萬多」 read as at most 5 萬 | read as about 5 萬 | `TestParseMock` |

Added `FuzzMockChat`: behind the gate the advisor runs in its own goroutine, where a panic would stop the server. About 119,000 runs, no failure.

## Inspection Notes

- **Security:** message text, listing ids and suggestions are escaped before markup; HTML and markdown in `q` or in a pasted listing link did not become elements. CSP unchanged. Demo turns stay inside the gate and share its strike record. A blocked turn is cancelled before its events are released, so it leaves no memory.
- **Accessibility:** badge, stop, retry and entry buttons are real buttons; focus moves sensibly on stop, close and Back. Not tried with a screen reader.
- **Layout:** no horizontal overflow at 1280 and 375 (both themes), nor on the listing and `/advisor` pages at 1024, 768 and 320.
- **README:** the sentences on enforced gate mode match `railway.toml`.

## Source Hygiene

**Scope:** diff only (base..5288298, plus 6dcb783). No projex reference, line-number pointer, plan structure or changelog comment. Rationale comments name what they reject. **Rationale promoted:** README § advisor, plus code comments.

**Commit composition** (informational): all five commits that change source carry a `Projex:` trailer. Base branch: 2 of its last 30 commits carry one.

## Open Notes (not changed)

- 「第一件跟第二件哪個比較好」 answers the first only; no comparison is offered.
- 「LV 的錢包」 lists bags without saying the word was not used. 「有哪些品牌」 lists deals, not brands.
- 「超過 5 萬的不要」 (negation after the amount) still reads as a minimum. The condition line shows it.
- The budget note says 「這一則」 and appears once per run of demo answers; later ones rely on the badge.
- Several estimates flagged 異常低 can fill 「目前最便宜的」 in a price reply. Each is labelled.
- At 1024 px, 問顧問這件 wraps to its own row beside a long shop name. Tidy, not broken.
- Provider error lines end without 。 (older copy).
- Not verifiable here: a real AI backend, the real gate service, browsers other than Chromium.

## After Merging the Sibling Branches

- Actions row on listing and model pages: buttons, wrapping, focus return.
- `/advisor` in the route table, and `closeRouted` / `openAdvisor` in `render()`.
- `chat` in the `/api/overview` response; `-chat-daily` wiring in `runServe`.
- Privacy copy against the plan's § Data facts; any other page describing 示範模式 or the budget.

## Final Verdict

**Status:** Accept. **Conditions:** none on this branch; run the post-merge checks above.
**Sign-off:** Yes. The plan's criteria hold in the running app, and the confirmed defects are fixed and tested.
