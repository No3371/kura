package advisor

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/No3371/kura/internal/listing"
	"github.com/No3371/kura/internal/radar"
)

var ordinals = []string{"第一件", "第二件", "第三件", "第四件", "第五件", "第六件", "第七件", "第八件", "第九件", "第十件"}

func ordinal(n int) string {
	if n >= 1 && n <= len(ordinals) {
		return ordinals[n-1]
	}
	return fmt.Sprintf("第 %d 件", n)
}

// compared is one listing of a comparison, by the name the shopper used.
type compared struct {
	label string
	it    radar.Item
}

// comparedIDs resolves what a comparison names; ask is the reply when it
// cannot.
func (t *mockTurn) comparedIDs(q mockQuery) (labels, ids []string, ask reply) {
	add := func(label, id string) {
		if !slices.Contains(ids, id) {
			labels, ids = append(labels, label), append(ids, id)
		}
	}
	nths := q.Nths
	switch {
	case len(q.IDs) > 1:
		for i, id := range q.IDs {
			add(ordinal(i+1), id)
		}
		return labels, ids, ask
	case len(nths) == 0 && (q.This || q.Vague):
		add("這件", t.mem.Focus)
		if q.ID != "" {
			add("另一件", q.ID)
		}
		if q.Nth != 0 {
			nths = []int{q.Nth}
		}
	case len(nths) == 0:
		for i := range t.mem.Shown {
			nths = append(nths, i+1)
		}
	}
	for _, n := range nths {
		id, ask := t.target(mockQuery{Nth: n})
		if id == "" {
			return nil, nil, ask
		}
		if n < 0 {
			n = len(t.mem.Shown)
		}
		add(ordinal(n), id)
	}
	return labels, ids, ask
}

// compare sets listings side by side on what the shops state and Kura works
// out from it. It names the better one per point, not overall: which point
// matters is the shopper's call, and how a bag looks is in no field here.
func (t *mockTurn) compare(q mockQuery) (reply, error) {
	labels, ids, ask := t.comparedIDs(q)
	switch {
	case len(ask.text) > 0:
		return ask, nil
	case len(ids) < 2:
		return reply{text: []string{"這是同一件，請告訴我另一件是第幾件。"}, prompts: []string{"第一件詳細說明"}}, nil
	case len(ids) > mockShown:
		return reply{text: []string{fmt.Sprintf("一次最多比 %d 件，請告訴我是哪幾件，例如「第一件跟第二件哪個比較好」。", mockShown)},
			prompts: []string{"第一件跟第二件哪個比較好"}}, nil
	}
	var xs, live []compared
	for i, id := range ids {
		it, _, err := t.get(id)
		if err != nil {
			return t.notFound(id, err)
		}
		x := compared{labels[i], it}
		xs = append(xs, x)
		if it.Status == "active" {
			live = append(live, x)
		}
	}

	r := reply{}
	var b []string
	for _, x := range xs {
		b = append(b, fmt.Sprintf("- **%s** %s", x.label, oneLine(x.it)))
		r.items = append(r.items, x.it)
	}
	r.add(strings.Join(b, "\n"))
	if len(live) < 2 {
		if len(live) == 1 {
			r.add(fmt.Sprintf("還在售的只有%s。", live[0].label))
		} else {
			r.add("這幾件都已經找到新主人。")
		}
	} else {
		r.add(strings.Join(comparePoints(live), "\n"), compareAdvice(live))
	}
	r.add(limitsLine(q), t.fxLine())
	// 「第一件」 keeps meaning the list on screen, unless this is the list.
	if len(q.IDs) > 1 {
		t.mem = mockMemo{Shown: ids, Seen: ids}
	}
	t.mem.Focus = ""
	for i := range min(2, len(t.mem.Shown)) {
		r.prompts = append(r.prompts, ordinal(i+1)+"詳細說明")
	}
	return r, nil
}

// lead words the one ahead: 較低 of two, 最低 of more.
func lead(xs []compared, word string) string {
	if len(xs) == 2 {
		return "較" + word
	}
	return "最" + word
}

// first is the listing ahead by less, or nil when the front is shared.
func first(xs []compared, less func(a, b radar.Item) int) *compared {
	s := slices.Clone(xs)
	slices.SortStableFunc(s, func(a, b compared) int { return less(a.it, b.it) })
	if less(s[0].it, s[1].it) == 0 {
		return nil
	}
	return &s[0]
}

func byPrice(a, b radar.Item) int { return cmp.Compare(a.PriceTWD, b.PriceTWD) }

// gradeStep is where a listing's grade sits on its own shop's ladder, best
// first; -1 for a grade the shop's ladder does not hold.
func gradeStep(it radar.Item) int {
	sc, _ := listing.SchemeFor(it.Source)
	return slices.IndexFunc(sc.Grades, func(g listing.Grade) bool { return g.Code == it.Condition.Code })
}

func byGrade(a, b radar.Item) int { return cmp.Compare(gradeStep(a), gradeStep(b)) }

// gradesComparable: only one shop's own grades rank against each other.
func gradesComparable(xs []compared) bool {
	return !slices.ContainsFunc(xs, func(x compared) bool { return x.it.Source != xs[0].it.Source || gradeStep(x.it) < 0 })
}

// solid reports an estimate worth comparing by.
func solid(it radar.Item) bool {
	return it.Fair != nil && it.Fair.Confidence != "low" && !it.Fair.Anomaly
}

func comparePoints(xs []compared) []string {
	var b []string
	if x := first(xs, byPrice); x != nil {
		b = append(b, "- **售價**："+x.label+lead(xs, "低")+"。")
	} else {
		b = append(b, "- **售價**：最低的不只一件，價格相同。")
	}

	var unsure []string
	for _, x := range xs {
		if !solid(x.it) {
			unsure = append(unsure, x.label)
		}
	}
	x := first(xs, func(a, b radar.Item) int {
		if !solid(a) || !solid(b) {
			return 0
		}
		// Whole percents, as the listing lines above print them: a lead below
		// that would name a winner between two 「低 49%」.
		return cmp.Compare(math.Round(b.Fair.DealPct*100), math.Round(a.Fair.DealPct*100))
	})
	switch {
	case len(unsure) > 0:
		b = append(b, "- **和行情比**："+strings.Join(unsure, "、")+"沒有可靠的估計，這一項不比。")
	case x == nil:
		b = append(b, "- **和行情比**：差不多。")
	case x.it.Fair.DealPct < nearBand:
		b = append(b, "- **和行情比**：沒有一件明顯低於行情。")
	default:
		b = append(b, "- **和行情比**："+x.label+lead(xs, "低")+"。")
	}

	var grades []string
	for _, x := range xs {
		if d := strings.TrimRight(x.it.Condition.DescZH, "。"); d != "" {
			grades = append(grades, x.label+"「"+d+"」")
		}
	}
	s := "- **成色**："
	switch {
	case !gradesComparable(xs):
		s += "等級由各店自己評，標準不同，不能直接比。"
	case first(xs, byGrade) != nil:
		s += first(xs, byGrade).label + "的店家等級" + lead(xs, "高") + "。"
	default:
		s += "店家等級最高的不只一件，等級相同。"
	}
	if len(grades) > 0 {
		s += "店家的說明：" + strings.Join(grades, "，") + "。"
	}
	b = append(b, s)

	for _, f := range []struct {
		name string
		of   func(radar.Item) string
	}{
		{"付屬品", func(it radar.Item) string { return it.Accessories }},
		{"店家備註", func(it radar.Item) string { return it.Notes }},
	} {
		var has []string
		for _, x := range xs {
			if v := strings.TrimRight(f.of(x.it), "。"); v != "" {
				has = append(has, x.label+"「"+v+"」")
			}
		}
		if len(has) > 0 {
			b = append(b, "- **"+f.name+"**："+strings.Join(has, "，")+"。")
		}
	}
	return b
}

// compareAdvice says which to look at first for which reason.
func compareAdvice(xs []compared) string {
	const rest = "款式、尺寸合不合用，請看商品頁的照片。"
	s := ""
	if slices.ContainsFunc(xs, func(x compared) bool {
		return x.it.GroupKey == "" || x.it.Brand != xs[0].it.Brand || x.it.GroupKey != xs[0].it.GroupKey
	}) {
		s = "這幾件不是同一個型號，行情各算各的。"
		if len(xs) == 2 {
			s = "兩件是不同型號，行情各算各的。"
		}
	}
	cheap := first(xs, byPrice)
	if cheap == nil {
		return s + rest
	}
	// An anomalous price is a warning, not a reason to pick it.
	if f := cheap.it.Fair; f != nil && f.Anomaly {
		return s + cheap.label + "雖然便宜，但價格異常低，請先向店家確認狀況。" + rest
	}
	if !gradesComparable(xs) {
		return s + "想省預算，可以先看" + cheap.label + "。" + rest
	}
	best := first(xs, byGrade)
	switch {
	case best == nil && byGrade(cheap.it, bestGraded(xs)) == 0:
		s += cheap.label + "等級不輸，售價" + lead(xs, "低") + "，可以先看。"
	case best == nil:
		s += "想省預算，可以先看" + cheap.label + "。"
	case best.it.ID == cheap.it.ID:
		s += best.label + "等級" + lead(xs, "高") + "，售價也" + lead(xs, "低") + "，可以先看。"
	default:
		s += "想省預算看" + cheap.label + "，想要成色好看" + best.label + "。"
	}
	return s + rest
}

func bestGraded(xs []compared) radar.Item {
	return slices.MinFunc(xs, func(a, b compared) int { return byGrade(a.it, b.it) }).it
}

// brands answers 「有哪些品牌」 with what is in sale now, not with the list of
// brands Kura could read.
func (t *mockTurn) brands(q mockQuery) (reply, error) {
	var o marketOut
	if _, err := t.run("market_overview", overviewInput{}, &o); err != nil {
		return reply{}, err
	}
	var b, names []string
	for _, br := range listing.Brands {
		if o.ByBrand[br.Name] > 0 {
			names = append(names, br.Name)
		}
	}
	r := reply{prompts: introPrompts}
	if len(names) == 0 {
		r.add("目前沒有在售的商品。")
		return r, nil
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(o.ByBrand[b], o.ByBrand[a]) })
	for _, n := range names {
		br, _ := listing.BrandByName(n)
		b = append(b, fmt.Sprintf("- %s %s：%d 件", br.ZH, n, o.ByBrand[n]))
	}
	r.add(fmt.Sprintf("目前有 %d 個品牌的商品在售，共 %d 件：", len(names), o.Active), strings.Join(b, "\n"))
	if in := withFilters(searchInput{Brand: q.Brand, ModelCode: q.Code, Keywords: q.Keywords}, q); q.hasFilter() {
		if c := t.conditions(in, q); c != t.conditions(searchInput{}, q) {
			r.add(fmt.Sprintf("這是全部商品的件數，沒有套用「%s」。說出品牌，我再照條件找。", c))
		}
	}
	r.prompts = []string{names[0] + " 的包", names[0] + " 的行情"}
	return r, nil
}

// untracked answers a message about something Kura has no data on: the brands
// it does have, or the bags of the brand named.
func (t *mockTurn) untracked(q mockQuery) (reply, error) {
	if len(q.NotBrands) > 0 && q.Brand == "" {
		r, err := t.brands(mockQuery{})
		r.text = append([]string{untrackedLine(q)}, r.text...)
		return r, err
	}
	r := reply{text: []string{untrackedLine(q)}, prompts: introPrompts}
	if q.Brand != "" {
		r.add(fmt.Sprintf("想找 %s 的包，可以告訴我包型或預算。", q.Brand))
		r.prompts = []string{q.Brand + " 的包", q.Brand + " 的行情"}
	} else {
		r.add("想找包，可以告訴我品牌、包型或預算。")
	}
	return r, nil
}
