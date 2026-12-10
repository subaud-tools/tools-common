import { test, eq, assert, fixture } from './harness.js';
import { createApi, ApiError } from '/_kit/api.js';
import { live } from '/_kit/live.js';
import { bar } from '/_kit/dom.js';
import { signInHeader, signInAddress, signInEnded, goToSignIn, typedText, SIGNIN_TEXT } from '/_kit/signin.js';
import { fakeFetch, fakeTimers, fakeEventSource, flush } from './fakes.js';

const HOME = 'https://billet.subaud.io/?w=tools';
const PAGE = 'https://diazo.tools.billet.subaud.io/plan/x?tab=2#DCSN1';
const BODY = '<!doctype html><title>Sign in</title><script>location.href="https://billet.subaud.io/"</script>';

// billet's sign-in answer: CloudFront's 403 with billet's page and the header.
const signInAnswer = (header = HOME) => () =>
  new Response(BODY, { status: 403, headers: { 'Content-Type': 'text/html', 'X-Billet-Signin': header } });

// A window of the page's own: the top window, or a frame (top differs), with
// the page's boxes in root and every assign and post kept.
function fakeWindow({ framed = false, root = document.createElement('div') } = {}) {
  const assigned = [], posted = [];
  const win = {
    location: { href: PAGE, assign: url => assigned.push(url) },
    document: { querySelectorAll: s => root.querySelectorAll(s) },
    parent: { postMessage: (data, origin) => posted.push({ data, origin }) },
    assigned, posted, root,
  };
  win.self = win;
  win.top = framed ? { name: 'split page' } : win;
  return win;
}

async function failure(p) {
  try {
    await p;
  } catch (e) {
    return e;
  }
  throw new Error('no error');
}

test('signin: the header and the start page address', () => {
  eq(signInHeader(new Response('', { headers: { 'X-Billet-Signin': HOME } })), HOME);
  eq(signInHeader(new Response('', { status: 403 })), null);
  eq(signInHeader(null), null);
  const to = new URL(signInAddress(HOME, PAGE));
  eq([to.origin, to.pathname, to.searchParams.get('w'), to.searchParams.get('then'), to.searchParams.get('to')],
    ['https://billet.subaud.io', '/', 'tools', 'open', PAGE]);
  const bare = new URL(signInAddress('https://billet.subaud.io/', PAGE));
  eq([bare.searchParams.get('w'), bare.searchParams.get('then'), bare.searchParams.get('to')], [null, 'open', PAGE], 'a header with no ?w=');
});

test('signin: the answer with the header is a sign-in-ended error, never its body; nothing typed goes by itself', async () => {
  const win = fakeWindow();
  const f = fakeFetch();
  let stale = 0;
  const api = createApi({ fetch: f.fetch, window: win, onStale: () => stale++ });
  f.queue.push(signInAnswer(), signInAnswer());
  const err = await failure(api.get('/plan'));
  assert(err instanceof ApiError, 'ApiError');
  eq([err.status, err.isSignInEnded, err.isStale, err.message], [403, true, false, SIGNIN_TEXT]);
  eq(SIGNIN_TEXT, 'Your billet sign-in ended');
  eq(win.assigned, [signInAddress(HOME, PAGE)], 'the whole tab goes to billet with then=open and to=');
  eq(signInEnded(win), { to: HOME, going: true, framed: false });
  const again = await failure(api.post('/x', {}));
  eq([again.isSignInEnded, again.message], [true, SIGNIN_TEXT]);
  eq(win.assigned.length, 1, 'it goes once');
  eq(win.posted, [], 'the top window posts nothing');
  eq(stale, 0, 'not signed out of the tool');
});

test('signin: a box with typed text keeps the page and waits for Sign in', async () => {
  const root = document.createElement('div');
  const box = document.createElement('textarea');
  box.defaultValue = 'drawn';
  root.append(box);
  const win = fakeWindow({ root });
  assert(!typedText(win.document), 'a box as drawn is not typed');
  box.value = 'drawn, and a note';
  assert(typedText(win.document), 'typed');
  const f = fakeFetch();
  f.queue.push(signInAnswer());
  const err = await failure(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  assert(err.isSignInEnded, 'sign-in ended');
  eq(win.assigned, [], 'it waits');
  eq(signInEnded(win), { to: HOME, going: false, framed: false });
  eq(box.value, 'drawn, and a note', 'the note stays');
  goToSignIn(win);
  eq(win.assigned, [signInAddress(HOME, PAGE)], 'Sign in goes');
});

test('signin: which boxes count as typed', () => {
  const root = fixture();
  const win = fakeWindow({ root });
  const add = (html) => {
    root.insertAdjacentHTML('beforeend', html);
    return root.lastElementChild;
  };
  const tick = add('<input type="checkbox">');
  tick.checked = true;
  add('<input type="hidden" value="x">').value = 'y';
  const ro = add('<input readonly>');
  ro.value = 'set by the page';
  assert(!typedText(win.document), 'ticks, hidden and read-only fields are not typed text');
  const search = add('<input type="search" value="q">');
  assert(!typedText(win.document), 'a field as drawn');
  search.value = 'q2';
  assert(typedText(win.document), 'a text-like field changed');
  search.value = 'q';
  const ed = add('<div contenteditable="true">drawn text</div>');
  ed.textContent = 'redrawn by the page';
  assert(!typedText(win.document), 'a contenteditable never focused counts as drawn');
  ed.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
  assert(!typedText(win.document), 'focused, unchanged');
  ed.textContent = 'redrawn by the page, and typed';
  assert(typedText(win.document), 'a contenteditable changed since it took the focus');
  root.replaceChildren();
});

test('signin: in a frame the page tells its parent and goes nowhere', async () => {
  const win = fakeWindow({ framed: true });
  const f = fakeFetch();
  f.queue.push(signInAnswer());
  const err = await failure(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  assert(err.isSignInEnded, 'sign-in ended');
  eq(win.assigned, []);
  eq(win.posted, [{ data: { type: 'kit.signin', to: HOME, typed: false }, origin: '*' }]);
  eq(signInEnded(win).framed, true);
});

test('signin: a plain 403 is as before', async () => {
  const win = fakeWindow();
  const f = fakeFetch();
  f.queue.push(f.text('forbidden\n', 403));
  const err = await failure(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  eq([err.status, err.message, err.isSignInEnded, err.isStale], [403, 'forbidden', false, false]);
  eq(win.assigned, []);
  eq(signInEnded(win), null);
});

test('signin: a poll answered with the header stops live for good, status signin, never down', async () => {
  const win = fakeWindow({ framed: true });
  win.addEventListener = () => {};
  win.removeEventListener = () => {};
  const f = fakeFetch(), timers = fakeTimers(), es = fakeEventSource();
  const statuses = [];
  live({
    events: '/api/events', poll: '/api/poll', onEvent: () => {}, onStatus: s => statuses.push(s),
    EventSource: es.FakeES, fetch: f.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout,
    randomUUID: () => 'T1', window: win,
  });
  es.last().emitError();
  f.queue.push(signInAnswer());
  timers.tick();
  await flush();
  eq(statuses, ['polling', 'signin']);
  eq(timers.pending.size, 0, 'no more polls');
  eq(es.made.length, 1, 'no new stream');
  assert(es.last().closed, 'stream closed');
  eq(win.posted.map(p => p.data.type), ['kit.signin'], 'the frame tells its parent');
});

test('signin: an api answer with the header stops a running live, and a live started after starts stopped', async () => {
  const win = fakeWindow({ framed: true });
  win.addEventListener = () => {};
  win.removeEventListener = () => {};
  const f = fakeFetch(), timers = fakeTimers(), es = fakeEventSource();
  const statuses = [];
  const opts = {
    events: '/api/events', poll: '/api/poll', onEvent: () => {}, onStatus: s => statuses.push(s),
    EventSource: es.FakeES, fetch: f.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout,
    randomUUID: () => 'T1', window: win,
  };
  live(opts);
  es.last().emitOpen();
  f.queue.push(signInAnswer());
  await failure(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  eq(statuses, ['live', 'signin']);
  assert(es.last().closed, 'the stream closed');
  const later = [];
  live({ ...opts, onStatus: s => later.push(s) });
  eq(es.made.length, 1, 'no stream for a live started after');
  eq(timers.pending.size, 0);
  eq(later, ['signin']);
});

test('signin: the bar draws it as the signed-out pill with Sign in, and while going with no button', async () => {
  // typed: the page waits for Sign in
  const root = document.createElement('div');
  const box = document.createElement('input');
  root.append(box);
  box.value = 'typed';
  const win = fakeWindow({ root });
  const b = bar({ brand: { name: 'x' }, signIn: { window: win } });
  fixture().append(b.el);
  const pill = b.el.querySelector('.kit-live');
  const f = fakeFetch();
  f.queue.push(signInAnswer());
  await failure(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  assert(!pill.hidden && pill.classList.contains('kit-signedout'), 'the red signed-out pill');
  eq([pill.dataset.state, pill.querySelector('.kit-live-text')?.textContent], ['signin', 'Your billet sign-in ended:']);
  eq(b.moreControl.querySelector('.kit-bar-more-dot').dataset.state, 'signedout');
  const btn = pill.querySelector('button.kit-signin');
  assert(btn && btn.textContent === 'Sign in', 'Sign in');
  b.setLive('down');
  eq(pill.dataset.state, 'signin', 'nothing else is drawn over it');
  btn.click();
  eq(win.assigned, [signInAddress(HOME, PAGE)], 'Sign in goes, with no POST /signin');

  // nothing typed: it goes, and says so
  const win2 = fakeWindow();
  const b2 = bar({ brand: { name: 'x' }, signIn: { window: win2 } });
  fixture().append(b2.el);
  f.queue.push(signInAnswer());
  await failure(createApi({ fetch: f.fetch, window: win2 }).get('/plan'));
  const pill2 = b2.el.querySelector('.kit-live');
  eq([pill2.dataset.state, pill2.textContent], ['signin', 'Your billet sign-in ended: taking you to sign in…']);
  assert(pill2.classList.contains('kit-signedout') && !pill2.querySelector('button'), 'no button while going');
  eq(win2.assigned.length, 1);

  // a 401 is still signed out of the tool, with Sign in again
  const b3 = bar({ brand: { name: 'x' }, signIn: { window: fakeWindow() } });
  b3.setLive('stale');
  const p3 = b3.el.querySelector('.kit-live');
  eq([p3.dataset.state, p3.querySelector('.kit-live-text').textContent, p3.querySelector('button').textContent], ['stale', 'Signed out:', 'Sign in again']);
});

test('signin: on the page itself, a bar draws it from a request it never saw', async () => {
  // run.html is the top window: a typed box keeps it here.
  const box = document.createElement('textarea');
  fixture().append(box);
  box.value = 'my note';
  const b = bar({ brand: { name: 'x' } });
  document.getElementById('fx').append(b.el);
  const f = fakeFetch();
  f.queue.push(signInAnswer());
  await failure(createApi({ fetch: f.fetch }).get('/plan'));
  const pill = b.el.querySelector('.kit-live');
  eq([pill.dataset.state, pill.querySelector('.kit-live-text')?.textContent], ['signin', 'Your billet sign-in ended:']);
  eq(signInEnded(), { to: HOME, going: false, framed: false });
  eq(box.value, 'my note');
});
