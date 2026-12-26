// A non-modal panel hanging off a header button: the bell's 通知 and the
// account menu. button toggles panel; wrap holds both; start, inside the
// panel, takes focus when it opens so a screen reader begins at its heading.
// Returns setOpen(open, {focus}), where focus sends focus back to the button.
export function popover({ wrap, button, panel, start, onOpen = () => {} }) {
  const isOpen = () => !panel.hidden;

  function setOpen(open, { focus = false } = {}) {
    panel.hidden = !open;
    button.setAttribute("aria-expanded", String(open));
    if (open) {
      onOpen();
      start.focus();
    } else if (focus) button.focus();
  }

  button.addEventListener("click", () => setOpen(!isOpen()));

  // The router's document listener still sees the click and navigates.
  panel.addEventListener("click", (e) => {
    if (e.target.closest("a[href^='/']")) setOpen(false);
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && isOpen()) {
      e.preventDefault();
      setOpen(false, { focus: true });
    }
  });

  // Non-modal: a press anywhere outside the button and panel closes it,
  // without pulling focus back to the button.
  document.addEventListener("pointerdown", (e) => {
    if (isOpen() && !wrap.contains(e.target)) setOpen(false);
  });

  // Tabbing out of the button and panel closes it the same way. Left open, the
  // panel (a full-width sheet on a phone) covers the page, and the control
  // that now has focus sits hidden under it. Rejected: holding Tab inside the
  // panel, which would make a non-modal popover act as a modal. No
  // relatedTarget (the window lost focus) leaves it open.
  wrap.addEventListener("focusout", (e) => {
    if (isOpen() && e.relatedTarget && !wrap.contains(e.relatedTarget)) setOpen(false);
  });

  addEventListener("popstate", () => {
    if (isOpen()) setOpen(false);
  });

  return setOpen;
}
