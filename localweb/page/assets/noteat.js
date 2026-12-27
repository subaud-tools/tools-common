// noteat.js: a small box beside a spot in a design or a document, for a note
// on that spot.
import { h, buttons } from './dom.js';
import { submitOnEnter } from './enter.js';

const GAP = 8; // from the spot, and from the window's edges
const LEAST = 72, MOST = 360; // the text box's height, .kit-draft's own, while there is room

// noteAt opens the box over the page and gives it the focus: what it is on,
// the text box, then send, more's buttons and Cancel, and under them a line
// for what there is to say. send is filled unless plain. It sits below the spot, above it when it doesn't
// fit below, and always inside the window; move puts it at the spot's new
// place. Enter or send gives onSend the trimmed words and then closes it; when
// onSend answers a promise it stays, locked, until that settles, and a refusal
// leaves it open with its words. Esc, taken before the page's own keys and
// marked used, and Cancel close it with nothing sent. onClose hears every
// close, and the focus goes back to what had it.
export function noteAt(o) {
  const returnTo = document.activeElement;
  const asks = o.placeholder || 'What should change here?';
  let at = o.at;
  let open = true;
  let sending = false; // onSend's promise is out
  let aside = false; // show(false)
  let held = null; // why sending is off
  let words = '', failed = false; // the line said, over held's
  const box = h('textarea', { class: 'kit-note kit-draft', rows: 3, placeholder: asks, 'aria-label': asks });
  const label = h('div', { class: 'kit-label' });
  const line = h('div', { class: 'kit-note-said', role: 'status' });
  const more = o.more || [];
  const row = buttons([{ label: o.sendLabel || 'Add instruction', fill: !o.plain, run: send }, ...more, { label: 'Cancel', run: close }]);
  const [sendButton, ...rest] = row.children;
  const cancel = rest.pop();
  const el = h('div', { class: 'kit-float kit-note-at', role: 'dialog' }, label, box, row, line);
  submitOnEnter(box, send);

  function send() {
    if (!open || sending || aside) return;
    if (held !== null) return say(''); // held's why again
    const text = box.value.trim();
    if (!text) return say('say something first');
    const answer = o.onSend(text);
    if (typeof answer?.then !== 'function') return close();
    if (!open) return;
    // Its own button is about to go off, which would drop the focus.
    if (el.contains(document.activeElement)) box.focus({ preventScroll: true });
    sending = true;
    say('sending…');
    answer.then(close, why => {
      if (!open) return;
      sending = false;
      say(String(why?.message ?? why ?? '') || 'not sent', true);
    });
  }

  function say(text, bad = false) {
    words = text;
    failed = bad;
    draw();
  }
  function draw() {
    line.textContent = words || (aside ? '' : held) || '';
    line.toggleAttribute('data-failed', failed);
    // Read only, not disabled, so the focus stays in it while a send is out.
    box.readOnly = sending;
    el.toggleAttribute('data-aside', aside);
    el.hidden = aside && !words;
    if (sending) el.setAttribute('aria-busy', 'true');
    else el.removeAttribute('aria-busy');
    sendButton.disabled = sending || held !== null;
    rest.forEach((b, i) => { b.disabled = sending || held !== null || !!more[i].disabled; });
    cancel.disabled = sending;
    fit();
  }
  function rename(on) {
    label.textContent = `On ${on}`;
    el.setAttribute('aria-label', label.textContent);
    fit();
  }

  // What can be seen of the window: an on-screen keyboard shortens the visual
  // viewport and leaves the window's own height as it was.
  const seen = window.visualViewport;
  let opens = 0; // the whole box's height as it opens
  let side = ''; // below, above, or neither: no room on either, so it is over the spot
  const room = () => {
    const end = seen.offsetTop + seen.height;
    const head = seen.offsetTop + GAP, foot = Math.min(end, o.foot ? o.foot() : end) - GAP;
    return { head, foot, below: Math.max(head, at.bottom + GAP), above: Math.min(foot, at.top - GAP) };
  };
  // place picks the side by the height the box opens at, never by what has
  // been typed, so a move by a pixel doesn't send a long note to the other side.
  function place() {
    const { head, foot, below, above } = room();
    side = below + opens <= foot ? 'below' : above - opens >= head ? 'above' : 'neither';
    fit();
  }
  // fit holds the box to the room on its side: the text box has what the rest
  // leaves, and scrolls.
  function fit() {
    if (!side) return;
    const { head, foot, below, above } = room();
    const space = side === 'below' ? foot - below : side === 'above' ? above - head : foot - head;
    const left = Math.max(0, space - (el.offsetHeight - box.offsetHeight));
    box.style.maxHeight = `${Math.min(MOST, left)}px`;
    box.style.minHeight = `${Math.min(LEAST, left)}px`;
    const tall = el.offsetHeight;
    const right = document.documentElement.clientWidth - el.offsetWidth - GAP;
    const top = side === 'below' ? below : at.top - GAP - tall;
    el.style.left = `${Math.max(GAP, Math.min(at.left, right))}px`;
    el.style.top = `${Math.max(head, Math.min(top, foot - tall))}px`;
  }

  const onKey = e => {
    if (e.key !== 'Escape' || e.isComposing || e.defaultPrevented || aside) return;
    e.preventDefault();
    if (!o.onEsc?.() && !sending) close();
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

  // The box grows with its words, so it is fitted again as they are typed, and
  // placed again when what is seen of the window changes size (a keyboard
  // coming up).
  box.addEventListener('input', fit);
  seen.addEventListener('resize', place);
  document.addEventListener('keydown', onKey, true);
  rename(o.on);
  draw();
  document.body.append(el);
  opens = el.offsetHeight;
  place();
  box.focus({ preventScroll: true });
  return {
    el,
    move(next) {
      at = next;
      place();
    },
    say: text => say(text),
    hold(why) {
      held = why ?? null;
      if (!sending) [words, failed] = ['', false];
      draw();
    },
    rename,
    show(on) {
      if (aside === !on) return;
      aside = !on;
      draw();
      if (on) box.focus({ preventScroll: true });
    },
    close,
  };
}
