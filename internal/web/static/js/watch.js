import { api } from "./util.js";
import { entries, isOn, isTracked, onChange, profile, settleFeed } from "./member.js";

// What happened to the things on the watchlist: the one caller of
// POST /api/watch. The bell reads the active profile's feed kept here; the
// watchlist page fetches its own copy when it renders.

const BATCH = 100; // the server's limit per request
const STALE = 5 * 60 * 1000;

// fetchWatch asks about entries [{key, at}], in as many requests as it takes.
export async function fetchWatch(list) {
  const parts = [];
  for (let i = 0; i < list.length; i += BATCH) {
    parts.push(api("/api/watch", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ entries: list.slice(i, i + BATCH) }),
    }));
  }
  const got = await Promise.all(parts);
  return {
    entries: got.flatMap((v) => v.entries),
    events: got.flatMap((v) => v.events).sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
  };
}

const idle = (status) => ({ status, entries: [], events: [] });
let state = idle("loading"); // status: loading | ready | failed
let asked = ""; // the profile and entries state is about, or is being fetched for
let askedBy = "";
let fetchedAt = 0;
let seq = 0;
const subs = [];

export const feed = () => state;
export const onFeed = (fn) => { subs.push(fn); };

function set(next) {
  state = next;
  for (const fn of subs) fn();
}

// What a feed was computed from; the watchlist page compares it too.
export const watchSig = () => JSON.stringify([profile().id, entries()]);

export async function refreshFeed() {
  const mine = ++seq;
  const list = entries();
  asked = watchSig();
  // Another profile's events must not show while this one's load. A changed
  // list keeps what is there: every reader drops entries no longer tracked.
  if (askedBy !== profile().id) set(idle("loading"));
  askedBy = profile().id;
  try {
    const got = await fetchWatch(list);
    // The store can change in the same turn, before its own refresh starts.
    if (mine !== seq || watchSig() !== asked) return;
    fetchedAt = Date.now();
    set({ status: "ready", ...got });
    settleFeed(got.events);
  } catch (err) {
    if (mine !== seq) return;
    console.warn(err);
    asked = ""; // the next change or opened bell tries again
    if (state.status !== "ready") set(idle("failed"));
  }
}

export function refreshIfStale() {
  if (state.status === "failed" || asked === "" || (state.status === "ready" && Date.now() - fetchedAt > STALE)) refreshFeed();
}

// One microtask gathers the changes a single click makes (join moves a whole
// list) into one request.
let queued = false;
onChange(() => {
  if (queued) return;
  queued = true;
  queueMicrotask(() => {
    queued = false;
    if (watchSig() !== asked) refreshFeed();
  });
});

// The events to show, by the active profile's 通知設定. A price cut that also
// left the listing below market is one event with a flag, so it stays while
// either kind is on. Both the badge and the list count from here.
export const visibleEvents = () => state.events.filter((ev) =>
  isTracked(ev.key) && (isOn(ev.type) || (ev.below && isOn("below"))));
