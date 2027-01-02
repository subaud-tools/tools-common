// Who is signed in, and what happens once that ends. Run by `just kit-tests`.
import { show } from './fakedom.js';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createApi } from '../assets/api.js';
import { live } from '../assets/live.js';
import { signInEnded, goesByItself } from '../assets/signin.js';
import { fakeFetch, fakeTimers, fakeEventSource } from './fakes.js';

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
