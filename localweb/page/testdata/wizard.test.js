import { test, eq, assert, fixture, focusEl } from './harness.js';
import { wizard } from '/_kit/wizard.js';
import { h } from '/_kit/dom.js';

const STEPS = [
  { key: 'name', label: 'Name' },
  { key: 'size', label: 'Size' },
  { key: 'repos', label: 'Repos' },
  { key: 'aws', label: 'Your AWS' },
  { key: 'review', label: 'Create' },
];
const SIZES = [
  { value: 't4g.large', title: 't4g.large', line: '2 vCPU · 8 GiB.' },
  { value: 'c9g.xlarge', title: 'c9g.xlarge', line: '4 vCPU · 8 GiB.', tag: 'recommended' },
];

// make draws a wizard in a kit-app, as a page does: the bar, the band, the centre.
function make(o) {
  const w = wizard({ title: 'New workspace', steps: STEPS, ...o });
  const app = h('div', { class: 'kit-app' }, h('header', { class: 'kit-bar' }), w.band.el, w.el);
  fixture().append(app);
  return w;
}
const card = w => w.el.querySelector('.kit-wiz');
const foot = w => [...card(w).querySelector('.kit-wiz-foot').children].map(x => [x.tagName, x.className, x.textContent]);
const btn = (w, text) => [...card(w).querySelectorAll('.kit-wiz-foot button')].find(b => b.textContent === text);
const stages = w => [...w.band.el.querySelectorAll('.kit-stage')].map(s => [s.dataset.stage, s.className.replace('kit-stage', '').replace('plain', '').trim(), s.getAttribute('aria-current')]);

test('wizard: the band holds the title, "step N of M" and the track, done before, now, to come after', () => {
  const w = make({ at: 'size', question: 'How big a machine?' });
  eq(w.band.el.querySelector('.kit-band-title').textContent, 'New workspace');
  eq(w.band.el.querySelector('.kit-band-line .kit-meta').textContent, 'step 2 of 5');
  eq(stages(w), [['name', 'done', null], ['size', 'now', 'step'], ['repos', '', null], ['aws', '', null], ['review', '', null]]);
  eq(w.band.el.querySelector('.kit-stage.done').textContent, '✓ Name');
  assert(w.band.el.querySelector('.kit-band-under .kit-stages'), 'the track is on the band\'s second line');
});

test('wizard: steps that carry a state draw those states, a step with none to come', () => {
  const steps = [
    { key: 'aws', label: 'Your AWS', state: 'done' },
    { key: 'github', label: 'GitHub' },
    { key: 'claude', label: 'Claude', state: 'now' },
    { key: 'openai', label: 'OpenAI', state: 'done' },
    { key: 'ready', label: 'Ready', state: '' },
  ];
  const w = make({ steps, at: 'ready', question: 'Q' });
  eq(stages(w), [['aws', 'done', null], ['github', '', null], ['claude', 'now', 'step'], ['openai', 'done', null], ['ready', '', null]]);
  eq(card(w).querySelector('.kit-wiz-step').textContent, 'Ready · step 5 of 5', 'at still names the card and the count');
  w.show({ at: 'size', question: 'Q', steps: STEPS });
  eq(stages(w).map(s => s[1]), ['done', 'now', '', '', ''], 'steps with no state go back to done before, now, to come');
});

test('wizard: an at that names no step draws no current stage and no count, the card under its own label', () => {
  const steps = [{ key: 'aws', label: 'Your AWS', state: 'done' }, { key: 'github', label: 'GitHub' }, { key: 'ready', label: 'Ready' }];
  const w = make({ steps, at: 'install', label: 'Install · stopped', question: 'The install stopped', back: { run() {} } });
  eq(stages(w), [['aws', 'done', null], ['github', '', null], ['ready', '', null]]);
  assert(!w.band.el.querySelector('.kit-band-line .kit-meta'), 'no "step N of M" in the band');
  eq([...card(w).children].slice(0, 2).map(x => [x.tagName, x.className, x.textContent]), [
    ['P', 'kit-wiz-step', 'Install · stopped'],
    ['H2', 'kit-wiz-q', 'The install stopped'],
  ]);
  eq(foot(w), [['BUTTON', 'kit-btn', 'Back']]);
  const bare = make({ at: 'install', question: 'Q' });
  eq(stages(bare).map(s => s[1]), ['', '', '', '', ''], 'with no states either, every stage is to come');
  assert(!card(bare).querySelector('.kit-wiz-step'), 'no label, no top line');
  w.show({ at: 'github', question: 'Q', steps: STEPS.slice(0, 2).concat({ key: 'github', label: 'GitHub' }) });
  eq(w.band.el.querySelector('.kit-band-line .kit-meta').textContent, 'step 3 of 3', 'the count is back on a step');
  eq(card(w).querySelector('.kit-wiz-step').textContent, 'GitHub · step 3 of 3');
});

test('wizard: one card in the middle, the step label, the question and the why', () => {
  const w = make({ at: 'size', question: 'How big a machine?', why: 'You pay for it only while it runs.' });
  eq([w.el.tagName, w.el.classList.contains('kit-mid')], ['MAIN', true]);
  eq(w.el.querySelectorAll('.kit-card').length, 1);
  const c = card(w);
  eq(c.className, 'kit-card kit-wiz');
  eq([...c.children].slice(0, 3).map(x => [x.tagName, x.className, x.textContent]), [
    ['P', 'kit-wiz-step', 'Size · step 2 of 5'],
    ['H2', 'kit-wiz-q', 'How big a machine?'],
    ['P', 'kit-wiz-why', 'You pay for it only while it runs.'],
  ]);
  assert(!make({ at: 'name', question: 'Q' }).el.querySelector('.kit-wiz-why'), 'no why, no line');
});

test('wizard: body goes in kit-wiz-body, tiles before it', () => {
  const field = h('input', { class: 'kit-input' });
  const w = make({ at: 'name', question: 'What should it be called?', body: [field], tiles: { tiles: SIZES } });
  const kids = [...card(w).children].map(x => x.className);
  eq(kids, ['kit-wiz-step', 'kit-wiz-q', 'kit-choices', 'kit-wiz-body', 'kit-wiz-foot']);
  assert(card(w).querySelector('.kit-wiz-body').firstElementChild === field, 'the body as given');
  eq(card(w).querySelector('.kit-choices').getAttribute('aria-label'), 'What should it be called?', 'the tiles named by the question');
});

test('wizard: Next only when given, first in the foot, filled, with its label', () => {
  const none = make({ at: 'size', question: 'Q', hint: 'Pick one to go on' });
  assert(!card(none).querySelector('.kit-btn.fill'), 'no Next');
  eq(foot(none), [['SPAN', 'kit-wiz-hint', 'Pick one to go on']]);
  let went = 0;
  const w = make({ at: 'name', question: 'Q', next: { label: 'Save and go on', run: () => went++ } });
  eq(foot(w)[0], ['BUTTON', 'kit-btn fill', 'Save and go on']);
  btn(w, 'Save and go on').click();
  eq(went, 1);
  eq(foot(make({ at: 'name', question: 'Q', next: { run() {} } }))[0][2], 'Next', 'Next by default');
});

test('wizard: Back on a later step, Cancel on the first, none with back false or left out', () => {
  const pressed = [];
  const later = make({ at: 'repos', question: 'Q', back: { run: () => pressed.push('back') } });
  eq(foot(later), [['BUTTON', 'kit-btn', 'Back']]);
  btn(later, 'Back').click();
  const first = make({ at: 'name', question: 'Q', back: { run: () => pressed.push('cancel') } });
  eq(foot(first), [['BUTTON', 'kit-btn', 'Cancel']]);
  btn(first, 'Cancel').click();
  eq(pressed, ['back', 'cancel']);
  eq(foot(make({ at: 'repos', question: 'Q', back: false })), []);
  eq(foot(make({ at: 'repos', question: 'Q' })), []);
  eq(foot(make({ at: 'repos', question: 'Q', back: { label: 'Start again', run() {} } })), [['BUTTON', 'kit-btn', 'Start again']], 'a label of its own');
});

test('wizard: Skip after Back, then the hint; the foot is Next, Back, Skip, hint', () => {
  let skipped = 0;
  const w = make({ at: 'aws', question: 'Q', next: { run() {} }, back: { run() {} }, skip: { run: () => skipped++ }, hint: 'Pick any, or none' });
  eq(foot(w), [['BUTTON', 'kit-btn fill', 'Next'], ['BUTTON', 'kit-btn', 'Back'], ['BUTTON', 'kit-btn', 'Skip'], ['SPAN', 'kit-wiz-hint', 'Pick any, or none']]);
  btn(w, 'Skip').click();
  eq(skipped, 1);
  eq(foot(make({ at: 'aws', question: 'Q', skip: { label: 'Not now', run() {} } })), [['BUTTON', 'kit-btn', 'Not now']]);
});

test('wizard: a single-pick tile press reaches the page\'s handler', () => {
  const picks = [];
  const w = make({ at: 'size', question: 'How big a machine?', tiles: { tiles: SIZES, onPick: v => picks.push(v) } });
  const t = [...card(w).querySelectorAll('.kit-choice')];
  eq(t.map(x => x.getAttribute('role')), ['radio', 'radio']);
  t[1].click();
  eq(picks, ['c9g.xlarge']);
  const m = make({ at: 'aws', question: 'Which?', tiles: { tiles: SIZES, multi: true, chosen: ['t4g.large'] } });
  eq(m.el.querySelector('.kit-choices').getAttribute('role'), 'group');
  eq([...m.el.querySelectorAll('.kit-choice')].map(x => x.getAttribute('aria-checked')), ['true', 'false']);
});

test('wizard: show() replaces the card and moves the track, the band kept', () => {
  const w = make({ at: 'name', question: 'What should it be called?', next: { run() {} } });
  const bandEl = w.band.el, title = bandEl.querySelector('.kit-band-title'), old = card(w);
  w.show({ at: 'size', question: 'How big a machine?', why: 'Pay while it runs.', tiles: { tiles: SIZES } });
  assert(w.band.el === bandEl && bandEl.querySelector('.kit-band-title') === title, 'the same band and title');
  assert(!old.isConnected && card(w) !== old, 'the old card is gone');
  eq(w.el.querySelectorAll('.kit-card').length, 1);
  eq(card(w).querySelector('.kit-wiz-step').textContent, 'Size · step 2 of 5');
  eq(card(w).querySelector('.kit-wiz-q').textContent, 'How big a machine?');
  assert(!card(w).querySelector('.kit-btn.fill'), 'Next was the last step\'s');
  eq(bandEl.querySelector('.kit-band-line .kit-meta').textContent, 'step 2 of 5');
  eq(stages(w).map(s => s[1]), ['done', 'now', '', '', '']);
  eq(title.textContent, 'New workspace');
});

test('wizard: show() from a press in the card puts the focus on the new question', () => {
  const w = make({ at: 'name', question: 'Q1', next: { run: () => w.show({ at: 'size', question: 'Q2' }) } });
  const b = btn(w, 'Next');
  focusEl(b);
  b.click();
  const q = card(w).querySelector('.kit-wiz-q');
  assert(document.activeElement === q, `focus on ${document.activeElement?.className}`);
  eq(q.tabIndex, -1);
});

// A page of the wizard in its own window, w wide, as a page draws it: the
// bar, the band and the centre in a kit-app (kit-narrow at 999 or less, as
// narrowMode makes it).
async function sized(wide) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${wide}px; height:700px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{height:100%;margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  return win.contentDocument;
}

for (const wide of [1280, 390]) {
  test(`wizard at ${wide}: the band stays 104px, the card 24px under it, nothing scrolls sideways`, async () => {
    const doc = await sized(wide);
    const w = wizard({
      title: 'New workspace', steps: STEPS, at: 'size',
      question: 'How big a machine for the workspace you are about to make?', why: 'You pay for it only while it runs; you can change the size later.',
      tiles: { tiles: SIZES }, next: { run() {} }, back: { run() {} }, skip: { run() {} }, hint: 'Pick one to go on',
    });
    const app = h('div', { class: wide <= 999 ? 'kit-app kit-narrow' : 'kit-app' }, h('header', { class: 'kit-bar' }), w.band.el, w.el);
    doc.body.append(app);
    const band = w.band.el.getBoundingClientRect();
    eq(band.height, 104, 'the band');
    eq(card(w).getBoundingClientRect().top - band.bottom, 24, 'the card under the band');
    eq(doc.documentElement.scrollWidth, wide, 'the page');
    eq(app.scrollWidth, app.clientWidth, 'the app');
    assert(w.el.scrollWidth <= w.el.clientWidth, `the centre: ${w.el.scrollWidth} > ${w.el.clientWidth}`);
    w.show({ at: 'aws', question: 'Which of your AWS?', tiles: { tiles: SIZES, multi: true }, next: { run() {} } });
    eq(w.band.el.getBoundingClientRect().height, 104, 'the band after show');
    eq(doc.documentElement.scrollWidth, wide, 'the page after show');
  });
}

const SEVEN = ['subaud.tools', 'GitHub', 'Repos', 'AWS', 'Claude', 'OpenAI', 'Ready'].map((label, i) => ({ key: `s${i}`, label }));

test('wizard at 390: the track shows the step it is on, whole and clear of the fade, on the first draw and after show()', async () => {
  const doc = await sized(390);
  const seen = (w, key, why) => {
    const track = w.band.el.querySelector('.kit-stages'), t = track.getBoundingClientRect();
    const s = track.querySelector(`[data-stage="${key}"]`).getBoundingClientRect();
    assert(track.scrollWidth > track.clientWidth, 'the track is longer than the phone');
    const fade = 36, atStart = track.scrollLeft < 1, atEnd = track.scrollLeft > track.scrollWidth - track.clientWidth - 1;
    assert(s.left >= t.left + (atStart ? 0 : fade) - 0.5 && s.right <= t.right - (atEnd ? 0 : fade) + 0.5, `${why}: ${s.left}-${s.right} in ${t.left}-${t.right}, scrolled ${track.scrollLeft}`);
  };
  const w = wizard({ title: 'Setting up baruku', steps: SEVEN, at: 's6', question: 'Q' });
  doc.body.append(h('div', { class: 'kit-app kit-narrow' }, h('header', { class: 'kit-bar' }), w.band.el, w.el));
  await new Promise(r => setTimeout(r, 0));
  seen(w, 's6', 'drawn on the last step');
  for (const i of [0, 1, 2, 3, 4, 5, 6]) {
    w.show({ at: `s${i}`, question: 'Q' });
    seen(w, `s${i}`, `show ${i}`);
  }
  const given = SEVEN.map((s, i) => ({ ...s, state: i < 5 ? 'done' : i === 5 ? 'now' : '' }));
  w.show({ at: 'install', label: 'Install', question: 'Q', steps: given });
  seen(w, 's5', 'a card that is no step: the stage that is now');
  eq([doc.documentElement.scrollLeft, w.band.el.scrollLeft, w.band.el.scrollTop], [0, 0, 0], 'nothing else scrolled');
});
