import { test, eq, assert, fixture } from './harness.js';
import { spotlight, clearSpotlight, resumeSpotlight } from '/_kit/spotlight.js';
import { live } from '/_kit/live.js';
import { rowMenu } from '/_kit/frontpage.js';
import { pickField } from '/_kit/dom.js';
import { fakeEventSource } from './fakes.js';

const sleep = ms => new Promise(r => setTimeout(r, ms));
const step = o => ({ n: 2, of: 9, tool: 'diazo', walk: 'reply', title: 'Press Send.', note: 'Your agent reads it.', look: 'Reply under the take', ...o });
const near = (a, b) => Math.abs(a - b) <= 1;

test('spotlight: rings the data-walk control with its note and n of N, and never blocks a click', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="reply" style="margin:60px">Reply</button>';
  const btn = fx.querySelector('button');
  let clicked = 0;
  btn.addEventListener('click', () => clicked++);
  await spotlight(step());
  const ring = document.querySelector('.kit-spot-ring');
  const card = document.querySelector('.kit-spot-card');
  assert(ring && !ring.hidden && card && !card.hidden, 'drawn');
  eq(card.querySelector('.kit-spot-count').textContent, '2 of 9');
  eq(card.querySelector('.kit-spot-title').textContent, 'Press Send.');
  eq(card.querySelector('.kit-spot-note').textContent, 'Your agent reads it.');
  const r = btn.getBoundingClientRect(), rr = ring.getBoundingClientRect();
  assert(near(r.x, rr.x) && near(r.width, rr.width), `ring on the control: ${JSON.stringify([r.x, rr.x])}`);
  const at = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
  assert(at === btn, 'the control is still what a click lands on');
  btn.click();
  eq(clicked, 1);
  assert(!document.querySelector('.kit-spot-card'), 'a click on the control clears it');
});

test('spotlight: follows the control when the page scrolls', async () => {
  const fx = fixture();
  fx.innerHTML = '<div style="height:2000px"><button data-walk="reply" style="margin-top:900px">Reply</button></div>';
  await spotlight(step());
  scrollBy(0, 300);
  // A headless browser may deliver the scroll event a frame or more late; the
  // spotlight also re-places every 250ms, so the ring catches up within that.
  const at = () => [fx.querySelector('button').getBoundingClientRect().y, document.querySelector('.kit-spot-ring').getBoundingClientRect().y];
  let [ry, ringY] = at();
  for (let i = 0; i < 20 && !near(ry, ringY); i++) {
    await sleep(50);
    [ry, ringY] = at();
  }
  assert(near(ry, ringY), `ring follows: ${ry} vs ${ringY}`);
  clearSpotlight();
  scrollTo(0, 0);
});

// done collects the kit:spotlight-done messages posted to the parent (this
// page is the top window, so they come back to it).
function done() {
  const got = [];
  const on = e => { if (e.data && e.data.type === 'kit:spotlight-done') got.push(e.data); };
  addEventListener('message', on);
  return { got, stop: () => removeEventListener('message', on) };
}

test('spotlight: a click on the ringed control posts kit:spotlight-done with n, tool and walk, and the tool still gets the click', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="choose"><span>Choose</span></button>';
  let clicked = 0;
  fx.querySelector('button').addEventListener('click', () => clicked++);
  const d = done();
  await spotlight(step({ n: 4, walk: 'choose' }));
  fx.querySelector('span').click();
  await sleep(30);
  d.stop();
  eq(d.got, [{ type: 'kit:spotlight-done', n: 4, tool: 'diazo', walk: 'choose' }]);
  eq(clicked, 1);
  assert(!document.querySelector('.kit-spot-ring'), 'the ring goes');
});

test('spotlight: a click elsewhere is not the step done', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="choose">Choose</button><button id="other">Other</button>';
  const d = done();
  await spotlight(step({ walk: 'choose' }));
  fx.querySelector('#other').click();
  await sleep(30);
  d.stop();
  eq(d.got, []);
  assert(document.querySelector('.kit-spot-ring'), 'still ringed');
  clearSpotlight();
});

test('spotlight: a text box is done when its form is submitted, not when it is clicked', async () => {
  const fx = fixture();
  fx.innerHTML = '<form data-walk="reply"><textarea></textarea><button type="submit">Send</button></form>';
  let submitted = 0;
  fx.querySelector('form').addEventListener('submit', e => { e.preventDefault(); submitted++; });
  const d = done();
  await spotlight(step({ n: 2, walk: 'reply' }));
  fx.querySelector('textarea').click();
  await sleep(30);
  eq(d.got, [], 'clicking into the box');
  fx.querySelector('button').click();
  await sleep(30);
  d.stop();
  eq(d.got.map(m => m.n), [2]);
  eq(submitted, 1);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

test('spotlight: a text box is also done when another walk control in its form is pressed, and says which', async () => {
  // diazo's reply box: "This is the direction" sends the words typed and
  // settles the direction in one press, which is no submit.
  const fx = fixture();
  fx.innerHTML = '<form><textarea data-walk="reply"></textarea><button type="button" data-walk="direction">This is the direction</button><button type="button">Explain this more</button><button type="submit">Send</button></form>';
  fx.querySelector('form').addEventListener('submit', e => e.preventDefault());
  let pressed = 0;
  fx.querySelector('[data-walk=direction]').addEventListener('click', () => pressed++);
  const d = done();
  await spotlight(step({ n: 1, walk: 'reply' }));
  fx.querySelectorAll('button')[1].click();
  await sleep(30);
  eq(d.got, [], 'a button with no walk hook');
  fx.querySelector('[data-walk=direction]').click();
  await sleep(30);
  d.stop();
  eq(d.got.map(m => [m.n, m.walk, m.also]), [[1, 'reply', 'direction']]);
  eq(pressed, 1, "the tool's own handler still runs");
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

test('spotlight: while the control is not on the page the note waits off the text, and it is ringed the moment it appears', async () => {
  const fx = fixture();
  // A page of text in a column down the middle, the way a plan or a document reads.
  fx.innerHTML = `<div style="position:fixed;left:${innerWidth / 2 - 70}px;top:0;width:140px">${'<p style="margin:0 0 8px">A line of the page the learner reads while the agent works.</p>'.repeat(40)}</div>`;
  await spotlight(step({ walk: 'approve-spec', title: 'Press Approve on the spec.' }));
  await sleep(300);
  const card = document.querySelector('.kit-spot-card');
  assert(card && !card.hidden, 'the note shows');
  assert(card.classList.contains('kit-spot-lost'), 'waiting');
  assert(document.querySelector('.kit-spot-ring').hidden, 'no ring yet');
  eq(card.querySelector('.kit-spot-title').textContent, 'Press Approve on the spec.');
  eq(card.querySelector('.kit-spot-wait').textContent, 'Your agent is getting this ready…');
  eq(overText(card), [], 'the waiting note covers none of the text');
  assert(inView(card), 'in the window');
  fx.innerHTML = '<button data-walk="approve-spec" style="margin:40px">Approve</button>';
  await sleep(30);
  const r = fx.querySelector('button').getBoundingClientRect();
  const ring = document.querySelector('.kit-spot-ring');
  assert(!ring.hidden, 'ringed once it showed');
  assert(near(r.x, ring.getBoundingClientRect().x), 'on the control');
  assert(!card.classList.contains('kit-spot-lost'), 'beside it now');
  assert(card.querySelector('.kit-spot-wait').hidden, 'no waiting line');
  clearSpotlight();
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

// overText lists the text on the page the card lies over; inView says it is
// all in the window.
const hit = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
function overText(card) {
  const c = card.getBoundingClientRect();
  return [...document.querySelectorAll('#fx p, #fx [contenteditable]')].filter(e => hit(c, e.getBoundingClientRect())).map(e => e.tagName);
}
const inView = card => { const c = card.getBoundingClientRect(); return c.left >= 0 && c.top >= 0 && c.right <= innerWidth && c.bottom <= innerHeight; };

test('spotlight: the note sits beside the control on the side away from the text, never over the text column', async () => {
  const fx = fixture();
  // The reply's Send under a take: a column of text on the left, the button at its foot.
  fx.innerHTML = `<div style="position:fixed;left:16px;top:0;width:${Math.round(innerWidth * 0.5)}px">${'<p style="margin:0 0 6px">The take reads like this, line after line, down the column.</p>'.repeat(30)}</div>`
    + '<button data-walk="reply" style="position:fixed;left:40px;top:160px">Send</button>';
  await spotlight(step());
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  eq(overText(card), [], 'the note covers none of the take');
  assert(inView(card), 'in the window');
  assert(!hit(card.getBoundingClientRect(), fx.querySelector('button').getBoundingClientRect()), 'nor the control');
  clearSpotlight();
});

test('spotlight: a control over a document (galley: select a passage, then Add instruction) puts the note in the margin', async () => {
  const fx = fixture();
  const side = Math.max(300, (innerWidth - 220) / 2);
  fx.innerHTML = `<div contenteditable="true" style="position:fixed;left:${side}px;top:0;width:${innerWidth - 2 * side}px;height:${innerHeight}px">${'<p style="margin:0 0 6px">A sentence of the README to select.</p>'.repeat(20)}</div>`
    + `<button data-walk="add-instruction" style="position:fixed;left:${side + 20}px;top:140px">Add instruction</button>`;
  await spotlight(step({ n: 7, tool: 'galley', walk: 'add-instruction' }));
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  const c = card.getBoundingClientRect();
  eq(overText(card), [], 'the note covers none of the document');
  assert(c.right <= side || c.left >= innerWidth - side, `in a margin: ${JSON.stringify([c.left, c.right, side])}`);
  assert(inView(card), 'in the window');
  clearSpotlight();
});

test('spotlight: text in plain divs and spans counts as text too', async () => {
  const fx = fixture();
  // diazo's Approve: a box above, the button, and a line of help beside it, none of them paragraphs.
  fx.innerHTML = `<div style="position:fixed;left:16px;top:120px;width:${innerWidth - 32}px">`
    + '<div style="height:60px;border:1px solid #888">Anything to add</div>'
    + '<div style="display:flex;gap:8px;margin-top:8px"><button data-walk="approve-spec">Approve spec</button>'
    + '<span>Then the agent commits it and writes the plan, or answers it: Reword, or Reopen a decision.</span></div></div>';
  await spotlight(step({ n: 5, walk: 'approve-spec' }));
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  eq(textUnder(card), [], 'the note covers no words');
  clearSpotlight();
});

test('spotlight: with no clear spot in view, the control is scrolled to the middle once so the note has room', async () => {
  const fx = fixture();
  const lines = '<div style="margin:0 0 6px">A line of the spec that runs the whole width of the page, with more words.</div>'.repeat(60);
  fx.innerHTML = `<div id="scroller" style="position:fixed;inset:0;overflow:auto"><div style="width:100%">${lines}<button data-walk="approve-spec">Approve spec</button><div style="height:${innerHeight}px"></div></div></div>`;
  await spotlight(step({ n: 5, walk: 'approve-spec' }));
  await sleep(400);
  const card = document.querySelector('.kit-spot-card');
  const b = fx.querySelector('button').getBoundingClientRect();
  assert(b.top >= 0 && b.bottom <= innerHeight, 'the control is in view');
  eq(textUnder(card), [], 'the note covers no words');
  clearSpotlight();
});

// The real walk's diazo spec step: a header of short labels, then the spec's
// card filling the page, its optional box, Approve and a help line at its foot.
// Every place the note can go covers some words: the header's big labels, or
// the tips of the spec's lines (fewer, by area); it must take the labels, never the spec the learner is asked to read before approving.
test('spotlight: with words everywhere, the note covers what is around the page before the words around the control', async () => {
  const fx = fixture();
  const W = innerWidth, H = innerHeight;
  const HEAD = 200; // taller than the note: the band at the top covers none of the spec
  const label = s => `<span style="display:inline-block;margin:0 6px;font-size:26px;line-height:28px">${s}</span>`;
  // Each line of the spec runs to x=496, just past where a note at the right edge starts.
  const line = '<p style="margin:0 0 10px;width:480px;white-space:nowrap;text-align:justify;text-align-last:justify">The README is ten lines and says what the tool is.</p>';
  fx.innerHTML = `<div id="head" style="position:fixed;left:0;top:0;width:${W}px;height:${HEAD}px;overflow:hidden">${(label('Plan') + label('Record') + label('live') + label('Guide') + label('theme') + label('Share')).repeat(10)}</div>`
    + `<section id="spec" style="position:fixed;left:16px;top:${HEAD}px;width:${W - 32}px">`
    + line.repeat(Math.max(1, Math.floor((H - HEAD - 110) / 30)))
    + '<textarea placeholder="Anything to add for the agent (optional)" style="display:block;width:40%;height:50px"></textarea>'
    + '<div style="display:flex;gap:8px;margin-top:8px"><button data-walk="approve-spec">Approve spec</button>'
    + '<span>Then the agent writes the plan.</span></div></section>';
  const note = 'The spec says in plain words what will change. Nothing is planned until you agree with it, so this is where you catch a misunderstanding before any work starts.';
  await spotlight(step({ n: 4, of: 5, walk: 'approve-spec', title: 'Press Approve on the spec.', note }));
  await sleep(400);
  const card = document.querySelector('.kit-spot-card');
  eq(textUnder(card, 'spec'), [], 'the note covers none of the spec, its box or its help line: ' + JSON.stringify([card.getBoundingClientRect(), innerWidth, innerHeight]));
  assert(inView(card), 'in the window');
  assert(!hit(card.getBoundingClientRect(), fx.querySelector('button').getBoundingClientRect()), 'nor the control');
  clearSpotlight();
});

// The same, with the spec in a scroller scrolled to its foot (as diazo's is
// when Approve is lit): words it clips out of sight under the header are not
// on the page, so the note still finds the place that covers none of it.
test('spotlight: words a scroller clips out of sight do not count as text under the note', async () => {
  const fx = fixture();
  const W = innerWidth, H = innerHeight;
  const HEAD = 200;
  const label = s => `<span style="display:inline-block;margin:0 6px;font-size:26px;line-height:28px">${s}</span>`;
  const line = '<p style="margin:0 0 10px;width:480px;white-space:nowrap;text-align:justify;text-align-last:justify">The README is ten lines and says what the tool is.</p>';
  fx.innerHTML = `<div style="position:fixed;left:0;top:0;width:${W}px;height:${HEAD}px;overflow:hidden">${(label('Plan') + label('Record') + label('live') + label('Guide') + label('theme') + label('Share')).repeat(10)}</div>`
    + `<div id="scroller" style="position:fixed;left:16px;top:${HEAD}px;width:${W - 32}px;height:${H - HEAD}px;overflow:auto"><section id="spec">`
    + line.repeat(40)
    + '<textarea style="display:block;width:40%;height:50px"></textarea>'
    + '<div style="display:flex;gap:8px;margin-top:8px"><button data-walk="approve-spec">Approve spec</button><span>Then the agent writes the plan.</span></div></section></div>';
  const sc = fx.querySelector('#scroller');
  sc.scrollTop = sc.scrollHeight;
  const note = 'The spec says in plain words what will change. Nothing is planned until you agree with it, so this is where you catch a misunderstanding before any work starts.';
  await spotlight(step({ n: 4, of: 5, walk: 'approve-spec', title: 'Press Approve on the spec.', note }));
  await sleep(400);
  const card = document.querySelector('.kit-spot-card');
  const c = card.getBoundingClientRect();
  const visible = textUnder(card, 'spec').length && c.bottom > HEAD;
  assert(!visible, `the note covers none of the spec in sight: ${JSON.stringify([c.top, c.bottom, textUnder(card, 'spec')])}`);
  clearSpotlight();
});

// textUnder lists the words on the page the card lies over (every text node,
// or those under the element with id within), and any field under it there.
function textUnder(card, within = 'fx') {
  const c = card.getBoundingClientRect();
  const root = document.getElementById(within);
  const out = [...root.querySelectorAll('textarea')].filter(e => hit(c, e.getBoundingClientRect())).map(() => 'textarea');
  const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const r = document.createRange();
  for (let n = w.nextNode(); n; n = w.nextNode()) {
    if (!n.textContent.trim()) continue;
    r.selectNodeContents(n);
    for (const b of r.getClientRects()) if (hit(c, b)) { out.push(n.textContent.trim().slice(0, 30)); break; }
  }
  return out;
}

test('spotlight: the lit control carries data-walk-lit while its step shows and through the click that ends it, so the tool can make that press do the whole step', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="choose">Choose A</button>';
  const btn = fx.querySelector('button');
  let litAtClick = null;
  btn.addEventListener('click', () => { litAtClick = btn.hasAttribute('data-walk-lit'); });
  await spotlight(step({ n: 4, walk: 'choose' }));
  await sleep(30);
  assert(btn.hasAttribute('data-walk-lit'), 'lit while shown');
  btn.click();
  eq(litAtClick, true, "the tool's own click handler still sees it lit");
  await sleep(30);
  assert(!btn.hasAttribute('data-walk-lit'), 'gone after');
  await spotlight(step({ n: 4, walk: 'choose' }));
  await sleep(30);
  clearSpotlight();
  await sleep(30);
  assert(!btn.hasAttribute('data-walk-lit'), 'gone when cleared');
});

test('spotlight: ok on the note clears it and posts kit:spotlight-done; a click on the lit area does not', async () => {
  const fx = fixture();
  fx.innerHTML = '<div data-walk="split" style="width:200px;height:80px"></div>';
  const d = done();
  await spotlight(step({ n: 1, tool: 'cast', walk: 'split', ok: true }));
  fx.querySelector('div').click();
  await sleep(30);
  eq(d.got, [], 'the area itself');
  document.querySelector('.kit-spot-ok').click();
  await sleep(30);
  d.stop();
  eq(d.got, [{ type: 'kit:spotlight-done', n: 1, tool: 'cast', walk: 'split' }]);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

test('spotlight: a newer step replaces the one shown', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="a">a</button><button data-walk="b">b</button>';
  void spotlight(step({ walk: 'a', title: 'A' }));
  await spotlight(step({ walk: 'b', title: 'B' }));
  eq(document.querySelectorAll('.kit-spot-card').length, 1);
  eq(document.querySelector('.kit-spot-title').textContent, 'B');
  clearSpotlight();
});

// heldFetch answers the spotlight GET only when release is called, so a test
// can do something while the resume waits for it.
function heldFetch(body) {
  const real = window.fetch;
  let release;
  const held = new Promise(r => { release = r; });
  window.fetch = async () => { await held; return new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } }); };
  return { release: () => release(), restore: () => { window.fetch = real; } };
}

test('spotlight: a resume whose answer comes after a clear draws nothing', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="reply">Reply</button>';
  const f = heldFetch(step());
  try {
    const resumed = resumeSpotlight('/api/kit/spotlight');
    clearSpotlight();
    f.release();
    await resumed;
    const ring = document.querySelector('.kit-spot-ring');
    assert(!ring || ring.hidden, 'no ring for the step cleared while the resume waited');
    assert(!document.querySelector('.kit-spot-card'), 'no note either');
  } finally {
    f.restore();
    clearSpotlight();
  }
});

test('spotlight: a resume with nothing in between draws the step the serve holds', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="reply">Reply</button>';
  const f = heldFetch(step());
  try {
    const resumed = resumeSpotlight('/api/kit/spotlight');
    f.release();
    await resumed;
    const ring = document.querySelector('.kit-spot-ring');
    assert(ring && !ring.hidden, 'the resumed step is ringed');
    eq(document.querySelector('.kit-spot-title').textContent, 'Press Send.');
  } finally {
    f.restore();
    clearSpotlight();
  }
});

test('live: a spotlight event draws on any kit page, and an empty one clears, without reaching onEvent', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="revise">Revise</button>';
  const fes = fakeEventSource();
  const seen = [];
  const l = live({ events: '/e', poll: '/p', EventSource: fes.FakeES, fetch: async () => new Response('{}'), onEvent: e => seen.push(e.type), spotlight: false });
  const es = fes.last();
  es.emitOpen();
  es.emitMessage('c1', { type: 'spotlight', data: step({ walk: 'revise', title: 'Press Revise.' }) });
  await sleep(50);
  eq(document.querySelector('.kit-spot-title').textContent, 'Press Revise.');
  es.emitMessage('c2', { type: 'spotlight', data: {} });
  await sleep(20);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
  eq(seen, []);
  l.stop();
});

test('spotlight: while the control is missing the note is the preparing line with no ring, then the title and note with the ring once it appears', async () => {
  const fx = fixture();
  fx.innerHTML = '';
  await spotlight(step({ n: 2, of: 6, tool: 'cast', walk: 'cast-tab', prepare: "Your agent is opening cast's own page as a tab on the right. When it's there, you'll press its tab.", title: 'Press the cast tab.', note: 'The right side holds the pages.' }));
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  const shown = sel => { const e = card.querySelector(sel); return !!e && !e.hidden; };
  assert(card && !card.hidden, 'the note shows');
  assert(document.querySelector('.kit-spot-ring').hidden, 'no ring while preparing');
  eq(card.querySelector('.kit-spot-wait').textContent, "Your agent is opening cast's own page as a tab on the right. When it's there, you'll press its tab.");
  assert(shown('.kit-spot-wait') && !shown('.kit-spot-title') && !shown('.kit-spot-note'), 'only the preparing line');
  eq(card.querySelector('.kit-spot-count').textContent, '2 of 6');
  fx.innerHTML = '<button data-walk="cast-tab" style="margin:40px">cast</button>';
  await sleep(30);
  assert(!document.querySelector('.kit-spot-ring').hidden, 'ringed once it showed');
  assert(!shown('.kit-spot-wait') && shown('.kit-spot-title') && shown('.kit-spot-note'), 'the doing note now');
  eq(card.querySelector('.kit-spot-title').textContent, 'Press the cast tab.');
  fx.innerHTML = '';
  await sleep(300);
  assert(shown('.kit-spot-wait') && document.querySelector('.kit-spot-ring').hidden, 'back to preparing when it goes');
  clearSpotlight();
});

test('spotlight: with ready, the doing note shows with no ring once the ready element is there, and the ring lands when the control appears (galley: the README, then Add instruction after a selection)', async () => {
  const fx = fixture();
  fx.innerHTML = '';
  await spotlight(step({ n: 1, of: 3, tool: 'galley', walk: 'add-instruction', ready: 'select-passage', prepare: 'Your agent is writing the README.', title: 'Select a sentence in the README, then press Add instruction.', note: 'This is galley.' }));
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  const ring = document.querySelector('.kit-spot-ring');
  const shown = sel => { const e = card.querySelector(sel); return !!e && !e.hidden; };
  assert(shown('.kit-spot-wait') && !shown('.kit-spot-title') && ring.hidden, 'preparing while neither is there');
  // Lines that don't wrap, so the README is as tall on CI's fonts as here and a corner stays free of it.
  fx.innerHTML = '<div data-walk="select-passage" style="position:fixed;left:200px;top:40px;width:300px">' + '<p style="margin:0;line-height:20px;white-space:nowrap;overflow:hidden">A line of the README the learner selects.</p>'.repeat(6) + '</div>';
  await sleep(30);
  assert(!shown('.kit-spot-wait') && shown('.kit-spot-title') && shown('.kit-spot-note'), 'the doing note once the ready element is there');
  assert(ring.hidden, 'no ring: the control is not there yet');
  assert(card.classList.contains('kit-spot-lost'), 'placed as the waiting note is');
  eq(overText(card), [], 'off the README');
  fx.insertAdjacentHTML('beforeend', '<button data-walk="add-instruction" style="position:fixed;left:520px;top:40px">Add instruction</button>');
  await sleep(30);
  const r = fx.querySelector('button').getBoundingClientRect();
  assert(!ring.hidden && near(r.x, ring.getBoundingClientRect().x), 'ringed once the control appears');
  assert(!card.classList.contains('kit-spot-lost'), 'beside it now');
  const got = [];
  const on = e => got.push(e.data);
  addEventListener('message', on);
  fx.querySelector('button').click();
  await sleep(30);
  removeEventListener('message', on);
  eq(got.filter(m => m && m.type === 'kit:spotlight-done').map(m => m.walk), ['add-instruction'], 'the click on the control ends the step');
  clearSpotlight();
});

// framed is a page of its own in a frame, w by h, holding body, with the kit
// as win.kit: a tool's page beside the terminal in cast's split page.
async function framed(w, h, body = '') {
  const f = document.createElement('iframe');
  f.style.cssText = `width:${w}px;height:${h}px;border:0;display:block`;
  f.srcdoc = '<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="/_kit/kit.css"><style>html, body { height: 100%; margin: 0 }</style>'
    + `<body>${body}<script type="module">import * as kit from '/_kit/kit.js'; window.kit = kit;</` + 'script>';
  fixture().append(f);
  for (let i = 0; i < 100 && !f.contentWindow.kit; i++) await sleep(20);
  assert(f.contentWindow.kit, 'the framed page has the kit');
  return f.contentWindow;
}
// HALF is what a page gets in a 1280 by 800 window with the split at half,
// under cast's bar, the walk's bar and the tabs.
const HALF = [637, 678];
const whole = (win, card, what) => {
  const c = card.getBoundingClientRect();
  assert(c.left >= 0 && c.top >= 0 && c.right <= win.innerWidth && c.bottom <= win.innerHeight, `${what}: whole in the window: ${JSON.stringify(c)}`);
  assert(card.scrollHeight <= card.clientHeight && card.scrollWidth <= card.clientWidth, `${what}: no scrollbar inside`);
};
const words = n => 'What you change goes in a layer of your own, and an update keeps it. '.repeat(9).slice(0, n);

// guide/walk_test.go holds every walk's text to these lengths.
test('spotlight: a note, an after note, a foot note and an end card as long as the walks allow are whole beside the terminal at 1280 by 800, with no scrollbar', async () => {
  const win = await framed(...HALF, '<button data-walk="reply" style="position:fixed;left:40px;top:160px">Send</button>');
  const card = () => win.document.querySelector('.kit-spot-card');
  for (const o of [{}, { ok: true }, { foot: true }]) {
    await win.kit.spotlight(step({ title: 'Press Send.', note: words(180), ...o }));
    whole(win, card(), JSON.stringify(o));
    await win.kit.spotlight(step({ walk: 'not-there', prepare: words(180), ...o }));
    whole(win, card(), `preparing ${JSON.stringify(o)}`);
  }
  await win.kit.spotlight(step({ note: '', after: { title: 'There.', note: words(180) } }));
  win.document.querySelector('[data-walk]').click();
  eq(card().querySelector('.kit-spot-title').textContent, 'There.');
  whole(win, card(), 'after');
  await win.kit.spotlight({ end: { tool: 'kempt', learned: [words(90), words(90)], next: words(180), next_tool: '' } });
  whole(win, card(), 'end card');
});

test('spotlight: with an after note the press reaches the tool, the note changes to it beside what opened, stays through a redraw, and only OK ends the step', async () => {
  const fx = fixture();
  const share = '<div style="position:fixed;left:40px;top:60px"><button data-walk="share">Share</button><div role="menu" id="menu" hidden style="position:absolute;top:30px;left:0;width:200px;height:120px">Download</div></div>';
  fx.innerHTML = share;
  let pressed = 0;
  const wire = () => fx.querySelector('button').addEventListener('click', () => { pressed++; fx.querySelector('#menu').hidden = false; });
  wire();
  const d = done();
  await spotlight(step({ n: 4, tool: 'galley', walk: 'share', title: 'Press Share.', note: '', after: { title: 'Pass it on.', note: 'Save it.' } }));
  assert(!document.querySelector('.kit-spot-ok'), 'no OK before the press');
  fx.querySelector('button').click();
  await sleep(300);
  eq(pressed, 1, 'the tool got the press');
  eq(d.got, [], 'the press alone does not end the step');
  const at = () => {
    const card = document.querySelector('.kit-spot-card');
    assert(card && !card.hidden && card.matches(':popover-open'), 'the note stays');
    eq([...card.querySelectorAll('.kit-spot-title, .kit-spot-note')].map(e => e.textContent), ['Pass it on.', 'Save it.']);
    assert(!hit(card.getBoundingClientRect(), fx.querySelector('#menu').getBoundingClientRect()), 'not over the menu');
    assert(document.querySelector('.kit-spot-ring').hidden, 'no ring any more');
  };
  at();
  // The page draws itself again, and takes what it doesn't know with it.
  fx.innerHTML = share;
  fx.querySelector('#menu').hidden = false;
  document.querySelector('.kit-spot-card').remove();
  await sleep(300);
  at();
  fx.querySelector('button').click();
  await sleep(30);
  eq(d.got, [], 'nor a second press');
  document.querySelector('.kit-spot-ok').click();
  await sleep(30);
  d.stop();
  eq(d.got, [{ type: 'kit:spotlight-done', n: 4, tool: 'galley', walk: 'share' }]);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

test('spotlight: a foot step is a strip the page ends above, leaves the scroll alone, and its button goes to a control out of view', async () => {
  const line = '<p style="margin:0 0 8px">A line of the spec to read.</p>';
  const win = await framed(...HALF, `<div class="kit-app"><header class="kit-bar" hidden></header><main class="kit-read kit-col kit-mid">${line.repeat(60)}<button data-walk="approve-spec">Approve</button></main></div>`);
  const doc = win.document;
  const col = doc.querySelector('main'), btn = doc.querySelector('[data-walk]');
  const tall = col.getBoundingClientRect().bottom;
  await win.kit.spotlight(step({ n: 4, of: 5, walk: 'approve-spec', title: 'Read the spec, then press Approve.', foot: true }));
  await sleep(300);
  const card = doc.querySelector('.kit-spot-card'), ring = doc.querySelector('.kit-spot-ring');
  eq(col.scrollTop, 0, 'opens where the page was');
  const c = card.getBoundingClientRect();
  assert(c.bottom > win.innerHeight - 20 && c.width > win.innerWidth - 40, `at the foot, all across: ${JSON.stringify(c)}`);
  assert(col.getBoundingClientRect().bottom <= c.top, 'the column ends above it');
  assert(ring.hidden, 'no ring on what is out of view');
  const jump = card.querySelector('.kit-spot-jump');
  assert(jump && !jump.hidden, 'the button is there');
  eq(jump.textContent, 'Approve ↓');
  jump.click();
  await sleep(300);
  const b = btn.getBoundingClientRect();
  assert(b.top >= 0 && b.bottom <= c.top, `the control is in view, above the strip: ${JSON.stringify(b)}`);
  assert(jump.hidden && !ring.hidden, 'ringed, and the button goes');
  win.kit.clearSpotlight();
  eq(col.getBoundingClientRect().bottom, tall, 'the page has its height back');
});

test('spotlight: the foot strip has the count and its button at the right of the words, and is about 100px high', async () => {
  const win = await framed(...HALF, '<div style="height:2000px"></div><button data-walk="approve-spec">Approve</button>');
  await win.kit.spotlight(step({ n: 4, of: 5, walk: 'approve-spec', title: 'Read the spec, then press Approve.', note: 'It says what will change. If something is wrong, write it down and press Needs changes.', foot: true }));
  const card = win.document.querySelector('.kit-spot-card');
  const [count, title, note, jump] = ['count', 'title', 'note', 'jump'].map(c => card.querySelector(`.kit-spot-${c}`).getBoundingClientRect());
  assert(count.left >= title.right && count.top < title.bottom, 'the count is on the title\'s row, at its right');
  assert(jump.left >= note.right && jump.top < note.bottom, 'the button is on the text\'s row, at its right');
  assert(card.offsetHeight <= 100, `about as high as drawn: ${card.offsetHeight}`);
});

test('spotlight: the after note sits next to the menu the press opened, though a corner is freer', async () => {
  const fx = fixture();
  // galley's document: words all down the page, Share at its foot on the right, its menu above it.
  fx.innerHTML = `<div style="position:fixed;left:200px;top:60px;width:${innerWidth - 200}px">${'<p style="margin:0">A line of the README, approved and ready to be passed on.</p>'.repeat(16)}</div>`
    + `<button data-walk="share" style="position:fixed;left:${innerWidth - 100}px;top:440px">Share</button><div id="menu" role="menu" hidden style="position:fixed;left:${innerWidth - 200}px;top:290px;width:180px;height:140px">Download</div>`;
  const menu = fx.querySelector('#menu');
  fx.querySelector('button').addEventListener('click', () => { menu.hidden = false; });
  await spotlight(step({ walk: 'share', note: '', after: { title: 'Pass it on.', note: 'Save it, or copy it to send to somebody.' } }));
  fx.querySelector('button').click();
  await sleep(300);
  const c = document.querySelector('.kit-spot-card').getBoundingClientRect(), m = menu.getBoundingClientRect();
  assert(!hit(c, m), 'not over the menu');
  assert(m.left - c.right > 0 && m.left - c.right <= 16 && c.top < m.bottom && m.top < c.bottom, `right beside it: ${JSON.stringify([c, m])}`);
  clearSpotlight();
});

test('spotlight: the same step sent again after the press keeps its after note; another step replaces it', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="share">Share</button>';
  const s = step({ n: 4, tool: 'galley', walk: 'share', title: 'Press Share.', note: '', after: { title: 'Pass it on.', note: 'Save it.' } });
  const title = () => document.querySelector('.kit-spot-title').textContent;
  const d = done();
  await spotlight({ ...s, forward: 'tab1' });
  fx.querySelector('button').click();
  await spotlight({ ...s, forward: 'tab2' });
  eq(title(), 'Pass it on.');
  eq(document.querySelectorAll('.kit-spot-card').length, 1);
  await spotlight(step({ n: 3, tool: 'galley', walk: 'approve', title: 'Press Approve.' }));
  eq(title(), 'Press Approve.');
  await spotlight(s);
  eq(title(), 'Press Share.', 'back to it from another step, it starts over');
  fx.querySelector('button').click();
  await spotlight(s);
  document.querySelector('.kit-spot-ok').click();
  await sleep(30);
  d.stop();
  eq(d.got.map(m => m.walk), ['share'], 'OK ends it, once');
});

test('spotlight: while a step waits, wait_ring rings that control and a press on it does not end the step', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="add-words" style="margin:60px">Add instruction</button>';
  const d = done();
  await spotlight(step({ n: 2, of: 4, tool: 'galley', walk: 'revise', wait_ring: 'add-words', prepare: "Write what you'd change, then press Add instruction.", title: 'Press Revise.' }));
  const card = document.querySelector('.kit-spot-card'), ring = document.querySelector('.kit-spot-ring');
  const on = b => near(b.getBoundingClientRect().x, ring.getBoundingClientRect().x) && !ring.hidden;
  assert(on(fx.querySelector('button')), 'the box\'s button is ringed');
  assert(card.querySelector('.kit-spot-title').hidden && !card.querySelector('.kit-spot-wait').hidden, 'with the waiting words');
  fx.querySelector('button').click();
  await sleep(30);
  eq(d.got, []);
  fx.innerHTML = '<button data-walk="revise" style="margin:20px 200px">Revise</button>';
  await sleep(30);
  assert(on(fx.querySelector('button')) && !card.querySelector('.kit-spot-title').hidden, 'then the step\'s own control');
  fx.querySelector('button').click();
  await sleep(30);
  d.stop();
  eq(d.got.map(m => m.walk), ['revise']);
});

test('spotlight: nothing scrolls between mouse down and mouse up, or while words are selected', async () => {
  const fx = fixture();
  fx.innerHTML = `<div id="doc" style="position:fixed;inset:0;overflow:auto">${'<p>A sentence of the README.</p>'.repeat(80)}</div>`;
  const doc = fx.querySelector('#doc');
  await spotlight(step({ walk: 'add-instruction' }));
  const press = type => doc.dispatchEvent(new PointerEvent(type, { bubbles: true }));
  press('pointerdown');
  doc.insertAdjacentHTML('beforeend', '<button data-walk="add-instruction">Add instruction</button>');
  await sleep(300);
  eq(doc.scrollTop, 0, 'the button is down');
  getSelection().selectAllChildren(doc.querySelector('p'));
  press('pointerup');
  await sleep(300);
  eq(doc.scrollTop, 0, 'a sentence is selected');
  getSelection().removeAllRanges();
  await sleep(300);
  assert(doc.scrollTop > 0, 'the control comes into view after');
  clearSpotlight();
});

test('spotlight: a step sent again while the mouse button is down scrolls nothing until it is up', async () => {
  const fx = fixture();
  fx.innerHTML = `<div id="doc" style="position:fixed;inset:0;overflow:auto">${'<p>A sentence of the README.</p>'.repeat(80)}<button data-walk="add-instruction">Add instruction</button></div>`;
  const doc = fx.querySelector('#doc');
  const press = type => doc.dispatchEvent(new PointerEvent(type, { bubbles: true }));
  press('pointerdown');
  await spotlight(step({ walk: 'add-instruction' }));
  await spotlight(step({ walk: 'add-instruction' }));
  await sleep(300);
  eq(doc.scrollTop, 0, 'the button is down');
  press('pointerup');
  await sleep(300);
  assert(doc.scrollTop > 0, 'the control comes into view after');
  clearSpotlight();
});

const SECTIONS = ['Configured', 'Layers', 'Versions', 'Update', 'Doctor'].map(label => ({ id: label.toLowerCase(), label }));
async function framedBar(w, sections) {
  const win = await framed(w, 400);
  const picked = [];
  const b = win.kit.bar({ brand: { name: 'kempt', href: '/' }, sections, status: 'all quiet', guideUrl: 'data:application/json,{}', onSection: id => { picked.push(id); b.setSection(id); } });
  b.setPrimary({ label: 'Update all', run() {} });
  b.setSection('configured');
  win.document.body.append(b.el);
  await sleep(100);
  const seen = () => [...b.el.querySelectorAll('button, a, .kit-brand, .kit-status')].filter(e => e.getBoundingClientRect().width > 0).map(e => e.textContent);
  return { win, b, picked, seen };
}

test('bar: inside a frame it shows its sections and its main button, each section with its walk hook; one with fewer than two, or none shown, stays hidden', async () => {
  const { b, seen } = await framedBar(HALF[0], SECTIONS);
  assert(!b.el.hidden && b.el.getBoundingClientRect().height > 0, 'the bar shows');
  eq(seen(), [...SECTIONS.map(s => s.label), 'Update all'], 'the sections, the main button and nothing else');
  eq([...b.el.querySelectorAll('.kit-bar-sections button')].map(e => e.dataset.walk), SECTIONS.map(s => `section-${s.id}`));
  b.setSectionsShown(false);
  assert(b.el.hidden, 'its sections put away');
  b.setSectionsShown(true);
  assert(!b.el.hidden, 'and shown again');
  b.setSections(SECTIONS.slice(0, 1), 'configured');
  assert(b.el.hidden, 'one section is no choice');
  assert((await framedBar(HALF[0], [])).b.el.hidden, 'no sections');
});

test('spotlight: framed sections that don\'t fit are a menu, whose button is ringed until it is open, then the section in it', async () => {
  const { win, b, picked, seen } = await framedBar(260, SECTIONS);
  eq(seen(), ['Configured ▾', 'Update all'], 'one button for the sections, and the main button');
  const d = done();
  await win.kit.spotlight(step({ tool: 'kempt', walk: 'section-update', title: 'Press Update.' }));
  const ring = win.document.querySelector('.kit-spot-ring');
  const btn = b.el.querySelector('.kit-bar-section-pick button');
  const on = e => !ring.hidden && near(e.getBoundingClientRect().y, ring.getBoundingClientRect().y);
  assert(on(btn), 'the menu\'s button');
  btn.click();
  await sleep(300);
  const item = b.el.querySelector('[role="menuitem"][data-walk="section-update"]');
  assert(on(item), 'the section in the open menu');
  eq(d.got, [], 'opening the menu does not end the step');
  item.click();
  await sleep(30);
  d.stop();
  eq(picked, ['update']);
  eq(d.got.map(m => m.walk), ['section-update']);
});

// next collects the kit:walk-next messages posted to the parent.
function next() {
  const got = [];
  const on = e => { if (e.data && e.data.type === 'kit:walk-next') got.push(e.data); };
  addEventListener('message', on);
  return { got, stop: () => removeEventListener('message', on) };
}
const endCard = o => ({ end: { tool: 'cast', learned: ['A session is a terminal.', 'It keeps running.'], next: "Plan a small change on diazo's page.", next_tool: 'diazo', ...o } });

test('spotlight: an end card shows centred with what was learned, no ring, and its button posts kit:walk-next with next_tool', async () => {
  const fx = fixture();
  fx.innerHTML = '<p>Some page.</p>';
  const d = next();
  await spotlight(endCard());
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  assert(card && !card.hidden && card.classList.contains('kit-spot-end'), 'the end card shows');
  const ring = document.querySelector('.kit-spot-ring');
  assert(!ring || ring.hidden, 'no ring');
  eq(card.querySelector('.kit-spot-title').textContent, 'You learned');
  eq([...card.querySelectorAll('li')].map(l => l.textContent), ['A session is a terminal.', 'It keeps running.']);
  assert(card.textContent.includes("Plan a small change on diazo's page."), 'what is next');
  const c = card.getBoundingClientRect();
  // Centred in the viewport a fixed box sees, which leaves out scrollbars (innerWidth counts them).
  const vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
  assert(Math.abs((c.left + c.right) / 2 - vw / 2) <= 2 && Math.abs((c.top + c.bottom) / 2 - vh / 2) <= 2, `centred: ${JSON.stringify([c.left, c.right, c.top, c.bottom, vw, vh])}`);
  const btn = card.querySelector('button.kit-btn.fill');
  eq(btn.textContent, 'Go on to diazo');
  btn.click();
  await sleep(30);
  d.stop();
  eq(d.got, [{ type: 'kit:walk-next', tool: 'cast', next_tool: 'diazo' }]);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

test('spotlight: the last end card says Done, which posts kit:walk-next with an empty next_tool', async () => {
  fixture();
  const d = next();
  await spotlight(endCard({ tool: 'galley', next: "That's the walk.", next_tool: '' }));
  const btn = document.querySelector('.kit-spot-card button.kit-btn.fill');
  eq(btn.textContent, 'Done');
  btn.click();
  await sleep(30);
  d.stop();
  eq(d.got, [{ type: 'kit:walk-next', tool: 'galley', next_tool: '' }]);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

// started collects the kit:walk-start messages posted to the parent.
function started() {
  const got = [];
  const on = e => { if (e.data && e.data.type === 'kit:walk-start') got.push(e.data); };
  addEventListener('message', on);
  return { got, stop: () => removeEventListener('message', on) };
}
const introCard = o => ({ intro: { tool: 'diazo', title: 'diazo: plan before you build.', text: 'diazo is where you and your agent agree on a change before anything is built.', ...o } });

test('spotlight: an intro card shows centred with its title and text, no ring, and Start posts kit:walk-start with the tool', async () => {
  const fx = fixture();
  fx.innerHTML = '<p>Some page.</p>';
  const d = started();
  await spotlight(introCard());
  await sleep(30);
  const card = document.querySelector('.kit-spot-card');
  assert(card && !card.hidden && card.classList.contains('kit-spot-intro'), 'the intro card shows');
  eq(card.getAttribute('data-walk-intro'), 'diazo');
  const ring = document.querySelector('.kit-spot-ring');
  assert(!ring || ring.hidden, 'no ring');
  eq(card.querySelector('.kit-spot-count').textContent, 'diazo');
  eq(card.querySelector('.kit-spot-title').textContent, 'diazo: plan before you build.');
  eq(card.querySelector('.kit-spot-note').textContent, 'diazo is where you and your agent agree on a change before anything is built.');
  const c = card.getBoundingClientRect();
  const vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
  assert(Math.abs((c.left + c.right) / 2 - vw / 2) <= 2 && Math.abs((c.top + c.bottom) / 2 - vh / 2) <= 2, `centred: ${JSON.stringify([c.left, c.right, c.top, c.bottom, vw, vh])}`);
  const btns = card.querySelectorAll('button');
  eq(btns.length, 1);
  const btn = card.querySelector('button.kit-btn.fill');
  eq(btn.textContent, 'Start');
  assert(document.activeElement === btn, 'Start has the focus');
  btn.click();
  await sleep(30);
  d.stop();
  eq(d.got, [{ type: 'kit:walk-start', tool: 'diazo' }]);
  assert(!document.querySelector('.kit-spot-card'), 'cleared');
});

test('spotlight: a step after an intro card replaces it', async () => {
  const fx = fixture();
  fx.innerHTML = '<button data-walk="reply" style="margin:60px">Reply</button>';
  await spotlight(introCard());
  await spotlight(step());
  eq(document.querySelectorAll('.kit-spot-card').length, 1);
  assert(!document.querySelector('.kit-spot-intro'), 'the intro card is gone');
  clearSpotlight();
});

test('live: an end-card spotlight event draws the end card', async () => {
  fixture();
  const fes = fakeEventSource();
  const l = live({ events: '/e', poll: '/p', EventSource: fes.FakeES, fetch: async () => new Response('{}'), onEvent: () => {}, spotlight: false });
  const es = fes.last();
  es.emitOpen();
  es.emitMessage('c1', { type: 'spotlight', data: endCard() });
  await sleep(50);
  assert(document.querySelector('.kit-spot-end'), 'drawn');
  clearSpotlight();
  l.stop();
});

// A row with a ⋯ menu whose second item is a walk's control.
function walkRow() {
  const el = rowMenu({ label: 'More', items: [{ label: 'Rename', run() {} }, { label: 'Open in Ghostty', walk: 'open-ghostty', run() {} }, { label: 'Stop', run() {} }] });
  const row = document.createElement('div');
  row.style.cssText = 'display:flex;justify-content:space-between;margin:80px 40px';
  row.append('Session', el);
  fixture().append(row);
  return { el, more: el.querySelector('.kit-row-more'), pop: el.querySelector('.kit-row-pop'), item: el.querySelector('[data-walk="open-ghostty"]') };
}
// over says the ring and the note are drawn above the open menu pop: with the
// ring made pressable for the check, it is what is at the lit item's middle
// and edge; and the note, put over the menu, is what is at its own middle.
function over(pop, item) {
  const ring = document.querySelector('.kit-spot-ring'), card = document.querySelector('.kit-spot-card');
  assert(ring && !ring.hidden && card && !card.hidden, 'the ring and the note are drawn');
  const r = item.getBoundingClientRect(), rr = ring.getBoundingClientRect();
  assert(near(r.x, rr.x) && near(r.y, rr.y), 'the ring is on the item');
  ring.style.pointerEvents = 'auto';
  try {
    assert(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2) === ring, 'the ring is above the menu at the item\'s middle');
    assert(document.elementFromPoint(rr.right - 1, rr.y + rr.height / 2) === ring, 'and at the ring\'s edge');
  } finally { ring.style.pointerEvents = ''; }
  const m = pop.getBoundingClientRect();
  Object.assign(card.style, { left: `${Math.max(0, m.right - card.offsetWidth)}px`, top: `${m.top}px` });
  const c = card.getBoundingClientRect();
  const at = document.elementFromPoint(c.left + c.width / 2, c.top + c.height / 2);
  assert(card.contains(at), `the note is above the menu (${at && at.className})`);
  eq(getComputedStyle(ring).pointerEvents, 'none', 'the ring still lets a press through');
  const mid = document.elementFromPoint(r.x + 4, r.y + r.height / 2);
  assert(mid === item || card.contains(mid), 'a press on the item still lands on it');
}

test('spotlight: the ring and the note are above a row menu that was open first', async () => {
  const { more, pop, item } = walkRow();
  more.click();
  await spotlight(step({ walk: 'open-ghostty' }));
  over(pop, item);
  clearSpotlight();
  more.click();
});

test('spotlight: the ring and the note are above a row menu opened after them', async () => {
  const { more, pop, item } = walkRow();
  await spotlight(step({ walk: 'open-ghostty' }));
  more.click();
  await sleep(350);
  over(pop, item);
  clearSpotlight();
  more.click();
});

test('spotlight: the ring and the note are above a dropdown\'s menu, opened before or after them', async () => {
  const p = pickField({ label: 'Kind', choices: [{ value: 'a', label: 'Feature' }, { value: 'b', label: 'Investigation' }], value: 'a' });
  const box = document.createElement('div');
  box.style.cssText = 'margin:80px 40px;width:220px';
  box.append(p.el);
  fixture().append(box);
  const btn = p.el.querySelector('.kit-pick-btn'), pop = p.el.querySelector('.kit-pick-pop'), opt = pop.querySelectorAll('[role="option"]')[1];
  opt.setAttribute('data-walk', 'pick-kind');
  btn.click();
  await spotlight(step({ walk: 'pick-kind' }));
  over(pop, opt);
  btn.click();
  btn.click();
  await sleep(350);
  over(pop, opt);
  clearSpotlight();
  btn.click();
});

test('spotlight: an intro card keeps the focus on Start when a menu opens under it', async () => {
  const { more, pop } = walkRow();
  await spotlight({ intro: { tool: 'cast', title: 'Sessions', text: 'Where your agents run.' } });
  const start = document.querySelector('.kit-spot-start');
  assert(document.activeElement === start, 'Start has the focus');
  more.click();
  assert(document.activeElement === start, 'and keeps it');
  const card = document.querySelector('.kit-spot-card');
  const m = pop.getBoundingClientRect();
  Object.assign(card.style, { left: `${Math.max(0, m.right - card.offsetWidth)}px`, top: `${m.top}px`, transform: 'none' });
  const c = card.getBoundingClientRect();
  const at = document.elementFromPoint(c.left + c.width / 2, c.top + c.height / 2);
  assert(card.contains(at), `the card is above the menu (${at && at.className}, ${JSON.stringify([c.left, c.top, c.width, c.height, m.left, m.top, card.matches(':popover-open'), pop.hidden])})`);
  clearSpotlight();
  more.click();
});
