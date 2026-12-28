import { test, eq, assert, fixture } from './harness.js';
import { h } from '/_kit/dom.js';
import { boxGrid } from '/_kit/boxes.js';

// The launcher's two groups (billet's PLAN2 draws them so): shown tools with
// a ⋯, the rest to add with none.
const tool = (key, menu) => ({ key, title: key, sub: `${key}'s summary`, foot: [h('span', { class: 'kit-meta' }, 'running'), h('a', { class: 'kit-ctl', href: '#' }, 'Open')], menu });
const grid = (heard = [], ran = []) => boxGrid({
  groups: [
    { key: 'A', label: 'On this workspace', boxes: ['diazo', 'cast', 'galley'].map(k => tool(k, [{ label: 'Hide from this workspace', run: () => ran.push(k) }])) },
    { key: 'B', label: 'Add to this workspace', boxes: ['muda', 'casebook', 'cull'].map(k => tool(k)) },
  ],
  onMove: (key, group, index) => heard.push([key, group, index]),
});
const box = (el, key) => el.querySelector(`[data-key="${key}"]`);

// A window w px wide holding the kit's CSS, as dom.test.js's bandWindow.
async function windowOf(w) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:600px; border:0; display:block`;
  win.srcdoc = '<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><style>html,body{margin:0}</style><body>';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await new Promise(r => setTimeout(r, 50));
  return win.contentDocument;
}
const columns = (doc, ul) => doc.defaultView.getComputedStyle(ul).gridTemplateColumns.trim().split(/\s+/).map(parseFloat);

test('boxes: two groups draw their boxes in columns at least 240px wide, one to a line at 390px', async () => {
  for (const [w, many] of [[1100, true], [390, false]]) {
    const doc = await windowOf(w);
    const el = grid();
    doc.body.append(el);
    const lists = [...el.querySelectorAll('ul.kit-boxes')];
    eq(lists.length, 2, 'one list per group');
    eq(lists.map(ul => ul.children.length), [3, 3], 'each group\'s boxes');
    for (const ul of lists) {
      const cols = columns(doc, ul);
      assert(cols.every(c => c >= 240), `at ${w}px the columns are ${cols}`);
      assert(many ? cols.length > 1 : cols.length === 1, `at ${w}px ${cols.length} to a line`);
    }
    const first = box(el, 'diazo');
    assert(first.querySelector('.kit-group-grip[draggable="true"]').textContent === '⠿', 'each box has its ⠿ grip');
    eq(first.querySelector('.kit-title').textContent, 'diazo');
  }
  fixture().replaceChildren();
});

test('boxes: dragging the second box of B before the first box of A calls onMove with A and index 0', () => {
  const heard = [];
  const el = grid(heard);
  fixture().append(el);
  const dt = new DataTransfer();
  box(el, 'casebook').querySelector('.kit-group-grip').dispatchEvent(new DragEvent('dragstart', { bubbles: true, dataTransfer: dt }));
  const target = box(el, 'diazo');
  const r = target.getBoundingClientRect();
  const at = { bubbles: true, cancelable: true, dataTransfer: dt, clientX: r.left + 2, clientY: r.top + r.height / 2 };
  target.dispatchEvent(new DragEvent('dragover', at));
  assert(target.classList.contains('kit-drop-before'), 'the drop marker is before diazo');
  target.dispatchEvent(new DragEvent('drop', at));
  eq(heard, [['casebook', 'A', 0]]);
  fixture().replaceChildren();
});

test('boxes: Move earlier on the first box is disabled', () => {
  const heard = [];
  const el = grid(heard);
  fixture().append(el);
  const item = (key, action) => box(el, key).querySelector(`.kit-row-pop [data-action="${action}"]`);
  eq(item('diazo', 'earlier').textContent, 'Move earlier', 'its name alone');
  assert(item('diazo', 'earlier').disabled, 'Move earlier on diazo is disabled');
  assert(!item('diazo', 'later').disabled, 'Move later on diazo is not');
  item('diazo', 'earlier').click();
  eq(heard, [], 'and never runs');
  assert(!box(el, 'muda').querySelector('.kit-row-more'), 'a box with no menu has no ⋯');
  fixture().replaceChildren();
});

test('boxes: the caller\'s ⋯ item runs', () => {
  const ran = [];
  const el = grid([], ran);
  fixture().append(el);
  const b = box(el, 'cast');
  b.querySelector('.kit-row-more').click();
  const hide = [...b.querySelectorAll('.kit-row-pop [role="menuitem"]')].find(i => i.textContent === 'Hide from this workspace');
  hide.click();
  eq(ran, ['cast']);
  fixture().replaceChildren();
});

test('boxes: a box tile keeps its own look, whatever else in the kit is named a tile', async () => {
  const doc = await windowOf(1280);
  const el = grid();
  doc.body.append(el);
  const s = doc.defaultView.getComputedStyle(box(el, 'diazo'));
  eq([s.display, s.flexDirection, s.padding, s.cursor, s.borderTopWidth], ['flex', 'column', '12px 14px', 'auto', '1px']);
});

test('boxes: a description is muted like the status below it', () => {
  const el = grid();
  fixture().append(el);
  eq(getComputedStyle(el.querySelector('.kit-tile > .kit-sub')).color, getComputedStyle(el.querySelector('.kit-tile-foot > .kit-meta')).color);
});
