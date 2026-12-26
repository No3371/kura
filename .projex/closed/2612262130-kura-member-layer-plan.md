# Kura Member Layer — sign-in, watchlist, reacting notifications, settings

> **Status:** Complete
> **Created:** 2026-12-26
> **Author:** Claude (planner)
> **Parent:** 2610130420-kura-roadmap-nav.md
> **Source:** Orchestrator slice "member" of "Complete the whole site"
> **Related Projex:** 2610130449-kura-mock-def.md (Boundaries binding) | 2610131037-kura-member-notifications-audit.md (existing feed's findings) | 2610131010-kura-member-notifications-plan.md (closed; built the current header + feed)
> **Worktree:** Yes
> **Completed:** 2026-12-26
> **Walkthrough:** 2612262130-kura-member-layer-walkthrough.md
> **Log:** 2612262130-kura-member-layer-log.md
> **Audit:** 2612262230-kura-member-layer-audit.md

---

## Summary

Every header control works. 登入 opens a picker of three demo personas; 加入會員 creates a profile kept on the device only; the account menu reaches watchlist, settings, switch, sign-out. `/watchlist` shows what changed since each entry was tracked. Notifications come from a new stateless `POST /api/watch`, computed from recorded crawl facts for whatever the visitor really tracks.

**Scope:** header member/guest markup, `member.js`, `notify.js`, `member.go`, new endpoint + radar query, three views, the 哪些是示範 bullets this makes false.
**Estimated Changes:** 9 new files, ~14 edited.

---

## Objective

### Problem

- Header: 登入 signs straight in as 林小姐; 加入會員, heart, 追蹤清單（N）, 通知設定 are `href="#"`; `.k-acct` does nothing.
- Store: `sessionStorage`, one shared set; no sign-out, no per-profile separation, no tracked-at time.
- Feed: `GET /api/member` returns a fixed feed for the persona. Tracking a listing never produces a notification, though `detail.js` promises 「追蹤後，降價或售出時會通知你。」 and `model.js` 「有新上架或低於行情時通知你」.

### Success Criteria

- [x] No `href="#"` in `index.html`; every header control does what its label says, by mouse and keyboard.
- [x] Picker lists 3 personas (+ the device profile when one exists), says it is a demonstration, asks for no password.
- [x] `/join` creates a device-only profile from a display name; the name is in no network request.
- [x] Reload and a new tab keep the active profile. Each profile (guest, each persona, device) has its own watchlist, read marks and settings; sign-out returns to the guest's list unchanged.
- [x] `/watchlist`: listings + models, price, valuation, change since tracked, sold marked, un-track with undo, empty state; works as guest.
- [x] `POST /api/watch` returns `drop | gone | new | below` events, each a recorded change after that entry's tracked-at; server writes nothing.
- [x] `/settings` toggles change feed and badge at once, and state that notifications appear only in Kura and are never mailed.
- [x] `go vet ./... && go test ./...` green, including the tests in Steps 1–3.
- [x] 1280 + 375 px, light + dark: no horizontal scroll, no console error, AA contrast, targets ≥ 24 px, visible focus.
- [x] `/methodology` 哪些是示範 and README describe the shipped behaviour.

### Out of Scope

- Accounts, passwords, email, push, cross-device sync, server-side user data (def Boundaries).
- 問顧問 button, `advisor.js`, `.k-adv` markup (advisor slice). `/privacy` text (content slice; facts it needs are under Notes).
- Home, Browse, `/models`, `wanted.go` (market slice).

---

## Context

### Current State

- `card.js` owns one document listener on `[data-track]` → `setTracked(id, !isTracked(id))`, and repaints all copies via `onChange`. `detail.js`, `model.js`, `advisor.js` use `isTracked` through it. **Keep `isTracked(key)`, `setTracked(key, on)`, `onChange(fn)` signatures**, so those files need no edit.
- Keys: listing `"{source}:{id}"`; model `"model:{brand}/{group_key}"` (`group_key` may contain `/` and `:`; brand contains neither → split at the first `/`).
- Radar (`internal/radar/radar.go`): `build` → immutable `[]*Item` under `RWMutex`; `Item.History` ascending; `Drop` = the latest price change when it was a cut; `GoneAt` cleared on relist; `watched`, `scanAt` per item; `value(it, group, now)` compares by pointer identity (`c == it`); `IsDeal` = the 價格最美 predicate.
- `s.api(f)` refreshes the radar and JSON-encodes; an `httpError` with a code → `{"error"}`.
- `Engine.NewestActive` has one non-test caller, `member.go`.
- `render()` in `app.js` swaps `out`'s children into `<main>`; views must use document-level delegated listeners (as `browse.js`, `model.js`), not listeners on `el`.

### Key Files

| File | Change |
|---|---|
| `internal/radar/watch.go` + `watch_test.go` (new) | "since T" queries |
| `internal/radar/radar.go`, `radar_test.go` | `Item.appeared`; delete `NewestActive`; two comments |
| `internal/web/watch.go` + `watch_test.go` (new) | `POST /api/watch` |
| `internal/web/member.go`, `server_test.go` | personas instead of one member + feed |
| `internal/web/server.go` | one route line |
| `static/js/member.js` | profile store on `localStorage` |
| `static/js/watch.js`, `popover.js`, `account.js` (new) | feed data / shared popover / sign-in dialog + account menu |
| `static/js/notify.js` | bell and panel only |
| `static/js/watchlist.js`, `profile.js` (new) | `/watchlist`; `/settings` + `/join` |
| `static/js/util.js`, `app.js`, `nav.js` | `api(path, init)`; routes + init; stale comment |
| `static/index.html`, `kura.css` | header markup; member blocks |
| `static/js/pages.js` | three 哪些是示範 bullets |
| `README.md` | API rows, *Newest listings* mention |

(`static/` = `internal/web/static/`.)

### Constraints

- No dependency, build step, inline script/handler. All dynamic text through `esc()` or `textContent` (the display name is user input).
- Source comments: rationale + rejected alternative; no projex reference; symbols, not line numbers.
- Nothing visitor-supplied is logged or stored by the server.

### Assumptions (verify first)

- `store.AllRows` orders price points by `observed_at` (it does today).
- `go vet` and `go test ./...` are green on base before editing.
- No other caller of `GET /api/member` (today: `notify.js`, tests, README).

### Impact Analysis

- **Direct:** header on every page; member API shape.
- **Adjacent:** heart / 追蹤 buttons on cards, detail, model, advisor (same store).
- **Downstream:** content slice's `/privacy`, `/faq` must agree with Notes § Storage facts.

### Decisions

| # | Decision | Why / rejected |
|---|---|---|
| D1 | `localStorage`, profiles kept apart; signing in does **not** merge the guest's list | With sign-out the old reason for `sessionStorage` is gone. Merging would put a visitor's picks in a persona's list for good. The guest's list is kept and the picker says so |
| D2 | `/join` **moves** the guest's entries (with their tracked-at) into the new profile | The visitor becomes that member; a copy would leave two diverging lists |
| D3 | Server derives everything from key + tracked-at; client stores no price snapshot | One source per stat; a client-side price could contradict the page |
| D4 | One event per listing change with a `below` flag; type `below` only when no `drop`/`new` covers the same listing | Avoids two notices for one cut while the 低於行情 toggle still works alone |
| D5 | Bell + heart shown to a guest once ≥ 1 entry is tracked | Makes the detail/model page promise true for guests, with the untouched guest header still as the canvas draws it. Rejected: rewording those two pages (owned elsewhere) |
| D6 | Unknown or unparseable keys → `found:false`, not 400 | One stale stored key must not blank the whole list. Structural faults (body, limits, missing `at`) → 400 |
| D7 | 新上架 excludes a shop's initial catalogue | First-crawl stock is not a new arrival; otherwise a newly added shop floods every tracked model |

---

## Implementation

Order: 1 → 2 → 3 (Go), 4 → 5 → 6 → 7 (UI), 8 (copy/docs). Commit per step.

### Step 1: Radar "since tracked" queries

**Confidence:** High | **Depends on:** None | **Verify-Projex:** Encouraged

**Files:** `internal/radar/watch.go`, `watch_test.go` (new); `radar.go`; `radar_test.go`

`radar.go`:
- `Item` gains unexported `appeared bool`, set in `build` beside `watched`: true when `it.watched`, or when the item's source/target pair was never onboarded and `scanAt` is after the pair's first scan start (ALLU, GALLERY RARE large brands never onboard). No recorded scan for a never-onboarded pair → false. (Unexported fields are not in JSON.)
- Delete `NewestActive`; in `TestNewestOrder` drop its assertions (`Search` with `Sort: "newest"` covers the order). Fix the comments on `IsDeal` and `newer` that name the demo member.

`watch.go`:

```go
// WatchEvent is one recorded change to something a visitor tracks.
type WatchEvent struct {
	Type  string    // drop | gone | new | below
	At    time.Time // when the crawl recorded it
	Below bool      // drop/new/below: the listing IsDeal now
	Item  Item      // History dropped
}
type ListingSince struct { Item Item; ThenTWD int64; Events []WatchEvent }
type ModelSince struct {
	Stats ModelStats; MinTWD, MedianTWD int64 // active listings; 0 when none
	ActiveThen int; MedianThenTWD int64       // as of t; 0 when none
	NewSince int                              // appeared after t, sold ones included
	Events []WatchEvent
}
func (e *Engine) ListingSince(id string, t time.Time) (ListingSince, bool)
func (e *Engine) ModelSince(brand, group string, t time.Time) (ModelSince, bool)
```

Rules ("after" = strictly after `t`):

| Entry | Event | Condition | `At` |
|---|---|---|---|
| listing | `gone` | not active, `GoneAt` after t | `GoneAt` |
| listing | `drop` | active, `Drop != nil`, `Drop.At` after t | `Drop.At` |
| listing | `below` | active, no `drop` event, `IsDeal` now, not a deal as of t | earliest recorded change in its group since which it has stayed a deal |
| model | `new` | active, `appeared`, `FirstSeen` after t; newest 3 (by `newer`) | `FirstSeen` |
| model | `below` | active, `FirstSeen` ≤ t, `Drop.At` after t, `IsDeal` now; newest 3 | `Drop.At` |

- `ListingSince`: t before `FirstSeen` counts as `FirstSeen`. `ThenTWD` = last price point at or before t.
- As-of helper `asOf(group []*Item, t) []*Item`: **clones** of listings with `FirstSeen` ≤ t; `Status`/`GoneAt` active when `GoneAt` is after t; `PriceJPY` from History at t. Never mutate shared items. Value a clone with `e.value(clone, clones, now)`, `now` = `e.now()` as in `build`, so the newest instant reproduces the current valuation.
- `below` for a listing: check as-of t first; then walk the group's change instants after t (price points, `FirstSeen`, `GoneAt`), newest first, while it stays a deal, at most 64 instants (bounds CPU on a public endpoint; past the bound, `At` is the earliest checked). Newest instant already not a deal → no event.
- Comment the limits: relist gaps, regrades and later-learned model codes have no recorded history, so "as of t" uses today's grade and group.
- Copy the `RLock` / history-dropping pattern of `Gone`. FX: current rate for both then and now, so a change shown is the shop's, not the currency's.

**Verification** (`watch_test.go`, helpers `row`, `engine`, `engineScans`): drop after vs at/before t; two cuts → latest only; cut then raise → none; gone after vs before t; relisted → no `gone`; `below` through group movement with the right `At`; already a deal at t → none; drop + deal → one `drop` with `Below`; model `new` excludes the initial catalogue, a non-onboarded pair's later scan counts; cap 3; `ThenTWD`, `ActiveThen`, `MedianThenTWD`; shared items unchanged after a call; unknown id/model → `ok=false`.

**If this fails:** the listing `below` walk is the only intricate rule; drop that row and its as-of valuation, record it, and correct Step 8's sentence.

---

### Step 2: `POST /api/watch`

**Confidence:** High | **Depends on:** 1

**Files:** `internal/web/watch.go`, `watch_test.go` (new); `server.go`: `mux.HandleFunc("POST /api/watch", s.api(s.watch))` next to `GET /api/member`.

Request: `{"entries":[{"key":"brandoff:2101…","at":"2026-12-12T03:00:00Z"}, …]}`

| Limit | Value | Over / invalid |
|---|---|---|
| body | 32 KiB (`http.MaxBytesReader(nil, r.Body, …)`; `apiFunc` has no writer) | 400 |
| entries | 100 | 400 |
| key | 1–200 bytes | 400 |
| `at` | RFC 3339, not zero | 400; future → now |
| malformed JSON | | 400 |
| key with no known shape, unknown id/model | | 200, `found:false` |
| duplicate key | | first wins |

Response 200 (entries in request order; arrays never null):

```json
{"entries":[
  {"key":"…","kind":"listing","found":true,"at":"…","item":{Item, no history},"then_twd":40000},
  {"key":"model:…","kind":"model","found":true,"at":"…","model":{"brand","group_key","model_name","model_code",
    "image_url","active","min_twd","median_twd","active_then","median_then_twd","new_since"}},
  {"key":"…","kind":"","found":false,"at":"…"}],
 "events":[{"type":"drop","key":"…","at":"…","below":true,"item":{…}}]}
```

- `image_url`: first real photo in the group, as `wanted.go` does; "" when none.
- Events: newest first, ties by item id; at most 50. When a tracked listing has its own event, drop a tracked model's `below` for that listing.
- Comment: stateless — entries are read for this response, neither stored nor logged. Rejected: a server-side watchlist (Kura has no users and keeps no user data).

**Verification** (`watch_test.go`, `httptest` as `TestMemberAPI`): every limit row; malformed keys (`"x"`, `":1"`, `"model:HERMES"`, `"model:/x"`) mixed with a good one → 200, good one intact; group key with `/`; unknown ids; same DB with `at` before vs after an event; future `at` → no events; zero entries → `[]`/`[]`; `item` equals `/api/listings/{id}` minus history; `Store.Version` equal before and after; GET → 404 (`spaFallback` refuses `/api/`), not the shell.

**If this fails:** new file + one route; revert both.

---

### Step 3: Personas in `GET /api/member`

**Confidence:** Medium | **Depends on:** 1

**Files:** `internal/web/member.go`, `internal/web/server_test.go`

Response becomes `{"personas":[{"id","name","initial","blurb","watchlist":[{"key","at"}]}]}`; no events.

| id | name / initial | blurb | brands | max TWD |
|---|---|---|---|---|
| `lin` | 林小姐 / 林 | 喜歡 LV、愛馬仕和香奈兒的經典款，在意價格合不合理。 | LOUIS VUITTON, HERMES, CHANEL | none |
| `wang` | 王小姐 / 王 | 想找第一只精品包，預算 5 萬以內。 | all `listing.Brands` | 50,000 |
| `chen` | 陳太太 / 陳 | 偏好 CELINE、LOEWE 和 GOYARD，預算 20 萬以內。 | CELINE, LOEWE, GOYARD | 200,000 |

Picks per persona, all from live data and within budget: 2 models + 2 listings (林小姐 stays 追蹤清單 4).
- Base tracked-at = now − 14 days.
- Models: one per brand first, from that brand's 10 most-listed with ≥ 1 active listing inside the budget; prefer a model whose `ModelSince(base)` has an event on a listing inside the budget, else the brand's most-listed eligible one. If brands run out, take second picks.
- Listings: persona-brand price cuts (`Drops`) then sales (`Gone`), most recent first, one of each when both exist; then the brand's top deals (`Search`, `OnlyDeals`). All ≤ max TWD.
- `at` = base; when the picked listing's cut/sale is at or before base, `at` = that event − 24 h; then never before the listing's `FirstSeen`. Model `at` never before `Overview().Since`.
- Too little data → a shorter list. Never invent an entry or an event.

Rewrite the file comment: personas are demonstrations, their tracked-at is backdated, every change since is what the crawl recorded. Remove `memberEvent`, the event builder and `modelKey` uses that die with it; keep `bare` if `watch.go` uses it.

**Verification:** rewrite `TestMemberAPI`: 3 personas, unique ids; picks respect brand and budget; a persona whose budget nothing meets → `[]`; posting a persona's watchlist to `/api/watch` yields the seeded cut, then `gone` after `MarkGone`; empty store → three personas with `"watchlist":[]`. Check against both seeds (34-day, `--young`).

**If this fails:** fall back to most-listed models + top deals only; feed may then be empty, which the UI handles.

---

### Step 4: Profile store and feed data

**Confidence:** High | **Depends on:** 2, 3 | **Verify-Projex:** Encouraged

**Files:** `static/js/member.js` (rewrite), `watch.js` (new), `util.js`

`localStorage["kura.profiles"]`:

```json
{"v":1,"active":"guest","profiles":{
  "guest":{"kind":"guest","tracked":{"brandoff:1":"2026-12-26T…Z"},"read":[],"off":[]},
  "lin":{"kind":"persona","name":"林小姐","initial":"林","tracked":{},"read":[],"off":[],"fresh":true},
  "device":{"kind":"device","name":"…","initial":"…","tracked":{},"read":[],"off":[]}}}
```

`member.js` exports:

| Export | Contract |
|---|---|
| `isTracked(key)`, `trackedCount()`, `onChange(fn)` | unchanged; fn runs after every change, incl. another tab's |
| `setTracked(key, on, at = now)` | un-track returns the removed tracked-at, for undo |
| `entries()` | `[{key, at}]`, newest tracked first |
| `profile()` | `{id, kind, name, initial}`; guest name 「訪客」 |
| `member()` | the profile unless guest, else `null` |
| `deviceProfile()` | the device profile or `null` |
| `signIn(persona)` | first time: save its watchlist with `fresh:true`; later: reopen the saved profile as left |
| `signInDevice()`, `signOut()` | switch only |
| `join(name)` | create `device`, move the guest's entries in, activate |
| `clearAll()` | remove the storage key, return to an empty guest |
| `isOn(type)`, `setOn(type, on)` | per profile; default on |
| `isRead(ev)`, `markRead(evs)`, `settleFeed(evs)` | id = `type:item.id:at`; `settleFeed` prunes `read` to ids still in the feed and, for a `fresh` profile, marks all but the two newest read, then clears `fresh` |
| `persisted()` | false after a failed write |

- Loading validates shape: bad JSON, wrong `v`, non-string keys, unparseable dates are dropped, never thrown.
- `storage` event for the key → reload state, notify. Blocked storage → memory only.
- Header comment: why `localStorage`, why profiles are not merged (D1).
- The old `kura.watch` session key is ignored (it dies with its tab).

`util.js`: `api(path, init)` passes `init` to `fetch`.

`watch.js` (the one place that calls `/api/watch`):
- `fetchWatch(list)` → batches of 100, merged, events re-sorted newest first; empty list → no request.
- Feed state `{status: "loading"|"ready"|"failed", entries, events}` for the active profile; `feed()`, `onFeed(fn)`, `refreshFeed()`.
- Refresh on: init, active profile change, tracked key set change (coalesced per microtask), bell opened with data older than 5 min. A sequence number discards a late answer for another profile or key set. On success → `settleFeed`.
- `visibleEvents()` = events with `isTracked(ev.key)` and (`isOn(ev.type)` or (`ev.below` and `isOn("below")`)). Both badge and list use it.

**Verification:** via Steps 5–7; plus in Playwright: garbage in the key → page loads as guest; two tabs stay in step; storage blocked (`addInitScript` making `setItem` throw) → tracking works for the page.

---

### Step 5: Header, sign-in picker, account menu, bell

**Confidence:** Medium (header width at 375) | **Depends on:** 4

**Files:** `static/index.html`, `js/account.js`, `js/popover.js` (new), `js/notify.js`, `js/app.js`, `js/nav.js`, `kura.css`, `server_test.go`

Header markup (after `.k-search-icon`):

```html
<div class="k-tools" hidden>  <!-- existing .k-notif block; then: -->
  <a href="/watchlist" class="k-iconbtn k-link k-watch" …>…</a>
</div>
<div class="k-guest">
  <button type="button" class="k-link" data-signin aria-haspopup="dialog">登入</button>
  <a href="/join" class="k-join">加入會員</a>
</div>
<div class="k-member" hidden>
  <button type="button" class="k-acct" aria-expanded="false" aria-controls="k-acct" …>…</button>
  <section id="k-acct" class="k-menu" aria-label="我的帳號" hidden>…</section>
</div>
```

Panel footer links → `/watchlist` and `/settings`. `.k-tools` visible for a member, or a guest with `trackedCount() > 0` (D5). `k-member` stays in the page (`TestStaticRoutes` looks for it); add `/watchlist`, `/settings`, `/join`, `/js/watch.js` rows there.

`popover.js`: move the open/close behaviour out of `notify.js` unchanged with its rationale (Escape returns focus, outside press, focusout, popstate close); add: following an in-app link inside closes it. `notify.js` and `account.js` both use it.

Account menu (plain list of links/buttons; not `role=menu`, which promises arrow-key navigation):
- head: name + `示範會員` or `只存在這台裝置的會員`
- `追蹤清單（N）` → `/watchlist` | `通知設定` → `/settings` | `切換會員` (opens the picker) | `登出`
- After 登出 focus goes to 登入.

Picker: one native `<dialog class="k-signin">` built by `account.js`, `showModal()`, title focused, close button, Escape, focus back to the opener. `[data-signin]` stays a document-level hook. Personas fetched on open; failure keeps the dialog usable.

| Place | Copy |
|---|---|
| title | 登入 (from the menu: 切換會員) |
| note | 這是示範登入：選一位示範會員就能進入，不需要密碼。他們是為了展示而做的，不是真實的使用者。 |
| persona row (button) | initial · name · blurb · `追蹤 N 筆`; active one adds 使用中 |
| device row | `{name}` · 只存在這台裝置的會員 |
| guest has entries | 你以訪客身分追蹤的 N 筆會留著，登出後就看得到。 |
| foot | 想用自己的名字？ `加入會員` → `/join` (hidden when a device profile exists) |
| loading / failed | 載入中… / 暫時無法載入示範會員，請稍後再試。 |

Choosing a row signs in, closes, stays on the page, focuses `.k-acct`.

`notify.js` copy per type:

| type | label | title | body |
|---|---|---|---|
| `drop` | 降價 | as today | as today |
| `gone` | 已找到新主人 | as today | as today |
| `new` | 新上架 | 你追蹤的型號 {model} | as today |
| `below`, listing key | 低於行情 | {model · code} | 現在低於行情 N%，NT$X |
| `below`, model key | 低於行情 | 你追蹤的型號 {model} | 有一件降到 NT$X，低於行情 N% |

Empty feed: tracked but quiet → 「你追蹤的東西還沒有新的變動。」; nothing tracked → 「還沒有追蹤任何東西。看到喜歡的，按愛心就會記在這裡。」; every type off → 「通知都關掉了。」. A guest's bell works the same.

`app.js`: `initAccount()` with `initNotify()`; three routes (titles 追蹤清單 / 通知設定 / 加入會員 `· Kura 蔵`). `nav.js`: header comments stop citing `href="#"` header links; in-page fragments (`#fair`) are the remaining case.

CSS in the existing "Member header" block: button resets for `.k-guest .k-link`, `.k-tools`, `.k-menu` (same surface as `.k-notif__panel`), `.k-signin` (surface, `--k-radius-2`, `::backdrop` as `.k-adv` in both themes). Mobile block: `.k-watch` hidden for members only (it is in the menu), `.k-menu` as a sheet like the panel, picker width `calc(100vw - 32px)`.

**Verification:** keyboard-only walk: 登入 → pick → menu → switch → sign out. 375 px for guest (0 and 3 tracked) and member: `scrollWidth <= innerWidth`. Grep: no `href="#"` outside `/legacy`.

**If the guest header overflows at 375:** hide the guest heart there; the panel footer still links to `/watchlist`.

---

### Step 6: `/watchlist`

**Confidence:** High | **Depends on:** 5

**Files:** `static/js/watchlist.js` (new), `kura.css`

`renderWatchlist(el)`; root `[data-view="watchlist"]`; `.k-crumb` 首頁 / 追蹤清單; h1 追蹤清單; count `N 件商品 · M 個型號`. Uses `fetchWatch(entries())`; failure → router's error view. Two `k-dsec` sections, 商品 and 型號, omitted when empty; newest tracked first; sold rows keep their place.

Row: mat (`.k-want__mat` look) | brand, model link, shop grade label + shop name | price + `badgeHTML(valuation(item))` | change line | 取消追蹤.

| Case | Text |
|---|---|
| listing unchanged | 追蹤於 M/D · 價格沒有變動 |
| listing cheaper / dearer | 追蹤於 M/D · NT$A → NT$B，便宜了 NT$C ／ 貴了 NT$C |
| listing sold | `最後售價 NT$X` + 已找到新主人 mark; 追蹤於 M/D · M/D 找到新主人 (+ price change if any) |
| model | 在售 N 件，NT$min 起 · 行情 NT$median (none on sale: 目前沒有在售) |
| model change | 追蹤於 M/D · 之後新上架 K 件 (0: 之後還沒有新上架); plus 行情 NT$A → NT$B when it changed and both sides have ≥ `ov.method.min_comps` listings |
| not found | 這一筆已經不在 Kura 的記錄裡。 |
| untracked | live region: 已取消追蹤 {model}。 + button 復原 (restores the original tracked-at) |
| empty | h1 還沒有追蹤任何東西。 / 看到喜歡的包，按愛心就會記在這裡；型號頁也可以追蹤整個型號。 / link 逛逛架上精品 → `/browse` (`k-empty`) |
| guest line | 這份清單只存在這台裝置的瀏覽器裡。 |
| persona line | 這是示範會員的清單：東西是 Kura 從店家的商品裡挑的，追蹤日期是示範的，之後的變動是真的。 |
| `!persisted()` | 瀏覽器不允許儲存，關掉這個分頁後清單就會消失。 |

- 取消追蹤 is its own `data-untrack` button (`aria-label="取消追蹤 {model}"`), not `data-track`: a toggle in a vanishing row leaves focus nowhere. Focus → next row's button, else the h1.
- Module-level `onChange`: if the view is on screen and the profile or key set differs from what it drew (advisor panel, other tab, sign-in/out), repaint in place with a sequence guard.
- CSS near `.k-want`: grid at 1280; at ≤ 767 px mat + stacked text, no fixed widths.

**Verification:** with the 34-day seed, one listing of each kind plus a hand-stored unknown key; undo restores date and change line; sign out while on the page swaps to the guest's list.

---

### Step 7: `/settings` and `/join`

**Confidence:** High | **Depends on:** 5

**Files:** `static/js/profile.js` (new; both small forms over the same store), `kura.css`

`/settings` — h1 通知設定; root `[data-view="settings"]` repaints on profile change.
- Lead: 通知只會出現在 Kura 裡（右上角的鈴鐺），不會寄信，也不會傳簡訊。
- For: `{name}` 的設定；換一位會員，設定是分開的。(guest: 訪客的設定。)
- Four native checkboxes in a fieldset (legend 想看到哪些通知), `.k-switch` look, saved on change, live line 已儲存在這台裝置。

| type | label | note |
|---|---|---|
| `drop` | 降價 | 追蹤的商品調低售價時 |
| `new` | 新上架 | 追蹤的型號有新的一件時 |
| `below` | 低於行情 | 追蹤的商品，或型號裡的一件，低於行情 {deal_min_pct}% 以上時 |
| `gone` | 已找到新主人 | 追蹤的商品售出時 |

  {deal_min_pct} from `ov.method`, never typed.
- Section 這台裝置上的資料: 會員、追蹤清單和設定都存在這個瀏覽器裡。查看變動時，瀏覽器會把追蹤的商品編號和追蹤時間送到 Kura 查詢，Kura 不會存下來。 + button 清除全部資料 → inline confirm 「所有會員和追蹤清單都會從這台裝置刪除，無法復原。」 `確定清除` / `取消` → `clearAll()`, live line 已清除。

`/join` — h1 加入會員.
- Lead: 取一個名字就好。不用電子郵件，也沒有密碼。
- Points: 這是示範用的會員，只存在這台裝置的瀏覽器裡；換裝置或清除瀏覽器資料後就沒有了。 | 你的名字不會傳給 Kura。查看變動時，只會送出追蹤的商品編號和追蹤時間，Kura 不會存下來。 | (guest entries > 0) 你以訪客身分追蹤的 N 筆會一起帶進來。
- Field 顯示名稱 (`maxlength=12`, `autocomplete="off"`), submit 加入. Blank after trim → 請填一個名字。, linked by `aria-describedby` + `aria-invalid`, focus stays.
- Submit handled by a document-level `submit` listener with `preventDefault` (a native GET would put the name in a URL sent to the server). Initial = first code point. → `join(name)`, `go("/watchlist")`.
- Device profile exists: 這台裝置已經有「{name}」。 + button 以這位會員進入 + link 到通知設定清除資料 → `/settings`.

**Verification:** the typed name appears in no request (Playwright `page.on("request")`: URLs + bodies); a name `<img src=x onerror=1>` renders as text everywhere; toggling each type changes badge and list; clear removes `kura.profiles`.

---

### Step 8: Disclosure and docs

**Do-Projex:** Encouraged | **Confidence:** High | **Depends on:** 1–7

**Files:** `static/js/pages.js`, `README.md`

`pages.js` § 哪些是示範 — replace only these three bullets (大家都在找, intro and closing stay):
- **登入與示範會員**：沒有帳號系統，也沒有密碼。「登入」是選一位示範會員進入；「加入會員」建立的會員只存在你的瀏覽器裡。會員、追蹤清單和設定都存在這台裝置，登出後各自保留，可以在通知設定裡清除。
- **追蹤清單**：示範會員追蹤的型號與商品，是 Kura 從店家的商品裡挑出來的，追蹤日期也是示範的。你自己按的「追蹤」是真的，從按下的那一刻開始算。
- **通知**：依追蹤清單和 Kura 的記錄算出來：追蹤之後記錄到的降價、售出、型號裡新出現的一件，或變得低於行情。沒有記錄到就沒有通知。通知只出現在 Kura 裡，不會寄出；查詢時送出的商品編號和追蹤時間，Kura 不會存下來。

`README.md`: `GET /api/member` row → three demo personas with backdated watchlists; add `POST /api/watch` row (stateless, limits, four event types); *Newest listings* drops the member's 新上架 from that order and states the 新上架 event rule (D7) in one sentence.

**Verification:** each sentence checked against the running app; `grep -n "分頁" pages.js` finds no stale member claim.

---

## Verification Plan

### Automated

- [ ] `gofmt -l internal cmd` empty; `go vet ./...`; `go test -race ./...`
- [ ] `grep -rn 'href="#"' internal/web/static --include=*.html --include=*.js | grep -v legacy` → none
- [ ] Playwright (scratchpad script, not committed), seeds 34-day and `--young`: `/`, `/watchlist` (empty, guest list, persona), `/settings`, `/join`, picker open, menu open, bell open × {1280, 375} × {light, dark}: no console error or CSP violation, `scrollWidth <= innerWidth`, targets ≥ 24 px, text contrast ≥ 4.5:1

### Manual

- [ ] Guest tracks a listing that already dropped → no notice (cut was before tracking). Append a lower `price_points` row + `listings.price_jpy` in the scratch DB → after refresh a 降價 notice with those figures, equal to the listing page's.
- [ ] Set the same listing `gone` in the scratch DB → 已找到新主人 replaces 降價; the row on `/watchlist` is marked sold.
- [ ] Guest tracks 2 → sign in as 王小姐 → her own list → 登出 → guest's 2 back.
- [ ] Join with 2 guest entries → both in the new list with original dates; guest list empty after sign-out.
- [ ] `--young`: personas sign in; an empty feed reads as empty, nothing invented.

### Acceptance

| Criterion | Check | Expected |
|---|---|---|
| Header live | keyboard walk + grep | no dead control |
| Facts only | event vs `price_points`, `gone_at`, `first_seen` rows | exact match |
| Stateless | `Store.Version` test; no log line with keys | unchanged / none |
| Device-only name | request capture | absent |
| Disclosure | read `/methodology`, `/join`, `/settings` against behaviour | no false sentence |

---

## Rollback Plan

Abandon the ephemeral branch: no schema change, no server state. Visitors' `kura.profiles` key would simply be ignored.

---

## Notes

### Storage facts for other slices

- `localStorage`: `kura.profiles` (display name, tracked keys + times, read marks, toggles), `kura-theme`. No cookies.
- Sent to the server: tracked keys + times to `POST /api/watch`; not stored. The display name is never sent.

### Merge points

- `kura.css`: member header block, one block near `.k-want`, `max-width: 767px` lines. `app.js`: imports, three routes, one init call. `server.go`: one line. `util.js`: `api` second argument. `pages.js`: three bullets. `radar.go`: small edits (market slice may edit it too).
- `detail.js`, `model.js`, `advisor.js`, `card.js`: untouched.

### Risks

- **Quiet feed on young or static data:** correct by design; personas prefer entries with recorded events.
- **CPU on a public endpoint:** bounded by 100 entries, 3 events per rule per model, 64 instants.
- **Reviewer confusion about sign-in:** the picker, `/join` and `/methodology` all say it is a demonstration.

### Split decision

No split — single scope, within size budget; more than 5 steps, but they share one store and one API contract.

### Open Questions

None.
