// livecard.js: a card for something live (a page running in an iframe, a 3D
// view), and ⤢ for it. viewer.js shows a copy, which would start a page again
// and blank a canvas; here the thing itself is shown bigger and keeps running.
import { h } from './dom.js';

const STOPS = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, iframe, [tabindex]:not([tabindex="-1"], .kit-live-guard)';

// What may take the focus while a card is full: whatever the kit draws in
// front of it (a note box, a sheet, the viewer, a tour, a walk's note).
const IN_FRONT = '.kit-float, .kit-viewer, .kit-tour, .kit-spot-card, [popover]';

// liveCard draws the card: one row of controls (start at its left, end and ⤢
// at its right) over the stage. The full view is a class on the card,
// kit-live-full, that fixes it over the window: nothing is copied and nothing
// moves in the document, because an iframe loads again when it is moved. So
// the card stays where the page put it, and no ancestor may hold a fixed
// element (a transform, a filter or contain would).
export function liveCard(o) {
  let full = false;
  const title = h('b', { class: 'kit-live-title', title: o.title }, o.title);
  const grow = h('button', {
    class: 'kit-grow', type: 'button', title: 'See it bigger', 'aria-label': `See ${o.title} bigger`, onclick: () => setFull(true),
  }, '⤢');
  const shut = h('button', { class: 'kit-ctl kit-live-close', type: 'button', onclick: () => setFull(false) }, 'Close');
  // The stops before and after the card while it is full: Tab past either end
  // lands on one and is sent to the other end. A keydown wouldn't do, since a
  // Tab out of an iframe in the stage is never heard here.
  const guard = to => h('span', { class: 'kit-live-guard', tabIndex: 0, onfocus: () => to()?.focus() });
  const stops = () => [...el.querySelectorAll(STOPS)].filter(n => n.getClientRects().length);
  const before = guard(() => stops().at(-1));
  const after = guard(() => stops()[0]);
  const el = h('div', { class: 'kit-card kit-live-card' }, before,
    h('div', { class: 'kit-live-head' }, title,
      h('div', { class: 'kit-live-start' }, o.start || []),
      h('div', { class: 'kit-live-end' }, o.end || []),
      grow, shut),
    h('div', { class: 'kit-live-stage' }, o.stage), after);

  // Esc is the card's only when nothing in front of it has used the key.
  const onKey = e => {
    if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || !el.isConnected) return;
    e.preventDefault();
    setFull(false);
  };
  const onFocus = e => {
    if (el.isConnected && !el.contains(e.target) && !e.target.closest?.(IN_FRONT)) shut.focus();
  };

  function draw() {
    el.classList.toggle('kit-live-full', full);
    title.hidden = shut.hidden = before.hidden = after.hidden = !full;
    grow.hidden = full;
    if (full) {
      el.setAttribute('role', 'dialog');
      el.setAttribute('aria-label', o.title);
    } else {
      el.removeAttribute('role');
      el.removeAttribute('aria-label');
    }
  }
  function setFull(on) {
    if (!!on === full) return;
    full = !!on;
    draw();
    const listen = full ? 'addEventListener' : 'removeEventListener';
    document[listen]('keydown', onKey);
    document[listen]('focusin', onFocus);
    (full ? shut : grow).focus({ preventScroll: true });
    o.onFull?.(full);
  }
  draw();
  return { el, get full() { return full; }, setFull };
}
