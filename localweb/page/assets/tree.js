// tree: an outline whose branches open in place, as kempt's Layers draws a
// machine's config (layer, package, step, entry). Each node is one line: ▸ or
// ▾ on a branch, its kind, its label, its badges and a muted meta line cut
// with an ellipsis; connector lines join each child to its parent. A press on
// ▸ opens a branch, a press on the line picks the node. The keys move
// through the nodes showing: ↑ ↓, → opens or steps in, ← closes or steps out,
// ↵ picks. A node's control (a field, a picker) sits at its line's end and its
// under (a list) on a line of its own beneath; presses and keys inside either
// are the control's, never the tree's. The tree keeps what is open; the page
// keeps what is picked too, by onPick, and passes it back on set. A node with
// strong has a branch's bold label though it is a leaf; one with wrap is never
// cut: its label and meta wrap, and on a phone the meta takes its own line and
// an open under the tree's whole width. openAll opens or closes every branch at
// once, and expandAll is the kit's button for it: Collapse all while every
// branch is open or, with folds, while any branch it picks is.
import { h } from './dom.js';

// The keys a tree answers while one of its nodes has the focus, by the
// event's key. They are the tree's own, not the page's createKeys: a page
// with a list keeps its ↑ ↓ ↵, and a key on a control beside the tree stays
// with that control.
const KEYS = { ArrowUp: 'up', ArrowDown: 'down', ArrowRight: 'in', ArrowLeft: 'out', Enter: 'pick' };

const INNER = 'a[href], button, input, select, textarea, [contenteditable="true"], .kit-tree-control, .kit-tree-under';

// badge draws one of a node's badges: a string is a kit-pill, a node goes in
// as it is, { label, tone } is a kit-pill in that tone (muted, wait, ok), and
// { label, mark } is a version badge marked pinned or rolling.
function badge(b) {
  if (b instanceof Node) return b;
  if (typeof b === 'string') return h('span', { class: 'kit-pill' }, b);
  if (b.tone) return h('span', { class: `kit-pill ${b.tone}`, title: b.title || null }, b.label);
  return h('span', { class: 'kit-tree-ver', dataset: b.mark ? { mark: b.mark } : undefined, 'aria-label': b.mark ? `${b.mark} ${b.label}` : null, title: b.title || null }, b.label);
}

// tree draws o.nodes as ul.kit-tree (role tree, aria-label o.label). It
// returns { el, set(nodes), pick(id), toggle(id, open), openAll(open), reveal(id), expandAll }.
export function tree(o) {
  let nodes = o.nodes;
  let picked = o.picked ?? null;
  let cursor = null;
  // The open state the reader set, by id; a node not in it is open when it says so.
  const opened = new Map();
  // A load's answer by id, a load running, and a load's failure.
  const loaded = new Map();
  const loading = new Set();
  const failed = new Map();
  let byId = new Map();
  const el = h('ul', { class: 'kit-tree', role: 'tree', 'aria-label': o.label });

  const kids = n => n.children?.length ? n.children : loaded.get(n.id) || null;
  const branch = n => !!(n.children?.length || n.load);
  const isOpen = n => branch(n) && (opened.has(n.id) ? opened.get(n.id) : !!n.open);

  const line = n => {
    const cls = `kit-tree-node${n.id === picked ? ' sel' : ''}${n.changed ? ' changed' : ''}${n.wrap ? ' kit-tree-wrap' : ''}`;
    return h('div', { class: cls },
      h('span', { class: 'kit-tree-tw', 'aria-hidden': 'true' }, branch(n) ? (isOpen(n) ? '▾' : '▸') : ''),
      n.kind ? h('span', { class: 'kit-tree-kind' }, n.kind) : null,
      h('span', { class: `kit-tree-label${branch(n) || n.strong ? '' : ' kit-tree-leaf'}` }, n.label),
      (n.badges || []).map(badge),
      n.meta !== undefined && n.meta !== null && n.meta !== '' ? h('span', { class: 'kit-tree-meta' }, n.meta) : null,
      n.changed ? h('span', { class: 'kit-label-hidden' }, 'changed') : null,
      n.control ? h('span', { class: 'kit-tree-control' }, n.control) : null,
      n.under ? h('span', { class: 'kit-tree-under' }, n.under) : null);
  };

  const node = (n, parent, depth) => {
    byId.set(n.id, { n, parent });
    const li = h('li', {
      class: 'kit-tree-item', role: 'treeitem', tabindex: '-1', dataset: { id: n.id },
      'aria-selected': String(n.id === picked),
      'aria-expanded': branch(n) ? String(isOpen(n)) : null,
    }, line(n));
    if (n.wrap && n.under) li.style.setProperty('--tree-depth', String(depth));
    if (isOpen(n)) {
      // A lazy branch drawn open loads now; one that failed waits for a close and an open.
      if (!failed.has(n.id)) load(n);
      const under = kids(n);
      let body;
      if (under) body = under.map(c => node(c, n.id, depth + 1));
      else if (failed.has(n.id)) body = h('li', { class: 'kit-tree-note', role: 'none' }, `Failed to load: ${failed.get(n.id)}`);
      else body = h('li', { class: 'kit-tree-note', role: 'none' }, 'Loading…');
      li.append(h('ul', { class: 'kit-tree-group', role: 'group' }, body));
    }
    return li;
  };

  // Every branch whose children are here, open or closed, from the top down; one
  // whose children are still to be loaded is left alone.
  const branches = (list = nodes, out = []) => {
    for (const n of list) {
      const under = kids(n);
      if (!under?.length) continue;
      out.push(n);
      branches(under, out);
    }
    return out;
  };

  // Whether the button collapses: with folds, while any branch it picks is open;
  // else only while every branch is. Its words and its press both ask here.
  const collapses = () => {
    const all = branches();
    return o.folds ? all.some(n => o.folds(n) && isOpen(n)) : all.length > 0 && all.every(isOpen);
  };

  // The kit's Expand all button, made when it is first asked for.
  let expand = null;
  const drawExpand = () => {
    if (!expand) return;
    expand.hidden = !branches().length;
    expand.textContent = collapses() ? 'Collapse all' : 'Expand all';
  };

  const items = () => [...el.querySelectorAll('[role="treeitem"]')];
  const itemOf = id => items().find(li => li.dataset.id === id) || null;

  const draw = () => {
    const active = el.ownerDocument.activeElement;
    const had = el.contains(active);
    // Focus inside a node's control or under (someone typing) stays there when
    // that control is drawn again: the redraw moves it, which blurs it.
    const held = had && active.closest('.kit-tree-control, .kit-tree-under') ? active : null;
    const caret = held && typeof held.selectionStart === 'number' ? [held.selectionStart, held.selectionEnd] : null;
    byId = new Map();
    el.replaceChildren(...nodes.map(n => node(n, null, 0)));
    if (!byId.has(cursor)) cursor = byId.has(picked) ? picked : nodes[0]?.id ?? null;
    const at = itemOf(cursor);
    if (at) at.tabIndex = 0;
    if (held && el.contains(held)) {
      held.focus();
      if (caret) held.setSelectionRange(...caret);
    } else if (had && at) at.focus();
    drawExpand();
  };

  // focus moves the cursor (the tab stop) to id and gives it the focus.
  const focus = id => {
    const was = itemOf(cursor);
    if (was) was.tabIndex = -1;
    cursor = id;
    const li = itemOf(id);
    if (!li) return;
    li.tabIndex = 0;
    li.focus();
  };

  const load = n => {
    if (!n.load || n.children?.length || loaded.has(n.id) || loading.has(n.id)) return;
    loading.add(n.id);
    failed.delete(n.id);
    let answer;
    try {
      answer = Promise.resolve(n.load());
    } catch (err) {
      answer = Promise.reject(err);
    }
    answer.then(got => {
      loaded.set(n.id, got || []);
    }, err => {
      failed.set(n.id, err?.message || String(err));
    }).finally(() => {
      loading.delete(n.id);
      draw();
    });
  };

  const toggle = (id, on) => {
    const it = byId.get(id);
    if (!it || !branch(it.n)) return;
    const next = on === undefined ? !isOpen(it.n) : !!on;
    if (next === isOpen(it.n)) return;
    opened.set(id, next);
    if (next) load(it.n);
    draw();
    o.onToggle?.(id, next);
  };

  // openAll draws once, then onToggle hears each branch that changed, parents
  // first when opening and children first when closing.
  const openAll = on => {
    const changed = branches().filter(n => isOpen(n) !== on);
    if (!changed.length) return;
    if (!on) changed.reverse();
    for (const n of changed) opened.set(n.id, on);
    draw();
    for (const n of changed) o.onToggle?.(n.id, on);
  };

  const pick = id => {
    picked = id;
    draw();
  };

  const choose = id => {
    const it = byId.get(id);
    if (!it) return;
    pick(id);
    focus(id);
    o.onPick?.(id, it.n);
  };

  // reveal opens every branch above id, so its line shows, and says whether id
  // is in the tree; it moves no focus and picks nothing.
  const reveal = id => {
    const path = [];
    const find = (list, trail) => list.some(n => (n.id === id ? (path.push(...trail), true) : find(kids(n) || [], [...trail, n])));
    if (!find(nodes, [])) return false;
    const closed = path.filter(n => !isOpen(n));
    for (const n of closed) opened.set(n.id, true);
    if (closed.length) draw();
    for (const n of closed) o.onToggle?.(n.id, true);
    return true;
  };

  // act does one key's move from the cursor; false when there was nothing to do it on.
  const act = name => {
    if (!el.isConnected || !byId.has(cursor)) return false;
    const list = items().map(li => li.dataset.id);
    const i = list.indexOf(cursor);
    const { n, parent } = byId.get(cursor);
    if (name === 'up') focus(list[Math.max(0, i - 1)]);
    else if (name === 'down') focus(list[Math.min(list.length - 1, i + 1)]);
    else if (name === 'in') {
      if (!branch(n)) focus(cursor);
      else if (!isOpen(n)) toggle(cursor, true);
      else focus(kids(n)?.[0]?.id ?? cursor);
    } else if (name === 'out') {
      if (isOpen(n)) toggle(cursor, false);
      else focus(parent ?? cursor);
    } else if (name === 'pick') choose(cursor);
    return true;
  };

  el.addEventListener('click', e => {
    const li = e.target.closest('[role="treeitem"]');
    if (!li || !el.contains(li)) return;
    const id = li.dataset.id;
    if (e.target.closest('.kit-tree-tw')) {
      cursor = id;
      toggle(id);
      focus(id);
      return;
    }
    if (!e.target.closest('.kit-tree-node') || e.target.closest(INNER)) return;
    choose(id);
  });

  // The tree's keys, while a node has the focus; they go no further, so the
  // page's createKeys never hears them.
  el.addEventListener('keydown', e => {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const li = e.target.closest?.('[role="treeitem"]');
    if (!li || li !== e.target) return;
    const name = KEYS[e.key];
    if (!name) return;
    cursor = li.dataset.id;
    if (act(name)) e.preventDefault();
  });

  draw();
  return {
    el,
    set(next) {
      nodes = next;
      draw();
    },
    pick,
    toggle,
    openAll,
    reveal,
    get expandAll() {
      if (!expand) {
        expand = h('button', { class: 'kit-btn', type: 'button', 'data-action': 'expand-all', onclick: () => openAll(!collapses()) });
        drawExpand();
      }
      return expand;
    },
  };
}
