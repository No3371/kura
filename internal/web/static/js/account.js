import { api, esc, num } from "./util.js";
import { deviceProfile, member, onChange, profile, savedCount, signIn, signInDevice, signOut, trackedCount } from "./member.js";
import { popover } from "./popover.js";

// The header's account side: 登入 with its picker of demo personas, and the
// signed-in member's menu. There is nothing to authenticate, so the picker
// asks for no password and says why; a login form that accepted anything
// would pass the demonstration off as a real account system.

const CLOSE_ICON = `<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true"><path d="M3.5 3.5l9 9M12.5 3.5l-9 9"/></svg>`;

function buildPicker() {
  const dlg = document.createElement("dialog");
  dlg.className = "k-signin";
  dlg.setAttribute("aria-labelledby", "k-signin-h");
  dlg.innerHTML = `<div class="k-signin__in">
    <header class="k-signin__head"><h2 id="k-signin-h" tabindex="-1"></h2><button type="button" class="k-adv__icon" data-close aria-label="關閉" title="關閉">${CLOSE_ICON}</button></header>
    <p>這是示範登入：選一位示範會員就能進入，不需要密碼。他們是為了展示而做的，不是真實的使用者。</p>
    <p class="k-signin__status" role="status"></p>
    <ul class="k-signin__list"></ul>
    <p class="k-signin__kept"></p>
    <p class="k-signin__own">想用自己的名字？ <a href="/join" class="k-link">加入會員</a></p>
  </div>`;
  document.body.append(dlg);
  return dlg;
}

function rowHTML({ id, name, initial, blurb, count }) {
  const on = profile().id === id;
  return `<li><button type="button" class="k-signin__row" data-profile="${esc(id)}"${on ? ` aria-current="true"` : ""}>
    <span class="k-acct__initial" aria-hidden="true">${esc(initial)}</span>
    <span class="k-signin__who"><strong>${esc(name)}</strong><span>${esc(blurb)}</span></span>
    <span class="k-signin__n">${on ? `<span class="k-signin__on">使用中</span>` : ""}追蹤 ${num(count)} 筆</span>
  </button></li>`;
}

export function initAccount() {
  const guest = document.querySelector(".k-guest");
  const box = document.querySelector(".k-member");
  const tools = document.querySelector(".k-tools");
  const acct = box.querySelector(".k-acct");
  const menu = box.querySelector(".k-menu");
  const [who, kind] = menu.querySelector(".k-menu__head").children;
  const setMenu = popover({ wrap: box, button: acct, panel: menu, start: who });

  function paint() {
    const m = member();
    guest.hidden = !!m;
    box.hidden = !m;
    // A guest gets the bell and the heart with the first thing tracked, which
    // is when the pages promise a notice; before that the header is as drawn.
    tools.hidden = !m && trackedCount() === 0;
    tools.classList.toggle("is-guest", !m);
    for (const a of document.querySelectorAll(".k-header [data-watch-count]")) a.textContent = `追蹤清單（${num(trackedCount())}）`;
    if (!m) return;
    box.querySelector(".k-acct__initial").textContent = m.initial;
    box.querySelector(".k-acct__name").textContent = m.name;
    // Speech-input users say the label they see — the name, or on a phone its
    // initial — so the accessible name leads with it. Rejected: the fixed
    // 我的帳號 alone, which contains no visible text and cannot be spoken.
    acct.setAttribute("aria-label", `${m.name} · 我的帳號`);
    who.textContent = m.name;
    kind.textContent = m.kind === "device" ? "只存在這台裝置的會員" : "示範會員";
  }

  menu.querySelector("[data-signout]").addEventListener("click", () => {
    setMenu(false);
    signOut();
    guest.querySelector("[data-signin]").focus();
  });

  const dlg = buildPicker();
  const heading = dlg.querySelector("h2");
  const list = dlg.querySelector(".k-signin__list");
  const status = dlg.querySelector(".k-signin__status");
  const keptLine = dlg.querySelector(".k-signin__kept");
  let personas = [];

  function paintRows() {
    const own = deviceProfile();
    const rows = personas.map((p) => rowHTML({ ...p, count: savedCount(p.id) ?? p.watchlist.length }));
    if (own) rows.push(rowHTML({ ...own, blurb: "只存在這台裝置的會員", count: savedCount("device") }));
    list.innerHTML = rows.join("");
  }

  async function openPicker(title) {
    heading.textContent = title;
    const own = deviceProfile();
    const n = member() ? 0 : trackedCount();
    keptLine.hidden = n === 0;
    keptLine.textContent = `你以訪客身分追蹤的 ${num(n)} 筆會留著，登出後就看得到。`;
    dlg.querySelector(".k-signin__own").hidden = !!own;
    personas = [];
    paintRows();
    status.hidden = false;
    status.textContent = "載入中…";
    dlg.showModal();
    heading.focus();
    try {
      personas = (await api("/api/member")).personas;
      status.hidden = true;
      paintRows();
    } catch (err) {
      console.warn(err);
      status.textContent = "暫時無法載入示範會員，請稍後再試。";
    }
  }

  // Document-level, so any view can offer 登入 with the same attribute.
  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-signin]");
    if (!b || dlg.open) return;
    // The dialog gives focus back to what had it: a menu item would be hidden
    // by then, so its button takes focus first.
    if (menu.contains(b)) setMenu(false, { focus: true });
    openPicker(b.textContent.trim());
  });

  dlg.addEventListener("click", (e) => {
    // Only the backdrop has the dialog itself as target: the content fills it.
    if (e.target === dlg || e.target.closest("[data-close], a[href^='/']")) {
      dlg.close();
      return;
    }
    const id = e.target.closest("[data-profile]")?.dataset.profile;
    if (!id) return;
    dlg.close();
    if (id === "device") signInDevice();
    else signIn(personas.find((p) => p.id === id));
    acct.focus();
  });

  addEventListener("popstate", () => {
    if (dlg.open) dlg.close();
  });

  onChange(paint);
  paint();
}
