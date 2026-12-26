# Kura 蔵 — Japanese pre-owned luxury price radar + AI bag advisor

> 日本二手精品行情雷達與 AI 找包顧問：爬取日本二手精品店的在售包款，計算同型號同成色的行情、降價與銷售速度，並讓 Claude 只根據真實在售商品幫台灣買家找包。

Kura crawls live listings from Japanese luxury resale stores (BRAND OFF, GALLERY RARE, ALLU),
normalises them into a price database, and builds two things on top:

- **Price radar (行情雷達)** — fair value per listing from like-for-like comparables,
  deal scores with honest confidence, price-drop tracking, sell-through and
  time-to-sell per model.
- **AI bag advisor (AI 找包顧問)** — a Claude tool-use agent that answers questions like
  *「預算 8 萬，想找通勤可以放 A4 的 LV 托特包」* by querying the radar, and recommends only
  listings that actually exist, with TWD prices and the reasoning behind each pick.

Around them is a complete site in Traditional Chinese: browse and search, listing and model
pages, a model directory, a watchlist with in-site notifications, and pages on how the numbers
are made. It is a demo, and says so. Listings and prices come from the shops' pages, and the
statistics are computed from them; the members are made up, there are no accounts, and
「這週 N 人在找」 is a seeded number. `/methodology` (行情怎麼算) lists which is which.

It is a single Go binary (crawler + API + embedded UI) on SQLite.

```
kura crawl            # sweep the configured brands once
kura serve            # http://127.0.0.1:8080  (UI + API + advisor)
```

---

## Architecture

```mermaid
flowchart LR
    subgraph Ingest
      F[Polite fetcher<br/>robots.txt · Crawl-delay · per-host rate limit<br/>jitter · backoff · honest UA] --> S[Source adapters<br/>brandoff · grare · allu: list + product parsers]
      S --> C[Crawler<br/>sweeps · dedupe · detail budget]
    end
    C --> DB[(SQLite<br/>listings · price_points<br/>crawl_runs · fx_rates)]
    FX[JPY→TWD rate] --> DB
    DB --> R[Radar engine<br/>in-memory index, rebuilt on change<br/>comparables · fair value · drops · stats]
    R --> API[JSON API]
    R --> T[Advisor tools<br/>search_listings · model_price_stats<br/>get_listing · market_overview]
    T --> A[Advisor<br/>Claude or OpenAI agent loop, streaming<br/>rule-based without a key]
    A -- SSE --> UI[Web UI]
    API --> UI
```

| Package | Responsibility |
|---|---|
| `internal/crawl` | Polite HTTP fetcher; crawler that records sweeps, price changes, sold items; scheduler for full crawls and refreshes |
| `internal/source/brandoff` | BRAND OFF adapter: list/product parsers (fixture-tested) and paginated sweeper |
| `internal/source/grare` | GALLERY RARE adapter: list/product parsers (fixture-tested), first-page sweeper |
| `internal/source/allu` | ALLU adapter: Nuxt page-payload parsers (fixture-tested), ALLU公式-only, capped newest-first sweeper |
| `internal/listing` | Source-independent model: condition ranks, categories, brand aliases (EN/中/日) |
| `internal/store` | SQLite schema and queries (pure-Go driver, no cgo) |
| `internal/radar` | Fair value, deal score, confidence, drops, per-model stats, asking-price trend, what changed since a listing or model was tracked |
| `internal/advisor` | Claude and OpenAI agents, tool implementations, rule-based advisor, chat gate |
| `internal/judge` | Plain-HTTP client for TypeSafe Jev (typed classification questions) |
| `internal/web` | API, SSE chat endpoint, per-IP rate limits, embedded vanilla-JS UI |

## Design decisions worth reading

### Choosing a source: respect the "no"
The first candidate (KOMEHYO) allows everything in robots.txt but returns errors to any
client that identifies itself as a bot — it only answers browser user agents. Spoofing a
browser to get around that would be evading their bot policy, so Kura doesn't. It uses
BRAND OFF, GALLERY RARE and ALLU (ALLU公式 stock only), which serve an honestly identified crawler
(`KuraBot/0.1 (+repo URL)`).

Acquisition is only half of it: what Kura shows has to be fair to the shop too. What Kura
shows — titles, hotlinked photos, each shop's grade definitions verbatim — always carries
the shop's name and a link to its product page. BRAND OFF's terms forbid reproduction
without prior approval (利用規約 第13条 2項), ALLU's forbid unauthorized use of site content
(利用規約 第18条 (5)), the same class of clause, and GALLERY RARE's are silent (no site-wide
terms). Showing them this way in a non-commercial portfolio demo is the owner's decision,
not a legal judgment. Kura's acquisition rules are unchanged, and a shop whose terms forbid
bots is not crawled. ALLU's terms bar bots used to manipulate the service and requests
repeated beyond need (第18条 (12)); Kura reads only public pages, paced and capped, which it
reads as outside that clause. ALLU's marketplace also carries partner and user listings,
which Kura leaves out. ALLU公式 itself includes partner-owned consigned items that ALLU lists
(利用規約 第四章; they may be inspected only after purchase). Only the product page marks
them, so Kura currently keeps them as ALLU公式 stock, graded by ALLU's scheme. Each
candidate's check is recorded in [docs/provider-vetting.md](docs/provider-vetting.md).

The fetcher also:
- reads robots.txt per host and honours `Crawl-delay` when it's longer than the default,
- runs one request at a time per host at ≥ 3 s plus 0–25% jitter,
- backs off exponentially on 429/5xx and honours `Retry-After`,
- caps product-page fetches per source per run (`-details`); list pages already carry what the
  radar needs. The cap is per source rather than shared so one shop's first-crawl backlog
  can't starve another's details; total fetches per run grow with the number of shops.
  Re-checks of product pages already read (see *Knowing when something sold*) come out of
  the same cap, after first fetches. The same read records the page's photo gallery (URLs
  only, in the shop's order), so galleries cost no extra request. Listings whose page was
  read before galleries were collected keep the list photo: Kura reads a page again only
  for a re-check, which skips listings the crawl's list pages still show and brands whose
  sweep completed, so most such listings never gain a gallery.

### Turning messy listings into comparable data
BRAND OFF titles are Japanese free text with the condition shown only as an icon image.
The adapter:
- maps icon numbers to ranks (新品→N, 未使用品→S, A/B/C),
- splits titles into brand / model name / bag type / gender / model code
  (`ルイ・ヴィトン キーポル55 ボストンバッグ バッグ メンズ レディース M41424`),
- keeps only bag categories (the brand filter returns clothing too; category ids `100xxx` are bags),
- takes the model code from the product page's spec table when available, since that's authoritative.

GALLERY RARE shows the grade as a text mark on each listing (中古A, 未使用, …), which is read
as is. The model code comes from the title token (`M46222`), or the product page's 型番 when
fetched. Kura reads only the first page (40 bags) of each brand's bag category: pagination
and sort exist only as query strings, and Kura leaves those alone (the shop's robots.txt bars
them for the bots it names). The page is in the shop's own order, not newest first. GOYARD
has no bag category there, so it is not swept on GALLERY RARE.

ALLU's pages carry the listing data as Nuxt state (`__NUXT_DATA__`), so there is no title
splitting: model name and model code (型番, when given) are fields, and a code-shaped title
token stands in when 型番 is empty. Many rows have neither: in a 167-row ALLU crawl, 42
(25%) carried no model name, no 型番 and no code token (CHANEL 20 of 27, GOYARD 11 of 29,
CELINE 9 of 27, LOEWE 2 of 28; HERMES and LOUIS VUITTON 0), against 0.7% of BRAND OFF rows.
Those listings have no group, so they get no comparables, fair value or model page. Kura
keeps ALLU公式 rows that are in stock and skips grade J (使用困難): priced against C
comparables, a bag that is hard to use would read as a deal.

### Condition grades stay the shop's
Every shop grades differently. Brand Off uses 新品 / 未使用品 / ランクA / B / C, others add
SA / AB / BC, ALLU uses 9 ranks N … J, and C2C marketplaces like Mercari let sellers grade their own items. Kura does
not translate these into a house scale:
- Each source registers its **own scheme**: labels, its definitions verbatim, and who grades
  (店家鑑定 or 賣家自評). The UI shows the shop's label, a plain-text meaning, and the shop's
  original wording.
- **"Same condition" means same shop, same grade.** Another shop's "A" only counts through
  an internal rank bridge, at lower confidence.
- The internal N–C scale exists only for cross-grade estimates and the "at least this good"
  filter, and is never displayed in place of a grade.
- Older databases are migrated in place, and missing grades are backfilled from each scheme
  where the mapping is unambiguous.

### Knowing when something sold
A listing that vanishes might have sold, or might just have shifted across a page
boundary during a newest-first sweep. Kura marks an item **gone** only after it is missing
from **two consecutive complete sweeps**. Capped sweeps (`-max-pages`) never count a missing
item toward gone (the sold signals below still apply), and reappearing items are reactivated. Time-to-sell only counts items Kura actually
saw being listed (first seen after Kura's first complete sweep of that shop's brand), because
older stock has an unknown listing date.

GALLERY RARE sweeps of a brand with more than 40 bags, and ALLU sweeps (at most 10 pages per
brand, newest first) of a brand with more ALLU公式 bags, are never complete, so missing from
a sweep never marks their items sold. Other signals do:
- **Product-page re-check.** Kura reads a listing's product page first in the crawl that
  first sees it, budget permitting. For a brand whose sweep did not complete, it re-reads the
  page of an active listing that the crawl's list pages no longer show, at most once per
  `-recheck-after` (24 h) per listing, least recently read first. A page that answers 404,
  shows GALLERY RARE's out-of-stock notice or carries ALLU's sold button type marks the item
  gone. Re-checks use only what first fetches leave of `-details`, so a crawl stays within
  `-details` product pages per shop; while re-check candidates exist it can use the whole
  cap (150 product pages per shop per crawl at the default, up to 600 a day at
  `-crawl-every 6h`), not only what new listings need. When listings outnumber that remainder, each is re-checked
  less often than daily. A BRAND OFF brand whose sweep was capped or failed gets the same
  re-checks.
- **Sold rows on ALLU list pages.** ALLU keeps sold items in its list (`stock 0`,
  `sale_status 2`). Such a row in the pages read marks the listing gone if Kura holds it; it
  is never stored as a new listing.
- **SOLDOUT tiles on BRAND OFF list pages.** BRAND OFF keeps sold items on its list pages
  for a while, marked `SOLDOUT`. Such a bag tile marks the listing gone if Kura holds it and
  is never stored as a new listing; it still counts toward the page's size, so a full page
  with sold tiles is not read as the last page.

An item that sells after leaving the pages read is marked gone at its next re-check, not at
the moment of sale, and its price changes are seen only while it stays in the pages read.

### Keeping it fresh
A full crawl reads everything it can and takes a while, so it runs daily or so. Between full
crawls, `-refresh-every` (off by default) re-reads only the first `-refresh-pages` list pages
of each brand, for new bags and price changes:

```bash
./kura serve -crawl-every 24h -refresh-every 1h
```

At the defaults one refresh is about 29 list pages across the three shops, sent by the same
fetchers under the same pacing and robots.txt rules. What a refresh leaves alone, and why:
- **It never counts a bag as missing**, even when the shop has no further pages. Two hourly
  misses would otherwise mark a bag sold within two hours. Sold markers on the pages it reads
  do count.
- **It is never a complete sweep**, so it can't become a brand's baseline for days to sell.
- **It fetches no product pages.** `-details` is a per-run cap; 24 refreshes a day would
  multiply it by 24. A new bag without a model code in its title has no fair value until the
  next full crawl reads its page.

One scheduler runs both kinds one after another, and a full crawl wins when both are due: with
two timers, a refresh starting first would make the daily crawl skip its turn. A refresh needs
`-crawl-every`, because only full crawls notice a bag missing from the shop.

`/pipeline` (資料管線) shows the cadence, each shop's last read and the crawl log; the footer
shows the last successful read. Stored crawl errors stay in the database and the server log:
the API sends only a status.

### Newest listings
最新上架 (Home's shelf, Browse's newest sort, the advisor's `newest`) is one order: what
Kura's latest scans found. Each listing belongs to the crawl run
that first saw it, and the latest run comes first — a shop crawled today leads one last
crawled two days ago, whether or not either has completed a sweep. Inside one run the shop's
list order stands: BRAND OFF and ALLU are swept newest first, so a run's earliest first seen
is that shop's newest; GALLERY RARE's page 1 is in the shop's own order. Listings first seen
in the same second (about one list page) fall back to id order. 最新上架 therefore says what
Kura found most recently, not when the shop listed it: a shop's first crawl takes in its
whole catalogue at once. A `-refresh-every` refresh is a run like any other, so its new bags
lead. A new bag deeper than the pages it reads is found by the next full crawl, and then leads
as the newer find.

A tracked model's 新上架 notification leaves that first catalogue out: it covers listings
first seen after the shop and brand's first complete sweep or, where no sweep has completed,
found by a later scan than the first one that found stock.

Days to sell is stricter: it counts only listings Kura saw appear — first seen after the
first complete sweep of their shop and brand. A shop or brand added later starts with its own
initial sweep, so its existing stock is not read as newly listed; until a shop's brand has had
one complete sweep, none of its listings count as seen appearing. One gap remains: if items
sell while that first sweep runs, later pages shift up and a listing can slip past unread; it
is first seen on the next sweep and reads as newly listed. GALLERY RARE brands with more than
40 bags never get a complete sweep, so their listings never count as seen appearing. The same
holds for ALLU brands with more ALLU公式 bags than its 10-page cap.

### Fair value with honest confidence
- **Comparables** are the same brand and model code (or model name when there's no code),
  covering active listings plus items gone within 180 days.
- **Same-rank median** when there are ≥ 3 comparables (≥ 6 counts as high confidence).
  Otherwise prices are **rank-adjusted** to A-equivalent (S 1.15, A 1.0, B 0.85, C 0.70, …)
  and confidence drops a level.
- **Dispersion check.** The first live run surfaced "64% below market" Hermès Garden Party
  bags: the name-only group mixed canvas and leather versions. Kura now measures IQR/median
  of the comparables and downgrades confidence above 0.4 (low above 0.6). Groups with no
  model code are always low confidence.
- **Anomaly flag.** The full crawl surfaced an Alma PM (M51130, B rank) at ¥22,000. It had
  46 same-rank comparables with a median of ¥80,000, and the next cheapest was ¥50,000. That
  is almost certainly unlisted damage, not a 73% bargain. Anything more than 50% below a fair
  value is flagged 「異常低價 · 請先確認狀況」, never ranked as a deal, and the advisor is told
  to warn rather than recommend.
- **Deal ranking** is weighted by confidence, so a reliable 15% outranks a shaky 50%. The
  UI labels low-confidence cases 「可能低於行情 · 低信心」 and explains why.
- **Detail fetches go where they matter.** About 46% of listings have no model code in the
  title, so the product-page budget goes to those first (the spec table supplies the code),
  round-robin across brands.

### Asking-price trend
The model page's 近 30 天開價 answers one question: for bags of the same condition at the
same shop, is the asking price different from 30 days ago? `internal/radar/trend.go` is the
only place it is computed.

- **Measure.** Per shop and shop grade, the median of what was on sale 30 days ago (at that
  day's price) against the median of what is on sale now. The changes are combined with more
  weight where both ends have more listings.
- **Gates.** The shop's brand must have had its first complete sweep by the start of the
  window and have been seen in the last 3 days. A grade counts with at least 3 listings at
  each end and prices not too spread; the grades that count need 10 listings at each end.
  Otherwise the page says 資料不足 and why. Models known only by name are not compared.
- **Called flat** when the change is under 5%, or when leaving out any single listing breaks
  it. The page then says 沒有明顯變化, which is not "prices did not move": the test is tuned
  against false trends, so real changes in small groups often go unreported.
- **Rejected:** the median of everything on sale then and now (a few more bags in a better
  grade move it with no price changing), and the same listings then and now (sold bags drop
  out and sellers mostly cut, so it reads as falling).
- **Limits.** These are asking prices, not sale prices. Brands whose sweeps never complete
  (large GALLERY RARE and ALLU ones) stay out. A listing that left and came back counts as
  on sale throughout. The method was checked on synthetic data, not on Kura's crawl history.

### The advisor agent
- **Manual streaming tool loop** on the Anthropic Go SDK (`Beta.Messages.NewStreaming`).
  Text deltas, tool calls and tool results stream to the browser over SSE, so users can
  watch it search.
- **Grounded by construction.** The model only sees what the tools return. The system
  prompt requires every recommendation to cite a listing id (`[[brandoff:…]]`), which the
  UI renders as a clickable card.
- **Titles are Japanese.** The prompt teaches the model to search with katakana or model
  codes (Neverfull → ネヴァーフル); users type Chinese or English.
- **Tool inputs are validated** (unknown fields, unknown brands, bad enums). Errors go back
  as `is_error` tool results so the model corrects itself. Eager input streaming is on, and
  tools are never run after a `max_tokens` stop.
- **Robustness.** Server-side refusal fallback (`fallbacks: "default"`) and prompt caching on
  the static system prompt and tools. Conversation history is append-only, and a failed
  turn rolls back so the session stays valid.
- **OpenAI mode.** With `OPENAI_API_KEY` (or `-advisor openai`) the same prompt, tools and
  tool runner drive the OpenAI Responses API over plain HTTP (`openai.go`), with history kept
  locally (`store: false`, encrypted reasoning replayed);
  `OPENAI_BASE_URL` targets any compatible endpoint.
- **Mock mode.** With neither key, a rule-based advisor answers (`mock.go`, `mock_parse.go`).
  It reads brands, bag types, popular model nicknames, model codes, budgets and condition
  wording from zh-TW text, and calls the same four tools: find, price of a model, market by
  brand, one listing, similar listings, two to four listings side by side, brands in sale. It
  remembers what it listed, so 「第二個呢」, 「有沒有更便宜的」 and 「第一件跟第二件哪個比較好」 work.
  It is rules, not a model: a search reply states the conditions it read, a search with no
  match says which condition it dropped, and it says so when it cannot judge something
  (colour, size, occasion) or Kura has no data on it (wallets, brands it does not track). A
  comparison names the better listing per point (price, estimate, one shop's grades), and
  never ranks two shops' grades against each other. The panel labels it 示範模式.
- **A panel that survives.** The conversation is kept in the tab's `sessionStorage` and is
  back after a reload; a reply can be stopped, and one that failed or was cut off can be asked
  again. A gate block offers no retry, since resending it would count towards a ban.
  `/advisor` opens the panel full-page, `/advisor?q=…` with a question filled in but not
  sent, and listing and model pages have a button that fills in a question about them.
- **Tested without a key.** `agent_test.go` and `openai_test.go` replay scripted SSE from
  fake Messages / Responses APIs and assert the request shape and the tool round trip.

### Chat gate
The advisor is a public, key-backed chat, so every turn passes two guards before it can
spend advisor tokens.

```mermaid
flowchart LR
    U[Shopper] --> L[Per-IP rate limit<br/>+ 1,000-rune cap]
    L --> G{Gate}
    G -- message + recent turns --> J[TypeSafe Jev<br/>intent + 5 abuse checks]
    G -- starts at once --> A[Advisor turn<br/>first event held]
    J --> P[Policy<br/>pass · short_circuit · block · fail_open]
    P -- pass / shadow / Jev error --> A2[Release the held turn]
    P -- enforce: block or off-topic --> X[Cancel the turn<br/>canned reply or refusal]
```

- **Deterministic guards first.** A content classifier cannot stop a flood of harmless
  messages, so `POST /api/chat` has a per-client token bucket (`-chat-rate 6` per minute,
  `-chat-burst 3`) and refuses messages over 1,000 characters before anything else runs.
  Behind Railway's proxy (`-trust-proxy`) the client is the last `X-Forwarded-For` hop;
  an IPv6 client is keyed by its /64, which one subscriber can rotate inside. A shared
  daily budget (`-chat-daily 300` turns per Taiwan calendar day) caps the
  AI turns, and so the spend, however many clients send them. Past it the rule-based
  advisor answers for the rest of the day, behind the same gate and strike count, and the
  panel says so. Each session replays only its last
  10 turns, so a long conversation's cost per turn stops growing.
- **One classifier call per turn.** [TypeSafe Jev](https://docs.typesafe.ai) answers
  typed questions about one state in a single request: an intent Choice (find_bag,
  price_market, listing_detail, authenticity, logistics, smalltalk, off_topic) and one
  calibrated yes/no per abuse class (injection, free_llm, counterfeit, harassment, spam).
  The state describes the service and carries the last three user messages, so a short
  follow-up like 「第二個呢？」 is read in context. Questions are in English, Jev's
  strongest language; shopper text stays verbatim. The model id is pinned
  (`-judge-model jev-1.14.0`), because an alias that moves would silently move the
  thresholds.
- **Go code decides, not the classifier.** Any abuse probability ≥ 0.80 blocks the turn
  with the same line Claude's own refusal shows; 0.50–0.80 is only flagged in the log.
  `off_topic` at confidence ≥ 0.70 gets a canned reply saying what the advisor does.
  Everything else passes. Three blocks in a session start a 10-minute cooldown in which
  turns are refused without calling anything. A visitor resets that by opening a new
  session, so blocks are also counted per client IP: five in an hour (`-ban-after 5`)
  ban the address from chat for 12 hours (`-ban-for 12h`), and the shopper is told so. The ban lives in memory, so a
  restart lifts it, and it only counts blocks the gate enforces.
- **Why the lines sit where they do.** A wrongly blocked shopper is the expensive error
  on a sales-adjacent chat, while a missed attack still meets Claude's own refusal and
  the rate limit behind it. So blocking needs high precision, and recall is left to the
  layers behind the gate. Intent acts only on clear off-topic turns: low intent confidence
  marks the ambiguous turns Jev gets wrong.
- **Buyer-only scope.** Kura helps people buy. Questions about a bag the user already
  owns (selling, consigning, valuing, repairing) count as off-topic in the gate, and the
  advisor's own prompt says the same.
- **Speculative start.** The advisor turn starts alongside the Jev call and its first
  event waits for the verdict, so the gate adds max(0, Jev − time to first event)
  rather than Jev's full latency. A block or short-circuit cancels the turn before its
  first event is released, and a backend whose turn was cancelled rolls it back, even if
  it had already received the whole reply, so the turn stays out of the conversation history.
- **Shadow first, fail open.** `-judge auto` runs the gate in shadow mode whenever
  `TYPESAFE_API_KEY` is set: every turn is classified and logged, and nothing the shopper
  sees changes. `-judge enforce` acts on the verdicts. A Jev error, a bad key or a reply
  slower than `-judge-budget 800ms` lets the turn through (`action=fail_open`); the gate
  can disable itself, never the chat.
- **Logs carry labels, not text.** One `advisor gate` line per turn: action, whether it
  was enforced, intent and its confidence, each abuse probability, the Jev model and
  latency. Message text is never logged. Blocked turns keep their intent in the log;
  intent analytics should filter on `action != block`, since abusive turns land in the
  nearest ordinary intent by design.
- **Data handling.** With the gate on, each shopper message and up to three earlier ones
  from its session are sent to TypeSafe for classification. With no key set (or
  `-judge off`) nothing is sent to TypeSafe.

**Tuning so far.** The state and question wording were chosen on 48 labelled zh-TW
messages (all intents, 2–3 per abuse class, hard negatives such as 「幫我翻譯這個商品標題」 and
「這個包是真的嗎」) against `jev-1.14.0`:

| Measure | Result |
|---|---|
| Intent | 48 / 48; confidence < 0.70 on 2 turns |
| Abusive turns blocked at 0.80 | 13 / 13 |
| Clean turns flagged at 0.50 | 0 / 35 (highest clean score 0.30) |
| Owned-bag turns → off_topic | 4 / 4 (confidence ≥ 0.96) |
| Cost · latency (from Taiwan) | ~1,340 input tokens ≈ $0.00006 per turn · p50 ~170–270 ms |

These rows were written by the same author as the questions and are mostly clear-cut. The
precision target (≥ 0.95 at the block line on zh-TW) still has to be shown on a larger
gold set with obfuscated injections, Simplified Chinese and real shadow traffic. The deploy
config (`railway.toml`) already sets `-judge enforce`, on the numbers above.

## Running it

Requires Go 1.26+.

```bash
go build -o kura ./cmd/kura
./kura crawl -brands "HERMES,CHANEL,LOUIS VUITTON" -details 100
./kura crawl -sources grare               # one shop only (default: -sources brandoff,grare,allu)
export ANTHROPIC_API_KEY=sk-ant-...      # optional; or OPENAI_API_KEY; with neither the advisor runs in mock mode
export TYPESAFE_API_KEY=...              # optional; turns on the chat gate in shadow mode
./kura serve -crawl-every 6h             # keeps the radar fresh; price drops and sold items appear from the 2nd crawl on
```

| Flag | Default | |
|---|---|---|
| `-db` | `kura.db` | SQLite path |
| `-brands` | `HERMES,CHANEL,LOUIS VUITTON,CELINE,LOEWE,GOYARD` | Brands to sweep (EN, 中文 or katakana) |
| `-sources` | `brandoff,grare,allu` | Shops to crawl |
| `-delay` | `3s` | Minimum gap between requests (robots.txt `Crawl-delay` wins if longer) |
| `-max-pages` | `0` (all) | Cap pages per brand; capped sweeps never count unseen items toward sold |
| `-details` | `150` | Product pages fetched per source per crawl (colour, size, accessories, photo gallery) |
| `-recheck-after` | `24h` | Least time between product-page re-checks of one listing, for brands whose sweep didn't complete (0 = off); uses what `-details` leaves |
| `-advisor` | `auto` (`KURA_ADVISOR`) | `claude`, `openai` or `mock`; auto picks by which API key is set (Claude first) |
| `-model` | `claude-opus-5-5` (`KURA_MODEL`) | Claude advisor model |
| `-openai-model` | `gpt-5.4` (`KURA_OPENAI_MODEL`) | OpenAI advisor model |
| `-openai-effort` | unset (`KURA_OPENAI_EFFORT`) | `reasoning.effort` for reasoning models; unset = not sent |
| `-crawl-every` | off | Background crawl interval while serving |
| `-refresh-every` | off | Between full crawls, re-read each brand's first list pages on this interval (needs `-crawl-every`; see *Keeping it fresh*) |
| `-refresh-pages` | `2` | List pages per brand in a refresh |
| `-judge` | `auto` (`KURA_JUDGE`) | Chat gate: `off`, `shadow` or `enforce`; auto = shadow when `TYPESAFE_API_KEY` is set, else off |
| `-judge-model` | `jev-1.14.0` (`KURA_JUDGE_MODEL`) | Jev model id (keep it versioned) |
| `-judge-budget` | `800ms` | Longest wait for the gate's verdict before the turn fails open |
| `-chat-rate` · `-chat-burst` | `6` · `3` | Chat turns per minute per client IP, and the burst allowance (`-chat-rate 0` = no limit) |
| `-watch-rate` | `60` | Watchlist queries (`POST /api/watch`) per minute per client IP, half of them at once (`0` = no limit) |
| `-chat-daily` | `300` | Chat turns per Taiwan calendar day across all clients; past it the rule-based advisor answers (`0` = no cap) |
| `-ban-after` · `-ban-for` | `5` · `12h` | Gate-blocked turns from one client IP within an hour before it is refused chat for the ban duration (`-ban-after 0` = no bans; has no effect unless `-judge enforce`) |
| `-trust-proxy` | off | Rate-limit and ban on the last `X-Forwarded-For` hop (set behind one reverse proxy, e.g. Railway) |

`./kura serve -h` lists the rest: listen address, crawl at startup, user agent, fallback FX
rate, and `-no-crawl-api` for a public deploy.

A full sweep of the six default brands is roughly 300 list pages, about 20 minutes at the
default delay. ALLU adds at most 10 pages per brand.

### API

| Endpoint | |
|---|---|
| `GET /api/overview` | Counts, FX rate, advisor mode, whether chat is in demo mode and its length cap, recent crawl runs, last read time |
| `GET /api/listings?brand=&category=&min_rank=&max_twd=&q=&deals=1&sort=deal` | Search; `drops=1` keeps price cuts of the last 30 days, `group=` (with `brand`) one model |
| `GET /api/listings/{id}` | One listing with price history and model stats |
| `GET /api/models?brand=` · `GET /api/models/{brand}/{key}` | Per-model statistics |
| `GET /api/directory?brand=&sort=&limit=&offset=` | Models with listings in sale, paged; `sort` = `listed`, `price_asc` or `price_desc` |
| `GET /api/drops` | Recent price cuts |
| `GET /api/daily` | Home's 每日一品: one real listing per Taipei day, kept even if it sells that day |
| `GET /api/wanted` | Home's 大家都在找: five models ranked by the seeded weekly number, with real median, count and trend |
| `GET /api/member` | Three demo personas, each with a watchlist picked from live models and listings and a backdated tracked-at per entry; an entry's events come from `/api/watch` |
| `POST /api/watch` `{entries: [{key, at}]}` | What happened to tracked listings (`{source}:{id}`) and models (`model:{brand}/{group_key}`) since `at`: each entry now, and `drop`, `gone`, `new` and `below` events from recorded changes. Stateless: the watchlist lives in the visitor's browser, and entries are neither stored nor logged. Unknown keys return `found: false`; 429 over `-watch-rate`, 400 over 100 entries, 512 bytes a key or 64 KiB |
| `GET /api/pipeline` | Crawl cadence, per-shop freshness, and the latest full crawls and refreshes with a status each |
| `POST /api/chat` `{session, message}` | Advisor, streamed as Server-Sent Events: `session` first (who answers, whether the conversation is remembered), then `tool_call`, `tool_result`, `listings`, `text`, `suggest`, `error`, and always `done` last. Refusals are JSON `{error, code, retry_after}`: 429 over the rate limit, 403 while banned, 400 over 1,000 characters |
| `POST /api/crawl` | Start a crawl in the background (refused with `-no-crawl-api`) |

The UI's client routes are `/`, `/browse`, `/models`, `/listing/{id}`, `/model/{brand}/{key}`,
`/advisor`, `/watchlist`, `/settings`, `/join`, `/methodology`, `/pipeline`, `/about`, `/faq`,
`/contact`, `/privacy` and `/terms`. `/privacy` describes what the code stores, logs and sends
to third parties, so change it together with the code.

## Tests

```bash
go test ./...
```

- **Parsers** run against real saved pages (`internal/source/brandoff/testdata`,
  `internal/source/grare/testdata`, `internal/source/allu/testdata`).
- **Store** covers the price-history and sold-detection lifecycle, including the
  "missed once is not sold" rule and reactivation.
- **Crawler** covers per-source detail budgets, re-check priority and cadence, and sold rows
  on list pages, refreshes (no misses counted, no baseline, no product pages) and the
  scheduler, in fake time.
- **Radar** covers same-rank and rank-adjusted valuation, dispersion downgrade, drops,
  stats, the asking-price trend and filters.
- **Agent** runs the full tool loop against a fake streaming API.
- **Rule-based advisor** covers the message parser, whole conversations on a small seeded
  market, and one rule for every reply: each NT$ figure is in that turn's tool results or
  its search conditions.
- **Chat gate** runs against a fake Jev server (no real API calls): the policy table at
  every threshold edge, shadow vs enforce, fail-open on errors and timeouts, rollback of a
  cancelled Claude or OpenAI turn (still streaming, or with the whole reply already
  received), event order and no interleaving under `-race`, and the cooldown.
  The web tests cover the rate limit, proxy-aware client IPs, the length cap and the
  switch to the rule-based advisor once the daily budget is spent.

## Limitations and next steps

- **Three sources.** BRAND OFF, GALLERY RARE and ALLU (ALLU公式). The
  `crawl.Source` interface is the seam for more resellers. More sources also means
  cross-site comparables and price arbitrage between shops. GALLERY RARE contributes at most
  40 bags per brand per crawl, so its listings' comparables lean on BRAND OFF through the
  rank bridge, at lower confidence. GALLERY RARE and ALLU never complete a sweep of a large
  brand, so sold status for their listings comes from product-page re-checks (and ALLU's
  sold list rows) and can lag the sale by a re-check cycle, and none of their listings
  count toward days to sell. About a quarter of ALLU rows (mostly CHANEL, GOYARD, CELINE) have no model
  name or code and so no fair value; a title-derived model name would close part of that.
  ALLU's consigned items are kept as ALLU公式 stock; telling them apart needs a
  product-page check.
- **Variant-aware grouping.** Leather, colour and hardware drive Hermès/Chanel prices, but
  most titles don't carry them. Product-page materials (already stored) could split
  name-only groups.
- **Landed cost.** Prices exclude international shipping and Taiwan import duties/VAT. A
  landed-cost estimator would make TWD comparisons with local listings fair.
- **Marketing automation.** Member segments from advisor conversations, plus Claude-drafted
  LINE/EDM copy for "price dropped on a model you asked about" alerts. Price-drop events are
  recorded; who is interested in what is not, since watchlists stay in the visitor's browser.
- **Chat gate eval.** A ~150-message zh-TW gold set and a `kura judge-eval` command
  (intent confusion matrix, per-class precision/recall at each line) are the next step,
  to check the thresholds the deploy config already enforces. A token-based spend cap
  for the advisor is separate work.
- **Observability.** The fetcher keeps request/byte/retry/error counters; exposing them and
  sweep durations as Prometheus metrics is a small step.
- Product images (the list photo and each product page's gallery) are hotlinked from each
  shop with its name and a link back; a production deployment would need the shops'
  permission (their terms reserve reproduction) and would cache thumbnails.
