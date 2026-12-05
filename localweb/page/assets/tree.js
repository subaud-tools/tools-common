// tree: an outline whose branches open in place, as kempt's Layers draws a
// machine's config (layer, package, step, entry). Each node is one line: ▸ or
// ▾ on a branch, its kind, its label, its badges and a muted meta line cut
// with an ellipsis; connector lines join each child to its parent. A press on
// ▸ opens a branch, a press on the line picks the node. The keys move
// through the nodes showing: ↑ ↓, → opens or steps in, ← closes or steps out,
// ↵ picks. The tree keeps what is open; the page keeps what is picked too, by
// onPick, and passes it back on set.
import { h } from './dom.js';

// The keys a tree answers, by the name createKeys reads (its named keys have
// no ← or →, so those go by the browser's own names), the event key, and the
// label in the ? overlay.
const KEYS = [
  { keys: '↑', key: 'ArrowUp', label: 'previous node', act: 'up' },
  { keys: '↓', key: 'ArrowDown', label: 'next node', act: 'down' },
  { keys: 'ArrowRight', key: 'ArrowRight', label: 'open, or step in', act: 'in' },
  { keys: 'ArrowLeft', key: 'ArrowLeft', label: 'close, or step out', act: 'out' },
  { keys: '↵', key: 'Enter', label: 'pick the node', act: 'pick' },
];

const INNER = 'a[href], button, input, select, textarea, [contenteditable="true"]';

// badge draws one of a node's badges: a string is a kit-pill, a node goes in
// as it is, and { label, mark } is a version badge marked pinned or rolling.
function badge(b) {
  if (b instanceof Node) return b;
  if (typeof b === 'string') return h('span', { class: 'kit-pill' }, b);
  return h('span', { class: 'kit-tree-ver', dataset: b.mark ? { mark: b.mark } : undefined, 'aria-label': b.mark ? `${b.mark} ${b.label}` : null }, b.label);
}

// tree draws o.nodes as ul.kit-tree (role tree, aria-label o.label). It
// returns { el, set(nodes), pick(id), toggle(id, open), destroy() }.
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
    const cls = `kit-tree-node${n.id === picked ? ' sel' : ''}${n.changed ? ' changed' : ''}`;
    return h('div', { class: cls },
      h('span', { class: 'kit-tree-tw', 'aria-hidden': 'true' }, branch(n) ? (isOpen(n) ? '▾' : '▸') : ''),
      n.kind ? h('span', { class: 'kit-tree-kind' }, n.kind) : null,
      h('span', { class: `kit-tree-label${branch(n) ? '' : ' kit-tree-leaf'}` }, n.label),
      (n.badges || []).map(badge),
      n.meta !== undefined && n.meta !== null && n.meta !== '' ? h('span', { class: 'kit-tree-meta' }, n.meta) : null,
      n.changed ? h('span', { class: 'kit-label-hidden' }, 'changed') : null);
  };

  const node = (n, parent) => {
    byId.set(n.id, { n, parent });
    const li = h('li', {
      class: 'kit-tree-item', role: 'treeitem', tabindex: '-1', dataset: { id: n.id },
      'aria-selected': String(n.id === picked),
      'aria-expanded': branch(n) ? String(isOpen(n)) : null,
    }, line(n));
    if (isOpen(n)) {
      const under = kids(n);
      let body;
      if (under) body = under.map(c => node(c, n.id));
      else if (failed.has(n.id)) body = h('li', { class: 'kit-tree-note', role: 'none' }, `Couldn't load: ${failed.get(n.id)}`);
      else body = h('li', { class: 'kit-tree-note', role: 'none' }, 'Loading…');
      li.append(h('ul', { class: 'kit-tree-group', role: 'group' }, body));
    }
    return li;
  };

  const items = () => [...el.querySelectorAll('[role="treeitem"]')];
  const itemOf = id => items().find(li => li.dataset.id === id) || null;

  const draw = () => {
    const had = el.contains(document.activeElement) || el.contains(el.ownerDocument.activeElement);
    byId = new Map();
    el.replaceChildren(...nodes.map(n => node(n, null)));
    if (!byId.has(cursor)) cursor = byId.has(picked) ? picked : nodes[0]?.id ?? null;
    const at = itemOf(cursor);
    if (at) at.tabIndex = 0;
    if (had && at) at.focus();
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

  // The tree's own keys, while a node has the focus; they go no further, so
  // the same keys registered with createKeys don't run twice.
  el.addEventListener('keydown', e => {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const li = e.target.closest?.('[role="treeitem"]');
    if (!li || li !== e.target) return;
    const k = KEYS.find(x => x.key === e.key);
    if (!k) return;
    cursor = li.dataset.id;
    if (act(k.act)) e.preventDefault();
  });

  // Registered all or none: a clash takes back the ones before it.
  const offs = [];
  try {
    for (const k of o.keys ? KEYS : []) offs.push(o.keys.register({ keys: k.keys, label: k.label, group: 'tree', run: () => act(k.act) }));
  } catch (err) {
    offs.forEach(off => off());
    throw err;
  }

  draw();
  return {
    el,
    set(next) {
      nodes = next;
      draw();
    },
    pick,
    toggle,
    destroy() {
      offs.forEach(off => off());
      offs.length = 0;
    },
  };
}
