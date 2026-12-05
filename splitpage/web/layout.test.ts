import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { PlaceTool, Tab, TabList } from '../wire.d.ts';
import {
  afterTabs,
  afterTyped,
  arrow,
  brandTool,
  firstList,
  firstView,
  leaveTo,
  plainClick,
  startedAt,
  released,
  type State,
  storedLayout,
  storedWidth,
  tabChange,
  termShows,
  toggleTerminal,
  terminalPress,
  widthKey,
} from './layout.ts';

const wide: State = { layout: 'split', narrow: false, view: 'terminal', known: true };
const narrow: State = { ...wide, narrow: true };
const tab = (id: string): Tab => ({ id, address: `http://127.0.0.1:1/${id}`, title: id, pinned: false, types: false });
const list = (selected: string, ...ids: string[]): TabList => ({ session: 's', tabs: ids.map(tab), selected });
const none = { front: false, first: false, behind: false, last: false };

test('a stored layout is one of the three, else split', () => {
  for (const v of ['split', 'term-closed', 'tabs-closed'] as const) assert.equal(storedLayout(v), v);
  for (const v of [null, '', 'both-closed', 'narrow']) assert.equal(storedLayout(v), 'split', String(v));
});

test('each arrow closes its side, and from a closed side opens the split', () => {
  assert.equal(arrow('split', 'left'), 'term-closed');
  assert.equal(arrow('split', 'right'), 'tabs-closed');
  assert.equal(arrow('term-closed', 'right'), 'split');
  assert.equal(arrow('tabs-closed', 'left'), 'split');
  // Only one side is closed at a time.
  assert.equal(arrow('term-closed', 'left'), 'term-closed');
  assert.equal(arrow('tabs-closed', 'right'), 'tabs-closed');
});

test('a drag let go within 120px of an edge closes the side next to it', () => {
  const total = 1200;
  const divider = 6;
  assert.equal(released(60, total, divider), 'term-closed');
  assert.equal(released(200, total, divider), null);
  assert.equal(released(total - 60, total, divider), 'tabs-closed');
  assert.equal(released(total - 200, total, divider), null);
  assert.equal(released(120, total, divider), null);
});

test('the width is kept per page address', () => {
  assert.equal(widthKey('127.0.0.1:5000', '/'), 'splitpage.width 127.0.0.1:5000/');
  assert.notEqual(widthKey('127.0.0.1:5000', '/'), widthKey('127.0.0.1:5001', '/'));
});

test('a stored width is a whole number of pixels, at least the edge', () => {
  assert.equal(storedWidth('400'), 400);
  for (const v of [null, '', 'wide', '-5', '50', 'NaN', 'Infinity']) assert.equal(storedWidth(v), null, String(v));
});

test('the terminal shows unless it is closed, or Pages shows on a narrow screen', () => {
  assert.equal(termShows(wide), true);
  assert.equal(termShows({ ...wide, layout: 'tabs-closed' }), true);
  assert.equal(termShows({ ...wide, layout: 'term-closed' }), false);
  assert.equal(termShows({ ...narrow, view: 'terminal', layout: 'term-closed' }), true);
  assert.equal(termShows({ ...narrow, view: 'pages' }), false);
});

test('a narrow page shows no terminal until it has heard its tabs', () => {
  assert.equal(termShows({ ...narrow, view: 'terminal', known: false }), false);
  assert.equal(termShows({ ...wide, known: false }), true);
});

test('the server saying the same list again is a tab opened in front again', () => {
  assert.deepEqual(tabChange(list('a', 'a'), list('a', 'a'), true), { ...none, front: true });
  assert.deepEqual(tabChange(list(''), list(''), true), none);
  assert.deepEqual(tabChange(null, list('a', 'a'), true), none);
});

test('a new window on a narrow screen opens on Pages when there is a tab', () => {
  assert.equal(firstView(0), 'terminal');
  assert.equal(firstView(2), 'pages');
});

test('the first list the page hears: empty, the terminal fills the window whatever was kept; with tabs, the kept layout stands', () => {
  for (const layout of ['split', 'term-closed', 'tabs-closed'] as const) {
    assert.deepEqual(firstList({ ...wide, layout, known: false }, 0), { ...wide, layout: 'tabs-closed', view: 'terminal', known: true }, layout);
    assert.deepEqual(firstList({ ...wide, layout, known: false }, 2), { ...wide, layout, view: 'pages', known: true }, layout);
  }
  // Narrow, the side shown follows the tabs as before; the wide layout is the same rule.
  assert.deepEqual(firstList({ ...narrow, known: false }, 0), { ...narrow, layout: 'tabs-closed', view: 'terminal', known: true });
  assert.deepEqual(firstList({ ...narrow, known: false }, 1), { ...narrow, view: 'pages', known: true });
});

test('the first list the page hears says nothing changed', () => {
  assert.deepEqual(tabChange(null, list('a', 'a', 'b')), none);
});

test('a tab opened in front, behind, the first, and closing the last', () => {
  assert.deepEqual(tabChange(list('a', 'a'), list('b', 'a', 'b')), { ...none, front: true });
  assert.deepEqual(tabChange(list('a', 'a'), list('a', 'a', 'b')), { ...none, behind: true });
  assert.deepEqual(tabChange(list('', ), list('a', 'a')), { ...none, front: true, first: true });
  assert.deepEqual(tabChange(list('', ), list('', 'a')), { ...none, first: true });
  assert.deepEqual(tabChange(list('a', 'a'), list('')), { ...none, last: true });
  // An address already open, opened in front again, shows its tab.
  assert.deepEqual(tabChange(list('a', 'a', 'b'), list('b', 'a', 'b')), { ...none, front: true });
  // Closing the tab that shows shows a neighbour: nothing was opened.
  assert.deepEqual(tabChange(list('b', 'a', 'b'), list('a', 'a')), none);
  assert.deepEqual(tabChange(list('a', 'a'), list('a', 'a')), none);
});

test('wide: a tab in front or the first opens closed tabs; closing the last closes them', () => {
  const closed: State = { ...wide, layout: 'tabs-closed' };
  assert.equal(afterTabs(closed, { ...none, front: true }).layout, 'split');
  assert.equal(afterTabs(closed, { ...none, first: true }).layout, 'split');
  assert.equal(afterTabs(closed, { ...none, behind: true }).layout, 'tabs-closed');
  assert.equal(afterTabs(wide, { ...none, last: true }).layout, 'tabs-closed');
  assert.equal(afterTabs({ ...wide, layout: 'term-closed' }, { ...none, last: true }).layout, 'tabs-closed');
  assert.equal(afterTabs({ ...wide, layout: 'term-closed' }, { ...none, front: true }).layout, 'term-closed');
  assert.deepEqual(afterTabs(wide, { ...none, behind: true }), wide);
});

test('wide: typed text opens a closed terminal', () => {
  assert.equal(afterTyped({ ...wide, layout: 'term-closed' }).layout, 'split');
  assert.equal(afterTyped({ ...wide, layout: 'tabs-closed' }).layout, 'tabs-closed');
});

test('narrow: the returns are switches, and never touch the wide layout', () => {
  const s: State = { ...narrow, layout: 'tabs-closed', view: 'terminal' };
  assert.deepEqual(afterTabs(s, { ...none, front: true }), { ...s, view: 'pages' });
  assert.deepEqual(afterTabs(s, { ...none, first: true }), { ...s, view: 'pages' });
  assert.deepEqual(afterTabs(s, { ...none, behind: true }), s);
  assert.deepEqual(afterTabs({ ...s, view: 'pages' }, { ...none, behind: true }), { ...s, view: 'pages' });
  assert.deepEqual(afterTabs({ ...s, view: 'pages' }, { ...none, last: true }), s);
  const t: State = { ...narrow, layout: 'term-closed', view: 'pages' };
  assert.deepEqual(afterTyped(t), { ...t, view: 'terminal' });
});

test('the Terminal button closes and opens the terminal, as the arrows do', () => {
  assert.equal(toggleTerminal('split'), 'term-closed');
  assert.equal(toggleTerminal('term-closed'), 'split');
  // The terminal fills the window: the button closes it and the pages fill it instead.
  assert.equal(toggleTerminal('tabs-closed'), 'term-closed');
  // The same layouts the divider's arrows reach.
  assert.equal(toggleTerminal('split'), arrow('split', 'left'));
  assert.equal(toggleTerminal('term-closed'), arrow('term-closed', 'right'));
});

test('wide, a press of the Terminal button toggles the layout; narrow, the side shown', () => {
  assert.deepEqual(terminalPress(wide), { ...wide, layout: 'term-closed' });
  assert.deepEqual(terminalPress({ ...wide, layout: 'term-closed' }), wide);
  const s: State = { ...narrow, layout: 'tabs-closed', view: 'pages' };
  assert.deepEqual(terminalPress(s), { ...s, view: 'terminal' });
  assert.deepEqual(terminalPress({ ...s, view: 'terminal' }), s);
});

// The bar's brand names the tool of the tab in front while the pages show;
// else the page's host: the place's tool on the page's own origin, else cast.
test('the brand is the front tab\'s tool while the pages show, else the page\'s host', () => {
  const tools: PlaceTool[] = [
    { name: 'diazo', href: 'https://diazo.ws.test/', up: true },
    { name: 'cast', href: 'https://cast.ws.test/', up: true },
    { name: 'galley', href: '', up: false },
  ];
  const withTool: TabList = { session: 's', selected: 'd', tabs: [{ ...tab('d'), tool: 'diazo' }, tab('o')] };
  assert.equal(brandTool(tools, withTool, true, 'https://cast.ws.test')?.name, 'diazo');
  assert.equal(brandTool(tools, withTool, false, 'https://cast.ws.test')?.name, 'cast', 'the terminal alone: the host');
  assert.equal(brandTool(tools, { ...withTool, selected: 'o' }, true, 'https://cast.ws.test')?.name, 'cast', 'a page that is no tool\'s');
  assert.equal(brandTool(tools, list(''), true, 'https://diazo.ws.test')?.name, 'diazo', 'the host is the tool on the page\'s origin');
  assert.equal(brandTool(tools, list(''), true, 'http://127.0.0.1:9')?.name, 'cast', 'no tool on the page\'s origin: cast');
  assert.equal(brandTool([], list(''), true, 'http://127.0.0.1:9'), undefined, 'no place: no brand');
});

test('only a plain left click leaves for the tool; a middle or modified click is the link\'s', () => {
  const plain = { button: 0, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false };
  assert.equal(plainClick(plain), true);
  assert.equal(plainClick({ ...plain, button: 1 }), false);
  for (const k of ['metaKey', 'ctrlKey', 'shiftKey', 'altKey'] as const) assert.equal(plainClick({ ...plain, [k]: true }), false, k);
});

test('a tool started for the bar is left for at its tab\'s address, else its href', () => {
  assert.equal(startedAt(list('b', 'a', 'b'), 'https://galley.ws.test/'), 'http://127.0.0.1:1/b');
  assert.equal(startedAt(list(''), 'https://galley.ws.test/'), 'https://galley.ws.test/');
});

test('× leaves for the tab showing, else the place\'s home, else the server\'s /', () => {
  const origin = 'http://127.0.0.1:9';
  assert.equal(leaveTo(list('b', 'a', 'b'), 'http://home/', origin), 'http://127.0.0.1:1/b');
  assert.equal(leaveTo(list(''), 'http://home/', origin), 'http://home/');
  assert.equal(leaveTo(list(''), '', origin), 'http://127.0.0.1:9/');
});
