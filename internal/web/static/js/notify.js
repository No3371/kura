import { esc, twd, ago } from "./util.js";
import { valuation, PENDING_ICON } from "./card.js";
import { eventID, isOn, isRead, isTracked, markRead, onChange, trackedCount } from "./member.js";
import { feed, onFeed, refreshFeed, refreshIfStale, visibleEvents } from "./watch.js";
import { popover } from "./popover.js";

// The bell and its 通知 dropdown, for a member and for a guest who tracks
// something. Markup is static in index.html; this module fills it with the
// feed watch.js keeps, narrowed to what is still tracked and switched on.

const TYPE = { drop: "降價", new: "新上架", below: "低於行情", gone: "已找到新主人" };

// Every figure comes from the event's item, the same Item the listing page
// renders, and goes through valuation() so a notification words a price
// exactly as the page's badge does.
function copy(ev) {
  const it = ev.item;
  const model = it.model_name || it.title;
  const code = it.model_code ? ` · ${it.model_code}` : "";
  const v = valuation(it);
  const below = v.state === "below" ? v.pct : null;
  switch (ev.type) {
    case "drop":
      return { title: model + code, body: `${twd(it.drop.from_twd)} → ${twd(it.drop.to_twd)}${below != null ? `，現在低於行情 ${below}%` : ""}` };
    case "new": {
      const grade = it.condition?.label ? ` ${it.condition.label}` : "";
      return { title: `你追蹤的型號 ${model}`, body: `新的一件${grade}，${twd(it.price_twd)}${below != null ? `，低於行情 ${below}%` : ""}` };
    }
    case "below": {
      const under = below != null ? `低於行情 ${below}%` : "低於行情";
      return ev.key.startsWith("model:")
        ? { title: `你追蹤的型號 ${model}`, body: `有一件降到 ${twd(it.price_twd)}，${under}` }
        : { title: model + code, body: `現在${under}，${twd(it.price_twd)}` };
    }
    default:
      return { title: model + code, body: "你追蹤的這件已經賣出了。" };
  }
}

function itemHTML(ev) {
  const it = ev.item;
  const unread = !isRead(ev);
  const { title, body } = copy(ev);
  // A cut or arrival kept only because 低於行情 is on goes by that name: with
  // 新上架 switched off, a notice headed 新上架 would look like a broken switch.
  const type = isOn(ev.type) ? ev.type : "below";
  const mat = it.photo_pending ? PENDING_ICON : `<img src="${esc(it.image_url)}" alt="" loading="lazy">`;
  return `<li><a class="k-notif__item${unread ? " is-unread" : ""}${ev.type === "gone" ? " k-notif__item--gone" : ""}" href="/listing/${encodeURIComponent(it.id)}" data-ev="${esc(eventID(ev))}">
    <span class="k-notif__dot">${unread ? `<span class="k-sr">未讀</span>` : ""}</span>
    <span class="k-notif__mat" aria-hidden="true">${mat}</span>
    <span class="k-notif__text">
      <span class="k-notif__meta"><span class="k-notif__type">${TYPE[type]}</span><span>${esc(ago(ev.at))}</span></span>
      <span class="k-notif__title">${esc(title)}</span>
      <span class="k-notif__body">${esc(body)}</span>
    </span>
  </a></li>`;
}

// Why the list is empty, said exactly: 「還沒有新的變動」 while a switched-off
// kind did change would be untrue.
function emptyText() {
  if (trackedCount() === 0) return "還沒有追蹤任何東西。看到喜歡的，按愛心就會記在這裡。";
  if (!Object.keys(TYPE).some(isOn)) return "通知都關掉了。";
  if (feed().events.some((ev) => isTracked(ev.key))) return "有些通知關掉了，其他的還沒有新的變動。";
  return "你追蹤的東西還沒有新的變動。";
}

export function initNotify() {
  const wrap = document.querySelector(".k-notif");
  const bell = wrap.querySelector(".k-bell");
  const count = bell.querySelector(".k-bell__count");
  const panel = wrap.querySelector(".k-notif__panel");
  const list = panel.querySelector(".k-notif__list");
  const readAll = panel.querySelector(".k-notif__readall");

  function paint() {
    const { status } = feed();
    const evs = visibleEvents();
    const unread = evs.filter((ev) => !isRead(ev)).length;
    count.textContent = String(unread);
    count.hidden = unread === 0;
    bell.setAttribute("aria-label", unread ? `通知，${unread} 則未讀` : "通知");
    readAll.hidden = evs.length === 0;
    list.innerHTML =
      status === "loading" ? `<li class="k-notif__empty">載入中…</li>` :
      status === "failed" ? `<li class="k-notif__empty">暫時無法載入資料，請稍後再試。</li>` :
      evs.length ? evs.map(itemHTML).join("") : `<li class="k-notif__empty">${emptyText()}</li>`;
  }

  popover({ wrap, button: bell, panel, start: panel.querySelector("h2"), onOpen: refreshIfStale });

  readAll.addEventListener("click", () => markRead(visibleEvents()));

  // The router's document listener still sees this click and navigates; the
  // repaint only replaces the list's nodes, and the router reads the link
  // through the click target's ancestors, which a replaced node keeps.
  list.addEventListener("click", (e) => {
    const a = e.target.closest("a[data-ev]");
    const ev = a && visibleEvents().find((x) => eventID(x) === a.dataset.ev);
    if (ev) markRead([ev]);
  });

  onChange(paint);
  onFeed(paint);
  paint();
  refreshFeed();
}
