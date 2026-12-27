import { test, eq, assert, fixture } from './harness.js';
import { h } from '/_kit/dom.js';
import { tree } from '/_kit/tree.js';
import { createKeys } from '/_kit/keys.js';

// Three levels, as kempt's Layers draws them: a layer, its packages, a
// package's steps and their entries.
const nodes = () => [
  { id: 'starter', kind: 'layer', label: 'starter', badges: ['base'], meta: 'subaud-tools/starter · 13 packages' },
  {
    id: 'dotfiles', kind: 'layer', label: 'dotfiles', badges: ['user'], meta: 'schuettc/dotfiles @ main', open: true,
    children: [
      {
        id: 'pi-personal', kind: 'package', label: 'pi-personal', changed: true, meta: 'needs pi',
        children: [
          { id: 'hail', label: 'npm:pi-hail', badges: [{ label: '0.8.0', mark: 'pinned' }], meta: 'installed 0.8.0 · newest 0.8.3' },
          { id: 'casebook', label: 'npm:pi-casebook', badges: [{ label: '0.14.2', mark: 'rolling' }], meta: 'rolling · current' },
        ],
      },
      { id: 'core', kind: 'package', label: 'core', meta: 'install · symlink ×5' },
    ],
  },
];

const item = (el, id) => el.querySelector(`[role="treeitem"][data-id="${id}"]`);
const shown = el => [...el.querySelectorAll('[role="treeitem"]')].map(li => li.dataset.id);
const press = (target, key) => {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
  target.dispatchEvent(e);
  return e;
};

test('tree: draws each node with its kind, label, badges and meta, a closed branch\'s children not drawn', () => {
  const t = tree({ label: 'Layers', nodes: nodes() });
  fixture().append(t.el);
  assert(t.el.matches('ul.kit-tree[role="tree"]'), 'ul.kit-tree, role tree');
  eq(t.el.getAttribute('aria-label'), 'Layers');
  eq(shown(t.el), ['starter', 'dotfiles', 'pi-personal', 'core']);
  eq(item(t.el, 'starter').getAttribute('aria-expanded'), null, 'starter has no children: a leaf');
  eq(item(t.el, 'dotfiles').getAttribute('aria-expanded'), 'true');
  eq(item(t.el, 'pi-personal').getAttribute('aria-expanded'), 'false');
  const row = item(t.el, 'dotfiles').querySelector(':scope > .kit-tree-node');
  eq([...row.children].map(c => c.className), ['kit-tree-tw', 'kit-tree-kind', 'kit-tree-label', 'kit-pill', 'kit-tree-meta']);
  eq([row.querySelector('.kit-tree-tw').textContent, row.querySelector('.kit-tree-kind').textContent, row.querySelector('.kit-tree-label').textContent], ['▾', 'layer', 'dotfiles']);
  eq(item(t.el, 'pi-personal').querySelector('.kit-tree-tw').textContent, '▸');
  assert(item(t.el, 'dotfiles').querySelector(':scope > ul.kit-tree-group[role="group"]'), 'an open branch holds its children in ul[role=group]');
  assert(item(t.el, 'pi-personal').querySelector('.kit-tree-node').classList.contains('changed'), 'a changed node is marked');
  eq(item(t.el, 'pi-personal').querySelector('.kit-label-hidden').textContent, 'changed');
  assert(!item(t.el, 'core').querySelector('.kit-tree-node').classList.contains('changed'), 'and only it');
  eq(item(t.el, 'starter').querySelector('.kit-tree-label').classList.contains('kit-tree-leaf'), true, 'a leaf\'s label reads as an entry');
  eq(t.el.querySelectorAll('[tabindex="0"]').length, 1, 'one node takes the tab stop');
  eq(item(t.el, 'starter').tabIndex, 0, 'the first, with none picked');
});

test('tree: a version badge carries its mark', () => {
  const t = tree({ label: 'Layers', nodes: [{ id: 'a', label: 'a', open: true, children: nodes()[1].children[0].children }] });
  fixture().append(t.el);
  const b = item(t.el, 'hail').querySelector('.kit-tree-ver');
  eq([b.textContent, b.dataset.mark, b.getAttribute('aria-label')], ['0.8.0', 'pinned', 'pinned 0.8.0']);
  eq(item(t.el, 'casebook').querySelector('.kit-tree-ver').dataset.mark, 'rolling');
});

test('tree: a press on ▸ opens the branch in place, on ▾ closes it, and onToggle hears each', () => {
  const heard = [];
  const t = tree({ label: 'Layers', nodes: nodes(), onToggle: (id, open) => heard.push([id, open]) });
  fixture().append(t.el);
  const el = t.el;
  item(el, 'pi-personal').querySelector('.kit-tree-tw').click();
  eq(shown(el), ['starter', 'dotfiles', 'pi-personal', 'hail', 'casebook', 'core'], 'three levels showing');
  eq(item(el, 'pi-personal').getAttribute('aria-expanded'), 'true');
  assert(t.el === el && el.isConnected, 'in place: the same tree');
  item(el, 'dotfiles').querySelector('.kit-tree-tw').click();
  eq(shown(el), ['starter', 'dotfiles']);
  item(el, 'dotfiles').querySelector('.kit-tree-tw').click();
  eq(shown(el), ['starter', 'dotfiles', 'pi-personal', 'hail', 'casebook', 'core'], 'pi-personal stays open under it');
  eq(heard, [['pi-personal', true], ['dotfiles', false], ['dotfiles', true]]);
});

test('tree: a press on a node picks it; ↑ ↓ move, → opens then steps in, ← steps out then closes, ↵ picks', () => {
  const picks = [];
  const t = tree({ label: 'Layers', nodes: nodes(), onPick: (id, node) => picks.push([id, node.label]) });
  fixture().append(t.el);
  const el = t.el;
  item(el, 'core').querySelector('.kit-tree-label').click();
  eq(picks, [['core', 'core']]);
  eq(item(el, 'core').getAttribute('aria-selected'), 'true');
  assert(item(el, 'core').querySelector('.kit-tree-node').classList.contains('sel'), 'the picked node is marked');
  eq(el.querySelectorAll('[aria-selected="true"]').length, 1);
  assert(document.activeElement === item(el, 'core'), 'the picked node has the focus');
  assert(press(document.activeElement, 'ArrowUp').defaultPrevented, '↑ is handled');
  assert(document.activeElement === item(el, 'pi-personal'), '↑ moves to pi-personal');
  press(document.activeElement, 'ArrowRight');
  eq(item(el, 'pi-personal').getAttribute('aria-expanded'), 'true', '→ opens a closed branch');
  assert(document.activeElement === item(el, 'pi-personal'), 'and stays on it');
  press(document.activeElement, 'ArrowRight');
  assert(document.activeElement === item(el, 'hail'), '→ on an open branch steps to its first child');
  press(document.activeElement, 'ArrowDown');
  assert(document.activeElement === item(el, 'casebook'), '↓ moves to the next showing');
  press(document.activeElement, 'ArrowRight');
  assert(document.activeElement === item(el, 'casebook'), '→ on a leaf does nothing');
  press(document.activeElement, 'ArrowLeft');
  assert(document.activeElement === item(el, 'pi-personal'), '← on a leaf steps out to its parent');
  press(document.activeElement, 'ArrowLeft');
  eq(item(el, 'pi-personal').getAttribute('aria-expanded'), 'false', '← closes an open branch');
  press(document.activeElement, 'ArrowDown');
  assert(document.activeElement === item(el, 'core'), '↓ goes past the closed branch\'s children');
  press(document.activeElement, 'ArrowDown');
  assert(document.activeElement === item(el, 'core'), '↓ on the last stays');
  press(document.activeElement, 'ArrowUp');
  press(document.activeElement, 'ArrowUp');
  press(document.activeElement, 'Enter');
  eq(picks, [['core', 'core'], ['dotfiles', 'dotfiles']], '↵ picks');
  eq(item(el, 'dotfiles').getAttribute('aria-selected'), 'true');
  eq(item(el, 'core').getAttribute('aria-selected'), 'false');
  eq([...el.querySelectorAll('[tabindex="0"]')].map(li => li.dataset.id), ['dotfiles'], 'the tab stop follows the focus');
});

test('tree: its keys act only while a node has the focus, and sit beside a page\'s createKeys list with no clash', () => {
  const calls = [];
  const keys = createKeys({ list: { move: d => calls.push(`move${d}`), open: () => calls.push('open'), toggle() {}, toggleRange() {} } });
  try {
    const picks = [];
    // keys, as 0.167.0's first cut took it, is ignored: the tree registers nothing.
    const t = tree({ label: 'Layers', nodes: nodes(), picked: 'dotfiles', keys, onPick: id => picks.push(id) });
    eq(keys.bindings().filter(b => b.group === 'tree').length, 0, 'nothing in the page\'s registry');
    const outside = document.createElement('button');
    outside.textContent = '0.8.3';
    fixture().append(t.el, outside);
    eq(item(t.el, 'dotfiles').tabIndex, 0, 'the picked node takes the tab stop');
    outside.focus();
    press(outside, 'ArrowDown');
    press(outside, 'Enter');
    assert(document.activeElement === outside, 'a key on a control outside the tree stays there');
    eq(picks, [], 'and the tree takes none');
    eq(t.el.querySelectorAll('[tabindex="0"]')[0].dataset.id, 'dotfiles', 'its cursor has not moved');
    eq(calls, ['move1'], 'the page\'s own list keys still work outside it');
    item(t.el, 'dotfiles').focus();
    assert(press(document.activeElement, 'ArrowDown').defaultPrevented, '↓ on a node is the tree\'s');
    assert(document.activeElement === item(t.el, 'pi-personal'), 'and moves');
    press(document.activeElement, 'Enter');
    eq(picks, ['pi-personal']);
    eq(calls, ['move1'], 'the page\'s list heard neither');
  } finally { keys.destroy(); }
});

test('tree: a lazy branch that starts open loads at once', async () => {
  const calls = [];
  const t = tree({ label: 'Layers', nodes: [{ id: 'lm', label: 'lm', open: true, load: () => { calls.push('lm'); return [{ id: 'y', label: 'y' }]; } }] });
  fixture().append(t.el);
  eq(calls, ['lm'], 'load ran on the first draw');
  await new Promise(r => setTimeout(r, 0));
  eq(shown(t.el), ['lm', 'y']);
  t.set([{ id: 'lm', label: 'lm', open: true, load: () => { calls.push('again'); return []; } }]);
  await new Promise(r => setTimeout(r, 0));
  eq(calls, ['lm'], 'a redraw does not load it again');
});

test('tree: a lazy branch that starts open and fails says so once, and tries again on a close and an open', async () => {
  let n = 0;
  const t = tree({ label: 'Layers', nodes: [{ id: 'lm', label: 'lm', open: true, load: () => { n++; return Promise.reject(new Error('offline')); } }] });
  fixture().append(t.el);
  await new Promise(r => setTimeout(r, 0));
  await new Promise(r => setTimeout(r, 0));
  eq(n, 1, 'one call, no loop');
  eq(item(t.el, 'lm').querySelector('.kit-tree-group').textContent, "Failed to load: offline");
  t.toggle('lm', false);
  t.toggle('lm', true);
  eq(n, 2);
});

test('tree: a branch with load draws Loading… then the children it answers', async () => {
  let done;
  const calls = [];
  const t = tree({ label: 'Layers', nodes: [{ id: 'lm', label: 'lm', load: () => { calls.push('lm'); return new Promise(r => { done = r; }); } }] });
  fixture().append(t.el);
  eq(item(t.el, 'lm').getAttribute('aria-expanded'), 'false', 'a branch before it loads');
  item(t.el, 'lm').querySelector('.kit-tree-tw').click();
  eq(item(t.el, 'lm').querySelector('.kit-tree-group').textContent, 'Loading…');
  done([{ id: 'x', label: 'x' }]);
  await new Promise(r => setTimeout(r, 0));
  eq(shown(t.el), ['lm', 'x']);
  item(t.el, 'lm').querySelector('.kit-tree-tw').click();
  item(t.el, 'lm').querySelector('.kit-tree-tw').click();
  eq(calls, ['lm'], 'loaded once');
  eq(shown(t.el), ['lm', 'x']);
});

test('tree: set redraws with new nodes and keeps what is open and picked', () => {
  const t = tree({ label: 'Layers', nodes: nodes(), picked: 'core' });
  fixture().append(t.el);
  item(t.el, 'pi-personal').querySelector('.kit-tree-tw').click();
  const next = nodes();
  next[1].children[1].meta = 'install · symlink ×6';
  t.set(next);
  eq(shown(t.el), ['starter', 'dotfiles', 'pi-personal', 'hail', 'casebook', 'core']);
  eq(item(t.el, 'core').querySelector('.kit-tree-meta').textContent, 'install · symlink ×6');
  eq(item(t.el, 'core').getAttribute('aria-selected'), 'true');
  t.pick('hail');
  eq(item(t.el, 'hail').getAttribute('aria-selected'), 'true');
  eq(item(t.el, 'core').getAttribute('aria-selected'), 'false');
});

// Settings as kempt's Layers draws them: a control at the line's end, a list
// under the line.
const settings = () => {
  const field = document.createElement('input');
  field.className = 'kit-input';
  field.value = 'claude-opus-5-5';
  const chips = document.createElement('span');
  chips.className = 'chips';
  chips.append(Object.assign(document.createElement('span'), { className: 'kit-pill', textContent: 'pi ×' }));
  return [
    { id: 'model', kind: 'setting', label: 'pi · default model', meta: 'wins', control: field },
    { id: 'short', kind: 'setting', label: 'pi · short list', meta: '3 on the list', under: chips },
  ];
};

test('tree: a node\'s control is drawn at the end of its line and its under on a line beneath it', () => {
  const t = tree({ label: 'Layers', nodes: settings() });
  fixture().append(t.el);
  const row = item(t.el, 'model').querySelector(':scope > .kit-tree-node');
  eq([...row.children].map(c => c.className), ['kit-tree-tw', 'kit-tree-kind', 'kit-tree-label kit-tree-leaf', 'kit-tree-meta', 'kit-tree-control']);
  assert(row.querySelector('.kit-tree-control > input.kit-input'), 'the control goes in as it is');
  const list = item(t.el, 'short').querySelector(':scope > .kit-tree-node');
  eq([...list.children].map(c => c.className), ['kit-tree-tw', 'kit-tree-kind', 'kit-tree-label kit-tree-leaf', 'kit-tree-meta', 'kit-tree-under']);
  assert(list.querySelector('.kit-tree-under > .chips'), 'the under goes in as it is');
});

test('tree: a press on a node\'s control or under doesn\'t pick the node', () => {
  const picks = [];
  const nodes = settings();
  const wrap = document.createElement('span');
  wrap.textContent = 'Asks';
  nodes[0].control = wrap;
  const t = tree({ label: 'Layers', nodes, onPick: id => picks.push(id) });
  fixture().append(t.el);
  item(t.el, 'model').querySelector('.kit-tree-control > span').click();
  item(t.el, 'short').querySelector('.kit-tree-under .kit-pill').click();
  eq(picks, [], 'neither picked');
  eq(t.el.querySelectorAll('[aria-selected="true"]').length, 0);
  item(t.el, 'model').querySelector('.kit-tree-label').click();
  eq(picks, ['model'], 'the line still picks');
});

test('tree: ↑ ↓ ↵ typed in a text control stay in it', () => {
  const picks = [];
  const t = tree({ label: 'Layers', nodes: settings(), onPick: id => picks.push(id) });
  fixture().append(t.el);
  const field = item(t.el, 'model').querySelector('.kit-tree-control input');
  field.focus();
  for (const key of ['ArrowUp', 'ArrowDown', 'Enter', 'ArrowLeft', 'ArrowRight']) {
    assert(!press(field, key).defaultPrevented, `${key} is the field's`);
    assert(document.activeElement === field, `${key} leaves the focus in the field`);
  }
  eq(picks, [], 'nothing picked');
  eq(item(t.el, 'short').getAttribute('aria-selected'), 'false');
});

test('tree: a lazy branch loading while a node\'s text control has the focus leaves the focus there', async () => {
  let done;
  const nodes = [...settings(), { id: 'lm', label: 'lm', open: true, load: () => new Promise(r => { done = r; }) }];
  const t = tree({ label: 'Layers', nodes });
  fixture().append(t.el);
  const field = item(t.el, 'model').querySelector('.kit-tree-control input');
  field.focus();
  field.setSelectionRange(3, 3);
  done([{ id: 'x', label: 'x' }]);
  await new Promise(r => setTimeout(r, 0));
  eq(shown(t.el), ['model', 'short', 'lm', 'x'], 'the branch loaded');
  assert(document.activeElement === field, 'the field keeps the focus');
  eq(field.selectionStart, 3, 'and its caret');
});

// A window w px wide holding the kit's CSS, as boxes.test.js's windowOf.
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

test('tree: at 1280px a long meta ends in an ellipsis on one line; at 390px the kind hides and the indent narrows', async () => {
  const long = nodes();
  long[1].meta = 'schuettc/dotfiles @ main 4f1c2e0 · 2 not saved · '.repeat(12);
  const indent = {};
  for (const w of [1280, 390]) {
    const doc = await windowOf(w);
    const t = tree({ label: 'Layers', nodes: long });
    doc.body.append(t.el);
    const view = doc.defaultView;
    const row = item(t.el, 'dotfiles').querySelector('.kit-tree-node');
    const meta = row.querySelector('.kit-tree-meta');
    const kind = row.querySelector('.kit-tree-kind');
    if (w === 1280) {
      eq(view.getComputedStyle(meta).textOverflow, 'ellipsis');
      assert(meta.scrollWidth > meta.clientWidth, 'the meta is cut');
      assert(row.getBoundingClientRect().height < 40, `one line: ${row.getBoundingClientRect().height}px`);
      assert(row.getBoundingClientRect().right <= doc.documentElement.clientWidth + 0.5, 'inside the window');
      assert(kind.getBoundingClientRect().width > 0, 'the kind shows');
    } else {
      eq(view.getComputedStyle(kind).display, 'none', 'the kind hides');
    }
    const child = item(t.el, 'pi-personal').querySelector('.kit-tree-node');
    indent[w] = child.getBoundingClientRect().left - row.getBoundingClientRect().left;
  }
  assert(indent[390] < indent[1280], `the indent narrows: ${indent[390]} < ${indent[1280]}`);
  fixture().replaceChildren();
});

test('tree: a branch\'s toggle is drawn 24px with a press of at least 32px, rows stay 30px and leaf labels line up', () => {
  const t = tree({ label: 'Layers', nodes: nodes() });
  fixture().append(t.el);
  const tw = item(t.el, 'starter').querySelector('.kit-tree-tw');
  const tws = item(t.el, 'pi-personal').querySelector('.kit-tree-tw');
  const box = tws.getBoundingClientRect();
  eq([box.width, box.height], [24, 24], 'the drawn toggle');
  const press = getComputedStyle(tws, '::before');
  assert(parseFloat(press.width) >= 32 && parseFloat(press.height) >= 32, `press ${press.width} x ${press.height}`);
  eq(getComputedStyle(tw, '::before').content, 'none', 'a leaf has no press of its own');
  eq(item(t.el, 'pi-personal').querySelector(':scope > .kit-tree-node').getBoundingClientRect().height, 30, 'row height');
  eq(tw.getBoundingClientRect().width, 24, 'a leaf keeps the toggle\'s column');
});

test('tree: at 390px a badge that wraps starts where the label does', async () => {
  const doc = await windowOf(390);
  const t = tree({ label: 'x', nodes: [{ id: 'a', label: 'systematic-debugging-of-things', strong: true, wrap: true, badges: ['this workspace’s own', 'not saved yet'], meta: 'where it is', under: h('p', null, 'why') }] });
  doc.body.append(t.el);
  const at = s => t.el.querySelector(s).getBoundingClientRect();
  const label = at('.kit-tree-label'), badge = at('.kit-pill');
  assert(badge.top >= label.bottom, `it wraps: ${badge.top} under ${label.bottom}`);
  assert(Math.abs(badge.left - label.left) < 1, `the badge at ${badge.left}, the label at ${label.left}`);
  fixture().replaceChildren();
});

test('tree: at 390px a node\'s control starts where its under does', async () => {
  const doc = await windowOf(390);
  const t = tree({ label: 'Layers', nodes: [{ id: 'p', kind: 'package', label: 'pi-personal', control: document.createElement('input'), under: 'its detail' }] });
  doc.body.append(t.el);
  const row = item(t.el, 'p').querySelector('.kit-tree-node');
  const start = sel => { const e = row.querySelector(sel); return e.getBoundingClientRect().left + parseFloat(doc.defaultView.getComputedStyle(e).paddingLeft); };
  eq(start('.kit-tree-control'), start('.kit-tree-under'));
  fixture().replaceChildren();
});

test('tree: openAll opens or closes every branch in one draw, onToggle hearing each and onPick nothing, and its button says which', () => {
  const heard = [];
  let picks = 0;
  const lazy = { id: 'later', label: 'later', load: () => { throw new Error('not asked'); } };
  const t = tree({ label: 'Layers', nodes: [...nodes(), lazy], onToggle: (id, on) => heard.push([id, on]), onPick: () => picks++ });
  fixture().append(t.expandAll, t.el);
  eq(t.expandAll.textContent, 'Expand all', 'one branch is closed');
  t.expandAll.click();
  eq(heard, [['pi-personal', true]], 'a branch already open is not told, nor one still to load');
  eq([t.expandAll.textContent, shown(t.el).includes('hail')], ['Collapse all', true]);
  t.expandAll.click();
  eq(heard.slice(1), [['pi-personal', false], ['dotfiles', false]], 'children first');
  eq([shown(t.el), t.expandAll.textContent, picks], [['starter', 'dotfiles', 'later'], 'Expand all', 0]);
  t.set([{ id: 'a', label: 'a' }]);
  assert(t.expandAll.hidden, 'nothing to open');
});

test('tree: with folds, the button reads Collapse all while one of those branches is open', () => {
  const pkg = id => ({ id, kind: 'package', label: id, children: [{ id: `${id}-step`, label: 'install' }] });
  const t = tree({ label: 'Layers', nodes: [{ id: 'base', kind: 'layer', label: 'base', open: true, children: [pkg('a'), pkg('b')] }], folds: n => n.kind === 'package' });
  fixture().append(t.expandAll, t.el);
  eq(t.expandAll.textContent, 'Expand all', 'an open layer alone doesn\'t count');
  t.toggle('a', true);
  eq(t.expandAll.textContent, 'Collapse all', 'one package is open');
  t.expandAll.click();
  eq([t.expandAll.textContent, shown(t.el)], ['Expand all', ['base']], 'every branch is closed, the layer too');
  t.expandAll.click();
  eq([t.expandAll.textContent, shown(t.el)], ['Collapse all', ['base', 'a', 'a-step', 'b', 'b-step']], 'every branch is open');
});

test('tree: a strong leaf reads as a branch does, and a toned badge is a pill', () => {
  const t = tree({ label: 'x', nodes: [{ id: 'a', label: 'a', strong: true, badges: [{ label: 'Read-only', tone: 'muted' }] }] });
  fixture().append(t.el);
  assert(!item(t.el, 'a').querySelector('.kit-tree-leaf'), 'not a leaf\'s face');
  eq(item(t.el, 'a').querySelector('.kit-pill').className, 'kit-pill muted');
});

test('tree: a wrapped node is never cut; on a phone its meta has its own line and its under the tree\'s width', async () => {
  const words = 'when Claude Code needs you to look at something it has done '.repeat(3);
  const deep = [{ id: '1', label: '1', open: true, children: [{ id: '2', label: '2', open: true, children: [
    { id: 'w', label: words, strong: true, wrap: true, meta: words, under: h('p', null, 'its detail') }] }] }];
  for (const w of [1280, 390]) {
    const doc = await windowOf(w);
    const t = tree({ label: 'x', nodes: deep });
    doc.body.append(t.el);
    const row = item(t.el, 'w').querySelector('.kit-tree-node');
    const at = c => row.querySelector(`:scope > .kit-tree-${c}`).getBoundingClientRect();
    for (const c of ['label', 'meta']) {
      const e = row.querySelector(`:scope > .kit-tree-${c}`);
      assert(e.scrollWidth <= e.clientWidth + 1 && at(c).right <= w, `${w}: the ${c} is whole`);
    }
    assert(Math.abs(at('tw').top - at('label').top) < 12, `${w}: the label is on the ▸'s line`);
    if (w === 390) {
      eq([Math.round(at('under').left), Math.round(at('meta').left)], [0, Math.round(at('label').left)], 'under from the tree\'s edge, meta under the label');
      assert(at('meta').top >= at('label').bottom, 'on its own line');
    }
    assert(doc.documentElement.scrollWidth <= w, `${w}: nothing past the edge`);
  }
  fixture().replaceChildren();
});

test('tree: reveal opens what is above a node, and says when there is none', () => {
  const heard = [];
  const t = tree({ label: 'Layers', nodes: nodes(), onToggle: (id, on) => heard.push([id, on]) });
  fixture().append(t.el);
  eq([t.reveal('hail'), t.reveal('nowhere'), heard, shown(t.el).includes('hail')], [true, false, [['pi-personal', true]], true]);
});

test('tree: a wrapped row of one line is as high as a plain one, its label at the same place', () => {
  const t = tree({ label: 'x', nodes: [{ id: 'a', label: 'release-notes', meta: 'pi', strong: true, badges: ['Git'] }, { id: 'b', label: 'release-notes', meta: 'pi', strong: true, wrap: true, badges: ['Git'] }] });
  fixture().append(t.el);
  const at = id => {
    const row = item(t.el, id).querySelector('.kit-tree-node'), r = row.getBoundingClientRect();
    return [r.height, ...['.kit-tree-label', '.kit-pill', '.kit-tree-meta'].map(s => { const b = row.querySelector(s).getBoundingClientRect(); return b.top + b.height / 2 - r.top; })];
  };
  const [plain, wrapped] = [at('a'), at('b')];
  assert(plain.every((v, i) => Math.abs(v - wrapped[i]) <= 1.5), `${plain} and ${wrapped}`);
});

test('tree: a wrapped row\'s kind is level with its name', () => {
  const t = tree({ label: 'x', nodes: [{ id: 'a', kind: 'layer', label: 'personal', wrap: true }] });
  fixture().append(t.el);
  const mid = s => { const b = t.el.querySelector(s).getBoundingClientRect(); return b.top + b.height / 2; };
  assert(Math.abs(mid('.kit-tree-kind') - mid('.kit-tree-label')) <= 1, `${mid('.kit-tree-kind')} and ${mid('.kit-tree-label')}`);
});

test('tree: on a phone what is under a row clears its edge', async () => {
  const doc = await windowOf(390);
  const left = (depth, state, cls) => {
    const input = h('input', { class: 'kit-input' });
    let node = { id: 'x', label: 'x', wrap: true, changed: state === 'changed', under: h('div', { class: cls }, input) };
    for (let i = 0; i < depth; i++) node = { id: `up${i}`, label: 'up', open: true, children: [node] };
    const t = tree({ label: 'x', nodes: [node], picked: state === 'picked' ? 'x' : null });
    doc.body.replaceChildren(t.el);
    return input.getBoundingClientRect().left - item(t.el, 'x').querySelector('.kit-tree-node').getBoundingClientRect().left;
  };
  for (const depth of [0, 2]) {
    for (const state of ['changed', 'picked']) {
      const form = left(depth, state, 'kit-stack');
      assert(form >= 12, `${state} at depth ${depth}: ${form}px from the edge`);
      eq(left(depth, state, 'kit-detail kit-stack'), 16, `${state} at depth ${depth}: a detail keeps its own padding`);
    }
  }
  fixture().replaceChildren();
});
