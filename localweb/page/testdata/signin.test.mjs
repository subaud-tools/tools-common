// Who is signed in, and what happens once that ends. Run by `just kit-tests`.
import { show } from './fakedom.js';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createApi } from '../assets/api.js';
import { live } from '../assets/live.js';
import { signInHeader, signInEnded, goesByItself, SIGNIN_TEXT } from '../assets/signin.js';
import { fakeFetch, fakeTimers, fakeEventSource, flush } from './fakes.js';

const HOME = 'https://billet.subaud.io/?w=tools';
const PAGE = 'https://diazo.tools.billet.subaud.io/plan/x?tab=2#DCSN1';

// billet's sign-in answer: a 403 with billet's page and the header.
const signInAnswer = () => new Response('<title>Sign in</title>', { status: 403, headers: { 'X-Billet-Signin': HOME } });

// Where a page is, where it is sent and what it tells its parent; no page in it.
function place({ framed = false } = {}) {
  const win = { went: [], told: [], addEventListener() {}, removeEventListener() {} };
  win.location = { href: PAGE, assign: url => win.went.push(url) };
  win.parent = { postMessage: data => win.told.push(data) };
  win.self = win;
  win.top = framed ? {} : win;
  return win;
}

// A live() on fakes, its first stream still connecting.
function liveOn(win) {
  const f = fakeFetch(), timers = fakeTimers(), es = fakeEventSource(), statuses = [];
  const start = () => live({
    events: '/api/events', poll: '/api/poll', spotlight: false, onEvent() {}, onStatus: s => statuses.push(s), window: win,
    EventSource: es.FakeES, fetch: f.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout,
  });
  start();
  return { f, timers, es, statuses, start };
}

test('the tool\'s token is sent only by a caller that has it, and never in the address', async () => {
  const f = fakeFetch();
  f.queue.push(f.json({}), f.json({}));
  await createApi({ fetch: f.fetch }).post('/x', { a: 1 });
  await createApi({ fetch: f.fetch, token: 'tok' }).get('/x', { since: '5' });
  assert.deepEqual(f.calls.map(c => [c.url, c.init.credentials, c.init.headers['X-Local-Token']]),
    [['/api/x', 'same-origin', undefined], ['/api/x?since=5', 'same-origin', 'tok']]);
});

test('a 401 says once that the page is signed out; another refusal does not', async () => {
  const f = fakeFetch();
  let out = 0;
  const api = createApi({ fetch: f.fetch, onStale: () => out++ });
  f.queue.push(f.text('nope', 403), f.text('token required', 401), f.text('token required', 401));
  await assert.rejects(api.get('/a'), { status: 403, isStale: false, isSignInEnded: false });
  assert.equal(out, 0);
  await assert.rejects(api.get('/a'), { status: 401, isStale: true });
  await assert.rejects(api.get('/a'), { status: 401, isStale: true });
  assert.equal(out, 1);
});

test('live updates stop for good once the page is signed out', async () => {
  const { f, timers, es, statuses } = liveOn(place());
  es.last().emitError();
  f.queue.push(f.text('token required', 401));
  timers.tick();
  await flush();
  assert.deepEqual(statuses, ['polling', 'stale']);
  assert.deepEqual([timers.pending.size, es.made.length], [0, 1]);
});

test('a 401 that lands after the stream came back still signs the page out', async () => {
  const { f, timers, es, statuses } = liveOn(place());
  es.last().emitError();
  f.queue.push(f.json({ cursor: '1', events: [] }));
  timers.tick();
  await flush();
  let release;
  f.queue.push(() => new Promise(r => { release = r; }));
  timers.tick();
  es.last().emitOpen();
  release(new Response('token required', { status: 401 }));
  await flush();
  assert.equal(statuses.at(-1), 'stale');
  assert.ok(es.made.every(e => e.closed));
});

test('only a web address counts as billet\'s sign-in page', () => {
  const header = v => signInHeader(new Response('', { headers: v ? { 'X-Billet-Signin': v } : {} }));
  assert.equal(header(HOME), HOME);
  assert.deepEqual([header('javascript:alert(1)'), header('not an address'), header(null)], [null, null, null]);
});

test('when billet\'s sign-in ends, the tab goes to sign in once and is brought back to where it was', async () => {
  const win = place();
  const f = fakeFetch();
  const api = createApi({ fetch: f.fetch, window: win });
  f.queue.push(signInAnswer, signInAnswer);
  for (let i = 0; i < 2; i++) await assert.rejects(api.get('/plan'), { isSignInEnded: true, isStale: false, message: SIGNIN_TEXT });
  assert.equal(win.went.length, 1);
  const to = new URL(win.went[0]);
  assert.equal(to.origin, 'https://billet.subaud.io');
  assert.deepEqual(Object.fromEntries(to.searchParams), { w: 'tools', then: 'open', to: PAGE });
});

test('a page in a frame tells its parent the sign-in ended and stays', async () => {
  const win = place({ framed: true });
  const f = fakeFetch();
  f.queue.push(signInAnswer);
  await assert.rejects(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  assert.deepEqual([win.went, win.told], [[], [{ type: 'kit.signin', to: HOME }]]);
  assert.deepEqual(signInEnded(win), { to: HOME, going: false, framed: true });
});

test('a page whose sign-in ended stays while a box holds typed text', () => {
  const stays = (...boxes) => !goesByItself({ framed: false, boxes });
  assert.ok(!stays(), 'no boxes');
  assert.ok(stays({ value: 'a note', drawn: '' }), 'a text box');
  assert.ok(stays({ value: 'same', drawn: 'same' }, { type: 'search', value: 'q2', drawn: 'q' }), 'any one box');
  assert.ok(stays({ type: '', value: 'x', drawn: '' }), 'an input without a type');
  assert.ok(stays({ value: '', drawn: 'all deleted' }), 'emptied');
  assert.ok(!stays({ value: 'as drawn', drawn: 'as drawn' }), 'as drawn');
  assert.ok(!stays({ type: 'hidden', value: 'y', drawn: 'x' }, { off: true, value: 'y', drawn: 'x' }, { value: 'never focused' }), 'set by the page');
});

test('a page is not left by itself when its sign-in ends with a box typed in', async () => {
  const win = place();
  win.document = { querySelectorAll: () => [{ localName: 'textarea', value: 'a note', defaultValue: '' }] };
  const f = fakeFetch();
  f.queue.push(signInAnswer);
  await assert.rejects(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  assert.deepEqual(win.went, []);
  assert.deepEqual(signInEnded(win), { to: HOME, going: false, framed: false });

  // A box the page edits in place has its words as its text.
  const inPlace = document.createElement('div');
  inPlace.setAttribute('contenteditable', '');
  inPlace.isContentEditable = true;
  show(inPlace).focus();
  inPlace.textContent = 'a paragraph';
  const other = Object.assign(place(), { document });
  f.queue.push(signInAnswer);
  await assert.rejects(createApi({ fetch: f.fetch, window: other }).get('/plan'));
  assert.deepEqual(other.went, []);
});

test('live updates stop for good once billet\'s sign-in ended, and none starts after', async () => {
  const win = place({ framed: true });
  const { f, timers, es, statuses, start } = liveOn(win);
  es.last().emitOpen();
  f.queue.push(signInAnswer);
  await assert.rejects(createApi({ fetch: f.fetch, window: win }).get('/plan'));
  assert.deepEqual([statuses, es.last().closed], [['live', 'signin'], true]);
  start();
  assert.deepEqual([statuses, es.made.length, timers.pending.size], [['live', 'signin', 'signin'], 1, 0]);
});
