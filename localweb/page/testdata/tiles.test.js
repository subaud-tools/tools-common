import { test, eq, assert, fixture, focusEl } from './harness.js';
import { choiceTiles } from '/_kit/tiles.js';

const SIZES = [
  { value: 't4g.large', title: 't4g.large', line: '2 vCPU · 8 GiB. The cheapest.' },
  { value: 'c9g.xlarge', title: 'c9g.xlarge', line: '4 vCPU · 8 GiB. Gates run faster.', tag: 'recommended' },
  { value: 'm9g.xlarge', title: 'm9g.xlarge', line: '4 vCPU · 16 GiB. Room for big builds.' },
  { value: 'r9g.xlarge', title: 'r9g.xlarge', line: '4 vCPU · 32 GiB. Several sessions at once.' },
];

function make(o = {}) {
  const picks = [];
  const t = choiceTiles({ label: 'How big a machine?', tiles: SIZES, onPick: (v, all) => picks.push([v, all]), ...o });
  fixture().append(t.el);
  return { t, picks };
}
const tiles = t => [...t.el.querySelectorAll('.kit-choice')];
const tile = (t, v) => tiles(t).find(x => x.dataset.value === v);
const checked = t => tiles(t).map(x => x.getAttribute('aria-checked'));
const key = (el, k) => {
  const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true });
  el.dispatchEvent(e);
  return e;
};

test('choiceTiles: a radiogroup named by label, each tile a radio button with its tag, title and line', () => {
  const { t } = make();
  eq([t.el.className, t.el.getAttribute('role'), t.el.getAttribute('aria-label')], ['kit-choices', 'radiogroup', 'How big a machine?']);
  eq(tiles(t).map(x => [x.tagName, x.type, x.getAttribute('role')]), SIZES.map(() => ['BUTTON', 'button', 'radio']));
  const c = tile(t, 'c9g.xlarge');
  eq([...c.children].map(x => [x.tagName, x.textContent]), [['SMALL', 'recommended'], ['B', 'c9g.xlarge'], ['SPAN', '4 vCPU · 8 GiB. Gates run faster.']]);
  eq([...tile(t, 't4g.large').children].map(x => x.tagName), ['B', 'SPAN'], 'no tag, no small');
  eq(checked(t), ['false', 'false', 'false', 'false']);
});

test('choiceTiles: multi makes a group of checkboxes', () => {
  const { t } = make({ multi: true });
  eq(t.el.getAttribute('role'), 'group');
  eq(tiles(t).map(x => x.getAttribute('role')), ['checkbox', 'checkbox', 'checkbox', 'checkbox']);
});

test('choiceTiles: aria-checked and on follow the picks, starting from chosen', () => {
  const { t } = make({ chosen: ['m9g.xlarge'] });
  eq(checked(t), ['false', 'false', 'true', 'false']);
  assert(tile(t, 'm9g.xlarge').classList.contains('on'), 'the chosen one is on');
  tile(t, 'c9g.xlarge').click();
  eq(checked(t), ['false', 'true', 'false', 'false']);
  eq(tiles(t).map(x => x.classList.contains('on')), [false, true, false, false]);
  eq(t.chosen(), ['c9g.xlarge']);
});

test('choiceTiles: one pick fires onPick once per press, the tile that is on included', () => {
  const { t, picks } = make();
  tile(t, 'c9g.xlarge').click();
  eq(picks, [['c9g.xlarge', ['c9g.xlarge']]]);
  tile(t, 'c9g.xlarge').click();
  eq(picks.length, 2, 'a press on the tile that is on fires again, so a step can go on');
  eq(checked(t), ['false', 'true', 'false', 'false']);
});

test('choiceTiles: multi toggles each press, onPick hearing the value and every pick', () => {
  const { t, picks } = make({ multi: true, chosen: ['t4g.large'] });
  tile(t, 'm9g.xlarge').click();
  tile(t, 't4g.large').click();
  eq(checked(t), ['false', 'false', 'true', 'false']);
  eq(t.chosen(), ['m9g.xlarge']);
  eq(picks, [['m9g.xlarge', ['t4g.large', 'm9g.xlarge']], ['t4g.large', ['m9g.xlarge']]]);
});

test('choiceTiles: one tile takes the Tab stop, the one on or else the first', () => {
  const { t } = make();
  eq(tiles(t).map(x => x.tabIndex), [0, -1, -1, -1]);
  const { t: u } = make({ chosen: ['r9g.xlarge'] });
  eq(tiles(u).map(x => x.tabIndex), [-1, -1, -1, 0]);
});

test('choiceTiles: the arrow keys move between tiles, wrapping, and Home and End go to the ends', () => {
  const { t, picks } = make();
  const at = () => tiles(t).indexOf(document.activeElement);
  focusEl(tiles(t)[0]);
  assert(key(tiles(t)[0], 'ArrowRight').defaultPrevented, 'the arrow is the tiles\'');
  eq(at(), 1);
  key(document.activeElement, 'ArrowDown');
  eq(at(), 2);
  key(document.activeElement, 'ArrowLeft');
  key(document.activeElement, 'ArrowUp');
  eq(at(), 0);
  key(document.activeElement, 'ArrowLeft');
  eq(at(), 3, 'wraps to the last');
  key(document.activeElement, 'ArrowRight');
  eq(at(), 0, 'wraps to the first');
  key(document.activeElement, 'End');
  eq(at(), 3);
  key(document.activeElement, 'Home');
  eq(at(), 0);
  eq(tiles(t).map(x => x.tabIndex), [0, -1, -1, -1], 'the Tab stop follows the focus');
  eq(picks, [], 'moving picks nothing');
  eq(checked(t), ['false', 'false', 'false', 'false']);
});

// The runner can send only synthetic keys, which never activate a button, so
// a keydown handler plus the button's own click on Enter (or on Space's keyup)
// can't be caught here. The tiles pick only on click, and leave Enter and
// Space to the button, whose activation is one click: one press, one pick.
test('choiceTiles: Enter and Space are the button\'s own, so a press picks once, by its click', () => {
  const { t, picks } = make();
  focusEl(tiles(t)[1]);
  for (const k of ['Enter', ' ']) {
    assert(!key(tiles(t)[1], k).defaultPrevented, `${JSON.stringify(k)} is left to the button`);
    const up = new KeyboardEvent('keyup', { key: k, bubbles: true, cancelable: true });
    tiles(t)[1].dispatchEvent(up);
    assert(!up.defaultPrevented, `${JSON.stringify(k)}'s keyup is left to the button`);
  }
  eq(picks, [], 'a key alone picks nothing: the button\'s click does');
  let clicks = 0;
  t.el.addEventListener('click', () => clicks++);
  tiles(t)[1].click();
  tiles(t)[2].click();
  tiles(t)[2].click();
  eq([clicks, picks.length], [3, 3], 'one pick per click');
  eq(checked(t), ['false', 'false', 'true', 'false']);
});

// A page of the tiles in its own window, w wide, so the kit's phone widths
// are the window's.
async function sized(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:700px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>body{margin:0;padding:24px}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  return win.contentDocument;
}

test('choiceTiles at 390: the tiles stack in one column', async () => {
  const doc = await sized(390);
  const t = choiceTiles({ label: 'Size', tiles: SIZES, onPick() {} });
  doc.body.append(t.el);
  const r = tiles(t).map(x => x.getBoundingClientRect());
  assert(r.every(x => Math.abs(x.left - r[0].left) < 1), 'one left edge');
  assert(r.every((x, i) => i === 0 || x.top >= r[i - 1].bottom), 'each under the one before');
  eq(doc.documentElement.scrollWidth, 390, 'nothing scrolls sideways');
});

test('choiceTiles at 1280: the tiles sit in rows, each at least 220px wide', async () => {
  const doc = await sized(1280);
  const t = choiceTiles({ label: 'Size', tiles: SIZES, onPick() {} });
  doc.body.append(t.el);
  const r = tiles(t).map(x => x.getBoundingClientRect());
  assert(r.every(x => x.width >= 220), `widths ${r.map(x => x.width)}`);
  assert(Math.abs(r[1].top - r[0].top) < 1, 'the second beside the first');
});
