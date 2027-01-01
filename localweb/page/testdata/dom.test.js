import { test, eq, assert, fixture, blurEl } from './harness.js';
import { h, bar, band, list, facts, card, button as kitButton, buttons, codeBlock, fold, noteField, messagePill, cardLine, settingLine, textField, confirmBox, emptyCard, keyedRows, pickField, chipPick, tick, tickList, addWorkspaceForm, inlineDetail, detailActions } from '/_kit/dom.js';
import { badge } from '/_kit/marks.js';
import { rowSlots } from '/_kit/frontpage.js';
import { joinedSwitch } from '/_kit/switch.js';
import { createKeys } from '/_kit/keys.js';
import { sheet } from '/_kit/sheet.js';
import { live } from '/_kit/live.js';
import { fakeFetch, fakeTimers, fakeEventSource, flush } from './fakes.js';

const cs = el => getComputedStyle(el);

test('dom: h escapes text and wires attributes', () => {
  let clicked = 0;
  const p = h('p', { class: 'a b', onclick: () => clicked++, dataset: { id: '7' }, hidden: false, title: 't' }, '<b>', null, false, h('i', null, 'x'));
  eq(p.innerHTML, '&lt;b&gt;<i>x</i>');
  eq([p.className, p.dataset.id, p.title, p.hasAttribute('hidden')], ['a b', '7', 't', false]);
  p.click();
  eq(clicked, 1);
  eq(h('input', { disabled: true }).disabled, true);
});

test('dom: bar', () => {
  let section = '', pressed = 0;
  const b = bar({
    brand: { name: 'cull' },
    sections: [{ id: 'label', label: 'label', count: '37/150' }, { id: 'eval', label: 'eval' }],
    active: 'label',
    onSection: id => (section = id),
    status: 'synced',
    primary: { label: 'Next unlabeled', run: () => pressed++ },
  });
  fixture().append(b.el);
  const el = b.el;
  assert(el.classList.contains('kit-bar'));
  eq(el.querySelector('.kit-brand').textContent, 'cull');
  const ctl = el.querySelector('.kit-ctl[data-id="label"]');
  eq(ctl.textContent, 'label37/150');
  assert(ctl.classList.contains('on'), 'active section on');
  b.setCount('label', '38/150');
  eq(ctl.querySelector('.kit-n').textContent, '38/150');
  el.querySelector('.kit-ctl[data-id="eval"]').click();
  eq(section, 'eval');
  b.setSection('eval');
  assert(!ctl.classList.contains('on') && el.querySelector('[data-id="eval"]').classList.contains('on'), 'setSection moves on');
  b.setSectionsShown(false);
  assert(ctl.hidden && el.querySelector('[data-id="eval"]').hidden, 'sections hidden');
  assert(!el.querySelector('.kit-brand').hidden, 'only the sections hide');
  b.setSectionsShown(true);
  assert(!ctl.hidden && !el.querySelector('[data-id="eval"]').hidden, 'sections shown');
  eq(el.querySelectorAll('.kit-primary').length, 1);
  el.querySelector('.kit-primary').click();
  eq(pressed, 1);
  b.setPrimary(null);
  assert(el.querySelector('.kit-primary').hidden, 'primary hidden');
  b.setPrimary({ label: 'Activate', run() {} });
  const prim = el.querySelector('.kit-primary');
  eq([prim.hidden, prim.textContent], [false, 'Activate']);
  const pill = el.querySelector('.kit-live');
  assert(pill.hidden, 'pill hidden until a live client reports');
  b.setLive('polling');
  eq([pill.hidden, pill.dataset.state, pill.textContent], [false, 'polling', 'polling']);
  b.setLive('down');
  eq(pill.textContent, 'offline');
  b.setStatus('offline · 2 queued');
  eq(el.querySelector('.kit-status').textContent, 'offline · 2 queued');
  assert(!el.textContent.includes('Light / dark') && !('themeControl' in b), 'the bar has no theme control: it is set in Kempt');
});

test('dom: bar setSections redraws the sections in place', () => {
  let section = '';
  const b = bar({
    brand: { name: 'diazo' },
    sections: [{ id: 'plans', label: 'Plans', count: 3 }, { id: 'later', label: 'Later' }],
    active: 'plans',
    onSection: id => (section = id),
    status: 'synced',
    primary: { label: 'Go', run() {} },
  });
  fixture().append(b.el);
  const el = b.el;
  const brand = el.querySelector('.kit-brand');
  const right = [el.querySelector('.kit-status'), el.querySelector('.kit-sp'), b.moreControl, el.querySelector('.kit-primary')];
  const before = [brand, ...right].map(n => n.getBoundingClientRect().left);
  const look = cs(el.querySelector('.kit-ctl[data-id="plans"]'));
  const lookOf = s => [s.height, s.fontSize, s.paddingLeft, s.borderTopWidth];
  const oldLook = lookOf(look);
  const plans = el.querySelector('[data-id="plans"]');

  b.setSections([{ id: 'plan', label: 'Plan' }, { id: 'record', label: 'Record', count: 2 }], 'record');
  eq(plans.isConnected, false);
  eq(el.querySelectorAll('.kit-ctl[data-id]').length, 2);
  // the shown parts: a bar with no lists and no place draws no ▾
  const ids = [...el.children].filter(n => !n.hidden).map(n => n.dataset.id || n.className);
  eq(ids.slice(0, 4), ['kit-brand', 'kit-bar-sections', 'kit-bar-section-pick', 'kit-status']);
  eq([...el.querySelector('.kit-bar-sections').children].map(n => n.dataset.id), ['plan', 'record'], 'the sections, in the place they had');
  const rec = el.querySelector('.kit-ctl[data-id="record"]');
  eq(rec.textContent, 'Record2');
  assert(rec.classList.contains('on') && rec.getAttribute('aria-current') === 'page', 'active given is on');
  eq(lookOf(cs(rec)), oldLook);
  eq([brand, ...right.slice(2)].map(n => n.getBoundingClientRect().left), [before[0], ...before.slice(3)], 'the brand and the controls right of the spacer stay put');
  el.querySelector('.kit-ctl[data-id="plan"]').click();
  eq(section, 'plan');
  b.setSection('plan');
  assert(el.querySelector('[data-id="plan"]').classList.contains('on') && !rec.classList.contains('on'), 'setSection on the new buttons');
  b.setCount('plan', 5);
  eq(el.querySelector('[data-id="plan"] .kit-n').textContent, '5');
  b.setSectionsShown(false);
  assert(rec.hidden, 'setSectionsShown hides the new buttons');
  b.setSections([{ id: 'plans', label: 'Plans' }, { id: 'later', label: 'Later' }]);
  assert(el.querySelector('[data-id="plans"]').hidden, 'the hidden state carries to redrawn buttons');
  b.setSectionsShown(true);
  b.setSections([{ id: 'plan', label: 'Plan' }, { id: 'record', label: 'Record', count: 2 }]);
  assert(!el.querySelector('.kit-ctl.on[data-id]'), 'no active: none on');
  // Same labels as at first: nothing outside the sections moved.
  b.setSections([{ id: 'plans', label: 'Plans', count: 3 }, { id: 'later', label: 'Later' }], 'plans');
  eq([brand, ...right].map(n => n.getBoundingClientRect().left), before);
  eq(brand.isConnected && right.every(n => n.isConnected), true);
});

test('dom: bar brand links home only with an href', () => {
  const plain = bar({ brand: { name: 'cull' } }).el.querySelector('.kit-brand');
  eq([plain.tagName, plain.hasAttribute('href')], ['SPAN', false]);
  const b = bar({ brand: { name: 'diazo', href: '/?t=x' } });
  fixture().append(b.el);
  const a = b.el.querySelector('.kit-brand');
  eq([a.tagName, a.getAttribute('href'), a.textContent], ['A', '/?t=x', 'diazo']);
  eq(cs(a).textDecorationLine, 'none');
  eq(cs(a).color, cs(b.el).color);
});

function makeList(extra = {}) {
  const opened = [], sels = [];
  const items = ['a', 'b', 'c', 'd', 'e'].map(k => ({ k }));
  const l = list({
    label: 'label',
    views: [{ id: 'unlabeled', label: 'unlabeled', count: 5, on: true }, { id: 'keep', label: 'keep' }],
    row: it => ({ key: `go · ${it.k}_test.go`, title: `Test${it.k}`, meta: '1d', selectable: true }),
    onOpen: (it, i) => opened.push([it.k, i]),
    onSelect: s => sels.push(s.map(x => x.k)),
    foot: h('span', null, 'foot'),
    ...extra,
  });
  l.setItems(items);
  fixture().append(l.el);
  return { l, opened, sels, items };
}

test('dom: list selection and open', () => {
  const { l, opened, sels } = makeList();
  const rows = () => [...l.el.querySelectorAll('.kit-row')];
  eq(rows().length, 5);
  eq(l.current(), 0);
  l.move(1); l.move(1);
  eq(l.current(), 2);
  assert(rows()[2].classList.contains('cur'), 'cursor row marked');
  eq(opened.length, 0, 'moving does not open by default');
  l.open();
  assert(rows()[2].classList.contains('open') && rows()[2].getAttribute('aria-current') === 'true', 'open row');
  eq(opened, [['c', 2]]);
  l.move(10);
  eq(l.current(), 4, 'clamped');
  l.move(-10);
  eq(l.current(), 0, 'clamped low');
  l.toggle(2);
  l.toggleRange(4);
  eq(l.selected().map(x => x.k), ['c', 'd', 'e']);
  assert(rows()[3].classList.contains('sel') && rows()[3].querySelector('.kit-box'), 'selected row and box');
  eq(sels.at(-1), ['c', 'd', 'e']);
  rows()[1].click();
  eq(opened.at(-1), ['b', 1], 'row click opens');
  rows()[0].querySelector('.kit-box').click();
  eq(l.selected().map(x => x.k), ['a', 'c', 'd', 'e'], 'box click toggles, does not open');
  eq(opened.length, 2);
  eq(l.el.querySelector('.kit-kicker').textContent, 'go · a_test.go');
  eq(l.el.querySelector('.kit-title').textContent, 'Testa');
  eq(l.el.querySelector('.kit-foot').textContent, 'foot');
});

test('dom: list keeps open and selection across setItems by key', () => {
  const { l, items } = makeList();
  l.open(3);
  l.toggle(1);
  l.setItems([{ k: 'z' }, ...items]);
  eq(l.el.querySelector('.kit-row.open .kit-title').textContent, 'Testd');
  eq(l.selected().map(x => x.k), ['b']);
});

test('dom: list openOnMove and chips', () => {
  let chip = null;
  const { l, opened } = makeList({ openOnMove: true, onChip: (g, id) => (chip = [g, id]) });
  l.move(1);
  eq(opened, [['b', 1]]);
  const chips = l.el.querySelectorAll('.kit-chip');
  eq(chips.length, 2);
  assert(chips[0].classList.contains('on'));
  chips[1].click();
  eq(chip, ['view', 'keep']);
  l.setChips('view', [{ id: 'keep', label: 'keep', count: 3, on: true }]);
  eq(l.el.querySelector('.kit-chip.on').textContent, 'keep3');
});

test('dom: list drives the keyboard layer', () => {
  const { l, opened } = makeList();
  const keys = createKeys({ list: l });
  try {
    for (const k of ['j', 'j', 'o']) document.body.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
    eq(opened, [['c', 2]]);
  } finally { keys.destroy(); }
});

test('dom: reading column pieces', () => {
  const f = facts([['status', 'new'], ['age', h('b', null, '39d')]]);
  assert(f.classList.contains('kit-facts'));
  eq(f.querySelectorAll('b').length, 2);
  let accepted = 0;
  const c = card({ edge: 'agent', head: 'pi proposes · keep', body: 'Still valid.', actions: [{ label: 'accept', run: () => accepted++, fill: true }, { label: 'reject' }] });
  assert(c.classList.contains('kit-card') && c.classList.contains('edge-agent'));
  eq(c.querySelector('.kit-card-head').textContent, 'pi proposes · keep');
  c.querySelector('.kit-btn.fill').click();
  eq(accepted, 1);
  const bs = buttons([{ label: 'close', danger: true, run() {} }, { label: 'keep', disabled: true, run() {} }]);
  assert(bs.classList.contains('kit-btns') && bs.firstChild.classList.contains('danger') && bs.lastChild.disabled);
});

test('dom: the card header is one line at a fixed height', () => {
  const fx = fixture();
  const crumb = t => h('span', { class: 'kit-card-crumb' }, t);
  const key = () => h('span', { class: 'kit-card-key' }, 'schuettc/tools-workspace/DCSN12');
  const pill = () => h('span', { class: 'kit-pill', dataset: { state: 'with_agent' } }, 'with agent');
  const withPill = card({ edge: 'agent', head: [crumb('plan · task 3'), pill(), key()], body: 'b' });
  const plain = card({ edge: 'signal', head: [crumb('plan · task 3'), key()], body: 'b' });
  const tight = card({ head: [crumb('plan · task 3'), pill(), key()], body: 'b' });
  const long = card({ head: [crumb('plan · ' + 'a very long breadcrumb that cannot fit '.repeat(6)), pill(), key()], body: 'b' });
  const text = card({ head: 'a plain string head '.repeat(8), body: 'b' });
  for (const c of [tight, long, text]) c.style.width = '260px';
  fx.append(withPill, plain, tight, long, text);
  const hd = c => c.querySelector('.kit-card-head');
  const box = (c, sel) => c.querySelector(sel).getBoundingClientRect();
  const cut = el => el.scrollWidth > el.clientWidth;
  eq([withPill, plain, tight, long, text].map(c => hd(c).getBoundingClientRect().height), [18, 18, 18, 18, 18], 'every header is one 18px line');
  const hr = hd(withPill).getBoundingClientRect(), pr = box(withPill, '.kit-pill');
  assert(pr.top >= hr.top && pr.bottom <= hr.bottom, `the pill fits the line (${pr.height}px)`);
  // Crumb and pill fit, the key doesn't: only the key gives way.
  assert(cut(tight.querySelector('.kit-card-key')), 'the key gives way');
  assert(!cut(tight.querySelector('.kit-card-crumb')), 'the crumb stays whole while the key gives way');
  // Nothing fits: the crumb gives way too, and the pill stays inside the header.
  assert(cut(long.querySelector('.kit-card-crumb')), 'the long crumb is cut off');
  assert(box(long, '.kit-pill').right <= hd(long).getBoundingClientRect().right, 'the pill stays in view');
  eq(cs(long.querySelector('.kit-card-crumb')).textOverflow, 'ellipsis', 'the crumb ends in an ellipsis');
  // A string head is its crumb.
  const tc = text.querySelector('.kit-card-head > .kit-card-crumb');
  assert(tc && cut(tc), 'a string head is a crumb, cut off with an ellipsis');
});

test('dom: codeBlock line counts', () => {
  const lines = el => el.querySelector('.kit-gutter').textContent.split('\n').length;
  eq(lines(codeBlock('a\r\nb\n')), 2, 'CRLF and trailing newline');
  eq(lines(codeBlock('a\n\nb')), 3, 'blank line kept');
  eq(lines(codeBlock('')), 1, 'empty source is one empty line');
  const src = Array.from({ length: 600 }, (_, i) => `\tfunc line${i}() { return "${'x'.repeat(20)}" }`).join('\n') + '\n';
  assert(src.length > 21000, `size ${src.length}`);
  const big = codeBlock(src, { start: 10 });
  eq(lines(big), 600);
  eq(big.querySelectorAll('pre').length, 2);
  eq(big.querySelector('.kit-gutter').textContent.split('\n')[0], '10');
  eq(big.querySelector('.kit-src').textContent, src.replace(/\n$/, ''));
  const hl = codeBlock('x := 1', { highlight: s => h('span', { class: 'kw' }, s) });
  assert(hl.querySelector('.kit-src .kw'), 'highlight hook used');
  fixture().append(big);
  const pre = big.querySelector('.kit-src');
  eq(cs(pre).whiteSpace, 'pre');
  eq(cs(big).overflowX, 'auto');
});

test('dom: fold', () => {
  const f = fold('setup', h('p', null, 'body'));
  eq(f.tagName, 'DETAILS');
  assert(f.classList.contains('kit-fold') && !f.open);
  eq(f.querySelector('summary.kit-label').textContent, 'setup');
  f.open = true;
  eq(f.querySelector('p').textContent, 'body');
  assert(fold('x', 'y', { open: true }).open);
});

test('dom: noteField', () => {
  const commits = [];
  const n = noteField({ value: 'old', placeholder: 'note', onCommit: v => commits.push(v) });
  let ran = 0;
  const keys = createKeys();
  keys.register({ keys: '1', label: 'keep', run: () => ran++ });
  try {
    fixture().append(n);
    assert(n.classList.contains('kit-note'));
    n.focus();
    n.value = 'flaky on CI';
    n.dispatchEvent(new KeyboardEvent('keydown', { key: '1', bubbles: true, cancelable: true }));
    eq(ran, 0, 'page key does not fire in the note');
    n.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    eq(commits, ['flaky on CI']);
    blurEl(n);
    eq(commits.length, 1, 'unchanged blur does not recommit');
    n.focus();
    n.value = 'scratch';
    n.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    eq(n.value, 'flaky on CI', 'Esc reverts');
    assert(document.activeElement !== n, 'and blurs');
    n.focus();
    n.value = 'by blur';
    blurEl(n);
    eq(commits, ['flaky on CI', 'by blur']);
  } finally { keys.destroy(); }
});

test('dom: styles apply', () => {
  document.documentElement.dataset.theme = 'light';
  const fx = fixture();
  const b = bar({ brand: { name: 'x' }, sections: [{ id: 's', label: 's' }], primary: { label: 'Go', run() {} } });
  const c = card({ head: 'h', body: 'b' });
  const btn = buttons([{ label: 'b', run() {} }]).firstChild;
  const l = list({ label: 'l', row: i => ({ title: i }) });
  l.setItems(['one']);
  fx.append(b.el, c, btn, l.el);
  eq(cs(b.el.querySelector('.kit-primary')).backgroundColor, 'rgb(164, 81, 42)');
  eq(cs(c).borderRadius, '8px');
  eq(cs(btn).borderRadius, '6px');
  assert(!/Mono|monospace/.test(cs(l.el.querySelector('.kit-title')).fontFamily), 'titles are sans');
  assert(/Mono|monospace/.test(cs(b.el.querySelector('.kit-ctl')).fontFamily), 'controls are mono');
  eq(cs(l.el.querySelector('.kit-title')).fontSize, '14.5px');
  document.documentElement.removeAttribute('data-theme');
});

test('dom: setItems reports a selection it changed', () => {
  const sels = [];
  const l = list({ label: 'l', row: it => ({ id: it.id, key: it.id, title: it.title, selectable: true }), onSelect: s => sels.push(s.map(x => x.id)) });
  l.setItems([{ id: 'a', title: 'A' }, { id: 'b', title: 'B' }, { id: 'c', title: 'C' }]);
  l.toggle(0); l.toggle(1); l.open(2);
  sels.length = 0;
  l.setItems([{ id: 'a', title: 'A retitled' }, { id: 'c', title: 'C' }]);
  eq(l.selected().map(x => x.id), ['a'], 'id keeps a through a title edit; b is not rendered');
  eq(l.selectedIds(), ['a', 'b'], 'b stays selected by id (paging), until deselected');
  eq(sels, [['a']], 'onSelect told about the change');
  eq(l.el.querySelector('.kit-row.open .kit-title').textContent, 'C', 'open row kept by id');
  sels.length = 0;
  l.setItems([{ id: 'a', title: 'A retitled' }, { id: 'c', title: 'C' }]);
  eq(sels, [], 'no call when nothing changed');
});

test('dom: a lost cursor stays near where it was', () => {
  const l = list({ label: 'l', row: it => ({ key: it, title: it }) });
  l.setItems(['a', 'b', 'c', 'd']);
  l.move(2);
  l.setItems(['a', 'b', 'd']);
  eq(l.current(), 2, 'cursor keeps its index when its row vanished');
});

// A 401 means this page's cookie no longer matches the token (it is kept
// across restarts): the pill says signed out in the kit's words, whatever the
// tool's staleText, and offers Sign in again.
test('dom: bar signed-out pill and status tone', () => {
  const b = bar({ brand: { name: 'x' }, staleText: 'restarted · continued in a new tab' });
  fixture().append(b.el);
  const pill = b.el.querySelector('.kit-live');
  for (const text of [undefined, null]) {
    const s = 'stale';
    b.setLive('live');
    b.setLive(s, text);
    eq([pill.dataset.state, pill.querySelector('.kit-live-text')?.textContent], ['stale', 'Signed out:'], `setLive(${s}, ${text})`);
    assert(pill.classList.contains('kit-signedout'), 'signed-out look');
    const btn = pill.querySelector('button.kit-signin');
    assert(btn && btn.textContent === 'Sign in again', `Sign in again after setLive(${s}, ${text})`);
    assert(b.el.contains(btn), 'the button is in the bar');
  }
  b.setLive('down', 'offline · 3 queued');
  eq(pill.textContent, 'offline · 3 queued', 'text override');
  assert(!pill.classList.contains('kit-signedout'), 'signed-out look cleared');
  eq(bar({ brand: { name: 'y' } }).el.querySelector('.kit-live').hidden, true);

  document.documentElement.dataset.theme = 'light';
  b.setStatus('offline · 3 queued', { tone: 'danger' });
  const st = b.el.querySelector('.kit-status');
  eq(st.dataset.tone, 'danger');
  eq(cs(st).color, 'rgb(194, 42, 42)');
  b.setStatus('synced', { tone: 'signal' });
  eq(cs(st).color, 'rgb(164, 81, 42)');
  b.setStatus('synced');
  assert(!st.hasAttribute('data-tone'), 'no tone = muted default');
  eq(cs(st).color, 'rgb(89, 96, 111)');
  document.documentElement.removeAttribute('data-theme');
});

test('dom: selection by id beyond the rendered page', () => {
  const sels = [];
  const l = list({ label: 'l', row: it => ({ id: it, title: it, selectable: true }), onSelect: s => sels.push(s.length) });
  const page1 = Array.from({ length: 200 }, (_, i) => 'a' + i);
  const page2 = Array.from({ length: 200 }, (_, i) => 'b' + i);
  const all = [...page1, ...page2, 'c0'];
  l.setItems(page1);
  l.selectAll(all);
  eq(l.selectedIds().length, all.length, 'ids beyond the page count');
  eq(l.selected().length, 200, 'selected() is the rendered ones');
  eq(l.el.querySelectorAll('.kit-row.sel').length, 200);
  l.setItems(page2);
  eq(l.selectedIds().length, all.length, 'survives paging');
  eq(l.el.querySelectorAll('.kit-row.sel').length, 200);
  l.toggle(0);
  assert(!l.selectedIds().includes('b0'), 'toggle off by id');
  eq(l.selectedIds().length, all.length - 1);
  l.deselect(['a0', 'a1']);
  eq(l.selectedIds().length, all.length - 3, 'deselect drops ids off-page');
  l.clearSelection();
  eq([l.selectedIds().length, l.el.querySelectorAll('.kit-row.sel').length], [0, 0]);
  eq(sels.at(-1), 0, 'onSelect on clear');
});

test('dom: 500 rows render and move', () => {
  const l = list({ label: 'l', row: it => ({ id: it, key: 'k', title: it, selectable: true }) });
  fixture().append(l.el);
  const items = Array.from({ length: 500 }, (_, i) => 'r' + i);
  const t0 = performance.now();
  l.setItems(items);
  l.move(499); l.toggle(); l.toggleRange(0);
  const ms = performance.now() - t0;
  eq(l.el.querySelectorAll('.kit-row').length, 500);
  eq(l.selectedIds().length, 500);
  assert(ms < 1000, `500 rows took ${ms} ms`);
});

test('dom: app layout with a rail', () => {
  const fx = fixture();
  const app = h('div', { class: 'kit-app', style: 'width:1440px;height:900px' },
    bar({ brand: { name: 'x' } }).el,
    list({ label: 'l', row: i => ({ title: i }) }).el,
    h('main', { class: 'kit-read' }, 'read'),
    h('aside', { class: 'kit-rail' }, 'rail'));
  fx.append(app);
  const w = sel => Math.round(app.querySelector(sel).getBoundingClientRect().width);
  eq([w('.kit-bar'), w('.kit-list'), w('.kit-read'), w('.kit-rail')], [1440, 400, 680, 360]);
  const top = sel => Math.round(app.querySelector(sel).getBoundingClientRect().top - app.getBoundingClientRect().top);
  eq([top('.kit-list'), top('.kit-rail')], [52, 52], 'panes sit under the bar');
  const noRail = h('div', { class: 'kit-app', style: 'width:1000px;height:600px' },
    bar({ brand: { name: 'y' } }).el, list({ label: 'l', row: i => ({ title: i }) }).el, h('main', { class: 'kit-read' }));
  fx.append(noRail);
  eq(Math.round(noRail.querySelector('.kit-read').getBoundingClientRect().width), 600, 'rail is optional');
});

test('dom: setLive labels without a staleText', () => {
  const b = bar({ brand: { name: 'x' } });
  const pill = b.el.querySelector('.kit-live');
  for (const [s, want] of [['live', 'live'], ['polling', 'polling'], ['down', 'offline']]) {
    b.setLive(s);
    eq(pill.textContent, want, s);
  }
  const t = bar({ brand: { name: 'y' }, staleText: 'restarted' });
  t.setLive('live');
  eq(t.el.querySelector('.kit-live').textContent, 'live', 'staleText only for stale');
});

test('dom: setLive newer reads New version with Reload, which reloads the page', () => {
  let reloads = 0;
  const b = bar({ brand: { name: 'x' }, signIn: { reload: () => reloads++ } });
  b.setLive('newer', 'a newer x is installed');
  const pill = b.el.querySelector('.kit-live');
  eq([pill.dataset.state, pill.querySelector('.kit-live-text').textContent, pill.querySelector('button').textContent], ['newer', 'New version', 'Reload']);
  assert(!pill.classList.contains('kit-signedout'), 'not the signed-out look');
  pill.querySelector('button').click();
  eq(reloads, 1);
  const reload = pill.querySelector('button');
  for (const s of ['live', 'polling', 'down']) b.setLive(s);
  assert(pill.querySelector('button') === reload, 'the same button through every later state, so a press on it holds');
  eq([pill.dataset.state, b.moreControl.querySelector('.kit-bar-more-dot').dataset.state], ['newer', 'newer']);
});

test('dom: signed out wins over a newer version, which is there again once back in', () => {
  const b = bar({ brand: { name: 'x' } });
  const pill = b.el.querySelector('.kit-live');
  const words = () => pill.querySelector('.kit-live-text')?.textContent;
  b.setLive('newer');
  b.setLive('stale');
  eq([words(), pill.classList.contains('kit-signedout')], ['Signed out:', true]);
  b.setLive('newer');
  eq(words(), 'Signed out:', 'heard while signed out, it waits');
  b.setLive('live');
  eq([words(), pill.classList.contains('kit-signedout')], ['New version', false]);
});

test('dom: setLive newer from live\'s onNewBuild is all a tool does: later connection updates keep it', async () => {
  const b = bar({ brand: { name: 'x' } });
  const f = fakeFetch(), timers = fakeTimers(), es = fakeEventSource();
  const l = live({
    events: '/api/events', poll: '/api/poll', onEvent() {}, onStatus: s => b.setLive(s), onNewBuild: () => b.setLive('newer'),
    EventSource: es.FakeES, fetch: f.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout,
  });
  try {
    es.last().emitError();
    f.queue.push(f.json({ cursor: '2', events: [{ type: 'stale' }] }));
    timers.tick();
    await flush();
    es.last().emitOpen();
    eq(b.el.querySelector('.kit-live .kit-live-text')?.textContent, 'New version');
  } finally { l.stop(); }
});

// A tool's own words for a server that is gone, with no sign-in.
test('dom: setLive stale with text keeps the tool\'s text', () => {
  const b = bar({ brand: { name: 'x' } });
  b.setLive('stale', 'stopped');
  const pill = b.el.querySelector('.kit-live');
  eq([pill.dataset.state, pill.textContent], ['stale', 'stopped']);
  eq(pill.querySelector('button'), null, 'no Sign in again');
  assert(!pill.classList.contains('kit-signedout'), 'not the signed-out look');
});

// Sign in again asks the server for a signed-in tab of this page; the token
// never comes back to the page.
test('dom: Sign in again posts /signin with the page and says a tab opened', async () => {
  const f = fakeFetch();
  f.queue.push(f.text(null, 204));
  const b = bar({ brand: { name: 'x' }, signIn: { fetch: f.fetch, ...fakeTimers() } });
  fixture().append(b.el);
  b.setLive('stale');
  b.el.querySelector('button.kit-signin').click();
  await flush();
  eq(f.calls.length, 1, 'one request');
  const { url, init } = f.calls[0];
  eq([url, init.method, init.headers['Content-Type']], ['/signin', 'POST', 'application/json']);
  eq(JSON.parse(init.body), { page: location.pathname + location.search + location.hash });
  const pill = b.el.querySelector('.kit-live');
  eq(pill.querySelector('button'), null, 'the button is gone');
  eq(pill.querySelector('.kit-signin-note')?.textContent, 'Opened a signed-in tab');
  eq(pill.querySelector('.kit-live-text').textContent, 'Signed out:', 'still signed out');
});

// After the press the old tab checks /api/poll once a second; the new tab's
// sign-in sets the cookie for the whole browser.
function pressed(answers) {
  const f = fakeFetch();
  answers = answers(f);
  const timers = fakeTimers();
  const seen = { closes: 0, reloads: 0 };
  f.queue.push(...answers);
  const b = bar({ brand: { name: 'x' }, signIn: {
    fetch: f.fetch, setTimeout: timers.setTimeout,
    close: () => seen.closes++, reload: () => seen.reloads++,
  } });
  fixture().append(b.el);
  b.setLive('stale');
  b.el.querySelector('button.kit-signin').click();
  const note = () => b.el.querySelector('.kit-signin-note')?.textContent;
  return { f, timers, seen, note };
}

test('dom: Sign in again closes the tab once a check answers 200', async () => {
  const p = pressed(f => [f.text(null, 204), f.json({ cursor: '1', events: [] })]);
  await flush();
  eq([...p.timers.pending.values()].map(t => t.ms), [1000], 'a check in a second');
  p.timers.tick();
  await flush();
  eq(p.f.calls[1].url, '/api/poll');
  eq(p.f.calls[1].init.credentials, 'same-origin');
  eq([p.seen.closes, p.seen.reloads], [1, 0], 'closed');
});

// localweb checks the token before routing, so any /api/ answer but 401
// means signed in: casebook has no /api/poll and answers 404.
test('dom: Sign in again counts a 404 check as signed in and closes', async () => {
  const p = pressed(f => [f.text(null, 204), f.text('not found', 404)]);
  await flush();
  p.timers.tick();
  await flush();
  eq([p.seen.closes, p.seen.reloads], [1, 0], 'closed');
});

test('dom: Sign in again reloads when close leaves the page open', async () => {
  const p = pressed(f => [f.text(null, 204), f.json({ cursor: '1', events: [] })]);
  await flush();
  p.timers.tick();
  await flush();
  const after = [...p.timers.pending.values()].map(t => t.ms);
  assert(after.length === 1 && after[0] <= 500, `one short wait after close (${after})`);
  p.timers.tick();
  eq([p.seen.closes, p.seen.reloads], [1, 1], 'reloaded');
});

test('dom: Sign in again stops after a minute of 401s', async () => {
  const p = pressed(f => [f.text(null, 204), ...Array.from({ length: 60 }, () => f.text('token required', 401))]);
  await flush();
  for (let i = 0; i < 60; i++) {
    eq(p.note(), 'Opened a signed-in tab', `still checking at ${i}s`);
    p.timers.tick();
    await flush();
  }
  eq(p.f.calls.length, 61, 'sixty checks');
  eq(p.note(), 'Opened a signed-in tab');
  eq(p.timers.pending.size, 0, 'no more checks');
  eq([p.seen.closes, p.seen.reloads], [0, 0]);
});

test('dom: a failed Sign in again shows the failure and starts no checks', async () => {
  const p = pressed(f => [f.text('', 500)]);
  await flush();
  eq(p.note(), 'Sign-in failed (HTTP 500). Ask your session for a link.');
  eq(p.timers.pending.size, 0, 'no checks');
  eq(p.f.calls.length, 1);
});

test('dom: the app grid scrolls below its minimum width', () => {
  const app = h('div', { class: 'kit-app', style: 'width:600px;height:400px' },
    bar({ brand: { name: 'x' } }).el, list({ label: 'l', row: i => ({ title: i }) }).el,
    h('main', { class: 'kit-read' }), h('aside', { class: 'kit-rail' }));
  fixture().append(app);
  eq(cs(app).overflowX, 'auto');
  assert(app.scrollWidth > 600, `content keeps its width (${app.scrollWidth})`);
  assert(app.querySelector('.kit-read').getBoundingClientRect().width >= 320, 'reading column keeps a minimum');
});

// ---- the bar's "also open" area


function alsoBar(width, sections = []) {
  const fx = fixture();
  fx.style.width = width + 'px';
  const b = bar({ brand: { name: 'diazo' }, sections });
  fx.append(b.el);
  b.setLive('live');
  return { fx, b, area: b.el.querySelector('.kit-also') };
}

const plans = (n, clicked = []) => Array.from({ length: n }, (_, i) => ({
  label: `plan number ${i + 1} with a longish title`,
  detail: i === 0 ? 'Decisions · needs you' : 'Plan · idle',
  tone: i === 0 ? 'you' : i === 1 ? 'working' : 'idle',
  onClick: () => clicked.push(i + 1),
}));

const norm = t => t.replace(/\s+/g, ' ').trim();
const button = area => area.querySelector('.kit-also-btn');
const openList = area => { button(area).click(); return document.querySelector('.kit-also-menu'); };

test('dom: bar also-open area sits before the live pill, hidden until filled', () => {
  const { fx, b, area } = alsoBar(1600);
  try {
    assert(area, 'the area exists');
    assert(area.nextElementSibling === b.el.querySelector('.kit-live'), 'just before the live pill');
    assert(area.hidden, 'hidden with nothing to show');
    b.setElsewhere(plans(1));
    assert(!area.hidden, 'shown once filled');
    b.setElsewhere([]);
    assert(area.hidden, 'an empty list hides it');
  } finally { fx.style.width = ''; }
});

test('dom: bar also-open is one button that counts the work and who it waits on', () => {
  const { fx, b, area } = alsoBar(1600);
  try {
    b.setElsewhere(plans(3));
    const btn = button(area);
    assert(btn, 'one button');
    eq(norm(btn.textContent), '1 needs you');
    eq(btn.dataset.tone, 'you', 'its dot is the signal when any needs you');
    eq(btn.dataset.n, '1', 'on a phone, the number of those that need you');
    b.setElsewhere(plans(12).map((p, i) => ({ ...p, tone: i < 2 ? 'you' : 'idle' })));
    eq(norm(btn.textContent), '2 need you');
    eq(btn.dataset.n, '2');
    b.setElsewhere(plans(3).map(p => ({ ...p, tone: 'idle' })));
    eq(norm(btn.textContent), '3 open', 'none needs you: how many are open');
    eq([btn.dataset.tone, btn.dataset.n], ['idle', '3']);
    b.setElsewhere([{ label: 'bare', onClick() {} }]);
    eq(norm(btn.textContent), '1 open', 'tone defaults to idle');
  } finally { fx.style.width = ''; }
});

test('dom: bar also-open button keeps one width, so the bar never moves', () => {
  const { fx, b, area } = alsoBar(1600);
  try {
    const widths = [1, 3, 12, 120].map(n => {
      b.setElsewhere(plans(n).map((p, i) => ({ ...p, tone: i < n / 2 ? 'you' : 'idle' })));
      return button(area).getBoundingClientRect().width;
    });
    eq(new Set(widths).size, 1, `widths ${widths}`);
    const t = button(area).querySelector('.kit-also-text');
    assert(t.scrollWidth <= t.clientWidth, `the widest count is not cut off: ${t.textContent}`);
    const more = b.moreControl.getBoundingClientRect().left;
    b.setElsewhere(plans(2));
    eq(b.moreControl.getBoundingClientRect().left, more, 'the ⋯ stays put');
  } finally { fx.style.width = ''; }
});

test('dom: bar also-open marks the page you are on, counts it as open alone, and its row only closes the list', () => {
  const clicked = [];
  const { fx, b, area } = alsoBar(1600);
  try {
    const items = plans(3, clicked);
    items[1].current = true;
    b.setElsewhere(items);
    eq(norm(button(area).textContent), '1 needs you', 'the page you are on is not one of them');
    b.setElsewhere(items.map(it => ({ ...it, tone: 'idle' })));
    eq(norm(button(area).textContent), '3 open', 'the page you are on counts as open');
    b.setElsewhere(items);
    const menu = openList(area);
    const rows = [...menu.querySelectorAll('.kit-also-row')];
    eq(rows.length, 3, 'it is listed in its place');
    eq(rows.map(r => r.getAttribute('aria-current')), [null, 'page', null]);
    assert(norm(rows[1].textContent).includes('you are here'), 'it says so');
    rows[1].click();
    eq(clicked, [], 'its click does not navigate');
    assert(!document.querySelector('.kit-also-menu'), 'it closes the list');
  } finally { fx.style.width = ''; }
});

test('dom: bar also-open list shows every item in full, and a row click runs it', () => {
  const clicked = [];
  const { fx, b, area } = alsoBar(1100);
  try {
    b.setElsewhere(plans(5, clicked));
    const menu = openList(area);
    assert(menu && menu.classList.contains('kit-float'), 'a floating list');
    eq(button(area).getAttribute('aria-expanded'), 'true');
    const rows = [...menu.querySelectorAll('.kit-also-row')];
    eq(rows.map(r => r.querySelector('.kit-also-name').textContent), plans(5).map(p => p.label), 'every item, in order');
    eq(rows[0].querySelector('.kit-also-detail').textContent, 'Decisions · needs you');
    eq(rows.map(r => r.dataset.tone), ['you', 'working', 'idle', 'idle', 'idle']);
    const token = name => { const p = h('span', { style: `color: var(${name})` }); fx.append(p); const c = cs(p).color; p.remove(); return c; };
    eq(rows.slice(0, 3).map(r => cs(r.querySelector('i')).backgroundColor), [token('--kit-signal'), token('--kit-agent'), token('--kit-muted')], 'you is signal, working is agent, idle is muted');
    const name = rows[0].querySelector('.kit-also-name');
    assert(name.scrollWidth <= name.clientWidth + 0.5, 'a name is not cut off');
    rows[2].click();
    eq(clicked, [3]);
    assert(!document.querySelector('.kit-also-menu'), 'a row click closes it');
    eq(button(area).getAttribute('aria-expanded'), 'false');

    openList(area);
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    assert(!document.querySelector('.kit-also-menu'), 'Esc closes it');
    openList(area);
    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
    assert(!document.querySelector('.kit-also-menu'), 'a click elsewhere closes it');
    openList(area);
    button(area).click();
    assert(!document.querySelector('.kit-also-menu'), 'the button toggles it');
    openList(area);
    b.setElsewhere([]);
    assert(!document.querySelector('.kit-also-menu'), 'emptying the area closes it');
  } finally { fx.style.width = ''; }
});

test('dom: messagePill shows each state\'s label with the line under it', () => {
  const labels = {
    sent: 'sent', with_agent: 'sent', working: 'working', answered: 'answered',
    declined: 'declined', failed: 'failed', no_reply: 'no reply',
  };
  for (const [state, label] of Object.entries(labels)) {
    const el = messagePill(state, `line for ${state}`);
    const pill = el.querySelector('.kit-pill');
    eq([pill.dataset.state, pill.textContent], [state, label], state);
    eq(el.querySelector('.kit-msg-line').textContent, `line for ${state}`, state);
  }
  eq(messagePill('answered').querySelector('.kit-msg-line'), null, 'no line, no line element');
});

test('dom: band draws the title, what is beside it and the row under it', () => {
  const pill = h('span', { class: 'kit-pill' }, 'running');
  const size = h('span', null, 'm7i.large');
  const back = h('a', { href: '/' }, '← Workspaces');
  const b = band({ title: 'alpha', beside: [pill, size], under: [back] });
  eq([b.el.tagName, b.el.className], ['HEADER', 'kit-band']);
  const line = b.el.firstChild;
  eq(line.className, 'kit-band-line');
  const title = line.firstChild;
  eq([title.tagName, title.className, title.textContent], ['H1', 'kit-band-title', 'alpha']);
  assert(line.children[1] === pill && line.children[2] === size, 'beside follows the title on its line');
  const under = b.el.children[1];
  eq([b.el.children.length, under.className], [2, 'kit-band-under']);
  assert(under.firstChild === back, 'under holds its nodes');
});

test('dom: band with no beside or under draws no empty containers', () => {
  const b = band({ title: 'Account' });
  eq(b.el.outerHTML, '<header class="kit-band"><div class="kit-band-line"><h1 class="kit-band-title">Account</h1></div></header>');
  b.setUnder([]);
  b.setBeside([]);
  eq(b.el.querySelectorAll('.kit-band-under').length, 0);
  eq(b.el.firstChild.children.length, 1);
});

test('dom: band setters change one part in place', () => {
  const back = h('a', null, 'back');
  const b = band({ title: 'alpha', beside: [h('span', null, 'stopped')], under: [back] });
  const title = b.el.querySelector('.kit-band-title');
  const under = b.el.querySelector('.kit-band-under');
  const next = h('span', null, 'running');
  b.setBeside([next]);
  assert(b.el.querySelector('.kit-band-title') === title, 'the title is the same element');
  assert(b.el.querySelector('.kit-band-under') === under && under.firstChild === back, 'the row under is the same');
  eq([...b.el.firstChild.children].map(c => c.textContent), ['alpha', 'running']);
  b.setTitle('beta');
  assert(b.el.querySelector('.kit-band-title') === title, 'setTitle keeps the element');
  eq(title.textContent, 'beta');
  assert(b.el.firstChild.children[1] === next, 'setTitle leaves beside');
  const track = h('nav', { class: 'kit-stages' });
  b.setUnder([track]);
  eq(b.el.querySelectorAll('.kit-band-under').length, 1);
  assert(b.el.querySelector('.kit-band-under').firstChild === track, 'setUnder replaces the row under');
  b.setUnder(null);
  eq(b.el.querySelector('.kit-band-under'), null, 'an empty under takes the row away');
  b.setUnder([back]);
  assert(b.el.lastChild.className === 'kit-band-under' && b.el.lastChild.firstChild === back, 'and brings it back below the line');
});

test('dom: band measures as diazo\'s does', () => {
  const fx = fixture();
  fx.style.width = '1440px';
  try {
    const b = band({ title: 'Plans', under: [h('nav', { class: 'kit-stages' }, h('button', { class: 'kit-stage now', type: 'button' }, 'All'))] });
    fx.append(b.el);
    const s = cs(b.el), t = cs(b.el.querySelector('.kit-band-title'));
    eq([s.paddingTop, s.paddingRight, s.paddingBottom, s.paddingLeft], ['0px', '24px', '0px', '24px']);
    eq([s.borderBottomWidth, s.borderBottomStyle], ['1px', 'solid']);
    const token = name => { const p = h('span', { style: `color: var(${name})` }); fx.append(p); const c = cs(p).color; p.remove(); return c; };
    eq([s.borderBottomColor, s.backgroundColor], [token('--kit-line'), token('--kit-panel')]);
    eq([t.fontSize, t.fontWeight, t.lineHeight, t.letterSpacing, t.marginTop], ['18px', '700', '23.4px', '-0.18px', '0px']);
    eq(b.el.getBoundingClientRect().height, 104, 'with a row under, diazo\'s 104px');
    const line = b.el.querySelector('.kit-band-line').getBoundingClientRect();
    const under = b.el.querySelector('.kit-band-under').getBoundingClientRect();
    eq([line.height, under.top - line.bottom, under.height], [28, 12, 28]);
    const box = b.el.getBoundingClientRect();
    eq(line.top - box.top, box.bottom - 1 - under.bottom, 'its two lines in the middle: as much room above as below');
    eq(b.el.querySelector('.kit-stage').getBoundingClientRect().height, 24, 'a pill in the band is 24px');
    const pill = h('span', { class: 'kit-pill ok' }, 'running');
    b.setBeside([pill]);
    const pr = pill.getBoundingClientRect(), tr = document.createRange();
    tr.selectNodeContents(pill);
    const words = tr.getBoundingClientRect();
    eq(pr.height, 24, 'a borderless pill too');
    assert(Math.abs((words.top + words.bottom) / 2 - (pr.top + pr.bottom) / 2) < 1, 'its words centred');
    b.setUnder(null);
    eq(b.el.getBoundingClientRect().height, 104, 'the title line alone: still 104px');
    const alone = b.el.querySelector('.kit-band-line').getBoundingClientRect(), box1 = b.el.getBoundingClientRect();
    eq(alone.top - box1.top, box1.bottom - 1 - alone.bottom, 'and in the middle');
  } finally { fx.style.width = ''; }
});

// A window w wide with the kit's stylesheet, so the band's phone rules (640 or
// less) answer to it.
async function bandWindow(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:400px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  return win.contentDocument;
}

const lastEl = node => [...node.querySelectorAll('*')].at(-1);
const contentRight = b => b.el.getBoundingClientRect().right - parseFloat(cs(b.el).paddingRight);
const stages = n => h('nav', { class: 'kit-stages' }, h('span', { class: 'kit-stages-bar' },
  Array.from({ length: n }, (_, i) => h('button', { class: `kit-stage${i ? '' : ' now'}`, type: 'button' }, `Stage ${i} · ${i * 3}`))));

test('dom: band is 104px with or without a row under the title', () => {
  const fx = fixture();
  fx.style.width = '1440px';
  try {
    for (const o of [{}, { under: [stages(3)] }, { search: { placeholder: 'Search plans' } }, { sort: h('span', null, 'sort') }]) {
      const b = band({ title: 'Plans', ...o });
      fx.replaceChildren(b.el);
      eq(b.el.getBoundingClientRect().height, 104, JSON.stringify(Object.keys(o)));
    }
  } finally { fx.style.width = ''; fx.replaceChildren(); }
});

test('dom: band search is a field at the title line\'s right end, and hears every input', () => {
  const fx = fixture();
  fx.style.width = '1440px';
  try {
    const heard = [];
    const act = h('button', { class: 'kit-ctl', type: 'button' }, 'Open');
    const b = band({ title: 'Plans', beside: [h('span', null, '290')], end: [act], search: { placeholder: 'Search plans', value: 'dz', onInput: v => heard.push(v) } });
    fx.append(b.el);
    const line = b.el.querySelector('.kit-band-line');
    const field = lastEl(line);
    eq([field.tagName, field.type, field.placeholder, field.value, field.getAttribute('aria-label')], ['INPUT', 'search', 'Search plans', 'dz', 'Search plans']);
    assert(b.search === field, 'the handle names the field');
    assert(Math.abs(field.getBoundingClientRect().right - contentRight(b)) < 1, 'it ends at the band\'s right edge');
    eq(field.getBoundingClientRect().height, 28, 'one line high');
    assert(act.compareDocumentPosition(field) & Node.DOCUMENT_POSITION_FOLLOWING, 'end nodes come before the search');
    assert(act.getBoundingClientRect().left > line.querySelector('span').getBoundingClientRect().right + 100, 'the end sits at the right, apart from beside');
    field.value = 'dza';
    field.dispatchEvent(new Event('input'));
    eq(heard, ['dza']);
  } finally { fx.style.width = ''; fx.replaceChildren(); }
});

test('dom: band sort is the second line\'s last element, after underEnd, at its right end', () => {
  const fx = fixture();
  fx.style.width = '1440px';
  try {
    const sort = h('div', { class: 'my-sort' }, 'recent');
    const need = h('span', { class: 'kit-pill' }, '1 needs you');
    const b = band({ title: 'Plans', under: [stages(3)], underEnd: [need], sort });
    fx.append(b.el);
    const under = b.el.querySelector('.kit-band-under');
    assert(under.lastElementChild.lastElementChild === sort, 'the sort is the line\'s last element');
    assert(need.compareDocumentPosition(sort) & Node.DOCUMENT_POSITION_FOLLOWING, 'underEnd before it');
    assert(Math.abs(sort.getBoundingClientRect().right - contentRight(b)) < 1, 'at the right edge');
    eq(b.el.getBoundingClientRect().height, 104);
  } finally { fx.style.width = ''; fx.replaceChildren(); }
});

test('dom: band with only a sort or underEnd draws the row under the title for them', () => {
  const b = band({ title: 'Plans', underEnd: [h('span', null, 'x')] });
  eq(b.el.querySelectorAll('.kit-band-under').length, 1);
  b.setUnderEnd(null);
  eq(b.el.querySelectorAll('.kit-band-under').length, 0, 'gone with nothing in it');
  b.setSort(h('span', null, 's'));
  eq(b.el.querySelectorAll('.kit-band-under').length, 1);
  b.setSort(null);
  eq(b.el.outerHTML, '<header class="kit-band"><div class="kit-band-line"><h1 class="kit-band-title">Plans</h1></div></header>');
});

test('dom: band setters for its places change them in place and leave the rest', () => {
  const back = h('a', null, 'back');
  const b = band({ title: 'alpha', beside: [h('span', null, 'stopped')], under: [back] });
  const under = b.el.querySelector('.kit-band-under');
  const sort = h('span', null, 'sort');
  b.setSort(sort);
  b.setUnderEnd([h('span', null, 'needs')]);
  assert(b.el.querySelector('.kit-band-under') === under && under.firstChild === back, 'the row under is the same, its start kept');
  eq(under.lastElementChild.textContent, 'needssort');
  b.setUnder([h('i', null, 'track')]);
  eq(under.textContent, 'trackneedssort', 'setUnder keeps the end');
  b.setEnd([h('button', null, 'Open')]);
  b.setSearch({ placeholder: 'Find' });
  b.setBeside([h('span', null, 'running')]);
  eq(b.el.firstChild.textContent, 'alpharunningOpen', 'setBeside keeps the end');
  eq(b.search.placeholder, 'Find');
  b.setSearch(null);
  eq(b.search, null);
  b.setEnd(null);
  eq(b.el.firstChild.children.length, 2, 'an empty end draws nothing');
});

test('dom: band fold nodes show beside the title, and a ⋯ holds only the tool\'s menu on a wide page', async () => {
  const doc = await bandWindow(1280);
  const ran = [];
  const model = h('span', { class: 'kit-pill' }, 'opus');
  const b = band({ title: 'A plan', fold: [{ node: model, item: { label: 'Model: opus', action: 'model', run: () => ran.push('model') } }] });
  doc.body.append(b.el);
  assert(model.getBoundingClientRect().width > 0, 'the fold node shows');
  const more = b.el.querySelector('.kit-band-more');
  assert(!more || more.getBoundingClientRect().width === 0, 'no ⋯ with no menu of its own');
  b.setMenu([{ label: 'Delete', action: 'delete', run: () => ran.push('delete') }, { label: 'Archive', action: 'archive', run() {} }]);
  const btn = b.el.querySelector('.kit-band-more .kit-row-more');
  assert(btn && btn.getBoundingClientRect().width > 0, 'its ⋯ shows');
  eq(b.el.querySelectorAll('.kit-row-more').length, 1, 'one ⋯');
  const shown = [...b.el.querySelectorAll('[role="menuitem"]')].filter(i => doc.defaultView.getComputedStyle(i).display !== 'none').map(i => i.dataset.action);
  eq(shown, ['delete', 'archive'], 'the fold\'s items are hidden while their nodes show');
  assert(lastEl(b.el.querySelector('.kit-band-line')).closest('.kit-band-more'), 'the ⋯ ends the title line');
});

// A ⋯ holding one entry would hide a single thing: the band draws it as a button.
const loneBtn = b => [...b.el.querySelectorAll('.kit-band-more > .kit-row-menu > .kit-btn')].find(x => x.getBoundingClientRect().width > 0);
const shownMore = b => [...b.el.querySelectorAll('.kit-row-more')].filter(x => x.getBoundingClientRect().width > 0);

test('dom: band with one menu item and no fold shows it as a button at the line\'s end, and no ⋯', async () => {
  for (const w of [1280, 390]) {
    const doc = await bandWindow(w);
    const ran = [];
    const b = band({ title: 'A plan', search: { placeholder: 'Search' }, menu: [{ label: 'Delete', action: 'delete', danger: true, run: () => ran.push('delete') }] });
    doc.body.append(b.el);
    eq(shownMore(b).length, 0, `${w}: no ⋯`);
    const btn = loneBtn(b);
    assert(btn, `${w}: a button shows`);
    eq([btn.textContent, btn.dataset.action, btn.classList.contains('danger')], ['Delete', 'delete', true]);
    assert(lastEl(b.el.querySelector('.kit-band-line')).contains(btn), `${w}: it ends the title line`);
    btn.click();
    eq(ran, ['delete'], `${w}: a press runs it`);
    b.setMenu([{ label: 'Save layout', disabled: true, run: () => ran.push('save') }]);
    loneBtn(b).click();
    eq([loneBtn(b).disabled, ran.length], [true, 1], `${w}: disabled, it never runs`);
  }
});

test('dom: band with keepMenu keeps the ⋯ for one menu item at every width, and beside picked actions on a wide page', async () => {
  for (const w of [1280, 390]) {
    const doc = await bandWindow(w);
    const ran = [];
    const b = band({ title: 'Plans', search: { placeholder: 'Search plans' }, keepMenu: true, menu: [{ label: 'Pick plans…', detail: 'Tick plans to act on them together', action: 'pick', run: () => ran.push('pick') }] });
    doc.body.append(b.el);
    assert(!loneBtn(b), `${w}: no lone button`);
    const more = shownMore(b);
    eq(more.length, 1, `${w}: a ⋯`);
    assert(lastEl(b.el.querySelector('.kit-band-line')).closest('.kit-band-more') === more[0].closest('.kit-band-more'), `${w}: it ends the title line`);
    more[0].click();
    const item = [...b.el.querySelectorAll('[role="menuitem"]')].find(i => i.dataset.action === 'pick');
    assert(item && item.getBoundingClientRect().width > 0, `${w}: the item is in it`);
    item.click();
    eq(ran, ['pick'], `${w}: a press runs it`);
  }
  const wide = await bandWindow(1280);
  const b = band({ title: 'Plans', keepMenu: true, fold: [{ node: h('button', { class: 'kit-btn', type: 'button' }, 'Pause (2)'), at: 'end', item: { label: 'Pause (2)', run() {} } }], menu: [{ label: 'Pick plans…', action: 'pick', run() {} }] });
  wide.body.append(b.el);
  eq(shownMore(b).length, 1, 'beside a fold on a wide page the one menu item stays in a ⋯');
  assert(!loneBtn(b), 'and is no button');
});

test('dom: band with one fold entry on a phone shows its item as a button, and no ⋯', async () => {
  const doc = await bandWindow(390);
  const ran = [];
  const node = h('button', { class: 'kit-btn danger', type: 'button' }, 'End picked (2)…');
  const b = band({ title: 'Sessions', search: { placeholder: 'Search' }, fold: [{ node, at: 'end', item: { label: 'End picked (2)…', action: 'end', danger: true, run: () => ran.push('end') } }] });
  doc.body.append(b.el);
  eq(shown(node), false, 'the node is hidden');
  eq(shownMore(b).length, 0, 'no ⋯');
  const btn = loneBtn(b);
  eq([btn.textContent, btn.classList.contains('danger')], ['End picked (2)…', true]);
  btn.click();
  eq(ran, ['end']);
});

test('dom: band with two entries keeps the ⋯; one menu item beside a fold is a button until the band folds', async () => {
  const doc = await bandWindow(1280);
  const b = band({ title: 'A plan', menu: PARK });
  doc.body.append(b.el);
  eq(shownMore(b).length, 1, 'two menu items: a ⋯');
  assert(!loneBtn(b), 'and no button');
  const phone = await bandWindow(390);
  const node = h('button', { class: 'kit-ctl', type: 'button' }, 'History');
  const items = () => [...p.el.querySelectorAll('[role="menuitem"]')].filter(i => phone.defaultView.getComputedStyle(i).display !== 'none').map(i => i.dataset.action);
  const p = band({ title: 'A doc', fold: [{ node, at: 'end', item: { label: 'History', action: 'history', run() {} } }], menu: [{ label: 'Delete', action: 'delete', run() {} }] });
  phone.body.append(p.el);
  eq(shownMore(p).length, 1, 'a fold entry and a menu item on a phone: a ⋯');
  assert(!loneBtn(p), 'and no button');
  eq(items(), ['history', 'delete'], 'holding both');
  const wide = await bandWindow(1280);
  const w = band({ title: 'A doc', fold: [{ node: h('button', { class: 'kit-ctl', type: 'button' }, 'History'), at: 'end', item: { label: 'History', run() {} } }], menu: [{ label: 'Delete', action: 'delete', run() {} }] });
  wide.body.append(w.el);
  eq(shownMore(w).length, 0, 'on a wide page the ⋯ would hold Delete alone');
  eq(loneBtn(w).textContent, 'Delete', 'so Delete is a button');
});

test('dom: band with a search and one fold entry: at 320px the title stays whole and the entry is in the ⋯; on a wide page its node shows and no ⋯', async () => {
  const doc = await bandWindow(320);
  const ran = [];
  const make = () => band({ title: 'Sessions', search: { placeholder: 'Search' }, fold: [{ node: h('button', { class: 'kit-btn danger', type: 'button' }, 'Remove picked (2)…'), at: 'end', item: { label: 'Remove picked (2)…', action: 'remove', danger: true, run: () => ran.push('remove') } }] });
  const b = make();
  doc.body.append(b.el);
  await new Promise(r => setTimeout(r, 50));
  const t = b.el.querySelector('.kit-band-title');
  assert(t.clientWidth >= t.scrollWidth, `the title is whole (${t.clientWidth} of ${t.scrollWidth})`);
  assert(!loneBtn(b), 'no lone button');
  const more = shownMore(b);
  eq(more.length, 1, 'a ⋯');
  more[0].click();
  const item = [...b.el.querySelectorAll('[role="menuitem"]')].find(i => i.dataset.action === 'remove');
  assert(item && item.getBoundingClientRect().width > 0, 'the entry is in it');
  item.click();
  eq(ran, ['remove']);
  const wide = await bandWindow(1280);
  const w = make();
  wide.body.append(w.el);
  await new Promise(r => setTimeout(r, 50));
  assert(shown(w.el.querySelector('.kit-band-fold-end > button')), 'its node, a button, shows');
  eq(shownMore(w).length, 0, 'no ⋯');
});

test('dom: band with a beside fold and one menu item on a phone keeps the ⋯ at the title line\'s end', async () => {
  const doc = await bandWindow(390);
  const b = band({ title: 'A plan', fold: [{ node: h('span', { class: 'kit-pill' }, 'opus'), item: { label: 'Model', action: 'model', run() {} } }], menu: [{ label: 'Delete', action: 'delete', run() {} }] });
  doc.body.append(b.el);
  const more = shownMore(b);
  eq(more.length, 1, 'a ⋯');
  const right = more[0].getBoundingClientRect().right;
  assert(Math.abs(right - contentRight(b)) < 1, `the ⋯ ends at the line's end (${right} vs ${contentRight(b)})`);
});

test('dom: band on a phone stays 104px, its second line one line, the fold in the one ⋯', async () => {
  const doc = await bandWindow(390);
  const model = h('span', { class: 'kit-pill' }, 'opus');
  const term = h('button', { class: 'kit-ctl', type: 'button' }, 'Open in Terminal');
  const sort = h('span', { class: 'my-sort' }, 'recent ▾');
  const b = band({
    title: 'System design: check again', beside: [h('span', { class: 'kit-pill' }, 'building')],
    fold: [{ node: model, item: { label: 'Model', action: 'model', run() {} } }, { node: term, item: { label: 'Open in Terminal', action: 'term', run() {} } }],
    menu: [{ label: 'Delete', action: 'delete', run() {} }],
    under: [stages(9)], sort,
  });
  doc.body.append(b.el);
  const win = doc.defaultView;
  eq(b.el.getBoundingClientRect().height, 104, 'still 104px');
  eq([model.getBoundingClientRect().width, term.getBoundingClientRect().width], [0, 0], 'the fold nodes are hidden');
  eq(b.el.querySelectorAll('.kit-row-more').length, 1, 'one ⋯');
  const btn = b.el.querySelector('.kit-band-more .kit-row-more');
  assert(btn.getBoundingClientRect().width > 0, 'the ⋯ shows');
  assert(btn.getBoundingClientRect().right <= contentRight(b) + 0.5, 'inside the band');
  const shown = [...b.el.querySelectorAll('[role="menuitem"]')].filter(i => win.getComputedStyle(i).display !== 'none').map(i => i.dataset.action);
  eq(shown, ['model', 'term', 'delete'], 'the fold\'s items, then the tool\'s');
  const under = b.el.querySelector('.kit-band-under');
  eq(under.getBoundingClientRect().height, 28, 'the second line is one line');
  const segs = [...under.querySelectorAll('.kit-stage')];
  eq(new Set(segs.map(s => Math.round(s.getBoundingClientRect().top))).size, 1, 'the track does not wrap');
  const track = under.querySelector('.kit-stages');
  assert(track.scrollWidth > track.clientWidth, 'it scrolls sideways');
  assert(Math.abs(sort.getBoundingClientRect().right - contentRight(b)) < 1, 'the sort stays at the end');
  assert(Math.abs(sort.getBoundingClientRect().top - segs[0].getBoundingClientRect().top) < 4, 'on the track\'s line');
});

test('dom: band setters leave the search field connected, focused and its selection kept', async () => {
  const doc = await bandWindow(1280);
  const b = band({ title: 'Plans', beside: [h('span', null, '290')], end: [h('button', { type: 'button' }, 'Open')], search: { placeholder: 'Search plans', onInput() {} } });
  doc.body.append(b.el);
  const field = b.search;
  field.focus();
  field.value = 'diazo plans';
  field.setSelectionRange(2, 5);
  eq(doc.activeElement === field, true, 'focused to start with');
  const calls = [
    ['setBeside', () => b.setBeside([h('span', null, '291')])],
    ['setEnd', () => b.setEnd([h('button', { type: 'button' }, 'Close')])],
    ['setMenu', () => b.setMenu([{ label: 'Delete', run() {} }])],
    ['setFold', () => b.setFold([{ node: h('span', null, 'opus'), item: { label: 'Model', run() {} } }])],
    ['setMenu again', () => b.setMenu(null)],
    ['setFold again', () => b.setFold(null)],
    ['setEnd again', () => b.setEnd(null)],
  ];
  for (const [name, call] of calls) {
    call();
    assert(b.search === field && field.isConnected, `${name}: the same field, still in the band`);
    assert(doc.activeElement === field, `${name}: it keeps the focus`);
    eq([field.value, field.selectionStart, field.selectionEnd], ['diazo plans', 2, 5], `${name}: its words and selection`);
  }
  eq([...b.el.querySelector('.kit-band-line').children].map(c => c.className || c.textContent), ['kit-band-title', '291', 'kit-band-end'], 'the line as drawn afresh');
});

test('dom: band setters on a band not yet on the page keep the title line in order', () => {
  const b = band({ title: 'A plan', end: [h('button', { type: 'button' }, 'Open')] });
  b.setFold([{ node: h('span', null, 'opus') }]);
  b.setBeside([h('span', null, 'building')]);
  b.setSearch({ placeholder: 'Find' });
  b.setMenu([{ label: 'Delete', run() {} }]);
  eq([...b.el.querySelector('.kit-band-line').children].map(c => c.className || c.tagName), ['kit-band-title', 'SPAN', 'kit-band-fold', 'kit-band-end']);
  eq([...b.el.querySelector('.kit-band-end').children].map(c => c.className || c.tagName), ['BUTTON', 'kit-input kit-band-search', 'kit-band-more']);
});

test('dom: band search on a phone stays a field at the title line\'s end', async () => {
  const doc = await bandWindow(390);
  const b = band({ title: 'Plans', search: { placeholder: 'Search plans' }, under: [stages(6)], sort: h('span', null, 'recent ▾') });
  doc.body.append(b.el);
  const f = b.search.getBoundingClientRect();
  assert(f.width >= 120, `a usable field (${f.width})`);
  assert(Math.abs(f.right - contentRight(b)) < 1, 'at the end');
  eq(b.el.querySelector('.kit-band-title').scrollWidth <= b.el.querySelector('.kit-band-title').clientWidth, true, 'the title whole');
  eq(b.el.getBoundingClientRect().height, 104);
});

test('dom: band spans every column of the app grid', () => {
  const fx = fixture();
  const app = h('div', { class: 'kit-app', style: 'height:400px' },
    bar({ brand: { name: 't' } }).el, band({ title: 'x' }).el,
    h('aside', { class: 'kit-list' }), h('main', { class: 'kit-read' }), h('aside', { class: 'kit-rail' }));
  fx.append(app);
  const el = app.querySelector('.kit-band');
  const cols = ['.kit-list', '.kit-read', '.kit-rail'].map(s => app.querySelector(s).getBoundingClientRect());
  eq([el.getBoundingClientRect().left, el.getBoundingClientRect().right].map(Math.round), [cols[0].left, cols[2].right].map(Math.round), 'from the first column to the last');
  const bandBottom = el.getBoundingClientRect().bottom;
  assert(Math.abs(app.querySelector('.kit-read').getBoundingClientRect().top - bandBottom) < 1, 'the columns start under the band');
  fx.replaceChildren();
});

test('dom: a band appended after the columns still sits under the bar', () => {
  const fx = fixture();
  const app = h('div', { class: 'kit-app', style: 'height:400px' },
    bar({ brand: { name: 't' } }).el, h('aside', { class: 'kit-list' }), h('main', { class: 'kit-read' }));
  fx.append(app);
  app.append(band({ title: 'late' }).el);
  const barBottom = app.querySelector('.kit-bar').getBoundingClientRect().bottom;
  const b = app.querySelector('.kit-band').getBoundingClientRect();
  assert(Math.abs(b.top - barBottom) < 1, `the band starts at the bar's bottom (${b.top} vs ${barBottom})`);
  for (const s of ['.kit-list', '.kit-read']) {
    assert(Math.abs(app.querySelector(s).getBoundingClientRect().top - b.bottom) < 1, `${s} starts under the band`);
  }
  fx.replaceChildren();
});

test('dom: a centre with no left column fills the app grid under the band', () => {
  const fx = fixture();
  const mid = h('main', { class: 'kit-read kit-col kit-mid' }, 'cards');
  const app = h('div', { class: 'kit-app', style: 'height:400px;width:1200px' },
    bar({ brand: { name: 't' } }).el, band({ title: 'Workspaces' }).el, mid);
  fx.append(app);
  const a = app.getBoundingClientRect(), m = mid.getBoundingClientRect();
  eq([Math.round(m.left), Math.round(m.right)], [Math.round(a.left), Math.round(a.right)], 'from edge to edge');
  fx.replaceChildren();
});

test('dom: the bar fits a phone: brand, a menu of the tool\'s and the primary on one line', async () => {
  const win = document.createElement('iframe');
  win.style.cssText = 'width:390px; height:300px; border:0; display:block';
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  const doc = win.contentDocument;
  await new Promise(r => setTimeout(r, 50));
  const b = bar({ brand: { name: 'billet', href: '/' }, primary: { label: 'New', run() {} } });
  b.el.insertBefore(h('button', { class: 'kit-ctl', type: 'button' }, 'you ▾'), b.el.querySelector('.kit-primary'));
  doc.body.append(b.el);
  const r = b.el.getBoundingClientRect();
  eq(r.height, 52, 'the bar stays 52px');
  for (const c of b.el.children) {
    const cr = c.getBoundingClientRect();
    if (!cr.width) continue;
    assert(cr.right <= r.right + 0.5, `${c.className} ends inside the bar (${cr.right} > ${r.right})`);
    assert(cr.height <= 40, `${c.className} is one line (${cr.height}px)`);
  }
  fixture().replaceChildren();
});

// Everything drawn in the bar ends inside the window: no element's right edge
// past it (hidden ones have no box).
function insideWindow(doc, root, what) {
  const edge = doc.documentElement.clientWidth;
  for (const n of root.querySelectorAll('*')) {
    // what a sideways-scrolling sections region holds is clipped to it: the
    // region itself is what must end inside
    if (n.parentElement?.closest('.kit-bar-sections')) continue;
    const r = n.getBoundingClientRect();
    if (!r.width) continue;
    assert(r.right <= edge + 0.5, `${what}: ${n.className || n.tagName} ends at ${r.right}, past ${edge}`);
  }
}
const shown = n => n.getBoundingClientRect().width > 0;
const resized = async (doc, w) => {
  doc.defaultView.frameElement.style.width = `${w}px`;
  await new Promise(r => setTimeout(r, 50));
  // the test browser runs on virtual time and draws no frames, so it never
  // fires the resize a real window does: fire it as the browser would
  doc.defaultView.dispatchEvent(new Event('resize'));
};
// The parts the ⋯'s tray holds at every width (TRAY), and the status, which
// joins them only while the bar is folded.
// the bar fits itself a microtask after it is put on the page
const settle = () => new Promise(r => setTimeout(r, 0));
const TRAY = b => [b.el.querySelector('.kit-live'), b.guideControl];
const dot = b => b.moreControl.querySelector('.kit-bar-more-dot');
const closeTray = doc => doc.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));

for (const w of [1280, 390]) {
  test(`dom: the bar at ${w}px shows its ⋯, holding the live state and Guide; the also-open stays on the bar`, async () => {
    const doc = await bandWindow(w);
    const b = bar({ brand: { name: 'diazo', href: '/' }, sections: [{ id: 'plans', label: 'Plans', count: 7 }], primary: { label: 'New plan', run() {} } });
    b.setElsewhere([{ label: 'one', tone: 'you', onClick() {} }, { label: 'two', tone: 'you', onClick() {} }, { label: 'three', onClick() {} }]);
    b.setLive('live');
    doc.body.append(b.el);
    await settle();
  await settle();
    try {
      eq(b.el.getBoundingClientRect().height, 52, 'the bar stays 52px');
      assert(shown(b.moreControl), 'the ⋯ shows');
      for (const n of TRAY(b)) assert(!shown(n), `${n.className} is not on the bar`);
      const also = b.el.querySelector('.kit-also');
      assert(shown(also) && also.parentNode === b.el, 'the also-open is on the bar');
      const btn = also.querySelector('.kit-also-btn');
      if (w === 390) {
        assert(!shown(btn.querySelector('.kit-also-text')), 'on a phone its words go');
        eq(doc.defaultView.getComputedStyle(btn, '::after').content, '"2"', 'leaving its dot and number');
        assert(btn.getBoundingClientRect().width < 60, `a narrow button (${btn.getBoundingClientRect().width}px)`);
      } else {
        eq(norm(btn.querySelector('.kit-also-text').textContent), '2 need you');
        assert(shown(btn.querySelector('.kit-also-text')), 'its words show');
      }
      assert(b.moreControl.compareDocumentPosition(b.el.querySelector('.kit-primary')) & Node.DOCUMENT_POSITION_FOLLOWING, 'the ⋯ is before the primary');
      insideWindow(doc, b.el, `${w}`);
      b.moreControl.click();
      const tray = b.el.querySelector('.kit-bar-tray');
      assert(tray.matches(':popover-open'), 'the ⋯ opens its tray');
      eq([...tray.children].map(c => c.tagName === 'HR' ? 'line' : c === b.guideControl ? 'guide' : c.className.split(' ')[0]),
        ['kit-live', 'line', 'guide'], 'Live, a line, Guide');
      for (const n of TRAY(b)) assert(shown(n), `${n.className} shows in the tray`);
      insideWindow(doc, tray, 'the tray');
      closeTray(doc);
      assert(!tray.matches(':popover-open'), 'Esc closes it');
      for (const n of TRAY(b)) assert(n.parentNode === b.el && !shown(n), `${n.className} back in its place`);
    } finally { fixture().replaceChildren(); }
  });
}

test('dom: the ⋯ carries a dot in the live state\'s tone: none live or signed out, red down', async () => {
  const doc = await bandWindow(1280);
  document.documentElement.dataset.theme = 'light';
  const b = bar({ brand: { name: 'diazo' } });
  doc.body.append(b.el);
  await settle();
  try {
    const color = () => doc.defaultView.getComputedStyle(dot(b)).backgroundColor;
    const token = name => { const p = doc.createElement('span'); p.style.color = `var(${name})`; doc.body.append(p); const c = doc.defaultView.getComputedStyle(p).color; p.remove(); return c; };
    assert(dot(b) && !shown(dot(b)), 'no dot until a live client reports');
    b.setLive('live');
    assert(dot(b).dataset.state === 'live' && !shown(dot(b)), 'none while connected');
    b.setLive('down');
    eq([dot(b).dataset.state, color()], ['down', token('--kit-danger')], 'down is red');
    b.setLive('polling');
    eq(color(), token('--kit-wait'), 'polling waits');
    b.setLive('stale');
    assert(!shown(dot(b)), 'none signed out: Sign in again is on the bar');
    b.setLive('stale', 'stopped');
    eq(color(), token('--kit-muted'), 'a tool\'s own words are muted');
    b.setLive('newer');
    eq(color(), token('--kit-muted'), 'and so is a newer version');
  } finally {
    document.documentElement.removeAttribute('data-theme');
    fixture().replaceChildren();
  }
});

for (const w of [1280, 390]) {
  test(`dom: signed out, Sign in again stands on the bar at ${w}px, and leaves it once back in`, async () => {
    const doc = await bandWindow(w);
    const b = bar({
      brand: { name: 'casebook', href: '/' }, lists: [{ label: 'Repos', href: '/' }], status: 'synced 4m ago',
      sections: [{ id: 'attention', label: 'Attention', count: 46 }, { id: 'rules', label: 'Rules', count: 6 }], active: 'attention',
      primary: { label: 'New work', run() {} },
    });
    b.setElsewhere([{ label: 'one', tone: 'you', onClick() {} }]);
    b.setLive('live');
    doc.body.append(b.el);
    await settle();
    try {
      const pill = b.el.querySelector('.kit-live');
      assert(!shown(pill), 'nothing on the bar while signed in');
      b.setLive('stale');
      await settle();
      const btn = pill.querySelector('.kit-signin');
      assert(pill.parentNode === b.el && shown(btn), 'on the bar');
      eq([btn.textContent, shown(pill.querySelector('.kit-live-text'))], ['Sign in again', w > 640]);
      eq(b.el.getBoundingClientRect().height, 52, 'the bar stays 52px');
      insideWindow(doc, b.el, 'signed out');
      b.moreControl.click();
      assert(pill.parentNode === b.el, 'and not in the ⋯ too');
      closeTray(doc);
      b.setLive('live');
      await settle();
      assert(!shown(pill), 'back in, it goes');
    } finally { fixture().replaceChildren(); }
  });
}

test('dom: bar setSections while its ⋯ is open puts the sections on the bar, once each, working', async () => {
  const doc = await bandWindow(390);
  const pressed = [];
  const b = bar({ brand: { name: 'diazo' }, status: 'synced', sections: [{ id: 'plans', label: 'Plans' }], onSection: id => pressed.push(id), primary: { label: 'Go', run() {} } });
  doc.body.append(b.el);
  await settle();
  try {
    b.moreControl.click();
    b.setSections([{ id: 'plan', label: 'Plan' }, { id: 'record', label: 'Record', count: 2 }], 'record');
    closeTray(doc);
    b.moreControl.click();
    closeTray(doc);
    await resized(doc, 1280);
    const tray = b.el.querySelector('.kit-bar-tray');
    for (const id of ['plan', 'record']) {
      const els = b.el.querySelectorAll(`.kit-ctl[data-id="${id}"]`);
      eq(els.length, 1, `${id} once`);
      assert(!tray.contains(els[0]) && shown(els[0]), `${id} is on the bar`);
      els[0].click();
    }
    eq(pressed, ['plan', 'record'], 'and each works');
    eq(b.el.querySelectorAll('.kit-ctl[data-id]').length, 2, 'nothing else');
  } finally { fixture().replaceChildren(); }
});

test('dom: bar removed while its ⋯ is open and put back has its parts in their places again', async () => {
  const doc = await bandWindow(390);
  const b = bar({ brand: { name: 'diazo' }, status: 'synced 2m ago · courts-macbook-pro', primary: { label: 'Go', run() {} } });
  b.setElsewhere([{ label: 'one', onClick() {} }]);
  b.setLive('live');
  doc.body.append(b.el);
  await settle();
  try {
    b.moreControl.click();
    const tray = b.el.querySelector('.kit-bar-tray');
    assert(tray.contains(b.el.querySelector('.kit-status') || tray.querySelector('.kit-status')), 'the status folded into the tray');
    b.el.remove();
    await new Promise(r => setTimeout(r, 20));
    doc.body.append(b.el);
    await settle();
  await settle();
    await new Promise(r => setTimeout(r, 20));
    for (const p of [b.el.querySelector('.kit-status'), ...TRAY(b)]) assert(p.parentNode === b.el && !tray.contains(p), `${p.className} is back on the bar`);
    assert(!tray.matches(':popover-open'), 'the tray is closed');
    // a bar put back on the page watches again from its next setter
    b.setStatus('synced 3m ago · courts-macbook-pro');
    await resized(doc, 1280);
    assert(shown(b.el.querySelector('.kit-status')), 'the status shows on a wide bar');
  } finally { fixture().replaceChildren(); }
});

test('dom: bar ⋯ open on a folded bar when the window grows puts the status back on the bar', async () => {
  const doc = await bandWindow(390);
  const b = bar({ brand: { name: 'diazo' }, status: 'synced 2m ago · courts-macbook-pro', primary: { label: 'Go', run() {} } });
  b.setElsewhere([{ label: 'one', onClick() {} }]);
  b.setLive('live');
  doc.body.append(b.el);
  await settle();
  try {
    assert(b.el.hasAttribute('data-fold'), 'folded at 390');
    b.moreControl.click();
    const status = b.el.querySelector('.kit-bar-tray .kit-status');
    assert(status, 'the status is in the tray');
    await resized(doc, 1280);
    assert(!b.el.querySelector('.kit-bar-tray').matches(':popover-open'), 'the tray closed');
    assert(status.parentNode === b.el && shown(status), 'the status is on the bar');
    eq(b.el.hasAttribute('data-fold'), false, 'unfolded');
  } finally { fixture().replaceChildren(); }
});

test('dom: the bar on a phone with casebook\'s three sections and a primary: each label whole, 52px, nothing past the edge', async () => {
  const doc = await bandWindow(390);
  const b = bar({
    brand: { name: 'casebook' },
    sections: [{ id: 'decide', label: 'decide', count: 1516 }, { id: 'review', label: 'review', count: 12 }, { id: 'run', label: 'run', count: 3 }],
    active: 'decide', primary: { label: 'Next unlabeled', run() {} },
  });
  doc.body.append(b.el);
  await settle();
  try {
    eq(b.el.getBoundingClientRect().height, 52, 'the bar stays 52px');
    insideWindow(doc, b.el, 'casebook');
    for (const s of b.el.querySelectorAll('.kit-ctl[data-id]')) {
      assert(s.scrollWidth <= s.clientWidth, `${s.dataset.id} reads in full (${s.scrollWidth} in ${s.clientWidth})`);
      eq(Math.round(s.getBoundingClientRect().height) <= 40, true, `${s.dataset.id} is one line`);
    }
    const prim = b.el.querySelector('.kit-primary');
    assert(shown(prim) && prim.scrollWidth <= prim.clientWidth, 'the primary is whole');
  } finally { fixture().replaceChildren(); }
});

test('dom: the bar on a phone with diazo\'s parts: 52px, one line, each part in the ⋯ still working', async () => {
  const doc = await bandWindow(390);
  const fetched = [];
  const b = bar({
    brand: { name: 'diazo', href: '/' }, lists: [{ label: 'Plans', href: '/' }, { label: 'Later', href: '/?later' }],
    sections: [{ id: 'plans', label: 'Plans', count: 7 }, { id: 'later', label: 'Later', count: 2 }],
    active: 'plans', primary: { label: 'New plan', run() {} },
    signIn: { fetch: async url => { fetched.push(url); return new Response('', { status: 500 }); } },
  });
  b.setElsewhere([{ label: 'one', tone: 'you', onClick() {} }, { label: 'two', onClick() {} }, { label: 'three', onClick() {} }]);
  b.setLive('live');
  doc.body.append(b.el);
  await settle();
  const real = window.fetch;
  window.fetch = async () => new Response(JSON.stringify({ tool: 'diazo', tools: [] }));
  try {
    eq(b.el.getBoundingClientRect().height, 52, 'the bar stays 52px');
    insideWindow(doc, b.el, 'closed');
    const also = b.el.querySelector('.kit-also'), pill = b.el.querySelector('.kit-live');
    for (const n of [b.el.querySelector('.kit-brand'), b.el.querySelector('.kit-bar-brand-more'), b.el.querySelector('.kit-bar-section-pick > .kit-row-menu > button'), also, b.el.querySelector('.kit-primary'), b.moreControl]) {
      assert(shown(n), `${n.className} stays on the bar`);
      assert(n.getBoundingClientRect().height <= 40, `${n.className} is one line`);
    }
    b.moreControl.click();
    const tray = b.el.querySelector('.kit-bar-tray');
    assert(tray.matches(':popover-open'), 'the ⋯ opens its tray');
    for (const n of [pill, b.guideControl]) assert(tray.contains(n) && shown(n), `${n.className} is in the tray`);
    insideWindow(doc, tray, 'the tray');
    b.setLive('stale');
    assert(!tray.matches(':popover-open'), 'signed out, the tray closes');
    pill.querySelector('.kit-signin').click();
    await flush();
    eq(fetched, ['/signin'], 'Sign in again posts /signin');
    insideWindow(doc, b.el, 'signed out, with why it failed');
    b.moreControl.click();
    b.guideControl.click();
    await new Promise(r => setTimeout(r, 30));
    assert(document.querySelector('.kit-guide-sheet'), 'Guide opens the guide');
    assert(!tray.matches(':popover-open'), 'and the tray closes for it');
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    eq([...b.el.children].map(c => c.className.split(' ')[0] || c.tagName).slice(-6), ['kit-sp', 'kit-also', 'kit-live', 'kit-ctl', 'kit-bar-more', 'kit-primary'], 'closed, each is back in its place');
  } finally {
    window.fetch = real;
    fixture().replaceChildren();
  }
});

test('dom: the bar on a phone with cull\'s and casebook\'s parts: 52px, nothing past the edge, the status in the ⋯', async () => {
  const doc = await bandWindow(390);
  const b = bar({
    brand: { name: 'casebook' }, status: 'synced 2m ago · courts-macbook-pro',
    sections: [{ id: 'label', label: 'label', count: '37/150' }, { id: 'eval', label: 'eval', count: 12 }, { id: 'rules', label: 'rules', count: 1516 }],
    active: 'label', primary: { label: 'Next unlabeled', run() {} },
  });
  b.setElsewhere([{ label: 'one', tone: 'you', onClick() {} }, { label: 'two', onClick() {} }]);
  doc.body.append(b.el);
  await settle();
  try {
    eq(b.el.getBoundingClientRect().height, 52, 'the bar stays 52px');
    insideWindow(doc, b.el, 'the bar');
    const prim = b.el.querySelector('.kit-primary');
    assert(shown(prim) && prim.scrollWidth <= prim.clientWidth, 'the primary is whole');
    assert(shown(b.el.querySelector('.kit-also')), 'the also-open is on the bar');
    assert(!shown(b.el.querySelector('.kit-status')), 'the status, too long for the line, is not on the bar');
    b.moreControl.click();
    const tray = b.el.querySelector('.kit-bar-tray');
    assert(tray.firstElementChild === tray.querySelector('.kit-status') && shown(tray.querySelector('.kit-status')), 'it is first in the tray');
    insideWindow(doc, tray, 'the tray');
    closeTray(doc);
  } finally { fixture().replaceChildren(); }
});

test('dom: the bar above 640px keeps the status and the also-open on its line', async () => {
  const doc = await bandWindow(1280);
  const b = bar({
    brand: { name: 'diazo' }, status: 'synced', sections: [{ id: 'plans', label: 'Plans', count: 7 }],
    primary: { label: 'New plan', run() {} },
  });
  b.setElsewhere([{ label: 'one', onClick() {} }]);
  b.setLive('live');
  doc.body.append(b.el);
  await settle();
  try {
    eq(b.el.getBoundingClientRect().height, 52);
    eq(b.el.hasAttribute('data-fold'), false, 'not folded');
    for (const n of [b.el.querySelector('.kit-status'), b.el.querySelector('.kit-also'), b.moreControl, b.el.querySelector('.kit-primary')]) {
      assert(shown(n), `${n.className} on the bar`);
    }
    const tops = [...b.el.children].filter(shown).map(c => Math.round(c.getBoundingClientRect().top + c.getBoundingClientRect().height / 2));
    eq(new Set(tops).size, 1, 'one line');
  } finally { fixture().replaceChildren(); }
});

// The guide answer on a hosted machine (pageserve's place) and on a device.
const PLACE = current => ({
  workspace: 'luminarymeridian',
  home: 'https://billet.subaud.io/?w=luminarymeridian',
  tools: ['diazo', 'cast', 'galley'].map(name => ({ name, href: `https://${name}.luminarymeridian.billet.subaud.io/`, ...(name === current ? { current: true } : {}) })),
});
const guideAt = data => 'data:application/json,' + encodeURIComponent(JSON.stringify(data));
// A hosted place listing five tools and the workspace's launcher (pageserve's
// place with PAGE_PUBLIC_TOOLS set).
const LAUNCHER = 'https://luminarymeridian.billet.subaud.io/';
const PLACE5 = (current, launcher = { href: LAUNCHER }) => ({
  ...PLACE(current),
  tools: ['diazo', 'cast', 'galley', 'muda', 'casebook'].map(name => ({ name, href: `https://${name}.luminarymeridian.billet.subaud.io/`, ...(name === current ? { current: true } : {}) })),
  launcher,
});
const LISTS = [{ label: 'Plans', href: '/', detail: 'the front page' }, { label: 'Later', href: '/?later' }];
// The brand's ▾ and what its menu holds once opened: each line as
// [kind, text, href, target, aria-current], kind sep, head or item.
const brandMore = b => b.el.querySelector('.kit-bar-brand-more');
const lineText = n => {
  const c = n.cloneNode(true);
  for (const x of c.querySelectorAll('.kit-bar-here, .kit-row-detail')) x.remove();
  return c.textContent;
};
const brandMenu = b => {
  brandMore(b).click();
  const pop = b.el.querySelector('.kit-bar-brand-menu .kit-row-pop');
  assert(pop && !pop.hidden, 'the ▾ opens its menu');
  const lines = [...pop.children].map(n => n.tagName === 'HR' ? ['sep']
    : n.classList.contains('kit-row-head') ? ['head', n.textContent]
      : ['item', lineText(n), n.getAttribute('href'), n.getAttribute('target'), n.getAttribute('aria-current'), n.querySelector('.kit-bar-here')?.textContent ?? null]);
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  return lines;
};
const NOT_ON_BAR = '.kit-bar-ws, .kit-bar-home, .kit-bar-switch';
const tool = (name, current) => ['item', name, `https://${name}.luminarymeridian.billet.subaud.io/`, '_top', current ? 'page' : null, current ? 'here' : null];

test('dom: the hosted bar: the brand links home, its ▾ holds the lists, then the workspace\'s ⌂ and tools with this one marked here', async () => {
  const b = bar({ brand: { name: 'diazo', href: '/' }, lists: LISTS, guideUrl: guideAt({ tool: 'diazo', tools: [], place: PLACE5('diazo') }) });
  fixture().append(b.el);
  try {
    await b.place;
    const brand = b.el.querySelector('.kit-brand');
    assert(!b.el.hidden, 'outside a frame the bar shows');
    eq([brand.tagName, brand.getAttribute('href'), brand.hidden, brand.textContent], ['A', '/', false, 'diazo'], 'the brand is one click home, and stays');
    assert(brand.nextElementSibling.matches('.kit-bar-brand-menu') && brandMore(b), 'its ▾ right after it');
    eq([brandMore(b).textContent, brandMore(b).getAttribute('aria-haspopup')], ['▾', 'menu']);
    eq(b.el.querySelectorAll(NOT_ON_BAR).length, 0, 'no workspace, ⌂ or switch on the bar');
    eq(brandMenu(b), [
      ['item', 'Plans', '/', null, null, null],
      ['item', 'Later', '/?later', null, null, null],
      ['sep'],
      ['item', 'luminarymeridian workspace', 'https://billet.subaud.io/?w=luminarymeridian', '_top', null, null],
      ['item', '⌂ Workspace tools', LAUNCHER, '_top', null, null],
      tool('diazo', true), tool('cast'), tool('galley'), tool('muda'), tool('casebook'),
    ]);
  } finally { fixture().replaceChildren(); }
});

test('dom: the hosted bar on the launcher marks ⌂ here, and a place with no launcher has no ⌂', async () => {
  const on = bar({ brand: { name: 'billet' }, guideUrl: guideAt({ tool: 'billet', tools: [], place: PLACE5(null, { href: LAUNCHER, current: true }) }) });
  fixture().append(on.el);
  try {
    await on.place;
    const lines = brandMenu(on);
    eq(lines[0], ['item', 'luminarymeridian workspace', 'https://billet.subaud.io/?w=luminarymeridian', '_top', null, null], 'no lists: the workspace first, a link to its start page, no line before it');
    eq(lines[1], ['item', '⌂ Workspace tools', LAUNCHER, '_top', 'page', 'here']);
    eq(lines.slice(2).map(l => l[4]), [null, null, null, null, null], 'no tool is here');
  } finally { fixture().replaceChildren(); }
  const b = bar({ brand: { name: 'diazo', href: '/' }, guideUrl: guideAt({ tool: 'diazo', tools: [], place: PLACE('diazo') }) });
  fixture().append(b.el);
  try {
    await b.place;
    eq(brandMenu(b), [['item', 'luminarymeridian workspace', 'https://billet.subaud.io/?w=luminarymeridian', '_top', null, null], tool('diazo', true), tool('cast'), tool('galley')]);
  } finally { fixture().replaceChildren(); }
});

// A person's own machine (pageserve's place with machine set): its name alone,
// its home page, its tools.
const OWN = (current, launcher = {}) => ({
  workspace: 'Court Mini',
  home: '',
  machine: true,
  tools: ['diazo', 'cast'].map((name, i) => ({ name, href: `https://mini.example.ts.net:${8401 + i}/`, ...(name === current ? { current: true } : {}) })),
  launcher: { href: 'https://mini.example.ts.net/', ...launcher },
});

test('dom: on your own machine the ▾ holds the lists, then the machine\'s name alone, ⌂ Home and its tools', async () => {
  const b = bar({ brand: { name: 'diazo', href: '/' }, lists: LISTS, guideUrl: guideAt({ tool: 'diazo', tools: [], place: OWN('diazo') }) });
  fixture().append(b.el);
  try {
    await b.place;
    eq(brandMenu(b).slice(2), [
      ['sep'],
      ['head', 'Court Mini'],
      ['item', '⌂ Home', 'https://mini.example.ts.net/', '_top', null, null],
      ['item', 'diazo', 'https://mini.example.ts.net:8401/', '_top', 'page', 'here'],
      ['item', 'cast', 'https://mini.example.ts.net:8402/', '_top', null, null],
    ]);
  } finally { fixture().replaceChildren(); }
  const on = bar({ brand: { name: 'billet' }, guideUrl: guideAt({ tool: 'billet', tools: [], place: OWN(null, { current: true }) }) });
  fixture().append(on.el);
  try {
    await on.place;
    eq(brandMenu(on)[1], ['item', '⌂ Home', 'https://mini.example.ts.net/', '_top', 'page', 'here'], 'the home page marks ⌂ Home here');
  } finally { fixture().replaceChildren(); }
});

// Inside cast's split page a tool's page is a frame, and the split's own bar
// is the only bar: the framed bar is hidden whole, and the page's grid keeps
// no empty row for it, in the kit's layout (bar, columns) and in a tool's own
// rows after the bar (diazo's: bar, band, a strip, columns).
const framedBar = async (rows) => {
  const win = document.createElement('iframe');
  win.style.cssText = 'width:1280px; height:300px; border:0; display:block';
  win.src = '/framedbar.html?' + new URLSearchParams({ guide: guideAt({ tool: 'diazo', tools: [], place: PLACE5('diazo') }), rows });
  fixture().append(win);
  const end = Date.now() + 3000;
  while (!win.contentWindow?.barDone) {
    assert(Date.now() < end, 'the framed bar never drew its place');
    await new Promise(r => setTimeout(r, 20));
  }
  return win.contentDocument;
};

test('dom: inside a frame the bar is hidden and leaves no row', async () => {
  try {
    const doc = await framedBar('');
    const el = doc.querySelector('.kit-bar');
    assert(el.hidden, 'the framed header is hidden');
    eq(el.getBoundingClientRect().height, 0, 'it takes no height');
    assert(!el.querySelector('.kit-bar-brand-more'), 'no ▾ either');
    const col = doc.getElementById('col').getBoundingClientRect();
    eq([col.top, col.height], [0, 300], 'the columns start at the top and fill the frame');
  } finally { fixture().replaceChildren(); }
  try {
    const doc = await framedBar('4');
    eq(doc.getElementById('first').getBoundingClientRect().top, 0, 'the band is first');
    const col = doc.getElementById('col').getBoundingClientRect();
    eq([col.top, col.height], [40, 260], 'the columns under it fill the rest');
  } finally { fixture().replaceChildren(); }
});

test('dom: a device\'s bar: the ▾ holds only the lists, and with none there is no ▾', async () => {
  for (const url of [guideAt({ tool: 'diazo', tools: [] }), 'data:application/json,not json']) {
    const b = bar({ brand: { name: 'diazo' }, guideUrl: url });
    fixture().append(b.el);
    try {
      await b.place;
      await b.beta;
      eq(b.el.querySelectorAll(NOT_ON_BAR).length, 0, 'no workspace, ⌂ or switch');
      assert(!brandMore(b), 'no lists, no place: no ▾');
      assert(!b.el.querySelector('.kit-brand').hidden, 'the brand shows');
    } finally { fixture().replaceChildren(); }
    const l = bar({ brand: { name: 'diazo', href: '/' }, lists: LISTS, guideUrl: url });
    fixture().append(l.el);
    try {
      await l.place;
      eq(brandMenu(l), [['item', 'Plans', '/', null, null, null], ['item', 'Later', '/?later', null, null, null]], 'only the lists');
      const pop = l.el.querySelector('.kit-bar-brand-menu .kit-row-pop');
      brandMore(l).click();
      eq(pop.querySelector('[role="menuitem"] .kit-row-detail').textContent, 'the front page', 'a list\'s detail is its muted line');
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    } finally { fixture().replaceChildren(); }
  }
});

test('dom: the bar asks the guide once for the beta mark and the place', async () => {
  const real = window.fetch;
  const asked = [];
  window.fetch = async url => { asked.push(url); return new Response(JSON.stringify({ tool: 'galley', tools: [{ name: 'galley', beta: true }], place: PLACE('galley') })); };
  try {
    const b = bar({ brand: { name: 'galley' } });
    fixture().append(b.el);
    await Promise.all([b.beta, b.place]);
    (await b.asks).stop(); // the hosted bar's ask listener (asks.test.js)
    eq(asked.filter(u => u !== '/_billet/asks'), ['/api/kit/guide'], 'one fetch, of the default guide');
    assert(b.el.querySelector('.kit-brand').textContent.endsWith(' · beta'), 'the beta mark');
    eq(brandMenu(b).map(l => l[1]), ['luminarymeridian workspace', 'diazo', 'cast', 'galley'], 'and the tools, from the same answer');
  } finally {
    window.fetch = real;
    fixture().replaceChildren();
  }
});

test('dom: the hosted bar on a phone: the brand and its ▾ stay on the bar, nothing past the edge', async () => {
  const doc = await bandWindow(390);
  const b = bar({
    brand: { name: 'diazo', href: '/' }, lists: LISTS,
    sections: [{ id: 'plans', label: 'Plans', count: 7 }],
    active: 'plans', primary: { label: 'New plan', run() {} },
    guideUrl: guideAt({ tool: 'diazo', tools: [], place: PLACE5('diazo') }),
  });
  doc.body.append(b.el);
  try {
    await b.place;
    eq(b.el.getBoundingClientRect().height, 52, 'the bar stays 52px');
    for (const n of [b.el.querySelector('.kit-brand'), brandMore(b), b.el.querySelector('.kit-primary')]) {
      assert(shown(n) && b.el.contains(n), `${n.className} is on the bar`);
    }
    insideWindow(doc, b.el, 'the bar');
  } finally { fixture().replaceChildren(); }
});

// Every element of the band ends inside its content box.
function insideBand(b, what) {
  const edge = contentRight(b);
  for (const n of b.el.querySelectorAll('*')) {
    const r = n.getBoundingClientRect();
    if (!r.width) continue;
    assert(r.right <= edge + 0.5, `${what}: ${n.className || n.tagName} ends at ${r.right}, past ${edge}`);
  }
}
const whole = el => el.scrollWidth <= el.clientWidth;
// 204px in the kit's 18px bold sans on macOS; other fonts differ, so the
// tests assert the order things give way in, never the font's widths: the
// title may be cut only once beside is gone and the search is at its floor.
const TITLE30 = 'fix: lint the kit in its tests';
function titleLast(b, beside, what) {
  const t = b.el.querySelector('.kit-band-title');
  const sw = b.search.getBoundingClientRect().width;
  assert(sw >= 96, `${what}: the search keeps its 96px floor (${sw})`);
  if (whole(t)) return;
  assert(sw < 96.5 && (!beside || beside.getBoundingClientRect().width < 1),
    `${what}: the title is cut (${t.clientWidth} of ${t.scrollWidth}) while the search is ${sw}px and beside ${beside && beside.getBoundingClientRect().width}px`);
}

test('dom: band on a phone: a 30-character title stays whole, beside gives way, the search keeps 96px, a lone end fold is its item\'s button', async () => {
  const doc = await bandWindow(390);
  eq(TITLE30.length, 30);
  const hist = h('button', { class: 'kit-ctl', type: 'button' }, 'History');
  const beside = h('span', null, 'whole suite · 412 tests · 371 cut');
  const b = band({
    title: TITLE30, beside: [beside],
    search: { placeholder: 'Search tests' },
    fold: [{ node: hist, item: { label: 'History', action: 'history', run() {} }, at: 'end' }],
  });
  doc.body.append(b.el);
  titleLast(b, beside, '390');
  eq(cs(beside).textOverflow, 'ellipsis', 'beside gives way with an ellipsis');
  assert(!shown(hist) && loneBtn(b)?.textContent === 'History', 'the end fold is its item\'s button, a ⋯ holding one entry');
  insideBand(b, '390');
  eq(b.el.getBoundingClientRect().height, 104);
});

test('dom: band on a phone: a badge moved under the title holds its words, and a plain pill there is words alone', async () => {
  const doc = await bandWindow(390);
  const facts = h('span', { class: 'kit-meta' }, 'c9g.xlarge · 4 vCPU · 8 GiB · tools updated 2 h ago');
  for (const [words, tone] of [['running', 'ok'], ['starting servers', 'agent'], ['old setup', 'you'], ['stopped', undefined]]) {
    const state = badge(words, tone);
    const b = band({ title: 'baruku', beside: [state, facts], under: [stages(3)] });
    doc.body.replaceChildren(b.el);
    await new Promise(r => setTimeout(r, 0));
    const sub = b.el.querySelector('.kit-band-sub');
    assert(sub?.contains(state), `${words}: it is on the line under the title`);
    const range = doc.createRange();
    range.selectNodeContents(state);
    const text = range.getBoundingClientRect(), r = state.getBoundingClientRect(), line = sub.getBoundingClientRect();
    assert(text.left >= r.left + 6 && text.right <= r.right - 6, `${words}: room beside its words (${text.left}-${text.right} in ${r.left}-${r.right})`);
    assert(text.top >= r.top && text.bottom <= r.bottom, `${words}: its words inside it (${text.top}-${text.bottom} in ${r.top}-${r.bottom})`);
    assert(r.top >= line.top && r.bottom <= line.bottom, `${words}: the line doesn't cut it (${r.top}-${r.bottom} in ${line.top}-${line.bottom})`);
    eq(b.el.getBoundingClientRect().height, 104, words);
    assert(b.el.scrollHeight <= b.el.clientHeight, `${words}: the band holds its three lines`);
  }
  const pill = h('span', { class: 'kit-pill' }, 'this device');
  doc.body.replaceChildren(band({ title: 'Layers', beside: [pill, facts] }).el);
  await new Promise(r => setTimeout(r, 0));
  eq([cs(pill).height, cs(pill).paddingLeft, cs(pill).backgroundColor], ['16px', '0px', 'rgba(0, 0, 0, 0)']);
});

test('dom: band on a phone: a plain end action stays whole, and the title gives way only after the search', async () => {
  const doc = await bandWindow(390);
  const open = h('button', { class: 'kit-ctl', type: 'button' }, 'Open');
  const beside = h('span', null, 'running');
  const b = band({ title: TITLE30, beside: [beside], end: [open], search: { placeholder: 'Search tests' } });
  doc.body.append(b.el);
  assert(whole(open), 'the action is whole');
  titleLast(b, beside, 'with an end action');
  insideBand(b, 'with an end action');
});

test('dom: band on a phone: a title too long for the line alone is the last to shrink', async () => {
  const doc = await bandWindow(390);
  const b = band({ title: 'subaud-tools/tools-workspace@docs/private-authed-tools-spec', beside: [h('span', null, '3 of 626')], search: { placeholder: 'Search' } });
  doc.body.append(b.el);
  const t = b.el.querySelector('.kit-band-title');
  assert(!whole(t) && t.getBoundingClientRect().width > 150, `it shrinks, keeping the rest of the line (${t.getBoundingClientRect().width})`);
  eq(getComputedStyle(t).textOverflow, 'ellipsis');
  assert(b.search.getBoundingClientRect().width >= 96, 'the search keeps its floor');
  insideBand(b, 'a long title');
});

test('dom: band search is 240px wide when there is room', async () => {
  const doc = await bandWindow(1655);
  for (const o of [{}, { beside: [h('span', null, '290 plans')] }, { end: [h('button', { class: 'kit-ctl', type: 'button' }, 'Open')], menu: [{ label: 'Delete', run() {} }] }]) {
    const b = band({ title: 'Plans', search: { placeholder: 'Search plans' }, ...o });
    doc.body.replaceChildren(b.el);
    eq(b.search.getBoundingClientRect().width, 240, JSON.stringify(Object.keys(o)));
  }
});

test('dom: band fold entries at the end sit in the title line\'s end place on a wide page, in the ⋯ on a phone', async () => {
  for (const w of [1655, 390]) {
    const doc = await bandWindow(w);
    const hist = h('button', { class: 'kit-ctl', type: 'button' }, 'History');
    const model = h('span', { class: 'kit-pill' }, 'opus');
    const b = band({
      title: 'way-of-working.md', search: { placeholder: 'Search' },
      fold: [{ node: model, item: { label: 'Model', action: 'model', run() {} } }, { node: hist, item: { label: 'History', action: 'history', run() {} }, at: 'end' }],
    });
    doc.body.append(b.el);
    const items = () => [...b.el.querySelectorAll('[role="menuitem"]')].filter(i => doc.defaultView.getComputedStyle(i).display !== 'none').map(i => i.dataset.action);
    if (w === 1655) {
      assert(hist.closest('.kit-band-end') && shown(hist), 'History is in the end place');
      assert(!model.closest('.kit-band-end'), 'a fold with no at stays beside the title');
      assert(hist.compareDocumentPosition(b.search) & Node.DOCUMENT_POSITION_FOLLOWING, 'before the search');
      assert(hist.getBoundingClientRect().left > model.getBoundingClientRect().right + 400, 'at the line\'s right end');
      const more = b.el.querySelector('.kit-band-more');
      assert(!more || !shown(more), 'no ⋯ on a wide page with no menu');
    } else {
      eq([shown(hist), shown(model)], [false, false], 'hidden on a phone');
      assert(shown(b.el.querySelector('.kit-band-more .kit-row-more')), 'the ⋯ shows');
      eq(items(), ['model', 'history'], 'their items in the ⋯');
      insideBand(b, '390');
    }
  }
});

test('dom: band with an end fold first keeps the search and ⋯ at the right edge, on a phone and a wide page', async () => {
  for (const w of [390, 1655]) {
    const doc = await bandWindow(w);
    const b = band({
      title: 'Doc', search: { placeholder: 'Search' }, menu: PARK,
      fold: [{ node: h('button', { class: 'kit-ctl', type: 'button' }, 'History'), item: { label: 'History', run() {} }, at: 'end' }],
    });
    doc.body.append(b.el);
    const more = b.el.querySelector('.kit-band-more .kit-row-more');
    assert(Math.abs(more.getBoundingClientRect().right - contentRight(b)) < 1, `${w}: the ⋯ ends at the right padding (${more.getBoundingClientRect().right} vs ${contentRight(b)})`);
    const gap = more.getBoundingClientRect().left - b.search.getBoundingClientRect().right;
    assert(gap > 0 && gap < 12, `${w}: the search ends just before the ⋯ (${gap})`);
  }
});

// The give-way order on a wide page, in fixed widths so no font decides it:
// a 610px title (the galley plan's) and a 600px fold of four controls that
// never shrink (diazo's session controls).
// fixedBox is w px wide in every font: its label is clipped inside it, so a
// font that sets the label wider (CI's Linux fonts) never widens what holds
// it. longTitle's label is longer than 610px in any font, so every machine
// runs the case CI does.
const fixedBox = (w, label, cls = '') => h('span', { class: cls, style: `display:inline-block; box-sizing:border-box; width:${w}px; overflow:hidden; white-space:nowrap; vertical-align:middle` }, label);
const longTitle = () => fixedBox(610, 'galley: Share fails after Approve, and some approved reviews won\'t open, and more words past its box');
const controls = () => [140, 140, 140, 144].map((w, i) => fixedBox(w, `ctl${i}`, 'kit-ctl'));
const foldOf = (ctls, at) => ctls.map((n, i) => ({ node: n, item: { label: `ctl${i}`, action: `ctl${i}`, run() {} }, ...(at ? { at } : {}) }));
// The band as a tool draws it: made, then put on the page. The test browser
// draws no frames, so its ResizeObserver never delivers; the band hears its
// window's resize too (resized fires it as a real window would).
const onPage = (doc, title, o) => {
  const b = band({ title, ...o });
  doc.body.append(b.el);
  return b;
};
const PARK = [{ label: 'Park…', action: 'park', run() {} }, { label: 'Rename', action: 'rename', run() {} }];
const menuShown = b => [...b.el.querySelectorAll('[role="menuitem"]')].filter(i => i.ownerDocument.defaultView.getComputedStyle(i).display !== 'none').map(i => i.dataset.action);
const folded = b => b.el.classList.contains('kit-band-folded');
const titleW = b => b.el.querySelector('.kit-band-title').getBoundingClientRect().width;

test('dom: band with a long title folds its fold into the ⋯ when the title would go under 320px, and not before', async () => {
  for (const w of [900, 1100]) {
    const doc = await bandWindow(w);
    const ctls = controls();
    const b = onPage(doc, longTitle(), { beside: [fixedBox(200, 'tools-workspace · galley · feature')], fold: foldOf(ctls), menu: PARK });
    await resized(doc, w);
    const t = b.el.querySelector('.kit-band-title');
    eq(b.el.getBoundingClientRect().height, 104, `${w}: still 104px`);
    insideBand(b, `${w}`);
    if (w === 900) {
      assert(folded(b), '900: folded');
      eq(ctls.map(shown), [false, false, false, false], '900: the fold is hidden');
      assert(shown(b.el.querySelector('.kit-band-more .kit-row-more')), '900: the ⋯ shows');
      eq(menuShown(b), ['ctl0', 'ctl1', 'ctl2', 'ctl3', 'park', 'rename'], '900: the fold\'s items first in the ⋯');
      assert(whole(t), `900: the title whole (${titleW(b)})`);
    } else {
      assert(!folded(b), '1100: not folded');
      assert(ctls.every(shown), '1100: the controls on the line');
      assert(!whole(t) && titleW(b) >= 320, `1100: the title cut, no shorter than 320px (${titleW(b)})`);
      eq(menuShown(b), ['park', 'rename'], '1100: only the tool\'s menu in the ⋯');
    }
  }
});

test('dom: band at 1440 gives way beside the title first and keeps every control whole left of the ⋯', async () => {
  const doc = await bandWindow(1440);
  const ctls = controls();
  const place = fixedBox(300, 'tools-workspace · galley · feature');
  const b = onPage(doc, longTitle(), { beside: [place], fold: foldOf(ctls), menu: PARK });
  await resized(doc, 1440);
  assert(!folded(b), 'not folded');
  const more = b.el.querySelector('.kit-band-more .kit-row-more').getBoundingClientRect();
  assert(place.getBoundingClientRect().width < 300, `the place gave way (${place.getBoundingClientRect().width})`);
  for (const c of ctls) {
    eq(c.getBoundingClientRect().width, c === ctls[3] ? 144 : 140, 'each control whole');
    assert(c.getBoundingClientRect().right <= more.left, 'left of the ⋯');
  }
  assert(whole(b.el.querySelector('.kit-band-title')) && titleW(b) >= 320, `the title whole (${titleW(b)})`);
  insideBand(b, '1440');
});

test('dom: band with a short title keeps its fold on the line where a long title folds it', async () => {
  const doc = await bandWindow(900);
  const ctls = controls();
  const b = onPage(doc, fixedBox(150, 'Short plan'), { fold: foldOf(ctls), menu: PARK });
  await resized(doc, 900);
  assert(!folded(b), 'not folded');
  assert(ctls.every(shown), 'the controls on the line');
  assert(whole(b.el.querySelector('.kit-band-title')), 'the title whole');
  insideBand(b, 'short title');
  b.setTitle(longTitle());
  assert(folded(b), 'a long title set on it folds it at once');
  b.setTitle(fixedBox(150, 'Short plan'));
  assert(!folded(b) && ctls.every(shown), 'and a short one unfolds it');
});

test('dom: band fold entry with shrink gives way after beside and before the title', async () => {
  for (const w of [1440, 1200]) {
    const doc = await bandWindow(w);
    const place = fixedBox(200, 'tools-workspace · galley · feature');
    const agent = fixedBox(300, 'The agent is working: testing whether a background tab lets go');
    const ctls = controls();
    const b = onPage(doc, longTitle(), { beside: [place], fold: [{ node: agent, shrink: true }, ...foldOf(ctls)], menu: PARK });
    await resized(doc, w);
    assert(!folded(b), `${w}: not folded`);
    assert(place.getBoundingClientRect().width < 0.5, `${w}: beside gave way first (${place.getBoundingClientRect().width})`);
    assert(ctls.every(c => c.getBoundingClientRect().width >= 140), `${w}: the controls whole`);
    insideBand(b, `${w}`);
    if (w === 1440) {
      const aw = agent.getBoundingClientRect().width;
      assert(aw > 50 && aw < 300, `1440: the agent's line gives way (${aw})`);
      assert(whole(b.el.querySelector('.kit-band-title')), `1440: the title has lost nothing (${titleW(b)})`);
      eq(getComputedStyle(agent).textOverflow, 'ellipsis', 'with an ellipsis');
    } else {
      assert(agent.getBoundingClientRect().width < 0.5, `1200: the agent's line is gone (${agent.getBoundingClientRect().width})`);
      assert(titleW(b) >= 320 && titleW(b) < 610, `1200: then the title (${titleW(b)})`);
    }
  }
});

test('dom: band folds and unfolds as its window narrows and widens, at one height', async () => {
  const doc = await bandWindow(1440);
  const ctls = controls();
  const b = onPage(doc, longTitle(), { fold: foldOf(ctls), menu: PARK });
  for (const [w, want] of [[1440, false], [900, true], [1440, false], [900, true], [1440, false]]) {
    await resized(doc, w);
    eq(folded(b), want, `${w}: folded ${want}`);
    eq(ctls.every(shown), !want, `${w}: the controls ${want ? 'hidden' : 'shown'}`);
    eq(b.el.getBoundingClientRect().height, 104, `${w}: 104px`);
    insideBand(b, `${w}`);
  }
});

test('dom: band end fold folds into the ⋯ the same way', async () => {
  for (const w of [900, 1440]) {
    const doc = await bandWindow(w);
    const ctls = controls();
    const b = onPage(doc, longTitle(), { fold: foldOf(ctls, 'end') });
    await resized(doc, w);
    const more = b.el.querySelector('.kit-band-more .kit-row-more');
    insideBand(b, `${w}`);
    if (w === 900) {
      assert(folded(b), '900: folded');
      eq(ctls.map(shown), [false, false, false, false], '900: the end fold hidden');
      assert(shown(more), '900: a ⋯ of the fold\'s items shows');
      eq(menuShown(b), ['ctl0', 'ctl1', 'ctl2', 'ctl3']);
      assert(Math.abs(more.getBoundingClientRect().right - contentRight(b)) < 1, '900: the ⋯ at the right edge');
    } else {
      assert(!folded(b), '1440: not folded');
      assert(ctls.every(shown), '1440: the end fold on the line');
      assert(!shown(more), '1440: no ⋯');
      assert(Math.abs(ctls[3].getBoundingClientRect().right - contentRight(b)) < 1, '1440: at the right edge');
    }
  }
});

test('dom: band leaves no observer or resize listener behind when replaced, even before it is watched', async () => {
  const doc = await bandWindow(1440);
  const win = doc.defaultView;
  const observing = new Set(), hearing = new Set();
  const RO = win.ResizeObserver;
  win.ResizeObserver = class extends RO {
    observe(t) { observing.add(this); super.observe(t); }
    disconnect() { observing.delete(this); super.disconnect(); }
  };
  const add = win.addEventListener, remove = win.removeEventListener;
  win.addEventListener = function (t, f, o) { if (t === 'resize') hearing.add(f); return add.call(this, t, f, o); };
  win.removeEventListener = function (t, f, o) { if (t === 'resize') hearing.delete(f); return remove.call(this, t, f, o); };
  const make = () => band({ title: longTitle(), fold: foldOf(controls()), menu: PARK });
  try {
    for (let i = 0; i < 4; i++) {
      // made and replaced in one task, before its watch is bound
      doc.body.replaceChildren(make().el);
      doc.body.replaceChildren(make().el);
      await new Promise(r => setTimeout(r, 10));
      // and replaced a task later, once watched
      doc.body.replaceChildren(make().el);
      await new Promise(r => setTimeout(r, 10));
    }
    await resized(doc, 1440);
    eq([observing.size, hearing.size], [1, 1], 'only the band on the page watches');
    doc.body.replaceChildren();
    await resized(doc, 1440);
    eq([observing.size, hearing.size], [0, 0], 'and none once it is gone');
  } finally {
    win.ResizeObserver = RO;
    win.addEventListener = add;
    win.removeEventListener = remove;
  }
});

test('dom: band folds when a control comes into a fold node with no setter', async () => {
  const doc = await bandWindow(1060);
  const group = h('span', { style: 'display:inline-flex; gap:8px' }, fixedBox(140, 'Open in Terminal'));
  const b = onPage(doc, longTitle(), { fold: [{ node: group }, ...foldOf(controls().slice(1))], menu: PARK });
  await resized(doc, 1060);
  assert(!folded(b) && titleW(b) >= 320, `it fits unfolded to start with (${titleW(b)})`);
  group.append(h('button', { type: 'button', style: 'box-sizing:border-box; width:70px' }, 'Cancel'));
  await new Promise(r => setTimeout(r, 50));
  assert(folded(b), `folded once Cancel came (${titleW(b)})`);
  group.lastChild.remove();
  await new Promise(r => setTimeout(r, 50));
  assert(!folded(b) && titleW(b) >= 320, `unfolded once it went (${titleW(b)})`);
});

test('dom: band setters keep an end fold in its place', () => {
  const b = band({ title: 'A doc', end: [h('button', { type: 'button' }, 'Open')], search: { placeholder: 'Find' } });
  b.setFold([{ node: h('span', null, 'History'), at: 'end' }, { node: h('span', null, 'opus') }]);
  b.setMenu([{ label: 'Delete', run() {} }]);
  b.setBeside([h('span', null, 'building')]);
  eq([...b.el.querySelector('.kit-band-line').children].map(c => c.className || c.tagName), ['kit-band-title', 'SPAN', 'kit-band-fold', 'kit-band-end']);
  eq([...b.el.querySelector('.kit-band-end').children].map(c => c.className || c.tagName), ['kit-band-fold kit-band-fold-end', 'BUTTON', 'kit-input kit-band-search', 'kit-band-more']);
  b.setFold(null);
  eq([...b.el.querySelector('.kit-band-end').children].map(c => c.className || c.tagName), ['BUTTON', 'kit-input kit-band-search', 'kit-band-more']);
});

test('dom: the band\'s ⋯ has the kit\'s bordered control look', async () => {
  const doc = await bandWindow(1655);
  const b = band({ title: 'A plan', menu: PARK });
  doc.body.append(b.el);
  const st = doc.defaultView.getComputedStyle(b.el.querySelector('.kit-band-more .kit-row-more'));
  const ctl = doc.body.appendChild(h('button', { class: 'kit-ctl', type: 'button' }, 'x'));
  const cst = doc.defaultView.getComputedStyle(ctl);
  eq([st.borderTopWidth, st.borderTopStyle, st.borderTopColor, st.borderTopLeftRadius], [cst.borderTopWidth, cst.borderTopStyle, cst.borderTopColor, cst.borderTopLeftRadius]);
  eq(st.height, '28px');
});

test('dom: a long email beside the title shrinks on a phone and the title stays', () => {
  const fx = fixture();
  fx.style.width = '390px';
  try {
    const email = 'a-very-long-address-for-a-phone-check@someone-example.org.uk';
    eq(email.length, 60);
    const b = band({ title: 'Account', beside: [h('span', { class: 'kit-band-sub' }, email)] });
    fx.append(b.el);
    const edge = b.el.getBoundingClientRect().right - parseFloat(cs(b.el).paddingRight);
    const title = b.el.querySelector('.kit-band-title');
    const beside = b.el.querySelector('.kit-band-sub');
    eq(title.scrollWidth <= title.clientWidth, true, 'the title is shown whole');
    assert(beside.getBoundingClientRect().right <= edge + 0.5, `the email ends inside the band (${beside.getBoundingClientRect().right} > ${edge})`);
    eq(cs(beside).textOverflow, 'ellipsis', 'with an ellipsis');
  } finally { fx.style.width = ''; fx.replaceChildren(); }
});

test('dom: cardLine draws its words, its meta and its actions', () => {
  const ran = [];
  const l = cardLine({
    main: 'iCloud Keychain',
    meta: 'added 4 Nov',
    actions: [{ label: 'Rename', run: () => ran.push('rename') }, { label: 'Remove', danger: true, title: 'Remove iCloud Keychain', run: () => ran.push('remove') }],
  });
  eq([l.tagName, l.className], ['DIV', 'kit-card-line']);
  eq([...l.children].map(c => c.className), ['kit-card-line-main', 'kit-card-line-side']);
  eq(l.firstChild.textContent, 'iCloud Keychain');
  const side = l.lastChild;
  eq(side.textContent, 'added 4 Nov · Rename · Remove');
  eq(side.querySelector('.kit-card-line-meta').textContent, 'added 4 Nov');
  const acts = [...side.querySelectorAll('button')];
  eq(acts.map(b => [b.className, b.type, b.textContent]), [['kit-label-link kit-card-line-act', 'button', 'Rename'], ['kit-label-link kit-card-line-act danger', 'button', 'Remove']]);
  eq(acts[1].getAttribute('aria-label'), 'Remove iCloud Keychain');
  acts[1].click();
  eq(ran, ['remove']);
});

test('dom: cardLine omits what it is not given', () => {
  eq(cardLine({ main: 'Code by email' }).outerHTML, '<div class="kit-card-line"><span class="kit-card-line-main">Code by email</span></div>');
  const metaOnly = cardLine({ main: 'Code by email', meta: 'always on' });
  eq(metaOnly.lastChild.innerHTML, '<small class="kit-card-line-meta">always on</small>');
  const actsOnly = cardLine({ main: 'x', actions: [{ label: 'Remove', disabled: true }] });
  eq(actsOnly.lastChild.textContent, 'Remove');
  assert(actsOnly.querySelector('button').disabled, 'a disabled action');
});

test('dom: cardLines in a card: a rule between them, its words and meta in the kit\'s type', () => {
  const c = card({ head: 'How you sign in', body: [cardLine({ main: 'iCloud Keychain', meta: 'added 4 Nov' }), cardLine({ main: 'Code by email', meta: 'always on', actions: [{ label: 'Remove', danger: true }] })] });
  fixture().append(c);
  const [a, b] = c.querySelectorAll('.kit-card-line');
  eq([cs(a).borderTopStyle, cs(a).paddingTop, cs(b).borderTopStyle, cs(b).borderTopWidth, cs(b).paddingTop, cs(b).paddingBottom], ['none', '0px', 'solid', '1px', '9px', '0px']);
  eq([cs(a).fontSize, cs(a.querySelector('.kit-card-line-meta')).fontSize], ['14.5px', '12px']);
  const ar = a.firstChild.getBoundingClientRect(), mr = a.lastChild.getBoundingClientRect();
  assert(ar.left < mr.left && Math.abs(mr.right - a.getBoundingClientRect().right) < 1, 'words left, meta right');
  const token = name => { const p = h('span', { style: `color: var(${name})` }); c.append(p); const col = cs(p).color; p.remove(); return col; };
  eq(cs(b.querySelector('.danger')).color, token('--kit-danger'));
});

test('dom: a long cardLine description wraps inside a narrow row', () => {
  const row = cardLine({ main: 'Kinds of work · the kinds New… offers', meta: "your layers' packages: each kind is a package in Everything" });
  const c = card({ head: 'Kept elsewhere', body: [row] });
  c.style.width = '262px'; // 228px after padding and borders
  fixture().append(c);
  const bounds = row.getBoundingClientRect();
  const range = document.createRange();
  range.selectNodeContents(row.querySelector('.kit-card-line-meta'));
  const lines = [...range.getClientRects()];
  assert(lines.some(r => r.top > lines[0].top), 'the description wraps');
  assert(lines.every(r => r.left >= bounds.left && r.right <= bounds.right && r.top >= bounds.top && r.bottom <= bounds.bottom), 'every line fits inside the row');
});

test('dom: a hidden cardLine, and a hidden action on one, take no space', () => {
  const fx = fixture();
  try {
    const row = cardLine({ main: 'x', actions: [{ label: '☆', run() {} }] });
    fx.append(row);
    const act = row.querySelector('.kit-card-line-act');
    act.hidden = true;
    eq(cs(act).display, 'none', 'a hidden action');
    row.hidden = true;
    eq(cs(row).display, 'none', 'a hidden line');
    eq(row.getBoundingClientRect().height, 0, 'no height');
  } finally { fx.replaceChildren(); }
});

test('dom: cardLine is as it was, and an action\'s data lands as data-* on its button', () => {
  const l = cardLine({ main: 'iCloud Keychain', meta: 'added 4 Nov', actions: [{ label: 'Rename' }, { label: 'Remove', danger: true, disabled: true, title: 'Remove iCloud Keychain' }] });
  eq(l.outerHTML, '<div class="kit-card-line"><span class="kit-card-line-main">iCloud Keychain</span><span class="kit-card-line-side">'
    + '<small class="kit-card-line-meta">added 4 Nov</small> · <button class="kit-label-link kit-card-line-act" type="button">Rename</button>'
    + ' · <button class="kit-label-link kit-card-line-act danger" type="button" disabled="" aria-label="Remove iCloud Keychain">Remove</button></span></div>');
  const d = cardLine({ main: 'x', actions: [{ label: 'Reset', data: { action: 'clear-setting', settingPath: 'a.b' } }] }).querySelector('button');
  eq([d.dataset.action, d.getAttribute('data-setting-path')], ['clear-setting', 'a.b']);
});

test('dom: settingLine draws its name, hint, control, meta and actions', () => {
  const ran = [];
  const input = h('input', { class: 'kit-input', type: 'text' });
  const l = settingLine({
    name: 'An older version', hint: '· by its full name', control: h('div', null, input, h('button', { type: 'button' }, 'Add')),
    meta: 'changed here', actions: [{ label: 'Reset', title: 'Reset an older version', data: { action: 'clear-setting' }, run: () => ran.push('reset') }],
  });
  eq([l.tagName, l.className], ['DIV', 'kit-card-line kit-setting-line with-control']);
  eq([...l.children].map(c => [c.tagName, c.className]), [['SPAN', 'kit-setting-line-name'], ['SPAN', 'kit-setting-line-control'], ['SPAN', 'kit-card-line-side kit-setting-line-side']]);
  const name = l.firstChild;
  eq([...name.children].map(c => [c.tagName, c.className, c.textContent]), [['SPAN', 'kit-setting-line-label', 'An older version'], ['SMALL', 'kit-setting-line-hint', ' · by its full name']]);
  eq(name.title, 'An older version · by its full name');
  const side = l.lastChild;
  eq([...side.children].map(c => [c.tagName, c.className]), [['SMALL', 'kit-card-line-meta'], ['SPAN', 'kit-setting-line-acts']]);
  eq([side.textContent, side.firstChild.title], ['changed here · Reset', 'changed here']);
  const act = side.querySelector('button');
  eq([act.className, act.type, act.getAttribute('aria-label'), act.dataset.action], ['kit-label-link kit-card-line-act', 'button', 'Reset an older version', 'clear-setting']);
  act.click();
  eq(ran, ['reset']);
  const bare = settingLine({ name: 'scratch' });
  eq(bare.outerHTML, '<div class="kit-card-line kit-setting-line"><span class="kit-setting-line-name" title="scratch"><span class="kit-setting-line-label">scratch</span></span></div>');
  eq(settingLine({ name: 'x', actions: [{ label: 'All' }, { label: 'None' }] }).lastChild.textContent, 'All · None');
  eq(settingLine({ name: 'x', meta: h('b', null, 'in your settings file') }).querySelector('.kit-card-line-meta').title, 'in your settings file');
});

test('dom: settingLine names a control that has no label of its own, and leaves one that has', () => {
  const named = el => (el.getAttribute('aria-labelledby') || '').split(' ').filter(Boolean).map(id => el.ownerDocument.getElementById(id)?.textContent).join(' ');
  const input = h('input', { class: 'kit-input', type: 'text' });
  const add = h('button', { type: 'button' }, 'Add');
  const a = settingLine({ name: 'An older version', hint: '· full name', control: h('div', null, input, add) });
  const lone = h('input', { type: 'text' });
  const b = settingLine({ name: 'Height', id: 'pane-height', control: lone });
  const pick = pickField({ label: 'Agent', labelHidden: true, choices: [{ value: 'pi', label: 'pi' }] });
  const c = settingLine({ name: 'Agent', control: pick.el });
  const chips = chipPick({ label: 'Sidebar', labelHidden: true, chips: [{ value: 'on', label: 'on' }], chosen: ['on'], onToggle() {} });
  const d = settingLine({ name: 'Sidebar', control: chips });
  const group = h('div', { role: 'group' }, h('button', { type: 'button' }, 'on'), h('button', { type: 'button' }, 'off'));
  const e = settingLine({ name: 'Open in', control: group });
  const said = h('input', { type: 'text', 'aria-label': 'Its own' });
  const f = settingLine({ name: 'Other', control: said });
  const g = settingLine({ name: 'Words', control: 'none saved' });
  fixture().append(a, b, c, d, e, f, g);
  eq([named(input), add.hasAttribute('aria-labelledby')], ['An older version', false], 'the one input, by the name without its hint');
  eq([named(lone), b.querySelector('.kit-setting-line-label').id], ['Height', 'pane-height'], 'the given id ties them');
  eq([pick.button.hasAttribute('aria-labelledby'), pick.el.hasAttribute('aria-labelledby'), pick.button.labels[0].textContent], [false, false, 'Agent'], 'a dropdown keeps its own label');
  eq(named(chips), 'Sidebar', 'chips keep their own label');
  eq(chips.getAttribute('aria-labelledby'), chips.querySelector('.kit-field-label').id);
  eq(named(group), 'Open in', 'a group with no name takes the setting\'s');
  eq(said.hasAttribute('aria-labelledby'), false, 'a control that names itself is left');
  eq(g.querySelector('.kit-setting-line-label').id, '', 'no id when nothing is tied');
  fixture().replaceChildren();
});

// settingWindow is a window w wide with a card of lines in it, as a tool's page
// draws them: the kit's narrow layout follows the window's width.
async function settingWindow(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:900px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0;height:auto}.add{display:flex;gap:8px;align-items:center}.add>input{flex:1 1 0;min-width:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  const doc = win.contentDocument;
  const put = lines => {
    const c = card({ head: 'New sessions', body: h('div', null, lines) });
    c.style.margin = '16px';
    doc.body.replaceChildren(c);
    return c;
  };
  return { doc, put };
}

const SETTING_CONTROLS = {
  dropdown: () => pickField({ label: 'Agent', labelHidden: true, choices: [{ value: 'cc', label: 'Claude Code' }, { value: 'pi', label: 'pi' }] }).el,
  chips: () => chipPick({ label: 'Sidebar', labelHidden: true, chips: [{ value: 'on', label: 'on' }, { value: 'off', label: 'off' }], chosen: ['off'], onToggle() {} }),
  input: () => h('div', { class: 'add' }, h('input', { class: 'kit-input mono', type: 'text', placeholder: 'e.g. claude-opus-4-8' }), h('button', { class: 'kit-btn', type: 'button' }, 'Add')),
  none: () => undefined,
};
// Longer than a card at 1280: about 1500px in the side's 12px mono.
const LONG_META = 'claude-gone-2 is saved but no longer available on this machine or on any other machine that you have ever signed in to with this account; '.repeat(2).trim();
const box = el => el.getBoundingClientRect();
const near = (a, b) => Math.abs(a - b) < 0.6;

for (const w of [1280, 390]) {
  test(`dom: settingLine at ${w}px: a meta and an action appearing change no height and move nothing below`, async () => {
    const { put } = await settingWindow(w);
    for (const [kind, control] of Object.entries(SETTING_CONTROLS)) {
      const measure = side => {
        const c = put([settingLine({ name: 'Agent', control: control(), ...side }), settingLine({ name: 'Model for pi', control: control() })]);
        const [a, b] = c.querySelectorAll('.kit-setting-line');
        return [box(a).height, box(b).top, box(c).height];
      };
      const bare = measure({});
      eq(measure({ meta: 'changed here', actions: [{ label: 'Reset' }] }), bare, `${kind}: changed here · Reset`);
      eq(measure({ meta: LONG_META, actions: [{ label: 'Reset' }] }), bare, `${kind}: a very long meta`);
      // with no control and no action the meta is the line's value: a phone shows it whole (below)
      if (w === 1280 || kind !== 'none') eq(measure({ meta: LONG_META }), bare, `${kind}: a very long meta alone`);
    }
    fixture().replaceChildren();
  });

  test(`dom: settingLine at ${w}px: a very long meta is cut with an ellipsis inside the card, and its action is whole`, async () => {
    const { put } = await settingWindow(w);
    for (const [kind, control] of Object.entries(SETTING_CONTROLS)) {
      const c = put([settingLine({ name: 'Model for Claude Code', control: control(), meta: LONG_META, actions: [{ label: 'Reset' }] })]);
      const l = c.querySelector('.kit-setting-line'), meta = l.querySelector('.kit-card-line-meta'), act = l.querySelector('button.kit-card-line-act');
      const edge = box(c).right - parseFloat(cs(c).paddingRight);
      eq([cs(meta).textOverflow, cs(meta).whiteSpace, meta.title], ['ellipsis', 'nowrap', LONG_META], kind);
      assert(meta.scrollWidth > meta.clientWidth && meta.clientWidth > 0, `${kind}: the meta is cut, and some of it shows (${meta.clientWidth} of ${meta.scrollWidth})`);
      assert(box(l.querySelector('.kit-setting-line-side')).right <= edge + 0.5 && box(act).right <= edge + 0.5, `${kind}: the side ends inside the card`);
      const alone = h('button', { class: 'kit-label-link kit-card-line-act', type: 'button' }, 'Reset');
      c.append(alone);
      assert(near(box(act).width, box(alone).width), `${kind}: Reset keeps its width (${box(act).width} of ${box(alone).width})`);
      assert(box(meta).right <= box(act).left, `${kind}: the meta stops before Reset`);
      assert(c.ownerDocument.documentElement.scrollWidth <= w, `${kind}: nothing runs past the window`);
    }
    fixture().replaceChildren();
  });
}

test('dom: settingLine at 1280px: one row, the name in a 200px column, the controls of consecutive lines on one left edge', async () => {
  const { put } = await settingWindow(1280);
  const c = put([
    settingLine({ name: 'Agent', control: SETTING_CONTROLS.dropdown(), meta: 'changed here', actions: [{ label: 'Reset' }] }),
    settingLine({ name: 'Claude Code permissions', control: SETTING_CONTROLS.dropdown() }),
    settingLine({ name: 'Sidebar', hint: '· for new sessions', control: SETTING_CONTROLS.chips(), actions: [{ label: 'Reset' }] }),
    settingLine({ name: 'An older version', control: SETTING_CONTROLS.input() }),
  ]);
  const lines = [...c.querySelectorAll('.kit-setting-line')];
  const ctl = lines.map(l => box(l.querySelector('.kit-setting-line-control')));
  eq(ctl.map(r => Math.round(r.left - box(lines[0]).left)), [212, 212, 212, 212], 'a 200px name column and a 12px gap');
  eq(ctl.slice(0, 2).map(r => Math.round(r.width)), [320, 320], 'a dropdown is 320px wide, with a side or without');
  const [a] = lines, name = box(a.firstChild), side = box(a.lastChild), mid = r => r.top + r.height / 2;
  assert(Math.abs(mid(name) - mid(ctl[0])) < 1 && Math.abs(mid(side) - mid(ctl[0])) < 1, 'name, control and side on one row, centred');
  assert(near(side.right, box(a).right), 'the side at the right end');
  fixture().replaceChildren();
});

test('dom: settingLine at 390px: the side is on the name\'s row and the control is under them at full width', async () => {
  const { put } = await settingWindow(390);
  for (const kind of ['dropdown', 'chips', 'input']) {
    const c = put([settingLine({ name: 'Agent', control: SETTING_CONTROLS[kind](), meta: 'changed here', actions: [{ label: 'Reset' }] })]);
    const l = c.querySelector('.kit-setting-line'), name = box(l.firstChild), ctl = box(l.children[1]), side = box(l.lastChild);
    const mid = r => r.top + r.height / 2;
    assert(Math.abs(mid(name) - mid(side)) < 1 && side.top >= name.top - 0.5 && side.bottom <= name.bottom + 0.5, `${kind}: the side is on the name's row (${side.top}-${side.bottom} in ${name.top}-${name.bottom})`);
    assert(near(side.right, box(l).right) && name.right <= side.left, `${kind}: name left, side right`);
    assert(ctl.top >= name.bottom, `${kind}: the control is under the name`);
    assert(near(ctl.left, box(l).left) && near(ctl.width, box(l).width), `${kind}: the control is as wide as the line (${ctl.width} of ${box(l).width})`);
  }
  fixture().replaceChildren();
});

test('dom: settingLine at 390px: the name has all of its row that the side does not take', async () => {
  const { put } = await settingWindow(390);
  const NAME = 'Claude Code permissions';
  eq(NAME.length, 23);
  const whole = el => el.scrollWidth <= el.clientWidth || (() => { throw new Error('DIAG ' + JSON.stringify([...el.parentNode.querySelectorAll('*')].map(n => [n.className || n.tagName, Math.round(n.getBoundingClientRect().left), Math.round(n.getBoundingClientRect().width), n.scrollWidth]))); })();
  // cast's line: a dropdown whose current choice is long, so its least width is wide.
  const controls = { ...SETTING_CONTROLS, 'long dropdown': () => pickField({ label: 'Permissions', labelHidden: true, choices: [{ value: '', label: 'Claude Code\'s own setting, whatever it is' }] }).el };
  for (const kind of ['long dropdown', 'dropdown', 'chips', 'input']) {
    // A line before and one after: a card's first and last lines have less padding.
    const c = put([
      cardLine({ main: 'before' }),
      settingLine({ name: NAME, control: controls[kind]() }),
      settingLine({ name: NAME, control: controls[kind](), meta: 'changed here', actions: [{ label: 'Reset' }] }),
      settingLine({ name: NAME + ' for every new session that this machine starts', control: controls[kind]() }),
      settingLine({ name: NAME + ' for every new session that this machine starts', control: controls[kind](), meta: 'changed here', actions: [{ label: 'Reset' }] }),
      cardLine({ main: 'after' }),
    ]);
    const [bare, marked, long, both] = c.querySelectorAll('.kit-setting-line');
    assert(whole(bare.firstChild), `${kind}: with no side the name is whole (${bare.firstChild.clientWidth} of ${bare.firstChild.scrollWidth})`);
    assert(whole(marked.firstChild), `${kind}: beside a meta and an action the name is whole (${marked.firstChild.clientWidth} of ${marked.firstChild.scrollWidth})`);
    const name = box(marked.firstChild), side = box(marked.lastChild), meta = box(marked.querySelector('.kit-card-line-meta')), act = box(marked.querySelector('.kit-setting-line-acts'));
    assert(near(side.left, name.right + 12) && near(side.right, box(marked).right), `the side has the rest of the row (${side.left} after ${name.right})`);
    assert(near(meta.left, side.left) && near(meta.right, act.left), 'and the meta what the actions leave of it');
    assert(near(box(long.firstChild).width, box(long).width), `${kind}: a name longer than the row has the whole row with no side (${box(long.firstChild).width} of ${box(long).width})`);
    assert(near(box(both.firstChild).right + 12, box(both.querySelector('.kit-setting-line-acts')).left), `${kind}: and with a side all of it but the actions`);
    eq([box(bare).height, box(long).height, box(both).height], [box(marked).height, box(marked).height, box(marked).height], `${kind}: one height`);
  }
  fixture().replaceChildren();
});

test('dom: settingLine with no control: name and side on one row; four actions that do not fit a phone go under the name, with a meta or without', async () => {
  const acts = ['Move up', 'Move down', 'Height', 'Turn off'].map(label => ({ label }));
  const mid = r => r.top + r.height / 2;
  const wide = await settingWindow(1280);
  let l = wide.put([settingLine({ name: 'scratch', hint: '· 12 rows', meta: 'changed here', actions: acts })]).querySelector('.kit-setting-line');
  assert(Math.abs(mid(box(l.firstChild)) - mid(box(l.lastChild))) < 1 && near(box(l.lastChild).right, box(l).right), 'one row at 1280, the side at the right end');
  fixture().replaceChildren();
  const { put } = await settingWindow(390);
  const measure = meta => {
    const c = put([settingLine({ name: 'a pane with a long name', hint: '· 12 rows', meta, actions: acts }), settingLine({ name: 'shell' })]);
    const [a, b] = c.querySelectorAll('.kit-setting-line');
    return [box(a).height, box(b).top, Math.round(box(a.querySelector('.kit-setting-line-acts')).top - box(a.firstChild).top) > 4];
  };
  const bare = measure(undefined);
  eq(bare[2], true, 'the actions are under the name');
  eq(measure('changed here'), bare, 'changed here');
  eq(measure(LONG_META), bare, 'a very long meta');
  l = put([settingLine({ name: 'yazi', meta: 'changed here', actions: acts.slice(1) })]).querySelector('.kit-setting-line');
  assert(Math.abs(mid(box(l.firstChild)) - mid(box(l.lastChild))) < 1, 'three actions share the name\'s row at 390');
  // A card too narrow for the four on one row: they wrap inside it, the same with a meta.
  const tight = meta => {
    const c = put([settingLine({ name: 'scratch', meta, actions: acts }), settingLine({ name: 'shell' })]);
    c.style.width = '220px';
    const [a, b] = c.querySelectorAll('.kit-setting-line');
    const edge = box(c).right - parseFloat(cs(c).paddingRight);
    assert([...a.querySelectorAll('button')].every(x => box(x).right <= edge + 0.5), 'every action ends inside the card');
    return [box(a).height, box(b).top];
  };
  eq(tight(LONG_META), tight(undefined), 'the actions wrap the same with a meta');
  fixture().replaceChildren();
});

test('dom: settingLine with no control: a phone shows its value whole, on as many lines as it takes; a wide page cuts it', async () => {
  const REPOS = 'acme/site ★, acme/api, acme/infra, acme/docs, acme/a-repo-with-a-long-name and 3 more';
  const long = () => [
    settingLine({ name: 'Repos', hint: REPOS, actions: [{ label: 'Change' }] }),
    settingLine({ name: 'Repos', hint: REPOS }),
    settingLine({ name: 'Code by email', hint: '· owner@example.com', meta: 'always on' }),
    settingLine({ name: 'in kempt.toml', meta: 'https://example.com/' + 'a-long-path/'.repeat(8) }),
  ];
  const cut = el => el.scrollWidth > el.clientWidth;
  const parts = c => [...c.querySelectorAll('.kit-setting-line-name, .kit-card-line-meta')];
  const { put } = await settingWindow(390);
  const c = put(long());
  const edge = box(c).right - parseFloat(cs(c).paddingRight);
  for (const p of parts(c)) assert(!cut(p) && box(p).right <= edge + 0.5, `whole: ${p.textContent} (${p.scrollWidth} in ${p.clientWidth})`);
  const [a, , mail] = c.querySelectorAll('.kit-setting-line');
  assert(box(a.querySelector('button')).top >= box(a.firstChild).bottom - 0.5, 'the action under a value that takes the row');
  assert(near(box(mail.lastChild).right, box(mail).right) && box(mail.querySelector('.kit-card-line-meta')).height < 24, 'a short meta stays one line at the right');
  const row = put([settingLine({ name: 'Your AWS', hint: 'none', actions: [{ label: 'Change' }] })]).querySelector('.kit-setting-line');
  assert(Math.abs(box(row.firstChild).bottom - box(row.lastChild).bottom) < 6, 'a short one keeps its action beside it');
  fixture().replaceChildren();
  const wide = await settingWindow(1280);
  const w = wide.put([settingLine({ name: 'Repos', hint: REPOS.repeat(4) }), settingLine({ name: 'file', meta: LONG_META })]);
  const heights = [...w.querySelectorAll('.kit-setting-line')].map(l => box(l).height);
  assert(parts(w).filter(cut).length === 2 && heights.every(x => x < 40), `one line each at 1280 (${heights})`);
  fixture().replaceChildren();
});

test('dom: textField is a label over an input, with a hint', () => {
  const got = [];
  const f = textField({ label: 'Name', value: 'alpha', placeholder: 'a name', hint: 'Lower case.', onInput: v => got.push(v) });
  fixture().append(f.el);
  eq(f.el.className, 'kit-field');
  const [label, input, hint] = f.el.children;
  eq([label.tagName, label.className, label.textContent], ['LABEL', 'kit-field-label', 'Name']);
  assert(input === f.input && label.htmlFor === input.id && input.id, 'the label names the input');
  eq([input.tagName, input.type, input.className, input.value, input.placeholder], ['INPUT', 'text', 'kit-input', 'alpha', 'a name']);
  eq([hint.tagName, hint.className, hint.textContent], ['P', 'kit-field-hint', 'Lower case.']);
  input.value = 'beta';
  input.dispatchEvent(new Event('input'));
  eq(got, ['beta']);
  eq([cs(label).fontSize, cs(input).fontSize, cs(input).paddingTop, cs(input).paddingLeft, cs(input).borderRadius], ['12px', '14.5px', '6px', '10px', '6px']);
  assert(Math.abs(input.getBoundingClientRect().width - f.el.getBoundingClientRect().width) < 1, 'the input takes the width');
});

test('dom: textField omits its hint and takes mono', () => {
  const f = textField({ label: 'Repo', mono: true });
  fixture().append(f.el);
  eq(f.el.children.length, 2);
  eq([f.input.className, f.input.value, f.input.placeholder], ['kit-input mono', '', '']);
  assert(cs(f.input).fontFamily.includes('Mono'), 'mono');
  assert(textField({ label: 'a' }).input.id !== textField({ label: 'b' }).input.id, 'each its own id');
});

const typeIn = (input, v) => { input.value = v; input.dispatchEvent(new Event('input')); };
const SHOP = [{ name: 'shop', folders: ['~/code/shop-api'] }, { name: 'docs', folders: ['~/a', '~/b'] }, { name: 'bare' }];
const PLACES = [{ value: 'acme/shop-api', label: 'acme/shop-api' }];

test('dom: addWorkspaceForm is Folder, Workspace name and Specs and plans go to, inset, from textField and pickField', () => {
  const got = [];
  const f = addWorkspaceForm({ workspaces: SHOP, places: PLACES, placesHint: 'Or a repo in this folder: acme/shop-api.', onChange: v => got.push(v) });
  fixture().append(f.el);
  eq(f.el.className, 'kit-add-workspace kit-add-inset');
  eq([cs(f.el).marginTop, cs(f.el).marginLeft, cs(f.el).paddingLeft, cs(f.el).borderLeftWidth, cs(f.el).borderLeftStyle], ['10px', '12px', '12px', '2px', 'solid']);
  const fields = [...f.el.children];
  eq(fields.map(x => x.className), ['kit-field', 'kit-field', 'kit-field']);
  eq(fields.map(x => x.querySelector('.kit-field-label').textContent), ['Folder', 'Workspace name', 'Specs and plans go to']);
  const [folder, name] = f.el.querySelectorAll('input');
  eq([folder.className, name.className, folder.value, name.value], ['kit-input mono', 'kit-input', '', '']);
  eq(fields[1].querySelector('.kit-field-hint').textContent, 'new');
  eq(fields[2].querySelector('.kit-pick-label').textContent, 'This device only');
  eq([...fields[2].querySelectorAll('.kit-pick-opt')].map(b => b.textContent), ['This device only', 'acme/shop-api']);
  eq(fields[2].querySelector('.kit-field-hint').textContent, 'Or a repo in this folder: acme/shop-api.');
  eq(f.value, { folder: '', name: '', place: '' });
  typeIn(folder, '~/code/shop-api/');
  eq(name.value, 'shop-api', 'the name starts as the folder\'s last part');
  eq(got, [{ folder: '~/code/shop-api/', name: 'shop-api', place: '' }]);
  fields[2].querySelector('.kit-pick-btn').click();
  fields[2].querySelectorAll('.kit-pick-opt')[1].click();
  eq(got[1], { folder: '~/code/shop-api/', name: 'shop-api', place: 'acme/shop-api' });
  eq(f.value, got[1]);
  fixture().replaceChildren();
});

test('dom: addWorkspaceForm\'s name follows the folder until the person types in the name', () => {
  const got = [];
  const f = addWorkspaceForm({ onChange: v => got.push(v) });
  fixture().append(f.el);
  eq(f.el.children.length, 2, 'no places, no third field');
  const [folder, name] = f.el.querySelectorAll('input');
  typeIn(folder, '/Users/a/web');
  typeIn(folder, 'C:\\code\\api');
  eq(name.value, 'api');
  typeIn(name, 'shop');
  typeIn(folder, '~/code/other');
  eq(name.value, 'shop', 'a typed name stays');
  eq(got[got.length - 1], { folder: '~/code/other', name: 'shop', place: '' });
  typeIn(name, '');
  typeIn(folder, '~/code/again');
  eq(name.value, 'again', 'an emptied name follows again');
  const set = addWorkspaceForm({ folder: '~/code/shop-web', name: 'shop' });
  const [f2, n2] = set.el.querySelectorAll('input');
  typeIn(f2, '~/code/x');
  eq(n2.value, 'shop', 'a name given at the start is the person\'s');
  eq(addWorkspaceForm({ folder: '~/code/shop-web' }).value.name, 'shop-web');
  fixture().replaceChildren();
});

test('dom: addWorkspaceForm with a name that is a workspace says what it joins and hides Specs and plans go to', () => {
  const got = [];
  const f = addWorkspaceForm({ folder: '~/code/shop-web', workspaces: SHOP, places: PLACES, onChange: v => got.push(v) });
  fixture().append(f.el);
  const [, name] = f.el.querySelectorAll('input');
  const hint = () => f.el.children[1].querySelector('.kit-field-hint').textContent;
  const place = f.el.children[2];
  place.querySelector('.kit-pick-btn').click();
  place.querySelectorAll('.kit-pick-opt')[1].click();
  eq(place.hidden, false);
  typeIn(name, 'shop');
  eq(hint(), 'joins shop');
  eq([place.hidden, cs(place).display], [true, 'none']);
  eq(got[got.length - 1], { folder: '~/code/shop-web', name: 'shop', place: '' }, 'no place while it joins');
  typeIn(name, 'docs');
  eq(hint(), 'joins docs');
  typeIn(name, 'bare');
  eq(hint(), 'joins bare');
  typeIn(name, 'shop2');
  eq(hint(), 'new');
  eq(place.hidden, false);
  eq(f.value.place, 'acme/shop-api', 'the place picked comes back');
  eq(addWorkspaceForm({ name: 'shop', workspaces: ['shop'] }).el.children[1].querySelector('.kit-field-hint').textContent, 'joins shop');
  fixture().replaceChildren();
});

test('dom: addWorkspaceForm shows an error under Folder until the folder changes, and takes new places', () => {
  const f = addWorkspaceForm({ folder: '~/nope', error: 'Not a folder.', places: [] });
  fixture().append(f.el);
  const err = f.el.children[0].querySelector('.kit-field-hint');
  eq([err.textContent, err.getAttribute('role'), err.hidden], ['Not a folder.', 'alert', false]);
  f.setError('');
  eq([err.textContent, err.hidden], ['', true]);
  f.setError('That folder is already in workspace shop.');
  eq(err.hidden, false);
  typeIn(f.el.querySelector('input'), '~/code/shop-api');
  eq(err.hidden, true, 'a change to the folder clears it');
  eq([...f.el.children[2].querySelectorAll('.kit-pick-opt')].map(b => b.textContent), ['This device only']);
  f.setPlaces(PLACES, 'Or a repo in this folder: acme/shop-api.');
  eq(f.el.children.length, 3);
  eq([...f.el.children[2].querySelectorAll('.kit-pick-opt')].map(b => b.textContent), ['This device only', 'acme/shop-api']);
  eq(f.el.children[2].querySelector('.kit-field-hint').textContent, 'Or a repo in this folder: acme/shop-api.');
  eq(f.value.place, '');
  f.setPlaces(undefined);
  eq(f.el.children.length, 2);
  fixture().replaceChildren();
});

test('dom: textField with secret is a masked field password managers skip', () => {
  const f = textField({ label: 'Value', mono: true, secret: true });
  fixture().append(f.el);
  const i = f.input;
  eq([i.tagName, i.type, i.className, i.getAttribute('autocomplete'), i.spellcheck, i.getAttribute('autocapitalize')],
    ['INPUT', 'password', 'kit-input mono', 'off', false, 'none']);
  eq(['data-1p-ignore', 'data-op-ignore', 'data-bwignore'].map(a => i.hasAttribute(a)), [true, true, true], '1Password and Bitwarden skip it');
  eq([i.getAttribute('data-lpignore'), i.getAttribute('data-form-type')], ['true', 'other'], 'LastPass and Dashlane skip it');
  const plain = textField({ label: 'Name' }).input;
  eq([plain.type, plain.hasAttribute('data-1p-ignore'), plain.hasAttribute('autocomplete')], ['text', false, false], 'without secret, a plain text field');
  fixture().replaceChildren();
});

test('dom: textField with lines is a label over a textarea with the input look', () => {
  const got = [];
  const f = textField({ label: 'Config', lines: 6, mono: true, value: 'a\nb', onInput: v => got.push(v) });
  fixture().append(f.el);
  const [label, area] = f.el.children;
  assert(area === f.input && label.htmlFor === area.id && area.id, 'the label names the textarea');
  eq([area.tagName, area.className, area.rows, area.value], ['TEXTAREA', 'kit-input mono', 6, 'a\nb']);
  area.value = 'c';
  area.dispatchEvent(new Event('input'));
  eq(got, ['c']);
  eq([cs(area).fontSize, cs(area).paddingTop, cs(area).paddingLeft, cs(area).borderRadius], ['14.5px', '6px', '10px', '6px']);
  assert(Math.abs(area.getBoundingClientRect().width - f.el.getBoundingClientRect().width) < 1, 'the textarea takes the width');
  fixture().replaceChildren();
});

test('dom: confirmBox holds its words and its buttons in its tone', () => {
  let ran = 0;
  const box = confirmBox({ tone: 'danger', body: [h('p', null, 'Remove alice?')], buttons: [{ label: 'Remove', danger: true, run: () => ran++ }, { label: 'Cancel' }] });
  fixture().append(box);
  eq([box.className, box.getAttribute('role')], ['kit-confirm danger', 'group']);
  eq([...box.children].map(c => c.className), ['kit-confirm-body', 'kit-btns']);
  eq(box.firstChild.textContent, 'Remove alice?');
  const [rm] = box.querySelectorAll('.kit-btn');
  eq(rm.className, 'kit-btn danger');
  rm.click();
  eq(ran, 1);
  eq([cs(box).paddingTop, cs(box).paddingLeft, cs(box).borderRadius, cs(box).fontSize, cs(box.lastChild).marginTop], ['12px', '14px', '6px', '14.5px', '10px']);
  const plain = confirmBox({ body: 'Replace the machine?' });
  fixture().append(plain);
  eq(plain.className, 'kit-confirm signal', 'signal by default');
  eq(plain.children.length, 1, 'no buttons, no row');
  eq(plain.firstChild.textContent, 'Replace the machine?');
  assert(cs(plain).backgroundColor !== cs(box).backgroundColor, 'the tones differ');
});

test('dom: emptyCard is a centred line and one button', () => {
  let ran = 0;
  const c = emptyCard({ text: 'No workspaces yet.', action: { label: 'New workspace', run: () => ran++ } });
  fixture().append(c);
  eq(c.className, 'kit-card kit-empty-card');
  eq([...c.children].map(x => [x.tagName, x.className, x.textContent]), [['P', 'kit-empty-card-text', 'No workspaces yet.'], ['BUTTON', 'kit-btn', 'New workspace']]);
  c.lastChild.click();
  eq(ran, 1);
  eq([cs(c).textAlign, cs(c).paddingTop, cs(c.firstChild).marginBottom], ['center', '26px', '14px']);
  eq(emptyCard({ text: 'Nothing here.' }).children.length, 1, 'no action, no button');
});

function keyed() {
  const box = h('ul');
  const calls = { draw: [], update: [] };
  const rows = keyedRows(box, {
    key: it => it.id,
    draw: it => { calls.draw.push(it.id); return h('li', { dataset: { id: it.id } }, it.state); },
    update: (row, it) => { calls.update.push(it.id); row.textContent = it.state; },
  });
  return { box, calls, rows, els: () => [...box.children] };
}

test('dom: keyedRows draws each row once, and the same items change nothing', () => {
  const k = keyed();
  const items = [{ id: 'a', state: 'ready' }, { id: 'b', state: 'stopped' }];
  k.rows.set(items);
  eq(k.els().map(e => e.textContent), ['ready', 'stopped']);
  eq(k.calls, { draw: ['a', 'b'], update: [] });
  const before = k.els();
  k.rows.set([{ id: 'a', state: 'ready' }, { id: 'b', state: 'stopped' }]);
  assert(k.els().every((e, i) => e === before[i]), 'every row the same element');
  eq(k.calls, { draw: ['a', 'b'], update: [] }, 'neither draw nor update');
});

test('dom: keyedRows updates only the row whose data changed', () => {
  const k = keyed();
  k.rows.set([{ id: 'a', state: 'ready' }, { id: 'b', state: 'stopped' }, { id: 'c', state: 'ready' }]);
  const before = k.els();
  k.rows.set([{ id: 'a', state: 'ready' }, { id: 'b', state: 'starting' }, { id: 'c', state: 'ready' }]);
  eq(k.calls.update, ['b']);
  assert(k.els().every((e, i) => e === before[i]), 'updated in place');
  eq(k.els()[1].textContent, 'starting');
});

test('dom: keyedRows keeps what is open in a row while another changes', () => {
  const k = keyed();
  fixture().append(k.box);
  k.rows.set([{ id: 'a', state: 'ready' }, { id: 'b', state: 'stopped' }]);
  const menu = h('div', { class: 'kit-row-pop' }, 'Open · Stop');
  k.els()[0].append(menu);
  k.rows.set([{ id: 'a', state: 'ready' }, { id: 'b', state: 'starting' }]);
  assert(k.els()[0].lastChild === menu && menu.isConnected, 'the open menu survives');
});

test('dom: keyedRows adds, removes and reorders without redrawing', () => {
  const k = keyed();
  k.rows.set([{ id: 'a', state: '1' }, { id: 'b', state: '2' }, { id: 'c', state: '3' }]);
  const [a, b, c] = k.els();
  k.rows.set([{ id: 'c', state: '3' }, { id: 'a', state: '1' }, { id: 'b', state: '2' }]);
  assert(k.els()[0] === c && k.els()[1] === a && k.els()[2] === b, 'moved, not redrawn');
  eq(k.calls, { draw: ['a', 'b', 'c'], update: [] });
  k.rows.set([{ id: 'a', state: '1' }, { id: 'd', state: '4' }]);
  eq(k.els().map(e => e.dataset.id), ['a', 'd']);
  assert(k.els()[0] === a && !b.isConnected && !c.isConnected, 'gone rows removed');
  eq(k.calls.draw, ['a', 'b', 'c', 'd']);
  k.rows.set([{ id: 'b', state: '2' }, { id: 'a', state: '1' }]);
  assert(k.els()[1] === a && k.els()[0] !== b, 'a row that comes back is drawn anew');
  k.rows.set([]);
  eq(k.box.children.length, 0);
});

test('dom: keyedRows with no update draws a changed row anew in its place', () => {
  const box = h('ul');
  const rows = keyedRows(box, { key: it => it.id, draw: it => h('li', null, it.state) });
  rows.set([{ id: 'a', state: 'x' }, { id: 'b', state: 'y' }]);
  const [a, b] = box.children;
  rows.set([{ id: 'a', state: 'x' }, { id: 'b', state: 'z' }]);
  assert(box.children[0] === a && box.children[1] !== b, 'only b redrawn');
  eq([...box.children].map(e => e.textContent), ['x', 'z']);
});

const KINDS = [
  { value: '', label: 'Agent picks', detail: "From your opening; change it on the plan's page.", blank: true },
  { value: 'feature', label: 'Feature', detail: 'Build or change something, with decisions, a spec and plans.' },
  { value: 'investigation', label: 'Investigation', detail: 'Find out why something is broken before fixing it.' },
  { value: 'system', label: 'System', detail: 'Design a system of several parts, each planned on its own.' },
];
const key = (el, k) => el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
const pickParts = p => ({ btn: p.el.querySelector('.kit-pick-btn'), pop: p.el.querySelector('.kit-row-pop'), opts: [...p.el.querySelectorAll('[role="option"]')] });

test('dom: pickField is a labelled kit-input button naming the choice, its menu hidden', () => {
  const p = pickField({ label: 'Kind', choices: KINDS, value: '' });
  fixture().append(p.el);
  const { btn, pop, opts } = pickParts(p);
  assert(p.el.classList.contains('kit-field'), 'a kit-field');
  const lab = p.el.querySelector('.kit-field-label');
  eq([lab.textContent, lab.htmlFor === btn.id, btn.id !== ''], ['Kind', true, true]);
  assert(btn.classList.contains('kit-input'), 'drawn as kit-input');
  eq([btn.tagName, btn.type, btn.getAttribute('aria-haspopup'), btn.getAttribute('aria-expanded')], ['BUTTON', 'button', 'listbox', 'false']);
  eq(btn.querySelector('.kit-pick-label').textContent, 'Agent picks');
  assert(btn.classList.contains('blank'), 'a blank choice reads muted');
  assert(pop.hidden && pop.getAttribute('role') === 'listbox', 'listbox hidden');
  eq(opts.map(o => [o.querySelector('.kit-pick-name').textContent, o.querySelector('.kit-pick-detail').textContent.slice(0, 10)]),
    [['Agent picks', 'From your '], ['Feature', 'Build or c'], ['Investigation', 'Find out w'], ['System', 'Design a s']]);
  eq(opts.map(o => o.classList.contains('on')), [true, false, false, false]);
  eq(getComputedStyle(opts[0]).backgroundColor !== getComputedStyle(opts[1]).backgroundColor, true, 'the current choice has the soft fill');
  eq(p.value, '');
});

test('dom: pickField from the keyboard: Enter opens, arrows move, Enter picks', () => {
  const got = [];
  const p = pickField({ label: 'Kind', choices: KINDS, value: '', onPick: v => got.push(v) });
  fixture().append(p.el);
  const { btn, pop, opts } = pickParts(p);
  btn.focus();
  key(btn, 'Enter');
  assert(!pop.hidden, 'open');
  eq(btn.getAttribute('aria-expanded'), 'true');
  assert(document.activeElement === opts[0], 'the current choice has the focus');
  key(document.activeElement, 'ArrowDown');
  key(document.activeElement, 'ArrowDown');
  assert(document.activeElement === opts[2], 'two down: Investigation');
  key(document.activeElement, 'ArrowUp');
  key(document.activeElement, 'ArrowDown');
  key(document.activeElement, 'Enter');
  eq(got, ['investigation']);
  eq([p.value, btn.querySelector('.kit-pick-label').textContent, btn.classList.contains('blank')], ['investigation', 'Investigation', false]);
  assert(pop.hidden, 'closed');
  assert(document.activeElement === btn, 'focus back on the button');
  key(btn, ' ');
  assert(!pop.hidden && document.activeElement === opts[2], 'Space opens on the current choice');
  key(document.activeElement, 'Escape');
  assert(pop.hidden && document.activeElement === btn, 'Escape closes and returns focus');
  eq(got, ['investigation'], 'Escape picks nothing');
});

test('dom: pickField by pointer: a press opens, a choice picks, outside closes; set picks quietly', () => {
  const got = [];
  const p = pickField({ label: 'Kind', choices: KINDS, value: 'feature', onPick: v => got.push(v) });
  const fx = fixture();
  const away = h('p', null, 'away');
  fx.append(p.el, away);
  const { btn, pop, opts } = pickParts(p);
  btn.click();
  assert(!pop.hidden, 'open');
  away.click();
  assert(pop.hidden, 'a press outside closes');
  btn.click();
  opts[3].click();
  eq([got, p.value, pop.hidden], [['system'], 'system', true]);
  p.set('feature');
  eq([got, p.value, btn.querySelector('.kit-pick-label').textContent], [['system'], 'feature', 'Feature']);
  eq(opts.map(o => o.getAttribute('aria-selected')), ['false', 'true', 'false', 'false']);
});

test('dom: pickField headings and lines are drawn as rowMenu\'s, never options, skipped by the arrows and never picked', () => {
  const got = [];
  const p = pickField({
    label: 'Workspace',
    choices: [
      { heading: 'Billet' },
      { value: 'acme', label: 'acme', detail: '~/work/acme' },
      { value: 'tools', label: 'tools', detail: '~/tools' },
      { heading: 'This laptop only' },
      { value: '/home/c/notes', label: 'notes' },
      { separator: true },
      { value: 'add', label: 'Add workspace…' },
    ],
    onPick: v => got.push(v),
  });
  fixture().append(p.el);
  const { btn, pop, opts } = pickParts(p);
  eq(p.value, 'acme', 'the first choice, not the heading, is the value left out');
  eq(btn.querySelector('.kit-pick-label').textContent, 'acme');
  eq([...pop.children].map(e => [e.tagName, e.className, e.getAttribute('role'), e.textContent.slice(0, 7)]), [
    ['DIV', 'kit-row-head', 'presentation', 'Billet'],
    ['BUTTON', 'kit-pick-opt on', 'option', 'acme~/w'],
    ['BUTTON', 'kit-pick-opt', 'option', 'tools~/'],
    ['DIV', 'kit-row-head', 'presentation', 'This la'],
    ['BUTTON', 'kit-pick-opt', 'option', 'notes'],
    ['HR', '', 'presentation', ''],
    ['BUTTON', 'kit-pick-opt', 'option', 'Add wor'],
  ]);
  eq(opts.length, 4, 'four options');
  btn.focus();
  key(btn, 'ArrowDown');
  assert(document.activeElement === opts[0], 'opens on acme');
  key(document.activeElement, 'ArrowUp');
  assert(document.activeElement === opts[3], 'up from the first wraps to the last option, past the heading');
  key(document.activeElement, 'ArrowUp');
  assert(document.activeElement === opts[2], 'up past the line to notes');
  key(document.activeElement, 'ArrowUp');
  assert(document.activeElement === opts[1], 'up past This laptop only to tools');
  pop.querySelector('.kit-row-head').click();
  pop.querySelector('hr').click();
  assert(!pop.hidden, 'a press on a heading or the line leaves the menu open');
  eq([got, p.value], [[], 'acme'], 'and picks nothing');
  opts[2].click();
  eq([got, p.value, pop.hidden], [['/home/c/notes'], '/home/c/notes', true]);
  const head = pop.querySelector('.kit-row-head');
  eq([getComputedStyle(head).textTransform, head.tabIndex], ['uppercase', -1], 'the kit\'s row-menu heading, never focused');
});

// A New plan-like card of three fields across, in a window w wide.
async function pickWindow(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:700px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}'
    + '.f{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px}.f>*{min-width:0;margin-top:0}'
    + '@media (max-width:600px){.f{grid-template-columns:1fr}}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  const doc = win.contentDocument;
  const fields = [pickField({ label: 'Project', choices: [{ value: 'a', label: 'tools-workspace' }], value: 'a' }),
    pickField({ label: 'Session', choices: [{ value: 'pi', label: 'pi' }], value: 'pi' }),
    pickField({ label: 'Kind', choices: KINDS, value: '' })];
  const card = h('div', { class: 'kit-card', style: 'max-width:640px;margin:16px;padding:16px' }, h('div', { class: 'f' }, fields.map(f => f.el)));
  doc.body.append(card);
  return { win, doc, card, fields };
}

const edges = (p) => {
  const { btn, pop } = pickParts(p);
  btn.click();
  const b = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  return { b, m, round: [Math.round(b.left), Math.round(b.right), Math.round(m.left), Math.round(m.right)] };
};

test('dom: pickField at 1280px: the menu hangs 4px below, on the left edge, or the right edge near the card\'s', async () => {
  const { card, fields } = await pickWindow(1280);
  const first = edges(fields[0]);
  eq(Math.round(first.m.top - first.b.bottom), 4, '4px below');
  eq(first.round[2], first.round[0], 'the first field\'s menu lines up with its left edge');
  assert(first.m.width >= first.b.width - 0.5, 'never narrower than the button');
  const kind = edges(fields[2]);
  eq(kind.round[3], kind.round[1], 'the last field\'s menu lines up with its right edge');
  assert(kind.m.right <= card.getBoundingClientRect().right + 0.5, 'inside the card');
  assert(kind.m.width >= kind.b.width - 0.5, 'never narrower than the button');
  eq(fields.map(f => pickParts(f).pop.hidden), [true, true, false], 'one open at a time');
  fixture().replaceChildren();
});

test('dom: pickField at 390px: the fields stack and the menu lines up with the button', async () => {
  const { doc, card, fields } = await pickWindow(390);
  const kind = edges(fields[2]);
  eq(kind.round[2], kind.round[0], 'left edge');
  assert(kind.m.right <= card.getBoundingClientRect().right + 0.5, 'inside the card');
  assert(kind.m.width >= kind.b.width - 0.5, 'never narrower than the button');
  assert(kind.m.right <= doc.documentElement.clientWidth + 0.5, 'inside the window');
  eq(Math.round(kind.m.top - kind.b.bottom), 4, '4px below');
  key(pickParts(fields[2]).btn, 'Escape');
  fixture().replaceChildren();
});

test('dom: pickField in a sheet: the menu shows whole over the sheet, and Esc closes the menu, not the sheet', () => {
  let closed = 0;
  const p = pickField({ label: 'Kind', choices: KINDS, value: '' });
  const sh = sheet({ title: 'New plan', body: h('div', { style: 'display:flex;justify-content:center' }, h('div', { style: 'width:150px' }, p.el)), onClose: () => closed++ });
  try {
    const { btn, pop, opts } = pickParts(p);
    btn.focus();
    key(btn, 'Enter');
    const last = opts[opts.length - 1].getBoundingClientRect();
    const at = document.elementFromPoint(last.left + 4, last.bottom - 4);
    assert(opts[opts.length - 1].contains(at), `the last choice is on top, not clipped by the sheet (${at && at.className})`);
    const b = btn.getBoundingClientRect(), m = pop.getBoundingClientRect(), r = sh.el.getBoundingClientRect();
    assert(m.right <= r.right + 0.5, `the menu stays inside the sheet (${m.right} > ${r.right})`);
    assert(Math.round(m.left) === Math.round(b.left) || Math.round(m.right) === Math.round(b.right), 'on an edge of the button');
    key(document.activeElement, 'Escape');
    assert(pop.hidden, 'the menu closed');
    eq(closed, 0, 'the sheet stays open');
    assert(document.activeElement === btn, 'focus back on the button');
  } finally { sh.close(); }
});

const MANY = Array.from({ length: 14 }, (_, i) => ({ value: `v${i}`, label: `Choice ${i}`, detail: 'A muted line under it.' }));
async function shortWindow(top) {
  const win = document.createElement('iframe');
  win.style.cssText = 'width:400px; height:300px; border:0; display:block';
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  const p = pickField({ label: 'Many', choices: MANY, value: 'v0' });
  win.contentDocument.body.append(h('div', { style: `position:absolute;top:${top}px;left:16px;width:200px` }, p.el));
  return { win, p };
}

test('dom: pickField with little room below caps the menu to the window and scrolls it, keeping the focus in view', async () => {
  const { win, p } = await shortWindow(10);
  const { btn, pop, opts } = pickParts(p);
  key(btn, 'Enter');
  const b = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  eq(Math.round(m.top - b.bottom), 4, 'below the button');
  assert(m.bottom <= win.contentWindow.innerHeight - 8 + 0.5, `inside the window (${m.bottom})`);
  assert(pop.scrollHeight > pop.clientHeight, 'it scrolls');
  key(win.contentDocument.activeElement, 'ArrowUp');
  const last = opts[opts.length - 1];
  assert(win.contentDocument.activeElement === last, 'up from the first: the last');
  const l = last.getBoundingClientRect(), m2 = pop.getBoundingClientRect();
  assert(l.top >= m2.top - 0.5 && l.bottom <= m2.bottom + 0.5, `the focused choice is in view (${l.top}-${l.bottom} in ${m2.top}-${m2.bottom})`);
  pop.scrollTop = 40;
  const was = pop.scrollTop;
  pop.dispatchEvent(new Event('scroll'));
  eq(pop.scrollTop, was, 'scrolling the menu keeps its place');
  key(last, 'Escape');
  fixture().replaceChildren();
});

test('dom: pickField near the window\'s foot opens its menu above the button', async () => {
  const { win, p } = await shortWindow(230);
  const { btn, pop } = pickParts(p);
  key(btn, 'Enter');
  const b = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  eq(Math.round(b.top - m.bottom), 4, '4px above');
  assert(m.top >= 8 - 0.5, `inside the window (${m.top})`);
  assert(m.bottom <= win.contentWindow.innerHeight, 'not below');
  key(win.contentDocument.activeElement, 'Escape');
  fixture().replaceChildren();
});

test('dom: pickField removed while open lets the next Escape through', () => {
  const p = pickField({ label: 'Kind', choices: KINDS, value: '' });
  fixture().append(p.el);
  const { btn, pop } = pickParts(p);
  key(btn, 'Enter');
  assert(!pop.hidden, 'open');
  p.el.remove();
  let heard = null;
  const listen = e => { heard = e.defaultPrevented; };
  document.addEventListener('keydown', listen);
  try {
    key(document.body, 'Escape');
    eq(heard, false, 'the Escape reached the page, not prevented');
    heard = null;
    key(document.body, 'Escape');
    eq(heard, false, 'and the next one too');
  } finally { document.removeEventListener('keydown', listen); }
});

// A model dropdown: the short list, then the rest behind All models…
const SHORT = [{ value: '', label: "The agent's own default", blank: true }, { value: 'fable', label: 'fable' }, { value: 'opus', label: 'opus' }];
const REST = [{ value: 'sonnet', label: 'sonnet' }, { value: 'haiku', label: 'haiku' }];
const moreParts = p => ({
  ...pickParts(p),
  more: p.el.querySelector('.kit-pick-more'),
  shown: [...p.el.querySelectorAll('.kit-pick-opt')].filter(b => !b.hidden).map(b => b.textContent),
});

test('dom: pickField more: a press on the last line keeps the menu open, adds the choices and focuses the first', () => {
  const got = [];
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', more: { label: 'All models…', choices: REST }, onPick: v => got.push(v) });
  fixture().append(p.el);
  const { btn, pop, more } = moreParts(p);
  btn.click();
  assert(more && !more.hidden, 'the last line is drawn');
  eq(moreParts(p).shown, ["The agent's own default", 'fable', 'opus', 'All models…']);
  const rule = more.previousElementSibling;
  assert(rule.tagName === 'HR' && !rule.hidden, 'set off by a rule');
  more.click();
  assert(!pop.hidden, 'still open');
  eq([got, p.value], [[], 'fable'], 'nothing picked');
  eq(moreParts(p).shown, ["The agent's own default", 'fable', 'opus', 'sonnet', 'haiku'], 'the line is replaced by the rest');
  assert(rule.hidden, 'the rule goes with the line');
  eq(document.activeElement.textContent, 'sonnet', 'focus on the first added choice');
  key(document.activeElement, 'ArrowDown');
  key(document.activeElement, 'Enter');
  eq([got, p.value, btn.querySelector('.kit-pick-label').textContent, pop.hidden], [['haiku'], 'haiku', 'haiku', true]);
});

test('dom: pickField more: arrows reach the last line like a choice, and Enter or Space opens the rest', () => {
  for (const k of ['Enter', ' ']) {
    const got = [];
    const p = pickField({ label: 'Model', choices: SHORT, value: 'opus', more: { label: 'All models…', choices: REST }, onPick: v => got.push(v) });
    fixture().append(p.el);
    const { btn, pop, more } = moreParts(p);
    key(btn, 'Enter');
    key(document.activeElement, 'ArrowDown');
    assert(document.activeElement === more, 'one down from the last choice: the line');
    key(document.activeElement, 'ArrowDown');
    eq(document.activeElement.textContent, "The agent's own default", 'and round to the first');
    key(document.activeElement, 'ArrowUp');
    assert(document.activeElement === more, 'up from the first: the line');
    key(more, k);
    assert(!pop.hidden, 'still open');
    eq([got, document.activeElement.textContent], [[], 'sonnet']);
    key(document.activeElement, 'ArrowUp');
    eq(document.activeElement.textContent, 'opus', 'the rest follow the short list');
    key(document.activeElement, 'Escape');
  }
});

test('dom: pickField more: a value from more.choices reads on the button, at the start and by set', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'haiku', more: { label: 'All models…', choices: REST } });
  fixture().append(p.el);
  const { btn } = moreParts(p);
  eq([p.value, btn.querySelector('.kit-pick-label').textContent], ['haiku', 'haiku']);
  p.set('sonnet');
  eq([p.value, btn.querySelector('.kit-pick-label').textContent], ['sonnet', 'sonnet']);
  eq([...p.el.querySelectorAll('.kit-pick-opt[aria-selected="true"]')].map(b => b.textContent), ['sonnet']);
});

test('dom: pickField more: the menu is collapsed again when reopened', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', more: { label: 'All models…', choices: REST } });
  fixture().append(p.el);
  const { btn, more } = moreParts(p);
  btn.click();
  more.click();
  key(document.activeElement, 'Escape');
  btn.click();
  eq(moreParts(p).shown, ["The agent's own default", 'fable', 'opus', 'All models…']);
  eq(document.activeElement.textContent, 'fable', 'open on the current choice');
});

test('dom: pickField more: with the current value only in more.choices the menu opens on the longer list', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'haiku', more: { label: 'All models…', choices: REST } });
  fixture().append(p.el);
  const { btn } = moreParts(p);
  btn.click();
  eq(moreParts(p).shown, ["The agent's own default", 'fable', 'opus', 'sonnet', 'haiku']);
  eq(document.activeElement.textContent, 'haiku', 'open on the current choice');
  key(document.activeElement, 'Escape');
  p.set('opus');
  btn.click();
  eq(moreParts(p).shown, ["The agent's own default", 'fable', 'opus', 'All models…'], 'and collapsed once the value is in the short list');
});

test('dom: pickField more: with no more.choices no line is drawn', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', more: { label: 'All models…', choices: [] } });
  fixture().append(p.el);
  const { btn, pop } = moreParts(p);
  btn.click();
  eq([...pop.children].map(c => c.textContent), ["The agent's own default", 'fable', 'opus']);
  key(document.activeElement, 'ArrowDown');
  key(document.activeElement, 'ArrowDown');
  eq(document.activeElement.textContent, "The agent's own default", 'arrows go round the choices only');
});

// Not drawn, and still there for a screen reader: in the page, taking no room.
const undrawn = el => {
  const r = el.getBoundingClientRect(), s = getComputedStyle(el);
  return s.display !== 'none' && s.visibility !== 'hidden' && s.position === 'absolute' && r.width <= 1 && r.height <= 1;
};

test('dom: pickField labelHidden keeps the label for a screen reader and does not draw it', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', labelHidden: true });
  const q = pickField({ label: 'Model', choices: SHORT, value: 'fable' });
  fixture().append(p.el, q.el);
  const lab = p.el.querySelector('label');
  eq([lab.textContent, lab.htmlFor === p.button.id], ['Model', true], 'the label still names the button');
  assert(undrawn(lab), 'not drawn');
  assert(!undrawn(q.el.querySelector('label')), 'drawn without the option');
  eq(p.el.getBoundingClientRect().height, p.button.getBoundingClientRect().height, 'the field is as tall as its button');
});

// A window w wide holding a compact dropdown and an ordinary one, in a band.
async function compactWindow(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:500px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  const small = pickField({ label: 'Model', choices: KINDS, value: 'feature', size: 'compact', labelHidden: true });
  const plain = pickField({ label: 'Model', choices: KINDS, value: 'feature', labelHidden: true });
  win.contentDocument.body.append(h('div', { style: 'margin:16px;max-width:260px' }, small.el, plain.el));
  return { small, plain };
}

for (const w of [1280, 390]) {
  test(`dom: pickField size compact at ${w}px: the button is 28px high with 12px text, the menu's rows as they were`, async () => {
    const { small, plain } = await compactWindow(w);
    assert(small.el.classList.contains('kit-pick-compact'), 'the field carries kit-pick-compact');
    assert(!plain.el.classList.contains('kit-pick-compact'), 'not without the option');
    const s = getComputedStyle(small.button);
    eq([small.button.getBoundingClientRect().height, s.fontSize, s.paddingTop, s.paddingBottom], [28, '12px', '0px', '0px']);
    eq(getComputedStyle(small.button.querySelector('.kit-pick-label')).fontSize, '12px', 'the words are 12px');
    const lab = small.button.querySelector('.kit-pick-label').getBoundingClientRect(), b = small.button.getBoundingClientRect();
    assert(Math.abs((lab.top + lab.bottom) / 2 - (b.top + b.bottom) / 2) <= 1, 'the words are centred in the button');
    assert(plain.button.getBoundingClientRect().height > 28 && getComputedStyle(plain.button).fontSize === '14.5px', 'the default is unchanged');
    const row = p => {
      p.button.click();
      const o = pickParts(p).opts[1], r = o.getBoundingClientRect(), c = getComputedStyle(o);
      const d = getComputedStyle(o.querySelector('.kit-pick-detail'));
      return [Math.round(r.height), c.fontSize, c.paddingTop, d.fontSize];
    };
    const a = row(small), z = row(plain);
    eq(a, z, 'a compact dropdown\'s rows are an ordinary one\'s');
    key(plain.button, 'Escape');
    fixture().replaceChildren();
  });
}

const HELD = 'claude-sonnet-5-5 → claude-opus-5-5';
const label = p => p.button.querySelector('.kit-pick-label').textContent;
const named = p => (p.button.getAttribute('aria-labelledby') || '').split(' ').filter(Boolean).map(id => p.el.ownerDocument.getElementById(id)?.textContent).join(' ');

test('dom: pickField reads as a string: the button shows it, whatever is picked, and the menu keeps each choice\'s label', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', reads: HELD });
  fixture().append(p.el);
  const { btn, opts } = pickParts(p);
  eq(label(p), HELD, 'at the start');
  btn.click();
  eq(label(p), HELD, 'open');
  eq(opts.map(o => o.querySelector('.kit-pick-name').textContent), ["The agent's own default", 'fable', 'opus'], 'the menu reads the labels');
  opts[2].click();
  eq([p.value, label(p)], ['opus', HELD], 'after a pick by pointer');
  key(btn, 'Enter');
  key(document.activeElement, 'ArrowUp');
  key(document.activeElement, 'Enter');
  eq([p.value, label(p)], ['fable', HELD], 'after a pick from the keyboard');
  p.set('opus');
  eq([p.value, label(p)], ['opus', HELD], 'after set');
});

test('dom: pickField reads as a function: the button shows what it returns for the current choice, again on every pick and set', () => {
  const seen = [];
  let held = '';
  const p = pickField({
    label: 'Model', choices: SHORT, value: 'fable', more: { label: 'All models…', choices: REST },
    reads: c => { seen.push(c?.value); return held || (c ? `on ${c.label}` : 'none'); },
  });
  fixture().append(p.el);
  const { btn, opts } = pickParts(p);
  eq(label(p), 'on fable', 'at the start');
  btn.click();
  eq(label(p), 'on fable', 'open');
  eq(opts.map(o => o.textContent), ["The agent's own default", 'fable', 'opus', 'sonnet', 'haiku', 'All models…'], 'the menu reads the labels');
  opts[2].click();
  eq([p.value, label(p)], ['opus', 'on opus'], 'after a pick by pointer');
  key(btn, 'ArrowDown');
  key(document.activeElement, 'ArrowDown');
  eq(label(p), 'on opus', 'an arrow moves the focus, not the choice');
  key(document.activeElement, 'ArrowUp');
  key(document.activeElement, 'ArrowUp');
  key(document.activeElement, ' ');
  eq([p.value, label(p)], ['fable', 'on fable'], 'after a pick from the keyboard');
  p.set('haiku');
  eq([p.value, label(p)], ['haiku', 'on haiku'], 'after set, a choice from more');
  held = HELD;
  p.set(p.value);
  eq(label(p), HELD, 'set with the same value reads again');
  held = '';
  p.set('gone');
  eq(label(p), 'none', 'a value that is no choice: the function hears undefined');
  eq(seen[seen.length - 1], undefined);
  p.set('');
  eq([label(p), btn.classList.contains('blank')], ["on The agent's own default", true], 'a blank choice still reads muted');
});

test('dom: pickField reads: the button is named by its label and what it reads, and its title is what it reads', () => {
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', reads: c => (c.value === 'fable' ? HELD : c.label), labelHidden: true });
  const q = pickField({ label: 'Model', choices: SHORT, value: 'fable' });
  fixture().append(p.el, q.el);
  eq(named(p), `Model ${HELD}`, 'label, then the words');
  eq(p.button.title, HELD, 'the title is the words in full');
  const lab = p.el.querySelector('label');
  eq([lab.textContent, lab.htmlFor === p.button.id], ['Model', true], 'the label is still the button\'s');
  p.button.click();
  pickParts(p).opts[2].click();
  eq([named(p), p.button.title], ['Model opus', 'opus'], 'after a pick');
  p.set('fable');
  eq([named(p), p.button.title], [`Model ${HELD}`, HELD], 'after set');
  eq([q.button.hasAttribute('aria-labelledby'), q.button.hasAttribute('title')], [false, false], 'without reads the button is as it was');
  eq(label(q), 'fable');
});

test('dom: pickField onCurrent hears a press on the current choice, once, after the menu closes, and onPick does not', () => {
  const got = [], cur = [];
  let openThen = null;
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', onPick: v => got.push(v), onCurrent: v => { cur.push(v); openThen = !pickParts(p).pop.hidden; } });
  fixture().append(p.el);
  const { btn, pop, opts } = pickParts(p);
  btn.click();
  opts[1].click();
  eq([cur, got, pop.hidden, openThen, p.value], [['fable'], [], true, false, 'fable'], 'a click');
  assert(document.activeElement === btn, 'focus back on the button');
  key(btn, 'Enter');
  assert(document.activeElement === opts[1], 'open on the current choice');
  key(document.activeElement, 'Enter');
  eq([cur, got, pop.hidden], [['fable', 'fable'], [], true], 'Enter');
  key(btn, ' ');
  key(document.activeElement, ' ');
  eq([cur, got, pop.hidden], [['fable', 'fable', 'fable'], [], true], 'Space');
  btn.click();
  opts[2].click();
  eq([cur.length, got, p.value], [3, ['opus'], 'opus'], 'another choice goes to onPick alone');
  btn.click();
  key(btn, 'Escape');
  p.set('fable');
  eq([cur.length, got], [3, ['opus']], 'Esc and set call neither');
});

test('dom: pickField without onCurrent: a press on the current choice closes the menu and calls nothing', () => {
  const got = [];
  const p = pickField({ label: 'Model', choices: SHORT, value: 'fable', onPick: v => got.push(v) });
  fixture().append(p.el);
  const { btn, pop, opts } = pickParts(p);
  btn.click();
  opts[1].click();
  eq([got, pop.hidden, p.value, label(p)], [[], true, 'fable', 'fable']);
  key(btn, 'Enter');
  key(document.activeElement, 'Enter');
  eq([got, pop.hidden, document.activeElement === btn], [[], true, true]);
});

const SIDES = [{ value: 'on', label: 'on' }, { value: 'off', label: 'off' }];
const chipParts = el => ({ chips: [...el.querySelectorAll('button.kit-chip')], xs: [...el.querySelectorAll('button.kit-chip-x')] });

test('dom: chipPick is a named group of kit-chip buttons, the chosen ones pressed', () => {
  const el = chipPick({ label: 'Sidebar', chips: SIDES, chosen: ['off'], onToggle() {} });
  const hid = chipPick({ label: 'Open in', chips: SIDES, chosen: ['on'], labelHidden: true, onToggle() {} });
  fixture().append(el, hid);
  eq(el.getAttribute('role'), 'group');
  const lab = document.getElementById(el.getAttribute('aria-labelledby'));
  assert(lab && el.contains(lab), 'named by its label');
  eq([lab.textContent, lab.classList.contains('kit-field-label'), undrawn(lab)], ['Sidebar', true, false]);
  const { chips } = chipParts(el);
  eq(chips.map(c => [c.tagName, c.type, c.textContent, c.dataset.value, c.getAttribute('aria-pressed'), c.classList.contains('on')]),
    [['BUTTON', 'button', 'on', 'on', 'false', false], ['BUTTON', 'button', 'off', 'off', 'true', true]]);
  const hl = document.getElementById(hid.getAttribute('aria-labelledby'));
  eq([hl.textContent, undrawn(hl)], ['Open in', true], 'labelHidden: there and not drawn');
});

test('dom: chipPick one-of: a press on the chip that is on calls nothing, a press on another calls onToggle', () => {
  const got = [];
  const el = chipPick({ label: 'Sidebar', chips: SIDES, chosen: ['off'], onToggle: v => got.push(v) });
  fixture().append(el);
  const { chips } = chipParts(el);
  chips[1].click();
  eq(got, [], 'the chip that is on');
  chips[0].click();
  eq(got, ['on']);
  eq(chips.map(c => c.getAttribute('aria-pressed')), ['false', 'true'], 'the caller keeps the state');
});

test('dom: chipPick many-of: every press calls onToggle with the value', () => {
  const got = [];
  const el = chipPick({ label: 'Short list', many: true, chips: [{ value: 'fable', label: 'fable' }, { value: 'opus', label: 'opus' }, { value: 'haiku', label: 'haiku' }], chosen: ['fable', 'opus'], onToggle: v => got.push(v) });
  fixture().append(el);
  const { chips } = chipParts(el);
  eq(chips.map(c => c.getAttribute('aria-pressed')), ['true', 'true', 'false']);
  chips[0].click();
  chips[2].click();
  eq(got, ['fable', 'haiku']);
});

test('dom: chipPick remove: ✕ is a sibling button named by remove that calls onRemove and not onToggle', () => {
  const got = [];
  const el = chipPick({
    label: 'Short list', many: true, chosen: ['opus-4-8'],
    chips: [{ value: 'opus', label: 'opus' }, { value: 'opus-4-8', label: 'claude-opus-4-8 · pinned', remove: 'Unpin claude-opus-4-8' }],
    onToggle: v => got.push(['toggle', v]), onRemove: v => got.push(['remove', v]),
  });
  fixture().append(el);
  const { chips, xs } = chipParts(el);
  eq([chips.length, xs.length], [2, 1], 'only the chip with remove gets a ✕');
  const x = xs[0];
  eq([x.tagName, x.type, x.getAttribute('aria-label'), x.textContent], ['BUTTON', 'button', 'Unpin claude-opus-4-8', '✕']);
  assert(x.parentElement === chips[1].parentElement && x.previousElementSibling === chips[1], 'beside the chip, not in it');
  eq(chips[1].textContent, 'claude-opus-4-8 · pinned');
  x.click();
  eq(got, [['remove', 'opus-4-8']]);
  chips[1].click();
  eq(got, [['remove', 'opus-4-8'], ['toggle', 'opus-4-8']]);
});

test('dom: chipPick redrawn by its press gives the focus back to the chip pressed', () => {
  const fx = fixture();
  let chosen = ['fable'];
  let pins = [{ value: 'a', label: 'a', remove: 'Unpin a' }, { value: 'b', label: 'b', remove: 'Unpin b' }, { value: 'c', label: 'c', remove: 'Unpin c' }];
  const draw = () => fx.replaceChildren(
    chipPick({ label: 'Sidebar', chips: SIDES, chosen: ['on'], onToggle() {} }),
    chipPick({
      label: 'Short list', many: true, chosen, chips: [{ value: 'fable', label: 'fable' }, { value: 'on', label: 'on' }, ...pins],
      onToggle: v => { chosen = chosen.includes(v) ? chosen.filter(x => x !== v) : [...chosen, v]; draw(); },
      onRemove: v => { pins = pins.filter(p => p.value !== v); draw(); },
    }));
  draw();
  const group = () => fx.children[1];
  let c = chipParts(group()).chips[1];
  c.focus();
  c.click();
  let now = chipParts(group()).chips[1];
  assert(now !== c && document.activeElement === now, 'the redrawn chip of that group has the focus');
  eq(now.getAttribute('aria-pressed'), 'true');
  c = chipParts(group()).chips[0];
  c.click();
  assert(!fx.contains(document.activeElement) || document.activeElement === document.body, 'a press without the focus moves none in');
  let x = chipParts(group()).xs[1];
  x.focus();
  x.click();
  eq(chipParts(group()).xs.map(b => b.getAttribute('aria-label')), ['Unpin a', 'Unpin c']);
  eq(document.activeElement.getAttribute('aria-label'), 'Unpin c', 'after a remove: the ✕ that took its place');
  x = chipParts(group()).xs[1];
  x.click();
  eq(document.activeElement.getAttribute('aria-label'), 'Unpin a', 'the last one removed: the ✕ before it');
});

test('dom: a stacked card puts 12px between its parts and none around a paragraph', () => {
  const fx = fixture();
  const field = textField({ label: 'Name' });
  const c = card({ stack: true, body: [h('p', null, 'First words.'), h('p', null, 'Second words.'), buttons([{ label: 'go' }]), field.el, fold('more', 'x')] });
  const plain = card({ body: [h('p', null, 'a'), h('p', null, 'b')] });
  fx.append(c, plain);
  const body = c.querySelector('.kit-card-body');
  assert(body.classList.contains('kit-stack'), 'stack: true adds kit-stack');
  assert(!plain.querySelector('.kit-card-body').classList.contains('kit-stack'), 'a card without stack has none');
  const parts = [...body.children];
  const gaps = parts.slice(1).map((n, i) => Math.round(n.getBoundingClientRect().top - parts[i].getBoundingClientRect().bottom));
  eq(gaps, [12, 12, 12, 12], 'each part sits 12px under the one before');
  eq(Math.round(parts[0].getBoundingClientRect().top), Math.round(body.getBoundingClientRect().top), 'the first part has no margin above it');
  const hid = card({ stack: true, body: [h('p', { hidden: true }, 'status'), h('p', null, 'shown'), h('p', { hidden: true }, 'gone'), h('p', null, 'next')] });
  fx.append(hid);
  const [, shown, , next] = hid.querySelector('.kit-card-body').children;
  const inCard = (n, c) => Math.round(n.getBoundingClientRect().top - c.getBoundingClientRect().top);
  eq(inCard(shown, hid), inCard(parts[0], c), 'a hidden part leaves no gap above the first part shown');
  eq(Math.round(next.getBoundingClientRect().top - shown.getBoundingClientRect().bottom), 12, 'nor a double gap between two shown parts');
  assert(parseFloat(cs(plain.querySelector('p')).marginBottom) > 0, 'an unstacked card keeps its paragraphs\' margins');
});

test('dom: a stack\'s card lines carry no padding: their contents sit --kit-gap apart, each rule in the middle of the gap', () => {
  const input = () => h('input', { class: 'kit-input', type: 'text' });
  const c = card({ stack: true, body: [settingLine({ name: 'theme', control: input(), meta: 'changed here' }), cardLine({ main: 'A line', meta: 'meta' }), settingLine({ name: 'shell', actions: [{ label: 'Edit' }] })] });
  fixture().append(c);
  const lines = [...c.querySelectorAll('.kit-card-line')];
  eq(lines.map(l => [cs(l).paddingTop, cs(l).paddingBottom, cs(l).borderTopWidth]), lines.map(() => ['0px', '0px', '0px']));
  const gaps = lines.slice(1).map((l, i) => Math.round(l.getBoundingClientRect().top - lines[i].getBoundingClientRect().bottom));
  eq(gaps, [12, 12], 'each line 12px under the one before');
  const rule = getComputedStyle(lines[1], '::before');
  eq([rule.borderTopWidth, rule.borderTopStyle], ['1px', 'solid'], 'a rule over the second line');
  eq(getComputedStyle(lines[0], '::before').content, 'none', 'none over the first');
  const ruleTop = lines[1].getBoundingClientRect().top + parseFloat(rule.top);
  eq(ruleTop - lines[0].getBoundingClientRect().bottom, lines[1].getBoundingClientRect().top - (ruleTop + 1), 'as much room above the rule as below');
  const body = c.querySelector('.kit-card-body').getBoundingClientRect(), r = c.getBoundingClientRect();
  eq([Math.round(body.top - r.top - 1), Math.round(r.bottom - 1 - body.bottom)], [14, 14], 'the card\'s room above its lines is the room below');
  fixture().replaceChildren();
});

test('dom: inlineDetail pads its lines evenly, --kit-gap apart, values in one column, its actions last with the danger one at the right end', () => {
  const input = v => { const i = h('input', { class: 'kit-input', type: 'text' }); i.value = v; return i; };
  const btn = (t, cls = '') => h('button', { class: 'kit-btn' + cls, type: 'button' }, t);
  const fx = fixture();
  fx.style.width = '900px';
  try {
    const d = inlineDetail({ body: [settingLine({ name: 'description', control: input('A package') }), settingLine({ name: 'install', control: input('npm:pi-hail'), meta: 'changed', actions: [{ label: 'Reset' }] })],
      actions: [btn('+ step'), btn('+ note')], danger: btn('Remove…', ' danger') });
    fx.append(d);
    eq(d.className, 'kit-detail kit-stack');
    const s = cs(d);
    eq([s.paddingTop, s.paddingRight, s.paddingBottom, s.paddingLeft], ['14px', '16px', '14px', '16px'], 'the container padding on every side');
    const kids = [...d.children], r = d.getBoundingClientRect();
    eq(kids.at(-1).className, 'kit-card-line kit-detail-actions', 'its actions end it');
    eq(kids.slice(1).map((k, i) => Math.round(k.getBoundingClientRect().top - kids[i].getBoundingClientRect().bottom)), [12, 12]);
    eq(Math.round(kids[0].getBoundingClientRect().top - r.top), Math.round(r.bottom - kids.at(-1).getBoundingClientRect().bottom), 'as much room above the first line as below the last');
    const [a, b] = d.querySelectorAll('.kit-setting-line-control');
    eq(a.getBoundingClientRect().left, b.getBoundingClientRect().left, 'values start at one x');
    eq(Math.round(a.getBoundingClientRect().left - r.left), 16 + 160 + 12, 'after the 160px label column');
    const danger = d.querySelector('.kit-btn.danger').getBoundingClientRect();
    eq(Math.round(r.right - 16 - danger.right), 0, 'the danger action ends at the line\'s right');
    eq(inlineDetail({ body: [] }).querySelector('.kit-detail-actions'), null, 'no actions, no actions line');
    eq(detailActions([btn('+ step')]).querySelectorAll('.kit-slot').length, 1, 'with no danger, only the adds');
  } finally { fx.style.width = ''; fx.replaceChildren(); }
});

test('dom: a sheet has the same room at its top and foot, its head a tight gap and its buttons a gap from the body', () => {
  const note = h('textarea', { class: 'kit-note', rows: '2' });
  const s = sheet({ title: 'Change', body: [h('p', null, 'Words.'), note], actions: [{ label: 'Save', fill: true }, { label: 'Cancel' }] });
  try {
    const el = document.querySelector('.kit-sheet'), r = el.getBoundingClientRect();
    const [head, body, btns] = el.children;
    eq([cs(el).paddingTop, cs(el).paddingRight, cs(el).paddingBottom, cs(el).paddingLeft], ['14px', '16px', '14px', '16px']);
    eq(Math.round(head.getBoundingClientRect().top - r.top - 1), Math.round(r.bottom - 1 - btns.getBoundingClientRect().bottom), 'top and foot');
    eq(Math.round(body.getBoundingClientRect().top - head.getBoundingClientRect().bottom), 8);
    eq(Math.round(btns.getBoundingClientRect().top - body.getBoundingClientRect().bottom), 12);
    eq(Math.round(body.getBoundingClientRect().bottom - note.getBoundingClientRect().bottom), 0, 'a note box ends the body with no line space under it');
  } finally { s.close(); }
});

test('dom: a kit-input in a kit-next row grows and shrinks with its row', () => {
  const fx = fixture();
  const input = h('input', { class: 'kit-input', type: 'search' });
  const count = h('span', { class: 'kit-next-words' }, '3 chosen');
  const btn = h('button', { class: 'kit-btn fill', type: 'button' }, 'Use 3 repos');
  const row = h('div', { class: 'kit-next' }, input, count, btn);
  fx.append(row);
  const top = n => Math.round(n.getBoundingClientRect().top);
  const width = n => Math.round(n.getBoundingClientRect().width);
  row.style.width = '700px';
  const mid = n => { const r = n.getBoundingClientRect(); return Math.round((r.top + r.bottom) / 2); };
  eq([mid(count), mid(btn)], [mid(input), mid(input)], 'at 700px the field, the count and the button share one line');
  const wide = width(input);
  eq(Math.round(input.getBoundingClientRect().right + 10 + count.getBoundingClientRect().width + 10 + btn.getBoundingClientRect().width), Math.round(row.getBoundingClientRect().right), 'the field takes the room the count and the button leave');
  row.style.width = '520px';
  const narrow = width(input);
  assert(narrow < wide && narrow >= 220, `the field shrinks with its row, to its 220px basis (${wide} → ${narrow})`);
  row.style.width = '300px';
  assert(top(btn) > top(input), 'too narrow for all three, the row wraps');
  row.style.width = '200px';
  eq(width(input), 200, 'narrower than its basis, the field takes its line whole and no more');
});

test('dom: a kit-tick centres its box on its words', () => {
  const fx = fixture();
  const seen = [];
  const t = tick({ label: 'subaud-tools/billet', value: 'billet', checked: true, onChange: v => seen.push(v) });
  const plain = h('label', { class: 'kit-tick' }, h('input', { type: 'checkbox' }), h('span', null, 'by hand'));
  fx.append(t.el, plain);
  eq([t.el.tagName, t.el.className, t.input.type, t.input.value, t.input.checked], ['LABEL', 'kit-tick', 'checkbox', 'billet', true]);
  eq(t.el.textContent, 'subaud-tools/billet');
  for (const el of [t.el, plain]) {
    const box = el.querySelector('input').getBoundingClientRect(), words = el.querySelector('span').getBoundingClientRect();
    assert(Math.abs((box.top + box.bottom) / 2 - (words.top + words.bottom) / 2) <= 0.5, `the box's middle is the words' middle (${box.top}/${box.bottom} vs ${words.top}/${words.bottom})`);
    eq(Math.round(words.left - box.right - parseFloat(cs(el.querySelector('input')).marginRight)), 8, 'with 8px between them');
  }
  t.el.querySelector('span').click();
  eq([t.input.checked, seen], [false, [false]], 'a press on the words ticks the box and calls onChange');
});

test('dom: tickList stacks one tick per line, each with its words and a muted detail', () => {
  const fx = fixture();
  const seen = [];
  const l = tickList({
    items: [
      { label: 'tools', detail: 'subaud-tools · 3 people', value: 'tools', checked: true },
      { label: 'a much longer workspace name that wraps on a phone', value: 'long' },
      { label: 'timewalk', detail: 'stopped', value: 'timewalk' },
    ],
    onChange: (value, checked) => seen.push([value, checked]),
  });
  fx.append(l.el);
  try {
    eq([l.el.tagName, l.el.className, l.ticks.length], ['DIV', 'kit-tick-list', 3]);
    eq(l.ticks.map(t => [t.el.className, t.input.type, t.input.value, t.input.checked]),
      [['kit-tick', 'checkbox', 'tools', true], ['kit-tick', 'checkbox', 'long', false], ['kit-tick', 'checkbox', 'timewalk', false]]);
    const d = l.ticks[0].el.querySelector('.kit-meta');
    eq(d && d.textContent, 'subaud-tools · 3 people', 'the detail, muted');
    eq(cs(d).color, cs(fx.appendChild(h('span', { class: 'kit-meta' }))).color, 'in the kit\'s muted meta');
    assert(!l.ticks[1].el.querySelector('.kit-meta'), 'no detail, no meta');
    for (const w of [1280, 390]) {
      fx.style.width = w + 'px';
      const rows = l.ticks.map(t => t.el.getBoundingClientRect());
      for (let k = 1; k < rows.length; k++) assert(rows[k].top >= rows[k - 1].bottom, `at ${w}, row ${k} is under row ${k - 1} (${rows[k].top} vs ${rows[k - 1].bottom})`);
      eq(new Set(rows.map(r => Math.round(r.left))).size, 1, `at ${w}, the rows share a left edge`);
      assert(rows.every(r => r.right <= l.el.getBoundingClientRect().right + 0.5), `at ${w}, every row fits the list`);
    }
    l.ticks[2].el.querySelector('span').click();
    eq([l.ticks[2].input.checked, seen], [true, [['timewalk', true]]], 'a press on the words ticks it and calls onChange');
  } finally { fx.style.width = ''; fx.replaceChildren(); }
});

test('dom: a tickList item that is disabled is fixed', () => {
  const fx = fixture();
  const seen = [];
  const l = tickList({
    items: [{ label: 'starter', value: 'starter', checked: true, disabled: true }, { label: 'lm', value: 'lm' }],
    onChange: (value, checked) => seen.push([value, checked]),
  });
  fx.append(l.el);
  try {
    eq([l.ticks[0].input.disabled, l.ticks[0].input.checked], [true, true], 'fixed, and ticked');
    l.ticks[0].el.click();
    eq([l.ticks[0].input.checked, seen], [true, []], 'a press leaves it ticked and calls no onChange');
    eq(l.ticks[1].input.disabled, false, 'the other can change');
    eq(cs(l.ticks[0].el).color, cs(fx.appendChild(h('span', { class: 'kit-meta' }))).color, 'its words read muted');
    eq(cs(l.ticks[0].el).cursor, 'default', 'with no pointer');
  } finally { fx.replaceChildren(); }
});

for (const w of [1280, 390]) {
  test(`dom: a card line with row slots at ${w}px: a long text wraps beside the slots on a wide window, above them on a phone`, async () => {
    const { put } = await settingWindow(w);
    const long = 'a folder with a very long name that goes on and on and on and on and on and on and on and on and on and on and on and on and on and on and on';
    const line = cardLine({ main: long, meta: rowSlots([h('button', { class: 'kit-btn', type: 'button' }, 'Open'), h('button', { class: 'kit-btn', type: 'button' }, 'Remove')], [96, 96]) });
    const c = put([line]);
    const main = line.querySelector('.kit-card-line-main'), slots = line.querySelector('.kit-row-slots');
    const m = main.getBoundingClientRect(), s = slots.getBoundingClientRect();
    if (w > 640) {
      assert(m.height > 30, `the text wraps (${m.height}px high)`);
      assert(m.right <= s.left + 0.5 && Math.abs(m.top - s.top) < 20, 'the slots sit beside the text, at its right');
      assert(Math.abs(s.right - line.getBoundingClientRect().right) < 1, 'the slots end at the line\'s right');
    } else {
      assert(s.top >= m.bottom - 0.5, 'the slots go under the text');
    }
    assert(c.ownerDocument.documentElement.scrollWidth <= w, 'nothing runs past the window');
    fixture().replaceChildren();
  });
}

test('dom: tickList puts the box level with the words when a detail is under them', () => {
  const { el } = tickList({ items: [{ value: 'a', label: 'go', detail: 'Go, its cache and its tools' }] });
  fixture().append(el);
  const input = el.querySelector('input').getBoundingClientRect();
  const meta = el.querySelector('.kit-meta').getBoundingClientRect();
  assert(input.bottom <= meta.top + 1, `the box ends (${input.bottom}) over the detail (${meta.top})`);
});

test('dom: button carries a title, data and its form\'s submit', () => {
  const b = kitButton({ label: 'Remove', danger: true, title: 'Remove alice', data: { action: 'remove', walk: 'x' }, submit: true });
  eq([b.className, b.type, b.getAttribute('aria-label'), b.title, b.dataset.action, b.dataset.walk], ['kit-btn danger', 'submit', 'Remove alice', 'Remove alice', 'remove', 'x']);
  eq(buttons([{ label: 'a' }]).firstChild.hasAttribute('aria-label'), false);
});

test('dom: cardLine keep holds its side at the right of long words, and under goes beneath', () => {
  const line = cardLine({ main: 'words that go on '.repeat(20), meta: 'npm 1.2.0', keep: true, under: [h('p', null, 'more')] });
  fixture().append(h('div', { style: 'width: 500px' }, line));
  const at = c => line.querySelector(`.kit-card-line-${c}`).getBoundingClientRect();
  assert(at('side').left >= at('main').right && Math.abs(at('side').right - line.getBoundingClientRect().right) < 1, 'beside, at the right');
  assert(at('under').top >= at('main').bottom, 'beneath');
});

test('dom: a card\'s sticky buttons stay in view while it runs past the window', () => {
  const c = card({ body: h('div', { style: 'height: 900px' }), actions: [{ label: 'Add' }], stickyActions: true });
  const col = h('div', { style: 'height: 300px; overflow-y: auto' }, c);
  fixture().append(col);
  assert(Math.abs(c.querySelector('.kit-btns').getBoundingClientRect().bottom - col.getBoundingClientRect().bottom) <= 1, 'at the foot of what shows');
});

test('dom: textField takes a type, a hidden label and what it offers', () => {
  const { el, input } = textField({ label: 'By when', type: 'date', labelHidden: true, required: true });
  eq([input.type, input.required, el.querySelector('label').classList.contains('kit-label-hidden')], ['date', true, true]);
  const s = textField({ label: 'needs', suggest: ['go', 'node'] });
  fixture().append(s.el);
  eq([...s.input.list.options].map(o => o.value), ['go', 'node']);
});

test('dom: pickField search narrows the choices, Enter picks the first left, and the field is empty again next time', () => {
  const picked = [];
  const p = pickField({ label: 'Kind', search: 'Find a kind', value: '', onPick: v => picked.push(v),
    choices: [{ value: '', label: 'Any' }, { heading: 'Software' }, { value: 'go', label: 'Go' }, { value: 'npm', label: 'npm', detail: 'a JavaScript package' }] });
  fixture().append(p.el);
  p.button.click();
  const find = p.el.querySelector('.kit-pick-find');
  assert(document.activeElement === find, 'the field has the focus');
  find.value = 'java';
  find.dispatchEvent(new Event('input'));
  eq([...p.el.querySelectorAll('[role="option"]')].filter(b => !b.hidden).map(b => b.dataset.value), ['npm']);
  assert(p.el.querySelector('.kit-row-head').hidden, 'no heading over nothing');
  find.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  eq([picked, p.value], [['npm'], 'npm']);
  p.button.click();
  eq([find.value, [...p.el.querySelectorAll('[role="option"]')].filter(b => b.hidden).length], ['', 0]);
  p.button.click();
});

test('dom: the bar counts other work that needs you, never the page you are on', () => {
  const b = bar({ brand: { name: 'galley' } });
  fixture().append(b.el);
  const words = () => b.el.querySelector('.kit-also-text').textContent;
  b.setElsewhere([{ label: 'README', tone: 'you', current: true, onClick() {} }]);
  eq([words(), b.el.querySelector('.kit-also-btn').dataset.tone], ['1 open', 'idle']);
  b.setElsewhere([{ label: 'README', tone: 'you', current: true, onClick() {} }, { label: 'post', tone: 'you', onClick() {} }]);
  eq(words(), '1 needs you');
});

test('dom: the bar\'s account is a menu before the primary, and both take their short words on a phone', async () => {
  const doc = await bandWindow(390);
  const heard = [];
  const b = bar({ brand: { name: 'billet' }, primary: { label: 'New workspace', short: 'New', run() {} },
    account: { label: 'court@example.com', short: 'you', items: [{ label: 'Sign out', run: () => heard.push('out') }] } });
  doc.body.append(b.el);
  await settle();
  const primary = b.el.querySelector('.kit-primary');
  eq([primary.innerText, primary.getAttribute('aria-label')], ['New', 'New workspace']);
  const acct = b.el.querySelector('.kit-bar-account button');
  eq([acct.innerText.trim(), acct.getAttribute('aria-label')], ['you ▾', 'court@example.com']);
  acct.click();
  b.el.querySelector('.kit-bar-account [role="menuitem"]').click();
  eq(heard, ['out']);
  b.setAccount({ label: 'court@example.com' });
  eq(b.el.querySelectorAll('.kit-bar-account button').length, 0, 'plain words with nothing to press');
  fixture().replaceChildren();
});

test('dom: a card\'s end sits whole at the right of its head', () => {
  const sw = joinedSwitch({ label: 'range', size: 'compact', choices: [{ value: 'a', label: '3h' }, { value: 'b', label: '1d' }] });
  const c = card({ head: 'Health', end: sw.el, body: 'x' });
  fixture().append(h('div', { style: 'width: 400px' }, c));
  const head = c.querySelector('.kit-card-head').getBoundingClientRect(), s = sw.el.getBoundingClientRect();
  assert(s.top >= head.top - 0.5 && s.bottom <= head.bottom + 0.5 && Math.abs(s.right - head.right) < 1, `${s.top}-${s.bottom} in ${head.top}-${head.bottom}`);
});

test('dom: the ⋯ has a dot only when the connection is not well, and it moves nothing', () => {
  const b = bar({ brand: { name: 'kempt' }, primary: { label: 'Go', run() {} } });
  fixture().append(b.el);
  const left = () => b.moreControl.getBoundingClientRect().left, width = () => b.moreControl.getBoundingClientRect().width;
  b.setLive('live');
  const was = [left(), width()];
  eq(cs(dot(b)).display, 'none', 'connected: none');
  b.setLive('down');
  assert(dot(b).getBoundingClientRect().width > 0, 'offline: a dot');
  eq([left(), width()], was);
});

const WAYS = (run, other) => ({ label: 'Save and update · 1', short: 'Update · 1', run,
  more: [{ label: 'Save only', detail: 'Keep your change in your setup. Update this device later', run: other }] });
const barWith = primary => {
  const b = bar({ brand: { name: 'kempt' }, primary });
  fixture().append(b.el);
  return b;
};

test('bar: a primary with more has a ▾ holding only those ways', () => {
  const ran = [];
  const b = barWith(WAYS(() => ran.push('run'), () => ran.push('other')));
  const primaries = b.el.querySelectorAll('.kit-primary');
  eq(primaries.length, 1);
  assert(primaries[0].parentNode === b.el, 'a direct child of the bar');
  const ways = primaries[0].nextElementSibling;
  assert(ways?.matches('span.kit-primary-ways'), 'the ▾ is right after it');
  const more = ways.querySelector('.kit-primary-more');
  eq([more.textContent, more.getAttribute('aria-label')], ['▾', 'More ways: Save and update · 1']);
  more.click();
  const items = ways.querySelectorAll('[role=menuitem]');
  eq(items.length, 1);
  assert(items[0].textContent.startsWith('Save only'), items[0].textContent);
  items[0].click();
  eq(ran, ['other']);
});

test('bar: a primary without more has no ▾', () => {
  const b = barWith({ label: 'Update', run() {} });
  const ways = () => b.el.querySelectorAll('.kit-primary-ways').length;
  eq(ways(), 0);
  b.setPrimary(WAYS(() => {}, () => {}));
  eq(ways(), 1);
  b.setPrimary({ label: 'Update', run() {} });
  eq(ways(), 0, 'gone with the ways');
  b.setPrimary(WAYS(() => {}, () => {}));
  b.setPrimary(null);
  eq(ways(), 0, 'gone with the primary');
});

test('bar: a busy primary can\'t be pressed', () => {
  const ran = [];
  const p = WAYS(() => ran.push('run'), () => ran.push('other'));
  const b = barWith(p);
  const primary = b.el.querySelector('.kit-primary');
  b.el.querySelector('.kit-primary-more').click();
  assert(b.el.querySelector('.kit-row-pop:popover-open'), 'the menu is open');
  b.setPrimary({ ...p, busy: true });
  assert(!b.el.querySelector('.kit-row-pop:popover-open'), 'the menu closed');
  const more = b.el.querySelector('.kit-primary-more');
  eq([primary.disabled, more.disabled, primary.getAttribute('aria-busy')], [true, true, 'true']);
  primary.click();
  more.click();
  eq(ran, []);
  assert(!b.el.querySelector('.kit-row-pop:popover-open'), 'nor opened');
  b.setPrimary(p);
  eq([primary.disabled, primary.hasAttribute('aria-busy')], [false, false], 'pressable again');
});

test('bar: the same primary again keeps its element, focus and open menu', () => {
  const ran = [];
  const b = barWith(WAYS(() => ran.push('old'), () => ran.push('old other')));
  const more = b.el.querySelector('.kit-primary-more');
  more.focus();
  more.click();
  b.setPrimary(WAYS(() => ran.push('new'), () => ran.push('new other')));
  assert(b.el.querySelector('.kit-row-pop:popover-open'), 'still open');
  assert(document.activeElement === more && more.isConnected, 'the focus stays');
  b.el.querySelector('.kit-primary-ways [role=menuitem]').click();
  b.el.querySelector('.kit-primary').click();
  eq(ran, ['new other', 'new']);
});

test('bar: a press across a repeated call counts once', () => {
  const ran = [];
  const b = barWith(WAYS(() => ran.push('old'), () => {}));
  // where the pointer is: on the words, which a redraw would take away
  const at = b.el.querySelector('.kit-primary .kit-wide-words');
  const fire = (type, Kind = PointerEvent) => at.dispatchEvent(new Kind(type, { bubbles: true, cancelable: true }));
  fire('pointerdown');
  b.setPrimary(WAYS(() => ran.push('new'), () => {}));
  fire('pointerup');
  fire('click', MouseEvent);
  eq(ran, ['new']);
});

test('bar: the focus comes back to the primary, or its ▾, once busy ends', () => {
  const b = bar({ brand: { name: 'x' } });
  fixture().append(b.el);
  const p = { label: 'Save and update · 1', run() {}, more: [{ label: 'Save only', run() {} }] };
  for (const at of ['.kit-primary', '.kit-primary-more']) {
    b.setPrimary(p);
    b.el.querySelector(at).focus();
    b.setPrimary({ ...p, label: 'Updating…', busy: true });
    b.setPrimary({ ...p, label: 'Update this device' });
    assert(document.activeElement === b.el.querySelector(at), `${at} has the focus again`);
  }
  const other = document.createElement('input');
  fixture().append(other);
  b.el.querySelector('.kit-primary').focus();
  b.setPrimary({ ...p, busy: true });
  other.focus();
  b.setPrimary(p);
  assert(document.activeElement === other, 'what took the focus meanwhile keeps it');
});

// The width of the bar's button with its ▾, when it has one.
const controlWidth = b => [b.el.querySelector('.kit-primary'), b.el.querySelector('.kit-primary-ways')]
  .reduce((n, part) => n + (part ? part.getBoundingClientRect().width : 0), 0);

test('bar: a busy primary is as wide as it was', async () => {
  const one = { label: 'Save only', run() {} };
  for (const w of [1280, 390]) {
    const doc = await bandWindow(w);
    const b = bar({ brand: { name: 'kempt' } });
    doc.body.append(b.el);
    b.setPrimary({ label: 'Save and update · 1', more: [one], run() {} });
    const was = controlWidth(b);
    const primary = b.el.querySelector('.kit-primary');
    for (const busy of [{ label: 'Updating…' }, { label: 'Updating…', more: [one] }, { label: 'Checking…' }]) {
      b.setPrimary({ ...busy, busy: true, run() {} });
      assert(Math.abs(controlWidth(b) - was) <= 1, `${w}, ${busy.label}: ${controlWidth(b)}, was ${was}`);
    }
    b.setPrimary({ label: 'OK', run() {} });
    eq(primary.getAttribute('style') || '', '', `${w}: no width once busy ends`);
    assert(controlWidth(b) < was - 1, `${w}: its own width again`);
    b.setPrimary({ label: 'OK', busy: true, run() {} });
    b.setPrimary(null);
    eq(primary.getAttribute('style') || '', '', `${w}: none with no primary`);
  }
});

test('bar: a kept width never pushes the bar past its edge', async () => {
  const doc = await bandWindow(1280);
  const b = bar({ brand: { name: 'kempt' }, sections: [{ id: 'a', label: 'Configured' }, { id: 'b', label: 'Layers' }], active: 'a' });
  doc.body.append(b.el);
  b.setLive('live');
  const p = { label: 'Save and update · 12 changes on this device', more: [{ label: 'Save only', run() {} }], run() {} };
  b.setPrimary(p);
  b.setPrimary({ ...p, label: 'Updating…', busy: true });
  doc.defaultView.frameElement.style.width = '390px';
  await new Promise(r => setTimeout(r, 50));
  doc.defaultView.dispatchEvent(new Event('resize'));
  await new Promise(r => setTimeout(r, 50));
  for (const part of [b.moreControl, b.el.querySelector('.kit-primary'), b.el.querySelector('.kit-primary-more')]) {
    const r = part.getBoundingClientRect();
    assert(r.left >= 0 && r.right <= contentRight(b) + 0.5, `${part.className}: ${r.left}-${r.right} past ${contentRight(b)}`);
  }
});

test('bar: a plain primary has no fill, and is as big as a filled one', async () => {
  for (const w of [1280, 390]) {
    const doc = await bandWindow(w);
    const b = bar({ brand: { name: 'billet' } });
    doc.body.append(b.el);
    const primary = b.el.querySelector('.kit-primary');
    const size = () => [primary, b.el.querySelector('.kit-primary-more')].map(x => x && [box(x).width, box(x).height]);
    const fills = () => [primary, b.el.querySelector('.kit-primary-more')].filter(Boolean).map(x => cs(x).backgroundColor !== 'rgba(0, 0, 0, 0)');
    for (const more of [[], [{ label: 'Another way', run() {} }]]) {
      const p = { label: 'Sign in to a billet', short: 'Sign in', more, run() {} };
      b.setPrimary(p);
      const was = size();
      assert(fills().every(Boolean), `${w}: filled as it always was`);
      b.setPrimary({ ...p, plain: true });
      assert(!fills().some(Boolean), `${w}: plain, its ▾ too`);
      assert(cs(primary).boxShadow !== 'none', `${w}: with an edge`);
      eq(size(), was, `${w}: the same size`);
      b.setPrimary(p);
      assert(fills().every(Boolean), `${w}: filled again`);
    }
  }
});

test('bar: a primary turning plain keeps its focus and open menu', () => {
  const p = WAYS(() => {}, () => {});
  const b = barWith(p);
  const more = b.el.querySelector('.kit-primary-more');
  more.focus();
  more.click();
  b.setPrimary({ ...p, plain: true });
  assert(b.el.querySelector('.kit-primary.plain'), 'plain');
  assert(b.el.querySelector('.kit-row-pop:popover-open') && document.activeElement === more, 'the menu and the focus stay');
});
