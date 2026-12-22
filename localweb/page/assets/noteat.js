// noteat.js: a small box beside a spot in a design, for a note on that spot.
import { h, buttons } from './dom.js';
import { submitOnEnter } from './enter.js';

const GAP = 8; // from the spot, and from the window's edges
const LEAST = 72, MOST = 360; // the text box's height, .kit-draft's own, while there is room

// noteAt opens the box over the page and gives it the focus: what it is on,
// the text box, then send, more's buttons and Cancel. It sits below the spot,
// above it when it doesn't fit below, and always inside the window; move puts
// it at the spot's new place. Enter or send gives onSend the trimmed words and
// then closes it (nothing for an empty box). Esc, taken before the page's own
// keys and marked used, and Cancel close it with nothing sent. onClose hears
// every close, and the focus goes back to what had it.
export function noteAt(o) {
  const returnTo = document.activeElement;
  const asks = o.placeholder || 'What should change here?';
  let at = o.at;
  let open = true;
  const box = h('textarea', { class: 'kit-note kit-draft', rows: 3, placeholder: asks, 'aria-label': asks });
  const send = () => {
    const text = box.value.trim();
    if (!open || !text) return;
    o.onSend(text);
    close();
  };
  const on = `On ${o.on}`;
  const el = h('div', { class: 'kit-float kit-note-at', role: 'dialog', 'aria-label': on },
    h('div', { class: 'kit-label' }, on), box,
    buttons([{ label: o.sendLabel || 'Add instruction', fill: true, run: send }, ...(o.more || []), { label: 'Cancel', run: close }]));
  submitOnEnter(box, send);

  // What can be seen of the window: an on-screen keyboard shortens the visual
  // viewport and leaves the window's own height as it was.
  const seen = window.visualViewport;
  function place() {
    const head = seen.offsetTop + GAP;
    // The text box has the room the label and the buttons leave, and scrolls.
    const room = Math.max(0, seen.height - 2 * GAP - (el.offsetHeight - box.offsetHeight));
    box.style.maxHeight = `${Math.min(MOST, room)}px`;
    box.style.minHeight = `${Math.min(LEAST, room)}px`;
    const tall = el.offsetHeight;
    const right = document.documentElement.clientWidth - el.offsetWidth - GAP;
    const foot = seen.offsetTop + seen.height - tall - GAP;
    const top = at.bottom + GAP <= foot ? at.bottom + GAP : at.top - GAP - tall;
    el.style.left = `${Math.max(GAP, Math.min(at.left, right))}px`;
    el.style.top = `${Math.max(head, Math.min(top, foot))}px`;
  }
  const onKey = e => {
    if (e.key !== 'Escape' || e.isComposing || e.defaultPrevented) return;
    e.preventDefault();
    close();
  };
  function close() {
    if (!open) return;
    open = false;
    document.removeEventListener('keydown', onKey, true);
    seen.removeEventListener('resize', place);
    const had = el.contains(document.activeElement);
    el.remove();
    if (had && returnTo?.isConnected) returnTo.focus({ preventScroll: true });
    o.onClose?.();
  }

  // The box grows with its words, so it is placed again as they are typed, and
  // when what is seen of the window changes size (a keyboard coming up).
  box.addEventListener('input', place);
  seen.addEventListener('resize', place);
  document.addEventListener('keydown', onKey, true);
  document.body.append(el);
  place();
  box.focus({ preventScroll: true });
  return {
    el,
    move(next) {
      at = next;
      place();
    },
    close,
  };
}
