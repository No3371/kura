import { api, esc, num, twd } from "./util.js";
import { valuation, badgeHTML, isTracked, HEART, OUT_ICON, PENDING_ICON } from "./card.js";

// Tool → [helper label, in-progress copy]. Progress lines come from real tool
// events only; the canvas's third helper (風格) is not drawn, because its
// stated grounds (大家都在找) are mocked demand, not data. A tool missing here
// gets no line rather than a made-up label.
const STEP = {
  search_listings: ["行情", "搜尋在售商品"],
  model_price_stats: ["行情", "查詢型號行情"],
  market_overview: ["行情", "查看市場概況"],
  get_listing: ["成色", "讀取商品詳情"],
};

// The prompt asks for 2–4 picks, but a model may cite more; a figure for every
// reference would bury the answer under cards, so later references stay chips.
const MAX_FIGURES = 4;
const REF = /\[\[([a-z]+:[\w-]+)\]\]/g;
const BULLET = /^\s*(?:[-*•]|\d+\.)\s+(.*)$/;
const CURSOR = `<span class="k-adv__cursor" aria-hidden="true"></span>`;
// Only follow the stream when the reader is already near the end; someone
// scrolled up to reread an earlier answer is not yanked back down.
const PIN_SLACK = 120;

const NET_ERR = "連不上顧問，請檢查網路後再試一次。";
const SERVER_ERR = "顧問暫時無法回覆，請稍後再試。";
const CUT = "回覆中斷了，上面是已經收到的部分。";
const RELOADED = "重新整理頁面時，這則回覆中斷了。";
const STOPPED = "已停止。這一則不會列入顧問的記憶。";
const FORGOT = "顧問已經沒有前面對話的記錄（伺服器重新啟動或閒置過久），這一則會當成新的問題回答。需要的話，請把預算或型號再說一次。";
const SWITCHED = "回答的方式換了，這一則會當成新的問題回答。需要的話，請把預算或型號再說一次。";
const RESTORED = "這個分頁先前的對話。價格與在售狀態可能已經改變，以商品頁為準。";

// Who answers when it is not an AI backend, by the server's demo value: the
// line above the first answer of such a run, and the text behind the badge.
const DEMO = {
  rules: {
    note: "示範模式：依規則搜尋，沒有經過 AI 分析。",
    about: "這裡沒有接上 AI。顧問依你寫的品牌、包型、型號、預算和成色，用固定規則搜尋 Kura 目前的在售商品；商品、價格與行情和網站其他頁面是同一份資料。",
  },
  budget: {
    note: "今天的 AI 回覆額度已經用完，這一則由示範模式依規則搜尋回答，沒有經過 AI 分析。",
    about: "今天的 AI 回覆額度已經用完，台灣時間午夜後恢復。在那之前由示範模式依固定規則搜尋；商品、價格與行情和網站其他頁面是同一份資料，但沒有經過 AI 分析。",
  },
};

const dock = document.querySelector("[data-adv-open]");
const dlg = document.querySelector("dialog.k-adv");
const scroller = dlg.querySelector(".k-adv__body");
const log = dlg.querySelector(".k-adv__log");
const form = dlg.querySelector(".k-adv__form");
const input = form.elements.q;
const sendBtn = form.querySelector(".k-adv__send");
const stopBtn = form.querySelector(".k-adv__stop");
const lenLine = form.querySelector(".k-adv__len");
const maxBtn = dlg.querySelector("[data-adv-max]");
const newBtn = dlg.querySelector("[data-adv-new]");
const badge = dlg.querySelector(".k-adv__demo");
const badgeNote = dlg.querySelector(".k-adv__demonote");
// What an empty conversation shows, kept to restore it for 新對話.
const opening = [...log.children].map((n) => n.cloneNode(true));

// The conversation belongs to the browser tab (sessionStorage, as member.js):
// a reload keeps it, a new tab starts empty. The server knows a session by its
// id alone, so the id is only reused together with the turns it stands for —
// an id without them would let the advisor answer from messages the shopper
// can no longer see.
//
// A turn: { q, md, steps: [{ tool, summary }], listings, state, note, retry,
// demo, fresh, prev }, state running | ok | partial | failed | stopped. note
// is what went wrong; prev is the demo value of the turn before it.
const KEY = "kura.adv";
// The server keeps this many turns of a session (maxTurns); a longer stored
// history would show turns the advisor has forgotten.
const MAX_TURNS = 10;
let conv = load();

function load() {
  const empty = { session: crypto.randomUUID(), turns: [] };
  try {
    const s = JSON.parse(sessionStorage.getItem(KEY));
    if (s?.v !== 1 || typeof s.session !== "string" || !Array.isArray(s.turns)) return empty;
    const turns = s.turns.filter((t) => typeof t?.q === "string" && typeof t.md === "string");
    for (const t of turns) {
      t.steps = Array.isArray(t.steps) ? t.steps.filter((x) => x?.summary) : [];
      t.listings = Array.isArray(t.listings) ? t.listings.filter((it) => it?.id) : [];
      if (t.state === "running") Object.assign(t, { state: t.md ? "partial" : "failed", note: RELOADED, retry: true });
    }
    return { session: s.session, turns };
  } catch {
    return empty;
  }
}

// Storage can be blocked or full; the conversation then lives as long as the
// page. Only the listings an answer cites are kept, without the price history
// the panel does not draw.
function save() {
  const turns = conv.turns.slice(-MAX_TURNS).map((t) => ({
    ...t,
    listings: [...new Set([...t.md.matchAll(REF)].map((m) => m[1]))].flatMap((id) => {
      const it = known.get(id);
      return it ? [{ ...it, history: undefined }] : [];
    }),
  }));
  for (;;) {
    try {
      if (!turns.length) sessionStorage.removeItem(KEY);
      else sessionStorage.setItem(KEY, JSON.stringify({ v: 1, session: conv.session, turns }));
      return;
    } catch {
      if (!turns.length) return;
      turns.shift();
    }
  }
}
// A reload mid-answer keeps the text received so far.
addEventListener("pagehide", () => { if (live) save(); });

// Listings the tools returned, by id, for as long as the conversation: a later
// answer may cite a listing an earlier turn found without the tools returning
// it again, and its chip and figure still need the data.
const known = new Map();

// A narrow or touch screen opens the panel without the composer focused:
// focusing it there raises the virtual keyboard over the intro and prompts,
// which the canvas's phone panel shows keyboard-free. The heading takes focus
// instead, so keyboard and screen-reader users still start inside the panel.
// Rejected: the textarea's autofocus on every screen, the desktop behaviour.
const noComposerFocus = matchMedia("(max-width: 767px), (pointer: coarse)");
const heading = dlg.querySelector(".k-adv__title h2");

// The AbortController of the turn being answered, or null.
let live = null;
// Set while the panel closes for an in-app link: the router then focuses the
// new page's heading, and the close handler must not pull focus back to the
// dock — the close event is a queued task that can run after a quick render.
let leaving = false;
// What had focus when the panel opened, to give it back.
let opener = null;
// Opened by the /advisor route, so leaving that page closes it.
let routed = false;
let drawn = false;

export function initAdvisor(overviewP) {
  overviewP.then((ov) => {
    maxRunes = ov.chat?.max_runes ?? 0;
    // A turn may already have said who answers; it is newer than this.
    if (!conv.turns.some((t) => t.live)) setDemo(ov.chat?.demo);
    checkComposer();
  }).catch(() => {});
}

function setFull(full) {
  dlg.classList.toggle("is-full", full);
  const label = full ? "縮小成視窗" : "放大成整頁";
  maxBtn.setAttribute("aria-label", label);
  maxBtn.title = label;
}

// openAdvisor shows the panel, full-page with full. A prompt fills the
// composer and is never sent: the shopper sees and can edit what the advisor
// will get, and a link to /advisor?q=… made by someone else cannot spend
// turns, or earn this visitor a ban, by being opened.
export function openAdvisor({ full = false, prompt = "", from = document.activeElement } = {}) {
  if (!dlg.open) {
    opener = from;
    dlg.showModal();
  }
  setFull(full);
  routed = location.pathname === "/advisor";
  drawStored();
  if (prompt) prefill(prompt);
  (noComposerFocus.matches ? heading : input).focus();
}

// closeRouted closes a panel /advisor opened, once another page is shown:
// Back must not leave it covering that page. Focus goes to the page.
export function closeRouted() {
  if (!routed || !dlg.open) return;
  leaving = true;
  dlg.close();
}

// The last prefilled text. While it stands unedited a new one replaces it; the
// shopper's own words are kept and the new prompt goes below them.
let filled = "";
function prefill(prompt) {
  const own = input.value.trim() && input.value !== filled;
  input.value = own ? `${input.value.trimEnd()}\n${prompt}` : prompt;
  filled = own ? "" : prompt;
  input.setSelectionRange(input.value.length, input.value.length);
  checkComposer();
}

dock.addEventListener("click", () => openAdvisor());
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-adv-ask], [data-adv-full]");
  if (b) openAdvisor({ full: b.hasAttribute("data-adv-full"), prompt: b.dataset.advAsk, from: b });
});
maxBtn.addEventListener("click", () => setFull(!dlg.classList.contains("is-full")));
dlg.querySelector("[data-adv-close]").addEventListener("click", () => dlg.close());

// Esc fires cancel → close, so every way out lands here. A turn being answered
// goes on; reopening shows it.
dlg.addEventListener("close", () => {
  setFull(false);
  if (!leaving) (opener?.isConnected && opener !== document.body ? opener : dock).focus();
  leaving = routed = false;
});

// An in-app link inside the panel (chip, name, 看詳細) closes it so the page
// it opens is visible. No preventDefault: the router's document listener
// still handles the navigation. Modified clicks and new-tab links (the shop
// page) leave the panel open, as the router ignores them too. Focus then
// belongs to the new page's heading, not the dock (see `leaving`).
dlg.addEventListener("click", (e) => {
  if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest("a[href^='/']");
  if (!a || a.target) return;
  leaving = true;
  dlg.close();
});

badge.addEventListener("click", () => {
  badgeNote.hidden = !badgeNote.hidden;
  badge.setAttribute("aria-expanded", String(!badgeNote.hidden));
});
function setDemo(demo) {
  const d = DEMO[demo];
  badge.hidden = !d;
  badgeNote.textContent = d?.about ?? "";
  if (d) return;
  badgeNote.hidden = true;
  badge.setAttribute("aria-expanded", "false");
}

newBtn.addEventListener("click", () => {
  live?.abort();
  conv = { session: crypto.randomUUID(), turns: [] };
  known.clear();
  save();
  log.replaceChildren(...opening.map((n) => n.cloneNode(true)));
  newBtn.hidden = true;
  setLive(null);
  scroller.scrollTop = 0;
  (noComposerFocus.matches ? heading : input).focus();
});

log.addEventListener("click", (e) => {
  const b = e.target.closest("[data-adv-prompt]");
  if (b) ask(b.textContent);
  if (e.target.closest("[data-adv-retry]")) retry();
});
stopBtn.addEventListener("click", () => live?.abort());
form.addEventListener("submit", (e) => {
  e.preventDefault();
  if (!ask(input.value)) return;
  input.value = filled = "";
  checkComposer();
});
input.addEventListener("keydown", (e) => {
  // isComposing: Enter that confirms an IME candidate (注音, 倉頡) must not send.
  // While a reply is running it does nothing: the shopper means to send, and
  // must not stop the reply instead.
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    form.requestSubmit();
  }
});
input.addEventListener("input", checkComposer);

// The server's message cap, 0 until the overview says it; the server refuses
// over-long messages either way.
let maxRunes = 0;
// Until when the server refuses this client, by its own retry_after.
let lockedUntil = 0;
const locked = () => Date.now() < lockedUntil;
// Code points, as Go counts runes: an emoji is one, not two.
const over = (text) => (maxRunes ? [...text].length - maxRunes : 0);

function checkComposer() {
  const n = over(input.value.trim());
  const show = maxRunes > 0 && n >= -maxRunes / 5;
  lenLine.hidden = !show;
  lenLine.classList.toggle("is-over", n > 0);
  lenLine.textContent = !show ? "" : n > 0 ? `超過 ${num(n)} 字，請精簡後再送出` : `還可以輸入 ${num(-n)} 字`;
  sendBtn.disabled = n > 0 || locked();
}

// setLive swaps 送出 and 停止 for the turn's length. Focus follows only from
// the button being swapped out: elsewhere, the shopper has moved on.
function setLive(ctl) {
  live = ctl;
  const [on, off] = ctl ? [stopBtn, sendBtn] : [sendBtn, stopBtn];
  const had = document.activeElement === off;
  on.hidden = false;
  off.hidden = true;
  checkComposer();
  if (had) (on.disabled ? input : on).focus();
}

const nearBottom = () => scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < PIN_SLACK;
const toEnd = () => { scroller.scrollTop = scroller.scrollHeight; };
// toStart shows a turn from its question, or the end when it all fits: an
// answer that appears whole is read from its first line, not its last.
const toStart = (el) => { scroller.scrollTop = el.user.offsetTop - 16; };

// drawStored puts back the tab's conversation the first time the panel opens,
// not when the page loads: its figures fetch photos and model data.
function drawStored() {
  if (drawn) return;
  drawn = true;
  if (!conv.turns.length) return;
  log.querySelector(".k-adv__prompts")?.remove();
  log.insertAdjacentHTML("beforeend", `<p class="k-adv__note">${RESTORED}</p>`);
  let el;
  for (const t of conv.turns) {
    for (const it of t.listings) known.set(it.id, it);
    finish((el = addTurn(t)), t);
  }
  newBtn.hidden = false;
  toStart(el);
}

// addTurn appends a turn's elements and returns the ones that change.
function addTurn(t) {
  for (const b of log.querySelectorAll("[data-adv-retry]")) b.remove();
  const user = document.createElement("div");
  user.className = "k-adv__user";
  user.textContent = t.q;
  const turn = document.createElement("div");
  turn.className = "k-adv__turn";
  turn.innerHTML = `<ol class="k-adv__steps" aria-label="助手的進度" hidden></ol><div class="k-adv__reply"><div class="k-adv__notes"></div><div class="k-adv__answer"></div></div>`;
  log.append(user, turn);
  const at = (c) => turn.querySelector(`.k-adv__${c}`);
  return { user, turn, steps: at("steps"), reply: at("reply"), notes: at("notes"), answer: at("answer") };
}

function drawSteps(el, t) {
  const lines = t.steps.filter((s) => STEP[s.tool]);
  el.hidden = !lines.length;
  el.innerHTML = lines.map(({ tool, summary }) => {
    const [who, doing] = STEP[tool];
    return summary == null
      ? `<li><span class="k-adv__who">${who}</span><span>${doing}⋯</span></li>`
      : `<li class="is-done"><span class="k-adv__who">${who}</span><span>${esc(summary)}</span><span class="k-adv__ok" role="img" aria-label="完成">✓</span></li>`;
  }).join("");
}

// drawNotes says who answers and whether the advisor lost the conversation.
// The demo line opens each run of demo answers; repeated on every one it would
// stop being read.
function drawNotes(el, t) {
  const lines = [];
  if (DEMO[t.demo] && t.demo !== t.prev) lines.push(DEMO[t.demo].note);
  const before = conv.turns.slice(0, conv.turns.indexOf(t));
  if (t.fresh && before.some((x) => x.state === "ok")) lines.push((t.demo ?? "") === (t.prev ?? "") ? FORGOT : SWITCHED);
  el.innerHTML = lines.map((l) => `<p class="k-adv__note">${l}</p>`).join("");
  el.hidden = !lines.length;
}

// finish draws a turn's end state, live or restored. Figures render only here:
// building them per text delta would refetch the position-bar data on every
// chunk.
function finish(el, t) {
  drawSteps(el.steps, t);
  drawNotes(el.notes, t);
  el.answer.innerHTML = finalHTML(blocks(t.md, known), known);
  if (t.note) {
    const label = t.state === "stopped" ? "重新回答" : "重試";
    el.reply.insertAdjacentHTML("beforeend", `<div class="k-adv__fail"><span>${esc(t.note)}</span>${
      t.retry && t === conv.turns.at(-1) ? `<button type="button" class="k-adv__btn" data-adv-retry>${label}</button>` : ""
    }</div>`);
  }
  fillPositions(el.answer);
}

// ask starts a turn and reports whether it did.
function ask(raw) {
  const text = raw.trim();
  if (!text || live || locked() || over(text) > 0) return false;
  const last = conv.turns.at(-1);
  const t = { q: text, md: "", steps: [], state: "running", note: "", retry: false, prev: last ? last.demo ?? "" : null };
  Object.defineProperty(t, "live", { value: true }); // not stored: only this page's turns saw the server
  conv.turns.push(t);
  const ctl = new AbortController();
  const inLog = log.contains(document.activeElement);
  log.querySelector(".k-adv__prompts")?.remove();
  const el = addTurn(t);
  setLive(ctl);
  // The clicked prompt or 重試 is gone; keep the keyboard in the panel.
  if (inLog && !log.contains(document.activeElement)) stopBtn.focus();
  newBtn.hidden = false;
  save();
  answer(t, el, ctl);
  return true;
}

// retry asks the newest turn's question again. A turn that got no text is
// replaced; one that did stays, as the shopper may be reading it.
function retry() {
  const t = conv.turns.at(-1);
  if (!t?.retry || live || locked()) return;
  if (!t.md) {
    conv.turns.pop();
    log.lastElementChild.remove();
    log.lastElementChild.remove();
  }
  ask(t.q);
}

async function answer(t, el, ctl) {
  el.reply.setAttribute("aria-live", "polite");
  el.reply.setAttribute("aria-busy", "true");
  el.answer.innerHTML = CURSOR;
  toEnd();
  let prompts = [];
  let done = false;
  let wait = 0;
  // Leaving the page fails the stream before the page is gone, and the turn is
  // then stored: without this it would come back blamed on the network.
  let gone = false;
  const going = () => { gone = true; };
  addEventListener("beforeunload", going);
  try {
    for await (const ev of events(t.q, ctl.signal)) {
      const pinned = nearBottom();
      switch (ev.type) {
        case "session":
          t.demo = ev.demo ?? "";
          t.fresh = !!ev.fresh;
          setDemo(t.demo);
          drawNotes(el.notes, t);
          break;
        case "text":
          t.md += ev.text;
          el.answer.innerHTML = streamingHTML(blocks(t.md, known));
          break;
        case "tool_call":
          t.steps.push({ tool: ev.tool, summary: null });
          drawSteps(el.steps, t);
          break;
        case "tool_result": {
          const i = t.steps.findLastIndex((s) => s.tool === ev.tool && s.summary == null);
          if (i < 0) break;
          // A failed call goes back to the model, which retries; its raw
          // error is model-facing English, so the line goes rather than shows.
          if (ev.is_error) t.steps.splice(i, 1);
          else t.steps[i].summary = ev.summary;
          drawSteps(el.steps, t);
          break;
        }
        case "listings":
          for (const it of ev.listings ?? []) known.set(it.id, it);
          break;
        case "suggest":
          prompts = ev.prompts ?? [];
          break;
        case "error":
          t.note = ev.text;
          t.retry = !!ev.retry;
          break;
        case "done":
          done = true;
          break;
      }
      if (pinned) toEnd();
    }
    // The server always ends with done; a stream without it was cut off.
    if (!done && !t.note) throw new Error("chat: stream ended early");
  } catch (err) {
    if (ctl.signal.aborted) {
      Object.assign(t, { note: STOPPED, retry: true });
    } else if (err.refusal) {
      wait = err.refusal.wait;
      Object.assign(t, { note: err.refusal.text, retry: err.refusal.retry });
      if (err.refusal.code === "too_long" && !input.value.trim()) input.value = t.q;
    } else if (!t.note) {
      console.warn(err);
      Object.assign(t, { note: gone ? RELOADED : t.md ? CUT : NET_ERR, retry: true });
    }
  }
  removeEventListener("beforeunload", going);
  // 新對話 dropped this turn while it ran.
  if (!conv.turns.includes(t)) return;

  t.state = ctl.signal.aborted && t.note === STOPPED ? "stopped" : !t.note ? "ok" : t.md ? "partial" : "failed";
  t.steps = t.steps.filter((s) => s.summary != null);
  const pinned = nearBottom();
  if (wait) lockedUntil = Date.now() + wait * 1000;
  finish(el, t);
  if (wait) countdown(el, t, wait);
  if (prompts.length && t.state === "ok") {
    log.insertAdjacentHTML("beforeend", `<div class="k-adv__prompts">${prompts.map((p) => `<button type="button" data-adv-prompt>${esc(p)}</button>`).join("")}</div>`);
  }
  el.reply.removeAttribute("aria-busy");
  setLive(null);
  save();
  // The rule-based advisor answers in one piece; an AI answer was followed as
  // it streamed, and jumping back to its start would lose the reader's place.
  if (pinned) t.demo ? toStart(el) : toEnd();
}

// countdown unlocks the composer when the server's wait is over. A rate limit
// (t.retry) shows the seconds left; a ban's hours are in its text already. The
// ticking number is hidden from assistive tech: this is a live region, and
// each second would be read out.
function countdown(el, t, wait) {
  const line = el.reply.querySelector(".k-adv__fail span");
  const btn = el.reply.querySelector("[data-adv-retry]");
  if (btn) btn.disabled = true;
  const tick = () => {
    const left = Math.ceil((lockedUntil - Date.now()) / 1000);
    if (left > 0) {
      if (t.retry) line.firstChild.textContent = `訊息送得太快了，${left} 秒後可以再送一次。`;
      return;
    }
    clearInterval(timer);
    checkComposer();
    if (!t.retry) return;
    line.textContent = "可以再送一次了。";
    if (btn) btn.disabled = false;
  };
  const timer = setInterval(tick, 500);
  if (t.retry) line.innerHTML = `<span aria-hidden="true"></span><span class="k-sr">${esc(t.note)}</span>`;
  tick();
}

// events streams POST /api/chat's server-sent events as parsed objects. A
// refusal before the stream throws an error whose refusal says what to show
// and whether, and in how many seconds, asking again can work.
async function* events(message, signal) {
  const r = await fetch("/api/chat", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ session: conv.session, message }),
    signal,
  });
  if (!r.ok || !r.body) {
    const { code, error, retry_after: wait = 0 } = (await r.json().catch(() => null)) ?? {};
    const refusal = { code, text: SERVER_ERR, retry: true, wait: 0 };
    // Any code but bad_request comes with a line written for the shopper.
    if (code && code !== "bad_request") {
      const limited = code === "rate_limited";
      const text = /[。！？]$/.test(error) ? error : `${error}。`;
      Object.assign(refusal, { text: code === "banned" ? `${text}網站其他頁面照常可以使用。` : text, retry: limited, wait: limited ? Math.max(wait, 1) : wait });
    }
    throw Object.assign(new Error(`chat: HTTP ${r.status}`), { refusal });
  }
  const reader = r.body.getReader();
  const dec = new TextDecoder();
  let buf = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) return;
    buf += dec.decode(value, { stream: true });
    let i;
    while ((i = buf.indexOf("\n\n")) >= 0) {
      const chunk = buf.slice(0, i);
      buf = buf.slice(i + 2);
      if (chunk.startsWith("data: ")) yield JSON.parse(chunk.slice(6));
    }
  }
}

// blocks parses the answer's small markdown subset (paragraphs, bullet lists,
// **bold**, [[listing-id]] references) into blocks. Text is escaped before
// any markup is added. Each block keeps the ids it references, in order, so
// a figure can follow the block that first names its listing.
function blocks(src, known) {
  const out = [];
  let list = null;
  for (const line of esc(src).split("\n")) {
    const m = line.match(BULLET);
    if (m) {
      if (!list) out.push((list = { items: [], ids: [] }));
      list.items.push(inline(m[1], known, list.ids));
      continue;
    }
    list = null;
    if (line.trim()) {
      const b = { ids: [] };
      b.text = inline(line.replace(/^#+\s*/, ""), known, b.ids);
      out.push(b);
    }
  }
  return out;
}

function inline(s, known, ids) {
  return s
    .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
    .replace(REF, (_, id) => {
      ids.push(id);
      return chip(id, known.get(id));
    });
}

function chip(id, it) {
  let text = "查看商品";
  if (it) text = (it.model_name || it.title) + (it.model_code ? ` · ${it.model_code}` : "");
  return `<a class="k-adv__chip" href="/listing/${encodeURIComponent(id)}">${esc(text)}</a>`;
}

// blockHTML renders one block; tail goes inside its last line (the cursor).
function blockHTML(b, tail = "") {
  if (!b.items) return `<p>${b.text}${tail}</p>`;
  const last = b.items.length - 1;
  return `<ul>${b.items.map((li, i) => `<li>${li}${i === last ? tail : ""}</li>`).join("")}</ul>`;
}

function streamingHTML(bs) {
  if (!bs.length) return CURSOR;
  return bs.map((b, i) => blockHTML(b, i === bs.length - 1 ? CURSOR : "")).join("");
}

// finalHTML adds a figure after the block holding each listing's first
// reference, for listings the tools returned and that are still for sale.
// Sold or unknown ids stay chips: there is nothing to buy behind a figure.
function finalHTML(bs, known) {
  const shown = new Set();
  let html = "";
  for (const b of bs) {
    html += blockHTML(b);
    for (const id of b.ids) {
      const it = known.get(id);
      if (shown.has(id) || shown.size >= MAX_FIGURES || it?.status !== "active") continue;
      shown.add(id);
      html += figure(it);
    }
  }
  return html;
}

function figure(it) {
  const name = it.model_name || it.title;
  const href = `/listing/${encodeURIComponent(it.id)}`;
  const shop = it.source_name || it.source;
  const on = isTracked(it.id);
  const c = it.condition ?? {};
  const grade = c.label
    ? `<span class="k-adv__grade"><span class="k-grade">${esc(c.label)}</span>${esc(c.desc_zh)}</span>`
    : "";
  return `<figure class="k-adv__rec" aria-label="推薦：${esc(name)}${it.model_code ? " " + esc(it.model_code) : ""}">
  ${galleryHTML(it, name, href)}
  <div class="k-adv__recmeta">
    <div class="k-adv__recid"><span class="k-adv__brand">${esc(it.brand)}</span><a class="k-adv__name k-link" href="${href}">${esc(name)}</a>${grade}</div>
    <div class="k-adv__recprice"><span class="k-price">${twd(it.price_twd)}</span>${badgeHTML(valuation(it))}</div>
  </div>
  <div class="k-adv__pos" data-adv-pos hidden data-brand="${esc(it.brand)}" data-group="${esc(it.group_key)}" data-source="${esc(it.source)}" data-code="${esc(c.code)}" data-label="${esc(c.label)}" data-price="${esc(it.price_twd)}"></div>
  <div class="k-adv__acts">
    <button type="button" class="k-adv__btn" data-track="${esc(it.id)}" aria-pressed="${on}">${HEART}<span data-track-text="追蹤">${on ? "追蹤中" : "追蹤"}</span></button>
    <a class="k-adv__btn" href="${href}">看詳細</a>
    <a class="k-adv__btn k-adv__btn--shop" href="${esc(it.url)}" target="_blank" rel="noopener noreferrer">${esc(shop)} 商品頁<span class="k-sr">（另開視窗）</span>${OUT_ICON}</a>
  </div>
</figure>`;
}

// galleryHTML is a figure's photo: the stored gallery when there is one, else
// the list-page photo alone, as on the detail page. Two or more photos become
// a scroll-snapped strip — swiped on touch, paged by the arrow buttons — with
// a counter; one photo stays a plain mat. Every photo links to the listing.
// A lone photo's link is hidden from assistive tech, as the name link already
// leads there; a strip's photos stay exposed, each alt saying which of n it is,
// so the arrow buttons page through something a screen reader can read.
function galleryHTML(it, name, href) {
  const photos = it.images?.length ? it.images : it.photo_pending ? [] : [it.image_url];
  if (!photos.length) {
    return `<a class="k-adv__mat" href="${href}" tabindex="-1" aria-hidden="true">${PENDING_ICON}<span class="k-card__pending">店家照片準備中</span></a>`;
  }
  if (photos.length < 2) {
    return `<a class="k-adv__mat" href="${href}" tabindex="-1" aria-hidden="true"><img src="${esc(photos[0])}" alt="${esc(name)} 商品照片（店家白底照）" loading="lazy"></a>`;
  }
  const n = photos.length;
  const slides = photos
    .map((u, i) => `<a class="k-adv__mat" href="${href}" tabindex="-1"><img src="${esc(u)}" alt="${esc(name)} 商品照片 ${i + 1}／${n}" loading="lazy"></a>`)
    .join("");
  return `<div class="k-adv__gal" data-adv-gal>
    <div class="k-adv__slides">${slides}</div>
    <button type="button" class="k-adv__nav k-adv__nav--prev" data-adv-step="-1" aria-label="上一張照片" disabled>${CHEVRON}</button>
    <button type="button" class="k-adv__nav k-adv__nav--next" data-adv-step="1" aria-label="下一張照片">${CHEVRON}</button>
    <span class="k-adv__count" aria-hidden="true"><span data-adv-at>1</span>／${n}</span>
  </div>`;
}

const CHEVRON = `<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M6 3l5 5-5 5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
const calm = matchMedia("(prefers-reduced-motion: reduce)");

// The strip's page index, from its scroll position.
const page = (strip) => Math.round(strip.scrollLeft / strip.clientWidth);

log.addEventListener("click", (e) => {
  const b = e.target.closest("[data-adv-step]");
  if (!b) return;
  const strip = b.closest("[data-adv-gal]").querySelector(".k-adv__slides");
  // A second click during a smooth scroll steps from the page it is headed
  // to; reading the half-scrolled position would round back and lose a step.
  const from = strip.dataset.to ? Number(strip.dataset.to) : page(strip);
  const to = Math.min(Math.max(from + Number(b.dataset.advStep), 0), strip.children.length - 1);
  strip.dataset.to = to;
  strip.scrollTo({ left: to * strip.clientWidth, behavior: calm.matches ? "auto" : "smooth" });
});

// scroll does not bubble; capturing it here covers every strip in the log,
// swiped or paged, and keeps the counter and arrows in step with it.
log.addEventListener("scroll", (e) => {
  const strip = e.target;
  if (!strip.classList?.contains("k-adv__slides")) return;
  const g = strip.closest("[data-adv-gal]");
  const at = page(strip);
  const last = strip.children.length - 1;
  // Settled on a page: the paged scroll is over, or a swipe took over.
  if (Math.abs(strip.scrollLeft - at * strip.clientWidth) < 1) delete strip.dataset.to;
  g.querySelector("[data-adv-at]").textContent = at + 1;
  g.querySelector(".k-adv__nav--prev").disabled = at <= 0;
  g.querySelector(".k-adv__nav--next").disabled = at >= last;
}, true);

// Model responses per brand|group_key for the page lifetime. A failed fetch
// is dropped from the cache so a later turn can retry it.
const models = new Map();
function modelData(brand, group) {
  const key = `${brand}|${group}`;
  if (!models.has(key)) {
    models.set(key, api(`/api/models/${encodeURIComponent(brand)}/${encodeURIComponent(group)}`).catch(() => {
      models.delete(key);
      return null;
    }));
  }
  return models.get(key);
}

const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, v));

// fillPositions draws each figure's 「在同款 {grade} 的 n 件裡的位置」 bar from
// the model's by_grade stats for the listing's shop and grade — the in-sale
// figures the detail and model distributions use — so every number on it has
// that one source. A grade with fewer than two listings in sale, or a single
// price, has no range to place the listing in; its bar stays hidden.
function fillPositions(root) {
  for (const el of root.querySelectorAll("[data-adv-pos]")) {
    const { brand, group, source, code, label } = el.dataset;
    const price = Number(el.dataset.price);
    if (!group || !code) continue;
    modelData(brand, group).then((res) => {
      const s = res?.model?.by_grade?.find((x) => x.source === source && x.grade.code === code);
      if (!s || s.count < 2 || !(s.max_twd > s.min_twd)) return;
      const at = (v) => clamp(((v - s.min_twd) / (s.max_twd - s.min_twd)) * 100, 0, 100);
      // The median label is centred on its tick but kept between 25% and 75%,
      // where it cannot run into the min and max labels at either end.
      const medLeft = clamp(at(s.median_twd), 25, 75);
      const medLabel = `<span class="k-adv__medlabel" style="left:${medLeft}%">中位數 ${twd(s.median_twd)}</span>`;
      const pinned = nearBottom();
      el.setAttribute("role", "img");
      el.setAttribute("aria-label", `同款 ${label} 在售價格 ${twd(s.min_twd)} 至 ${twd(s.max_twd)}，中位數 ${twd(s.median_twd)}，這件 ${twd(price)}`);
      el.innerHTML = `<span class="k-adv__poscap">在同款 ${esc(label)} 的 ${num(s.count)} 件裡的位置</span>
  <div class="k-adv__medrow">${medLabel}</div>
  <div class="k-adv__track"><i class="k-adv__med" style="left:${at(s.median_twd)}%"></i><i class="k-adv__this" style="left:${at(price)}%"></i></div>
  <div class="k-adv__ticks"><span>${twd(s.min_twd)}</span>${medLabel}<span>${twd(s.max_twd)}</span></div>`;
      el.hidden = false;
      if (pinned) toEnd();
    });
  }
}
