// The billet sign-in-ended state. On a billet workspace, CloudFront answers
// any request whose workspace cookie has run out (it lasts 12 hours) with HTTP
// 403 and billet's small sign-in page, and billet marks that answer with
// X-Billet-Signin: billet's start page for the workspace
// (https://billet.subaud.io/?w=tools). Any other 403 is the tool's own.
//
// createApi and live() hand every answer they get to signInSeen. On the first
// with the header, for that window and for good:
// - every live() of the window stops (no stream, no polls) with status
//   'signin', and one started later starts stopped;
// - the request's error is an ApiError whose isSignInEnded is true and whose
//   message is SIGNIN_TEXT, never the answer's body;
// - in the top window with no typed text on the page (typedText), the tab
//   goes to the header's address with then=open and to= the page's address,
//   and the bar's pill reads "Your billet sign-in ended";
//   otherwise the pill reads "Your billet sign-in ended:" with a Sign in
//   button that does the same (goToSignIn). billet's start page signs the
//   browser in again and comes back to the address;
// - in a frame (cast's split page), the page draws nothing and posts
//   {type: "kit.signin", to: <the header>} to its parent, which shows it
//   once in its own bar and moves the whole tab (by itself only with no tool
//   page in a frame, since it can't read a frame's boxes).
//
// The state is per window. A caller passes its own window (o.window) only in
// tests; pages use the global one.

export const SIGNIN_HEADER = 'X-Billet-Signin';
export const SIGNIN_TEXT = 'Your billet sign-in ended';

const states = new WeakMap(); // window -> { to, going, framed }
const listeners = new WeakMap(); // window -> Set of callbacks
const focusedText = new WeakMap(); // contenteditable host -> its text when it first took the focus

const own = w => w || globalThis.window;

// The page's contenteditable boxes have no defaultValue: each one's drawn
// text is what it held when it first took the focus.
if (globalThis.document && typeof globalThis.document.addEventListener === 'function') {
  globalThis.document.addEventListener('focusin', ev => {
    const t = ev.target;
    if (t && t.isContentEditable && !focusedText.has(t)) focusedText.set(t, t.textContent);
  }, true);
}

// signInHeader is the answer's X-Billet-Signin when it is an http(s)
// address, else null.
export function signInHeader(res) {
  try {
    const v = res?.headers?.get(SIGNIN_HEADER);
    return v && /^https?:$/.test(new URL(v).protocol) ? v : null;
  } catch {
    return null;
  }
}

// signInAddress is header (billet's start page, with or without ?w=) with
// then=open and to added.
export function signInAddress(header, to) {
  const u = new URL(header);
  u.searchParams.set('then', 'open');
  u.searchParams.set('to', to);
  return u.href;
}

const TEXT_TYPES = new Set(['', 'text', 'search', 'url', 'tel', 'email', 'password', 'number']);

// boxesOf is what typing could have changed on the page: each box's value, what
// it was drawn with (undefined for a contenteditable that never took the
// focus), an input's type, and off when the reader can't type in it.
function boxesOf(doc = globalThis.document) {
  if (!doc) return [];
  return [...doc.querySelectorAll('textarea, input, [contenteditable]')].map(el => {
    const off = !!(el.disabled || el.readOnly);
    if (el.localName === 'textarea') return { off, value: el.value, drawn: el.defaultValue };
    if (el.localName === 'input') return { off, type: (el.getAttribute('type') || '').toLowerCase(), value: el.value, drawn: el.defaultValue };
    return { off, value: el.textContent, drawn: el.isContentEditable ? focusedText.get(el) : undefined };
  });
}

const typed = b => !b.off && (b.type === undefined || TEXT_TYPES.has(b.type)) && b.drawn !== undefined && b.value !== b.drawn;

// goesByItself says whether a page whose sign-in ended goes to sign in by
// itself: never from a frame, and never while a box holds typed text, which
// leaving would lose.
export function goesByItself({ framed, boxes }) {
  return !framed && !boxes.some(typed);
}

// typedText says whether a box on the page holds text that differs from what
// it was drawn with: a textarea or text-like input (value against
// defaultValue; read-only and disabled ones aside), or a contenteditable
// whose text changed since it first took the focus (one never focused holds
// what the page drew).
export function typedText(doc = globalThis.document) {
  return boxesOf(doc).some(typed);
}

// signInEnded is the window's state once an answer carried the header
// ({to: the header, going, framed}), else null.
export function signInEnded(win) {
  return states.get(own(win)) || null;
}

// onSignInEnded calls fn(state) when the window's sign-in ends, at once when
// it already has. It returns a function that stops it.
export function onSignInEnded(fn, win) {
  const w = own(win);
  const st = states.get(w);
  if (st) {
    fn(st);
    return () => {};
  }
  let set = listeners.get(w);
  if (!set) listeners.set(w, (set = new Set()));
  set.add(fn);
  return () => set.delete(fn);
}

// goToSignIn takes the window to billet's start page, coming back to its
// address; nothing before the sign-in ended.
export function goToSignIn(win) {
  const w = own(win);
  const st = states.get(w);
  if (st) w.location.assign(signInAddress(st.to, w.location.href));
}

// endSignIn ends the window's sign-in with header's address, the first time
// only, and returns the state.
export function endSignIn(header, win) {
  const w = own(win);
  const had = states.get(w);
  if (had) return had;
  let framed = false;
  try {
    framed = w.top !== w.self;
  } catch {
    framed = true;
  }
  const st = { to: header, going: goesByItself({ framed, boxes: boxesOf(w.document) }), framed };
  states.set(w, st);
  if (framed) {
    try {
      w.parent.postMessage({ type: 'kit.signin', to: header }, '*');
    } catch {
      // a parent gone: nothing to tell
    }
  }
  const set = listeners.get(w);
  listeners.delete(w);
  for (const fn of set || []) {
    try {
      fn(st);
    } catch (err) {
      console.error('signin: a listener threw', err);
    }
  }
  if (st.going) goToSignIn(w);
  return st;
}

// signInSeen ends the window's sign-in when res carries the header, and says
// whether it did.
export function signInSeen(res, win) {
  const header = signInHeader(res);
  if (!header) return false;
  endSignIn(header, win);
  return true;
}
