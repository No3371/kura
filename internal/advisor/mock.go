package advisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
)

// Mock is the rule-based advisor: no model, only the parsing in mock_parse.go
// and the same tools the AI backends call. It answers when no API key is
// configured, and stands in once the day's AI turns are spent (see Switch).
// Every price and count in a reply comes from a tool result of that turn. The
// panel says when it is the one answering, so replies do not.
type Mock struct {
	Tools *Tools

	sessions sessionStore[mockMemo]
}

func (m *Mock) Mode() string { return "mock" }

func (m *Mock) remembers(session string) bool { return m.sessions.has(session) }

// mockMemo is what a follow-up can refer back to.
type mockMemo struct {
	Query searchInput // filters of the last search
	Shown []string    // listing ids of the last list, in order
	Seen  []string    // every id shown for Query, for 「還有嗎」
	Focus string      // the listing last talked about, for 「這件」
}

const (
	mockShown = 4  // listings per reply: the panel draws at most four figures
	mockPage  = 10 // the search tool's own limit
	// nearBand matches the listing badge's 接近行情 (card.js NEAR_BAND), which
	// the panel draws beside the reply.
	nearBand = 0.03
)

// Remember records the listings another backend just showed in this session.
// An empty ids still marks the session as held.
func (m *Mock) Remember(session string, ids []string) {
	s := m.sessions.get(session)
	s.mu.Lock()
	defer s.mu.Unlock()
	var shown []string
	for _, id := range ids {
		if !slices.Contains(shown, id) {
			shown = append(shown, id)
		}
	}
	mem := mockMemo{Shown: shown, Seen: shown}
	if len(shown) == 0 && len(s.messages) > 0 {
		mem = s.messages[len(s.messages)-1]
	}
	if len(shown) == 1 {
		mem.Focus = shown[0]
	}
	start := len(s.messages)
	s.messages = append(s.messages, mem)
	s.commit(start)
}

func (m *Mock) Chat(ctx context.Context, sessionID, msg string, emit func(Event)) error {
	s := m.sessions.get(sessionID)
	if !s.lock(ctx) {
		return retryErr("這個對話還在回覆上一則訊息，請稍候", nil)
	}
	defer s.mu.Unlock()

	t := &mockTurn{ctx: ctx, tools: m.Tools, emit: emit}
	if n := len(s.messages); n > 0 {
		t.mem, t.held = s.messages[n-1], true
	}
	q := parseMock(msg, t.knownCode)
	if q.Yen {
		t.yen = [2]int64{q.Min, q.Max}
		q.Min, q.Max = m.Tools.FX.TWD(q.Min), m.Tools.FX.TWD(q.Max)
	}
	r, err := t.answer(q)
	if err != nil {
		return err
	}
	// Said first: the list below it leaves something out.
	if s := untrackedLine(q); s != "" && !slices.Contains(r.text, s) {
		r.text = append([]string{s}, r.text...)
	}
	// A question about shipping inside a search still gets its answer.
	if q.Logistics && !slices.Contains(r.text, shipText) {
		r.add(shipText)
	}
	if len(r.items) > 0 {
		emit(Event{Type: "listings", Listings: r.items})
	}
	emit(Event{Type: "text", Text: strings.Join(r.text, "\n\n")})
	if len(r.prompts) > 0 {
		emit(Event{Type: "suggest", Prompts: r.prompts})
	}
	// A stopped or gate-blocked turn leaves no trace, as with the AI backends.
	if err := ctx.Err(); err != nil {
		return err
	}
	start := len(s.messages)
	s.messages = append(s.messages, t.mem)
	s.commit(start)
	return nil
}

// reply is one answer: paragraphs (or lists) of the panel's markdown subset,
// the listings they cite, and follow-ups to offer.
type reply struct {
	text    []string
	items   []radar.Item
	prompts []string
}

func (r *reply) add(lines ...string) {
	for _, l := range lines {
		if l != "" {
			r.text = append(r.text, l)
		}
	}
}

type mockTurn struct {
	ctx   context.Context
	tools *Tools
	emit  func(Event)
	mem   mockMemo // read as the last turn's, left as this turn's
	held  bool     // an earlier turn exists
	yen   [2]int64 // the amounts as written, when in yen
}

// run makes one tool call, as an AI backend would, and decodes its JSON.
func (t *mockTurn) run(name string, in, out any) (ToolResult, error) {
	if err := t.ctx.Err(); err != nil {
		return ToolResult{}, err
	}
	raw := marshal(in)
	t.emit(Event{Type: "tool_call", Tool: name, Input: raw})
	res, err := t.tools.Run(name, raw)
	if err != nil {
		t.emit(Event{Type: "tool_result", Tool: name, Summary: err.Error(), IsError: true})
		return res, err
	}
	t.emit(Event{Type: "tool_result", Tool: name, Summary: res.Summary})
	if out != nil {
		err = json.Unmarshal([]byte(res.JSON), out)
	}
	return res, err
}

func (t *mockTurn) knownCode(code string) bool { return t.codeBrand(code) != "" }

// codeBrand is the brand a model code was ever listed under, or "". A lookup
// to read the message with, not an answer, so it shows no step.
func (t *mockTurn) codeBrand(code string) string {
	items, _ := t.tools.Radar.Search(radar.Filter{ModelCode: code, IncludeGone: true, Limit: 1})
	if len(items) == 0 {
		return ""
	}
	return items[0].Brand
}

// Prompts the panel itself opens with; offered again when a reply leaves
// nothing to follow up on.
var introPrompts = []string{"預算 8 萬，通勤可放 A4 的 LV 托特包", "香奈兒菱格紋鏈條包的行情"}

const (
	authText = "Kura 不提供真偽鑑定，真偽與商品狀況以店家說明為準。每件商品頁都附店家的等級與連結，購買前可以直接向店家確認。"
	shipText = "價格未含國際運費與進口稅費，實際金額要看寄送方式和報關結果，Kura 沒有這些資料。Kura 不販售商品，購買、付款與寄送都在店家的商品頁完成。"
	ownText  = "Kura 只協助找包，不替已經擁有的包估價、寄賣或維修。想找新的包，可以告訴我預算和喜歡的牌子。"
	hiText   = "你好。告訴我品牌、包型、型號、預算或成色，我會搜尋目前的在售商品，也可以查某個型號的行情，或看某一件的細節。"
	byeText  = "不客氣。想再找的時候，告訴我品牌、包型、型號、預算或成色就可以。"
	hmmText  = "這句話我沒有讀懂。示範模式依規則搜尋，只認得品牌、包型、型號或編號、預算和成色。"
)

type mockIntent string

const (
	askOwned     mockIntent = "owned"
	askUntracked mockIntent = "untracked"
	askCompare   mockIntent = "compare"
	askBrands    mockIntent = "brands"
	askListing   mockIntent = "listing"
	askSimilar   mockIntent = "similar"
	askFollow    mockIntent = "follow-up"
	askAdjust    mockIntent = "adjust"
	askAuth      mockIntent = "authenticity"
	askLogistics mockIntent = "logistics"
	askPrice     mockIntent = "price"
	askMarket    mockIntent = "market"
	askFind      mockIntent = "find"
	askHello     mockIntent = "hello"
	askUnclear   mockIntent = "unclear"
)

// intent decides what a message asks for; the first match wins. held says an
// earlier turn exists to refer back to.
func (q mockQuery) intent(mem mockMemo, held bool) mockIntent {
	pointed := q.ID != "" || held && (q.Nth != 0 || q.This || q.Vague || q.ThisModel || !q.hasFilter())
	modelAtHand := q.hasModel() || held && q.Brand == "" && q.Category == "" && q.Max == 0 &&
		(mem.Focus != "" || mem.Query.ModelCode != "" || len(mem.Query.Keywords) > 0)
	switch {
	case q.Owned && q.ID == "":
		return askOwned
	case q.untracked():
		return askUntracked
	case q.compares(mem, held):
		return askCompare
	case q.ID != "" && !q.Similar && !q.Cheaper:
		return askListing
	case (q.Similar || q.ID != "") && pointed:
		return askSimilar
	case q.Nth != 0 && (held || !q.hasFilter()), held && (q.This || q.Vague && !q.hasFilter()):
		return askFollow
	case q.WhichBrands:
		return askBrands
	case held && (q.Cheaper || q.Dearer || q.Better || q.More):
		return askAdjust
	case q.Authentic:
		return askAuth
	case q.Logistics && !q.hasFilter():
		return askLogistics
	case q.Price && modelAtHand:
		return askPrice
	case q.Price && q.Category == "" && q.Min == 0 && q.Max == 0 && q.MinRank == "" && !q.Deals && q.Sort == "":
		return askMarket
	case q.hasFilter(), q.Cheaper, q.Better, q.Recommend, held && q.ThisModel:
		return askFind
	case q.Hello, q.Thanks:
		return askHello
	}
	return askUnclear
}

// untracked reports a message about something Kura has no data on, rather than
// one that only mentions it beside a bag it could look for.
func (q mockQuery) untracked() bool {
	if q.ID != "" || q.Nth != 0 {
		return false
	}
	return len(q.NotBrands) > 0 && q.Brand == "" && !q.hasModel() ||
		len(q.NotBags) > 0 && q.Category == "" && !q.hasModel()
}

// compares reports a question about two or more listings: named by id or by
// place in the last list, 「這件」 beside another, or, with none named, the
// whole of a list short enough to be what 「哪一件比較好」 means.
func (q mockQuery) compares(mem mockMemo, held bool) bool {
	switch {
	case q.Similar || q.Cheaper:
		return false
	case len(q.IDs) > 1, len(q.Nths) > 1:
		return true
	case !q.Compare || !held:
		return false
	case q.Nth != 0 || q.ID != "":
		return mem.Focus != "" && (q.This || q.Vague)
	}
	return !q.hasFilter() && !q.This && !q.Better && len(mem.Shown) > 1
}

func (t *mockTurn) answer(q mockQuery) (reply, error) {
	fixed := func(text ...string) (reply, error) { return reply{text: text, prompts: introPrompts}, nil }
	switch q.intent(t.mem, t.held) {
	case askOwned:
		return fixed(ownText)
	case askUntracked:
		return t.untracked(q)
	case askCompare:
		return t.compare(q)
	case askBrands:
		return t.brands(q)
	case askListing:
		return t.listing(q.ID, q)
	case askSimilar:
		id, ask := t.target(q)
		if id == "" {
			return ask, nil
		}
		return t.similar(id, q)
	case askFollow:
		id, ask := t.target(q)
		if id == "" {
			if q.Authentic {
				ask.add(authText)
			}
			return ask, nil
		}
		return t.listing(id, q)
	case askAdjust:
		return t.adjust(q)
	case askAuth:
		return fixed(authText)
	case askLogistics:
		return fixed(shipText, t.fxRate()+"。")
	case askPrice:
		return t.price(q)
	case askMarket:
		return t.market(q)
	case askFind:
		if q.Cheaper && q.Sort == "" {
			q.Sort = "price_asc" // nothing shown yet to go below
		}
		if q.Better && q.MinRank == "" {
			q.MinRank = string(listing.RankA) // nor to improve on
		}
		in, carried := t.merge(q)
		return t.find(in, q, findOpts{carried: carried})
	case askHello:
		if q.Thanks && !q.Hello {
			return fixed(byeText)
		}
		return fixed(hiText)
	}
	r := reply{prompts: introPrompts}
	if limits := limitsLine(q); limits != "" {
		r.add(limits, "可以改用品牌、包型、型號或編號、預算和成色來說。")
	} else {
		r.add(hmmText)
	}
	return r, nil
}

// target is the listing a follow-up points at; with "" the reply asks which.
func (t *mockTurn) target(q mockQuery) (string, reply) {
	n := len(t.mem.Shown)
	ask := reply{prompts: introPrompts}
	switch {
	case q.ID != "":
		return q.ID, ask
	case q.Nth != 0 && n == 0:
		ask.add("這段對話裡還沒有列過商品。先告訴我品牌、包型或預算，我來找。")
		return "", ask
	case q.Nth > n:
		ask.add(fmt.Sprintf("剛才只列了 %d 件，請再告訴我是哪一件。", n))
		ask.prompts = []string{"第一件詳細說明"}
		return "", ask
	case q.Nth > 0:
		return t.mem.Shown[q.Nth-1], ask
	case q.Nth < 0:
		return t.mem.Shown[n-1], ask
	case t.mem.Focus != "":
		return t.mem.Focus, ask
	case n == 1:
		return t.mem.Shown[0], ask
	case n > 1:
		ask.add(fmt.Sprintf("剛才列了 %d 件，請告訴我是第幾件，例如「第一件」。", n))
		ask.prompts = []string{"第一件詳細說明"}
		return "", ask
	}
	ask.add("還不知道你說的是哪一件。可以貼上商品頁的網址，或告訴我品牌和包型。")
	return "", ask
}

// base is what a follow-up search starts from: the last search, or, after
// listings another backend showed, the brand and type they share.
func (t *mockTurn) base() searchInput {
	in := t.mem.Query
	in.Sort, in.Limit = "", 0
	if in.Brand != "" || in.Category != "" || in.ModelCode != "" || len(in.Keywords) > 0 ||
		in.MaxPriceTWD > 0 || in.MinPriceTWD > 0 || in.MinRank != "" || in.OnlyDeals {
		return in
	}
	for i, id := range t.mem.Shown {
		it, _, ok := t.tools.Radar.Get(id)
		if !ok {
			continue
		}
		if i == 0 {
			in.Brand, in.Category = it.Brand, it.Category
		}
		if it.Brand != in.Brand {
			in.Brand = ""
		}
		if it.Category != in.Category {
			in.Category = ""
		}
	}
	return in
}

// merge turns a message into a search. One that names no brand and no model,
// or that opens like a change (那…, 換…, 如果…), keeps the last search's other
// filters; naming a brand drops the model that went with the old one.
func (t *mockTurn) merge(q mockQuery) (in searchInput, carried bool) {
	if t.held && (q.Carry || q.Brand == "" && !q.hasModel()) {
		in = t.base()
		if q.ThisModel && t.mem.Focus != "" {
			if it, _, ok := t.tools.Radar.Get(t.mem.Focus); ok {
				in = modelQuery(it)
			}
		}
		carried = in.Brand != "" || in.Category != "" || in.ModelCode != "" || len(in.Keywords) > 0 ||
			in.MaxPriceTWD > 0 || in.MinPriceTWD > 0 || in.MinRank != ""
	}
	if q.AnyBrand || q.Brand != "" && q.Brand != in.Brand {
		in.Brand, in.ModelCode, in.Keywords = "", "", nil
	}
	if q.AnyPrice {
		in.MinPriceTWD, in.MaxPriceTWD = 0, 0
	}
	if q.Brand != "" {
		in.Brand = q.Brand
	}
	if q.hasModel() {
		in.ModelCode, in.Keywords = q.Code, q.Keywords
	}
	if q.Category != "" {
		in.Category = q.Category
	}
	if q.Min > 0 || q.Max > 0 {
		in.MinPriceTWD, in.MaxPriceTWD = q.Min, q.Max
	}
	if q.MinRank != "" || q.AnyRank {
		in.MinRank = q.MinRank
	}
	in.OnlyDeals = in.OnlyDeals || q.Deals
	in.Sort = q.Sort
	return in, carried
}

func modelQuery(it radar.Item) searchInput {
	if it.ModelCode != "" {
		return searchInput{Brand: it.Brand, ModelCode: it.ModelCode}
	}
	return searchInput{Brand: it.Brand, Keywords: []string{it.ModelName}}
}

type findOpts struct {
	carried bool
	exclude []string // ids not to show again
	fixed   string   // the filter the shopper just moved; never relaxed
}

type searchOut struct {
	Total int `json:"total_matches"`
}

func (t *mockTurn) search(in searchInput) ([]radar.Item, int, error) {
	if in.Sort == "" {
		in.Sort = "deal"
	}
	var out searchOut
	res, err := t.run("search_listings", in, &out)
	return res.Listings, out.Total, err
}

// find runs a search and, when it comes back empty, drops one filter at a
// time (condition, type, price) and says which one it dropped.
func (t *mockTurn) find(in searchInput, q mockQuery, o findOpts) (reply, error) {
	in.Limit = mockShown
	if len(o.exclude) > 0 {
		in.Limit = mockPage
	}
	items, total, err := t.search(in)
	if err != nil {
		return reply{}, err
	}
	// 「ラゲージ マイクロ」 as typed may be written differently in a title; its
	// first word is the model line.
	if total == 0 && len(in.Keywords) == 1 {
		if head, _, ok := strings.Cut(in.Keywords[0], " "); ok {
			in.Keywords = []string{head}
			if items, total, err = t.search(in); err != nil {
				return reply{}, err
			}
		}
	}

	var r reply
	carry := ""
	if o.carried {
		carry = "（沿用上一輪的條件）"
	}
	if total == 0 {
		asked := t.conditions(in, q)
		dropped := ""
		for _, step := range []struct {
			name string
			on   bool
			drop func(*searchInput)
		}{
			{"成色", in.MinRank != "", func(x *searchInput) { x.MinRank = "" }},
			{"包型", in.Category != "", func(x *searchInput) { x.Category = "" }},
			{"預算", in.MaxPriceTWD > 0 || in.MinPriceTWD > 0, func(x *searchInput) {
				x.MinPriceTWD, x.MaxPriceTWD, x.Sort = 0, 0, "price_asc"
			}},
		} {
			if !step.on || step.name == o.fixed {
				continue
			}
			try := in
			try.Limit = mockShown
			step.drop(&try)
			if items, total, err = t.search(try); err != nil {
				return reply{}, err
			}
			if total > 0 {
				in, dropped = try, step.name
				break
			}
		}
		if total == 0 {
			// The memo stays: 「第一件」 still means the list already on screen.
			r.add(fmt.Sprintf("照「%s」%s找不到在售商品。", asked, carry), limitsLine(q))
			r.prompts = introPrompts
			return r, nil
		}
		r.add(fmt.Sprintf("照「%s」找不到在售商品。拿掉%s條件後%s", asked, dropped, listHead(in.Sort, total, len(items))))
	} else {
		items = slices.DeleteFunc(items, func(it radar.Item) bool { return slices.Contains(o.exclude, it.ID) })
		if len(items) == 0 {
			reach := "都已經列過了。"
			if total > mockPage {
				reach = fmt.Sprintf("我最多往下看前 %d 件，都已經列過了。加上品牌、包型或預算，可以再縮小範圍。", mockPage)
			}
			r.add(fmt.Sprintf("條件：%s%s。共 %d 件，%s", t.conditions(in, q), carry, total, reach))
			r.prompts = introPrompts
			return r, nil
		}
		items = items[:min(len(items), mockShown)]
		head := listHead(in.Sort, total, len(items))
		if len(o.exclude) > 0 {
			head = fmt.Sprintf("共 %d 件，接著看還沒列過的：", total)
		}
		r.add(fmt.Sprintf("條件：%s%s。%s", t.conditions(in, q), carry, head))
	}
	r.items = items
	r.add(bullets(items), limitsLine(q), otherBrandsLine(q), t.fxLine())
	r.prompts = []string{"第一件詳細說明"}
	if in.Sort != "price_asc" { // already the cheapest first
		r.prompts = append(r.prompts, "有沒有更便宜的")
	}
	if in.MinRank != string(listing.RankNew) {
		r.prompts = append(r.prompts, "成色更好的")
	}
	seen := ids(items)
	if len(o.exclude) > 0 {
		seen = append(slices.Clone(o.exclude), seen...)
	}
	t.mem = mockMemo{Query: in, Shown: ids(items), Seen: seen}
	return r, nil
}

// listHead introduces a list: how many match, in what order, how many follow.
func listHead(sort string, total, shown int) string {
	if total == 1 {
		return "共 1 件："
	}
	order := "依低於行情的幅度排列（估價信心較低的往後排）"
	switch sort {
	case "price_asc":
		order = "價格由低到高"
	case "price_desc":
		order = "價格由高到低"
	case "newest":
		order = "最新上架的在前"
	}
	if total > shown {
		return fmt.Sprintf("共 %d 件，%s，先看這 %d 件：", total, order, shown)
	}
	return fmt.Sprintf("共 %d 件，%s：", total, order)
}

// adjust moves one filter of the last search relative to what it showed.
func (t *mockTurn) adjust(q mockQuery) (reply, error) {
	in, carried := t.merge(q)
	prices := t.shownPrices()
	// After a single listing, 「更便宜」 and 「成色更好」 are about its model and
	// its price; 「還有嗎」 still asks for more of the list it came from.
	if it, _, ok := t.tools.Radar.Get(t.mem.Focus); ok && (!q.More || !carried) {
		prices = []int64{it.PriceTWD}
		if q.Brand == "" && !q.hasModel() {
			in = withFilters(modelQuery(it), q)
		}
	}
	o := findOpts{carried: true}
	switch {
	case q.More:
		o.exclude = append(slices.Clone(t.mem.Seen), t.mem.Shown...)
	case q.Better:
		o.fixed = "成色"
		switch in.MinRank {
		case "":
			in.MinRank = string(listing.RankA)
		case string(listing.RankA):
			in.MinRank = string(listing.RankUnused)
		default:
			in.MinRank = string(listing.RankNew)
		}
	case q.Max > 0 || q.Min > 0:
	case len(prices) == 0:
		if in.Sort == "" {
			in.Sort = "price_asc"
			if q.Dearer {
				in.Sort = "price_desc"
			}
		}
	default:
		o.fixed = "預算"
		if q.Cheaper {
			in.MinPriceTWD, in.MaxPriceTWD = 0, slices.Min(prices)-1
		} else {
			in.MinPriceTWD, in.MaxPriceTWD = slices.Max(prices)+1, 0
		}
	}
	return t.find(in, q, o)
}

// withFilters lays a message's own type, money and condition over in.
func withFilters(in searchInput, q mockQuery) searchInput {
	in.Category, in.MinRank, in.OnlyDeals = q.Category, q.MinRank, q.Deals
	in.MinPriceTWD, in.MaxPriceTWD = q.Min, q.Max
	return in
}

func (t *mockTurn) shownPrices() (ps []int64) {
	for _, id := range t.mem.Shown {
		if it, _, ok := t.tools.Radar.Get(id); ok {
			ps = append(ps, it.PriceTWD)
		}
	}
	return ps
}

// similar lists other listings of the same model, or failing that the same
// brand and type at about the same price.
func (t *mockTurn) similar(id string, q mockQuery) (reply, error) {
	it, _, err := t.get(id)
	if err != nil {
		return t.notFound(id, err)
	}
	// others searches and leaves the listing itself out, of the total too.
	others := func(in searchInput) ([]radar.Item, int, error) {
		in.Limit = mockPage
		items, total, err := t.search(in)
		kept := slices.DeleteFunc(slices.Clone(items), func(x radar.Item) bool { return x.ID == it.ID })
		return kept, total - (len(items) - len(kept)), err
	}
	name := it.ModelName
	if name == "" {
		name = it.Title
	}
	r := reply{prompts: introPrompts}
	head := fmt.Sprintf("和「%s」（%s，NT$%s）", name, gradeZH(it), comma(it.PriceTWD))

	in := withFilters(modelQuery(it), q)
	what := "同型號"
	if q.Cheaper && q.Max == 0 {
		in.MaxPriceTWD, what = it.PriceTWD-1, "同型號、更便宜"
	}
	var items []radar.Item
	var total int
	if in.ModelCode != "" || it.ModelName != "" {
		if items, total, err = others(in); err != nil {
			return reply{}, err
		}
	}
	if len(items) == 0 && !q.Cheaper {
		in = withFilters(searchInput{Brand: it.Brand}, q)
		in.Category = it.Category
		if in.MinPriceTWD == 0 && in.MaxPriceTWD == 0 {
			in.MinPriceTWD, in.MaxPriceTWD = it.PriceTWD*7/10, it.PriceTWD*13/10
		}
		if items, total, err = others(in); err != nil {
			return reply{}, err
		}
		what = fmt.Sprintf("同品牌、%s、%s", listing.CategoryZH(it.Category), rangeZH(in.MinPriceTWD, in.MaxPriceTWD))
		head = "沒有其他同型號的在售商品。" + head
	}
	t.mem.Focus = it.ID
	if len(items) == 0 {
		r.add(fmt.Sprintf("%s%s的在售商品，目前沒有。", head, what), limitsLine(q))
		return r, nil
	}
	items = items[:min(len(items), mockShown)]
	r.add(fmt.Sprintf("%s%s的在售商品，不含這件%s", head, what, listHead("", total, len(items))))
	r.add(bullets(items), limitsLine(q), t.fxLine())
	r.items = items
	r.prompts = []string{"第一件詳細說明", "有沒有更便宜的", "成色更好的"}
	t.mem = mockMemo{Query: in, Shown: ids(items), Seen: append(ids(items), it.ID)}
	return r, nil
}

type listingOut struct {
	Listing compact `json:"listing"`
}

func (t *mockTurn) get(id string) (radar.Item, compact, error) {
	var out listingOut
	res, err := t.run("get_listing", listingInput{id}, &out)
	if err != nil {
		return radar.Item{}, compact{}, err
	}
	return res.Listings[0], out.Listing, nil
}

func (t *mockTurn) notFound(id string, err error) (reply, error) {
	if _, ok := errors.AsType[ErrInvalidInput](err); !ok {
		return reply{}, err
	}
	return reply{text: []string{fmt.Sprintf("找不到商品編號 %s。可能是編號不完整，或 Kura 沒有記錄過這件。", id)}, prompts: introPrompts}, nil
}

var confZH = map[string]string{"high": "高", "medium": "中", "low": "低"}

func (t *mockTurn) listing(id string, q mockQuery) (reply, error) {
	it, c, err := t.get(id)
	if err != nil {
		return t.notFound(id, err)
	}
	sold := it.Status != "active"
	var stats statsOut
	var statItems []radar.Item
	if it.GroupKey != "" {
		res, err := t.run("model_price_stats", modelInput{Brand: it.Brand, GroupKey: it.GroupKey}, &stats)
		if err != nil {
			return reply{}, err
		}
		statItems = res.Listings
	}

	r := reply{items: []radar.Item{it}}
	shop := shopOf(it)
	if sold {
		r.add(fmt.Sprintf("[[%s]] 已找到新主人，最後售價 **NT$%s**（¥%s），原本在 %s。", it.ID, comma(c.PriceTWD), comma(c.PriceJPY), shop))
	} else {
		r.add(fmt.Sprintf("[[%s]] 在 %s，**NT$%s**（¥%s）。", it.ID, shop, comma(c.PriceTWD), comma(c.PriceJPY)))
	}
	var b []string
	if it.Condition.Label != "" {
		s := fmt.Sprintf("- **成色**：店家等級「%s」", it.Condition.Label)
		if it.Condition.DescZH != "" {
			s += "，" + strings.TrimRight(it.Condition.DescZH, "。")
		}
		b = append(b, s+"。")
	}
	if !sold {
		b = append(b, "- **行情**："+valuationZH(it))
	}
	if it.Drop != nil && !sold {
		b = append(b, fmt.Sprintf("- **降價**：%s 從 NT$%s 降到 NT$%s。", dateZH(it.Drop.At), comma(it.Drop.FromTWD), comma(it.Drop.ToTWD)))
	}
	if it.Accessories != "" {
		b = append(b, "- **付屬品**："+it.Accessories+"。")
	}
	if it.Notes != "" {
		b = append(b, "- **店家備註**："+strings.TrimRight(it.Notes, "。")+"。")
	}
	if !sold {
		b = append(b, fmt.Sprintf("- **上架**：在架第 %d 天。", c.DaysListed+1))
	}
	r.add(strings.Join(b, "\n"))

	if it.GroupKey != "" {
		s := fmt.Sprintf("同型號目前在售 %d 件", stats.Active)
		if stats.Active > 0 {
			s += fmt.Sprintf("，整體中位數 NT$%s", comma(stats.MedianTWD))
		}
		s += "。"
		var cheaper []string
		for _, x := range statItems {
			// An anomalous price is a warning, not a cheaper choice.
			if sold || x.ID == it.ID || x.PriceTWD >= it.PriceTWD || x.Fair != nil && x.Fair.Anomaly || len(cheaper) == 2 {
				continue
			}
			cheaper = append(cheaper, fmt.Sprintf("[[%s]] %s", x.ID, strings.TrimSpace(gradeZH(x)+" NT$"+comma(x.PriceTWD))))
			r.items = append(r.items, x)
		}
		if len(cheaper) > 0 {
			s += "比這件便宜的有 " + strings.Join(cheaper, "、") + "。"
		}
		r.add(s)
	}
	if q.Authentic {
		r.add(authText)
	}
	if q.Logistics {
		r.add(shipText)
	}
	r.add(limitsLine(q), t.fxLine())
	if it.GroupKey != "" {
		r.prompts = append(r.prompts, "這個型號的行情")
	}
	r.prompts = append(r.prompts, "有沒有類似的")
	t.mem.Focus = it.ID
	if len(t.mem.Shown) == 0 {
		t.mem.Shown = []string{it.ID}
	}
	return r, nil
}

// valuationZH states a listing's estimate in one sentence, by the same bands
// as its badge.
func valuationZH(it radar.Item) string {
	f := it.Fair
	if f == nil {
		return "樣本不足，暫不估行情。"
	}
	method := "同店同等級的中位數"
	if f.Method != "same-grade" {
		method = "由各店各等級換算"
	}
	var s string
	switch pct := int(math.Round(math.Abs(f.DealPct) * 100)); {
	case f.Anomaly:
		return fmt.Sprintf("估計 NT$%s，這件低 %d%%，價格異常低。低這麼多通常是有標題沒寫的瑕疵、缺件或版本差異，請先向店家確認狀況。", comma(f.FairTWD), pct)
	case f.DealPct >= nearBand:
		s = fmt.Sprintf("估計 NT$%s，這件低 %d%%", comma(f.FairTWD), pct)
	case f.DealPct <= -nearBand:
		s = fmt.Sprintf("估計 NT$%s，這件高 %d%%", comma(f.FairTWD), pct)
	default:
		s = fmt.Sprintf("估計 NT$%s，這件接近行情", comma(f.FairTWD))
	}
	return fmt.Sprintf("%s（%s，樣本 %d 件，信心%s）。", s, method, f.Comps, confZH[f.Confidence])
}

type statsOut struct {
	Brand     string     `json:"brand"`
	Model     string     `json:"model"`
	Code      string     `json:"model_code"`
	Active    int        `json:"active_listings"`
	MedianTWD int64      `json:"median_twd"`
	Grades    []gradeRow `json:"by_condition_grade"`
	SoldStats string     `json:"sold_stats"`
	Sold      int        `json:"sold_observed"`
	Days      *float64   `json:"median_days_to_sell"`
	Trend     trendView  `json:"asking_price_trend"`
}

// price answers 「行情多少」 for one model.
func (t *mockTurn) price(q mockQuery) (reply, error) {
	var in modelInput
	var r reply
	mixed := false
	model := searchInput{Brand: q.Brand, ModelCode: q.Code, Keywords: q.Keywords}
	if !q.hasModel() {
		if it, _, ok := t.tools.Radar.Get(t.mem.Focus); ok {
			if it.GroupKey == "" {
				r.add("這件沒有型號資料，查不到同型號的行情。")
				r.prompts = []string{"有沒有類似的"}
				return r, nil
			}
			in = modelInput{Brand: it.Brand, GroupKey: it.GroupKey}
			model = modelQuery(it)
		} else {
			model = searchInput{Brand: t.mem.Query.Brand, ModelCode: t.mem.Query.ModelCode, Keywords: t.mem.Query.Keywords}
		}
	}
	switch {
	case in.GroupKey != "":
	case model.ModelCode != "":
		// The code's own brand: one named beside it may be wrong.
		in = modelInput{Brand: t.codeBrand(model.ModelCode), ModelCode: model.ModelCode}
		if in.Brand == "" {
			r.add(fmt.Sprintf("Kura 沒有記錄過型號 %s，查不到行情。", model.ModelCode))
			r.prompts = introPrompts
			return r, nil
		}
		model.Brand = in.Brand
	default:
		look := model
		look.Limit = mockPage
		items, _, err := t.search(look)
		if err != nil {
			return reply{}, err
		}
		in, mixed = commonGroup(items, model.Keywords)
		if in.GroupKey == "" {
			r.add(fmt.Sprintf("照「%s」找不到在售商品，沒有行情可以查。", t.conditions(model, mockQuery{})))
			r.prompts = introPrompts
			return r, nil
		}
	}

	var s statsOut
	res, err := t.run("model_price_stats", in, &s)
	if err != nil {
		return reply{}, err
	}
	name := "**" + s.Model + "**（" + s.Brand
	if s.Code != "" {
		name += "，" + s.Code
	}
	name += "）"
	if s.Active == 0 {
		r.add(name + "目前沒有在售。")
	} else {
		r.add(fmt.Sprintf("%s目前在售 %d 件，整體中位數 **NT$%s**。", name, s.Active, comma(s.MedianTWD)))
	}
	if mixed {
		r.text[len(r.text)-1] += "符合的商品不只一個型號，這是其中件數最多的。"
	}

	grades := slices.Clone(s.Grades)
	slices.SortStableFunc(grades, func(a, b gradeRow) int { return b.Count - a.Count })
	var b []string
	for _, g := range grades[:min(len(grades), 4)] {
		shop := g.Source
		if sc, ok := listing.SchemeFor(g.Source); ok && sc.Shop != "" {
			shop = sc.Shop
		}
		label := strings.TrimSpace(shop + " " + g.Grade)
		if g.Count == 1 {
			b = append(b, fmt.Sprintf("- %s：1 件，NT$%s", label, comma(g.Median)))
		} else {
			b = append(b, fmt.Sprintf("- %s：%d 件，中位數 NT$%s，範圍 NT$%s 至 NT$%s", label, g.Count, comma(g.Median), comma(g.Min), comma(g.Max)))
		}
	}
	r.add(strings.Join(b, "\n"))

	r.add(trendZH(s.Trend))
	switch {
	case s.SoldStats != "":
		r.add("已售出件數與天數：資料不足。")
	case s.Days == nil:
		r.add(fmt.Sprintf("Kura 記錄到已售出 %d 件；找到新主人的天數：資料不足。", s.Sold))
	case *s.Days < 1:
		r.add(fmt.Sprintf("Kura 記錄到已售出 %d 件，找到新主人的天數中位數不到 1 天。", s.Sold))
	default:
		r.add(fmt.Sprintf("Kura 記錄到已售出 %d 件，找到新主人的天數中位數 %d 天。", s.Sold, int(math.Round(*s.Days))))
	}
	if q.Max > 0 && q.Min == 0 && s.MedianTWD > 0 {
		d := float64(s.MedianTWD-q.Max) / float64(s.MedianTWD)
		how := "接近"
		if d >= nearBand {
			how = fmt.Sprintf("低 %d%%", int(math.Round(d*100)))
		} else if d <= -nearBand {
			how = fmt.Sprintf("高 %d%%", int(math.Round(-d*100)))
		}
		r.add(fmt.Sprintf("NT$%s 和整體中位數比：%s。成色對價格影響很大，請對照同等級的範圍。", comma(q.Max), how))
	}
	cheapest := res.Listings[:min(len(res.Listings), 3)]
	if len(cheapest) > 0 {
		r.add("目前最便宜的：", bullets(cheapest))
	}
	if s.Brand == q.Brand {
		r.add(otherBrandsLine(q))
	}
	r.add(t.fxLine())
	r.items = cheapest
	if len(cheapest) > 0 {
		r.prompts = []string{"這個型號最便宜的幾件", "第一件詳細說明"}
	} else {
		r.prompts = introPrompts
	}
	if in.GroupKey != "" && s.Code == "" {
		model = searchInput{Brand: s.Brand, Keywords: []string{s.Model}}
	} else {
		model = searchInput{Brand: s.Brand, ModelCode: s.Code}
	}
	t.mem = mockMemo{Query: model, Shown: ids(cheapest), Seen: ids(cheapest)}
	return r, nil
}

// trendZH words a trend as the model page's tile does.
func trendZH(v trendView) string {
	over := fmt.Sprintf("（同店同等級，比較 %d 件；開價不是成交價）", v.Listings)
	head := fmt.Sprintf("近 %d 天開價", v.WindowDays)
	switch {
	case v.State == "up" && v.ChangePct != nil:
		return head + "漲 " + pctText(*v.ChangePct) + "%" + over + "。"
	case v.State == "down" && v.ChangePct != nil:
		return head + "跌 " + pctText(-*v.ChangePct) + "%" + over + "。"
	case v.State == "flat":
		return head + "沒有明顯變化" + over + "。"
	case v.State == "short_history":
		return head + fmt.Sprintf("：資料不足，需要滿 %d 天的完整記錄。", v.WindowDays)
	case v.State == "few_listings":
		return head + "：資料不足，可比較的商品不夠多。"
	case v.State == "no_code":
		return head + "：資料不足，沒有型號編號，無法確定是同一款。"
	}
	return head + "：資料不足。"
}

// commonGroup picks the model a set of search hits is mostly about; a model
// named exactly as asked wins over a more frequent one. mixed says the hits
// held others too.
func commonGroup(items []radar.Item, asked []string) (in modelInput, mixed bool) {
	type key struct{ brand, group string }
	count := map[key]int{}
	var best key
	exact := false
	for _, it := range items {
		if it.GroupKey == "" {
			continue
		}
		k := key{it.Brand, it.GroupKey}
		count[k]++
		same := slices.ContainsFunc(asked, func(a string) bool { return strings.EqualFold(a, it.ModelName) })
		if same && !exact {
			best, exact = k, true
		}
		if !exact && count[k] > count[best] {
			best = k
		}
	}
	return modelInput{Brand: best.brand, GroupKey: best.group}, len(count) > 1 && !exact
}

type marketOut struct {
	Active  int            `json:"active_listings"`
	ByBrand map[string]int `json:"by_brand"`
	Models  []marketModel  `json:"top_models"`
}

func (t *mockTurn) market(q mockQuery) (reply, error) {
	brand := q.Brand
	if brand == "" && t.held {
		brand = t.mem.Query.Brand
	}
	var o marketOut
	if _, err := t.run("market_overview", overviewInput{brand}, &o); err != nil {
		return reply{}, err
	}
	n, who := o.Active, "Kura 目前記錄的在售商品"
	if brand != "" {
		n, who = o.ByBrand[brand], brand+" 目前在售"
	}
	var r reply
	if n == 0 {
		r.add(who + "：0 件，沒有行情可以整理。")
		r.prompts = introPrompts
		return r, nil
	}
	models := slices.DeleteFunc(o.Models, func(m marketModel) bool { return m.Active == 0 })
	slices.SortStableFunc(models, func(a, b marketModel) int { return b.Active - a.Active })
	r.add(fmt.Sprintf("%s共 %d 件。在售較多的型號：", who, n))
	var b []string
	for _, m := range models[:min(len(models), 5)] {
		name := m.Model
		if brand == "" {
			name = m.Brand + " " + name
		}
		b = append(b, fmt.Sprintf("- %s：%d 件，中位數 NT$%s", name, m.Active, comma(m.Median)))
	}
	r.add(strings.Join(b, "\n"), "說出型號，可以再看各等級的價格範圍。", otherBrandsLine(q), t.fxLine())
	r.prompts = []string{"哪些明顯低於行情？", "最新上架的幾件"}
	t.mem = mockMemo{Query: searchInput{Brand: brand}}
	return r, nil
}

type gradeRow struct {
	Source string `json:"source"`
	Grade  string `json:"grade"`
	Count  int    `json:"active_count"`
	Median int64  `json:"median_twd"`
	Min    int64  `json:"min_twd"`
	Max    int64  `json:"max_twd"`
}

type marketModel struct {
	Model  string `json:"model"`
	Brand  string `json:"brand"`
	Active int    `json:"active"`
	Median int64  `json:"median_twd"`
}

func ids(items []radar.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func shopOf(it radar.Item) string {
	if it.SourceName != "" {
		return it.SourceName
	}
	return it.Source
}

func gradeZH(it radar.Item) string { return strings.TrimSpace(shopOf(it) + " " + it.Condition.Label) }

// bullets lists items the way a shopper compares them: whose grade, what
// price, how far from fair value.
func bullets(items []radar.Item) string {
	var b []string
	for _, it := range items {
		b = append(b, "- "+oneLine(it))
	}
	return strings.Join(b, "\n")
}

func oneLine(it radar.Item) string {
	s := fmt.Sprintf("[[%s]] %s，", it.ID, gradeZH(it))
	if it.Status != "active" {
		return s + "已找到新主人，最後售價 NT$" + comma(it.PriceTWD)
	}
	s += "NT$" + comma(it.PriceTWD) + "，"
	switch f := it.Fair; {
	case f == nil:
		s += "樣本不足，暫不估行情"
	case f.Anomaly:
		s += "價格異常低，請先確認狀況"
	default:
		pct := int(math.Round(math.Abs(f.DealPct) * 100))
		switch {
		case f.DealPct >= nearBand:
			s += fmt.Sprintf("比行情 NT$%s 低 %d%%", comma(f.FairTWD), pct)
		case f.DealPct <= -nearBand:
			s += fmt.Sprintf("比行情 NT$%s 高 %d%%", comma(f.FairTWD), pct)
		default:
			s += fmt.Sprintf("接近行情 NT$%s", comma(f.FairTWD))
		}
		if f.Confidence == "low" {
			s += "（低信心）"
		}
	}
	return s
}

// rankZH words a condition floor. The rank itself is Kura's internal bridge
// between shops and is never shown.
var rankZH = map[string]string{
	string(listing.RankNew): "全新", string(listing.RankUnused): "未使用以上", string(listing.RankA): "輕微使用感以上",
}

// conditions states a search in words, so the shopper can check what was
// understood.
func (t *mockTurn) conditions(in searchInput, q mockQuery) string {
	var c []string
	if in.Brand != "" {
		c = append(c, in.Brand)
	}
	if in.ModelCode != "" {
		c = append(c, "型號 "+in.ModelCode)
	}
	if len(in.Keywords) > 0 {
		c = append(c, strings.Join(in.Keywords, "／"))
	}
	if in.Category != "" {
		c = append(c, listing.CategoryZH(in.Category))
	}
	if in.MinPriceTWD > 0 || in.MaxPriceTWD > 0 {
		s := rangeZH(in.MinPriceTWD, in.MaxPriceTWD)
		if q.Yen && in.MinPriceTWD == q.Min && in.MaxPriceTWD == q.Max {
			yen := max(t.yen[0], t.yen[1])
			if t.yen[0] > 0 && t.yen[1] > 0 {
				s += fmt.Sprintf("（由 ¥%s 至 ¥%s 換算）", comma(t.yen[0]), comma(t.yen[1]))
			} else {
				s += fmt.Sprintf("（由 ¥%s 換算）", comma(yen))
			}
		}
		c = append(c, s)
	}
	if r := rankZH[in.MinRank]; r != "" {
		c = append(c, r)
	}
	if in.OnlyDeals {
		c = append(c, "明顯低於行情")
	}
	if len(c) == 0 {
		return "全部在售商品"
	}
	return strings.Join(c, "、")
}

func rangeZH(lo, hi int64) string {
	switch {
	case lo > 0 && hi > 0:
		return fmt.Sprintf("NT$%s 至 NT$%s", comma(lo), comma(hi))
	case lo > 0:
		return fmt.Sprintf("NT$%s 以上", comma(lo))
	}
	return fmt.Sprintf("NT$%s 以內", comma(hi))
}

// limitsLine names what the shopper asked for that the search ignored.
func limitsLine(q mockQuery) string {
	not := ""
	if q.Excluded {
		not = "我不會排除品牌或包型，請直接說想要的。"
	}
	if len(q.Unjudged) == 0 {
		return not
	}
	n := len(q.Unjudged)
	what := q.Unjudged[n-1]
	if n > 1 {
		what = strings.Join(q.Unjudged[:n-1], "、") + "和" + what
	}
	return not + what + "我不會判斷，請看商品頁的尺寸與照片。"
}

// untrackedLine names what the shopper asked for that Kura has no data on.
func untrackedLine(q mockQuery) string {
	switch {
	case len(q.NotBags) > 0 && len(q.NotBrands) > 0:
		return fmt.Sprintf("Kura 只收錄包，沒有%s的資料，也沒有追蹤 %s。", strings.Join(q.NotBags, "、"), strings.Join(q.NotBrands, "、"))
	case len(q.NotBags) > 0:
		return fmt.Sprintf("Kura 只收錄包，沒有%s的資料。", strings.Join(q.NotBags, "、"))
	case len(q.NotBrands) > 0:
		return fmt.Sprintf("Kura 沒有追蹤 %s。", strings.Join(q.NotBrands, "、"))
	}
	return ""
}

func otherBrandsLine(q mockQuery) string {
	if len(q.OtherBrands) == 0 {
		return ""
	}
	return fmt.Sprintf("一次只能查一個品牌，這裡先看 %s。%s 可以再問一次。", q.Brand, strings.Join(q.OtherBrands, "、"))
}

func (t *mockTurn) fxLine() string {
	return t.fxRate() + "，價格未含國際運費與進口稅費。"
}

func (t *mockTurn) fxRate() string {
	r := t.tools.FX.Current()
	src := r.Provider
	if src == "fallback" {
		src = "預設匯率"
	}
	return fmt.Sprintf("匯率 1 JPY = %.4f TWD（%s）", r.Rate, src)
}

var taipei = time.FixedZone("Asia/Taipei", 8*60*60)

func dateZH(at time.Time) string { return at.In(taipei).Format("1/2") }

func comma(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
