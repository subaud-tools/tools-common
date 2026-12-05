import { test, eq, assert, fixture } from './harness.js';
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

test('tree: its keys register through createKeys with no clash, and leave with destroy', () => {
  const keys = createKeys();
  try {
    const picks = [];
    const t = tree({ label: 'Layers', nodes: nodes(), picked: 'dotfiles', keys, onPick: id => picks.push(id) });
    fixture().append(t.el);
    const mine = keys.bindings().filter(b => b.group === 'tree');
    eq(mine.map(b => b.keys), ['↑', '↓', 'ArrowRight', 'ArrowLeft', '↵']);
    eq(item(t.el, 'dotfiles').tabIndex, 0, 'the picked node takes the tab stop');
    document.activeElement?.blur();
    assert(press(document.body, 'ArrowDown').defaultPrevented, '↓ from the page is the tree\'s');
    assert(document.activeElement === item(t.el, 'pi-personal'), 'and moves from the picked node');
    press(document.body, 'Enter');
    eq(picks, ['pi-personal'], 'the press reached the tree once');
    t.destroy();
    eq(keys.bindings().filter(b => b.group === 'tree').length, 0);
    let err;
    try { tree({ label: 'Again', nodes: nodes(), keys }).destroy(); } catch (e) { err = e; }
    eq(err, undefined, 'a second tree registers after the first left');
    const out = tree({ label: 'Gone', nodes: nodes(), keys });
    assert(!press(document.body, 'ArrowDown').defaultPrevented, 'a tree not in the page takes no key');
    out.destroy();
  } finally { keys.destroy(); }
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
