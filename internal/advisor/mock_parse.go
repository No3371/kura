package advisor

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/No3371/kura/internal/listing"
)

// mockQuery is what the rule-based advisor reads out of one message. Anything
// it cannot read stays out of it, and the reply states the conditions it did
// read, so a misreading is visible rather than silent.
type mockQuery struct {
	Brand       string
	OtherBrands []string // further brands named; one search takes one
	Keywords    []string // katakana model names, any-match
	Code        string
	Category    string
	Min, Max    int64 // money as written, in yen when Yen
	Yen         bool
	MinRank     string
	Deals       bool
	Sort        string
	ID          string   // a listing id or pasted /listing/ link
	Nth         int      // 第 N 件 of the last list; -1 = the last one
	IDs         []string // every id, when a message names more than one
	Nths        []int    // every 第 N 件, likewise
	Unjudged    []string // conditions named that no rule here can check
	Excluded    bool     // 「不要 LV」: read, but no tool can leave a brand out
	NotBags     []string // things asked for that Kura does not list: 錢包
	NotBrands   []string // brands it does not track: COACH

	// What is asked, in words; intent weighs them.
	AnyBrand, AnyPrice, AnyRank        bool // 其他牌子 | 不限預算 | 成色不限
	This, Vague, ThisModel, Similar    bool // 這件 | 這個 | 這個型號 | 類似的
	Cheaper, Dearer, Better, More      bool
	Price, Authentic, Logistics, Owned bool
	Hello, Thanks, Carry, Recommend    bool
	Compare, WhichBrands               bool // 哪一件比較好 | 有哪些品牌
}

func (q mockQuery) hasModel() bool { return q.Code != "" || len(q.Keywords) > 0 }

func (q mockQuery) hasFilter() bool {
	return q.Brand != "" || q.hasModel() || q.Category != "" || q.Min > 0 || q.Max > 0 ||
		q.MinRank != "" || q.Deals || q.Sort != "" || q.AnyBrand || q.AnyPrice || q.AnyRank
}

// alias maps one spelling to a value; tables are matched longest spelling
// first, and a matched span is blanked, so 「肩背包」 never also reads as 「背包」.
type alias[T any] struct {
	s string
	v T
}

func aliases[T any](xs ...alias[T]) []alias[T] {
	for i := range xs {
		xs[i].s = foldLower(xs[i].s)
	}
	slices.SortStableFunc(xs, func(a, b alias[T]) int { return len(b.s) - len(a.s) })
	return xs
}

type modelName struct {
	brand string
	ja    []string // spellings in the shops' titles; the first is shown
}

// Popular model names as Taiwanese shoppers write them → the katakana in the
// shops' titles.
var mockModels = func() []alias[modelName] {
	var out []alias[modelName]
	add := func(brand, ja string, names ...string) {
		for _, n := range names {
			out = append(out, alias[modelName]{n, modelName{brand, strings.Split(ja, "|")}})
		}
	}
	const lv, ch, he, ce, lo, go_, di = "LOUIS VUITTON", "CHANEL", "HERMES", "CELINE", "LOEWE", "GOYARD", "DIOR"
	add(lv, "ネヴァーフル", "Neverfull", "Never full")
	add(lv, "スピーディ", "Speedy")
	add(lv, "アルマ", "Alma")
	add(lv, "オンザゴー", "OnTheGo", "On the go")
	add(lv, "キーポル", "Keepall")
	add(lv, "カプシーヌ", "Capucines")
	add(lv, "ノエ", "Noe", "Noé")
	add(lv, "ポシェット・メティス|ポシェットメティス", "Pochette Métis", "Pochette Metis")
	add(lv, "ポシェット", "Pochette")
	add(ch, "マトラッセ", "菱格紋", "菱格", "Matelasse", "Matelassé", "2.55", "CF", "Classic Flap", "口蓋包")
	add(ch, "ボーイ", "Boy")
	add(ch, "ドーヴィル", "Deauville", "沙灘包")
	add(ch, "ガブリエル", "Gabrielle")
	add(he, "バーキン", "Birkin", "柏金", "鉑金包", "铂金包")
	add(he, "ケリー", "Kelly", "凱莉", "凯莉")
	add(he, "ピコタン", "Picotin", "Picotan", "菜籃子", "菜籃包")
	add(he, "エブリン|エヴリン", "Evelyne")
	add(he, "ガーデンパーティ", "Garden Party", "花園派對", "花園包")
	add(he, "コンスタンス", "Constance", "康斯坦斯", "空姐包")
	add(he, "リンディ", "Lindy")
	add(he, "ボリード", "Bolide")
	add(ce, "ラゲージ", "Luggage", "囧包", "笑臉包")
	add(ce, "トリオ", "Trio")
	add(lo, "パズル", "Puzzle", "幾何包")
	add(lo, "ハンモック", "Hammock", "吊床包")
	add(lo, "フラメンコ", "Flamenco")
	add(go_, "サンルイ", "Saint Louis", "St Louis", "St. Louis")
	add(go_, "アルトワ", "Artois")
	add(di, "レディディオール|レディ ディオール", "Lady Dior", "黛妃包")
	return aliases(out...)
}()

var mockBrands = func() []alias[string] {
	var out []alias[string]
	for _, b := range listing.Brands {
		for _, n := range append([]string{b.Name, b.ZH}, b.JA...) {
			out = append(out, alias[string]{n, b.Name})
		}
	}
	for name, more := range map[string][]string{
		"HERMES": {"Hermès", "爱马仕", "愛瑪仕", "愛馬士"}, "CHANEL": {"香奈爾", "香奈儿", "小香"},
		"LOUIS VUITTON": {"LV", "Vuitton", "路易・威登", "路易·威登", "路易 威登"},
		"CELINE":        {"Céline", "賽琳", "瑟琳"}, "LOEWE": {"羅意威", "罗意威"}, "DIOR": {"迪奥"},
		"GUCCI": {"古驰", "古奇"}, "PRADA": {"普拉达"}, "BOTTEGA VENETA": {"BV", "Bottega", "葆蝶家", "宝缇嘉"},
		"SAINT LAURENT": {"YSL", "圣罗兰"}, "MIU MIU": {"Miumiu"},
	} {
		for _, n := range more {
			out = append(out, alias[string]{n, name})
		}
	}
	// Map order leaks into equal-length ties only; sorting by spelling first
	// removes even that.
	slices.SortFunc(out, func(a, b alias[string]) int { return strings.Compare(a.s, b.s) })
	return aliases(out...)
}()

var mockCategories = func() []alias[string] {
	var out []alias[string]
	for _, c := range listing.Categories {
		// 包款 is the label for "some bag": in a message it is just the noun.
		if c.Key == "bag" {
			continue
		}
		for _, n := range append(strings.Split(c.ZH, "／"), c.JA...) {
			out = append(out, alias[string]{n, c.Key})
		}
	}
	for _, x := range [][2]string{
		{"托特", "tote"}, {"tote", "tote"}, {"肩背", "shoulder"}, {"單肩", "shoulder"}, {"shoulder", "shoulder"},
		{"後背", "backpack"}, {"雙肩", "backpack"}, {"背包", "backpack"}, {"backpack", "backpack"},
		{"手提", "handbag"}, {"handbag", "handbag"}, {"斜背", "crossbody"}, {"側背", "crossbody"}, {"斜挎", "crossbody"},
		{"crossbody", "crossbody"}, {"兩用", "2way"}, {"2way", "2way"}, {"手拿", "clutch"}, {"晚宴", "clutch"},
		{"clutch", "clutch"}, {"腰包", "belt"}, {"胸包", "belt"}, {"公事", "business"}, {"旅行", "travel"},
		{"波士頓", "boston"}, {"boston", "boston"}, {"籃子", "basket"}, {"草編", "basket"}, {"化妝", "vanity"},
	} {
		out = append(out, alias[string]{x[0], x[1]})
	}
	return aliases(out...)
}()

// Condition wording → the floor to search with. 「不介意」 forms come first by
// length and set no floor.
var mockRanks = aliases([]alias[string]{
	{"有使用感也可以", ""}, {"有使用感也沒關係", ""}, {"有使用感沒關係", ""}, {"不介意使用感", ""}, {"成色不拘", ""}, {"成色不限", ""},
	{"全新", "N"}, {"未使用", "S"}, {"沒用過", "S"}, {"近新", "A"}, {"九成新", "A"}, {"9成新", "A"},
	{"狀況好", "A"}, {"狀況良好", "A"}, {"狀態好", "A"}, {"成色好", "A"}, {"輕微使用感", "A"},
}...)

var mockSorts = aliases([]alias[string]{
	{"低於行情", "deals"}, {"低于行情", "deals"}, {"划算", "deals"}, {"撿便宜", "deals"}, {"撿漏", "deals"}, {"超值", "deals"},
	{"最便宜", "price_asc"}, {"價格最低", "price_asc"}, {"便宜的", "price_asc"},
	{"最貴", "price_desc"}, {"價格最高", "price_desc"},
	{"最新", "newest"}, {"剛上架", "newest"}, {"新上架", "newest"}, {"新到", "newest"},
}...)

// Conditions a shopper may name that listing data here cannot answer by rule.
var mockUnjudged = aliases([]alias[string]{
	{"通勤", "用途"}, {"上班", "用途"}, {"上學", "用途"}, {"上課", "用途"}, {"日常", "用途"}, {"約會", "用途"}, {"婚禮", "用途"},
	{"出國", "用途"}, {"送禮", "用途"}, {"筆電", "用途"}, {"媽媽包", "用途"}, {"禮物", "用途"},
	{"黑色", "顏色"}, {"白色", "顏色"}, {"紅色", "顏色"}, {"藍色", "顏色"}, {"綠色", "顏色"}, {"粉色", "顏色"}, {"粉紅", "顏色"},
	{"棕色", "顏色"}, {"咖啡色", "顏色"}, {"米色", "顏色"}, {"灰色", "顏色"}, {"金色", "顏色"}, {"銀色", "顏色"}, {"顏色", "顏色"},
	{"黑的", "顏色"}, {"白的", "顏色"}, {"金扣", "顏色"}, {"銀扣", "顏色"},
	{"a4", "尺寸"}, {"a5", "尺寸"}, {"b5", "尺寸"}, {"尺寸", "尺寸"}, {"大小", "尺寸"}, {"大一點", "尺寸"}, {"小一點", "尺寸"},
	{"迷你", "尺寸"}, {"大號", "尺寸"}, {"中號", "尺寸"}, {"小號", "尺寸"}, {"大容量", "尺寸"},
	{"牛皮", "材質"}, {"羊皮", "材質"}, {"漆皮", "材質"}, {"帆布", "材質"}, {"鱷魚", "材質"}, {"材質", "材質"},
}...)

// What the shops also sell and Kura leaves out: it records bags only.
var mockNotBags = aliases([]alias[string]{
	{"錢包", "錢包"}, {"钱包", "錢包"}, {"皮夾", "皮夾"}, {"長夾", "長夾"}, {"短夾", "短夾"}, {"卡夾", "卡夾"}, {"卡包", "卡夾"}, {"名片夾", "名片夾"},
	{"零錢包", "零錢包"}, {"wallet", "錢包"}, {"財布", "錢包"}, {"手錶", "手錶"}, {"腕錶", "手錶"}, {"名錶", "手錶"}, {"鞋子", "鞋子"}, {"鞋", "鞋子"},
	{"圍巾", "圍巾"}, {"絲巾", "絲巾"}, {"飾品", "飾品"}, {"首飾", "飾品"}, {"項鍊", "項鍊"}, {"戒指", "戒指"}, {"耳環", "耳環"}, {"手鍊", "手鍊"}, {"手環", "手環"},
	{"衣服", "衣服"}, {"外套", "外套"}, {"帽子", "帽子"}, {"墨鏡", "墨鏡"}, {"太陽眼鏡", "墨鏡"}, {"香水", "香水"}, {"鑰匙圈", "鑰匙圈"}, {"吊飾", "吊飾"},
}...)

// Brands shoppers name that no source is read for, so that asking for one is
// answered rather than misread. listing.Brands holds the ones Kura knows.
var mockNotBrands = aliases([]alias[string]{
	{"Coach", "COACH"}, {"蔻馳", "COACH"}, {"Balenciaga", "BALENCIAGA"}, {"巴黎世家", "BALENCIAGA"}, {"Burberry", "BURBERRY"}, {"博柏利", "BURBERRY"},
	{"Givenchy", "GIVENCHY"}, {"紀梵希", "GIVENCHY"}, {"Valentino", "VALENTINO"}, {"范倫鐵諾", "VALENTINO"}, {"Chloé", "CHLOÉ"}, {"Chloe", "CHLOÉ"}, {"蔻依", "CHLOÉ"},
	{"Delvaux", "DELVAUX"}, {"Moynat", "MOYNAT"}, {"MCM", "MCM"}, {"Longchamp", "LONGCHAMP"}, {"瓏驤", "LONGCHAMP"}, {"Michael Kors", "MICHAEL KORS"},
	{"Kate Spade", "KATE SPADE"}, {"Tory Burch", "TORY BURCH"}, {"Ferragamo", "FERRAGAMO"}, {"Versace", "VERSACE"}, {"凡賽斯", "VERSACE"},
	{"Mulberry", "MULBERRY"}, {"Marc Jacobs", "MARC JACOBS"}, {"Rimowa", "RIMOWA"},
}...)

var unjudgedOrder = []string{"用途", "顏色", "尺寸", "材質"}

// foldWidth turns full-width ASCII (８０，０００　ＬＶ) into its usual form.
func foldWidth(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			return r - 0xFEE0
		case r == 0x3000:
			return ' '
		}
		return r
	}, s)
}

func foldLower(s string) string { return strings.ToLower(foldWidth(s)) }

// scanner holds the part of the message not yet read. Reading a span blanks
// it in place, so offsets stay valid.
type scanner struct{ s string }

func (sc *scanner) blank(i, j int) { sc.s = sc.s[:i] + strings.Repeat("\n", j-i) + sc.s[j:] }

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' }
func isDigit(b byte) bool  { return b >= '0' && b <= '9' }

// joined reports whether a span edge splits a Latin word or a number: 「boy」
// must not match inside boyfriend, nor 「2.55」 inside 12.555.
func joined(a, b byte) bool { return isLetter(a) && isLetter(b) || isDigit(a) && isDigit(b) }

// take blanks every occurrence of w, reporting the first one's span or -1.
func (sc *scanner) take(w string) (at, end int) {
	at = -1
	for from := 0; ; {
		i := strings.Index(sc.s[from:], w)
		if i < 0 {
			return at, end
		}
		i += from
		j := i + len(w)
		if i > 0 && joined(sc.s[i-1], w[0]) || j < len(sc.s) && joined(w[len(w)-1], sc.s[j]) {
			from = i + 1
			continue
		}
		if at < 0 {
			at, end = i, j
		}
		sc.blank(i, j)
		from = j
	}
}

func (sc *scanner) any(words ...string) bool {
	hit := false
	for _, w := range words {
		if at, _ := sc.take(w); at >= 0 {
			hit = true
		}
	}
	return hit
}

func (sc *scanner) takeRE(re *regexp.Regexp) bool {
	locs := re.FindAllStringIndex(sc.s, -1)
	for _, l := range locs {
		sc.blank(l[0], l[1])
	}
	return len(locs) > 0
}

var (
	linkRe = regexp.MustCompile(`(?:https?://[^\s/]+)?/listing/([^\s/?#，。、）)]+)[^\s，。、）)]*`)
	idRe   = regexp.MustCompile(`([a-z]+):([\w-]+)`)
	nthRe  = regexp.MustCompile(`第\s*([0-9]{1,2}|[一二兩三四五六七八九十]{1,3})\s*(?:個|件|款|隻|只|顆)`)
	// 第一跟第二件, 第一和第二哪個好: the noun left off the first of a pair.
	nthPairRe = regexp.MustCompile(`第\s*([0-9]{1,2}|[一二兩三四五六七八九十]{1,3})\s*(跟|和|與|及|或|、|還是|哪)`)
	firstNRe  = regexp.MustCompile(`前\s*([2-4二兩三四])\s*(?:個|件|款|隻|只|顆)`)
	// 哪個牌子 and 哪個型號 ask about something other than the listings shown.
	whichElse = regexp.MustCompile(`哪一?個(?:品牌|牌子|型號|顏色|尺寸|包型)`)
	compareRe = regexp.MustCompile(`哪一?(?:個|件|款|咖|隻|只|顆)|比較好(?:[^的]|$)|比一比|比一下|比較一下|差在哪|差別|差異|怎麼選|(?:第.{1,3}件|這件)\s*(?:比較|相比)`)
	brandsRe  = regexp.MustCompile(`(?:哪些|哪幾個|哪幾種|什麼|幾個)\s*(?:其他|別的)?的?\s*(?:品牌|牌子)|(?:品牌|牌子)\s*(?:有哪些|有什麼|清單|列表)`)
	// 放得下長夾 asks how much a bag holds, 送圍巾 what comes with it.
	besideRe  = regexp.MustCompile(`(?:放|裝|塞|綁|搭|配|附|送)(?:得下|得進|進|下|入|了|個|一個|我的)*\s*$`)
	lastRe    = regexp.MustCompile(`最後(?:一|那)?\s*(?:個|件|款|隻|只|顆)`)
	measureRe = regexp.MustCompile(`\d+(?:\.\d+)?(?:\s*[x×*]\s*\d+(?:\.\d+)?)+(?:\s*(?:cm|公分))?|\d+(?:\.\d+)?\s*(?:cm|公分|厘米|吋|寸|inch)`)
	sizeRe    = regexp.MustCompile(`^[\s-]?(?:\d{2}|pm|mm|gm|bb)`)
	codeRe    = regexp.MustCompile(`[a-z0-9][a-z0-9.-]{3,}[a-z0-9]`)
	moneyish  = regexp.MustCompile(`^(?:(?:ntd?|twd|jpy|usd)?\d+(?:\.\d+)?(?:[kw]|ntd?|twd|jpy)?-?)+$`)
	notRe     = regexp.MustCompile(`(?:不要|不想要|不想買|不喜歡|不考慮|除了|排除)\s*$`)
	// A katakana model name as typed, with the size letters stuck to it.
	kanaRe = regexp.MustCompile(`[ァ-ヺー]{3,}(?:[・ ]?[ァ-ヺー]{2,})*[a-z0-9]{0,4}`)
)

func digitCount(s string) (n int) {
	for i := range len(s) {
		if isDigit(s[i]) {
			n++
		}
	}
	return n
}

// parseMock reads a message. known reports whether Kura has ever listed a
// model code: an all-digit token is a code only then, else it is money.
func parseMock(msg string, known func(code string) bool) mockQuery {
	var q mockQuery
	wide := foldWidth(strings.TrimSpace(msg))

	// Ids first and case-preserved: a shop's own ids may be case-sensitive.
	var ids []string
	cut := func(i, j int) { wide = wide[:i] + strings.Repeat("\n", j-i) + wide[j:] }
	for {
		m := linkRe.FindStringSubmatchIndex(wide)
		if m == nil {
			break
		}
		if id, err := url.PathUnescape(wide[m[2]:m[3]]); err == nil {
			ids = append(ids, id)
		}
		cut(m[0], m[1])
	}
	for _, m := range idRe.FindAllStringSubmatchIndex(wide, -1) {
		if _, ok := listing.SchemeFor(wide[m[2]:m[3]]); ok {
			ids = append(ids, wide[m[0]:m[1]])
			cut(m[0], m[1])
		}
	}
	if len(ids) > 0 {
		q.ID = ids[0]
	}
	if ids = distinct(ids); len(ids) > 1 {
		q.IDs = ids
	}

	sc := &scanner{strings.ToLower(wide)}
	for _, w := range []string{"那", "換", "改", "如果", "要是", "不然"} {
		q.Carry = q.Carry || strings.HasPrefix(strings.TrimSpace(sc.s), w)
	}
	// 「我的第一個名牌包」 counts bags in a life, not in a list.
	sc.any("第一個名牌", "第一個精品", "第一咖", "人生第一個")
	q.Compare = compareRe.MatchString(whichElse.ReplaceAllString(sc.s, ""))
	sc.s = nthPairRe.ReplaceAllString(sc.s, "第${1}件${2}")
	var nths []int
	count := func(s string) int {
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
		return int(cjkNumber(s))
	}
	for _, m := range nthRe.FindAllStringSubmatch(sc.s, -1) {
		nths = append(nths, count(m[1]))
	}
	sc.takeRE(nthRe)
	if m := firstNRe.FindStringSubmatch(sc.s); m != nil && q.Compare {
		for n := range count(m[1]) {
			nths = append(nths, n+1)
		}
		sc.takeRE(firstNRe)
	}
	if sc.takeRE(lastRe) {
		nths = append(nths, -1)
	}
	if len(nths) > 0 {
		q.Nth = nths[0]
	}
	if nths = distinct(nths); len(nths) > 1 {
		q.Nths = nths
	}

	unjudged := map[string]bool{}
	if sc.takeRE(measureRe) {
		unjudged["尺寸"] = true
	}

	// Models before codes and money, for 2.55; before brands, for Lady Dior.
	modelBrands := map[string]bool{}
	for _, a := range mockModels {
		at, end := sc.take(a.s)
		if at < 0 {
			continue
		}
		modelBrands[a.v.brand] = true
		for _, ja := range a.v.ja {
			if !slices.Contains(q.Keywords, ja) {
				q.Keywords = append(q.Keywords, ja)
			}
		}
		// Speedy 30, Neverfull MM. Sizes are not searched: titles write them
		// too many ways (ピコタンロックPM), and a miss would read as "none in
		// sale".
		if m := sizeRe.FindString(sc.s[end:]); m != "" {
			next := sc.s[end+len(m):]
			if next == "" || !isLetter(next[0]) && !isDigit(next[0]) && !startsAny(next, "萬", "万", "千", ",", ".") {
				sc.blank(end, end+len(m))
				unjudged["尺寸"] = true
			}
		}
	}

	firstBrand := len(sc.s)
	for _, a := range mockBrands {
		at, _ := sc.take(a.s)
		if at >= 0 && notRe.MatchString(sc.s[:at]) {
			q.Excluded = true
			continue
		}
		if at < 0 || a.v == q.Brand || slices.Contains(q.OtherBrands, a.v) {
			continue
		}
		if at < firstBrand {
			if q.Brand != "" {
				q.OtherBrands = append(q.OtherBrands, q.Brand)
			}
			q.Brand, firstBrand = a.v, at
		} else {
			q.OtherBrands = append(q.OtherBrands, a.v)
		}
	}

	// After the known brands, so none of theirs is taken; before the types,
	// for 零錢包 beside 腰包.
	q.NotBags = sc.beside(mockNotBags)
	q.NotBrands = sc.beside(mockNotBrands)

	for _, a := range mockCategories {
		at, _ := sc.take(a.s)
		if at >= 0 && notRe.MatchString(sc.s[:at]) {
			q.Excluded = true
		} else if at >= 0 && q.Category == "" {
			q.Category = a.v
		}
	}
	sc.any("バッグ")

	for _, l := range codeRe.FindAllStringIndex(sc.s, -1) {
		tok := sc.s[l[0]:l[1]]
		if digitCount(tok) < 4 || moneyish.MatchString(tok) {
			continue
		}
		if q.Code == "" {
			q.Code = strings.ToUpper(tok)
		}
		sc.blank(l[0], l[1])
	}

	for _, run := range kanaRe.FindAllString(sc.s, -1) {
		sc.take(run)
		if kw := strings.ToUpper(run); !slices.Contains(q.Keywords, kw) {
			q.Keywords = append(q.Keywords, kw)
		}
		for _, a := range mockModels {
			if !slices.ContainsFunc(a.v.ja, func(ja string) bool { return strings.HasPrefix(run, ja) }) {
				continue
			}
			modelBrands[a.v.brand] = true
			// Typed one way, titled another: search both.
			if slices.Contains(a.v.ja, run) {
				q.Keywords = append(slices.DeleteFunc(q.Keywords, func(k string) bool { return k == run }), a.v.ja...)
			}
			break
		}
	}
	if q.Brand == "" && len(modelBrands) == 1 {
		for b := range modelBrands {
			q.Brand = b
		}
	}
	// A code says exactly which model; a name beside it can only narrow the
	// result wrongly when a title spells it another way.
	if q.Code != "" {
		q.Keywords = nil
	}

	parseMoney(sc, &q, known)

	// Follow-up wording before sort wording: 「更便宜」 asks to go below what was
	// shown, 「最便宜」 asks for an order.
	anyBrand := sc.any("什麼牌子都", "什麼品牌都", "哪個牌子都", "哪個品牌都")
	q.WhichBrands = sc.takeRE(brandsRe)
	q.AnyBrand = anyBrand || sc.any("其他品牌", "其他牌子", "別的品牌", "別的牌子", "不限品牌", "不限牌子", "品牌不限", "牌子不限")
	q.AnyPrice = sc.any("不限預算", "預算不限", "價格不限")
	q.Cheaper = sc.any("更便宜", "再便宜", "便宜一點", "便宜點", "便宜一些", "太貴", "更低價")
	q.Dearer = sc.any("更貴", "貴一點", "貴一些", "預算可以再高", "預算可以高", "預算再高", "預算拉高")
	q.Better = sc.any("成色更好", "狀況更好", "成色再好", "狀況再好", "成色好一點", "狀況好一點", "成色比較好的", "狀況比較好的", "更新一點", "更好的成色")
	q.More = sc.any("還有嗎", "還有沒有", "還有別的", "還有其他", "其他的", "其他", "再看", "更多", "換一批", "下一批")

	for _, a := range mockRanks {
		at, _ := sc.take(a.s)
		switch {
		case at < 0:
		case a.v == "":
			q.AnyRank = true
		case q.MinRank == "":
			q.MinRank = a.v
		}
	}
	q.AnyRank = q.AnyRank && q.MinRank == ""
	for _, a := range mockSorts {
		if at, _ := sc.take(a.s); at < 0 {
			continue
		}
		if a.v == "deals" {
			q.Deals = true
		} else if q.Sort == "" {
			q.Sort = a.v
		}
	}

	q.ThisModel = sc.any("這個型號", "那個型號", "這款", "那款", "同型號", "這型號")
	q.This = sc.any("這件", "那件", "這一件", "那一件", "這個包", "那個包", "這隻", "這只", "這顆")
	q.Vague = sc.any("這個", "那個", "它")
	q.Similar = sc.any("類似", "相似", "同款", "差不多的", "很像")
	q.Price = sc.any("行情", "多少錢", "價位", "漲", "跌", "走勢", "趨勢", "合理", "保值", "市價", "值多少", "大概多少")
	q.Authentic = sc.any("真的嗎", "真偽", "正品", "真品", "假貨", "假的", "仿冒", "保真", "是真的")
	q.Logistics = sc.any("運費", "關稅", "稅", "付款", "刷卡", "怎麼買", "如何購買", "寄到", "寄送", "運送", "匯率", "退貨")
	mine := sc.any("我的包", "我有一個", "我有一咖", "我有一只", "我手上", "我自己的", "家裡的")
	q.Owned = sc.any("想賣", "要賣掉", "賣掉", "幫我賣", "幫我估價", "寄賣", "回收", "修理", "維修", "送修") ||
		mine && sc.any("賣", "估價", "估一下", "鑑定", "修", "值")
	q.Thanks = sc.any("謝謝", "感謝", "多謝", "thanks", "thank you", "thx")
	q.Hello = sc.any("你好", "您好", "哈囉", "嗨", "hi", "hello", "早安", "午安", "晚安",
		"你會什麼", "你能做什麼", "可以做什麼", "你是誰", "怎麼用", "會做什麼")

	q.Recommend = sc.any("推薦", "值得看", "值得買", "有什麼", "有哪些")

	for _, a := range mockUnjudged {
		if at, _ := sc.take(a.s); at >= 0 {
			unjudged[a.v] = true
		}
	}
	for _, u := range unjudgedOrder {
		if unjudged[u] {
			q.Unjudged = append(q.Unjudged, u)
		}
	}
	return q
}

func distinct[T comparable](xs []T) []T {
	var out []T
	for _, x := range xs {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// beside reads the names in table that the message asks for, leaving out the
// ones it only mentions: 不要錢包, 放得下長夾.
func (sc *scanner) beside(table []alias[string]) []string {
	var out []string
	for _, a := range table {
		// 多少錢包含運費 holds 錢包 but asks about a price.
		if i := strings.Index(sc.s, a.s); i >= 0 && a.v == "錢包" && startsAny(sc.s[i+len(a.s):], "含", "括") {
			continue
		}
		at, _ := sc.take(a.s)
		if at < 0 || notRe.MatchString(sc.s[:at]) || besideRe.MatchString(sc.s[:at]) || slices.Contains(out, a.v) {
			continue
		}
		out = append(out, a.v)
	}
	return out
}

func startsAny(s string, prefixes ...string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(s, p) })
}

// cjkNumber reads 八, 十五, 二十, 一百 and the like; 0 if it is not a number.
func cjkNumber(s string) int64 {
	var total, digit int64
	for _, r := range s {
		switch d := int64(strings.IndexRune("零一二三四五六七八九", r)); {
		case r == '十':
			total += max(digit, 1) * 10
			digit = 0
		case r == '百':
			total += max(digit, 1) * 100
			digit = 0
		case r == '兩' || r == '两':
			digit = 2
		case d >= 0:
			digit = d / 3 // byte offset of a 3-byte rune
		default:
			return 0
		}
	}
	return total + digit
}

// minMoney: below this a bare number is a size, a count or a year.
const minMoney = 3000

var (
	amountRe = regexp.MustCompile(`(\d[\d,]*(?:\.\d+)?|[一二兩两三四五六七八九十百]+)\s*(萬|万|千|w|k)?`)
	afterRe  = regexp.MustCompile(`^\s*(元|塊錢|塊|圓|台幣|日圓|日幣|日元|円|jpy|ntd|nt|twd)?\s*(以上|起|左右|上下|出頭|以內|以下|之內|內)?`)
	// Read before minBefore, which matches the 「超過」 inside 「不要超過」 and
	// would turn a ceiling into a floor.
	maxBefore = regexp.MustCompile(`(?:不|別)(?:要|能|想|可以|可)?(?:超過|高於|多於)\s*(?:nt\$?|\$|¥)?\s*$`)
	// 超過 5 萬的不要: what follows turns a floor into a ceiling, and 5 萬以下的不要
	// a ceiling into a floor.
	notAfter                                        = regexp.MustCompile(`^\s*的?\s*(?:包)?\s*(?:就|都|我)?\s*(?:不要|不考慮|不想要|不買|不行|太貴)(?:了|喔|啦)?\s*(?:$|[，。、！!,.])`)
	yenBefore, approxBefore, minBefore, moneyBefore = regexp.MustCompile(`(?:¥|jpy|日圓|日幣|日元)\s*$`),
		regexp.MustCompile(`(?:大概|大約|約|差不多)(?:是|在)?\s*(?:nt\$?|\$|¥)?\s*$`),
		regexp.MustCompile(`(?:至少|起碼|最少|不(?:要|能)?(?:低|少)於|超過|高於)\s*(?:nt\$?|\$|¥)?\s*$`),
		regexp.MustCompile(`(?:nt\$?|ntd|twd|jpy|\$|¥|預算|價格|價位|大約|大概|約)\s*$`)
)

type amount struct {
	at, end int
	v       float64 // with unit applied
	unit    float64 // 0 = none written
	lo      float64 // 七八萬: the lower figure
	bare    string  // the digits, when no unit and no comma
}

// parseMoney fills Min and Max (and Code, for an all-digit token that is a
// known model code) from the amounts left in the message.
func parseMoney(sc *scanner, q *mockQuery, known func(string) bool) {
	var xs []amount
	for from := 0; ; {
		m := amountRe.FindStringSubmatchIndex(sc.s[from:])
		if m == nil {
			break
		}
		num := sc.s[from+m[2] : from+m[3]]
		x := amount{at: from + m[0], end: from + m[3]}
		cjk := !isDigit(num[0])
		if cjk {
			x.v = float64(cjkNumber(num))
			// 七八萬 is a range, not 八.
			if rs := []rune(num); len(rs) == 2 {
				if a, b := cjkNumber(string(rs[0])), cjkNumber(string(rs[1])); a > 0 && a < 10 && b == a+1 {
					x.lo = float64(a)
				}
			}
		} else {
			v, err := strconv.ParseFloat(strings.ReplaceAll(num, ",", ""), 64)
			if err != nil {
				from = x.end
				continue
			}
			x.v = v
			if !strings.Contains(num, ",") {
				x.bare = num
			}
		}
		if m[4] >= 0 {
			u, end := sc.s[from+m[4]:from+m[5]], from+m[5]
			// 5 women, 80kg: a letter that starts a word is not a unit.
			if !isLetter(u[0]) || end == len(sc.s) || !isLetter(sc.s[end]) {
				x.unit, x.end, x.bare = map[string]float64{"萬": 1e4, "万": 1e4, "w": 1e4, "千": 1e3, "k": 1e3}[u], end, ""
				x.v, x.lo = x.v*x.unit, x.lo*x.unit
				if x.unit == 1e4 {
					x.addThousands(sc.s)
				}
			}
		}
		from = x.end
		if x.unit == 0 && cjk && x.v < 1 {
			continue
		}
		xs = append(xs, x)
	}

	for i := 0; i < len(xs); i++ {
		x := xs[i]
		start := x.at
		lo, hi := x.lo, x.v
		ranged := x.lo > 0
		if i+1 < len(xs) {
			next := xs[i+1]
			sep := strings.Trim(strings.TrimSpace(sc.s[x.end:next.at]), "元塊")
			if slices.Contains([]string{"-", "–", "—", "~", "〜", "到", "至"}, sep) && next.v >= minMoney {
				lo, hi = x.v, next.v
				if x.unit == 0 && next.unit > 0 && x.v < minMoney { // 5–8萬
					lo *= next.unit
				}
				x, ranged = next, true
				i++
			}
		}
		if hi < minMoney {
			continue
		}
		before, after := sc.s[:start], afterRe.FindStringSubmatch(sc.s[x.end:])
		if x.bare != "" && !ranged && len(x.bare) >= 5 && after[1] == "" && after[2] == "" &&
			!moneyBefore.MatchString(before) && q.Code == "" && known(x.bare) {
			q.Code, q.Keywords = x.bare, nil
			sc.blank(start, x.end)
			continue
		}
		rest := sc.s[x.end+len(after[0]):]
		over := after[2] == "" && strings.HasPrefix(rest, "多") && !strings.HasPrefix(rest, "多少") // 5萬多
		floor := after[2] == "以上" || after[2] == "起" || minBefore.MatchString(before)
		ceiling := maxBefore.MatchString(before)
		if refused := notAfter.MatchString(rest); refused && !ceiling && !ranged {
			floor, ceiling = after[2] == "以內" || after[2] == "以下" || after[2] == "之內" || after[2] == "內", floor
		}
		q.Yen = q.Yen || yenBefore.MatchString(before) || startsAny(after[1], "日", "円", "jpy")
		switch {
		case ranged:
			q.Min, q.Max = int64(min(lo, hi)), int64(max(lo, hi))
		case ceiling:
			q.Max = max(q.Max, int64(hi))
		case floor:
			q.Min = int64(hi)
		case after[2] == "左右" || after[2] == "上下" || after[2] == "出頭" || over ||
			after[2] == "" && approxBefore.MatchString(before):
			q.Min, q.Max = int64(hi*0.8), int64(hi*1.2)
		default:
			q.Max = max(q.Max, int64(hi))
		}
		sc.blank(start, x.end+len(after[0]))
	}
}

// addThousands reads the tail of 八萬五, 3萬5 and 三萬五千.
func (x *amount) addThousands(s string) {
	r, n := utf8.DecodeRuneInString(s[x.end:])
	d := cjkNumber(string(r))
	if r >= '1' && r <= '9' {
		d = int64(r - '0')
	}
	if d < 1 || d > 9 {
		return
	}
	rest := s[x.end+n:]
	if strings.HasPrefix(rest, "千") {
		n += len("千")
	} else if startsAny(rest, "萬", "万", "十", "個", "件", "款", "隻", "只") || rest != "" && (isDigit(rest[0]) || isLetter(rest[0])) {
		return // the next number, not this one's thousands
	}
	x.v += float64(d) * 1000
	x.end += n
}
