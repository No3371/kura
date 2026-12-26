package advisor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/No3371/kura/internal/fx"
	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
	"github.com/No3371/kura/internal/source/brandoff"
	"github.com/No3371/kura/internal/source/grare"
	"github.com/No3371/kura/internal/store"
)

func TestParseMock(t *testing.T) {
	known := func(code string) bool { return code == "189793" }
	const lv, he, ch = "LOUIS VUITTON", "HERMES", "CHANEL"
	metis := []string{"ポシェット・メティス", "ポシェットメティス"}
	for _, c := range []struct {
		msg  string
		want mockQuery
	}{
		// The prompts the panel opens with.
		{"預算 8 萬，通勤可放 A4 的 LV 托特包", mockQuery{Brand: lv, Category: "tote", Max: 80000, Unjudged: []string{"用途", "尺寸"}}},
		{"哪些愛馬仕包明顯低於行情？", mockQuery{Brand: he, Deals: true}},
		{"香奈兒菱格紋鏈條包的行情", mockQuery{Brand: ch, Keywords: []string{"マトラッセ"}, Price: true}},
		{"5 萬以內的入門經典款", mockQuery{Max: 50000}},

		// Money.
		{"八萬五以內", mockQuery{Max: 85000}},
		{"三萬五千", mockQuery{Max: 35000}},
		{"十萬以上", mockQuery{Min: 100000}},
		{"3萬5左右", mockQuery{Min: 28000, Max: 42000}},
		{"大概 5 萬", mockQuery{Min: 40000, Max: 60000}},
		{"５～８萬", mockQuery{Min: 50000, Max: 80000}},
		{"5萬到8萬", mockQuery{Min: 50000, Max: 80000}},
		{"不要超過5萬", mockQuery{Max: 50000}},
		{"不超過 NT$80,000", mockQuery{Max: 80000}},
		{"別超過八萬", mockQuery{Max: 80000}},
		{"超過 5 萬", mockQuery{Min: 50000}},
		{"不要低於5萬", mockQuery{Min: 50000}},
		{"5萬多", mockQuery{Min: 40000, Max: 60000}},
		{"5萬多少件", mockQuery{Max: 50000}},
		{"七八萬", mockQuery{Min: 70000, Max: 80000}},
		{"NT$80,000", mockQuery{Max: 80000}},
		{"80k-100k", mockQuery{Min: 80000, Max: 100000}},
		{"8w", mockQuery{Max: 80000}},
		{"60000 元", mockQuery{Max: 60000}},
		{"10萬日圓以內", mockQuery{Max: 100000, Yen: true}},
		{"35公分 5萬", mockQuery{Max: 50000, Unjudged: []string{"尺寸"}}},
		{"35x28x15cm 放得下嗎", mockQuery{Unjudged: []string{"尺寸"}}},
		{"2024 年的包", mockQuery{}},

		// Codes. An all-digit token is money unless Kura has listed it.
		{"M40156", mockQuery{Code: "M40156"}},
		{"m40156 還有貨嗎", mockQuery{Code: "M40156"}},
		{"LOEWE 322.30.S21", mockQuery{Brand: "LOEWE", Code: "322.30.S21"}},
		{"CELINE 189793", mockQuery{Brand: "CELINE", Code: "189793"}},
		{"CELINE 189794", mockQuery{Brand: "CELINE", Max: 189794}},
		{"預算 189793", mockQuery{Max: 189793}},

		// Longest name first, each span read once.
		{"肩背包", mockQuery{Category: "shoulder"}},
		{"後背包", mockQuery{Category: "backpack"}},
		{"兩用包", mockQuery{Category: "2way"}},
		{"Speedy30", mockQuery{Brand: lv, Keywords: []string{"スピーディ"}, Unjudged: []string{"尺寸"}}},
		{"speedy 3萬", mockQuery{Brand: lv, Keywords: []string{"スピーディ"}, Max: 30000}},
		{"2.55 口蓋包", mockQuery{Brand: ch, Keywords: []string{"マトラッセ"}}},
		{"Pochette Métis", mockQuery{Brand: lv, Keywords: metis}},
		{"Lady Dior", mockQuery{Brand: "DIOR", Keywords: []string{"レディディオール", "レディ ディオール"}}},
		{"my boyfriend", mockQuery{}},
		{"爱马仕 柏金", mockQuery{Brand: he, Keywords: []string{"バーキン"}}},
		{"ガーデンパーティPM", mockQuery{Brand: he, Keywords: []string{"ガーデンパーティPM"}}},
		{"ＬＶ的 Alma", mockQuery{Brand: lv, Keywords: []string{"アルマ"}}},
		{"Gucci 或 LV 的後背包", mockQuery{Brand: "GUCCI", OtherBrands: []string{lv}, Category: "backpack"}},

		{"ポシェットメティス", mockQuery{Brand: lv, Keywords: metis}},
		{"不要 LV 的托特包", mockQuery{Category: "tote", Excluded: true}},

		// Condition, order, follow-ups.
		{"全新的 Goyard", mockQuery{Brand: "GOYARD", MinRank: "N"}},
		{"狀況好的，有使用感也可以", mockQuery{MinRank: "A"}},
		{"成色不限", mockQuery{AnyRank: true}},
		{"最便宜的包", mockQuery{Sort: "price_asc"}},
		{"有沒有更便宜的", mockQuery{Cheaper: true}},
		{"成色更好的", mockQuery{Better: true}},
		{"第一件詳細說明", mockQuery{Nth: 1}},
		{"第三款呢", mockQuery{Nth: 3}},
		{"這個型號的行情", mockQuery{ThisModel: true, Price: true}},
		{"brandoff:1003 有沒有類似的", mockQuery{ID: "brandoff:1003", Similar: true}},
		{"https://kura.example/listing/brandoff%3A1003?x=1 合理嗎", mockQuery{ID: "brandoff:1003", Price: true}},
		{"budget:5000", mockQuery{Max: 5000}},
	} {
		if got := parseMock(c.msg, known); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s\n got %+v\nwant %+v", c.msg, got, c.want)
		}
	}
}

func TestMockIntent(t *testing.T) {
	list := mockMemo{Query: searchInput{Brand: "HERMES"}, Shown: []string{"brandoff:1", "brandoff:2"}}
	for _, c := range []struct {
		msg   string
		fresh mockIntent
		held  mockIntent
	}{
		{"我的包可以估價嗎", askOwned, askOwned},
		{"我有一個 LV 想賣掉", askOwned, askOwned},
		{"brandoff:1 價格合理嗎", askListing, askListing},
		{"和 brandoff:1 類似的", askSimilar, askSimilar},
		{"brandoff:1 有更便宜的嗎", askSimilar, askSimilar},
		{"第二個呢", askFollow, askFollow},
		{"這件是正品嗎", askAuth, askFollow},
		{"太貴了", askFind, askAdjust},
		{"還有嗎", askUnclear, askAdjust},
		{"Kura 的包都是真品嗎", askAuth, askAuth},
		{"運費和關稅怎麼算", askLogistics, askLogistics},
		{"Neverfull 多少錢", askPrice, askPrice},
		{"最近行情如何", askMarket, askMarket},
		{"托特包大概什麼價位", askFind, askFind},
		{"5 萬以內合理的包", askFind, askFind},
		{"那香奈兒呢", askFind, askFind},
		{"你好", askHello, askHello},
		{"有什麼推薦的", askFind, askFind},
		{"黑色的", askUnclear, askUnclear},
		{"今天天氣如何", askUnclear, askUnclear},
	} {
		q := parseMock(c.msg, func(string) bool { return false })
		if got := q.intent(mockMemo{}, false); got != c.fresh {
			t.Errorf("%s as a first message = %s, want %s", c.msg, got, c.fresh)
		}
		if got := q.intent(list, true); got != c.held {
			t.Errorf("%s after a list = %s, want %s", c.msg, got, c.held)
		}
	}
}

// mockShop is a small market: two brands, three grades of one model, a model
// without a code, a sold listing and an anomalous price.
func mockShop(t testing.TB) *Tools {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "kura.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now()
	add := func(source, id, brand, model, code, cat, grade string, rank listing.Rank, jpy int64) {
		t.Helper()
		l := listing.Listing{Source: source, SourceID: id, URL: "https://example.test/" + id, Brand: brand,
			Title: brand + " " + model + " " + code, ModelName: model, ModelCode: code, Category: cat,
			Grade: grade, Rank: rank, PriceJPY: jpy}
		if _, err := st.RecordSeen(ctx, brand, l, now.Add(-10*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	nf := func(source, id, grade string, rank listing.Rank, jpy int64) {
		add(source, id, "LOUIS VUITTON", "ネヴァーフルMM", "M40156", "tote", grade, rank, jpy)
	}
	for i, p := range []int64{200000, 210000, 220000, 230000, 215000} {
		nf(brandoff.SourceName, fmt.Sprint(100+i), "ランクA", listing.RankA, p)
	}
	for i, p := range []int64{160000, 170000, 150000} {
		nf(brandoff.SourceName, fmt.Sprint(110+i), "ランクB", listing.RankB, p)
	}
	for i, p := range []int64{260000, 270000} {
		nf(grare.SourceName, fmt.Sprint(120+i), "未使用", listing.RankUnused, p)
	}
	nf(brandoff.SourceName, "190", "ランクA", listing.RankA, 60000)
	for i, p := range []int64{400000, 420000, 440000} {
		add(brandoff.SourceName, fmt.Sprint(200+i), "HERMES", "ガーデンパーティPM", "", "tote", "ランクA", listing.RankA, p)
	}
	add(brandoff.SourceName, "300", "CELINE", "ラゲージ マイクロ", "189793", "handbag", "ランクB", listing.RankB, 120000)
	add(brandoff.SourceName, "900", "LOUIS VUITTON", "ネヴァーフルMM", "M40156", "tote", "ランクA", listing.RankA, 205000)
	if ok, err := st.MarkGone(ctx, "brandoff:900", now); err != nil || !ok {
		t.Fatal(ok, err)
	}
	conv := &fx.Converter{Store: st, Fallback: 0.2}
	eng := &radar.Engine{Store: st, FX: conv}
	if err := eng.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	return &Tools{Radar: eng, FX: conv}
}

type mockAnswer struct {
	events  []Event
	text    string
	calls   []string // "tool input"
	ids     []string
	prompts []string
}

func askMock(t *testing.T, m *Mock, session, msg string) mockAnswer {
	t.Helper()
	var a mockAnswer
	if err := m.Chat(context.Background(), session, msg, func(e Event) {
		a.events = append(a.events, e)
		switch e.Type {
		case "tool_call":
			a.calls = append(a.calls, e.Tool+" "+e.Input)
		case "listings":
			a.ids = append(a.ids, ids(e.Listings)...)
		case "text":
			a.text += e.Text
		case "suggest":
			a.prompts = e.Prompts
		}
	}); err != nil {
		t.Fatalf("%s: %v", msg, err)
	}
	checkMock(t, m, msg, a)
	return a
}

var (
	twdRe   = regexp.MustCompile(`NT\$([\d,]+)`)
	digitRe = regexp.MustCompile(`\d+`)
)

// checkMock holds every reply to the rules no phrasing may break.
func checkMock(t *testing.T, m *Mock, msg string, a mockAnswer) {
	t.Helper()
	// Figures come from this turn's tools, or are filters it searched with.
	known := map[string]bool{}
	for _, c := range a.calls {
		name, input, _ := strings.Cut(c, " ")
		res, err := m.Tools.Run(name, input)
		if err != nil {
			continue
		}
		for _, n := range digitRe.FindAllString(res.JSON+input, -1) {
			known[n] = true
		}
	}
	for _, f := range twdRe.FindAllStringSubmatch(a.text, -1) {
		n := strings.ReplaceAll(f[1], ",", "")
		if !known[n] && !strings.Contains(msg, "5 萬") {
			t.Errorf("%s: NT$%s is in no tool result\n%s", msg, f[1], a.text)
		}
	}
	for _, bad := range []string{"ANTHROPIC", "rank", "Rank", "AI"} {
		if strings.Contains(a.text, bad) {
			t.Errorf("%s: reply says %q\n%s", msg, bad, a.text)
		}
	}
	if a.text == "" || strings.Contains(a.text, "\n\n\n") || strings.HasSuffix(a.text, "\n") {
		t.Errorf("%s: blank or ragged reply %q", msg, a.text)
	}
	if len(a.ids) > 4 {
		t.Errorf("%s: %d listings, the panel draws 4", msg, len(a.ids))
	}
	order := []string{"tool_call", "tool_result", "listings", "text", "suggest"}
	last := 0
	for _, e := range a.events {
		if i := slices.Index(order, e.Type); i >= 2 && i < last {
			t.Errorf("%s: event order %s", msg, types(a.events))
		} else {
			last = max(last, i)
		}
	}
	if len(a.prompts) == 0 || len(a.prompts) > 3 {
		t.Errorf("%s: suggestions %v", msg, a.prompts)
	}
}

func wantIn(t *testing.T, label, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			t.Errorf("%s lacks %q:\n%s", label, p, s)
		}
	}
}

func TestMockConversation(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}

	a := askMock(t, m, "s", "預算 8 萬，通勤可放 A4 的 LV 托特包")
	wantIn(t, "list", a.text, "條件：LOUIS VUITTON、托特包、NT$80,000 以內。共 11 件，依低於行情的幅度排列（估價信心較低的往後排），先看這 4 件：",
		"用途和尺寸我不會判斷", "匯率 1 JPY = 0.2000 TWD（預設匯率）")
	if len(a.ids) != 4 {
		t.Fatalf("listed %v", a.ids)
	}
	second := a.ids[1]

	a = askMock(t, m, "s", "第二個呢")
	wantIn(t, "second", a.calls[0], "get_listing", second)
	wantIn(t, "second", a.text, "[["+second+"]]", "店家等級", "同型號目前在售 11 件")

	a = askMock(t, m, "s", "這個型號的行情")
	wantIn(t, "price", a.calls[0], "model_price_stats", "M40156")
	wantIn(t, "price", a.text, "**ネヴァーフルMM**（LOUIS VUITTON，M40156）目前在售 11 件", "BRAND OFF", "目前最便宜的：", "價格異常低")
	low := a.ids[0]

	a = askMock(t, m, "s", "這個型號最便宜的幾件")
	wantIn(t, "cheapest", a.calls[0], "M40156", `"price_asc"`)
	if a.ids[0] != low {
		t.Errorf("cheapest first = %v, want %s", a.ids, low)
	}

	a = askMock(t, m, "s", "還有嗎")
	if len(a.ids) == 0 || slices.Contains(a.ids, low) {
		t.Errorf("more = %v, want listings not shown before", a.ids)
	}
	wantIn(t, "more", a.text, "沿用上一輪的條件")

	a = askMock(t, m, "s", "那愛馬仕呢")
	wantIn(t, "new brand", a.calls[0], `"brand":"HERMES"`)
	if strings.Contains(a.calls[0], "M40156") {
		t.Errorf("the old brand's model survived: %s", a.calls[0])
	}
	if !m.remembers("s") || m.remembers("nobody") {
		t.Error("remembers is wrong about a held or an unknown session")
	}
}

func TestMockAdjust(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}
	askMock(t, m, "s", "Garden Party")
	wantIn(t, "no more", askMock(t, m, "s", "還有嗎").text, "共 3 件，都已經列過了。")
	a := askMock(t, m, "s", "有沒有更便宜的")
	// The cheapest shown is ¥400,000 = NT$80,000.
	wantIn(t, "cheaper", a.calls[0], `"max_price_twd":79999`)
	wantIn(t, "cheaper", a.text, "找不到在售商品")
	if len(a.ids) != 0 {
		t.Errorf("a price the shopper just set was relaxed: %v", a.ids)
	}
	a = askMock(t, m, "s", "第一件詳細說明") // the empty answer kept the list
	wantIn(t, "after empty", a.calls[0], "get_listing", "brandoff:20")

	askMock(t, m, "u", "Neverfull")
	a = askMock(t, m, "u", "成色更好的")
	wantIn(t, "better", a.calls[0], `"min_rank":"A"`)
	a = askMock(t, m, "u", "成色更好的")
	wantIn(t, "better again", a.calls[0], `"min_rank":"S"`)
	wantIn(t, "better again", a.text, "未使用以上")
}

func TestMockRelaxesOneFilterAtATime(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}
	a := askMock(t, m, "s", "全新的 Celine")
	if len(a.calls) != 2 {
		t.Fatalf("calls = %v, want the search and one relaxed", a.calls)
	}
	wantIn(t, "relaxed", a.text, "照「CELINE、全新」找不到在售商品。拿掉成色條件後共 1 件")

	a = askMock(t, m, "v", "Gucci 後背包")
	wantIn(t, "nothing", a.text, "照「GUCCI、後背包」找不到在售商品。")
	if len(a.ids) != 0 {
		t.Errorf("listed %v for a brand with nothing", a.ids)
	}
}

func TestMockListingReplies(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}
	a := askMock(t, m, "s", "brandoff:190 價格合理嗎")
	wantIn(t, "anomaly", a.text, "NT$12,000", "價格異常低", "請先向店家確認狀況", "上架**：在架第 11 天")

	a = askMock(t, m, "s", "brandoff:900 怎麼樣")
	wantIn(t, "sold", a.text, "已找到新主人")
	a = askMock(t, m, "s", "有沒有類似的")
	wantIn(t, "similar", a.calls[1], "M40156")
	if slices.Contains(a.ids, "brandoff:900") {
		t.Errorf("similar listed the sold one: %v", a.ids)
	}

	a = askMock(t, m, "s", "brandoff:404 價格合理嗎")
	wantIn(t, "unknown id", a.text, "找不到商品編號 brandoff:404")

	a = askMock(t, m, "x", "189793 多少錢")
	wantIn(t, "all-digit code", a.calls[0], "model_price_stats", `"CELINE"`, "189793")

	a = askMock(t, m, "y", "最近行情如何")
	wantIn(t, "market", a.text, "共 15 件", "LOUIS VUITTON ネヴァーフルMM：11 件")

	a = askMock(t, m, "z", "10萬日圓以內的包")
	wantIn(t, "yen", a.calls[0], `"max_price_twd":20000`)
	wantIn(t, "yen", a.text, "由 ¥100,000 換算")

	for _, msg := range []string{"今天天氣如何", "你好", "是正品嗎", "運費怎麼算", "我的包可以估價嗎"} {
		if a := askMock(t, m, "fixed", msg); len(a.calls) != 0 {
			t.Errorf("%s ran %v", msg, a.calls)
		}
	}
}

// What a message asks besides its search is answered, not dropped.
func TestMockAnswersTheRest(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}
	a := askMock(t, m, "s", "從日本買 LV 要付關稅嗎")
	wantIn(t, "shipping", a.text, "條件：LOUIS VUITTON", shipText)
	a = askMock(t, m, "u", "LV 和愛馬仕哪個保值")
	wantIn(t, "two brands, market", a.text, "這裡先看 LOUIS VUITTON。HERMES 可以再問一次")

	askMock(t, m, "v", "狀況好的 Celine")
	a = askMock(t, m, "v", "成色不限")
	wantIn(t, "any condition", a.calls[0], `"brand":"CELINE"`, `"min_rank":""`)
}

// The gate runs the advisor in its own goroutine, where a panic would take
// the server down: no message may cause one.
func FuzzMockChat(f *testing.F) {
	for _, s := range []string{"第零件", "最後一個", "一二三四五六七八九十百萬", "99999999999999999999萬日圓以上", "/listing/%zz /listing/%00",
		"brandoff:", "８，，，０萬5千", "İ ﷺ バッグ 5萬～", "更便宜 更貴 還有嗎 成色更好"} {
		f.Add(s)
	}
	tools := mockShop(f)
	f.Fuzz(func(t *testing.T, msg string) {
		m := &Mock{Tools: tools}
		for _, msg := range []string{msg, "Neverfull 5萬以內", msg, "第一件詳細說明", msg} {
			if err := m.Chat(t.Context(), "s", msg, func(Event) {}); err != nil {
				t.Errorf("%q: %v", msg, err)
			}
		}
	})
}

// Every follow-up offered must be one the rules can read back.
func TestMockSuggestionsParse(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}
	for i, msg := range []string{
		"預算 8 萬，通勤可放 A4 的 LV 托特包", "哪些愛馬仕包明顯低於行情？", "香奈兒菱格紋鏈條包的行情", "5 萬以內的入門經典款",
		"brandoff:300 如何", "和 brandoff:100 類似的", "Neverfull 多少錢", "LV 行情", "Goyard 行情", "你好", "???", "第九件", "全新的 Celine",
	} {
		a := askMock(t, m, fmt.Sprint("seed", i), msg)
		for j, p := range a.prompts {
			s := fmt.Sprint("seed", i, "-", j)
			askMock(t, m, s, msg)
			if b := askMock(t, m, s, p); strings.Contains(b.text, hmmText) {
				t.Errorf("%s → %s: not understood", msg, p)
			}
		}
	}
}

func TestMockCancelledTurnLeavesNoMemo(t *testing.T) {
	m := &Mock{Tools: mockShop(t)}
	ctx, cancel := context.WithCancel(context.Background())
	err := m.Chat(ctx, "s", "LV 托特包", func(e Event) {
		if e.Type == "text" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || m.remembers("s") {
		t.Errorf("err %v, remembers %v; want a cancelled turn forgotten", err, m.remembers("s"))
	}
	var n int
	if err := m.Chat(ctx, "s", "LV 托特包", func(Event) { n++ }); !errors.Is(err, context.Canceled) || n != 0 {
		t.Errorf("a turn already cancelled: err %v, %d events", err, n)
	}
}

func TestCJKNumber(t *testing.T) {
	for s, want := range map[string]int64{"八": 8, "十": 10, "十五": 15, "二十": 20, "三十五": 35, "一百二十": 120, "兩": 2, "元": 0} {
		if got := cjkNumber(s); got != want {
			t.Errorf("cjkNumber(%s) = %d, want %d", s, got, want)
		}
	}
	if comma(1234567) != "1,234,567" || comma(999) != "999" {
		t.Errorf("comma: %s, %s", comma(1234567), comma(999))
	}
}
