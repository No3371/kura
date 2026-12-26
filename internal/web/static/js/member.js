// The profiles kept on this device, and the one watchlist store. Keys are
// listing ids ("{source}:{id}") and model keys ("model:{brand}/{group_key}"):
// the card heart, the detail page's 追蹤這件, the model page's 追蹤這個型號 and
// the advisor's 追蹤 all read and write the active profile's list.
//
// localStorage: Kura has no accounts, so this browser is the only place a list
// can live, and one that vanished with its tab would make 追蹤 pointless.
// Rejected: sessionStorage, for that reason; a list on the server, which would
// make Kura hold user data.
//
// The guest, each demo persona and the visitor's own profile keep separate
// lists, read marks and settings, and signing in or out only switches between
// them. Rejected: merging the guest's list into a persona's on sign-in — the
// visitor's picks would then sit in a made-up member's list for good. Only
// join() moves entries, since there the guest becomes that member.

const KEY = "kura.profiles";
// The design shows its two newest notifications unread; a persona's older ones
// start read, or her first sign-in would open on a wall of unread dots.
const UNREAD = 2;
// Read marks kept before settleFeed drops the ones it can.
const MAX_READ = 500;
// The server's limit on a key, in bytes. It refuses a request holding a longer
// one, or a date it cannot read, so either would blank the whole list.
const MAX_KEY = 512;
const bytes = (s) => new TextEncoder().encode(s).length;

const blank = (kind, name, initial) => ({ kind, name, initial, tracked: new Map(), read: new Set(), off: new Set() });
const empty = () => ({ active: "guest", profiles: { guest: blank("guest", "訪客", "") } });

const subs = [];
let kept = true; // whether the last read or write of storage worked

const strings = (xs) => (Array.isArray(xs) ? xs.filter((x) => typeof x === "string") : []);

// Anything else on this origin, or the visitor, can write the key: a value
// that does not fit is left out rather than thrown on, so a damaged entry
// costs that entry and not the page.
function parseProfile(id, p) {
  const kind = id === "guest" ? "guest" : id === "device" ? "device" : "persona";
  if (!p || typeof p !== "object") return null;
  if (kind !== "guest" && !(typeof p.name === "string" && p.name.trim())) return null;
  const out = kind === "guest"
    ? blank("guest", "訪客", "")
    : blank(kind, p.name, typeof p.initial === "string" && p.initial ? p.initial : [...p.name.trim()][0]);
  for (const [k, at] of Object.entries(p.tracked ?? {})) {
    const t = typeof at === "string" ? Date.parse(at) : NaN;
    if (k && bytes(k) <= MAX_KEY && t > 0) out.tracked.set(k, new Date(Math.min(t, Date.now())).toISOString());
  }
  out.read = new Set(strings(p.read));
  out.off = new Set(strings(p.off));
  if (p.fresh === true) out.fresh = true;
  return out;
}

function load() {
  const s = empty();
  let raw;
  try {
    raw = localStorage.getItem(KEY);
  } catch {
    kept = false;
    return s;
  }
  try {
    const v = JSON.parse(raw);
    if (v?.v !== 1) return s;
    for (const [id, p] of Object.entries(v.profiles ?? {})) {
      const got = parseProfile(id, p);
      if (got) s.profiles[id] = got;
    }
    if (Object.hasOwn(s.profiles, v.active)) s.active = v.active;
  } catch {}
  return s;
}

let state = load();

const notify = () => { for (const fn of subs) fn(); };

// Storage can be blocked (privacy settings, a full quota); the store then
// lives in memory for this page only, and every subscriber still repaints.
function save() {
  const profiles = {};
  for (const [id, p] of Object.entries(state.profiles)) {
    profiles[id] = { ...p, tracked: Object.fromEntries(p.tracked), read: [...p.read], off: [...p.off] };
  }
  try {
    localStorage.setItem(KEY, JSON.stringify({ v: 1, active: state.active, profiles }));
    kept = true;
  } catch {
    kept = false;
  }
  notify();
}

function reload() {
  state = load();
  notify();
}

// Another tab wrote the key, or cleared storage altogether (key null).
addEventListener("storage", (e) => {
  if (e.key === KEY || e.key === null) reload();
});
// A page restored from the back/forward cache missed those events.
addEventListener("pageshow", (e) => {
  if (e.persisted && kept) reload();
});

const cur = () => state.profiles[state.active];

export const onChange = (fn) => { subs.push(fn); };
export const persisted = () => kept;

// Watchlist

export const isTracked = (key) => cur().tracked.has(key);
export const trackedCount = () => cur().tracked.size;

// [{key, at}], newest tracked first.
export const entries = () => [...cur().tracked].map(([key, at]) => ({ key, at })).sort((a, b) => Date.parse(b.at) - Date.parse(a.at));

// Un-tracking returns when the entry was tracked, which an undo passes back:
// tracking it again as of now would forget every change shown for it.
export function setTracked(key, on, at = new Date().toISOString()) {
  const was = cur().tracked.get(key);
  if (on) cur().tracked.set(key, at);
  else cur().tracked.delete(key);
  save();
  return was;
}

// Profiles

export function profile() {
  const { kind, name, initial } = cur();
  return { id: state.active, kind, name, initial };
}
export const member = () => (state.active === "guest" ? null : profile());
export function deviceProfile() {
  const p = state.profiles.device;
  return p ? { id: "device", kind: "device", name: p.name, initial: p.initial } : null;
}
// How many entries a profile saved here tracks, or null when it is not saved.
export const savedCount = (id) => (Object.hasOwn(state.profiles, id) ? state.profiles[id].tracked.size : null);

function activate(id) {
  state.active = id;
  save();
}

// The first sign-in as a persona takes the watchlist the server picked for
// her; later ones reopen the profile as the visitor left it.
export function signIn(persona) {
  if (!Object.hasOwn(state.profiles, persona.id)) {
    const p = blank("persona", persona.name, persona.initial);
    for (const { key, at } of persona.watchlist) p.tracked.set(key, at);
    p.fresh = true;
    state.profiles[persona.id] = p;
  }
  activate(persona.id);
}

export function signInDevice() {
  if (state.profiles.device) activate("device");
}

export const signOut = () => activate("guest");

// join makes the visitor's own profile. The guest's entries move into it with
// the dates they were tracked; a copy would leave two lists drifting apart.
export function join(name) {
  const p = blank("device", name, [...name][0]);
  const g = state.profiles.guest;
  Object.assign(p, { tracked: g.tracked, read: g.read, off: g.off });
  state.profiles.guest = empty().profiles.guest;
  state.profiles.device = p;
  activate("device");
}

export function clearAll() {
  state = empty();
  try {
    localStorage.removeItem(KEY);
  } catch {}
  notify();
}

// Notifications

export const isOn = (type) => !cur().off.has(type);

export function setOn(type, on) {
  if (on) cur().off.delete(type);
  else cur().off.add(type);
  save();
}

export const eventID = (ev) => `${ev.type}:${ev.item.id}:${ev.at}`;
export const isRead = (ev) => cur().read.has(eventID(ev));

export function markRead(evs) {
  for (const ev of evs) cur().read.add(eventID(ev));
  save();
}

// settleFeed squares the read marks with a feed just fetched for the active
// profile, newest first. Marks for events no longer in it go only once there
// are many: dropped at once, an un-tracked entry brought back by 復原 would
// have its read notices unread again.
export function settleFeed(evs) {
  const p = cur();
  const ids = evs.map(eventID);
  if (p.fresh) p.read = new Set(ids.slice(UNREAD));
  else if (p.read.size > MAX_READ) {
    const read = new Set(ids.filter((id) => p.read.has(id)));
    if (read.size === p.read.size) return;
    p.read = read;
  } else return;
  delete p.fresh;
  save();
}
