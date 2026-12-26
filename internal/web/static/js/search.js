// The phone header shows an icon in place of the search field (kura.css). A tap
// opens the field in the header and focuses it, both inside the click handler:
// iOS brings up the keyboard only for a focus made during the tap itself.
// Rejected: opening Browse and focusing its field once rendered — the focus
// then comes after the tap, so the visitor has to find and tap the field again.
// The icon stays a link to /browse for modified clicks and for before this
// module runs.

const header = document.querySelector(".k-header");
const icon = header.querySelector(".k-search-icon");
const field = header.querySelector(".k-search input");

function setOpen(on) {
  header.classList.toggle("is-searching", on);
  icon.setAttribute("aria-expanded", String(on));
}

setOpen(false);

// Installed before the router's own click listener (app.js imports this
// module), whose defaultPrevented check then leaves the icon alone.
document.addEventListener("click", (e) => {
  if (!e.target.closest(".k-search-icon")) return;
  if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  // Browse on a phone already has a keyword field, which filters the list on
  // screen; a second one above it would start the list over.
  const own = document.querySelector(".k-browse .k-bf--narrow [name=q]");
  if (own?.getClientRects().length) {
    setOpen(false);
    own.scrollIntoView({ block: "center" });
    own.focus({ preventScroll: true });
    return;
  }
  const on = !header.classList.contains("is-searching");
  setOpen(on);
  if (on) field.focus();
});

field.addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || e.isComposing || !header.classList.contains("is-searching")) return;
  setOpen(false);
  icon.focus();
});

// The next view starts with the field closed: on Browse it would sit right
// above the page's own keyword field.
document.addEventListener("click", (e) => {
  if (e.target.closest("a[href^='/']:not(.k-search-icon)")) setOpen(false);
});
addEventListener("popstate", () => setOpen(false));

// app.js opens the results; the field has done its job.
document.addEventListener("submit", (e) => {
  if (e.target.matches("form.k-search")) setOpen(false);
});
