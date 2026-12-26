# Audit: Kura Member Layer

> **Status:** Complete (Accepted)
> **Author:** Claude (auditor)
> **Parent:** 2612262130-kura-member-layer-plan.md
> **Related Projex:** 2612262130-kura-member-layer-log.md | 2610130449-kura-mock-def.md (Boundaries)
> **Walkthrough:** 2612262130-kura-member-layer-walkthrough.md
> **Audit Date:** 2026-12-26
> **Subject:** `7802dbf..dc767e6`; fixes in `36e38ce`
> **Method:** diff read in full | `gofmt`, `go vet`, `go test -race ./...` | Chromium, 34-day + 3-day synthetic seeds, 320–1280 px, light + dark | executor's scratch scripts rerun, plus own hostile-input, tablet-width and load scripts | screenshots inspected

---

## Audit Summary

**Verdict:** Verified, after fixes. Every success criterion holds. Seven defects confirmed and fixed; none in Go code or in the event rules.

**Assessment:** Completeness: High | Correctness: High | Quality: High | Value: High

---

## Claims vs Evidence

| Claim | Evidence | Status |
|---|---|---|
| Header live, no `href="#"` | grep; flow script (keyboard-led sign-in, switch, sign-out, focus return) | ✓ |
| Picker: 3 personas, labelled demonstration, no password | screenshots, flow | ✓ |
| Name in no request; shown as text | request capture; markup as name | ✓ |
| Separate lists; guest's unchanged after sign-out | flow | ✓ |
| Events are recorded changes only | 134 events vs `price_points`, `gone_at`, `first_seen`: 0 mismatches; cut then sale written to scratch DB → right notices | ✓ |
| Server stores and logs nothing | `Store.Version` test; server log = startup line only | ✓ |
| Limits and malformed input | curl: malformed, wrong types, `null`, year 9999, broken keys → 400 / 200 as specified; GET 404 | ✓ |
| One bad stored key does not blank the list | over-long key or year > 9999 → whole list failed | ✗ → fixed F2 |
| No horizontal scroll, AA, ≥ 24 px | matrix at 1280 / 375; 320–1024 checked here for overflow only | ✓ |
| Tests green | `-race`, all packages | ✓ |
| Disclosure true | /methodology, /join, /settings, README read against behaviour | ⚠ → fixed F4–F6 |

Executor deviations: all reasonable, all logged.

---

## Findings

### Significant — fixed

- **F1 Header wrapped at 768 px (tablet portrait).** Bell + heart + guest buttons pushed `.k-user` to a second row, left-aligned; the 通知 panel, anchored right, opened at x = −294, mostly off-screen. Search box now shrinks (basis 200 px, `min-width: 0`); long names ellipsize at 8em. Panel and menu on screen at 768, 820, 900, 1024.
- **F2 Damaged storage failed the whole watchlist.** Key > 512 bytes or a date past year 9999 → 400 for the batch → error view and dead bell. `parseProfile` drops the key, clamps the date to now.
- **F3 Undo made read notices unread.** `settleFeed` dropped read marks as soon as an entry was un-tracked, so 復原 brought its notices back unread. Marks are now pruned only past 500.
- **F4 /settings said 已儲存在這台裝置 when storage is blocked.** Now says the browser refused and settings will be lost.
- **F5 /join went stale.** After 登出 it still said 你正在使用, with no way back in; the 「N 筆會一起帶進來」 count did not follow. Now follows the store without clearing a typed name.

### Minor — fixed

- **F6 Copy.** 低於行情 toggle note promised a notice for any model listing under market; only a cut there triggers one → reworded. Persona list line claimed Kura picked everything, untrue once the visitor adds an entry → 「原有的幾筆」. Blocked-storage line now also names a reload.
- **F7 Zero-width name** passed as a name and left the header blank → 請填一個名字。

No JS test harness in the repo and no new dependency allowed → fixes verified by Playwright scripts (scratch, fail before / pass after), not committed tests.

### Open

- **O1** `model.js` 「有新上架或低於行情時通知你」: a name-only model (e.g. バーキン30) is always low confidence, so it never gets 低於行情; nor does a listing that falls under market because others moved. File belongs to no step here.
- **O2** `POST /api/watch` has no rate limit. Worst case measured on a 14,550-listing DB (groups up to 2,000): 0.38 s for 100 entries; today's sizes are far smaller. Consider the chat's limiter if hosted publicly for long.
- **O3** 新上架 on the shop's real first catalogue: covered by unit tests only; seed data cannot show it.
- **O4** 清除全部資料 leaves `kura-theme`; its confirm line does not mention settings. /privacy should not say the button clears everything.
- **O5** Tracked-at uses the visitor's clock; a wrong clock shifts which changes count.
- **O6** 林小姐 and 王小姐 can be given the same two listings (both budgets allow the latest cut and sale).
- **O7** Not tested: Firefox, Safari, real phone, screen reader, real photos and web fonts.

---

## Source Hygiene

**Scope:** `7802dbf..36e38ce`, `.projex` excluded. Rules 1–5: none. Rule 6: rationale present and names rejected alternatives. One unwrapped comment line at `newer` in `radar.go`, left to avoid a merge conflict.
**Commits:** `Projex:` trailer on every commit touching source. **Trailer survival on base:** 2/30 — low, informational.

---

## Final Verdict

**Status:** Accept. **Conditions before merge:** none. After merging siblings: recheck header at 768 px, `/methodology` 哪些是示範, and /privacy + /faq against Storage facts in the plan.
