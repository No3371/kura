# Audit: Kura Market Surfaces

> **Audit Date:** 2026-12-26 | **Auditor:** Claude | **Work Period:** 2026-12-26
> **Parent:** 2612262131-kura-market-surfaces-plan.md
> **Subject:** execution of that plan, `claude/sharp-bohr-uhk1on..ee8bb25` | **Related:** 2612262131-kura-market-surfaces-log.md

---

## Audit Summary

**Claim:** `/models`, Home 近期降價, Browse `drops` / `group`, 30-day asking trend and phone header search are built, tested and explained.

**Verdict:** Verified. Seven defects found, all fixed on this branch.

**Assessment:** Completeness: High | Correctness: High | Quality: High | Value: High

**Not checked:** real iOS device | real crawl data and shop photos | web fonts (blocked offline; fallback fonts used) | merge with sibling slices.

---

## Claims vs Evidence

| Claim | Evidence | Status |
|---|---|---|
| Directory: filter, 3 sorts, paging, Back | Playwright on a 105-model DB; `?brand=<b>&sort=__proto__&page=99999` → page 5 / 5 | ✓ |
| Home drops link count = Browse count | 42 = 42 | ✓ |
| Model link N = Browse count | API: all 17 models, `active` = `/api/listings` total; UI: `M41108` 23 = 23 | ✓ |
| One trend computation | `M41108`: 漲 12% on Home, model page and API | ✓ |
| Trend gates and robustness | Every row of the plan's table has a test; code read against the algorithm | ✓ |
| 資料不足 with a reason | 34-day and 3-day DBs: few_listings, no_code, short_history | ✓ |
| Phone search: focus in the tap, Escape, submit, Browse's own field | Playwright 375 px | ✓ |
| No overflow or console error | 11 page and DB combinations × light / dark × 1280 / 375, plus 768–1440 for 3 routes | ✓ |
| Hostile names, keys, offsets | Markup renders as text; huge or negative numbers → 200 with a valid body | ✓ |
| Rapid filter changes | Slow first response does not overwrite the later one | ✓ |

---

## Findings

### Significant — fixed
- **`/models` at 1280 and 1440:** nearly every tile wrapped a lone 「件」 onto its own line. Minimum column is now 300 px (3 columns at 1280); none wraps at 768–1440.
- **「行情」 had two meanings:** 行情怎麼算 defines it as a same-shop, same-grade estimate, while 大家都在找 and 型號目錄 print the median of everything in sale. Now stated on both 型號目錄 and 行情怎麼算.
- **¥0 read as a price:** BRAND OFF stores 0 when a list page shows no price. That gave a cut to NT$0 in 近期降價 and a false fall in the trend. Neither counts now; two tests added.

### Minor — fixed
- Phone: header search stayed open across navigation, so Browse showed two keyword fields. Links and Back / Forward now close it.
- Failed filter request kept the previous filter's count beside the error (`/models`, Browse). The count is cleared.
- Long unbroken model name or `group` value overflowed Browse's crumb and model link at 375 px. They wrap.
- Methodology phrase 「多進幾件貴的等級」 did not read as Chinese. Reworded.

### Open
- Model page still overflows for an unbroken ~90-letter name (synthetic only; not from this slice).
- `trendOf` leave-one-out is quadratic: 0.1 s for 1,000 comparable bags in one model, 0.9 s for 3,000, per index rebuild. Fine at current group sizes.
- `group` is cut at 200 characters in Browse; a longer name-only key would open an empty list. The plan chose the limit.
- An unknown `group` key in the URL is printed in the heading (escaped, 0 件).
- Browse keyword placeholder is clipped at 1280 px now that the form has two switches.
- 需要滿 30 天的完整記錄 also covers a shop silent for over 3 days, and brands whose sweep never completes. README says so; the tile does not.
- 2610130449-kura-mock-def.md § Canvas deviations still says: no trend, no 看更多型號, 看全部 in place. Updated after all slices land.

---

## Source Hygiene

**Scope:** `claude/sharp-bohr-uhk1on..ee8bb25`

No projex reference, `file:ln`, changelog or step comment. Rejected alternatives are recorded at each non-obvious choice (trend method, directory endpoint, wall clock for drops, focus inside the tap, link position). Rationale promoted to README § Asking-price trend.

**Commit composition:** all 6 step commits carry `Projex:`. **Base trailer survival:** 2 of the last 30 commits; most of those 30 were not checked for whether they needed one.

---

## Verification After Fixes

`gofmt -l .` empty | `go vet ./...` clean | `go test -p 2 ./...` passes | Playwright walk repeated: only the open model-page case overflows. The CSS and JS fixes have no automated test; the repo has no JS test setup.

---

## Final Verdict

**Status:** Accept

**Sign-off:** Yes — every success criterion holds on the seeded data.
