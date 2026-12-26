import { api, esc, num, twd } from "./util.js";
import { BAG, EMPTY_HTML, soldSpeed } from "./home.js";
import { replaceURL } from "./nav.js";

// 型號目錄 at /models: every model with a listing in sale. As on Browse the URL
// query is the state and a filter change replaces the history entry; the pager
// is made of real links, so each page is an entry Back returns to. Every
// figure is the server's, the same ones 大家都在找 and the model page show.

const PAGE = 24;
const SORTS = [["listed", "在售最多"], ["price_asc", "行情 ↑"], ["price_desc", "行情 ↓"]];

let view = null; // { ov, seq } for the directory on screen

// Brands with active listings, most listings first. No counts in the labels:
// the overview counts listings, and here a number would read as models.
function brandOpts(ov) {
  const by = ov.overview.by_brand ?? {};
  return (ov.brands ?? []).filter((b) => by[b.name] > 0).sort((a, b) => by[b.name] - by[a.name]).map((b) => [b.name, b.name]);
}

// One whitelist for the URL and the form, as in browse.js readState.
function readState(ov, search) {
  const p = new URLSearchParams(search);
  const pick = (k, opts, dflt = "") => (opts.some(([v]) => v === p.get(k)) ? p.get(k) : dflt);
  return {
    brand: pick("brand", brandOpts(ov)),
    sort: pick("sort", SORTS, "listed"),
    page: /^[1-9]\d{0,5}$/.test(p.get("page")) ? Number(p.get("page")) : 1,
  };
}

function pageURL(st, page = st.page) {
  const p = new URLSearchParams();
  if (st.brand) p.set("brand", st.brand);
  if (st.sort !== "listed") p.set("sort", st.sort);
  if (page > 1) p.set("page", page);
  const qs = p.toString();
  return "/models" + (qs ? "?" + qs : "");
}

// The page st names, or the last one when the list has become shorter than a
// shared or remembered link expects.
async function load(st) {
  const at = (page) => api(`/api/directory?${new URLSearchParams({ brand: st.brand, sort: st.sort, limit: PAGE, offset: (page - 1) * PAGE })}`);
  let page = st.page;
  let data = await at(page);
  if (!data.models.length && data.total > 0) {
    page = Math.ceil(data.total / PAGE);
    data = await at(page);
  }
  return { ...data, page };
}

const selectHTML = (label, name, opts, value) =>
  `<label>${label}<select class="k-field" name="${name}">${opts.map(([v, t]) => `<option value="${esc(v)}"${v === value ? " selected" : ""}>${esc(t)}</option>`).join("")}</select></label>`;

function tileHTML(m) {
  const name = m.model_name || m.model_code || m.group_key;
  const code = m.model_code && m.model_code !== name ? `<span class="k-mdir__code">${esc(m.model_code)}</span>` : "";
  return `<li><a class="k-mdir__tile k-link" href="/model/${encodeURIComponent(m.brand)}/${encodeURIComponent(m.group_key)}">
    <span class="k-want__mat">${m.image_url ? `<img src="${esc(m.image_url)}" alt="" loading="lazy">` : BAG}</span>
    <span class="k-mdir__text"><span class="k-want__brand">${esc(m.brand)}</span><span class="k-want__model">${esc(name)}</span>${code}
      <span class="k-want__facts"><span>行情 <span class="k-want__price">${twd(m.median_twd)}</span></span><span>${soldSpeed(m.median_days_to_sell)}在售 ${num(m.active)} 件</span></span></span>
  </a></li>`;
}

function pagerHTML(st, page, total) {
  const last = Math.ceil(total / PAGE);
  if (last < 2) return "";
  const step = (to, text) => (to >= 1 && to <= last ? `<a class="k-link" href="${esc(pageURL(st, to))}">${text}</a>` : `<span class="is-off">${text}</span>`);
  return `<nav class="k-mpager" aria-label="分頁">${step(page - 1, "上一頁")}<span>第 ${num(page)} / ${num(last)} 頁</span>${step(page + 1, "下一頁")}</nav>`;
}

const resultsHTML = (st, data) =>
  data.total === 0
    ? `<p class="k-bnone">沒有符合條件的型號。</p>`
    : `<ol class="k-mdir">${data.models.map(tileHTML).join("")}</ol>${pagerHTML(st, data.page, data.total)}`;

const countText = (total) => `${num(total)} 個型號在售`;

export async function renderModels(main, ov) {
  if (ov.overview.active === 0) {
    view = null;
    main.innerHTML = EMPTY_HTML;
    return;
  }
  const st = readState(ov, location.search);
  const data = await load(st);
  view = { ov, seq: 0 };
  main.innerHTML = `<div class="k-models">
  <nav aria-label="位置" class="k-crumb"><a href="/" class="k-link">首頁</a><span aria-hidden="true">/</span><span aria-current="page">型號目錄</span></nav>
  <div class="k-browse__head"><h1>型號目錄</h1><span class="k-browse__count" aria-live="polite" data-models-count>${countText(data.total)}</span></div>
  <p class="k-models__lead">依型號看行情：在售件數與中位數都從店家的在售商品算出來，不分等級。</p>
  <form class="k-bf k-models__form" aria-label="篩選與排序">${selectHTML("品牌", "brand", [["", "全部品牌"], ...brandOpts(ov)], st.brand)}${selectHTML("排序", "sort", SORTS, st.sort)}</form>
  <div data-models-results>${resultsHTML(st, data)}</div>
</div>`;
}

async function apply(form) {
  if (!view) return;
  // A new filter starts from the first page.
  const st = readState(view.ov, "?" + new URLSearchParams(new FormData(form)));
  replaceURL(pageURL(st));
  const mine = ++view.seq;
  const results = document.querySelector("[data-models-results]");
  results.querySelector(".k-mdir")?.setAttribute("aria-busy", "true");
  // Its links still carry the old filter until the new results replace them.
  results.querySelector(".k-mpager")?.setAttribute("inert", "");
  let data;
  try {
    data = await load(st);
  } catch (err) {
    if (mine === view.seq && results.isConnected) {
      results.innerHTML = `<p class="k-error">暫時無法載入資料，請稍後再試。</p>`;
      // The count on screen is the previous filter's.
      document.querySelector("[data-models-count]").textContent = "";
    }
    console.warn(err);
    return;
  }
  // A newer change, or a navigation away, owns the page now.
  if (mine !== view.seq || !results.isConnected) return;
  results.innerHTML = resultsHTML(st, data);
  document.querySelector("[data-models-count]").textContent = countText(data.total);
}

// Document-level and installed once, as in card.js: a listener per render
// would stack on re-render.
document.addEventListener("change", (e) => {
  const form = e.target.closest(".k-models__form");
  if (form) apply(form);
});
