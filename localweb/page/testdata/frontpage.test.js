import { test, eq, assert, fixture, focusEl } from './harness.js';
import { filterRow, statusPills, statusPick, groupList, rowMenu, sortSwitch, sortedList, rowSlots, comboButton } from '/_kit/frontpage.js';
import { indexRow } from '/_kit/index.js';
import { h, pickField, band } from '/_kit/dom.js';
import { createSelection } from '/_kit/selection.js';

const projects = [{ value: 'diazo', label: 'diazo', count: 3 }, { value: 'sift', label: 'sift', count: 2 }];
const rowsOf = el => [...el.querySelectorAll('.kit-filter')].map(b => [b.dataset.value, b.querySelector('.kit-index-title').textContent, b.querySelector('.kit-meta').textContent]);
const onOf = el => [...el.querySelectorAll('[aria-pressed="true"]')].map(b => b.dataset.value);
const row = text => {
  const li = document.createElement('li');
  li.textContent = text;
  return li;
};

test('filterRow: its label, All with the total, then one row per value with its count', () => {
  const el = filterRow({ label: 'Projects', items: projects, chosen: [], onToggle() {} });
  eq(el.querySelector('.kit-label').textContent, 'Projects');
  eq(rowsOf(el), [['', 'All', '5'], ['diazo', 'diazo', '3'], ['sift', 'sift', '2']]);
});

test('filterRow: All is on when none is chosen, and several can be chosen at once', () => {
  eq(onOf(filterRow({ label: 'P', items: projects, chosen: [], onToggle() {} })), ['']);
  const el = filterRow({ label: 'P', items: projects, chosen: ['diazo', 'sift'], onToggle() {} });
  eq(onOf(el), ['diazo', 'sift']);
  eq(el.querySelectorAll('.kit-index-row.on').length, 2);
});

test('filterRow: a press says which value, and All says the empty one', () => {
  const got = [];
  const el = filterRow({ label: 'P', items: projects, chosen: [], onToggle: v => got.push(v) });
  el.querySelector('[data-value="sift"]').click();
  el.querySelector('[data-value=""]').click();
  eq(got, ['sift', '']);
});

const repos = [
  { value: 'tools-ops', label: 'tools-ops', count: 4, subs: [{ value: 'tools-ops/docs', label: 'docs', count: 3 }, { value: 'tools-ops/plans', label: 'plans', count: 1 }] },
  { value: 'galley', label: 'galley', count: 2 },
];

test('filterRow: sub-items are hidden while nothing is chosen, and All counts the top items only', () => {
  const el = filterRow({ label: 'Repos', items: repos, chosen: [], onToggle() {} });
  eq(rowsOf(el), [['', 'All', '6'], ['tools-ops', 'tools-ops', '4'], ['galley', 'galley', '2']]);
  eq(el.querySelectorAll('.kit-sub').length, 0);
});

test('filterRow: a chosen item shows its sub-items right after it, indented', () => {
  const el = filterRow({ label: 'Repos', items: repos, chosen: ['tools-ops'], onToggle() {} });
  fixture().append(el);
  eq(rowsOf(el), [['', 'All', '6'], ['tools-ops', 'tools-ops', '4'], ['tools-ops/docs', 'docs', '3'], ['tools-ops/plans', 'plans', '1'], ['galley', 'galley', '2']]);
  const subs = [...el.querySelectorAll('li.kit-index-row.kit-sub')];
  eq(subs.map(li => li.querySelector('.kit-filter').dataset.value), ['tools-ops/docs', 'tools-ops/plans']);
  const pad = b => parseFloat(getComputedStyle(b.querySelector('.kit-index-main')).paddingLeft);
  const top = el.querySelector('[data-value="galley"]').closest('li');
  assert(pad(subs[0]) > pad(top), `indented: ${pad(subs[0])} > ${pad(top)}`);
  eq(getComputedStyle(subs[0]).fontSize, getComputedStyle(top).fontSize);
});

test('filterRow: sub-items show while only a sub-item is chosen, and it is on', () => {
  const el = filterRow({ label: 'Repos', items: repos, chosen: ['tools-ops/plans'], onToggle() {} });
  eq(el.querySelectorAll('.kit-sub').length, 2);
  eq(onOf(el), ['tools-ops/plans']);
});

test('filterRow: a press on a sub-item says its value', () => {
  const got = [];
  const el = filterRow({ label: 'Repos', items: repos, chosen: ['tools-ops'], onToggle: v => got.push(v) });
  el.querySelector('[data-value="tools-ops/docs"]').click();
  eq(got, ['tools-ops/docs']);
});

const pills = [{ value: '', label: 'All', count: 3 }, { value: 'needs', label: 'Needs you', count: 3 }, { value: 'built', label: 'Built', count: 0 }];
const pillsOf = el => [...el.querySelectorAll('.kit-stage')].map(b => b.textContent);

test('statusPills: each with its count, an empty one hidden', () => {
  const el = statusPills({ pills, chosen: [], onToggle() {} });
  eq(el.className, 'kit-stages');
  eq(pillsOf(el), ['All · 3', 'Needs you · 3']);
  assert(!el.querySelector('.kit-arrow'), 'no arrows');
  eq([...el.children].map(c => c.className), ['kit-stages-bar']);
});

test('statusPick: filter menus finish the joined status bar and scroll with it on a phone', async () => {
  const doc = await sortWindow(1180);
  const filters = statusPills({ pills, chosen: [], onToggle() {} });
  const choices = [{ value: '', label: 'Any' }, { value: 'install', label: 'Install' }];
  const sort = pickField({ label: 'Sort', choices, size: 'compact', labelHidden: true });
  doc.body.append(band({ title: 'Layers', under: [filters], underEnd: [sort.el] }).el);
  const [all, needs] = filters.querySelectorAll('.kit-stage');
  eq(getComputedStyle(needs).borderTopRightRadius, '6px', 'status alone ends round');
  const picked = [];
  const [kind] = ['Kind', 'Platform', 'Installer'].map(label =>
    statusPick(filters, { label, choices, onPick: v => picked.push(v) }));
  eq(sort.button.offsetHeight, 28, 'the separate picker stays compact');
  const buttons = [...filters.querySelectorAll('.kit-stage, .kit-pick-btn')];
  const boxes = buttons.map(b => b.getBoundingClientRect());
  buttons.forEach((button, i) => {
    const s = getComputedStyle(button);
    eq([boxes[i].top, boxes[i].height, s.borderWidth], [boxes[0].top, 24, '1px']);
    if (i) eq(boxes[i].left, boxes[i - 1].right - 1, 'one shared border');
    eq(s.borderRadius, ['6px 0px 0px 6px', '0px', '0px', '0px', '0px 6px 6px 0px'][i]);
    assert(s.fontFamily.includes('monospace'));
    if (i >= 2) {
      const pill = getComputedStyle(needs);
      eq([s.borderColor, s.fontSize, s.fontFamily], [pill.borderColor, pill.fontSize, pill.fontFamily]);
      assert(s.backgroundImage !== 'none', 'menu chevron');
    }
  });
  doc.defaultView.frameElement.style.width = '390px';
  eq(doc.documentElement.scrollWidth, 390);
  filters.scrollLeft = filters.scrollWidth;
  assert(filters.scrollLeft > 0 && buttons.at(-1).getBoundingClientRect().right <= filters.getBoundingClientRect().right + 1);
  kind.button.click();
  kind.el.querySelector('[data-value="install"]').click();
  eq(picked, ['install']);
  eq(kind.button.textContent, 'Install');
  eq(getComputedStyle(kind.button).backgroundColor, getComputedStyle(all).backgroundColor);
  const arrow = getComputedStyle(kind.button, '::after');
  eq([arrow.content, arrow.borderRightColor, arrow.borderRightStyle], ['""', getComputedStyle(kind.button).color, 'solid']);
  kind.set('');
  eq(kind.button.textContent, 'Kind');
  eq(getComputedStyle(kind.button).backgroundColor, getComputedStyle(needs).backgroundColor);
});

const kinds = [{ value: '', label: 'All kinds' }, { value: 'setting', label: 'Settings' }, { value: 'hook', label: 'Hooks' },
  { value: 'toml-merge', label: 'Settings files · TOML' }];

test('statusPick: the menu has no All item, and nothing chosen reads the name alone', () => {
  const filters = statusPills({ pills, chosen: [], onToggle() {} });
  fixture().append(filters);
  const kind = statusPick(filters, { label: 'Kind', choices: kinds, onPick() {} });
  eq(kind.button.textContent, 'Kind');
  eq([...kind.el.querySelectorAll('[role="option"]')].map(o => [o.dataset.value, o.textContent]),
    [['setting', 'Settings'], ['hook', 'Hooks'], ['toml-merge', 'Settings files · TOML']]);
  eq(statusPick(filters, { label: 'Platform', choices: kinds, value: null, onPick() {} }).button.textContent, 'Platform', 'a null value is nothing chosen');
});

test('statusPick: a set filter has a × that clears it', () => {
  const filters = statusPills({ pills, chosen: [], onToggle() {} });
  fixture().append(filters);
  const picked = [];
  const kind = statusPick(filters, { label: 'Kind', choices: kinds, value: 'setting', onPick: v => picked.push(v) });
  const x = filters.querySelector('.kit-pick-x');
  assert(x && !x.hidden, 'a set filter shows its ×');
  eq([x.tagName, x.getAttribute('aria-label'), x.textContent], ['BUTTON', 'Clear Kind', '×']);
  x.click();
  eq(picked, ['']);
  eq([kind.value, kind.button.textContent, kind.el.classList.contains('now'), x.hidden], ['', 'Kind', false, true]);
  assert(document.activeElement === kind.button, 'the focus goes back to the menu');
  kind.set('hook');
  assert(!x.hidden, 'a quiet set shows it again');
  kind.set('');
  assert(x.hidden, 'and a quiet clear hides it');
});

test('statusPick: its width is the same whatever is chosen, and nothing beside it moves', async () => {
  const doc = await sortWindow(1180);
  const filters = statusPills({ pills, chosen: [], onToggle() {} });
  doc.body.append(band({ title: 'Layers', under: [filters] }).el);
  const kind = statusPick(filters, { label: 'Kind', choices: kinds, onPick() {} });
  const platform = statusPick(filters, { label: 'Platform', choices: kinds, onPick() {} });
  const at = () => [kind.button.getBoundingClientRect().width, platform.button.getBoundingClientRect().left];
  const clear = at();
  for (const v of ['setting', 'hook', 'toml-merge']) {
    kind.set(v);
    eq(at(), clear, `the same with ${v}`);
  }
  const words = kind.button.querySelector('.kit-pick-label');
  assert(words.scrollWidth > words.clientWidth && getComputedStyle(words).textOverflow === 'ellipsis', 'a reading over 12 characters ends in an ellipsis');
  kind.set('hook');
  assert(words.scrollWidth <= words.clientWidth, 'a shorter one reads whole');
  const x = filters.querySelector('.kit-pick-x').getBoundingClientRect();
  assert(x.left >= words.getBoundingClientRect().right && x.right <= kind.button.getBoundingClientRect().right, 'the × sits inside the menu, after its words');
});

test('statusPick: a set filter reads its choice alone, and is named and titled with its label', () => {
  const filters = statusPills({ pills, chosen: [], onToggle() {} });
  fixture().append(filters);
  const kind = statusPick(filters, { label: 'Kind', choices: kinds, value: 'setting', onPick() {} });
  const reads = () => [kind.button.textContent, kind.button.getAttribute('aria-label'), kind.button.hasAttribute('aria-labelledby'), kind.button.title];
  eq(reads(), ['Settings', 'Kind: Settings', false, 'Kind: Settings']);
  kind.el.querySelector('[data-value="hook"]').click();
  eq(reads(), ['Hooks', 'Kind: Hooks', false, 'Kind: Hooks'], 'after a pick');
  filters.querySelector('.kit-pick-x').click();
  eq(reads(), ['Kind', 'Kind', false, 'Kind'], 'after a clear');
});

// Kempt's Layers: six pills, and its FACETS (internal/serve/assets/filters.js).
const kemptStrip = () => {
  const filters = statusPills({ chosen: [], onToggle() {}, pills: [{ value: '', label: 'All' }, { value: 'on', label: 'On' }, { value: 'off', label: 'Off' },
    { value: 'behind', label: 'New versions', count: 4 }, { value: 'overlaps', label: 'In two layers', count: 2 }, { value: 'key', label: 'Waiting for a key', count: 1 }].map(p => ({ ...p, always: true })) });
  const menus = Object.entries({
    Kind: ['Settings', 'Plugins', 'MCP servers', 'Permissions', 'Hooks', 'Rules', 'Skills', 'Subagents', 'Additions', 'pi channels', 'Installed programs', 'Downloaded programs',
      'Programs kept running', 'Git repositories', 'Settings files · JSON', 'Settings files · TOML', 'Files', 'Lines in files', 'Checks'],
    Platform: ['This device', 'macOS', 'Linux', 'Windows'],
    Installer: ['Homebrew', 'apt', 'npm', 'pi', 'Node'],
  }).map(([label, choices]) => [label, choices.map(c => ({ value: c, label: c }))]);
  return { filters, menus };
};

test('statusPick: Kempt\'s six pills and three menus, each set to its longest choice, fit a 1180 window', async () => {
  const doc = await sortWindow(1180);
  const { filters, menus } = kemptStrip();
  doc.body.append(band({ title: 'Layers', under: [filters] }).el);
  const fields = menus.map(([label, choices]) => {
    const field = statusPick(filters, { label, choices, onPick() {} });
    field.set(choices.reduce((a, b) => (b.label.length > a.label.length ? b : a)).value);
    return field;
  });
  const wide = el => el.getBoundingClientRect().width;
  const needs = fields.at(-1).button.getBoundingClientRect().right - filters.getBoundingClientRect().left;
  assert(needs <= 985, `the strip needs ${needs}px: pills ${wide(filters.querySelector('.kit-stages-bar'))}, menus ${fields.map(f => wide(f.button))}`);
});

test('statusPills: one joined bar, the count after a dot, the segments touching', () => {
  const fx = fixture();
  const el = statusPills({ pills: [{ value: '', label: 'All', count: 32 }, { value: 'open', label: 'Open', count: 8 }, { value: 'planned', label: 'Planned', count: 15 }], chosen: [], onToggle() {} });
  fx.append(el);
  const segs = [...el.querySelectorAll('.kit-stage')];
  eq(segs[1].textContent, 'Open · 8');
  const bs = segs.map(s => s.getBoundingClientRect());
  for (let i = 1; i < bs.length; i++) {
    eq(bs[i].top, bs[0].top);
    assert(Math.abs(bs[i].left - bs[i - 1].right) <= 1.01, `segment ${i} touches the one before`);
  }
});

test('statusPills: an empty one shows while it is chosen, and the chosen are on', () => {
  const el = statusPills({ pills, chosen: ['needs', 'built'], onToggle() {} });
  eq(pillsOf(el), ['All · 3', 'Needs you · 3', 'Built · 0']);
  eq(onOf(el), ['needs', 'built']);
  eq(onOf(statusPills({ pills, chosen: [], onToggle() {} })), ['']);
});

test('statusPills: a press says which value', () => {
  const got = [];
  const el = statusPills({ pills, chosen: [], onToggle: v => got.push(v) });
  el.querySelector('[data-value="needs"]').click();
  eq(got, ['needs']);
});

const groups = () => [
  { key: 'needs', title: 'Needs you', rows: [row('a'), row('b')], empty: 'Nothing waits.', edge: 'signal' },
  { key: 'built', title: 'Built', rows: [], empty: 'Nothing built.' },
];

test('groupList: named groups of rows, with their count', () => {
  const el = groupList({ groups: groups(), folded: [], onFold() {} });
  const [needs] = el.children;
  eq(needs.dataset.group, 'needs');
  eq(needs.querySelector('.kit-group-head').textContent, 'Needs you · 2');
  eq([...needs.querySelectorAll('.kit-group-rows > li')].map(l => l.textContent), ['a', 'b']);
});

test('groupList: a group with no rows shows its empty line', () => {
  const built = groupList({ groups: groups(), folded: [], onFold() {} }).children[1];
  eq(built.querySelector('.kit-empty').textContent, 'Nothing built.');
  assert(!built.querySelector('.kit-group-rows'), 'no list');
});

test('groupList: the edge goes on the groups given one', () => {
  const [needs, built] = groupList({ groups: groups(), folded: [], onFold() {} }).children;
  assert(needs.classList.contains('edge-signal'), 'the edge');
  eq(built.className, 'kit-card kit-group');
});

test('groupList: folded hides a group but its head, and a press folds and opens it in place', () => {
  const got = [];
  const el = groupList({ groups: groups(), folded: ['needs'], onFold: (k, on) => got.push([k, on]) });
  fixture().append(el);
  const needs = el.children[0];
  const head = needs.querySelector('.kit-group-head');
  eq(head.getAttribute('aria-expanded'), 'false');
  eq(getComputedStyle(needs.querySelector('.kit-group-rows')).display, 'none');
  head.click();
  eq(head.getAttribute('aria-expanded'), 'true');
  eq(getComputedStyle(needs.querySelector('.kit-group-rows')).display, 'block');
  head.click();
  eq(got, [['needs', false], ['needs', true]]);
});

const menu = (got = [], heard = []) => rowMenu({
  label: 'More for PLAN1',
  items: [
    { label: 'Rename', run: () => got.push('rename'), action: 'rename' },
    { label: 'Walk it', run: () => got.push('walk'), walk: 'w1' },
    { label: 'Delete', run: () => got.push('delete'), danger: true },
  ],
  onMenu: open => heard.push(open),
});
const parts = el => ({ btn: el.querySelector('.kit-row-more'), pop: el.querySelector('.kit-row-pop') });

test('rowMenu: a ⋯ button that names its menu, and the menu hidden until pressed', () => {
  const el = menu();
  fixture().append(el);
  const { btn, pop } = parts(el);
  eq(el.className, 'kit-row-menu');
  eq([btn.textContent, btn.getAttribute('aria-label'), btn.getAttribute('aria-haspopup'), btn.getAttribute('aria-expanded')], ['⋯', 'More for PLAN1', 'menu', 'false']);
  eq(pop.getAttribute('role'), 'menu');
  assert(pop.hidden, 'hidden');
  eq(getComputedStyle(pop).display, 'none');
});

test('rowMenu: the items are menuitems that keep their hooks, a danger one marked', () => {
  const { pop } = parts(menu());
  const items = [...pop.querySelectorAll('button')];
  eq(items.map(b => [b.textContent, b.getAttribute('role'), b.dataset.action || '', b.dataset.walk || '']), [['Rename', 'menuitem', 'rename', ''], ['Walk it', 'menuitem', '', 'w1'], ['Delete', 'menuitem', '', '']]);
  eq(items.map(b => b.classList.contains('danger')), [false, false, true]);
});

test('rowMenu: a danger item reads in the danger colour', () => {
  const el = menu();
  fixture().append(el);
  const fx = document.createElement('span');
  fx.style.color = 'var(--kit-danger)';
  el.append(fx);
  eq(getComputedStyle(el.querySelector('.danger')).color, getComputedStyle(fx).color);
  assert(getComputedStyle(el.querySelector('[data-action="rename"]')).color !== getComputedStyle(fx).color, 'a plain item is not danger');
});

test('rowMenu: a press opens it, and a second press on ⋯ closes it', () => {
  const heard = [];
  const el = menu([], heard);
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  assert(!pop.hidden, 'open');
  eq(btn.getAttribute('aria-expanded'), 'true');
  btn.click();
  assert(pop.hidden, 'closed');
  eq(btn.getAttribute('aria-expanded'), 'false');
  eq(heard, [true, false]);
});

test('rowMenu: a press outside closes it', () => {
  const el = menu();
  const fx = fixture();
  const out = document.createElement('button');
  fx.append(el, out);
  const { btn, pop } = parts(el);
  btn.click();
  out.click();
  assert(pop.hidden, 'closed');
  eq(btn.getAttribute('aria-expanded'), 'false');
});

test('rowMenu: Esc closes it', () => {
  const el = menu();
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert(pop.hidden, 'closed');
});

test('rowMenu: a press on an item closes the menu, then runs it', () => {
  const got = [];
  const el = menu(got);
  fixture().append(el);
  const { btn, pop } = parts(el);
  const items = pop.querySelectorAll('button');
  items[0].addEventListener('click', () => got.push(pop.hidden ? 'closed' : 'open'));
  btn.click();
  items[2].click();
  assert(pop.hidden, 'closed');
  eq(got, ['delete']);
  btn.click();
  items[0].click();
  eq(got, ['delete', 'rename', 'closed']);
});

test('rowMenu: opening a second menu closes the first', () => {
  const a = menu(), b = menu();
  fixture().append(a, b);
  parts(a).btn.click();
  parts(b).btn.click();
  assert(parts(a).pop.hidden, 'the first closed');
  eq(parts(a).btn.getAttribute('aria-expanded'), 'false');
  assert(!parts(b).pop.hidden, 'the second open');
  parts(b).btn.click();
});

test('rowMenu: one item is that item\'s button, whose press runs it, and no ⋯', () => {
  const got = [];
  const el = rowMenu({ label: 'More for a', items: [{ heading: 'Session' }, { label: 'Remove…', action: 'remove', danger: true, run: () => got.push('remove') }] });
  fixture().append(el);
  assert(!el.querySelector('.kit-row-more, .kit-row-pop'), 'no ⋯ and no menu');
  const btn = el.querySelector('button');
  eq([btn.className, btn.textContent, btn.dataset.action], ['kit-btn danger', 'Remove…', 'remove']);
  btn.click();
  eq(got, ['remove']);
});

test('rowMenu: one item keeps its detail as the button\'s title and description, and its disabled', () => {
  const got = [];
  const el = rowMenu({ label: 'More', items: [{ label: 'Clear Later', action: 'clear', walk: 'w9', detail: 'Nothing in Later to clear', disabled: true, run: () => got.push('clear') }] });
  fixture().append(el);
  const btn = el.querySelector('button');
  eq([btn.title, btn.disabled, btn.dataset.action, btn.dataset.walk], ['Nothing in Later to clear', true, 'clear', 'w9']);
  const ids = (btn.getAttribute('aria-describedby') || '').split(' ').filter(Boolean);
  eq(ids.map(i => document.getElementById(i)?.textContent), ['Nothing in Later to clear'], 'described by the detail');
  btn.click();
  eq(got, [], 'disabled never runs');
});

test('rowMenu: an item with href is a menuitem link that keeps its hooks', () => {
  const el = rowMenu({ label: 'More', items: [{ label: 'Record', href: '/p/1/record', action: 'record', walk: 'w2' }, { label: 'Rename', run() {} }] });
  const a = parts(el).pop.querySelector('a');
  eq([a.textContent, a.getAttribute('role'), a.getAttribute('href'), a.dataset.action, a.dataset.walk], ['Record', 'menuitem', '/p/1/record', 'record', 'w2']);
});

test('rowMenu: a link reads like the buttons, with no underline', () => {
  const el = rowMenu({ label: 'More', items: [{ label: 'Record', href: '#r' }, { label: 'Rename', run() {} }] });
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  const a = getComputedStyle(pop.querySelector('a')), b = getComputedStyle(pop.querySelector('button'));
  eq([a.display, a.textDecorationLine, a.color, a.fontSize, a.paddingLeft], ['block', 'none', b.color, b.fontSize, b.paddingLeft]);
  btn.click();
});

test('rowMenu: a separator is a line between the items', () => {
  const el = rowMenu({ label: 'More', items: [{ label: 'A', run() {} }, { separator: true }, { label: 'B', run() {} }] });
  fixture().append(el);
  const { btn, pop } = parts(el);
  eq([...pop.children].map(c => [c.tagName, c.getAttribute('role')]), [['BUTTON', 'menuitem'], ['HR', 'separator'], ['BUTTON', 'menuitem']]);
  btn.click();
  const hr = getComputedStyle(pop.querySelector('hr'));
  eq([hr.borderTopWidth, hr.borderBottomWidth, hr.marginTop], ['1px', '0px', '4px']);
  btn.click();
});

test('rowMenu: a disabled item is greyed out and never runs', () => {
  const got = [];
  const el = rowMenu({ label: 'More', items: [{ label: 'Remove all', run: () => got.push('remove'), disabled: true }, { label: 'Rename', run() {} }] });
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  const item = pop.querySelector('button');
  assert(item.disabled, 'disabled');
  item.click();
  item.dispatchEvent(new MouseEvent('click', { bubbles: true }));
  eq(got, []);
  const fx = document.createElement('span');
  fx.style.color = 'var(--kit-muted)';
  el.append(fx);
  eq(getComputedStyle(item).color, getComputedStyle(fx).color);
  eq(getComputedStyle(item).cursor, 'default');
  btn.click();
});

test('rowMenu: open draws it open, without onMenu, and Esc still closes it', () => {
  const heard = [];
  const el = rowMenu({ label: 'More', open: true, items: [{ label: 'A', run() {} }, { label: 'B', run() {} }], onMenu: o => heard.push(o) });
  fixture().append(el);
  const { btn, pop } = parts(el);
  assert(!pop.hidden, 'open');
  eq(btn.getAttribute('aria-expanded'), 'true');
  assert(!el.contains(document.activeElement), 'takes no focus');
  eq(heard, []);
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert(pop.hidden, 'closed');
  eq(heard, [false]);
});

test('rowMenu: open closes the menu already open, and a second opening closes it', () => {
  const a = menu();
  fixture().append(a);
  parts(a).btn.click();
  const b = rowMenu({ label: 'More', open: true, items: [{ label: 'A', run() {} }, { label: 'B', run() {} }] });
  fixture().append(b);
  assert(parts(a).pop.hidden, 'the open one closed');
  assert(!parts(b).pop.hidden, 'drawn open');
  const c = menu();
  fixture().append(c);
  parts(c).btn.click();
  assert(parts(b).pop.hidden, 'the drawn-open one closed');
  eq(parts(b).btn.getAttribute('aria-expanded'), 'false');
  parts(c).btn.click();
});

test('rowMenu: a caller keeping open from onMenu keeps it open through redraws', () => {
  let isOpen = false;
  const draw = () => {
    const el = rowMenu({ label: 'More', open: isOpen, items: [{ label: 'A', run() {} }, { label: 'B', run() {} }], onMenu: o => { isOpen = o; } });
    fixture().replaceChildren(el);
    return el;
  };
  parts(draw()).btn.click();
  eq(isOpen, true);
  draw();
  draw();
  const el = draw();
  eq(isOpen, true);
  assert(!parts(el).pop.hidden, 'still open after three redraws');
  parts(el).btn.click();
  eq(isOpen, false);
});

test('rowMenu: open is closed by a press outside', () => {
  const el = rowMenu({ label: 'More', open: true, items: [{ label: 'A', run() {} }, { label: 'B', run() {} }] });
  const out = document.createElement('button');
  fixture().append(el, out);
  assert(!el.querySelector('.kit-row-pop').hidden, 'drawn open');
  out.click();
  assert(el.querySelector('.kit-row-pop').hidden, 'closed');
});

test('rowMenu: buttonClass replaces the ⋯ button\'s class', () => {
  const el = rowMenu({ label: 'More', buttonClass: 'kit-ctl dz-band-more', items: [{ label: 'A', run() {} }, { label: 'B', run() {} }] });
  const btn = el.querySelector('button[aria-haspopup="menu"]');
  eq(btn.className, 'kit-ctl dz-band-more');
  eq(el.querySelector('.kit-row-more'), null);
});

const mutedOf = el => {
  const fx = document.createElement('span');
  fx.style.color = 'var(--kit-muted)';
  el.append(fx);
  return getComputedStyle(fx).color;
};

test('rowMenu: an item with detail shows its label and the muted detail line, and a press still runs it', () => {
  const got = [];
  const line = 'Save it as an idea for later, to come back to once the work it waits on has landed.';
  const el = rowMenu({ label: 'More', items: [{ label: 'Move to planned', detail: line, run: () => got.push('planned'), action: 'planned' }, { label: 'Rename', run() {} }] });
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  const item = pop.querySelector('button');
  eq([item.getAttribute('role'), item.dataset.action, item.firstChild.textContent, item.querySelector('.kit-row-detail').textContent], ['menuitem', 'planned', 'Move to planned', line]);
  const d = getComputedStyle(item.querySelector('.kit-row-detail'));
  eq([d.display, d.fontSize, d.color, d.whiteSpace], ['block', '12px', mutedOf(el), 'normal']);
  eq(pop.getBoundingClientRect().width, 340, 'a menu with details takes its lines\' width, capped');
  assert(item.querySelector('.kit-row-detail').getBoundingClientRect().height > 20, 'the detail wraps');
  item.querySelector('.kit-row-detail').click();
  assert(pop.hidden, 'closed');
  eq(got, ['planned']);
});

test('rowMenu: a link item with detail shows its label and the detail line, and a press still runs it', () => {
  const got = [];
  const el = rowMenu({ label: 'More', items: [{ label: 'Record', href: '#r', detail: 'Open its record.', run: () => got.push('record') }, { label: 'Rename', run() {} }] });
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  const a = pop.querySelector('a');
  eq([a.getAttribute('role'), a.firstChild.textContent, a.querySelector('.kit-row-detail').textContent], ['menuitem', 'Record', 'Open its record.']);
  a.click();
  assert(pop.hidden, 'closed');
  eq(got, ['record']);
});

test('rowMenu: a heading is a muted label, not a menuitem, never focused, and a press on it leaves the menu open', () => {
  const got = [];
  const el = rowMenu({ label: 'More', items: [{ heading: 'Start fresh as' }, { label: 'System', run: () => got.push('system') }, { label: 'Rename', run() {} }] });
  fixture().append(el);
  const { btn, pop } = parts(el);
  btn.click();
  const head = pop.querySelector('.kit-row-head');
  eq([head.tagName, head.getAttribute('role'), head.textContent, head.tabIndex], ['DIV', 'presentation', 'Start fresh as', -1]);
  eq([...pop.querySelectorAll('[role="menuitem"]')].map(m => m.textContent), ['System', 'Rename']);
  head.focus();
  assert(document.activeElement !== head, 'not focusable');
  const s = getComputedStyle(head), b = getComputedStyle(pop.querySelector('button'));
  eq([s.color, s.paddingLeft], [mutedOf(el), b.paddingLeft]);
  head.click();
  assert(!pop.hidden, 'still open');
  eq(got, []);
  btn.click();
});

test('rowMenu: an item with no detail draws exactly as before', () => {
  const el = rowMenu({ label: 'More', items: [{ label: 'Rename', run() {} }, { label: 'Record', href: '#r' }] });
  const { pop } = parts(el);
  eq([...pop.children].map(c => c.innerHTML), ['Rename', 'Record']);
  eq(pop.querySelector('.kit-row-detail'), null);
});

// A window w by ht with the kit's styles, for a menu's place in it.
async function menuWindow(w, ht = 600) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:${ht}px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}'
    + '.r{display:flex;justify-content:space-between;align-items:center;height:40px;padding:0 12px}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  return { win, doc: win.contentDocument, view: win.contentWindow };
}
const DETAILS = [
  { label: 'Move to planned', detail: 'Save it as an idea for later, to come back to once the work it waits on has landed.', run() {} },
  { label: 'Rename', run() {} },
  { separator: true },
  { label: 'Delete', danger: true, run() {} },
];
const line = (text, ...kids) => {
  const d = document.createElement('div');
  d.className = 'r';
  d.append(text, ...kids);
  return d;
};
const box = el => { const r = el.getBoundingClientRect(); return [r.left, r.top, r.width, r.height]; };
const inside = (m, view, doc) => m.left >= -0.5 && m.top >= -0.5 && m.right <= doc.documentElement.clientWidth + 0.5 && m.bottom <= view.innerHeight + 0.5;

for (const w of [1280, 390]) {
  test(`rowMenu at ${w}px: opening at the foot of a tall page moves nothing, and the menu opens above its button inside the window`, async () => {
    const { doc, view } = await menuWindow(w);
    const el = rowMenu({ label: 'More', items: DETAILS });
    const tall = document.createElement('div');
    tall.style.height = '1500px';
    const a = line('Pane one'), b = line('Pane two'), last = line('Pane three', el);
    doc.body.append(tall, a, b, last);
    view.scrollTo(0, 99999);
    const root = doc.documentElement;
    const before = [root.scrollHeight, view.scrollY, box(tall), box(a), box(b), box(last), box(el)];
    assert(view.scrollY > 0, 'scrolled to the foot');
    const { btn, pop } = parts(el);
    btn.click();
    await new Promise(r => setTimeout(r, 30));
    eq([root.scrollHeight, view.scrollY, box(tall), box(a), box(b), box(last), box(el)], before, 'nothing moved on open');
    assert(pop.matches(':popover-open'), 'in the top layer');
    const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
    assert(inside(m, view, doc), `inside the window (${[m.left, m.top, m.right, m.bottom]})`);
    eq(Math.round(r.top - m.bottom), 4, '4px above the button: no room below');
    eq(Math.round(m.right), Math.round(r.right), 'on the button\'s right edge');
    eq(m.width, 340, 'a menu with details keeps its width');
    btn.click();
    await new Promise(r2 => setTimeout(r2, 30));
    eq([root.scrollHeight, view.scrollY, box(tall), box(a), box(b), box(last), box(el)], before, 'nothing moved on close');
    fixture().replaceChildren();
  });
}

test('rowMenu: with room below, the menu hangs 4px below its button on its right edge', async () => {
  const { doc, view } = await menuWindow(1280);
  const el = menu();
  doc.body.append(line('Pane', el));
  const { btn, pop } = parts(el);
  btn.click();
  const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  eq([Math.round(m.top - r.bottom), Math.round(m.right)], [4, Math.round(r.right)]);
  eq(m.width, 140, 'a menu with no details keeps its 140px');
  assert(inside(m, view, doc), 'inside the window');
  btn.click();
  fixture().replaceChildren();
});

test('rowMenu at 390px: a menu whose button is at the window\'s left opens on the button\'s left edge, inside the window', async () => {
  const { doc, view } = await menuWindow(390);
  const el = rowMenu({ label: 'More', items: DETAILS });
  const row = line('', el);
  row.style.justifyContent = 'flex-start';
  doc.body.append(row);
  const { btn, pop } = parts(el);
  btn.click();
  const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  assert(inside(m, view, doc), `inside the window (${[m.left, m.right]})`);
  eq(Math.round(m.left), Math.round(r.left), 'on the left edge');
  btn.click();
  fixture().replaceChildren();
});

test('rowMenu: a menu of many items is never taller than the window and scrolls inside itself', async () => {
  const { doc, view } = await menuWindow(400, 300);
  const el = rowMenu({ label: 'More', items: Array.from({ length: 30 }, (_, i) => ({ label: `Item ${i}`, run() {} })) });
  doc.body.append(line('Pane', el));
  const { btn, pop } = parts(el);
  const high = doc.documentElement.scrollHeight;
  btn.click();
  const m = pop.getBoundingClientRect();
  assert(inside(m, view, doc), `inside the window (${m.top}-${m.bottom})`);
  assert(m.height <= view.innerHeight, 'no taller than the window');
  assert(pop.scrollHeight > pop.clientHeight, 'it scrolls inside itself');
  eq(doc.documentElement.scrollHeight, high, 'the page is no longer');
  pop.scrollTop = 40;
  pop.dispatchEvent(new Event('scroll'));
  eq(pop.scrollTop, 40, 'scrolling the menu keeps its place');
  btn.click();
  fixture().replaceChildren();
});

test('rowMenu: a menu in a scrolling container opens at its button, and follows it when the container scrolls', async () => {
  const { doc } = await menuWindow(800);
  const el = menu();
  const pane = document.createElement('div');
  pane.style.cssText = 'height:200px;overflow:auto;margin:20px;width:400px';
  const pad = document.createElement('div');
  pad.style.height = '300px';
  const foot = document.createElement('div');
  foot.style.height = '300px';
  pane.append(pad, line('Row', el), foot);
  doc.body.append(pane);
  pane.scrollTop = 250;
  const { btn, pop } = parts(el);
  btn.click();
  eq(pane.scrollTop, 250, 'the container did not scroll');
  const at = () => {
    const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
    return [Math.round(m.top - r.bottom), Math.round(m.right - r.right)];
  };
  eq(at(), [4, 0], 'at its button');
  pane.scrollTop = 290;
  pane.dispatchEvent(new Event('scroll'));
  eq(at(), [4, 0], 'still at its button after a scroll');
  assert(!pop.hidden, 'and still open');
  btn.click();
  fixture().replaceChildren();
});

test('rowMenu: hidden while closed, in the top layer while open, and the keyboard as before', () => {
  const got = [];
  const el = menu(got);
  fixture().append(el);
  const { btn, pop } = parts(el);
  eq([...el.children], [btn, pop], 'the button, then the menu, inside the wrapper');
  assert(pop.hidden && el.querySelector('.kit-row-pop[hidden]') === pop && !pop.matches(':popover-open'), 'hidden while closed');
  btn.focus();
  btn.click();
  assert(!pop.hidden && pop.matches(':popover-open'), 'open in the top layer');
  assert(document.activeElement === btn, 'opening leaves the focus on the button');
  const items = [...pop.querySelectorAll('[role="menuitem"]')];
  items[0].focus();
  assert(document.activeElement === items[0], 'an item takes the focus');
  const r = items[0].getBoundingClientRect();
  assert(items[0].contains(document.elementFromPoint(r.left + 4, r.top + 4)), 'the item is on top');
  btn.focus();
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert(pop.hidden && !pop.matches(':popover-open'), 'Esc closes it');
  eq(getComputedStyle(pop).display, 'none');
  assert(document.activeElement === btn, 'the focus stays on the button');
  eq(got, []);
});

test('rowMenu: opening a pickField closes an open row menu, and the other way round', () => {
  const el = menu();
  const p = pickField({ label: 'Kind', choices: [{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }], value: 'a' });
  fixture().append(el, p.el);
  const { btn, pop } = parts(el);
  const pb = p.el.querySelector('.kit-pick-btn'), pp = p.el.querySelector('.kit-pick-pop');
  btn.click();
  pb.click();
  assert(pop.hidden && !pop.matches(':popover-open'), 'the row menu closed');
  assert(!pp.hidden, 'the dropdown open');
  btn.click();
  assert(pp.hidden && !pp.matches(':popover-open'), 'the dropdown closed');
  assert(!pop.hidden, 'the row menu open');
  btn.click();
});

test('rowMenu: open, drawn before it is in the page, shows at its button once it is', async () => {
  const el = rowMenu({ label: 'More', open: true, items: [{ label: 'A', run() {} }, { label: 'B', run() {} }] });
  const { btn, pop } = parts(el);
  assert(!pop.hidden, 'open before it is in the page');
  const row = line('Row', el);
  row.style.cssText = 'display:flex;justify-content:space-between';
  fixture().append(row);
  await new Promise(r => setTimeout(r, 0));
  assert(pop.matches(':popover-open'), 'in the top layer');
  const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  eq([Math.round(m.top - r.bottom), Math.round(m.right - r.right)], [4, 0], 'at its button');
  btn.click();
  assert(pop.hidden, 'closed');
});

const orders = [{ value: 'needs', label: 'needs you' }, { value: 'recent', label: 'recent' }, { value: 'name', label: 'name' }];
const chipsOf = el => [...el.querySelectorAll('button.kit-chip')].map(b => [b.dataset.value, b.textContent, b.classList.contains('on'), b.getAttribute('aria-pressed')]);

test('sortSwitch: the muted label sort, then one chip per order, the chosen one on', () => {
  const el = sortSwitch({ orders, chosen: 'recent', onPick() {} });
  eq(el.className, 'kit-sort');
  eq(el.firstChild.className, 'kit-sort-label');
  eq(el.firstChild.textContent, 'sort');
  eq(chipsOf(el), [['needs', 'needs you', false, 'false'], ['recent', 'recent', true, 'true'], ['name', 'name', false, 'false']]);
});

test('sortSwitch: label replaces sort', () => {
  eq(sortSwitch({ orders, chosen: 'name', onPick() {}, label: 'order' }).querySelector('.kit-sort-label').textContent, 'order');
});

test('sortSwitch: a press says which order, and the caller keeps it', () => {
  const got = [];
  const el = sortSwitch({ orders, chosen: 'needs', onPick: v => got.push(v) });
  el.querySelector('[data-value="name"]').click();
  eq(got, ['name']);
  eq(chipsOf(el).map(c => c[2]), [true, false, false]);
});

test('sortSwitch: one line, its label muted beside the chips', () => {
  const el = sortSwitch({ orders, chosen: 'needs', onPick() {} });
  fixture().append(el);
  const s = getComputedStyle(el);
  eq([s.display, s.alignItems, s.flexWrap], ['flex', 'center', 'wrap']);
  const fx = document.createElement('span');
  fx.style.color = 'var(--kit-muted)';
  el.append(fx);
  eq(getComputedStyle(el.querySelector('.kit-sort-label')).color, getComputedStyle(fx).color);
  eq(getComputedStyle(el.querySelector('.kit-chip')).marginTop, '0px');
});

const docs = [{ name: 'b.md', at: 1 }, { name: 'c.md', at: 3 }, { name: 'a.md', at: 2 }];
const docOrders = [
  { value: 'recent', label: 'recent', compare: (a, b) => b.at - a.at },
  { value: 'name', label: 'name', compare: (a, b) => a.name.localeCompare(b.name) },
];
const docRow = d => indexRow({ id: d.name, title: d.name });
const sorted = (o = {}) => sortedList({ name: 'kittest', orders: docOrders, items: docs, row: docRow, empty: 'No documents.', ...o });
const namesOf = el => [...el.querySelectorAll('.kit-group-rows > li .kit-index-title')].map(t => t.textContent);
const fresh = () => localStorage.removeItem('kittest.sort');

test('sortedList: the sort switch, then one card of rows in the first order by default', () => {
  fresh();
  const { el } = sorted();
  eq(el.className, 'kit-sorted');
  eq([...el.children].map(c => c.className), ['kit-sort', 'kit-card']);
  eq(el.children[1].tagName, 'SECTION');
  eq(namesOf(el), ['c.md', 'a.md', 'b.md']);
  eq(el.querySelector('.kit-chip.on').dataset.value, 'recent');
});

test('sortedList: a press on another order re-sorts in place and is remembered', () => {
  fresh();
  const { el } = sorted();
  el.querySelector('[data-value="name"]').click();
  eq(namesOf(el), ['a.md', 'b.md', 'c.md']);
  eq(el.querySelector('.kit-chip.on').dataset.value, 'name');
  eq(localStorage.getItem('kittest.sort'), 'name');
  eq(namesOf(sorted().el), ['a.md', 'b.md', 'c.md'], 'a new list with the same name');
  fresh();
});

test('sortedList: an unknown remembered order falls back to the first', () => {
  localStorage.setItem('kittest.sort', 'gone');
  const { el } = sorted();
  eq(namesOf(el), ['c.md', 'a.md', 'b.md']);
  eq(el.querySelector('.kit-chip.on').dataset.value, 'recent');
  fresh();
});

test('sortedList: set redraws with new items and keeps the order', () => {
  fresh();
  const list = sorted();
  list.el.querySelector('[data-value="name"]').click();
  list.set([...docs, { name: '0.md', at: 9 }]);
  eq(namesOf(list.el), ['0.md', 'a.md', 'b.md', 'c.md']);
  eq(list.el.querySelector('.kit-chip.on').dataset.value, 'name');
  list.set([]);
  eq(list.el.querySelector('.kit-card .kit-empty').textContent, 'No documents.');
  fresh();
});

test('sortedList: no items shows the empty line in the card, label names the switch', () => {
  fresh();
  const { el } = sorted({ items: [], label: 'order' });
  eq(el.querySelector('.kit-card > .kit-empty').textContent, 'No documents.');
  assert(!el.querySelector('.kit-group-rows'), 'no list');
  eq(el.querySelector('.kit-sort-label').textContent, 'order');
});

test('sortedList: the items given are not reordered', () => {
  fresh();
  const items = [...docs];
  sorted({ items });
  eq(items.map(d => d.name), ['b.md', 'c.md', 'a.md']);
});

test('sortedList: a list with no groups draws no group heading, grip or menu', () => {
  fresh();
  const { el } = sorted();
  assert(!el.querySelector('.kit-group-line, .kit-group-grip, .kit-row-menu'), 'none');
  eq(el.querySelectorAll('section').length, 1);
});

const plans = [
  { name: 'b', at: 2, status: 'agent', project: 'tools · diazo' },
  { name: 'a', at: 1, status: 'agent', project: 'tools · galley' },
  { name: 'c', at: 3, status: 'needs', project: 'tools · diazo' },
  { name: 'd', at: 4, status: 'done', project: 'tools' },
  { name: 'e', at: 5, status: 'parked', project: 'tools · galley' },
];
const statusLabels = { needs: 'Needs you', agent: 'With the agent', waiting: 'Waiting', parked: 'Parked', done: 'Completed' };
const byStatus = (o = {}) => ({ name: 'status', key: p => ({ key: p.status, label: statusLabels[p.status] }), order: ['needs', 'agent', 'waiting', 'parked', 'done'], uncounted: ['done'], folded: ['done'], ...o });
const byProject = { name: 'project', key: p => ({ key: p.project, label: p.project }), order: [] };
const planRow = p => indexRow({ id: p.name, title: p.name });
const gfresh = () => { for (const k of Object.keys(localStorage)) if (k.startsWith('kitgroups.')) localStorage.removeItem(k); };
const grouped = (o = {}) => sortedList({ name: 'kitgroups', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus(), ...o });
const groupKeys = el => [...el.querySelectorAll('section.kit-group')].map(s => s.dataset.group);
const headsOf = el => [...el.querySelectorAll('.kit-group-head')].map(b => b.textContent);
const rowsIn = (el, key) => [...el.querySelector(`[data-group="${key}"]`).querySelectorAll('.kit-group-rows .kit-index-title')].map(t => t.textContent);
const menuOf = (el, key) => el.querySelector(`[data-group="${key}"] .kit-group-line > .kit-row-menu`);
const press = (el, key, action) => {
  menuOf(el, key).querySelector('.kit-group-grip').click();
  document.querySelector(`.kit-row-pop:not([hidden]) [data-action="${action}"]`).click();
};

test('sortedList groups: the switch, then one folding card per group with rows, in the order given', () => {
  gfresh();
  const { el } = grouped();
  fixture().append(el);
  eq(el.children[0].className, 'kit-sort');
  eq(groupKeys(el), ['needs', 'agent', 'parked', 'done']);
  eq(el.querySelector('section').className.split(' ').slice(0, 2), ['kit-card', 'kit-group']);
  eq(headsOf(el), ['Needs you · 1', 'With the agent · 2', 'Parked · 1', 'Completed']);
  const line = el.querySelector('[data-group="agent"] .kit-group-line');
  eq([...line.children].map(c => c.className), ['kit-row-menu kit-group-grip-menu', 'kit-label kit-group-head'], 'the ⠿ and the fold, no ⋯');
  const grip = line.children[0].querySelector('.kit-group-grip');
  eq([grip.tagName, grip.textContent, grip.getAttribute('draggable'), grip.getAttribute('aria-haspopup'), grip.getAttribute('aria-label')], ['BUTTON', '⠿', 'true', 'menu', 'Move With the agent']);
  assert(!el.querySelector('.kit-group-more'), 'no group ⋯');
  gfresh();
});

test('sortedList groups: an empty group is hidden, and a key no order names goes after the rest, A to Z', () => {
  gfresh();
  const { el } = grouped({ items: [...plans, { name: 'z', at: 0, status: 'zeta' }, { name: 'y', at: 0, status: 'alpha' }], groups: byStatus({ key: p => ({ key: p.status, label: statusLabels[p.status] ?? p.status }) }) });
  eq(groupKeys(el), ['needs', 'agent', 'parked', 'done', 'alpha', 'zeta']);
  assert(!el.querySelector('[data-group="waiting"]'), 'waiting has none');
  gfresh();
});

test('sortedList groups: rows inside each group are sorted by the chosen order', () => {
  gfresh();
  localStorage.removeItem('kitgroups.sort');
  const { el } = grouped();
  eq(rowsIn(el, 'agent'), ['b', 'a']);
  el.querySelector('.kit-sort [data-value="name"]').click();
  eq(rowsIn(el, 'agent'), ['a', 'b']);
  eq(groupKeys(el), ['needs', 'agent', 'parked', 'done']);
  localStorage.removeItem('kitgroups.sort');
  gfresh();
});

test('sortedList groups: pressing the ⠿ opens Move up, Move down, Move to top and Reset order, by name alone', () => {
  gfresh();
  const { el } = grouped();
  fixture().append(el);
  menuOf(el, 'agent').querySelector('.kit-group-grip').click();
  const items = [...document.querySelectorAll('.kit-row-pop:not([hidden]) [role="menuitem"]')];
  eq(items.map(i => [i.dataset.action, i.textContent]), [
    ['up', 'Move up'],
    ['down', 'Move down'],
    ['top', 'Move to top'],
    ['reset', 'Reset order'],
  ]);
  document.body.click();
  gfresh();
});

test('sortedList groups: Move up, Move down and Move to top change the order and keep it across set', () => {
  gfresh();
  const list = grouped();
  fixture().append(list.el);
  press(list.el, 'agent', 'up');
  eq(groupKeys(list.el), ['agent', 'needs', 'parked', 'done']);
  press(list.el, 'agent', 'down');
  eq(groupKeys(list.el), ['needs', 'agent', 'parked', 'done']);
  press(list.el, 'parked', 'down');
  eq(groupKeys(list.el), ['needs', 'agent', 'done', 'parked']);
  press(list.el, 'done', 'top');
  eq(groupKeys(list.el), ['done', 'needs', 'agent', 'parked']);
  list.set(plans);
  eq(groupKeys(list.el), ['done', 'needs', 'agent', 'parked']);
  eq(groupKeys(grouped().el), ['done', 'needs', 'agent', 'parked'], 'a new list with the same name');
  eq(JSON.parse(localStorage.getItem('kitgroups.order.status')).slice(0, 3), ['done', 'needs', 'agent']);
  gfresh();
});

test('sortedList groups: a move skips a hidden group, which keeps its place', () => {
  gfresh();
  const list = grouped();
  fixture().append(list.el);
  press(list.el, 'parked', 'up');
  eq(groupKeys(list.el), ['needs', 'parked', 'agent', 'done']);
  list.set([...plans, { name: 'w', at: 0, status: 'waiting' }]);
  eq(groupKeys(list.el), ['needs', 'parked', 'agent', 'waiting', 'done']);
  gfresh();
});

test('sortedList groups: Reset order goes back to the order given and forgets the kept one', () => {
  gfresh();
  const list = grouped();
  fixture().append(list.el);
  press(list.el, 'done', 'top');
  press(list.el, 'done', 'reset');
  eq(groupKeys(list.el), ['needs', 'agent', 'parked', 'done']);
  eq(localStorage.getItem('kitgroups.order.status'), null);
  gfresh();
});

const dragMoves = (o = {}) => {
  gfresh();
  const list = grouped(o);
  fixture().append(list.el);
  const drag = (from, to, half) => {
    const dt = new DataTransfer();
    list.el.querySelector(`[data-group="${from}"] .kit-group-grip`).dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }));
    const target = list.el.querySelector(`[data-group="${to}"]`);
    const r = target.getBoundingClientRect();
    const y = half === 'top' ? r.top + 2 : r.bottom - 2;
    target.dispatchEvent(new DragEvent('dragover', { bubbles: true, cancelable: true, dataTransfer: dt, clientY: y }));
    target.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer: dt, clientY: y }));
  };
  drag('parked', 'needs', 'top');
  eq(groupKeys(list.el), ['parked', 'needs', 'agent', 'done']);
  drag('parked', 'agent', 'bottom');
  eq(groupKeys(list.el), ['needs', 'agent', 'parked', 'done']);
  drag('needs', 'done', 'bottom');
  eq(groupKeys(list.el), ['agent', 'parked', 'done', 'needs']);
  list.set(plans);
  eq(groupKeys(list.el), ['agent', 'parked', 'done', 'needs']);
  gfresh();
};

test('sortedList groups: a drag by the grip moves a group before or after the one it is dropped on', () => dragMoves());

test('sortedList groups: with menu, a drag by the grip still moves a group', () => dragMoves({ groups: byStatus({ menu: () => [{ label: 'Edit', action: 'edit', run: () => {} }] }) }));

test('sortedList groups: with menu, the grip only drags and a ⋯ at the end of the heading holds the Move items, a line, then the page\'s items', () => {
  gfresh();
  const ran = [];
  const menu = key => [
    { label: 'Add a profile', action: 'add', run: () => ran.push(['add', key]) },
    { label: 'Delete', action: 'delete', danger: true, run: () => ran.push(['delete', key]) },
  ];
  const { el } = grouped({ groups: byStatus({ menu }) });
  fixture().append(el);
  const line = el.querySelector('[data-group="agent"] .kit-group-line');
  eq([...line.children].map(c => c.className), ['kit-group-grip', 'kit-label kit-group-head', 'kit-row-menu'], 'grip, fold, ⋯');
  const grip = line.children[0];
  eq([grip.tagName, grip.textContent, grip.draggable, grip.getAttribute('aria-haspopup'), grip.title, grip.getAttribute('aria-hidden')], ['SPAN', '⠿', true, null, 'Drag to move', 'true']);
  const more = line.children[2].querySelector('button');
  eq([more.className, more.textContent, more.getAttribute('aria-label')], ['kit-row-more kit-group-more', '⋯', 'More for With the agent']);
  more.click();
  const pop = document.querySelector('.kit-row-pop:not([hidden])');
  eq([...pop.children].map(c => c.getAttribute('role') === 'separator' || c.classList.contains('kit-row-sep') ? '—' : c.dataset.action), ['up', 'down', 'top', 'reset', '—', 'add', 'delete']);
  pop.querySelector('[data-action="add"]').click();
  eq(ran, [['add', 'agent']]);
  gfresh();
});

test('sortedList groups: menu is given each group\'s key and the items in it', () => {
  gfresh();
  const seen = {};
  grouped({ groups: byStatus({ menu: (key, rows) => { seen[key] = rows.map(p => p.name).sort(); return []; } }) });
  eq(seen, { needs: ['c'], agent: ['a', 'b'], parked: ['e'], done: ['d'] });
  gfresh();
});

test('sortedList groups: a fold is kept across set, and groups.folded starts folded until one is kept', () => {
  gfresh();
  const list = grouped();
  fixture().append(list.el);
  const sec = key => list.el.querySelector(`[data-group="${key}"]`);
  assert(sec('done').classList.contains('kit-folded'), 'done starts folded');
  eq(sec('done').querySelector('.kit-group-head').getAttribute('aria-expanded'), 'false');
  eq(getComputedStyle(sec('done').querySelector('.kit-group-rows')).display, 'none');
  eq(getComputedStyle(sec('done').querySelector('.kit-group-line')).display, 'flex');
  assert(!sec('agent').classList.contains('kit-folded'), 'agent starts open');
  sec('agent').querySelector('.kit-group-head').click();
  sec('done').querySelector('.kit-group-head').click();
  eq([localStorage.getItem('kitgroups.folded.agent'), localStorage.getItem('kitgroups.folded.done')], ['1', '']);
  list.set(plans);
  assert(sec('agent').classList.contains('kit-folded'), 'agent kept folded');
  assert(!sec('done').classList.contains('kit-folded'), 'done kept open');
  gfresh();
});

test('sortedList groups: set with another grouping draws its own kept order, and the sort stays', () => {
  gfresh();
  const list = grouped();
  fixture().append(list.el);
  list.el.querySelector('.kit-sort [data-value="name"]').click();
  press(list.el, 'done', 'top');
  list.set(plans, byProject);
  eq(groupKeys(list.el), ['tools', 'tools · diazo', 'tools · galley']);
  eq(headsOf(list.el), ['tools · 1', 'tools · diazo · 2', 'tools · galley · 2']);
  eq(rowsIn(list.el, 'tools · diazo'), ['b', 'c']);
  press(list.el, 'tools · galley', 'top');
  eq(groupKeys(list.el), ['tools · galley', 'tools', 'tools · diazo']);
  list.set(plans, byStatus());
  eq(groupKeys(list.el), ['done', 'needs', 'agent', 'parked']);
  list.set(plans, byProject);
  eq(groupKeys(list.el), ['tools · galley', 'tools', 'tools · diazo']);
  eq(list.el.querySelector('.kit-chip.on').dataset.value, 'name');
  localStorage.removeItem('kitgroups.sort');
  gfresh();
});

test('sortedList groups: a kept key that no longer exists is dropped, and a new one goes where order puts it', () => {
  gfresh();
  localStorage.setItem('kitgroups.order.status', JSON.stringify(['gone', 'done', 'agent', 'needs']));
  const { el } = grouped();
  eq(groupKeys(el), ['done', 'agent', 'parked', 'needs'], 'parked follows agent, as order has it');
  gfresh();
});

test('sortedList groups: a move keeps the kept place of every group a filter is hiding', () => {
  gfresh();
  const proj = { name: 'project', key: p => ({ key: p.project, label: p.project }), order: [] };
  const four = ['a', 'b', 'c', 'd'].map((k, i) => ({ name: `p${k}`, at: i, project: k }));
  localStorage.setItem('kitgroups.order.project', JSON.stringify(['a', 'b', 'c', 'd']));
  const list = grouped({ items: four.filter(p => p.project === 'b' || p.project === 'd'), groups: proj });
  fixture().append(list.el);
  eq(groupKeys(list.el), ['b', 'd']);
  press(list.el, 'd', 'top');
  eq(groupKeys(list.el), ['d', 'b']);
  list.set(four);
  eq(groupKeys(list.el), ['d', 'a', 'b', 'c']);
  eq(JSON.parse(localStorage.getItem('kitgroups.order.project')), ['d', 'a', 'b', 'c']);
  gfresh();
});

test('sortedList groups: no items shows the empty line in one card', () => {
  gfresh();
  const { el } = grouped({ items: [] });
  eq(el.querySelector('.kit-card > .kit-empty').textContent, 'No plans.');
  eq(el.querySelectorAll('section').length, 1);
});

test('sortedList groups: every heading and row is drawn alike, with no edge of its own', () => {
  gfresh();
  const { el } = grouped();
  fixture().append(el);
  const secs = [...el.querySelectorAll('section.kit-group')];
  eq(new Set(secs.map(s => s.className.replace(' kit-folded', ''))).size, 1);
  eq(new Set(secs.map(s => getComputedStyle(s).borderLeftColor)).size, 1);
  gfresh();
});

test('indexRow: place is its own muted line between the title and the meta, only when given', () => {
  const el = indexRow({ id: 'r', title: 'spec.md', place: 'tools-ops · docs', meta: 'waiting on you', attention: true });
  fixture().append(el);
  const main = el.querySelector('.kit-index-main');
  eq([...main.children].map(c => c.className), ['kit-index-title', 'kit-meta kit-place', 'kit-meta']);
  eq(el.querySelector('.kit-place').textContent, 'tools-ops · docs');
  const [title, place, meta] = main.children;
  assert(place.getBoundingClientRect().top >= title.getBoundingClientRect().bottom - 1, 'below the title');
  assert(meta.getBoundingClientRect().top >= place.getBoundingClientRect().bottom - 1, 'above the meta');
  const fx = document.createElement('span');
  fx.style.color = 'var(--kit-muted)';
  el.append(fx);
  eq(getComputedStyle(place).color, getComputedStyle(fx).color, 'muted while the meta is in the signal colour');
  eq(indexRow({ id: 'r', title: 't', meta: 'm' }).querySelector('.kit-place'), null);
});

test('sortedList: title opens the card with the count of rows shown, redrawn on a press and on set', () => {
  fresh();
  const list = sorted({ title: n => `${n} documents` });
  const head = () => list.el.querySelector('.kit-card > div.kit-label.kit-group-head');
  eq(head().textContent, '3 documents');
  assert(list.el.querySelector('.kit-card').firstChild === head(), 'first in the card');
  list.el.querySelector('[data-value="name"]').click();
  eq(head().textContent, '3 documents');
  list.set(docs.slice(0, 1));
  eq(head().textContent, '1 documents');
  list.set([]);
  eq(head().textContent, '0 documents');
  assert(!sorted().el.querySelector('.kit-group-head'), 'no title, no head');
  fresh();
});

test('sortedList: a press with focus in the switch puts focus on the chosen chip after the redraw', () => {
  fresh();
  const { el } = sorted();
  fixture().append(el);
  focusEl(el.querySelector('[data-value="name"]'));
  el.querySelector('[data-value="name"]').click();
  const now = el.querySelector('.kit-chip.on');
  eq(now.dataset.value, 'name');
  assert(document.activeElement === now, 'focus on the new chosen chip');
  fresh();
});

test('sortSwitch: a caller redrawing on a press gets focus back on the chosen chip', () => {
  const box = fixture();
  let chosen = 'needs';
  const draw = () => box.replaceChildren(sortSwitch({ orders, chosen, onPick: v => { chosen = v; draw(); } }));
  draw();
  focusEl(box.querySelector('[data-value="recent"]'));
  box.querySelector('[data-value="recent"]').click();
  assert(document.activeElement === box.querySelector('.kit-chip.on[data-value="recent"]'), 'focus on the new chip');
});

test('sortSwitch: a press with focus elsewhere leaves focus alone', () => {
  const fx = fixture();
  const other = document.createElement('input');
  const box = document.createElement('div');
  fx.append(other, box);
  let chosen = 'needs';
  const draw = () => box.replaceChildren(sortSwitch({ orders, chosen, onPick: v => { chosen = v; draw(); } }));
  draw();
  focusEl(other);
  box.querySelector('[data-value="name"]').click();
  assert(document.activeElement === other, 'focus stays');
});

test('indexRow: found is its own line in the button after the meta, a mark in it on the signal-soft ground', () => {
  const m = document.createElement('span');
  m.append('in the text: …each ', Object.assign(document.createElement('mark'), { textContent: 'Lambda' }), ' function…');
  const el = indexRow({ id: 'r', title: 'spec.md', place: 'p', meta: 'm', found: m });
  fixture().append(el);
  const main = el.querySelector('.kit-index-main');
  eq([...main.children].map(c => c.className), ['kit-index-title', 'kit-meta kit-place', 'kit-meta', 'kit-found']);
  const found = main.querySelector('.kit-found');
  assert(found.contains(m), 'the node given');
  const meta = main.children[2];
  assert(found.getBoundingClientRect().top >= meta.getBoundingClientRect().bottom - 1, 'below the meta');
  const fx = document.createElement('span');
  fx.style.color = 'var(--kit-muted)';
  fx.style.backgroundColor = 'var(--kit-signal-soft)';
  el.append(fx);
  const st = getComputedStyle(found);
  eq([st.fontSize, st.color], ['12px', getComputedStyle(fx).color]);
  eq(getComputedStyle(found.querySelector('mark')).backgroundColor, getComputedStyle(fx).backgroundColor);
  eq(indexRow({ id: 'r', title: 't', found: 'in the name' }).querySelector('.kit-found').textContent, 'in the name');
  eq(indexRow({ id: 'r', title: 't' }).querySelector('.kit-found'), null);
});

test('rowMenu: an open menu whose row is moved in the page stays open at its button', async () => {
  const el = menu();
  const a = line('Row a', el), b = line('Row b');
  a.style.cssText = b.style.cssText = 'display:flex;justify-content:space-between';
  fixture().append(a, b);
  const { btn, pop } = parts(el);
  btn.click();
  b.after(a);
  await new Promise(r => setTimeout(r, 50));
  assert(!pop.hidden && pop.matches(':popover-open'), 'still showing');
  const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  eq([Math.round(m.top - r.bottom), Math.round(m.right - r.right)], [4, 0], 'at its button');
  btn.click();
  assert(pop.hidden && !pop.matches(':popover-open'), 'closed');
});

test('rowMenu: open, with a focus on an item queued before the row is in the page, gives that item the focus', async () => {
  const before = document.createElement('button');
  fixture().append(before);
  before.focus();
  const high = document.documentElement.scrollHeight;
  const el = rowMenu({ label: 'More', open: true, items: [{ label: 'A', run() {} }, { label: 'B', run() {} }] });
  const item = parts(el).pop.querySelectorAll('[role="menuitem"]')[1];
  queueMicrotask(() => item.focus());
  const row = line('Row', el);
  row.style.cssText = 'display:flex;justify-content:space-between';
  fixture().append(row);
  await new Promise(r => setTimeout(r, 30));
  assert(document.activeElement === item, `the item has the focus (${document.activeElement && document.activeElement.tagName})`);
  const { btn, pop } = parts(el);
  assert(pop.matches(':popover-open') && pop.getAttribute('popover') === 'manual', 'in the top layer');
  const r = btn.getBoundingClientRect(), m = pop.getBoundingClientRect();
  eq([Math.round(m.top - r.bottom), Math.round(m.right - r.right)], [4, 0], 'at its button');
  eq([pop.style.opacity, document.documentElement.scrollHeight], ['', high], 'drawn, and the page no longer');
  btn.click();
});

test('rowMenu: an open menu whose row is taken off the page closes and stops listening', async () => {
  const heard = [];
  const el = menu([], heard);
  const row = line('Row', el);
  fixture().append(row);
  const { btn, pop } = parts(el);
  btn.click();
  await new Promise(r => setTimeout(r, 0));
  let asked = 0;
  const real = btn.getBoundingClientRect.bind(btn);
  btn.getBoundingClientRect = () => { asked++; return real(); };
  row.remove();
  await new Promise(r => setTimeout(r, 0));
  assert(pop.hidden, 'closed');
  eq(btn.getAttribute('aria-expanded'), 'false');
  window.dispatchEvent(new Event('scroll'));
  window.dispatchEvent(new Event('resize'));
  eq(asked, 0, 'a scroll or a resize places nothing');
  fixture().append(row);
  await new Promise(r => setTimeout(r, 0));
  assert(pop.hidden && !pop.matches(':popover-open'), 'back in the page, it stays closed');
  eq(asked, 0, 'and is not placed');
  eq(heard, [true], 'onMenu is not told: a caller keeping open from it draws the next one open');
  const other = menu();
  fixture().append(other);
  parts(other).btn.click();
  assert(!parts(other).pop.hidden, 'another menu opens as usual');
  parts(other).btn.click();
});

test('rowMenu: a menu with no details is as wide as its widest line, in a row too', () => {
  const draw = () => rowMenu({ label: 'More', items: [{ label: 'Move this plan over to planned', run() {} }, { label: 'Rename', run() {} }] });
  const inRow = draw(), wide = draw();
  const row = line('Row', inRow);
  row.style.cssText = 'display:flex;justify-content:space-between';
  fixture().append(row, wide);
  parts(inRow).btn.click();
  assert(parts(inRow).pop.querySelector('button').getBoundingClientRect().height < 40, 'in a row: on one line');
  parts(wide).btn.click();
  const w = parts(wide).pop.getBoundingClientRect().width;
  assert(w > 200 && w < 240, `in a wrapper as wide as the page: its widest line (${w})`);
  assert(parts(wide).pop.querySelector('button').getBoundingClientRect().height < 40, 'on one line');
  parts(wide).btn.click();
});

// A window w wide with the kit's stylesheet: the band's phone rules answer to it.
async function sortWindow(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:400px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  return win.contentDocument;
}

test('sortedList: given a band, its switch goes in the band\'s sort place and none sits over its cards', () => {
  fresh();
  const b = band({ title: 'Documents' });
  const list = sorted({ band: b });
  eq(list.el.querySelectorAll('.kit-sort').length, 0, 'no switch in the list');
  eq([...list.el.children].map(c => c.className), ['kit-card']);
  const under = b.el.querySelector('.kit-band-under');
  const sw = under.lastElementChild.lastElementChild;
  assert(sw.querySelector('.kit-sort'), 'the band\'s last element holds the switch');
  sw.querySelector('.kit-chip[data-value="name"]').click();
  eq(namesOf(list.el), ['a.md', 'b.md', 'c.md'], 'a press re-sorts the list');
  eq(localStorage.getItem('kittest.sort'), 'name');
  assert(under.lastElementChild.lastElementChild === sw, 'the same place, redrawn in it');
  eq(sw.querySelector('.kit-chip.on').dataset.value, 'name');
  list.set(docs);
  eq(b.el.querySelectorAll('.kit-sort').length, 1, 'set keeps one switch');
  fresh();
});

test('sortedList: one order draws no sort switch, over the cards or in the band', () => {
  fresh();
  const one = [docOrders[0]];
  const plain = sorted({ orders: one });
  eq(plain.el.querySelectorAll('.kit-sort').length, 0, 'no switch over the cards');
  eq([...plain.el.children].map(c => c.className), ['kit-card']);
  const b = band({ title: 'Documents' });
  let calls = 0;
  const set = b.setSort;
  b.setSort = n => { calls++; return set(n); };
  const list = sorted({ orders: one, band: b });
  eq(calls, 0, 'band.setSort is not called');
  eq(b.el.querySelectorAll('.kit-sort, .kit-pick-compact').length, 0, 'no switch or picker in the band');
  eq(list.el.querySelectorAll('.kit-sort').length, 0);
  fresh();
});

test('sortedList: two orders still draw the switch', () => {
  fresh();
  eq(sorted().el.querySelectorAll('.kit-sort').length, 1);
  fresh();
});

test('sortedList: note is a muted line right under the title, inside the card', () => {
  fresh();
  const list = sorted({ title: n => `${n} documents`, note: 'Changed here by hand' });
  const card = list.el.querySelector('.kit-card');
  const note = card.querySelector(':scope > p.kit-meta');
  assert(note, 'p.kit-meta in the card');
  eq(note.textContent, 'Changed here by hand');
  assert(card.firstChild.classList.contains('kit-group-head') && card.firstChild.nextSibling === note, 'right after the title');
  assert(!sorted({ title: n => `${n}` }).el.querySelector('.kit-card > p.kit-meta'), 'no note, no line');
  fresh();
});

test('sortedList: given a band, on a wide page the chips show and the picker is hidden', async () => {
  fresh();
  const doc = await sortWindow(1280);
  const b = band({ title: 'Documents' });
  sorted({ band: b });
  doc.body.append(b.el);
  assert(b.el.querySelector('.kit-sort').getBoundingClientRect().width > 0, 'the chips show');
  eq(b.el.querySelector('.kit-pick-compact').getBoundingClientRect().width, 0, 'the picker is hidden');
});

test('sortedList: given a band, on a phone the switch is a compact picker that re-sorts', async () => {
  fresh();
  const doc = await sortWindow(390);
  const b = band({ title: 'Documents' });
  const list = sorted({ band: b });
  doc.body.append(b.el);
  eq(b.el.querySelector('.kit-sort').getBoundingClientRect().width, 0, 'the chips are hidden');
  const pick = b.el.querySelector('.kit-pick-compact');
  const btn = pick.querySelector('.kit-pick-btn');
  assert(btn.getBoundingClientRect().width > 0, 'the picker shows');
  eq(btn.getBoundingClientRect().height, 28, 'a compact one');
  eq(btn.textContent, 'sort: recent');
  const label = btn.querySelector('.kit-pick-label');
  assert(label.scrollWidth <= label.clientWidth, 'the sort and value fit');
  btn.click();
  pick.querySelector('.kit-pick-opt[data-value="name"]').click();
  eq(namesOf(list.el), ['a.md', 'b.md', 'c.md']);
  eq(localStorage.getItem('kittest.sort'), 'name');
  eq(b.el.querySelector('.kit-pick-btn').textContent, 'sort: name');
  assert(b.el.querySelector('.kit-pick-btn') === btn && btn.isConnected, 'the picker stays in place');
  assert(doc.activeElement === btn, `after the redraw the picker has the focus (${doc.activeElement && doc.activeElement.className})`);
  eq(b.el.querySelector('.kit-sort .kit-chip.on').dataset.value, 'name', 'the chips follow');
  fresh();
});

// sortedList's pick: a tick box on each row and head, bound to a selection store.
const picked = (o = {}) => {
  const selection = createSelection();
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', pick: { selection, id: p => p.name }, ...o });
  return { list, selection, el: list.el };
};
const pfresh = () => { for (const k of Object.keys(localStorage)) if (k.startsWith('kitpick.')) localStorage.removeItem(k); };
const boxOf = (el, name) => [...el.querySelectorAll('.kit-group-rows > li')].find(li => li.querySelector('.kit-index-title').textContent === name).querySelector(':scope > .kit-box');
const headBox = (el, key) => el.querySelector(`[data-group="${key}"] > .kit-group-line > .kit-box`);

test('sortedList pick: one box per row and per group head, the head\'s between the grip and the fold', () => {
  pfresh();
  const { el } = picked({ groups: byStatus() });
  eq(el.querySelectorAll('.kit-group-rows > li > .kit-box').length, plans.length);
  eq(el.querySelectorAll('.kit-group-line > .kit-box').length, 4);
  const line = el.querySelector('[data-group="agent"] .kit-group-line');
  eq([...line.children].map(c => c.className), ['kit-row-menu kit-group-grip-menu', 'kit-box', 'kit-label kit-group-head']);
  const box = boxOf(el, 'a');
  eq([box.tagName, box.getAttribute('role'), box.getAttribute('aria-checked')], ['SPAN', 'checkbox', 'false']);
  assert(box.parentElement.firstElementChild === box, 'the box starts the row');
  assert(box.parentElement.classList.contains('kit-pickrow'), 'the row is a pick row');
  pfresh();
});

test('sortedList pick: with no groups, the card\'s head carries one box that ticks every row', () => {
  pfresh();
  const { el, selection } = picked({ title: n => `plans · ${n}` });
  const line = el.querySelector('.kit-card > .kit-group-line');
  eq([...line.children].map(c => c.className), ['kit-box', 'kit-label kit-group-head']);
  eq(line.lastElementChild.textContent, 'plans · 5');
  line.firstElementChild.click();
  eq(selection.ids().sort(), ['a', 'b', 'c', 'd', 'e']);
  eq(line.firstElementChild.getAttribute('aria-checked'), 'true');
  eq(el.querySelectorAll('li.kit-pickrow.sel').length, 5);
  line.firstElementChild.click();
  eq(selection.ids(), []);
  pfresh();
});

test('sortedList pick: ticking a head ticks its rows, one of two reads mixed, and a box press folds nothing', () => {
  pfresh();
  const { el, selection } = picked({ groups: byStatus() });
  fixture().append(el);
  headBox(el, 'agent').click();
  eq(selection.ids().sort(), ['a', 'b']);
  eq(headBox(el, 'agent').getAttribute('aria-checked'), 'true');
  eq([boxOf(el, 'a').getAttribute('aria-checked'), boxOf(el, 'b').getAttribute('aria-checked')], ['true', 'true']);
  assert(!el.querySelector('[data-group="agent"]').classList.contains('kit-folded'), 'not folded');
  boxOf(el, 'a').click();
  eq(selection.ids(), ['b']);
  eq(headBox(el, 'agent').getAttribute('aria-checked'), 'mixed');
  assert(!boxOf(el, 'a').parentElement.classList.contains('sel'), 'a unticked');
  assert(boxOf(el, 'b').parentElement.classList.contains('sel'), 'b ticked');
  headBox(el, 'agent').click();
  eq(selection.ids().sort(), ['a', 'b'], 'a part-ticked head ticks the rest');
  headBox(el, 'agent').click();
  eq(selection.ids(), [], 'a ticked head unticks them');
  eq(headBox(el, 'needs').getAttribute('aria-checked'), 'false');
  pfresh();
});

test('sortedList pick: a press on a row\'s box does not reach the row', () => {
  pfresh();
  let opened = 0;
  const { el, selection } = picked({ row: p => { const li = planRow(p); li.addEventListener('click', () => opened++); return li; } });
  boxOf(el, 'c').click();
  eq([selection.ids(), opened], [['c'], 0]);
  pfresh();
});

test('sortedList pick: shift-click ticks the range from the anchor over the rows as drawn', () => {
  pfresh();
  const { el, selection } = picked();
  const shift = name => boxOf(el, name).dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey: true }));
  boxOf(el, 'e').click();
  shift('b');
  eq(selection.ids().sort(), ['b', 'c', 'd', 'e'], 'recent: e d c b a');
  pfresh();
});

test('sortedList pick: set with an item gone, or filtered out, drops its id', () => {
  pfresh();
  const { list, el, selection } = picked();
  boxOf(el, 'a').click();
  boxOf(el, 'c').click();
  list.set(plans.filter(p => p.name !== 'c'));
  eq(selection.ids(), ['a']);
  eq(el.querySelectorAll('li.kit-pickrow.sel').length, 1);
  list.set(plans);
  eq(selection.ids(), ['a'], 'it does not come back');
  pfresh();
});

test('sortedList pick: ticks are kept by id across a re-sort and a store change from outside', () => {
  pfresh();
  const { el, selection } = picked();
  boxOf(el, 'b').click();
  el.querySelector('.kit-sort [data-value="name"]').click();
  eq(boxOf(el, 'b').getAttribute('aria-checked'), 'true');
  selection.all(['d']);
  eq(boxOf(el, 'd').getAttribute('aria-checked'), 'true');
  eq(el.querySelector('.kit-card > .kit-group-line > .kit-box').getAttribute('aria-checked'), 'mixed');
  localStorage.removeItem('kitpick.sort');
  pfresh();
});

test('sortedList: a list without pick has no box', () => {
  fresh();
  gfresh();
  assert(!sorted().el.querySelector('.kit-box, .kit-pickrow'), 'none in a plain list');
  assert(!grouped().el.querySelector('.kit-box, .kit-pickrow'), 'none in a grouped list');
  eq([...sorted({ title: n => `${n}` }).el.querySelector('.kit-card').children].map(c => c.className), ['kit-label kit-group-head', 'kit-group-rows']);
  gfresh();
});

test('sortedList pick: a ticked box is filled, a part-ticked one shows a dash, a ticked row is tinted', () => {
  pfresh();
  const { el } = picked({ groups: byStatus() });
  fixture().append(el);
  const plain = getComputedStyle(boxOf(el, 'a')).backgroundColor;
  boxOf(el, 'a').click();
  assert(getComputedStyle(boxOf(el, 'a')).backgroundColor !== plain, 'ticked is filled');
  assert(getComputedStyle(headBox(el, 'agent')).backgroundImage.includes('gradient'), 'mixed shows a dash');
  assert(getComputedStyle(boxOf(el, 'a').parentElement).backgroundColor !== getComputedStyle(boxOf(el, 'b').parentElement).backgroundColor, 'a ticked row is tinted');
  pfresh();
});

// sortedList's pick actions: the actions for ticked rows, at the end of the band's title line.
const actionsOf = (log = []) => [
  { label: 'Restore picked', action: 'restore-picked', run: ids => log.push(['restore', ids]) },
  { label: 'Remove picked', action: 'remove-picked', danger: true, confirm: ids => `${ids.join(', ')}.`, run: ids => log.push(['remove', ids]) },
];
const endFolds = b => [...b.el.querySelectorAll('.kit-band-fold-end > button')];

test('sortedList pick actions: two actions land as two end fold entries in order, each with its ⋯ item, and a press runs it', () => {
  pfresh();
  const log = [];
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name, actions: actionsOf(log) } });
  eq(endFolds(b).map(x => [x.textContent, x.dataset.action]), [['Restore picked (0)', 'restore-picked'], ['Remove picked (0)…', 'remove-picked']]);
  eq([...b.el.querySelectorAll('.kit-row-pop .kit-band-fold-item')].map(x => x.textContent), ['Restore picked (0)', 'Remove picked (0)…'], 'the ⋯ items, for a phone');
  selection.all(['a', 'c']);
  endFolds(b)[0].click();
  eq(log.map(([w, ids]) => [w, [...ids].sort()]), [['restore', ['a', 'c']]]);
  pfresh();
});

test('sortedList pick actions: the counts follow the ticks, a group fold and a filter, and both are disabled at 0', () => {
  pfresh();
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus({ folded: [] }), band: b, pick: { selection, id: p => p.name, actions: actionsOf() } });
  const state = () => endFolds(b).map(x => [x.textContent, x.disabled]);
  eq(state(), [['Restore picked (0)', true], ['Remove picked (0)…', true]], 'disabled at 0');
  eq([...b.el.querySelectorAll('.kit-row-pop .kit-band-fold-item')].map(x => x.disabled), [true, true], 'the ⋯ items too');
  selection.all(['a', 'b', 'c']);
  eq(state(), [['Restore picked (3)', false], ['Remove picked (3)…', false]], 'ticks');
  list.el.querySelector('[data-group="agent"] .kit-group-head').click();
  eq(state()[0], ['Restore picked (1)', false], 'a folded group\'s ticks are not counted');
  list.el.querySelector('[data-group="agent"] .kit-group-head').click();
  eq(state()[0], ['Restore picked (3)', false], 'unfolded, they are again');
  list.set(plans.filter(p => p.name !== 'c'));
  eq(state()[1], ['Remove picked (2)…', false], 'a filter drops a row');
  selection.clear();
  eq(state(), [['Restore picked (0)', true], ['Remove picked (0)…', true]]);
  pfresh();
});

test('sortedList pick actions: one that asks reads <label> (n)… like a danger one, without the danger look', () => {
  pfresh();
  const log = [];
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name, actions: [
    { label: 'Park', action: 'park', asks: true, run: ids => log.push(['park', ids]) },
    { label: 'Done', action: 'done', run() {} },
  ] } });
  selection.all(['a', 'c']);
  eq(endFolds(b).map(x => [x.textContent, x.classList.contains('danger')]), [['Park (2)…', false], ['Done (2)', false]]);
  eq([...b.el.querySelectorAll('.kit-row-pop .kit-band-fold-item')].map(x => x.textContent), ['Park (2)…', 'Done (2)'], 'the ⋯ items too');
  endFolds(b)[0].click();
  eq(log.map(([w, ids]) => [w, [...ids].sort()]), [['park', ['a', 'c']]], 'a press runs it at once: the page asks');
  pfresh();
});

test('sortedList pick actions: a danger press opens the confirm sheet, and Cancel runs nothing', () => {
  pfresh();
  const log = [];
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name, noun: 'plan', actions: actionsOf(log) } });
  selection.all(['a', 'd']);
  endFolds(b)[1].click();
  const sheet = document.querySelector('.kit-sheet');
  assert(sheet, 'the sheet opens');
  eq(sheet.querySelector('.kit-sheet-head').textContent, 'Remove 2 plans?');
  eq(sheet.querySelector('.kit-sheet-body').textContent, 'd, a.');
  eq([...sheet.querySelectorAll('.kit-btns .kit-btn')].map(x => x.textContent), ['Remove', 'Cancel'], 'the button is the label without picked');
  [...sheet.querySelectorAll('.kit-btns .kit-btn')][1].click();
  assert(!document.querySelector('.kit-sheet'), 'Cancel closes it');
  eq(log, [], 'and runs nothing');
  pfresh();
});

test('sortedList pick actions: an action with applies counts and runs only the ticked rows it applies to', () => {
  pfresh();
  const log = [];
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  const actions = [
    { label: 'Restore picked', action: 'restore-picked', applies: p => p.status === 'agent', run: ids => log.push(['restore', [...ids].sort()]) },
    { label: 'Remove picked', action: 'remove-picked', run: ids => log.push(['remove', [...ids].sort()]) },
  ];
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name, actions } });
  selection.all(['c', 'd']);
  eq(endFolds(b).map(x => [x.textContent, x.disabled]), [['Restore picked (0)', true], ['Remove picked (2)', false]], 'none of c, d is with the agent');
  selection.all(['a', 'b']);
  eq(endFolds(b).map(x => x.textContent), ['Restore picked (2)', 'Remove picked (4)']);
  endFolds(b)[0].click();
  endFolds(b)[1].click();
  eq(log, [['restore', ['a', 'b']], ['remove', ['a', 'b', 'c', 'd']]]);
  pfresh();
});

test('sortedList pick actions: with no actions the band is unchanged', () => {
  pfresh();
  const plain = band({ title: 'Plans' });
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: plain });
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name } });
  selection.all(['a']);
  eq(b.el.querySelector('.kit-band-line').outerHTML, plain.el.querySelector('.kit-band-line').outerHTML);
  pfresh();
});

// sortedList's pick actions as one menu (actionsMenu): one `<n> picked ▾`
// in the band whose menu lists each action with its count and detail.
const menuActions = (log = []) => [
  { label: 'Pause', action: 'pause', detail: 'Winds each session down, then stops it', run: ids => log.push(['pause', [...ids].sort()]) },
  { label: 'Park', action: 'park', asks: true, detail: 'Sets them aside, with a note and a day', applies: p => p.status === 'agent', run: ids => log.push(['park', [...ids].sort()]) },
  { label: 'Delete', action: 'delete', danger: true, detail: 'Takes them off the lists; folders stay', run: ids => log.push(['delete', [...ids].sort()]) },
];
const pickedMenu = b => b.el.querySelector('.kit-band-fold-end > .kit-row-menu');
const menuItems = b => [...pickedMenu(b).querySelectorAll('.kit-row-pop > [role="menuitem"]')];
const itemState = it => [it.firstChild.textContent, it.querySelector('.kit-row-detail')?.textContent, it.disabled, it.classList.contains('danger')];

test('sortedList pick actionsMenu: one filled <n> picked ▾ at the band\'s title-line end, no button per action, its menu each action with its count and detail', () => {
  pfresh();
  const log = [];
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus({ folded: [] }), band: b, pick: { selection, id: p => p.name, actionsMenu: true, actions: menuActions(log) } });
  eq(b.el.querySelectorAll('.kit-band-fold-end > *').length, 1, 'one fold entry at the end');
  const btn = pickedMenu(b).querySelector(':scope > button');
  eq([btn.textContent, btn.classList.contains('kit-btn'), btn.classList.contains('fill'), btn.getAttribute('aria-haspopup')], ['0 picked ▾', true, true, 'menu']);
  eq(b.el.querySelectorAll('.kit-band-line [data-action]:not([role="menuitem"])').length, 0, 'no button per action');
  eq(menuItems(b).map(itemState), [
    ['Pause (0)', 'Winds each session down, then stops it', true, false],
    ['Park (0)', 'Sets them aside, with a note and a day', true, false],
    ['Delete (0)', 'Takes them off the lists; folders stay', true, true],
  ], 'disabled at 0, the danger one red, no …');
  selection.all(['a', 'c', 'd']);
  eq(pickedMenu(b).querySelector(':scope > button').textContent, '3 picked ▾', 'n is the ticked rows showing');
  eq(menuItems(b).map(it => [it.firstChild.textContent, it.disabled]), [['Pause (3)', false], ['Park (1)', false], ['Delete (3)', false]], 'each counts what it applies to');
  pickedMenu(b).querySelector(':scope > button').click();
  menuItems(b)[0].click();
  menuItems(b)[1].click();
  eq(log, [['pause', ['a', 'c', 'd']], ['park', ['a']]], 'a press runs the action on its rows');
  menuItems(b)[2].click();
  const sheet = document.querySelector('.kit-sheet');
  assert(sheet, 'a danger one asks first');
  eq(sheet.querySelector('.kit-sheet-head').textContent, 'Delete 3 items?');
  [...sheet.querySelectorAll('.kit-btns .kit-btn')][1].click();
  eq(log.length, 2, 'Cancel runs nothing');
  selection.clear();
  eq(pickedMenu(b).querySelector(':scope > button').textContent, '0 picked ▾');
  pfresh();
});

test('sortedList pick actionsMenu: on a phone each action is its own item in the band\'s ⋯; without the option the buttons are as before', () => {
  pfresh();
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name, actionsMenu: true, actions: menuActions() } });
  selection.all(['a', 'b']);
  eq([...b.el.querySelectorAll('.kit-band-more .kit-row-pop .kit-band-fold-item')].map(itemState), [
    ['Pause (2)', 'Winds each session down, then stops it', false, false],
    ['Park (2)', 'Sets them aside, with a note and a day', false, false],
    ['Delete (2)', 'Takes them off the lists; folders stay', false, true],
  ]);
  const plain = band({ title: 'Plans' });
  const s2 = createSelection();
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: plain, pick: { selection: s2, id: p => p.name, actions: menuActions() } });
  s2.all(['a']);
  eq(endFolds(plain).map(x => x.textContent), ['Pause (1)', 'Park (1)…', 'Delete (1)…'], 'one button per action, with its …');
  pfresh();
});

test('sortedList pick actionsMenu: with onDemand it comes with picking(true) and goes with picking(false)', () => {
  pfresh();
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', band: b, pick: { selection, id: p => p.name, onDemand: true, actionsMenu: true, actions: menuActions() } });
  eq(pickedMenu(b), null, 'nothing before picking');
  list.picking(true);
  eq(pickedMenu(b).querySelector(':scope > button').textContent, '0 picked ▾');
  list.picking(false);
  eq(pickedMenu(b), null, 'gone after');
  pfresh();
});

test('sortedList pick actionsMenu at 1100px: the band\'s title keeps its width and the band does not fold', async () => {
  pfresh();
  const doc = await sortWindow(1100);
  const b = band({ title: 'Plans across every workspace and machine', search: { placeholder: 'Search plans' }, menu: [{ label: 'Pick plans…', action: 'pick', run() {} }], keepMenu: true });
  const selection = createSelection();
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus({ folded: [] }), band: b, pick: { selection, id: p => p.name, onDemand: true, actionsMenu: true, actions: [
    ...menuActions(),
    { label: 'Resume', action: 'resume', detail: 'Brings each paused or stopped session back', run() {} },
    { label: 'Move', action: 'move', asks: true, detail: 'To another workspace', run() {} },
  ] } });
  doc.body.replaceChildren(b.el, list.el);
  const title = b.el.querySelector('.kit-band-title');
  const settle = async () => { await new Promise(r => setTimeout(r, 50)); doc.defaultView.dispatchEvent(new Event('resize')); await new Promise(r => setTimeout(r, 50)); };
  await settle();
  const off = title.getBoundingClientRect().width;
  assert(title.scrollWidth <= title.clientWidth, `the title whole with picking off (${title.clientWidth} of ${title.scrollWidth})`);
  list.picking(true);
  b.setEnd([h('button', { class: 'kit-btn', type: 'button' }, 'Done')]);
  selection.all(['a', 'b', 'c']);
  await settle();
  eq(b.el.querySelectorAll('.kit-band-fold-end > *').length, 1, 'one control for the actions');
  assert(!b.el.classList.contains('kit-band-folded'), 'the band does not fold');
  assert(pickedMenu(b).getBoundingClientRect().width > 0, 'the menu button shows');
  eq(title.getBoundingClientRect().width, off, 'the title keeps its width');
  assert(title.scrollWidth <= title.clientWidth, 'and is whole');
  fixture().replaceChildren();
  pfresh();
});

// sortedList's pick on demand: no boxes or actions until list.picking(true).
const boxesIn = el => el.querySelectorAll('.kit-box').length;

test('sortedList pick onDemand: no box, pick row or band action until picking(true); picking(false) takes them away and clears the ticks', () => {
  pfresh();
  const plain = band({ title: 'Plans' });
  sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus({ folded: [] }), band: plain });
  const b = band({ title: 'Plans' });
  const selection = createSelection();
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus({ folded: [] }), band: b, pick: { selection, id: p => p.name, onDemand: true, actions: actionsOf() } });
  const { el } = list;
  eq([boxesIn(el), el.querySelectorAll('.kit-pickrow').length], [0, 0], 'no boxes at first');
  eq(b.el.querySelector('.kit-band-line').outerHTML, plain.el.querySelector('.kit-band-line').outerHTML, 'the band has no actions');
  list.picking(true);
  eq(el.querySelectorAll('.kit-group-rows > li.kit-pickrow > .kit-box').length, plans.length, 'a box on each row');
  eq(el.querySelectorAll('.kit-group-line > .kit-box').length, 4, 'and on each group head');
  eq(endFolds(b).map(x => [x.textContent, x.disabled]), [['Restore picked (0)', true], ['Remove picked (0)…', true]], 'the actions are in the band');
  headBox(el, 'agent').click();
  eq(selection.ids().sort(), ['a', 'b'], 'a head ticks its rows');
  eq(endFolds(b)[0].textContent, 'Restore picked (2)');
  list.set(plans);
  eq([boxesIn(el), boxOf(el, 'a').getAttribute('aria-checked')], [plans.length + 4, 'true'], 'a redraw keeps them');
  list.picking(true);
  eq(selection.ids().sort(), ['a', 'b'], 'turning it on again changes nothing');
  list.picking(false);
  eq(selection.ids(), [], 'off clears the ticks');
  eq([boxesIn(el), el.querySelectorAll('.kit-pickrow, .sel').length], [0, 0], 'and the boxes go');
  eq(b.el.querySelector('.kit-band-line').outerHTML, plain.el.querySelector('.kit-band-line').outerHTML, 'the actions go');
  selection.all(['c']);
  eq([boxesIn(el), endFolds(b).length], [0, 0], 'a tick from outside while off draws nothing');
  list.picking(true);
  eq(endFolds(b).map(x => x.textContent), ['Restore picked (1)', 'Remove picked (1)…'], 'on again, the actions count the ticks');
  pfresh();
});

test('sortedList pick onDemand: with no groups the card\'s head box, and with columns the header\'s pick cell, come and go with picking', () => {
  pfresh();
  const selection = createSelection();
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', title: n => `plans · ${n}`, pick: { selection, id: p => p.name, onDemand: true } });
  eq([...list.el.querySelector('.kit-card').children].map(c => c.className), ['kit-label kit-group-head', 'kit-group-rows'], 'drawn as a list with no pick');
  list.picking(true);
  eq([...list.el.querySelector('.kit-card > .kit-group-line').children].map(c => c.className), ['kit-box', 'kit-label kit-group-head']);
  list.picking(false);
  eq([...list.el.querySelector('.kit-card').children].map(c => c.className), ['kit-label kit-group-head', 'kit-group-rows']);
  cfresh();
  const cl = columned({ pick: { selection: createSelection(), id: v => v.name, onDemand: true } });
  eq([cl.el.querySelector('.kit-cols-head').className, cl.el.querySelectorAll('.kit-cols-box').length], ['kit-cols-head', 0]);
  cl.picking(true);
  eq(cl.el.querySelector('.kit-cols-head').className, 'kit-cols-head kit-cols-pick');
  assert(cl.el.querySelector('li.kit-cols-row > .kit-cols-box > .kit-box'), 'a row\'s box in its cell');
  cl.picking(false);
  eq([cl.el.querySelector('.kit-cols-head').className, cl.el.querySelectorAll('.kit-cols-box').length], ['kit-cols-head', 0]);
  cfresh();
  pfresh();
});

// A row whose content is one link over the whole row, as diazo's front page
// draws it: the link's ::after covers the row, so whatever sits under it
// opens the plan.
const linkRow = p => h('li', { class: 'lr' }, h('a', { class: 'lr-link', href: `#${p.name}` }, h('span', { class: 'lr-title' }, p.name)));
const linkRowCSS = '.lr { position: relative; } .lr-link { display: block; padding: 10px 0; } .lr-link::after { content: ""; position: absolute; inset: 0; }';

test('sortedList pick onDemand: no row\'s or heading\'s text moves when the boxes come or go, each box sits in the gutter at least 8px left of its text and takes the click over a full-row link', async () => {
  pfresh();
  cfresh();
  const sel = () => ({ selection: createSelection(), id: p => p.name, onDemand: true });
  for (const w of [1280, 390]) {
    const doc = await sortWindow(w);
    doc.head.append(h('style', null, linkRowCSS));
    // tall enough that every box is on screen, for elementFromPoint
    doc.defaultView.frameElement.style.height = '2000px';
    const lists = [
      ['grouped', sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groups: byStatus({ folded: [] }), pick: sel() })],
      ['linked', sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: linkRow, empty: 'No plans.', groups: byStatus({ folded: [] }), pick: sel() })],
      ['titled', sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: linkRow, empty: 'No plans.', title: n => `plans · ${n}`, pick: sel() })],
      ['columned', columned({ groups: byState, pick: { selection: createSelection(), id: v => v.name, onDemand: true } })],
    ];
    for (const [kind, list] of lists) {
      doc.body.replaceChildren(list.el);
      const texts = () => [...list.el.querySelectorAll('.kit-index-title, .lr-title, .kit-group-rows > li > [data-col], .kit-col-head, .kit-group-head, .kit-group-grip')];
      // the text's own box, so a mark drawn before it (::before) counts too
      const at = () => texts().map(t => {
        const range = doc.createRange();
        range.selectNodeContents(t);
        const r = range.getBoundingClientRect();
        return [t.textContent, r.left, r.top];
      });
      const before = at();
      assert(before.length > 4, `${kind}: texts to measure at ${w}px`);
      list.picking(true);
      const after = at();
      eq(after.length, before.length, `${kind}: the same texts at ${w}px`);
      after.forEach(([t, x, y], i) => {
        assert(Math.abs(x - before[i][1]) <= 0.5, `${kind}: "${t}" stays at x ${before[i][1]} at ${w}px, not ${x}`);
        assert(Math.abs(y - before[i][2]) <= 0.5, `${kind}: "${t}" stays at y ${before[i][2]} at ${w}px, not ${y}`);
      });
      const boxes = [...list.el.querySelectorAll('.kit-box')];
      assert(boxes.length > plans.length || kind === 'columned', `${kind}: a box per row and head at ${w}px`);
      for (const b of boxes) {
        const r = b.getBoundingClientRect();
        eq(r.width, 14, `${kind}: the box is 14px wide`);
        const card = b.closest('.kit-card').getBoundingClientRect();
        assert(r.left >= card.left + 1, `${kind}: the box (${r.left}..${r.right}) is inside its card (${card.left}) at ${w}px`);
        // the text the box stands before: a row's first text, a head's grip or
        // heading, the header's first column
        const owner = b.closest('.kit-group-line, li');
        const text = owner.matches('.kit-group-line')
          ? owner.querySelector('.kit-group-grip, .kit-group-head')
          : owner.querySelector('.kit-index-title, .lr-title, :scope > [data-col], .kit-col-head');
        const range = doc.createRange();
        range.selectNodeContents(text);
        const tx = range.getBoundingClientRect().left;
        assert(r.right <= tx - 8, `${kind}: the box's right edge (${r.right}) is at least 8px left of "${text.textContent}" (${tx}) at ${w}px`);
        const hit = doc.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
        assert(hit === b, `${kind}: the point at a box's centre is the box at ${w}px, not ${hit?.className}`);
      }
      if (kind === 'linked') {
        const li = list.el.querySelector('.kit-group-rows > li');
        const box = li.querySelector('.kit-box');
        let opened = 0;
        li.querySelector('a').addEventListener('click', e => { opened += 1; e.preventDefault(); });
        const r = box.getBoundingClientRect();
        doc.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2).click();
        eq([box.getAttribute('aria-checked'), li.classList.contains('sel'), opened], ['true', true, 0], `a click at the box's centre ticks it and opens nothing at ${w}px`);
      }
      list.picking(false);
      eq(at(), before, `${kind}: back where they were at ${w}px`);
    }
  }
  fixture().replaceChildren();
  cfresh();
  pfresh();
});

test('sortedList pick: a row\'s box takes the click over a full-row link when the boxes are always there too', async () => {
  pfresh();
  const doc = await sortWindow(1280);
  doc.head.append(h('style', null, linkRowCSS));
  const list = sortedList({ name: 'kitpick', orders: docOrders, items: plans, row: linkRow, empty: 'No plans.', pick: { selection: createSelection(), id: p => p.name } });
  doc.body.replaceChildren(list.el);
  const li = list.el.querySelector('.kit-group-rows > li');
  const box = li.querySelector('.kit-box');
  let opened = 0;
  li.querySelector('a').addEventListener('click', e => { opened += 1; e.preventDefault(); });
  const r = box.getBoundingClientRect();
  const hit = doc.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
  assert(hit === box, `the point at the box's centre is the box, not ${hit?.className}`);
  hit.click();
  eq([box.getAttribute('aria-checked'), opened], ['true', 0]);
  fixture().replaceChildren();
  pfresh();
});

test('sortedList pick onDemand: picking does nothing to a list whose pick is not on demand', () => {
  pfresh();
  const { list, el, selection } = picked();
  boxOf(el, 'a').click();
  list.picking(false);
  eq([boxesIn(el), selection.ids()], [plans.length + 1, ['a']]);
  pfresh();
});

// sortedList's groupings: a group switch before the sort, remembered per list.
const groupingsOf = () => [
  { value: 'status', label: 'status', groups: byStatus() },
  { value: 'none', label: 'none', groups: null },
  { value: 'project', label: 'project', groups: byProject },
];
const ofresh = () => { for (const k of Object.keys(localStorage)) if (k.startsWith('kitgroupings.')) localStorage.removeItem(k); };
const regrouped = (o = {}) => sortedList({ name: 'kitgroupings', orders: docOrders, items: plans, row: planRow, empty: 'No plans.', groupings: groupingsOf(), ...o });
const labelsOf = el => [...el.querySelectorAll('.kit-sort-label')].map(s => s.textContent);

test('sortedList groupings: the band\'s sort place holds the group switch, then the sort switch', () => {
  ofresh();
  const b = band({ title: 'Plans' });
  const list = regrouped({ band: b });
  const placeEl = b.el.querySelector('.kit-band-under').lastElementChild.lastElementChild;
  eq(placeEl.className, 'kit-band-sorts');
  eq([...placeEl.children].map(c => c.className), ['kit-band-sort kit-band-group', 'kit-band-sort']);
  eq(labelsOf(placeEl), ['group', 'sort in groups']);
  eq([...placeEl.children[0].querySelectorAll('.kit-chip')].map(c => [c.dataset.value, c.getAttribute('aria-pressed')]), [['status', 'true'], ['none', 'false'], ['project', 'false']]);
  eq(groupKeys(list.el), ['needs', 'agent', 'parked', 'done'], 'the first grouping by default');
  eq([...list.el.children].every(c => c.tagName === 'SECTION'), true, 'el holds the cards alone');
  ofresh();
});

test('sortedList groupings: a press regroups in place and is remembered after building the list again', () => {
  ofresh();
  const b = band({ title: 'Plans' });
  const list = regrouped({ band: b });
  b.el.querySelector('.kit-band-group .kit-chip[data-value="project"]').click();
  eq(groupKeys(list.el), ['tools', 'tools · diazo', 'tools · galley']);
  eq(localStorage.getItem('kitgroupings.group'), 'project');
  eq(b.el.querySelector('.kit-band-group .kit-chip.on').dataset.value, 'project');
  const again = regrouped({ band: band({ title: 'Plans' }) });
  eq(groupKeys(again.el), ['tools', 'tools · diazo', 'tools · galley']);
  localStorage.setItem('kitgroupings.group', 'gone');
  eq(groupKeys(regrouped().el), ['needs', 'agent', 'parked', 'done'], 'an unknown one falls back to the first');
  ofresh();
});

test('sortedList groupings: a grouping with groups null draws one card, and the sort reads sort', () => {
  ofresh();
  const b = band({ title: 'Plans' });
  const list = regrouped({ band: b, title: n => `plans · ${n}` });
  b.el.querySelector('.kit-band-group .kit-chip[data-value="none"]').click();
  eq(list.el.querySelectorAll('section').length, 1);
  assert(!list.el.querySelector('.kit-group'), 'no group cards');
  eq(list.el.querySelector('.kit-card > .kit-group-head').textContent, 'plans · 5');
  eq(labelsOf(b.el), ['group', 'sort']);
  eq(b.el.querySelector('.kit-band-sort:not(.kit-band-group) .kit-field-label').textContent, 'sort');
  b.el.querySelector('.kit-band-group .kit-chip[data-value="status"]').click();
  eq(labelsOf(b.el), ['group', 'sort in groups']);
  eq(b.el.querySelector('.kit-band-sort:not(.kit-band-group) .kit-field-label').textContent, 'sort in groups');
  ofresh();
});

test('sortedList groupings: each grouping keeps its own order, and the sort stays across a regroup', () => {
  ofresh();
  const b = band({ title: 'Plans' });
  const list = regrouped({ band: b });
  fixture().append(b.el, list.el);
  b.el.querySelector('.kit-band-sort:not(.kit-band-group) .kit-chip[data-value="name"]').click();
  press(list.el, 'done', 'top');
  b.el.querySelector('.kit-band-group .kit-chip[data-value="project"]').click();
  press(list.el, 'tools · galley', 'top');
  b.el.querySelector('.kit-band-group .kit-chip[data-value="status"]').click();
  eq(groupKeys(list.el), ['done', 'needs', 'agent', 'parked']);
  b.el.querySelector('.kit-band-group .kit-chip[data-value="project"]').click();
  eq(groupKeys(list.el), ['tools · galley', 'tools', 'tools · diazo']);
  eq(b.el.querySelector('.kit-band-sort:not(.kit-band-group) .kit-chip.on').dataset.value, 'name');
  localStorage.removeItem('kitgroupings.sort');
  ofresh();
});

test('sortedList groupings: groupings win over groups, in the call and in set', () => {
  ofresh();
  const list = regrouped({ groups: byProject });
  eq(groupKeys(list.el), ['needs', 'agent', 'parked', 'done']);
  list.set(plans, byProject);
  eq(groupKeys(list.el), ['needs', 'agent', 'parked', 'done']);
  ofresh();
});

test('sortedList groupings: without a band, the group switch then the sort switch sit over the cards', () => {
  ofresh();
  const { el } = regrouped();
  eq([...el.children].slice(0, 2).map(c => [c.className, c.querySelector('.kit-sort-label').textContent]), [['kit-sort', 'group'], ['kit-sort', 'sort in groups']]);
  el.querySelector('.kit-chip[data-value="none"]').click();
  eq([...el.children].map(c => c.className), ['kit-sort', 'kit-sort', 'kit-card']);
  ofresh();
});

test('sortedList groupings: a phone picker sits next to the group chips, and on a phone it regroups', async () => {
  ofresh();
  const doc = await sortWindow(390);
  const b = band({ title: 'Plans' });
  const list = regrouped({ band: b });
  doc.body.append(b.el);
  const g = b.el.querySelector('.kit-band-group');
  eq([...g.children].map(c => c.className), ['kit-sort', 'kit-field kit-pick-compact']);
  eq(g.querySelector('.kit-sort').getBoundingClientRect().width, 0, 'the chips are hidden');
  const btn = g.querySelector('.kit-pick-btn');
  assert(btn.getBoundingClientRect().width > 0, 'the picker shows');
  eq(btn.textContent, 'status');
  btn.click();
  g.querySelector('.kit-pick-opt[data-value="project"]').click();
  eq(groupKeys(list.el), ['tools', 'tools · diazo', 'tools · galley']);
  eq(localStorage.getItem('kitgroupings.group'), 'project');
  assert(g.querySelector('.kit-pick-btn') === btn, 'the picker stays in place');
  ofresh();
});

test('sortedList groupings: on a wide page the group chips show beside the sort chips, the pickers hidden', async () => {
  ofresh();
  const doc = await sortWindow(1280);
  const b = band({ title: 'Plans' });
  regrouped({ band: b });
  doc.body.append(b.el);
  const [g, s] = b.el.querySelectorAll('.kit-band-sorts > .kit-band-sort > .kit-sort');
  assert(g.getBoundingClientRect().width > 0 && s.getBoundingClientRect().width > 0, 'both show');
  assert(g.getBoundingClientRect().right <= s.getBoundingClientRect().left, 'the group switch comes first, on the same line');
  eq(Math.round(g.getBoundingClientRect().top), Math.round(s.getBoundingClientRect().top));
  eq([...b.el.querySelectorAll('.kit-pick-compact')].map(p => p.getBoundingClientRect().width), [0, 0]);
  ofresh();
});

test('sortedList groupings: pick keeps its ticks across a regroup', () => {
  ofresh();
  const selection = createSelection();
  const b = band({ title: 'Plans' });
  const list = regrouped({ band: b, pick: { selection, id: p => p.name } });
  boxOf(list.el, 'a').click();
  b.el.querySelector('.kit-band-group .kit-chip[data-value="none"]').click();
  eq(selection.ids(), ['a']);
  eq(boxOf(list.el, 'a').getAttribute('aria-checked'), 'true');
  eq(list.el.querySelector('.kit-card > .kit-group-line > .kit-box').getAttribute('aria-checked'), 'mixed');
  ofresh();
});

// rowSlots: a row's actions in fixed columns; comboButton: one action done in several ways.
const btnOf = text => h('button', { class: 'kit-btn', type: 'button' }, text);

test('rowSlots: rows whose slots hold different things have their slot boxes at the same x and width', () => {
  const fx = fixture();
  const widths = [120, 96, 96];
  const rows = [
    rowSlots([btnOf('Opus 5.5'), comboButton({ label: 'Open', fill: true, run() {}, more: [{ label: 'Open in Chrome', run() {} }, { label: 'Open in Ghostty', run() {} }] }), btnOf('Remove…')], widths),
    rowSlots([null, btnOf('Restore'), btnOf('Remove…')], widths),
    rowSlots([btnOf('A much longer model name'), btnOf('Open'), null], widths),
  ];
  fx.append(...rows);
  const boxes = rows.map(r => [...r.querySelectorAll(':scope > .kit-slot')].map(sl => { const b = sl.getBoundingClientRect(); return [Math.round(b.left), Math.round(b.width)]; }));
  eq(rows.map(r => r.className), ['kit-row-slots', 'kit-row-slots', 'kit-row-slots']);
  eq(boxes[1], boxes[0], 'an empty first slot keeps its width');
  eq(boxes[2], boxes[0], 'an empty last slot and a long label too');
  eq(boxes[0].map(b => b[1]), widths);
});

test('rowSlots: at 390px an empty first slot takes no height, and the rest share one line', async () => {
  const doc = await sortWindow(390);
  const full = rowSlots([btnOf('Opus 5.5'), btnOf('Open'), btnOf('Remove…')], [120, 96, 96]);
  const empty = rowSlots([null, btnOf('Restore'), btnOf('Remove…')], [120, 96, 96]);
  doc.body.append(full, empty);
  const [first, ...rest] = [...empty.children];
  eq(first.getBoundingClientRect().height, 0, 'the empty first slot');
  eq(new Set(rest.map(sl => Math.round(sl.getBoundingClientRect().top))).size, 1, 'the rest on one line');
  eq(Math.round(empty.getBoundingClientRect().height), Math.round(rest[0].getBoundingClientRect().height), 'the row is that one line high');
  const [f0, f1, f2] = [...full.children].map(sl => sl.getBoundingClientRect());
  assert(f1.top >= f0.bottom && f1.top === f2.top, 'a full first slot takes its own line, the rest the next');
});

test('rowSlots: at 390px buttons that don\'t fit beside one another wrap, none cut or past the row', async () => {
  const doc = await sortWindow(390);
  const row = rowSlots([btnOf('+ step'), btnOf('+ note'), btnOf('move up'), null, h('button', { class: 'kit-btn danger', type: 'button' }, 'Remove…')], ['auto', 'auto', 'auto', 'minmax(0, 1fr)', 'auto']);
  row.style.width = '141px';
  doc.body.append(row);
  const box = row.getBoundingClientRect();
  for (const b of row.querySelectorAll('.kit-btn')) {
    const r = b.getBoundingClientRect();
    assert(r.right <= box.right + 0.5, `${b.textContent} stays inside the row`);
    assert(b.scrollWidth <= b.clientWidth, `${b.textContent} is whole`);
  }
});

test('comboButton: the main press runs run; its ▾ opens a menu with each entry; an entry press runs it and closes the menu', () => {
  const got = [];
  const el = comboButton({ label: 'Open', fill: true, run: () => got.push('open'), more: [{ label: 'Open in Chrome', run: () => got.push('chrome') }, { label: 'Open in Ghostty', run: () => got.push('ghostty') }] });
  fixture().append(el);
  assert(el.classList.contains('kit-combo'), 'div.kit-combo');
  const [main, more] = el.querySelectorAll(':scope > button');
  eq([main.className, main.textContent, more.textContent], ['kit-btn fill', 'Open', '▾']);
  main.click();
  eq(got, ['open']);
  const pop = el.querySelector('.kit-row-pop');
  assert(pop.hidden, 'the menu starts closed');
  more.click();
  assert(!pop.hidden, 'the ▾ opens it');
  eq([...pop.querySelectorAll('[role="menuitem"]')].map(b => b.textContent), ['Open in Chrome', 'Open in Ghostty']);
  pop.querySelectorAll('[role="menuitem"]')[1].click();
  eq(got, ['open', 'ghostty']);
  assert(pop.hidden, 'and closes it');
});

test('comboButton: with no more it is the main button alone, with no ▾', () => {
  const got = [];
  const el = comboButton({ label: 'Remove…', danger: true, run: () => got.push('remove'), more: [] });
  fixture().append(el);
  eq([...el.querySelectorAll('button')].map(b => [b.className, b.textContent]), [['kit-btn danger', 'Remove…']]);
  assert(!el.querySelector('.kit-row-pop'), 'no menu');
  el.querySelector('button').click();
  eq(got, ['remove']);
});

// sortedList's columns: kempt's Versions, every row's cells on shared columns
// under a header over each group.
const versions = [
  { name: 'diazo', at: 'starter · suite', newest: '0.210.0', state: 'behind' },
  { name: 'npm:pi-hail', at: 'dotfiles · pi-personal', newest: '0.8.3', state: 'behind' },
  { name: 'npm:pi-casebook', at: 'dotfiles · pi-personal', newest: '0.1.2', state: 'current' },
];
const verOrders = [
  { value: 'name', label: 'name', compare: (a, b) => a.name.localeCompare(b.name) },
  { value: 'newest', label: 'newest', compare: (a, b) => b.newest.localeCompare(a.newest, undefined, { numeric: true }) },
];
const verColumns = [
  { key: 'entry', label: 'Entry', sort: 'name' },
  { key: 'at', label: 'Layer · package', width: '1.2fr' },
  { key: 'newest', label: 'Newest', width: 96, sort: 'newest' },
  { key: 'acts', label: '', width: 'auto' },
];
// The actions column is auto: Behind's buttons are wider than Current's.
const verRow = v => h('li', null, h('span', null, v.name), h('span', null, v.at), h('span', null, v.newest), h('span', null, h('button', { class: 'kit-btn', type: 'button' }, v.state === 'behind' ? 'Upgrade to the newest' : 'Pin')));
const byState = { name: 'state', key: v => ({ key: v.state, label: v.state === 'behind' ? 'Behind' : 'Current' }), order: ['behind', 'current'] };
const cfresh = () => { for (const k of Object.keys(localStorage)) if (k.startsWith('kitcols.')) localStorage.removeItem(k); };
const columned = (o = {}) => sortedList({ name: 'kitcols', orders: verOrders, items: versions, row: verRow, empty: 'No entries.', columns: verColumns, ...o });
const cellsOf = li => [...li.children].filter(c => !c.classList.contains('kit-cols-box'));
const entries = el => [...el.querySelectorAll('.kit-group-rows > li.kit-cols-row')].map(li => cellsOf(li)[0].textContent);

test('sortedList columns: a header over each group, each row\'s cells named by their column', () => {
  cfresh();
  const { el } = columned({ groups: byState });
  fixture().append(el);
  for (const sec of el.querySelectorAll('section.kit-group')) {
    const kids = [...sec.children].map(c => c.className);
    eq(kids, ['kit-group-line', 'kit-group-rows kit-cols'], `${sec.dataset.group}: the heading, the rows`);
    assert(sec.querySelector('ul.kit-cols').firstElementChild.matches('li.kit-cols-head'), 'the header first in the rows');
  }
  const head = el.querySelector('.kit-cols-head');
  eq([...head.children].map(c => [c.getAttribute('role'), c.dataset.col, c.textContent, c.querySelector('button')?.className ?? null]), [['columnheader', 'entry', 'Entry', 'kit-col-sort on'], ['columnheader', 'at', 'Layer · package', null], ['columnheader', 'newest', 'Newest', 'kit-col-sort'], ['columnheader', 'acts', '', null]]);
  const cols = 'minmax(0, 1fr) 1.2fr 96px auto';
  assert(el.classList.contains('kit-cols-list'), 'the list is one grid');
  eq(el.style.getPropertyValue('--cols'), cols, 'its columns on the list, shared by every group');
  const li = el.querySelector('.kit-group-rows > li.kit-cols-row');
  assert(li.classList.contains('kit-cols-row'), 'each row is a columns row');
  eq(cellsOf(li).map(c => [c.dataset.col, c.dataset.label ?? null]), [['entry', null], ['at', 'Layer · package'], ['newest', 'Newest'], ['acts', null]], 'the first cell and an unlabelled column read alone on a phone');
  cfresh();
});

test('sortedList columns: a press on a sortable header sorts by its order, as the switch does, and is remembered', () => {
  cfresh();
  const { el } = columned();
  fixture().append(el);
  eq(entries(el), ['diazo', 'npm:pi-casebook', 'npm:pi-hail']);
  const hd = col => el.querySelector(`.kit-cols-head [data-col="${col}"] > button`);
  eq([hd('entry').getAttribute('aria-pressed'), hd('newest').getAttribute('aria-pressed')], ['true', 'false']);
  assert(hd('entry').classList.contains('on'), 'the header of the order chosen is on');
  hd('newest').click();
  eq(entries(el), ['diazo', 'npm:pi-hail', 'npm:pi-casebook'], 'newest first');
  eq(el.querySelector('.kit-sort .kit-chip.on').dataset.value, 'newest', 'the switch follows');
  eq(hd('newest').getAttribute('aria-pressed'), 'true');
  eq(localStorage.getItem('kitcols.sort'), 'newest');
  el.querySelector('.kit-sort [data-value="name"]').click();
  eq(hd('entry').getAttribute('aria-pressed'), 'true', 'and the header follows the switch');
  cfresh();
});

test('sortedList columns: with no groups the header opens the card\'s rows; pick boxes are the list\'s own', () => {
  cfresh();
  const selection = createSelection();
  const { el } = columned({ pick: { selection, id: v => v.name } });
  fixture().append(el);
  const card = el.querySelector('section.kit-card');
  eq([...card.children].map(c => c.className), ['kit-group-line', 'kit-group-rows kit-cols']);
  eq(card.querySelector('ul.kit-cols').firstElementChild.className, 'kit-cols-head kit-cols-pick');
  const li = el.querySelector('.kit-group-rows > li.kit-cols-row');
  assert(li.firstElementChild.matches('span.kit-cols-box[role="cell"]') && li.firstElementChild.firstElementChild.matches('.kit-box[role="checkbox"]'), 'the row starts with its box, in a cell of its own');
  eq(card.querySelector('.kit-cols-head').firstElementChild.getAttribute('role'), 'columnheader', 'and the header with a header for it');
  eq(cellsOf(li).map(c => c.dataset.col), ['entry', 'at', 'newest', 'acts'], 'the box is no column');
  li.querySelector('.kit-box').click();
  eq(li.querySelector('.kit-box').getAttribute('aria-checked'), 'true', 'the box paints its tick');
  eq(selection.ids(), ['diazo']);
  const none = columned({ items: [] }).el;
  eq(none.querySelector('.kit-cols-head'), null, 'no rows: no header');
  eq(none.querySelector('.kit-empty').textContent, 'No entries.');
  cfresh();
});

test('sortedList columns: at 1280px the cells share columns with the header; at 390px each row folds to labelled lines', async () => {
  cfresh();
  for (const w of [1280, 390]) {
    const doc = await sortWindow(w);
    const { el } = columned({ groups: byState });
    doc.body.append(el);
    const view = doc.defaultView;
    const head = el.querySelector('.kit-cols-head');
    const rows = [...el.querySelectorAll('.kit-group-rows > li.kit-cols-row')];
    const lefts = node => cellsOf(node).map(c => Math.round(c.getBoundingClientRect().left));
    if (w === 1280) {
      assert(head.getBoundingClientRect().height > 0, 'the header shows');
      for (const li of rows.filter(r => r.closest('section') === head.closest('section'))) eq(lefts(li), lefts(head), 'a row\'s cells start where the header\'s do');
      eq(view.getComputedStyle(cellsOf(rows[0])[1], '::before').content, 'none', 'no labels on a wide page');
    } else {
      eq(view.getComputedStyle(head).display, 'none', 'the header hides');
      const cells = cellsOf(rows[0]);
      const tops = cells.slice(0, 3).map(c => c.getBoundingClientRect().top);
      assert(tops[0] < tops[1] && tops[1] < tops[2], `a line each: ${tops}`);
      eq(view.getComputedStyle(cells[1], '::before').content, '"Layer · package"', 'each line labelled');
      eq(view.getComputedStyle(cells[0], '::before').content, 'none', 'the first reads alone');
      assert(rows[0].getBoundingClientRect().right <= doc.documentElement.clientWidth + 0.5, 'inside the window');
    }
  }
  fixture().replaceChildren();
  cfresh();
});

test('sortedList columns: every group of one list shares the column widths, auto ones too', async () => {
  cfresh();
  for (const pick of [undefined, { selection: createSelection(), id: v => v.name }]) {
    const doc = await sortWindow(1280);
    const { el } = columned({ groups: byState, pick });
    doc.body.append(el);
    const rows = [...el.querySelectorAll('li.kit-cols-row')];
    const lefts = node => cellsOf(node).map(c => Math.round(c.getBoundingClientRect().left));
    const heads = [...el.querySelectorAll('.kit-cols-head')];
    eq(heads.length, 2);
    eq(lefts(heads[1]), lefts(heads[0]), `Current's header lines up with Behind's (pick: ${!!pick})`);
    for (const li of rows) eq(lefts(li), lefts(heads[0]), `${cellsOf(li)[0].textContent} lines up with the first header`);
    if (pick) {
      const box = rows[0].querySelector('.kit-box').getBoundingClientRect();
      assert(box.width === 14 && box.right <= cellsOf(rows[0])[0].getBoundingClientRect().left, 'the box sits before the first cell');
    }
  }
  fixture().replaceChildren();
  cfresh();
});

test('sortedList columns: a screen reader hears each group as a table, its header naming the cells', () => {
  cfresh();
  const { el } = columned({ groups: byState });
  fixture().append(el);
  const ul = el.querySelector('[data-group="behind"] ul.kit-cols');
  eq([ul.getAttribute('role'), ul.getAttribute('aria-label')], ['table', 'Behind']);
  eq([...ul.children].map(li => li.getAttribute('role')), ['row', 'row', 'row']);
  eq([...ul.querySelector('.kit-cols-head').children].map(c => c.getAttribute('role')), ['columnheader', 'columnheader', 'columnheader', 'columnheader']);
  eq(cellsOf(ul.querySelector('li.kit-cols-row')).map(c => c.getAttribute('role')), ['cell', 'cell', 'cell', 'cell']);
  const plain = columned().el.querySelector('ul.kit-cols');
  eq([plain.getAttribute('role'), plain.getAttribute('aria-label')], ['table', null], 'with no groups, a table with no name of its own');
  cfresh();
});

test('statusPills and filterRow: a filter with nothing to count shows, with no number', () => {
  const pills = statusPills({ pills: [{ value: '', label: 'All' }, { value: 'on', label: 'Turned on', always: true }, { value: 'gone', label: 'Gone' }, { value: 'b', label: 'Behind', count: 4 }], chosen: [], onToggle() {} });
  eq([...pills.querySelectorAll('.kit-stage')].map(p => p.textContent), ['All', 'Turned on', 'Behind · 4']);
  const el = filterRow({ label: 'Packages', items: [{ value: 'core', label: 'core' }, { value: 'pi', label: 'pi' }], chosen: [], onToggle() {} });
  eq([el.querySelectorAll('.kit-filter').length, el.querySelectorAll('.kit-meta').length], [3, 0]);
});

test('sortedList: columns with no labels draw no header, and a phone draws no line for an empty cell', async () => {
  const doc = await sortWindow(390);
  const mk = labels => sortedList({ name: 'bare', orders: [{ value: 'a', label: 'a', compare: () => 0 }], items: [1], empty: '',
    columns: labels.map((label, i) => ({ key: `c${i}`, label })), row: () => h('li', null, h('span', null, 'one'), h('span')) }).el;
  const bare = mk([undefined, undefined]);
  eq(bare.querySelectorAll('.kit-cols-head').length, 0);
  const named = mk(['Name', 'Doing']);
  doc.body.append(named);
  eq(doc.defaultView.getComputedStyle(named.querySelector('[data-col="c1"]:not(.kit-col-head)')).display, 'none');
  fixture().replaceChildren();
});

test('sortedList: a group\'s action is a button at its heading\'s end, before the ⋯', () => {
  const heard = [];
  const { el } = sortedList({ name: 'acts', orders: [{ value: 'a', label: 'a', compare: () => 0 }], items: [1, 2], empty: '', row: () => h('li', null, 'x'),
    groups: { name: 'g', order: [], key: n => ({ key: `k${n}`, label: `K${n}` }), menu: () => [{ label: 'Open', run() {} }],
      action: (k, rows) => (k === 'k1' ? { label: 'New work', run: () => heard.push([k, rows.length]) } : null) } });
  fixture().append(el);
  const [one, two] = el.querySelectorAll('.kit-group-line');
  one.querySelector('.kit-group-act .kit-btn').click();
  eq([heard, two.querySelector('.kit-group-act')], [[['k1', 1]], null]);
  assert(one.querySelector('.kit-group-act').nextElementSibling.matches('.kit-row-menu'), 'before the ⋯');
});

test('comboButton: disabled turns off both its buttons, and data is the main one\'s', () => {
  const c = comboButton({ label: 'New work', run() {}, more: [{ label: 'Here', run() {} }], disabled: true, data: { action: 'new' } });
  eq([...c.querySelectorAll(':scope > button')].map(b => [b.disabled, b.dataset.action || '']), [[true, 'new'], [true, '']]);
});

test('statusPills: a chosen filter is tinted with the signal\'s edge, never filled as a main button is', () => {
  const pills = statusPills({ pills: [{ value: '', label: 'All', count: 4 }], chosen: [], onToggle() {} });
  statusPick(pills, { label: 'Kind', value: 'a', choices: [{ value: '', label: 'Any' }, { value: 'a', label: 'A' }] });
  const main = h('button', { class: 'kit-primary' }, 'Approve');
  fixture().append(h('div', { class: 'kit-band' }, h('div', { class: 'kit-band-under' }, pills)), main);
  const cs = el => getComputedStyle(el);
  for (const el of [pills.querySelector('.now'), pills.querySelector('.kit-pick-btn')]) {
    assert(cs(el).backgroundColor !== cs(main).backgroundColor, 'not filled');
    eq(cs(el).borderTopColor, cs(main).backgroundColor, 'the signal\'s edge');
  }
});

test('filterRow: on a phone the next label clears the pills above it', async () => {
  const doc = await sortWindow(390);
  const [a, b] = ['Projects', 'Tools'].map(label => filterRow({ label, items: projects, chosen: [], onToggle() {} }));
  doc.body.append(a, b);
  const gap = b.querySelector('.kit-label').getBoundingClientRect().top - a.querySelector('.kit-index-rows').getBoundingClientRect().bottom;
  eq(gap, 16, 'between filters');
  // What a page puts under a filter of its own stays as close as it puts it.
  const chip = h('p', { style: 'margin: 0' }, '+ filter');
  a.after(chip);
  eq(chip.getBoundingClientRect().top - a.querySelector('.kit-index-rows').getBoundingClientRect().bottom, 0, 'under the pills');
});
