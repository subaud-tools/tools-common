import { test, eq, assert, fixture } from './harness.js';
import { listenForAsks } from '/_kit/asks.js';
import { bar } from '/_kit/dom.js';
import { fakeTimers, flush } from './fakes.js';

const HOME = 'https://billet.example.test/?w=tools';
const SECRET = 'not-a-real-key-0123456789';
const ask = (id, name, more = {}) => ({ id, name, work: 'diazo data science kind', ...more });

// net is a fake fetch that answers by route and records every request: the
// feed answers feed (a list, or a status number), billet's secrets API
// answers save (a status and body), the answer route 204.
function net() {
  const n = {
    calls: [],
    feed: [],
    save: { status: 200, body: { name: 'WANDB_API_KEY', state: 'added' } },
    fetch(url, init = {}) {
      const u = String(url);
      n.calls.push({ url: u, method: init.method || 'GET', init, body: init.body === undefined ? '' : String(init.body) });
      const json = (o, status = 200) => Promise.resolve(new Response(JSON.stringify(o), { status, headers: { 'Content-Type': 'application/json' } }));
      if (u === '/_billet/asks') return typeof n.feed === 'number' ? json({ error: 'no' }, n.feed) : json(n.feed);
      if (u.startsWith('/_billet/asks/')) return Promise.resolve(new Response(null, { status: 204 }));
      if (u === 'https://billet.example.test/api/session/refresh' && n.refresh !== undefined) {
        return Promise.resolve(new Response(null, { status: n.refresh }));
      }
      if (u.startsWith('https://billet.example.test/api/me/secrets/')) {
        if (Array.isArray(n.save)) { const next = n.save.shift(); return json(next.body, next.status); }
        if (n.save instanceof Error) return Promise.reject(n.save);
        return json(n.save.body, n.save.status);
      }
      return Promise.reject(new Error('unexpected request ' + u));
    },
  };
  return n;
}

function listen(n, timers = fakeTimers(), more = {}) {
  const l = listenForAsks({ home: HOME, workspace: 'tools', tool: 'diazo', fetch: n.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout, ...more });
  return { l, timers };
}

const sheetEl = () => document.querySelector('.kit-sheet');
const valueInput = () => sheetEl().querySelector('input[type="password"]');
const button = label => [...sheetEl().querySelectorAll('.kit-btns button')].find(b => b.textContent === label);
const press = key => document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
const answers = n => n.calls.filter(c => c.url.startsWith('/_billet/asks/')).map(c => [c.url, c.method, JSON.parse(c.body)]);

test('asks: an open ask opens the masked sheet, drawn as the mockup', async () => {
  const n = net();
  n.feed = [ask('a1', 'WANDB_API_KEY', { why: 'to run the live W&B test' })];
  const { l } = listen(n);
  try {
    await flush();
    eq(n.calls.map(c => [c.url, c.method]), [['/_billet/asks', 'GET']], 'one poll of the feed on its own host');
    const s = sheetEl();
    assert(s, 'the sheet opens');
    eq(s.querySelector('.kit-sheet-head').textContent, 'Your agent wants a secret');
    eq(s.querySelector('.kit-sheet-body p').textContent, 'Your agent in tools (diazo data science kind) asked for this to run the live W&B test.');
    eq(s.querySelector('.kit-sheet-body p b').textContent, 'tools');
    const [name, value] = s.querySelectorAll('input');
    eq([name.value, name.readOnly, name.type], ['WANDB_API_KEY', true, 'text'], 'the name, read-only');
    eq([value.value, value.type, value.getAttribute('autocomplete')], ['', 'password', 'off'], 'the value, masked');
    eq(['data-1p-ignore', 'data-op-ignore', 'data-lpignore', 'data-bwignore', 'data-form-type', 'autocapitalize'].map(a => value.getAttribute(a)), ['', '', 'true', '', 'other', 'none'], 'password managers skip the value');
    eq(value.spellcheck, false, 'no spellcheck');
    eq([...s.querySelectorAll('.kit-field-label')].map(x => x.textContent), ['Name', 'Value']);
    eq(s.querySelector('.kit-field-hint'), null, 'no line on where it goes');
    eq([...s.querySelectorAll('.kit-btns button')].map(b => b.textContent), ['Save', 'Cancel']);
    assert(s.querySelector('.kit-sheet-error'), 'the error line');
    assert(document.activeElement === value, 'focus on the value');
    await l.poll();
    eq(document.querySelectorAll('.kit-sheet').length, 1, 'one sheet for one ask, poll after poll');
  } finally { l.stop(); }
  assert(!sheetEl(), 'stop closes it');
});

test('asks: with no why the line ends at "this"; the ask\'s workspace wins', async () => {
  const n = net();
  n.feed = [ask('a1', 'K', { workspace: 'other', work: '' })];
  const { l } = listen(n);
  try {
    await flush();
    eq(sheetEl().querySelector('.kit-sheet-body p').textContent, 'Your agent in other asked for this.');
  } finally { l.stop(); }
});

test('asks: no hosted place, no request and no sheet', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  for (const home of [undefined, '', '/', 'file:///x', 'http://billet.example.test/']) {
    eq(listenForAsks({ home, workspace: 'w', tool: 'cast', fetch: n.fetch }), null, `home ${home}`);
  }
  await flush();
  eq(n.calls.length, 0);
  assert(!sheetEl());
});

test('asks: the bar listens once the guide\'s place arrives, and not without one', async () => {
  const guide = d => 'data:application/json,' + encodeURIComponent(JSON.stringify(d));
  const place = { workspace: 'tools', home: HOME, tools: [{ name: 'diazo', href: 'https://diazo.tools.example.test/', current: true }] };
  const n = net();
  const timers = fakeTimers();
  const env = { fetch: n.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout };
  const without = bar({ brand: { name: 'diazo' }, guideUrl: guide({ tool: 'diazo', tools: [] }), asks: env });
  eq(await without.asks, null, 'no place, no listener');
  await flush();
  eq(n.calls.length, 0, 'no request to the feed');
  n.feed = [ask('a1', 'K')];
  const b = bar({ brand: { name: 'diazo' }, guideUrl: guide({ tool: 'diazo', tools: [], place }), asks: env });
  const l = await b.asks;
  try {
    assert(l, 'a listener');
    await flush();
    eq(n.calls.map(c => c.url), ['/_billet/asks']);
    assert(sheetEl(), 'the sheet opens');
    valueInput().value = SECRET;
    button('Save').click();
    await flush();
    eq(JSON.parse(n.calls[1].body), { value: SECRET, source: 'diazo' }, 'the guide\'s tool is the source');
  } finally { l && l.stop(); }
});

test('asks: on your own machine, a place with no home, the bar listens for nothing and makes no request', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const timers = fakeTimers();
  const place = { workspace: 'Court Mini', home: '', machine: true, launcher: { href: 'https://mini.example.ts.net/' }, tools: [{ name: 'diazo', href: 'https://mini.example.ts.net:8401/', current: true }] };
  const b = bar({
    brand: { name: 'diazo' },
    guideUrl: 'data:application/json,' + encodeURIComponent(JSON.stringify({ tool: 'diazo', tools: [], place })),
    asks: { fetch: n.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout },
  });
  await b.place;
  eq(await b.asks, null, 'no listener');
  await flush();
  eq(n.calls.length, 0, 'no request');
  assert(!sheetEl(), 'no sheet');
});

test('asks: Save with no value sends nothing and stays on the box', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const { l } = listen(n);
  try {
    await flush();
    button('Save').focus();
    button('Save').click();
    await flush();
    eq(n.calls.length, 1, 'only the feed was asked');
    assert(sheetEl() && document.activeElement === sheetEl().querySelectorAll('input')[1], 'the focus is on the value');
    assert(!button('Save').disabled, 'Save still works');
  } finally { l.stop(); }
});

test('asks: Save sends the value in one request, to billet, then answers saved and closes', async () => {
  const n = net();
  n.feed = [ask('a 1', 'WANDB_API_KEY')];
  const { l } = listen(n);
  try {
    await flush();
    valueInput().value = SECRET;
    button('Save').click();
    await flush();
    const withValue = n.calls.filter(c => c.url.includes(SECRET) || c.body.includes(SECRET));
    eq(withValue.length, 1, 'the value is in exactly one request');
    const put = withValue[0];
    eq([put.url, put.method, put.init.credentials], ['https://billet.example.test/api/me/secrets/WANDB_API_KEY', 'PUT', 'include']);
    eq([put.init.headers['X-Billet'], put.init.headers['Content-Type']], ['1', 'application/json']);
    const want = [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(put.body)))].map(b => b.toString(16).padStart(2, '0')).join('');
    eq(put.init.headers['x-amz-content-sha256'], want, 'the body\'s SHA-256, which CloudFront\'s origin access control needs');
    eq(JSON.parse(put.body), { value: SECRET, source: 'diazo' });
    eq(answers(n), [['/_billet/asks/a%201/answer', 'POST', { answer: 'saved' }]]);
    assert(!sheetEl(), 'the sheet closes');
    for (const store of [localStorage, sessionStorage]) {
      for (let i = 0; i < store.length; i++) assert(!store.getItem(store.key(i)).includes(SECRET), 'never in storage');
    }
    assert(!location.href.includes(SECRET), 'never in the address');
    n.feed = [ask('a 1', 'WANDB_API_KEY')];
    await l.poll();
    assert(!sheetEl(), 'an answered ask still in the feed does not open again');
    eq(n.calls.filter(c => c.url.includes(SECRET) || c.body.includes(SECRET)).length, 1, 'still one request with the value');
  } finally { l.stop(); }
});

test('asks: an answer that fails to arrive is sent again at the next poll, without reopening the sheet', async () => {
  const n = net();
  n.feed = [ask('a1', 'WANDB_API_KEY')];
  const base = n.fetch;
  let failNext = true;
  n.fetch = (url, init) => {
    if (String(url).startsWith('/_billet/asks/') && failNext) {
      failNext = false;
      n.calls.push({ url: String(url), method: init.method, init, body: String(init.body) });
      return Promise.reject(new Error('network'));
    }
    return base(url, init);
  };
  const { l } = listen(n);
  try {
    await flush();
    valueInput().value = SECRET;
    button('Save').click();
    await flush();
    assert(!sheetEl(), 'the sheet closes after the save');
    await l.poll();
    await flush();
    assert(!sheetEl(), 'the sheet does not open again');
    eq(answers(n), [['/_billet/asks/a1/answer', 'POST', { answer: 'saved' }], ['/_billet/asks/a1/answer', 'POST', { answer: 'saved' }]], 'the answer is sent again');
    eq(n.calls.filter(c => c.url.includes(SECRET) || c.body.includes(SECRET)).length, 1, 'the value is not sent again');
  } finally { l.stop(); }
});

test('asks: a save that comes back signed out renews the sign-in once and saves', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  n.refresh = 204;
  n.save = [{ status: 401, body: { error: 'sign in again' } }, { status: 201, body: { result: 'added' } }];
  const { l } = listen(n);
  try {
    await flush();
    valueInput().value = SECRET;
    button('Save').click();
    await flush();
    const renew = n.calls.filter(c => c.url === 'https://billet.example.test/api/session/refresh');
    eq(renew.length, 1, 'one refresh');
    eq([renew[0].method, renew[0].init.credentials, renew[0].init.headers['X-Billet']], ['POST', 'include', '1']);
    assert(/^[0-9a-f]{64}$/.test(renew[0].init.headers['x-amz-content-sha256']), 'the empty body\'s hash');
    assert(!renew[0].body.includes(SECRET), 'the refresh carries no value');
    eq(n.calls.filter(c => c.body.includes(SECRET) || c.url.includes(SECRET)).map(c => c.url), ['https://billet.example.test/api/me/secrets/K', 'https://billet.example.test/api/me/secrets/K'], 'the value only in the two saves');
    assert(!sheetEl(), 'saved and closed');
    eq(answers(n), [['/_billet/asks/a1/answer', 'POST', { answer: 'saved' }]]);
  } finally { l.stop(); }
});

test('asks: a refusal keeps the sheet open with billet\'s reason, and answers nothing', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const { l } = listen(n);
  try {
    await flush();
    valueInput().value = SECRET;
    n.save = { status: 400, body: { error: 'the name must be upper case' } };
    button('Save').click();
    await flush();
    assert(sheetEl(), 'still open');
    eq(sheetEl().querySelector('.kit-sheet-error').textContent, 'Not saved: the name must be upper case');
    eq(valueInput().value, SECRET, 'the field as it was');
    eq(button('Save').disabled, false, 'Save again');
    n.save = { status: 401, body: { error: 'unauthorized' } };
    button('Save').click();
    await flush();
    eq(sheetEl().querySelector('.kit-sheet-error').textContent, 'Not saved: you\'re signed out. Sign in again.');
    n.save = new TypeError('Failed to fetch');
    button('Save').click();
    await flush();
    eq(sheetEl().querySelector('.kit-sheet-error').textContent, 'Not saved: no answer from billet.');
    eq(answers(n), [], 'no answer');
  } finally { l.stop(); }
});

test('asks: while it is saving, the value and both buttons are off; a refusal turns them on with the value kept', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const real = n.fetch;
  let refuse;
  const { l } = listen(n, fakeTimers(), { fetch: (url, init) => String(url).includes('/api/me/secrets/')
    ? new Promise(r => { refuse = () => r(new Response(JSON.stringify({ error: 'too long' }), { status: 400 })); })
    : real(url, init) });
  const off = () => [valueInput().disabled, button('Save').disabled, button('Cancel').disabled];
  try {
    await flush();
    valueInput().value = SECRET;
    button('Save').click();
    for (let i = 0; !refuse && i < 20; i++) await flush();
    eq(off(), [true, true, true]);
    button('Cancel').click();
    await flush();
    assert(sheetEl(), 'Cancel does nothing');
    eq(answers(n), []);
    refuse();
    await flush();
    eq(off(), [false, false, false]);
    eq(valueInput().value, SECRET);
    assert(document.activeElement === valueInput(), 'the focus is on the value');
  } finally { l.stop(); }
});

test('asks: Cancel answers cancelled and closes; the value goes nowhere', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const { l } = listen(n);
  try {
    await flush();
    valueInput().value = SECRET;
    button('Cancel').click();
    await flush();
    eq(answers(n), [['/_billet/asks/a1/answer', 'POST', { answer: 'cancelled' }]]);
    assert(!sheetEl(), 'closed');
    eq(n.calls.filter(c => c.url.includes(SECRET) || c.body.includes(SECRET)).length, 0);
  } finally { l.stop(); }
});

test('asks: Esc and the backdrop leave it open', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const { l } = listen(n);
  try {
    await flush();
    press('Escape');
    document.querySelector('.kit-backdrop').click();
    await flush();
    assert(sheetEl(), 'still open');
    eq(answers(n), [], 'nothing answered');
  } finally { l.stop(); }
});

test('asks: an ask that leaves the feed closes its sheet at the next poll; the next one opens', async () => {
  const n = net();
  n.feed = [ask('a1', 'FIRST'), ask('a2', 'SECOND')];
  const { l, timers } = listen(n);
  try {
    await flush();
    eq(sheetEl().querySelector('input').value, 'FIRST', 'the oldest first');
    valueInput().value = 'typed';
    eq([...timers.pending.values()].map(t => t.ms), [2000], 'polls again in two seconds');
    n.feed = [ask('a2', 'SECOND')];
    timers.tick();
    await flush();
    eq(document.querySelectorAll('.kit-sheet').length, 1, 'one sheet');
    eq(sheetEl().querySelector('input').value, 'SECOND', 'then the next');
    eq(valueInput().value, '', 'a fresh field');
    n.feed = [];
    timers.tick();
    await flush();
    assert(!sheetEl(), 'closed everywhere');
    eq(answers(n), [], 'closing for the feed answers nothing');
  } finally { l.stop(); }
});

test('asks: polls only while the page is visible, and once on coming back', async () => {
  const n = net();
  const { l, timers } = listen(n);
  let state = 'visible';
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state });
  try {
    await flush();
    eq(n.calls.length, 1);
    state = 'hidden';
    timers.tick();
    await flush();
    eq(n.calls.length, 1, 'no poll while hidden');
    eq(timers.pending.size, 0, 'nothing scheduled');
    state = 'visible';
    document.dispatchEvent(new Event('visibilitychange'));
    await flush();
    eq(n.calls.length, 2, 'one poll on coming back');
    eq(timers.pending.size, 1, 'and on every two seconds again');
  } finally {
    delete document.visibilityState;
    l.stop();
  }
});

test('asks: a page in a frame doesn\'t poll', async () => {
  // framedbar.html draws the kit's bar in a frame, from a guide answer with a
  // hosted place: its bar must not listen.
  const place = { workspace: 'tools', home: HOME, tools: [{ name: 'diazo', href: 'https://diazo.tools.example.test/', current: true }] };
  const guide = 'data:application/json,' + encodeURIComponent(JSON.stringify({ tool: 'diazo', tools: [], place }));
  const frame = document.createElement('iframe');
  frame.src = '/framedbar.html?guide=' + encodeURIComponent(guide);
  fixture().append(frame);
  try {
    const end = Date.now() + 3000;
    while (!frame.contentWindow.barDone && Date.now() < end) await new Promise(r => setTimeout(r, 20));
    assert(frame.contentWindow.barDone, 'the framed bar has its place');
    await new Promise(r => setTimeout(r, 300));
    const asked = frame.contentWindow.performance.getEntriesByType('resource').filter(e => e.name.includes('/_billet/asks'));
    eq(asked.length, 0, 'no request to the feed');
    assert(!frame.contentDocument.querySelector('.kit-sheet'), 'no sheet');
  } finally { fixture(); }
});

test('asks: a second listener in the window takes over, so one ask draws one sheet', async () => {
  const n = net();
  n.feed = [ask('a1', 'K')];
  const first = listen(n).l;
  const second = listen(n).l;
  try {
    await flush();
    await first.poll();
    eq(document.querySelectorAll('.kit-sheet').length, 1, 'one sheet');
    eq(n.calls.length, 2, 'each asked once on starting');
    await first.poll();
    eq(n.calls.length, 2, 'the first asks no more');
  } finally { first.stop(); second.stop(); }
  assert(!sheetEl());
});
