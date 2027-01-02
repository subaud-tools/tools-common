// A floating sheet: a small modal dialog over a backdrop, for forms such as a
// decide or change sheet. Esc or a backdrop click closes it, focus stays
// inside while it is open and returns where it was on close, and the keyboard
// layer's page keys are suspended (keys.js asks sheetOpen()). o.returnFocus
// names where focus goes on close if the opener has left the page.
// o.canDismiss, when given, is asked before Esc or a backdrop click closes the
// sheet (a draft to keep); close() always closes. A sheet with actions ends
// its button row with an error spot that handle.error(msg) fills and clears.
// setAction(i, { label, disabled, hidden }) changes its i-th action's button.
// o.wide makes it a wide sheet (kit-sheet-wide, min(720px, 92vw)) for a sheet
// that holds a list: when its body holds an element marked kit-sheet-scroll,
// that element is the only part that scrolls, so the head, the rest of the
// body and the button row stay in view.

import { h, buttons, notTwice } from './dom.js';

const stack = [];
const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]:not([tabindex="-1"])';
const FIELD = '.kit-sheet-body :is(input:not([type="hidden"]), select, textarea)';

// sheetOpen reports whether any sheet is open (the keyboard layer's gate).
export function sheetOpen() {
  return stack.length > 0;
}

export function sheet(o = {}) {
  const returnTo = document.activeElement;
  const backdrop = h('div', { class: 'kit-backdrop' });
  const el = h('div', { class: 'kit-float kit-sheet' + (o.wide ? ' kit-sheet-wide' : ''), role: 'dialog', 'aria-modal': 'true', tabindex: '-1' },
    o.title ? h('div', { class: 'kit-label kit-sheet-head' }, o.title) : null,
    o.body !== undefined ? h('div', { class: 'kit-sheet-body' }, o.body) : null,
    o.actions && o.actions.length ? buttons(o.actions) : null);
  const errorSpot = o.actions && o.actions.length ? h('p', { class: 'kit-sheet-error', role: 'alert' }) : null;
  if (errorSpot) el.querySelector('.kit-btns').append(errorSpot);
  if (o.title) el.setAttribute('aria-label', o.title);
  let open = true;

  const focusables = () => [...el.querySelectorAll(FOCUSABLE)].filter(n => !n.closest('[hidden]'));
  // Puts the focus where it starts, and comes back to when it leaves the
  // sheet: what o.start names, else the first control, else the sheet itself.
  function start() {
    for (const t of [o.start && o.start(el), focusables()[0], el]) {
      if (!t) continue;
      t.focus();
      if (document.activeElement === t) return;
    }
  }
  const top = () => stack[stack.length - 1] === handle;

  function onKey(e) {
    if (!top()) return;
    if (e.key === 'Escape' && !e.isComposing) {
      e.preventDefault();
      e.stopPropagation();
      dismiss();
    } else if (e.key === 'Tab') {
      const f = focusables();
      if (!f.length) {
        e.preventDefault();
        el.focus();
        return;
      }
      const first = f[0], last = f[f.length - 1];
      if (!el.contains(document.activeElement)) {
        e.preventDefault();
        start();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
  }
  function onFocus(e) {
    if (top() && !el.contains(e.target)) start();
  }

  function dismiss() {
    if (!o.canDismiss || o.canDismiss()) handle.close();
  }

  const handle = {
    el,
    setAction(i, next) {
      const btn = el.querySelectorAll(':scope > .kit-btns > .kit-btn')[i];
      if (!btn) return;
      if (next.label !== undefined) btn.textContent = next.label;
      if (next.disabled !== undefined) btn.disabled = !!next.disabled;
      if (next.hidden !== undefined) btn.hidden = !!next.hidden;
    },
    error(msg) {
      if (errorSpot) errorSpot.textContent = msg || '';
    },
    close() {
      if (!open) return;
      open = false;
      const i = stack.indexOf(handle);
      if (i >= 0) stack.splice(i, 1);
      document.removeEventListener('keydown', onKey, true);
      document.removeEventListener('focusin', onFocus, true);
      el.remove();
      backdrop.remove();
      restoreFocus();
      if (o.onClose) o.onClose();
    },
  };

  // Focus goes back where it was; if that element left the page, to
  // o.returnFocus, else the page's main region, else body, so keyboard users
  // keep a place.
  function restoreFocus() {
    const main = document.querySelector('main, [role="main"], .kit-read');
    for (const t of [returnTo, o.returnFocus, main]) {
      if (!t || !t.isConnected || typeof t.focus !== 'function' || t === document.body) continue;
      if (t === main && !t.hasAttribute('tabindex') && t.tabIndex < 0) t.setAttribute('tabindex', '-1');
      t.focus();
      if (document.activeElement === t) return;
    }
    document.body.focus();
  }

  backdrop.addEventListener('click', dismiss);
  document.addEventListener('keydown', onKey, true);
  document.addEventListener('focusin', onFocus, true);
  stack.push(handle);
  document.body.append(backdrop, el);
  start();
  return handle;
}

// startsOn says where a question's focus starts, and comes back to. One that
// takes something away (danger) starts on Cancel, or in the field of its body
// (a name to type): the Enter that opened it, pressed again by habit, must not
// take it away. Any other starts on its action.
export function startsOn(tone, hasField) {
  if (tone !== 'danger') return 'action';
  return hasField ? 'field' : 'cancel';
}

// How long a question holds for its action's answer.
const HOLD_MS = 10_000;

// oneAnswer runs a question's action, one press at a time. Its state, given to
// show as it changes: open (nothing on its way), held (run is on its way),
// late (still, after HOLD_MS) or, with stoppable, stoppable in place of both.
// Once run failed it is open and failed(why) follows; done() when it worked.
export function oneAnswer({ run, stoppable, show, done, failed }) {
  let state = 'open';
  const turn = to => {
    state = to;
    show(to);
  };
  return {
    state: () => state,
    async press() {
      if (state !== 'open') return;
      turn(stoppable ? 'stoppable' : 'held');
      const wait = stoppable ? undefined : setTimeout(() => turn('late'), HOLD_MS);
      try {
        await run();
        clearTimeout(wait);
        done();
      } catch (e) {
        clearTimeout(wait);
        turn('open');
        failed((e && e.message) || String(e));
      }
    },
  };
}

// confirm asks one question in a sheet: o.title asks it, o.body (text or a
// node) says what it does, then the action (o.action.label, tone 'danger' or
// 'fill') and Cancel. Focus starts where startsOn says. Esc, the backdrop or Cancel
// close it with nothing done: no test says so, so try the three when you change
// this (`just demo`), before the action and while it runs, and with danger Enter
// twice, a double press where the action will stand, and the focus pulled out.
// Pressing the action awaits o.run() with the action off, and the question
// holds: Cancel is off, and Esc and the backdrop do nothing (close() still
// closes it). With no answer after HOLD_MS it says so and lets go, Cancel now
// reading Close, since it stops nothing. Resolved closes the sheet; rejected
// shows the reason in the error spot and turns both on again. An answer after it
// was closed is dropped. o.stoppable is for a run that stops when its sheet is
// gone: Cancel, Esc and the backdrop work all along. o.disabled and
// setDisabled(bool) turn the action off and on (it stays off while run runs).
export function confirm(o) {
  let off = !!o.disabled;
  const danger = o.action.tone === 'danger';
  const tone = danger ? { danger: true } : { fill: true };
  // The body's first field, for a question that has one to fill in.
  const field = el => [...el.querySelectorAll(FIELD)].find(n => n.checkVisibility() && !n.matches(':disabled'));
  const safe = el => (startsOn(o.action.tone, !!field(el)) === 'field' ? field(el) : el.querySelectorAll(':scope > .kit-btns > .kit-btn')[1]);
  const answer = oneAnswer({
    run: () => o.run(),
    stoppable: o.stoppable,
    show(state) {
      const at = document.activeElement;
      const held = state === 'held';
      // A button that is turned off loses the focus: the sheet keeps it.
      if ((at === btn && state !== 'open') || (at === cancel && held)) s.el.focus();
      btn.disabled = state !== 'open' || off;
      cancel.disabled = held;
      cancel.textContent = state === 'late' ? 'Close' : 'Cancel';
      s.error(state === 'late' ? 'No answer yet' : '');
    },
    done: () => s.close(),
    failed(why) {
      s.error(why);
      if (off || !s.el.isConnected) return;
      const at = document.activeElement;
      if (at === s.el || !s.el.contains(at)) (danger ? safe(s.el) : btn).focus();
    },
  });
  const s = sheet({
    title: o.title,
    body: o.body,
    start: danger ? safe : undefined,
    canDismiss() {
      if (answer.state() !== 'held') return true;
      // A press on the backdrop took the focus out.
      if (!s.el.contains(document.activeElement)) s.el.focus();
      return false;
    },
    actions: [{ label: o.action.label, ...tone, disabled: off, run: () => off || answer.press() }, { label: 'Cancel', run: () => s.close() }],
  });
  const opened = performance.now();
  const [btn, cancel] = s.el.querySelectorAll(':scope > .kit-btns > .kit-btn');
  if (!off && !danger) btn.focus();
  // The second press of a double press on what opened a question can land on
  // its action, where that now stands: it must not answer, nor leave the focus
  // there for an Enter. The first press of one on the action itself does.
  if (danger) notTwice(btn, { since: () => opened, ignored: () => safe(s.el).focus() });

  return {
    el: s.el,
    close: () => s.close(),
    setDisabled(v) {
      off = !!v;
      if (answer.state() === 'open') btn.disabled = off;
    },
  };
}
