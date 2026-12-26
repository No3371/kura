import { esc, md, num, twd } from "./util.js";
import { badgeHTML, PENDING_ICON, valuation } from "./card.js";
import { entries, onChange, persisted, profile, setTracked } from "./member.js";
import { fetchWatch, watchSig } from "./watch.js";

// 追蹤清單 at /watchlist: every entry of the active profile, guest included,
// with what changed since it was tracked. The figures then and now both come
// from /api/watch; this page only words and subtracts them.

const isModel = (key) => key.startsWith("model:");
const cacheKey = (en) => `${en.key}|${en.at}`;

let view = null; // { minComps, drawn, seq } for the list on screen
// What the server said about each entry since the page opened, so un-tracking
// and its undo repaint at once instead of asking again.
let cache = new Map();

async function ask(list) {
  const got = await fetchWatch(list);
  const by = new Map(got.entries.map((en) => [en.key, en]));
  for (const en of list) cache.set(cacheKey(en), by.get(en.key));
}

export async function renderWatchlist(el, ov) {
  cache = new Map();
  const v = { minComps: ov.method.min_comps, drawn: "", seq: 0 };
  let list;
  // Again if the list changed meanwhile: repaint only watches a page on screen.
  while (v.drawn !== watchSig()) {
    list = entries();
    v.drawn = watchSig();
    await ask(list);
  }
  view = v;
  el.innerHTML = `<div class="k-wl" data-view="watchlist">
    <div class="k-wl__undo" role="status"></div>
    <div data-wl-body>${bodyHTML(list)}</div>
  </div>`;
}

// Lines

const priceMove = (a, b) => `${twd(a)} → ${twd(b)}，${b < a ? "便宜了" : "貴了"} ${twd(Math.abs(b - a))}`;

function listingLine(en, info) {
  const it = info.item;
  const parts = [`追蹤於 ${md(en.at)}`];
  // 0 is a list page that showed no price, not a price to compare with.
  const known = info.then_twd > 0 && it.price_twd > 0;
  const moved = known && info.then_twd !== it.price_twd;
  if (it.status !== "active") {
    if (it.gone_at) parts.push(`${md(it.gone_at)} 找到新主人`);
    if (moved) parts.push(priceMove(info.then_twd, it.price_twd));
  } else if (known) parts.push(moved ? priceMove(info.then_twd, it.price_twd) : "價格沒有變動");
  return parts.join(" · ");
}

function modelLine(en, m) {
  const parts = [`追蹤於 ${md(en.at)}`, m.new_since ? `之後新上架 ${num(m.new_since)} 件` : "之後還沒有新上架"];
  // A median over one or two listings moves with either of them; the same
  // floor as a valuation's keeps that from reading as a market move.
  if (m.median_then_twd !== m.median_twd && Math.min(m.active, m.active_then) >= view.minComps) {
    parts.push(`行情 ${twd(m.median_then_twd)} → ${twd(m.median_twd)}`);
  }
  return parts.join(" · ");
}

// Rows

function rowHTML(en, { href, mat, brand, name, sub, price, line, sold = false }) {
  const label = name || "這一筆";
  return `<li class="k-wl__row${sold ? " is-sold" : ""}">
    ${href ? `<a class="k-want__mat" href="${href}" tabindex="-1" aria-hidden="true">${mat}</a>` : `<span class="k-want__mat" aria-hidden="true">${mat}</span>`}
    <div class="k-wl__id">
      ${brand ? `<span class="k-want__brand">${esc(brand)}</span>` : ""}
      ${href ? `<a class="k-wl__model k-link" href="${href}">${esc(name)}</a>` : ""}
      ${sub ? `<span class="k-wl__sub">${sub}</span>` : ""}
      <p class="k-wl__line">${esc(line)}</p>
    </div>
    <div class="k-wl__price">${price}</div>
    <button type="button" class="k-wl__un k-link" data-untrack="${esc(en.key)}" data-name="${esc(label)}" aria-label="取消追蹤 ${esc(label)}">取消追蹤</button>
  </li>`;
}

const photo = (url) => (url ? `<img src="${esc(url)}" alt="" loading="lazy">` : PENDING_ICON);

function listingRow(en, info) {
  const it = info.item;
  const sold = it.status !== "active";
  const grade = it.condition?.label ? `<span class="k-grade">${esc(it.condition.label)}</span>` : "";
  return rowHTML(en, {
    href: `/listing/${encodeURIComponent(it.id)}`,
    mat: photo(it.photo_pending ? "" : it.image_url),
    brand: it.brand,
    name: it.model_name || it.title,
    sub: `${grade}<span>${esc(it.source_name || it.source)}</span>`,
    price: sold
      ? `<span class="k-wl__last">最後售價 <span class="k-price">${twd(it.price_twd)}</span></span><span class="k-detail__sold">已找到新主人</span>`
      : `<span class="k-price">${twd(it.price_twd)}</span>${badgeHTML(valuation(it))}`,
    line: listingLine(en, info),
    sold,
  });
}

function modelRow(en, { model: m }) {
  return rowHTML(en, {
    href: `/model/${encodeURIComponent(m.brand)}/${encodeURIComponent(m.group_key)}`,
    mat: photo(m.image_url),
    brand: m.brand,
    name: m.model_name || m.model_code || m.group_key,
    sub: m.model_code ? esc(m.model_code) : "",
    price: m.active
      ? `<span>在售 ${num(m.active)} 件，<span class="k-price">${twd(m.min_twd)}</span> 起</span><span class="k-wl__last">行情 ${twd(m.median_twd)}</span>`
      : `<span class="k-wl__last">目前沒有在售</span>`,
    line: modelLine(en, m),
  });
}

function entryHTML(en) {
  const info = cache.get(cacheKey(en));
  if (!info?.found) return rowHTML(en, { mat: PENDING_ICON, price: "", line: "這一筆已經不在 Kura 的記錄裡。" });
  return isModel(en.key) ? modelRow(en, info) : listingRow(en, info);
}

// Page

function whoseLine() {
  const line = profile().kind === "persona"
    ? "這是示範會員的清單：原有的幾筆是 Kura 從店家的商品裡挑的，追蹤日期也是示範的；之後的變動是真的。"
    : "這份清單只存在這台裝置的瀏覽器裡。";
  return `<p class="k-wl__whose">${persisted() ? line : "瀏覽器不允許儲存，重新整理或關掉這個分頁後，清單就會消失。"}</p>`;
}

function bodyHTML(list) {
  if (!list.length) {
    return `<section class="k-empty">
      <h1 tabindex="-1">還沒有追蹤任何東西。</h1>
      <p>看到喜歡的包，按愛心就會記在這裡；型號頁也可以追蹤整個型號。</p>
      <p><a href="/browse" class="k-link">逛逛架上精品</a></p>
    </section>`;
  }
  const items = list.filter((en) => !isModel(en.key));
  const models = list.filter((en) => isModel(en.key));
  const count = [items.length && `${num(items.length)} 件商品`, models.length && `${num(models.length)} 個型號`].filter(Boolean).join(" · ");
  const section = (id, title, xs) => (xs.length
    ? `<section class="k-dsec" aria-labelledby="${id}"><h2 id="${id}">${title}</h2><ul class="k-wl__list">${xs.map(entryHTML).join("")}</ul></section>`
    : "");
  return `<nav aria-label="位置" class="k-crumb"><a href="/" class="k-link">首頁</a><span aria-hidden="true">/</span><span aria-current="page">追蹤清單</span></nav>
    <div class="k-browse__head"><h1 tabindex="-1">追蹤清單</h1><span class="k-browse__count">${count}</span></div>
    ${whoseLine()}
    ${section("wl-items", "商品", items)}
    ${section("wl-models", "型號", models)}`;
}

const root = () => document.querySelector('[data-view="watchlist"]');

// The list on screen follows the store: a sign-in or sign-out in the header, a
// 追蹤 pressed in the advisor panel, another tab.
async function repaint() {
  const el = root();
  if (!el || !view || view.drawn === watchSig()) return;
  const mine = ++view.seq;
  const now = view;
  const sig = watchSig();
  const list = entries();
  const body = el.querySelector("[data-wl-body]");
  if (JSON.parse(sig)[0] !== JSON.parse(view.drawn)[0]) el.querySelector(".k-wl__undo").replaceChildren();
  view.drawn = sig;
  const missing = list.filter((en) => !cache.has(cacheKey(en)));
  if (missing.length) {
    try {
      await ask(missing);
    } catch (err) {
      console.warn(err);
      if (now === view && mine === view.seq) body.innerHTML = `<p class="k-error">暫時無法載入資料，請稍後再試。</p>`;
      return;
    }
    if (now !== view || mine !== view.seq) return;
  }
  body.innerHTML = bodyHTML(list);
}

onChange(repaint);

// 取消追蹤 is not card.js's [data-track] toggle: pressing that would remove the
// row under the focus and leave the keyboard nowhere. Here focus moves on to
// the next row, and the removal can be undone.
let undo = null; // { key, at }

document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-untrack]");
  if (!b) return;
  const el = root();
  const key = b.dataset.untrack;
  const all = [...el.querySelectorAll("[data-untrack]")];
  const next = all[all.indexOf(b) + 1]?.dataset.untrack;
  undo = { key, at: setTracked(key, false) };
  el.querySelector(".k-wl__undo").innerHTML = `<span>已取消追蹤 ${esc(b.dataset.name)}。</span><button type="button" class="k-link" data-undo>復原</button>`;
  focusRow(next);
});

document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-undo]");
  if (!b || !undo) return;
  const { key, at } = undo;
  undo = null;
  b.parentElement.replaceChildren();
  setTracked(key, true, at);
  focusRow(key);
});

function focusRow(key) {
  const el = root();
  const row = key != null && [...el.querySelectorAll("[data-untrack]")].find((b) => b.dataset.untrack === key);
  (row || el.querySelector("h1")).focus();
}
