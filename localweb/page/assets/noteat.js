// noteat.js: a small box beside a spot in a design, for a note on that spot.
import { h, buttons } from './dom.js';
import { submitOnEnter } from './enter.js';

const GAP = 8; // from the spot, and from the window's edges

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

  function place() {
    const tall = el.offsetHeight;
    const right = document.documentElement.clientWidth - el.offsetWidth - GAP;
    const foot = innerHeight - tall - GAP;
    const top = at.bottom + GAP <= foot ? at.bottom + GAP : at.top - GAP - tall;
    el.style.left = `${Math.max(GAP, Math.min(at.left, right))}px`;
    el.style.top = `${Math.max(GAP, Math.min(top, foot))}px`;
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
    const had = el.contains(document.activeElement);
    el.remove();
    if (had && returnTo?.isConnected) returnTo.focus({ preventScroll: true });
    o.onClose?.();
  }

  // The box grows with its words, so it is placed again as they are typed.
  box.addEventListener('input', place);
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
