// An open page over a restart of its tool, and the files sent from it, on the
// kit's own code. Run by `just kit-tests`.
import { show } from './fakedom.js';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createApi } from '../assets/api.js';
import { uploadAttachments } from '../assets/attach.js';
import { bar } from '../assets/dom.js';
import { live } from '../assets/live.js';
import { fakeEventSource, fakeFetch, fakeTimers, flush } from './fakes.js';

// The bar asks its tool where it sits; this one is on nobody's server.
globalThis.location = new URL('http://127.0.0.1:1/plan');
globalThis.fetch = async () => new Response('{}');

// openPage is a page with its live updates on fakes, and what they told it.
function openPage(o = {}) {
  const f = fakeFetch(), timers = fakeTimers(), es = fakeEventSource(), said = [], got = [], shown = [];
  const updates = live({
    events: '/api/events', poll: '/api/poll', spotlight: false, page: 'plan', randomUUID: () => 'mine',
    onEvent: e => got.push(e.type), onStatus: s => said.push(s), onShow: p => shown.push(p),
    EventSource: es.FakeES, fetch: f.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout, ...o,
  });
  const send = (type, data, id) => es.last().onmessage({ data: JSON.stringify({ type, data }), lastEventId: id });
  return { f, timers, es, said, got, shown, send, updates };
}

test('an open page whose tool restarts tries until it is back, and goes on from where it was', async () => {
  const p = openPage();
  p.es.last().emitOpen();
  p.send('changed', {}, 'a-7');
  p.es.last().emitError(); // the tool stops
  p.f.queue.push(new Error('refused'), new Error('refused'));
  for (let i = 0; i < 2; i++) { p.timers.tick(); await flush(); }
  assert.deepEqual(p.said, ['live', 'polling', 'down'], 'it says the tool is away');
  p.f.queue.push(p.f.json({ cursor: 'a-8', events: [{ type: 'missed', data: {} }] }));
  p.timers.tick();
  await flush();
  assert.match(p.f.calls.at(-1).url, /since=a-7$/, 'asks for what came after the last it saw');
  assert.match(p.es.last().url, /since=a-8$/, 'listens again from there');
  p.es.last().emitOpen();
  p.send('after', {}, 'a-9');
  assert.deepEqual([p.said.at(-1), p.got], ['live', ['changed', 'missed', 'after']]);
  p.updates.stop();
});

// pill is what the bar says of the connection, its button after it.
const pill = head => [...head.el.querySelector('.kit-live').childNodes].map(n => n.textContent).filter(Boolean).join(' ');

test('an open page says once that a new version is there, however it hears of it, and keeps saying it', async () => {
  for (const hears of ['the tool\'s event', 'another build\'s answer']) {
    const head = bar({ brand: { name: 'demo', mark: '●' }, guideUrl: null });
    show(head.el);
    let told = 0;
    const f = fakeFetch();
    const api = createApi({ fetch: f.fetch, onNewBuild: () => { told++; head.setLive('newer'); } });
    const answers = build => f.queue.push(() => new Response('{}', { headers: { 'X-Tool-Build': build } }));
    const p = openPage({ onNewBuild: api.newBuild, onStatus: s => head.setLive(s) });
    p.es.last().emitOpen();
    answers('1.0.0+a');
    await api.get('/plan');
    assert.deepEqual([told, pill(head)], [0, 'live'], 'the same version says nothing');
    if (hears === 'the tool\'s event') {
      p.send('stale', {}, 'a-1');
      assert.equal(told, 1, 'told by the event alone');
    }
    for (let i = 0; i < 2; i++) { answers('1.1.0+b'); await api.get('/plan'); }
    assert.equal(told, 1, hears);
    p.es.last().emitError(); // the tool restarts
    assert.equal(pill(head), 'New version Reload', 'still said while the tool is away');
    p.updates.stop();
  }
});

test('a page asked to show another page does, and a tab that wasn\'t asked stays', () => {
  const p = openPage();
  assert.match(p.es.last().url, /tab=mine&page=plan$/, 'the tool knows which tab shows what');
  p.send('show', { tab: 'other', page: 'PLAN2' }, 'a-1');
  assert.deepEqual(p.shown, []);
  p.send('show', { tab: 'mine', page: 'PLAN1' }, 'a-2');
  assert.deepEqual(p.shown, ['PLAN1']);
  p.updates.stop();
});

test('a file attached on the page is sent under its own name', async () => {
  const f = fakeFetch();
  const files = [{ name: 'Q3 & Q4 #2.pdf', blob: new Blob(['a']) }, { name: 'shot.png', blob: new Blob(['b'], { type: 'image/png' }) }];
  f.queue.push(f.json({ path: 'documents/Q3 & Q4 #2.pdf' }), f.json({ path: 'screenshots/shot-1.png' }));
  assert.deepEqual(await uploadAttachments(f.fetch, '/api/upload', files), ['documents/Q3 & Q4 #2.pdf', 'screenshots/shot-1.png']);
  const sent = f.calls.map(c => [Object.fromEntries(new URL(c.url, 'http://x').searchParams), c.init.body]);
  assert.deepEqual(sent, [[{ name: 'Q3 & Q4 #2.pdf' }, files[0].blob], [{ name: 'shot.png', shot: '1' }, files[1].blob]]);
});
