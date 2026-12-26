import { esc, ymd, pct } from "./util.js";
import { badgeHTML, NEAR_BAND } from "./card.js";

// 行情怎麼算: what each kind of number on Kura is and where it comes from.
//
// Every threshold this page states is read from the overview's method block
// (the radar's own constants) or card.js NEAR_BAND, never typed into the copy:
// a typed number would keep describing the old rule after the code changed.
// The page names no internal rank: how grades map across shops is not settled,
// and stating it here would read as a commitment. When each shop was last read
// is on 資料管線, from the crawl log.
export function renderMethodology(el, ov) {
  const m = ov.method;
  const band = pct(NEAR_BAND);
  const deal = pct(m.deal_min_pct);
  const anomaly = pct(m.anomaly_pct);
  const n = m.min_comps;
  const days = m.min_sold_history_days;
  const trendDays = m.trend_days;
  const schemes = ov.schemes || [];
  const shops = [...new Set(schemes.map((s) => s.shop))];
  // An empty DB has no epoch, and Go encodes the unset time as
  // "0001-01-01T00:00:00Z": a truthiness check on the string would accept it
  // and print 「自 0001/01/01 起記錄」. Date.parse gives that a negative value
  // and a missing field NaN, so `> 0` rejects both.
  const since = Date.parse(ov.overview?.since) > 0 ? ov.overview.since : null;

  const source = [
    shops.length ? `目前的資料來自 ${shops.map(esc).join("、")} 的線上商店。` : "",
    "商品、售價、照片與成色等級，都照店家刊登的內容呈現；等級說明的中文是 Kura 的翻譯，「」內是店家的原文。",
    since ? `Kura 自 ${ymd(since)} 起記錄。` : "",
  ].join("");

  const ladders = schemes.map((s) => {
    const ref = s.ref
      ? ` · <a class="k-link" href="${esc(s.ref)}" target="_blank" rel="noopener noreferrer">店家的等級說明<span class="k-sr">（另開視窗）</span></a>`
      : "";
    const rows = (s.grades || []).map((g) => `<div><dt><span class="k-grade">${esc(g.label)}</span></dt><dd>${esc(g.desc_zh)}${
      g.desc_ja ? `<span class="k-method__ja" lang="ja">「${esc(g.desc_ja)}」</span>` : ""
    }</dd></div>`).join("");
    return `<p>${esc(s.name)}（${esc(s.graded)}）${ref}</p><dl class="k-method__dl">${rows}</dl>`;
  }).join("");

  const badges = [
    [{ state: "below", pct: "N" }, `售價比行情低 ${band}% 以上；N 是實際低多少。`],
    [{ state: "low" }, `也低了 ${band}% 以上，但估價信心低，僅供參考。`],
    [{ state: "near" }, `和行情相差不到 ${band}%。`],
    [{ state: "above", pct: "N" }, `比行情高 ${band}% 以上。`],
    [{ state: "anomaly" }, `比行情低超過 ${anomaly}%。低這麼多，通常代表標題沒寫的瑕疵、缺件或版本差異，購買前請先看店家的照片與備註。`],
    [{ state: "none" }, `同型號可以比較的商品不到 ${n} 件，暫不估計。`],
  ].map(([v, text]) => `<div><dt>${badgeHTML(v)}</dt><dd>${text}</dd></div>`).join("");

  el.innerHTML = `<div class="k-method">
  <nav aria-label="位置" class="k-crumb"><a href="/" class="k-link">首頁</a><span aria-hidden="true">/</span><span aria-current="page">行情怎麼算</span></nav>
  <h1>行情怎麼算</h1>
  <p class="k-method__lead">Kura 上的數字分三種：店家刊登的資料、由這些資料算出來的行情與統計，以及為了展示設計而做的示範內容。這一頁說明每一種怎麼來。</p>

  <section class="k-dsec" id="source" aria-labelledby="source-h"><h2 id="source-h">店家資料</h2>
    <p>${source}</p>
    <p>每次讀取店家的時間與結果，列在<a href="/pipeline" class="k-link">資料管線</a>。</p>
    <p>售價以日圓刊登，Kura 用頁尾標示的匯率換算成新台幣，未含國際運費與進口稅費。Kura 不販售商品：每件商品都連到店家自己的商品頁，購買、付款與寄送都在店家完成。</p>
    ${ladders}
  </section>

  <section class="k-dsec" id="fair" aria-labelledby="fair-h"><h2 id="fair-h">行情估價</h2>
    <p>行情是同品牌、同型號（有型號編號時以編號為準）的在架與近期下架商品售價的中位數。比較時優先找同一家店、同一個等級的商品：同店同等級有 ${n} 件以上，就取它們的中位數（同店同等級中位數）。</p>
    <p>不到 ${n} 件時，Kura 把同型號在各家店、各等級的價格換算到這件的等級，再取中位數（跨等級換算）。這個換算只是估價用的參考，不會取代店家的等級：頁面上的等級一律是店家自己的等級與說明。同型號可以比較的商品不到 ${n} 件時，不估計行情。</p>
    <p>信心表示這個估計有多可靠。同店同等級的樣本越多、價格越集中，信心越高；跨等級換算的估計最高是「中」。價格很分散（可能混有不同皮革、尺寸或限定版）時信心會調降；沒有型號編號、只能用名稱分組的估計一律是「低」，僅供參考。</p>
    <p>商品頁與型號頁的「同型號價格分布」，畫的是同型號在售與已售出商品依店家等級分組的售價，已售出的商品標在 Kura 最後記錄到的售價。中位數與表格只算在售商品，和顧問引用的是同一組數字。</p>
    <p>首頁「大家都在找」與型號目錄上的「行情」，是這個型號所有在售商品的中位數，不分店家與等級，和單件商品的行情估價不同。</p>
  </section>

  <section class="k-dsec" id="badges" aria-labelledby="badges-h"><h2 id="badges-h">標籤怎麼看</h2>
    <dl class="k-method__dl">${badges}</dl>
    <p>「價格最美」收錄比行情低 ${deal}% 以上、估價信心不是「低」、也不是異常低價的在售商品，依低於行情的幅度排序；信心「中」的估計排序時會打折。${
      band < deal ? `所以標示「低於行情」但低不到 ${deal}% 的商品，不會出現在價格最美。` : ""
    }</p>
    <p>「近期降價」收錄 Kura 記錄到最近一次調價是降價、而且發生在 ${m.drop_days} 天內的在售商品，最近降的排在前面。Kura 開始記錄之前的降價不在裡面。</p>
  </section>

  <section class="k-dsec" id="history" aria-labelledby="history-h"><h2 id="history-h">需要時間累積的數字</h2>
    <p>已售出件數、找到新主人的天數與售出率，要看商品從上架到售出的過程，需要累積記錄。Kura 的記錄滿 ${days} 天之前，這些數字一律顯示「資料不足」：不是 0，也不代表賣不掉。${
      ov.overview?.sold_stats_ready ? `目前的記錄已滿 ${days} 天，這些數字已經開始計算。` : `目前的記錄還不到 ${days} 天。`
    }</p>
    <p>商品從店家的頁面下架時，Kura 把它標為「已找到新主人」；店家通常不公開成交，這是 Kura 的推定。找到新主人的天數只計算 Kura 看著它上架的商品：開始記錄時已經在架上的商品，不知道真正的上架日，不列入。型號頁的「平均找到新主人」顯示的是這些天數的中位數，不會被少數放了很久的商品拉高。</p>
    <p>商品頁的「售價變化」從 Kura 第一次看到這件商品時的售價畫起；之後查看店家時發現調價，才記下新的售價，價格沒變的查看不另外記錄。線畫到今天；已找到新主人的商品，畫到 Kura 把它標為已找到新主人的那天。</p>
    <p>型號頁的「近 ${trendDays} 天開價」比的是店家開的價，不是成交價。Kura 只拿同一家店、同一個等級的商品，比較 ${trendDays} 天前在架的與現在在售的中位數，再合成一個百分比，所以多進幾件等級較好、比較貴的包，不會被當成漲價。兩邊各要有 ${m.trend_min_listings} 件以上可以比較，店家的記錄也要滿 ${trendDays} 天，否則顯示「資料不足」；只有名稱、沒有型號編號的也不比較。變化不到 ${pct(m.trend_min_pct)}%，或拿掉其中任何一件就不成立時，寫「沒有明顯變化」。首頁只在有明顯漲跌時才顯示。</p>
  </section>

  <section class="k-dsec k-dsec--last" id="demo" aria-labelledby="demo-h"><h2 id="demo-h">哪些是示範</h2>
    <p>Kura 還沒有真的會員服務。以下內容是為了展示設計而做的示範，不是真實使用者的資料：</p>
    <ul>
      <li><strong>登入與示範會員</strong>：沒有帳號系統，也沒有密碼。「登入」是選一位示範會員進入；「加入會員」建立的會員只存在你的瀏覽器裡。會員、追蹤清單和設定都存在這台裝置，登出後各自保留，可以在<a href="/settings" class="k-link">通知設定</a>裡清除。</li>
      <li><strong>追蹤清單</strong>：示範會員追蹤的型號與商品，是 Kura 從店家的商品裡挑出來的，追蹤日期也是示範的。你自己按的「追蹤」是真的，從按下的那一刻開始算。</li>
      <li><strong>通知</strong>：依追蹤清單和 Kura 的記錄算出來：追蹤之後記錄到的降價、售出、型號裡新出現的一件，或變得低於行情。沒有記錄到就沒有通知。通知只出現在 Kura 裡，不會寄出；查詢時會送出追蹤了哪些商品和型號、從何時開始追蹤，Kura 不會存下來。</li>
      <li><strong>大家都在找</strong>：「這週 N 人在找」需要真實使用者的瀏覽與追蹤資料，Kura 還沒有，所以這個人數是示範的：由 Kura 記錄到這個型號的件數，乘上每週更換的隨機係數產生。首頁的排名依這個人數；同一個型號在首頁和型號頁的人數相同。卡片上的行情、在售件數、近 ${trendDays} 天開價與找到新主人的天數是真實資料。</li>
    </ul>
    <p>除此之外，頁面上的數字都來自店家資料，或由它算出。顧問回答裡的價格、行情與件數，和頁面用的是同一套計算；顧問標示「示範模式」時，回答是依規則搜尋的結果，沒有經過 AI 分析。</p>
  </section>
</div>`;
}
