import { esc, num, pct } from "./util.js";
import { clearAll, deviceProfile, isOn, join, onChange, persisted, profile, savedCount, setOn, signInDevice } from "./member.js";
import { go } from "./nav.js";

// 通知設定 (/settings) and 加入會員 (/join): two small forms over the profiles
// member.js keeps on this device. Neither sends anything to the server.

const crumb = (label) => `<nav aria-label="位置" class="k-crumb"><a href="/" class="k-link">首頁</a><span aria-hidden="true">/</span><span aria-current="page">${label}</span></nav>`;

// 通知設定

let dealPct = 0; // the radar's own 低於行情 floor, from the overview
let drawnFor = ""; // whose settings are on screen

const TOGGLES = [
  ["drop", "降價", () => "追蹤的商品調低售價時"],
  ["new", "新上架", () => "追蹤的型號有新的一件時"],
  ["below", "低於行情", () => `追蹤的商品變得低於行情 ${dealPct}% 以上，或型號裡有一件降到這樣的價位時`],
  ["gone", "已找到新主人", () => "追蹤的商品售出時"],
];

const whose = () => {
  const p = profile();
  return p.kind === "guest" ? "訪客的設定。" : `${p.name} 的設定；換一位會員，設定是分開的。`;
};

function togglesHTML() {
  return TOGGLES.map(([type, label, note]) => `<label class="k-switch">
      <input type="checkbox" data-notify="${type}"${isOn(type) ? " checked" : ""} aria-describedby="nt-${type}">
      <span><strong>${label}</strong><span id="nt-${type}">${note()}</span></span>
    </label>`).join("");
}

export function renderSettings(el, ov) {
  dealPct = pct(ov.method.deal_min_pct);
  drawnFor = profile().id;
  el.innerHTML = `<div class="k-method k-set" data-view="settings">
  ${crumb("通知設定")}
  <h1>通知設定</h1>
  <p class="k-method__lead">通知只會出現在 Kura 裡（右上角的鈴鐺），不會寄信，也不會傳簡訊。</p>
  <section class="k-dsec" aria-label="通知">
    <p data-set-who>${esc(whose())}</p>
    <fieldset class="k-set__list"><legend>想看到哪些通知</legend>${togglesHTML()}</fieldset>
    <p class="k-set__live" role="status" data-set-saved></p>
  </section>
  <section class="k-dsec k-dsec--last" aria-labelledby="set-data"><h2 id="set-data">這台裝置上的資料</h2>
    <p>會員、追蹤清單和設定都存在這個瀏覽器裡。查看變動時，瀏覽器會把追蹤了哪些商品和型號、從何時開始追蹤，送到 Kura 查詢，Kura 不會存下來。</p>
    <button type="button" class="k-pbtn" data-clear>清除全部資料</button>
    <div class="k-set__confirm" role="group" aria-labelledby="set-sure" hidden>
      <p id="set-sure" tabindex="-1">所有會員和追蹤清單都會從這台裝置刪除，無法復原。</p>
      <button type="button" class="k-pbtn k-pbtn--fill" data-clear-yes>確定清除</button>
      <button type="button" class="k-pbtn" data-clear-no>取消</button>
    </div>
    <p class="k-set__live" role="status" data-set-cleared></p>
  </section>
</div>`;
}

const settings = () => document.querySelector('[data-view="settings"]');

// A sign-in, a sign-out or another tab can change what the boxes should show.
// They are updated in place: re-rendering would drop the focus of the box just
// pressed.
onChange(() => {
  const el = settings();
  if (!el) return;
  for (const box of el.querySelectorAll("[data-notify]")) box.checked = isOn(box.dataset.notify);
  el.querySelector("[data-set-who]").textContent = whose();
  if (drawnFor !== profile().id) el.querySelector("[data-set-saved]").textContent = "";
  drawnFor = profile().id;
});

document.addEventListener("change", (e) => {
  const box = e.target.closest("[data-notify]");
  if (!box) return;
  setOn(box.dataset.notify, box.checked);
  settings().querySelector("[data-set-saved]").textContent = persisted()
    ? "已儲存在這台裝置。"
    : "瀏覽器不允許儲存，重新整理或關掉這個分頁後，設定就會消失。";
});

document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-clear], [data-clear-yes], [data-clear-no]");
  if (!b) return;
  const el = settings();
  const ask = el.querySelector("[data-clear]");
  const confirm = el.querySelector(".k-set__confirm");
  const live = el.querySelector("[data-set-cleared]");
  const asking = b === ask;
  ask.hidden = asking;
  confirm.hidden = !asking;
  live.textContent = "";
  if (asking) {
    // The sentence, not a button: a second Enter must not confirm unread.
    confirm.querySelector("p").focus();
    return;
  }
  if (b.hasAttribute("data-clear-yes")) {
    clearAll();
    live.textContent = "已清除。";
  }
  ask.focus();
});

// 加入會員

const movesIn = () => {
  const n = savedCount("guest");
  return n ? `你以訪客身分追蹤的 ${num(n)} 筆會一起帶進來。` : "";
};

export function renderJoin(el) {
  const own = deviceProfile();
  const body = own
    ? `<p>這台裝置已經有「${esc(own.name)}」${profile().id === "device" ? "，你正在使用" : ""}。</p>
      ${profile().id === "device" ? "" : `<p><button type="button" class="k-pbtn k-pbtn--fill" data-enter-device>以這位會員進入</button></p>`}
      <p>想重新開始，可以到<a href="/settings" class="k-link">通知設定</a>清除資料。</p>`
    : `<ul>
        <li>這是示範用的會員，只存在這台裝置的瀏覽器裡；換裝置或清除瀏覽器資料後就沒有了。</li>
        <li>你的名字不會傳給 Kura。查看變動時，只會送出追蹤了哪些商品和型號、從何時開始追蹤，Kura 不會存下來。</li>
        <li data-join-n${movesIn() ? "" : " hidden"}>${movesIn()}</li>
      </ul>
      <form class="k-joinf" novalidate>
        <label for="join-name">顯示名稱</label>
        <input id="join-name" class="k-field" name="name" type="text" maxlength="12" autocomplete="off" aria-describedby="join-err">
        <p id="join-err" class="k-joinf__err" role="alert"></p>
        <button type="submit" class="k-pbtn k-pbtn--fill">加入</button>
      </form>`;
  el.innerHTML = `<div class="k-method k-join-page" data-view="join">
  ${crumb("加入會員")}
  <h1>加入會員</h1>
  <p class="k-method__lead">取一個名字就好。不用電子郵件，也沒有密碼。</p>
  ${body}
</div>`;
}

// Both states name things a sign-in, a sign-out or a 追蹤 in the advisor panel
// changes. With the form on screen only its count follows: a repaint would
// lose the name being typed.
onChange(() => {
  const el = document.querySelector('[data-view="join"]');
  if (!el) return;
  const line = el.querySelector("[data-join-n]");
  if (!line) renderJoin(el.parentElement);
  else if (!deviceProfile()) {
    line.textContent = movesIn();
    line.hidden = !movesIn();
  }
});

// preventDefault matters beyond staying in the app: a native GET would put the
// name in the query string and so send it to the server.
document.addEventListener("submit", (e) => {
  if (!e.target.matches("form.k-joinf")) return;
  e.preventDefault();
  // Made in another tab meanwhile: show that one instead of replacing it.
  if (deviceProfile()) return go("/join");
  const input = e.target.elements.name;
  // A name of zero-width characters alone would leave the header blank.
  const typed = input.value.trim();
  const name = /[^\p{Cf}\p{Z}]/u.test(typed) ? typed : "";
  e.target.querySelector(".k-joinf__err").textContent = name ? "" : "請填一個名字。";
  if (!name) {
    input.setAttribute("aria-invalid", "true");
    input.focus();
    return;
  }
  join(name);
  go("/watchlist");
});

document.addEventListener("click", (e) => {
  if (!e.target.closest("[data-enter-device]")) return;
  signInDevice();
  go("/watchlist");
});
