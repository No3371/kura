import { esc, pct } from "./util.js";

// 關於 Kura, 常見問題, 聯絡我們, 隱私權政策, 服務條款.
//
// These pages describe what the code does, so a change to what is stored,
// logged or sent to a third party must change 隱私權政策 with it. They name no
// person, company, address or reply time: Kura has none to give, and an
// invented one would read as real. Whether the chat gate is on is not in the
// overview, so its sentence is conditional rather than a claim about this
// server.

const REPO = "https://github.com/No3371/kura";

const ext = (href, text) =>
  `<a href="${href}" class="k-link" target="_blank" rel="noopener noreferrer">${text}<span class="k-sr">（另開視窗）</span></a>`;
const link = (href, text) => `<a href="${href}" class="k-link">${text}</a>`;
const p = (...texts) => texts.map((t) => `<p>${t}</p>`).join("");
const ul = (...items) => `<ul>${items.map((t) => `<li>${t}</li>`).join("")}</ul>`;
const qa = (...pairs) => pairs.map(([q, a]) => `<h3>${q}</h3><p>${a}</p>`).join("");

// sections: [heading, body HTML] in page order.
function page(title, lead, sections) {
  return `<div class="k-method">
  <nav aria-label="位置" class="k-crumb"><a href="/" class="k-link">首頁</a><span aria-hidden="true">/</span><span aria-current="page">${title}</span></nav>
  <h1>${title}</h1>
  <p class="k-method__lead">${lead}</p>
  ${sections.map(([h, body], i) => `<section class="k-dsec${i === sections.length - 1 ? " k-dsec--last" : ""}" aria-labelledby="s${i}-h"><h2 id="s${i}-h">${h}</h2>${body}</section>`).join("")}
</div>`;
}

export function renderAbout(el, ov) {
  const shops = [...new Set((ov.schemes || []).map((s) => s.shop))].map(esc).join("、");
  el.innerHTML = page("關於 Kura", "Kura（蔵，日文的倉庫）把日本二手精品店正在賣的包整理在一起，幫台灣買家看懂價格與成色。", [
    ["Kura 做什麼", p(`Kura 讀取${shops ? ` ${shops} ` : "店家"}的線上商店，記下在售的包、售價與成色等級，再和同型號的商品比較，算出參考行情。你可以搜尋型號、看同型號的價格分布，也可以請找包顧問幫你挑。`)],
    ["Kura 不做什麼", ul(
      "不賣包：每件商品都連到店家的商品頁，購買、付款與寄送都在店家完成。",
      "不代表店家：等級與說明都是店家的，Kura 只附上中文翻譯。",
      "不鑑定真偽：真偽與商品狀況以店家的說明為準。",
    )],
    ["這是一個示範", p(`Kura 是非商業的作品展示。商品、售價與行情來自店家的真實資料；會員、通知與「這週 N 人在找」是示範，哪些是真的、哪些是示範，寫在${link("/methodology", "行情怎麼算")}。原始碼公開在 ${ext(REPO, "GitHub")}。`)],
  ]);
}

export function renderFAQ(el, ov) {
  const m = ov.method;
  el.innerHTML = page("常見問題", "關於價格、成色和顧問，最常想知道的幾件事。", [
    ["價格與行情", qa(
      ["可以在 Kura 買包嗎？", "不行。Kura 只整理資料。看到喜歡的包，從商品頁的「到（店名）商品頁」連結過去，向店家購買。"],
      ["價格包含運費和稅嗎？", "沒有。新台幣價格是店家的日圓售價依頁尾匯率換算，未含國際運費與進口稅費。"],
      ["為什麼有些包沒有行情？", `同型號可以比較的商品不到 ${m.min_comps} 件，或店家沒有標出型號，Kura 就不估計。算法寫在${link("/methodology", "行情怎麼算")}。`],
      ["低於行情就值得買嗎？", `不一定。行情只是估計；皮革、尺寸、配件和瑕疵都會影響價格。低超過 ${pct(m.anomaly_pct)}% 的，Kura 會標示「異常低價」，請先看清楚店家的照片與備註。`],
    )],
    ["商品與成色", qa(
      ["成色等級是 Kura 評的嗎？", "不是。等級由各店家自己評，標準也不同；同樣是 A，在兩家店不一定一樣。"],
      ["Kura 會鑑定真偽嗎？", "不會。真偽與商品狀況以店家的說明為準。"],
      ["點過去發現已經賣掉或改價了？", `Kura 隔一段時間才讀一次店家，中間的變動還看不到，請以店家的商品頁為準。最近的讀取時間在頁尾和${link("/pipeline", "資料管線")}。`],
    )],
    ["顧問與會員", qa(
      ["顧問是真人嗎？", "不是，是程式。它用 Kura 的商品資料回答；標示「示範模式」時，只依規則搜尋，沒有使用 AI 模型。回答可能有錯，下單前請再看一次商品頁。"],
      ["需要註冊嗎？", "不用。Kura 沒有帳號系統：「登入」是選一位示範會員，「加入會員」是取個名字。名字和追蹤清單只存在這台裝置的瀏覽器裡。"],
      ["降價會通知我嗎？", "不會寄信或推播。追蹤之後的降價、售出、新上架或變得低於行情，只有打開 Kura 時會出現在站內通知。"],
    )],
  ]);
}

export function renderContact(el) {
  el.innerHTML = page("聯絡我們", "Kura 是公開在 GitHub 上的作品，問題和建議都在那裡處理。", [
    ["回報問題", p(`請到 ${ext(`${REPO}/issues`, "GitHub 的 Issues 頁面")}開一則 issue（需要 GitHub 帳號）。適合回報：`) + ul(
      "價格、型號或等級看起來不對：請附上 Kura 的頁面網址",
      "頁面壞掉或看不清楚",
      "你是店家，希望調整或移除自己的內容",
    ) + p("issue 是公開的，請不要寫個人資料或訂單內容。")],
    ["商品與訂單", p("商品狀況、真偽、購買、寄送與退貨，請直接問店家：Kura 沒有經手交易，也查不到訂單。每件商品的頁面都有店家的連結。")],
  ]);
}

export function renderPrivacy(el) {
  el.innerHTML = page("隱私權政策", "Kura 沒有帳號系統，程式不使用 cookie，也沒有流量分析工具。下面是你使用時實際會發生的資料往來。", [
    ["留在你的瀏覽器裡", p(
      "外觀設定、選了哪位示範會員、你在「加入會員」取的名字、追蹤清單、通知設定和已讀狀態，存在這台裝置的瀏覽器裡，清除網站資料就會消失。目前的顧問對話只留在這個分頁，關掉分頁或按「新對話」就清掉。",
      "要顯示追蹤的商品有什麼變動時，瀏覽器會把追蹤的商品與型號代碼，以及開始追蹤的時間，送到 Kura 的伺服器查詢。伺服器回覆後不保存這份清單。你取的名字不會送出。",
    )],
    ["和顧問說話時", p(
      "你的訊息和這段對話最近的內容，會由 Kura 的伺服器送到 AI 模型的服務商（Anthropic 或 OpenAI，依網站當時的設定）產生回答。標示「示範模式」時不會送給模型服務商。",
      "網站開啟濫用檢查時，這則訊息和同一段對話中你先前最多三則訊息，也會送到 TypeSafe 判斷是否濫用或離題。",
      "這些請求裡沒有你的 IP 位址。服務商如何保留內容，依它們自己的政策。請不要在對話裡寫姓名、電話、地址或付款資料。",
      "Kura 的伺服器只把對話放在記憶體裡，用來接續你的問題，重新啟動就清掉。伺服器記錄裡有處理時間、用量和檢查結果，不寫訊息內容。",
    )],
    ["IP 位址", p("使用顧問，或查詢追蹤的商品有什麼變動時，Kura 用你的 IP 位址限制頻率；顧問多次違規時，也用它暫停使用。這些只放在記憶體裡；位址被暫停時，會連同暫停時間寫進伺服器記錄。Kura 的程式不記錄其他瀏覽行為的 IP。網站的主機服務可能另有自己的連線記錄。")],
    ["你的瀏覽器會直接連到", ul(
      "店家的圖片主機：商品照片直接從店家載入，店家會看到你的 IP，以及請求來自 Kura 網站。",
      "Google Fonts：網頁字型從 Google 載入，Google 會看到你的 IP。",
    ) + p("點到店家或 GitHub 之後，適用那個網站自己的政策。")],
    ["有疑問", p(`請看${link("/contact", "聯絡我們")}。`)],
  ]);
}

export function renderTerms(el) {
  el.innerHTML = page("服務條款", "Kura 是非商業的示範網站，可以免費使用。使用前，請先知道這幾件事。", [
    ["資料與行情", p("商品資料抄自店家的公開頁面，可能過時或有錯；行情與信心是程式算出來的估計，不是報價，也不是購買建議。售價、存貨、成色與真偽，請以店家的商品頁為準。")],
    ["顧問", p("顧問的回答由程式產生，可能有錯。請用它找二手精品包；其他用途可能被婉拒。為了讓大家都能用，詢問有頻率與長度的限制，AI 回覆有每日總量，用完後改由示範模式回答；多次違規會暫停使用。")],
    ["店家的內容", p(`商品標題、照片與等級說明屬於各店家或其權利人。Kura 附上店名與連結，用於這個非商業的示範。權利人希望調整或移除時，請從${link("/contact", "聯絡我們")}告訴我們。`)],
    ["交易", p("Kura 不販售商品、不收款，也不是你和店家之間交易的一方。")],
    ["變動", p("這個網站可能隨時修改、暫停或關閉，示範會員與追蹤清單不保證保留。")],
  ]);
}
