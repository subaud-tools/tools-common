// boxes: groups of boxes in a grid, as many to a line as fit (240px at the
// least), each box a ⠿ grip, the caller's title, summary and foot, and an
// optional ⋯ with Move earlier, Move later and the caller's items. Dragging a
// box by its grip within its group or into another group calls
// onMove(key, group, index); the caller saves and redraws. billet's workspace
// launcher draws its tools so. Touch drag is left out: the ⋯'s Move items
// cover a phone, as for sortedList's groups.
import { h } from './dom.js';
import { rowMenu } from './frontpage.js';

// The box being dragged by its grip: its key, its group and the grid it is
// in, so a drag from another grid (or a group drag) is never taken.
let dragging = null;

const markers = ['kit-drop-before', 'kit-drop-after'];

// boxGrid draws each group as a card (section.kit-card.kit-group.kit-box-group)
// with its label and count, then ul.kit-boxes of li.kit-tile. index is where
// the box goes in the group's boxes once it has moved: dropped on a box's
// left half before it, on its right half after it, and elsewhere on a group
// at its end. A drop that leaves the box where it was calls nothing.
export function boxGrid({ groups, onMove }) {
  const grid = {};
  const where = new Map();
  groups.forEach(g => g.boxes.forEach((b, i) => where.set(b.key, { group: g.key, index: i })));
  // move works out the index the box takes in group, given it lands at slot
  // (a place among the group's boxes as drawn, 0 to their count).
  const move = (key, group, slot) => {
    const from = where.get(key);
    const index = from.group === group && from.index < slot ? slot - 1 : slot;
    if (from.group === group && from.index === index) return;
    onMove(key, group, index);
  };
  const clear = root => root.querySelectorAll('.kit-drop-before, .kit-drop-after, .kit-drop-zone').forEach(n => n.classList.remove(...markers, 'kit-drop-zone'));
  const mine = () => dragging && dragging.grid === grid;

  const el = h('div', { class: 'kit-box-grid' }, groups.map(g => {
    const tiles = g.boxes.map((b, i) => {
      const grip = h('span', { class: 'kit-group-grip', draggable: 'true', title: 'Drag to move', 'aria-hidden': 'true' }, '⠿');
      const prev = g.boxes[i - 1];
      const next = g.boxes[i + 1];
      const menu = b.menu ? rowMenu({
        label: `More for ${b.title}`,
        items: [
          { label: 'Move earlier', action: 'earlier', disabled: !prev, detail: prev ? `Puts it before ${prev.title}` : 'It is the first', run: () => onMove(b.key, g.key, i - 1) },
          { label: 'Move later', action: 'later', disabled: !next, detail: next ? `Puts it after ${next.title}` : 'It is the last', run: () => onMove(b.key, g.key, i + 1) },
          ...(b.menu.length ? [{ separator: true }, ...b.menu] : []),
        ],
      }) : null;
      const tile = h('li', { class: 'kit-tile', 'data-key': b.key },
        h('div', { class: 'kit-tile-head' }, grip, h('div', { class: 'kit-title' }, b.title)),
        b.sub ? h('div', { class: 'kit-sub' }, b.sub) : null,
        h('div', { class: 'kit-tile-foot' }, b.foot || [], menu));
      grip.addEventListener('dragstart', e => {
        dragging = { key: b.key, grid };
        tile.classList.add('kit-dragging');
        if (e.dataTransfer) {
          e.dataTransfer.effectAllowed = 'move';
          e.dataTransfer.setData('text/plain', b.title);
        }
      });
      grip.addEventListener('dragend', () => {
        dragging = null;
        tile.classList.remove('kit-dragging');
        clear(el);
      });
      const after = e => {
        const r = tile.getBoundingClientRect();
        return e.clientX > r.left + r.width / 2;
      };
      tile.addEventListener('dragover', e => {
        if (!mine()) return;
        // over itself: no drop here, and not the group's end either
        e.stopPropagation();
        if (dragging.key === b.key) return;
        e.preventDefault();
        const a = after(e);
        tile.classList.toggle('kit-drop-before', !a);
        tile.classList.toggle('kit-drop-after', a);
      });
      tile.addEventListener('dragleave', () => tile.classList.remove(...markers));
      tile.addEventListener('drop', e => {
        if (!mine()) return;
        e.preventDefault();
        e.stopPropagation();
        const { key } = dragging;
        dragging = null;
        clear(el);
        if (key !== b.key) move(key, g.key, i + (after(e) ? 1 : 0));
      });
      return tile;
    });
    const list = h('ul', { class: 'kit-boxes' }, tiles);
    const sec = h('section', { class: 'kit-card kit-group kit-box-group', 'data-group': g.key },
      h('div', { class: 'kit-group-line' }, h('span', { class: 'kit-group-head' }, `${g.label} · ${g.boxes.length}`)),
      list);
    // Anywhere else on the group's card (an empty group too) is its end.
    sec.addEventListener('dragover', e => {
      if (!mine()) return;
      e.preventDefault();
      list.classList.add('kit-drop-zone');
    });
    sec.addEventListener('dragleave', e => {
      if (!sec.contains(e.relatedTarget)) list.classList.remove('kit-drop-zone');
    });
    sec.addEventListener('drop', e => {
      if (!mine()) return;
      e.preventDefault();
      const { key } = dragging;
      dragging = null;
      clear(el);
      move(key, g.key, g.boxes.length);
    });
    return sec;
  }));
  return el;
}
