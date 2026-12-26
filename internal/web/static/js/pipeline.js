import { api, esc, num, ymdhm } from "./util.js";

// 資料管線: where the data comes from, how often it is read, and the crawl log.
//
// Everything that can change per deploy — shops, cadence, thresholds, times —
// comes from /api/pipeline or the overview, never typed into the copy: a typed
// 「每天」 would keep promising it on a server that schedules nothing.

// How much of a shop Kura reads, per source. A shop absent from the data gets
// no clause: the page would otherwise describe reading a shop it never reads.
const REACH = {
  brandoff: "BRAND OFF 逐頁讀",
  grare: "GALLERY RARE 只讀每個品牌的第一頁",
  allu: "ALLU 由新到舊讀最前面幾頁，而且只收 ALLU 自己賣的（ALLU公式）",
};

const STATUS = {
  complete: "✓ 完整",
  partial: "部分",
  refresh: "前幾頁",
  failed: "⚠ 讀取失敗",
  running: "進行中",
  interrupted: "中斷",
};

const duration = (s) => (s % 3600 === 0 ? `${s / 3600} 小時` : `${Math.max(1, Math.round(s / 60))} 分鐘`);

function cadenceText(c, logged) {
  if (!c.full_s) return `這個網站目前沒有排定自動讀取${logged ? "，下面是已經做過的記錄" : ""}。`;
  const full = `每 ${duration(c.full_s)}把各店的品牌巡一輪`;
  if (!c.refresh_s) return `${full}。`;
  return `${full}；中間每 ${duration(c.refresh_s)}再看一次各品牌最前面 ${c.refresh_pages} 頁（店家能讀的頁數較少時以店家為準），找新上架和調價。`;
}

const when = (iso) => (iso ? ymdhm(iso) : "還沒有");
const n = (v) => `<td class="num">${num(v)}</td>`;

// A table wider than its column scrolls inside a named, focusable region, so
// the page itself never scrolls sideways and the keyboard can reach the rest.
function table(label, cls, head, rows) {
  return `<div class="k-dist__table k-pipe__log ${cls}" role="region" tabindex="0" aria-label="${label}"><table>
    <thead><tr>${head}</tr></thead><tbody>${rows}</tbody></table></div>`;
}

const RUN_HEAD = `<th scope="col">開始時間</th><th scope="col">店家</th><th scope="col">品牌</th>${
  ["頁數", "包款", "新發現", "價格變動", "標為已售出"].map((h) => `<th scope="col" class="num">${h}</th>`).join("")
}<th scope="col">狀態</th>`;

function runTable(label, runs) {
  return table(label, "", RUN_HEAD, runs.map((r) => `<tr><th scope="row">${ymdhm(r.started_at)}</th><td>${esc(r.shop)}</td><td>${esc(r.brand)}</td>${
    n(r.pages)}${n(r.seen)}${n(r.new)}${n(r.price_changes)}${n(r.gone)}<td>${STATUS[r.status] ?? ""}</td></tr>`).join(""));
}

function shopTable(shops) {
  const head = `<th scope="col">店家</th><th scope="col" class="num">在售</th><th scope="col">最近讀取</th><th scope="col">最近巡一輪</th><th scope="col">狀態</th>`;
  return table("各店的最近讀取", "k-pipe__shops", head, shops.map((s) => `<tr><th scope="row">${esc(s.shop)}</th>${n(s.active)}<td>${when(s.last_read)}</td><td>${when(s.last_full)}</td><td>${
    s.failing ? `⚠ ${num(s.failing)} 個品牌最近一次讀取失敗` : s.last_read ? "正常" : "還沒有"}</td></tr>`).join(""));
}

export async function renderPipeline(el, ov) {
  const p = await api("/api/pipeline");
  const shops = p.shops.map((s) => esc(s.shop)).join("、");
  const reach = p.shops.map((s) => REACH[s.source]).filter(Boolean).join("；");
  const fx = ov.fx.Provider === "fallback"
    ? "目前還沒有取得匯率，先用預設匯率換算。"
    : `日圓售價用 ${esc(ov.fx.Provider)} 的匯率換算成新台幣；使用中的匯率與日期寫在每一頁的頁尾。`;

  // Refreshes sit apart: at 17 runs an hour they would push the daily crawl out
  // of the log.
  const refreshes = p.refreshes.length ? `<details>
      <summary>前幾頁的更新記錄（最近 ${num(p.refreshes.length)} 筆）</summary>
      ${runTable("前幾頁的更新記錄", p.refreshes)}
    </details>` : "";
  const logged = p.runs.length + p.refreshes.length > 0;
  const log = !logged ? `<p>還沒有讀取記錄。</p>` : `${
    p.runs.length ? `${runTable("讀取記錄", p.runs)}
    <p class="k-pipe__note">「部分」表示這次沒有讀到清單的最後一頁，沒看到的商品不會因此算作售出。</p>` : ""}${refreshes}`;

  el.innerHTML = `<div class="k-method k-pipe">
  <nav aria-label="位置" class="k-crumb"><a href="/" class="k-link">首頁</a><span aria-hidden="true">/</span><span aria-current="page">資料管線</span></nav>
  <h1>資料管線</h1>
  <p class="k-method__lead">這一頁說明 Kura 的資料從哪裡來、多久看一次，並附上每次讀取的記錄。</p>

  <div class="k-pipe__cols">
    <section class="k-dsec" aria-labelledby="from-h"><h2 id="from-h">資料從哪裡來</h2>
      <p>資料來自${shops ? ` ${shops} ` : "店家"}線上商店公開的頁面。Kura 用自己的名義讀取，不假扮成一般瀏覽器；遵守網站的 robots.txt，同一家店一次只送一個請求，兩次之間留間隔。不接受機器人的店，Kura 不讀。</p>
      ${reach ? `<p>每家店能讀的範圍不同：${reach}。</p>` : ""}
      <p>${cadenceText(p.cadence, logged)}</p>
      <p>商品連續 ${p.gone_after_missed} 次在完整讀完的清單上都找不到，或店家的頁面已移除、標示售出，Kura 才標為「已找到新主人」。只讀前幾頁時，沒看到的商品不會算進去。</p>
    </section>
    <section class="k-dsec" aria-labelledby="calc-h"><h2 id="calc-h">數字怎麼算</h2>
      <p>行情是同型號商品售價的中位數，優先比較同一家店、同一個等級。樣本不夠時不估計，也不猜。</p>
      <p>${fx}</p>
      <p>信心、異常低價、售出天數與示範內容的完整說明，在<a href="/methodology" class="k-link">行情怎麼算</a>。</p>
    </section>
  </div>

  ${p.shops.length ? `<section class="k-dsec" aria-labelledby="shops-h"><h2 id="shops-h">各店的最近讀取</h2>
    ${shopTable(p.shops)}
  </section>` : ""}

  <section class="k-dsec k-dsec--last" aria-labelledby="log-h"><h2 id="log-h">讀取記錄</h2>
    ${log}
  </section>
</div>`;
}
