// frontpage.js: a front page's list, moved from diazo's. The parts take plain
// values: a tool works out its own rows, counts and groups, keeps what is
// chosen and redraws on a press.
import { button, h, popOut, placePop, pickField } from './dom.js';
import { remembered } from './remembered.js';
import { confirm } from './sheet.js';

// filterRow is a section of the left column: All with the total, then one row
// per item. Several can be chosen; All is on when none is. onToggle hears the
// value pressed, '' for All. An item's subs are rows of their own, indented
// right after it, drawn only while it or one of them is chosen; All counts the
// top items alone. An item with no count draws no number, and All draws one
// only when an item has one.
export function filterRow({ label, items, chosen, onToggle }) {
  const row = ({ value, label: text, count }, sub) => {
    const on = value ? chosen.includes(value) : !chosen.length;
    return h('li', { class: `kit-index-row${sub ? ' kit-sub' : ''}${on ? ' on' : ''}` },
      h('button', {
        class: 'kit-index-main kit-filter',
        type: 'button',
        'data-value': value,
        'aria-pressed': String(on),
        onclick: () => onToggle(value),
      },
      h('span', { class: 'kit-index-title' }, text),
      count === undefined || count === null ? null : h('span', { class: 'kit-meta' }, String(count))));
  };
  const counted = items.filter(it => it.count !== undefined && it.count !== null);
  const total = counted.length ? counted.reduce((n, it) => n + it.count, 0) : undefined;
  return h('section', { class: 'kit-index-section kit-filter-row' },
    h('div', { class: 'kit-label' }, label),
    h('ul', { class: 'kit-index-rows' }, row({ value: '', label: 'All', count: total }), items.flatMap(it => {
      const subs = it.subs || [];
      const open = chosen.includes(it.value) || subs.some(s => chosen.includes(s.value));
      return [row(it), ...(open ? subs.map(s => row(s, true)) : [])];
    })));
}

// statusPills draws the pills in the stage track's joined bar, each count
// after a dot (Open · 8). A pill with no count is hidden unless chosen, or always
// is set: a filter that has nothing to count (Turned on), drawn with no number
// when count is left out. A chosen one is tinted with the signal's edge, never
// filled: a fill is a page's one main button, or the stage you are at. The value '' is the tool's All, on when none is chosen.
export function statusPills({ pills, chosen, onToggle, label = 'Filter by status' }) {
  const on = value => (value ? chosen.includes(value) : !chosen.length);
  return h('nav', { class: 'kit-stages', 'aria-label': label, 'data-filters': '' },
    h('span', { class: 'kit-stages-bar' },
      pills.filter(p => on(p.value) || p.count || p.always).map(p =>
        h('button', {
          class: `kit-stage${on(p.value) ? ' now' : ''}`,
          type: 'button',
          'data-value': p.value,
          'aria-pressed': String(on(p.value)),
          onclick: () => onToggle(p.value),
        }, p.label, p.count == null || p.count === '' ? null : h('span', { class: 'kit-pill-n' }, ` · ${p.count}`)))));
}

// Append a filter to the joined statusPills row. Keep the fill in step
// with the words on both a menu pick and a quiet set by the page. The menu
// lists only real choices: a choice with value '' (a tool's All kinds) is
// dropped. The button reads the label while nothing is chosen and the choice
// alone once one is; its name and title then say both ("Kind: Settings"). A
// set filter shows a × on its right, before the chevron, that clears it
// (onPick hears ''). The button is as wide as the longest of the label and
// the choices, up to 12 characters (a longer reading ends in an ellipsis), so
// a pick moves nothing.
export function statusPick(row, { label, choices, value, onPick, search }) {
  const real = choices.filter(c => c.value !== '');
  const fill = v => {
    const c = v ? real.find(r => r.value === v) : undefined;
    const says = c ? `${label}: ${c.label}` : label;
    field.button.title = says;
    field.button.setAttribute('aria-label', says);
    field.el.classList.toggle('now', Boolean(v));
    x.hidden = !v;
  };
  const field = pickField({
    label, choices: real, value: value ?? '', labelHidden: true, size: 'compact',
    search,
    reads: c => c?.value ? c.label : label,
    onPick(v) { fill(v); onPick?.(v); },
  });
  const x = h('button', {
    class: 'kit-pick-x', type: 'button', title: 'Clear', 'aria-label': `Clear ${label}`,
    onclick: () => { field.set(''); field.button.focus(); onPick?.(''); },
  }, '×');
  const longest = Math.min(12, Math.max(label.length, ...real.filter(c => c.label !== undefined).map(c => c.label.length)));
  // Its aria-label names it whole; pickField's own naming would read the
  // label and then the button's words, "Kind Kind" when nothing is chosen.
  field.button.removeAttribute('aria-labelledby');
  field.button.classList.add('kit-pick-fixed');
  field.button.style.setProperty('--kit-pick-ch', String(longest));
  fill(field.value);
  const set = field.set;
  field.set = v => { set(v); fill(v); };
  // Contain the absolutely positioned hidden label and the × in the scroller.
  row.append(h('div', { style: 'position: relative' }, field.el, x));
  return field;
}

// The press being handled: a switch drawn during it, with the order pressed
// chosen, is the redraw, and its chosen chip takes the focus back.
let picking = null;

// sortSwitch is the line over a list that orders it: the muted label (sort),
// then one chip per order, the chosen one on. onPick hears the order pressed;
// the caller keeps it (with remembered) and redraws. When the press had the
// focus in the switch, the redrawn switch's chosen chip gets it back.
export function sortSwitch({ orders, chosen, onPick, label = 'sort' }) {
  const el = h('div', { class: 'kit-sort' },
    h('span', { class: 'kit-sort-label' }, label),
    orders.map(o => h('button', {
      class: `kit-chip${o.value === chosen ? ' on' : ''}`,
      type: 'button',
      'data-value': o.value,
      'aria-pressed': String(o.value === chosen),
      onclick: () => pick(o.value),
    }, o.label)));
  if (picking && !picking.made && picking.value === chosen) picking.made = el.querySelector('.kit-chip.on');
  function pick(value) {
    const had = el.contains(document.activeElement);
    const p = picking = { value, made: null };
    try {
      onPick(value);
    } finally {
      picking = null;
    }
    if (had && p.made?.isConnected) p.made.focus();
  }
  return el;
}

// sortedList is one list in the order chosen on its sort switch: the switch,
// then one card of row(item) for each item, or the empty line with none. Each
// order compares two items. The choice is remembered under <name>.sort, the
// first order when none is or the one remembered is gone. A press re-sorts in
// place; set(items) redraws with new items in the same order. title, when
// given, heads the card with title(n) for the n rows shown.
//
// With groups, the switch is followed by one folding card per group that has
// rows, each with its rows in the chosen order: see sortedGroups below.
// set(items, groups) redraws with new items and, when given, another grouping.
//
// band, a band's handle, puts the switch in the band's sort place instead of
// over the cards: a div.kit-band-sort holding the switch, and a compact
// picker (pickField) that takes its place on a phone.
//
// pick, { selection, id(item) }, starts each row with the kit's tick box
// (span.kit-box, role checkbox), bound to selection (createSelection's store)
// by id(item); each group's head, or with no groups the card's head, gets a
// box that ticks or unticks every row under it (mixed while only some are).
// Shift-click on a row's box ticks the range from the store's anchor over
// the rows showing; an id no item drawn has any more leaves the selection.
// pick.actions, [{ label, action, run(ids), danger?, asks?, fill?, confirm?(ids), applies?(item) }],
// are the actions for the ticked rows: with a band, each is a fold entry at
// the end of its title line (band.setPicked; its item in the ⋯ on a phone),
// reading <label> (n) over the ticked rows showing (a folded group's are
// not), with … on a danger one or one that asks (asks: true, the page's own
// question), and disabled at 0. A press runs run(ids)
// with those ids; a danger one asks first in the kit's confirm sheet,
// titled <label> <n> <noun>? and its button <label> (a trailing " picked" dropped from the label;
// pick.noun, 'item' when left out, or [one, many]), its body confirm(ids)
// when given, and runs on the named ids still ticked and showing. An action
// with applies counts, enables and runs on only the ticked rows showing whose
// item it is true for. An action's detail is a muted line under its item in
// a menu (the band's ⋯ on a phone, or the actions' menu).
//
// pick.actionsMenu puts the actions in one band control instead of a button
// each, for actions too rare to keep a button: a filled button reading
// <n> picked ▾ (n the ticked rows showing) whose menu lists each action as
// <label> (count) with its detail, with no …, disabled at 0 and a danger one
// in red; a press runs it as its button would. It is one fold entry at the
// end of the band's title line, and on a phone each action is its own item
// in the band's ⋯.
//
// pick.onDemand draws no box and puts no action in the band until the page
// calls picking(true) on the list; picking(false) takes them away again and
// clears the selection. The boxes move nothing: each row's, the header's
// and each head's sit in a 22px gutter the rows, the header and the heads
// keep at all times (the 14px box and 8px before the text; a group's left of
// its grip), so no row's content and no heading moves when they come or go.
// picking does nothing to a list whose pick is not on demand.
//
// A row's box sits over the row, so it takes the click even when the row's
// content is a link stretched over the whole row (its ::after), and the
// click goes no further than the box.
//
// note, a string, is a muted line (p.kit-meta) right under the card's title.
// A list given one order draws no sort switch (over its cards or in the band).
//
// groupings, [{ value, label, groups }] (groups null for none), puts a group
// switch before the sort switch (in the band's sort place, with its own
// compact picker for a phone); a press regroups in place as set(items,
// groups) does, the sort reads "sort in groups" while the grouping chosen has
// groups, and the choice is remembered under <name>.group, the first
// grouping when none is or the one remembered is gone. With groupings, groups
// (in the call and in set) is left alone: the page passes groups only inside
// a grouping.
//
// columns, [{ key, label, width?, sort? }], lays every row's cells on shared
// columns: row(item)'s children are its cells, one per column in order (the
// pick box is none). The whole list is one grid that every group, header and
// row takes as a subgrid, so the columns line up across groups. A header row
// (li.kit-cols-head) opens each group's rows, or the card's; a column with
// sort (an order's value) heads with a button that chooses that order, as the
// switch does. Each group's rows are a table to a screen reader (row,
// columnheader, cell). Each cell gets data-col, and data-label but on the
// first column and an unlabelled one: on a phone the header hides and each
// row folds to one line per cell, its label before it.
export function sortedList({ name, orders, items, row, empty, label, title, note, groups, band, pick, groupings, columns }) {
  const key = `${name}.sort`;
  const known = v => orders.some(o => o.value === v);
  let chosen = known(remembered.get(key)) ? remembered.get(key) : orders[0].value;
  let now = items;
  let by = groups;
  const el = h('div', { class: 'kit-sorted' });
  const choose = v => { chosen = v; remembered.set(key, v); draw(); };
  const gkey = `${name}.group`;
  const gknown = v => groupings.some(g => g.value === v);
  let gchosen = null;
  const chooseGroup = v => { gchosen = v; remembered.set(gkey, v); by = groupings.find(g => g.value === v).groups; draw(); };
  if (groupings) {
    gchosen = gknown(remembered.get(gkey)) ? remembered.get(gkey) : groupings[0].value;
    by = groupings.find(g => g.value === gchosen).groups;
  }
  const sortLabel = () => (groupings && by ? 'sort in groups' : label || 'sort');
  const sortable = orders.length > 1;
  const picker = band && sortable ? pickField({ label: sortLabel(), labelHidden: true, size: 'compact', choices: orders.map(o => ({ value: o.value, label: o.label })), value: chosen, onPick: choose }) : null;
  const place = band && sortable ? h('div', { class: 'kit-band-sort' }) : null;
  const gpicker = band && sortable && groupings ? pickField({ label: 'group', labelHidden: true, size: 'compact', choices: groupings.map(g => ({ value: g.value, label: g.label })), value: gchosen, onPick: chooseGroup }) : null;
  const gplace = gpicker ? h('div', { class: 'kit-band-sort kit-band-group' }) : null;
  if (band && sortable) band.setSort(gplace ? h('div', { class: 'kit-band-sorts' }, gplace, place) : place);
  // on: the boxes and actions are drawn (always, but with pick.onDemand
  // only after picking(true))
  let on = !!pick && !pick.onDemand;
  if (pick?.onDemand) el.classList.add('kit-pick-ondemand');
  const ticks = pick ? tickBoxes(pick, el, () => { if (on) acts?.refresh(); }) : null;
  const cols = columns?.length ? columnLayout(columns, orders, () => chosen, v => choose(v), () => on, () => el) : null;
  if (cols) cols.grid(el);
  const acts = pick?.actions?.length && band ? pickActions(pick, band, () => ticks.picked(), i => ticks.item(i)) : null;
  // In the band only the chips are redrawn: the picker stays, and keeps the focus.
  const into = (at, chips, pickerEl) => {
    if (at.firstChild) at.firstChild.replaceWith(chips);
    else at.append(chips, pickerEl);
  };
  const draw = () => {
    const { compare } = orders.find(o => o.value === chosen);
    // the group switch is made first: a press on it takes the focus back to it
    let gsw = groupings ? sortSwitch({ orders: groupings, chosen: gchosen, label: 'group', onPick: chooseGroup }) : null;
    const made = sortable ? sortSwitch({ orders, chosen, label: sortLabel(), onPick: choose }) : null;
    let sw = made;
    if (band && sortable) {
      picker.set(chosen);
      picker.el.querySelector('.kit-field-label').textContent = sortLabel();
      into(place, made, picker.el);
      sw = null;
      if (gpicker) {
        gpicker.set(gchosen);
        into(gplace, gsw, gpicker.el);
        gsw = null;
      }
    }
    const switches = [gsw, sw].filter(Boolean);
    const t = on ? ticks : null;
    const tickRow = t ? t.row(row) : row;
    const drawRow = cols ? item => cols.cells(tickRow(item)) : tickRow;
    ticks?.begin();
    el.classList.toggle('kit-picking', on);
    if (by && now.length) {
      el.replaceChildren(...switches, ...sortedGroups({ name, groups: by, items: now, compare, row: drawRow, redraw: draw, head: t?.head, onFold: () => { if (on) acts?.refresh(); }, cols }));
      t?.end(now);
      return;
    }
    const sortedItems = [...now].sort(compare);
    const rows = sortedItems.map(drawRow);
    const heading = title && !by ? h('div', { class: 'kit-label kit-group-head' }, title(rows.length)) : null;
    const headBox = t && rows.length ? t.head(sortedItems) : null;
    el.replaceChildren(...switches,
      h('section', { class: 'kit-card' },
        headBox ? h('div', { class: 'kit-group-line' }, headBox, heading) : heading,
        note && !by ? h('p', { class: 'kit-meta' }, note) : null,
        rows.length ? rowList(rows, cols) : h('p', { class: 'kit-empty' }, empty)));
    t?.end(now);
  };
  draw();
  return {
    el,
    set(next, nextGroups) {
      now = next;
      if (nextGroups && !groupings) by = nextGroups;
      draw();
    },
    picking(next) {
      if (!pick?.onDemand || !!next === on) return;
      on = !!next;
      if (!on) {
        acts?.hide();
        pick.selection.clear();
      }
      draw();
    },
  };
}

// rowList is a card's rows: ul.kit-group-rows, and with columns the header
// first in it, named label for a screen reader.
function rowList(rows, cols, label) {
  return cols ? cols.list(rows, label) : h('ul', { class: 'kit-group-rows' }, rows);
}

// columnLayout is sortedList's columns: the list's grid (--cols on
// div.kit-sorted, each width a number of px or any CSS width, minmax(0, 1fr)
// when left out) that every group, header and row shares as a subgrid, so a
// width that follows the content (auto) is shared across groups too; the
// header; and the cells of a row. A header press that had the focus leaves
// it on the same header, redrawn.
function columnLayout(columns, orders, chosen, choose, picking, root) {
  const tracks = columns.map(c => (c.width === undefined || c.width === null ? 'minmax(0, 1fr)' : typeof c.width === 'number' ? `${c.width}px` : c.width)).join(' ');
  const sortable = c => c.sort !== undefined && orders.some(o => o.value === c.sort);
  const head = () => h('li', { class: `kit-cols-head${picking() ? ' kit-cols-pick' : ''}`, role: 'row' },
    picking() ? h('span', { class: 'kit-cols-box', role: 'columnheader', 'aria-label': 'Picked' }) : null,
    columns.map(c => {
      const cell = h('span', { class: 'kit-col-head', role: 'columnheader', 'data-col': c.key });
      if (!sortable(c)) {
        cell.textContent = c.label || '';
        return cell;
      }
      const on = chosen() === c.sort;
      cell.append(h('button', {
        class: `kit-col-sort${on ? ' on' : ''}`, type: 'button', 'aria-pressed': String(on),
        title: `Sort by ${c.label}`,
        onclick: e => {
          const b = e.currentTarget;
          const had = b.ownerDocument.activeElement === b;
          const g = b.closest('[data-group]')?.dataset.group;
          if (chosen() !== c.sort) choose(c.sort);
          if (!had || b.isConnected) return;
          const scope = g === undefined ? root() : root().querySelector(`[data-group="${CSS.escape(g)}"]`);
          scope?.querySelector(`.kit-cols-head [data-col="${CSS.escape(c.key)}"] > button`)?.focus();
        },
      }, c.label));
      return cell;
    }));
  return {
    grid(el) {
      el.classList.add('kit-cols-list');
      el.style.setProperty('--cols', tracks);
    },
    list(rows, label) {
      // columns with no label at all have no header to draw
      return h('ul', { class: 'kit-group-rows kit-cols', role: 'table', 'aria-label': label || null }, columns.some(c => c.label) ? head() : null, rows);
    },
    // A pick row's box goes in a cell of its own (span.kit-cols-box), out of
    // the columns, so the row holds only cells.
    cells(li) {
      li.classList.add('kit-cols-row');
      li.setAttribute('role', 'row');
      const box = li.querySelector(':scope > .kit-box');
      if (box) {
        const cell = h('span', { class: 'kit-cols-box', role: 'cell' });
        box.replaceWith(cell);
        cell.append(box);
      }
      [...li.children].filter(c => !c.classList.contains('kit-cols-box')).forEach((cell, i) => {
        const c = columns[i];
        if (!c) return;
        cell.setAttribute('role', 'cell');
        cell.dataset.col = c.key;
        if (i > 0 && c.label) cell.dataset.label = c.label;
      });
      return li;
    },
  };
}

// tickBoxes is sortedList's pick: the boxes of one list's draw, kept in step
// with the store. row wraps the page's row to start it with its box; head
// makes a head's box for the items under it; begin and end bracket a draw,
// end dropping the ids no item drawn has. The store's changes repaint the
// boxes until the list, once in a page, has left it.
function tickBoxes({ selection, id }, el, onPaint) {
  let rows = new Map();
  let items = new Map();
  let heads = [];
  const state = ids => {
    const n = ids.filter(i => selection.has(i)).length;
    return n === 0 ? 'false' : n === ids.length ? 'true' : 'mixed';
  };
  const paint = () => {
    for (const [i, li] of rows) {
      const on = selection.has(i);
      li.classList.toggle('sel', on);
      li.querySelector(':scope > .kit-box, :scope > .kit-cols-box > .kit-box')?.setAttribute('aria-checked', String(on));
    }
    for (const { box, ids } of heads) box.setAttribute('aria-checked', state(ids));
    onPaint?.();
  };
  // The ids of the rows showing, in the order drawn: a folded group's rows
  // are hidden, so a range goes past them.
  const showing = () => [...rows].filter(([, li]) => !li.closest('.kit-folded')).map(([i]) => i);
  let seen = false;
  const off = selection.onChange(() => {
    if (el.isConnected) seen = true;
    else if (seen) {
      off();
      return;
    }
    paint();
  });
  const box = onclick => h('span', { class: 'kit-box', role: 'checkbox', 'aria-checked': 'false', onclick: e => { e.stopPropagation(); onclick(e); } });
  return {
    begin() { rows = new Map(); items = new Map(); heads = []; },
    picked: () => showing().filter(i => selection.has(i)),
    item: i => items.get(i),
    row: draw => item => {
      const i = String(id(item));
      const li = draw(item);
      li.querySelector(':scope > .kit-box')?.remove();
      li.classList.add('kit-pickrow');
      li.prepend(box(e => {
        const from = selection.anchor();
        if (e.shiftKey && from !== null) selection.range(from, i, showing());
        else selection.toggle(i);
      }));
      rows.set(i, li);
      items.set(i, item);
      return li;
    },
    head(items) {
      const ids = items.map(it => String(id(it)));
      const b = box(() => (ids.every(i => selection.has(i)) ? selection.deselect(ids) : selection.all(ids)));
      heads.push({ box: b, ids });
      return b;
    },
    end(items) {
      const drawn = new Set(items.map(it => String(id(it))));
      const gone = selection.ids().filter(i => !drawn.has(i));
      if (gone.length) selection.deselect(gone);
      paint();
    },
  };
}

// pickActions puts pick.actions in the band: refresh relabels them from
// picked() (the ids ticked and showing), setting the band again only when a
// label or its state changed; hide takes them out of the band. With
// actionsMenu they are one <n> picked ▾ and its menu.
function pickActions({ actions, noun = 'item', actionsMenu = false }, band, picked, itemOf) {
  const [one, many] = Array.isArray(noun) ? noun : [noun, `${noun}s`];
  // the ticked ids showing that an action applies to (all of them without applies)
  const mine = a => picked().filter(i => !a.applies || a.applies(itemOf(i)));
  const press = a => {
    const ids = mine(a);
    if (!ids.length) return undefined;
    if (!a.danger) return a.run(ids);
    const verb = a.label.replace(/ picked$/, '');
    const what = `${ids.length} ${ids.length === 1 ? one : many}`;
    confirm({
      title: `${verb} ${what}?`,
      body: a.confirm ? a.confirm(ids) : undefined,
      action: { label: verb, tone: 'danger' },
      // the list may have changed while the sheet was open: only the ids it
      // named that are still ticked and showing
      run: () => {
        const now = new Set(mine(a));
        const go = ids.filter(i => now.has(i));
        return go.length ? a.run(go) : undefined;
      },
    });
    return undefined;
  };
  // the item an action is in a menu: the band's ⋯ on a phone, or the
  // actions' own menu (actionsMenu), where its label has no …
  const item = (a, n, label) => ({ label, action: a.action, danger: a.danger, detail: a.detail, disabled: n === 0, run: () => press(a) });
  let last = null;
  if (actionsMenu) {
    // one filled <n> picked ▾ whose menu lists each action with its count;
    // the button and its menu are kept, their words and items changed in place
    const menu = menuButton({ label: '0 picked', items: [], buttonClass: 'kit-btn fill', glyph: '0 picked ▾' });
    const btn = menu.querySelector(':scope > button');
    const pop = menu.querySelector(':scope > .kit-row-pop');
    const refresh = () => {
      const n = picked().length;
      const ns = actions.map(a => mine(a).length);
      const key = `${n} ${ns.join(' ')}`;
      if (key === last) return;
      last = key;
      btn.textContent = `${n} picked ▾`;
      btn.setAttribute('aria-label', `${n} picked`);
      const items = actions.map((a, i) => item(a, ns[i], `${a.label} (${ns[i]})`));
      pop.replaceChildren(...items.map(menuItem));
      // on a phone each action is its own item in the band's ⋯
      band.setPicked(items.map((it, i) => ({ node: i === 0 ? menu : null, at: 'end', item: it })));
    };
    const hide = () => {
      last = null;
      band.setPicked([]);
    };
    return { refresh, hide };
  }
  const nodes = actions.map(a => h('button', {
    class: `kit-btn${a.danger ? ' danger' : a.fill ? ' fill' : ''}`,
    type: 'button',
    'data-action': a.action,
    onclick: () => press(a),
  }));
  const refresh = () => {
    const ns = actions.map(a => mine(a).length);
    const text = (a, i) => `${a.label} (${ns[i]})${a.danger || a.asks ? '…' : ''}`;
    const key = ns.join(' ');
    if (key === last) return;
    last = key;
    actions.forEach((a, i) => {
      nodes[i].textContent = text(a, i);
      nodes[i].disabled = ns[i] === 0;
    });
    band.setPicked(actions.map((a, i) => ({
      node: nodes[i],
      at: 'end',
      item: item(a, ns[i], text(a, i)),
    })));
  };
  const hide = () => {
    last = null;
    band.setPicked([]);
  };
  return { refresh, hide };
}

// The groups' order as drawn: the one kept under <name>.order.<groups.name>
// with the keys that no longer exist left out (only here: what is kept keeps them) (a key exists while groups.order names it
// or an item has it), then each missing key of groups.order right after the
// one before it there, then the rest A to Z by label.
function arrange(kept, order, labels) {
  const exists = k => order.includes(k) || labels.has(k);
  const out = (kept || []).filter((k, i, a) => typeof k === 'string' && exists(k) && a.indexOf(k) === i);
  order.forEach((k, i) => {
    if (out.includes(k)) return;
    const before = order.slice(0, i).reverse().find(p => out.includes(p));
    out.splice(before === undefined ? 0 : out.indexOf(before) + 1, 0, k);
  });
  const rest = [...labels.keys()].filter(k => !out.includes(k)).sort((a, b) => labels.get(a).localeCompare(labels.get(b)));
  return [...out, ...rest];
}

// The order to keep after a move: next (the groups known now, in their new
// order) with each kept key it lacks (a group a filter hides, or one no item
// has now) put back by its kept place: right after the kept key before it
// that is in, else right before the kept key after it, else at the end.
// Keys are dropped only when drawing, never from what is kept.
function keepHidden(next, kept) {
  const out = [...next];
  const saved = (kept || []).filter((k, i, a) => typeof k === 'string' && a.indexOf(k) === i);
  saved.forEach((k, i) => {
    if (out.includes(k)) return;
    const before = saved.slice(0, i).reverse().find(p => out.includes(p));
    if (before !== undefined) {
      out.splice(out.indexOf(before) + 1, 0, k);
      return;
    }
    const after = saved.slice(i + 1).find(p => out.includes(p));
    out.splice(after === undefined ? out.length : out.indexOf(after), 0, k);
  });
  return out;
}

function readKept(k) {
  try {
    const v = JSON.parse(remembered.get(k));
    return Array.isArray(v) ? v : null;
  } catch {
    return null;
  }
}

// The key being dragged by its grip, across redraws of the same list.
let dragging = null;

// sortedGroups draws one folding card per group with rows. Its heading holds
// the grip, the fold with the label and its count (none for a key in
// uncounted): the grip is dragged to move the group, or pressed for its menu
// (Move up, Move down, Move to top, Reset order); the folds are kept under
// <name>.folded.<key> ('1' folded, '' open), groups.folded starting folded
// while none is kept. Every group is drawn alike. A grouping with menu(key,
// rows) gives each group the page's own items: the grip is then only dragged
// (a span, as boxGrid's), and a ⋯ at the heading's end holds the Move items,
// a line, then the page's items. action(key, rows), when given, is one button
// (button's values, or a node; null for none) at the heading's end, before its ⋯.
function sortedGroups({ name, groups, items, compare, row, redraw, head: headBox, onFold, cols }) {
  const orderKey = `${name}.order.${groups.name}`;
  const byKey = new Map();
  const labels = new Map();
  for (const it of items) {
    const g = groups.key(it);
    if (!byKey.has(g.key)) byKey.set(g.key, []);
    byKey.get(g.key).push(it);
    labels.set(g.key, g.label);
  }
  const fallback = arrange(null, groups.order, labels);
  const saved = readKept(orderKey);
  const full = arrange(saved, groups.order, labels);
  const shown = full.filter(k => byKey.has(k));
  const labelOf = k => labels.get(k) ?? k;
  const keep = moved => {
    const next = keepHidden(moved, saved);
    if (next.length === fallback.length && next.every((k, i) => k === fallback[i])) remembered.remove(orderKey);
    else remembered.set(orderKey, JSON.stringify(next));
    redraw();
  };
  // place puts k before or after another key in the full order.
  const place = (k, other, after) => {
    const next = full.filter(x => x !== k);
    next.splice(next.indexOf(other) + (after ? 1 : 0), 0, k);
    keep(next);
  };
  const uncounted = groups.uncounted || [];
  const startFolded = groups.folded || [];
  return shown.map((k, i) => {
    const inGroup = [...byKey.get(k)].sort(compare);
    const rows = inGroup.map(row);
    const label = labelOf(k);
    const prev = shown[i - 1];
    const next = shown[i + 1];
    const head = h('button', { class: 'kit-label kit-group-head', type: 'button' },
      uncounted.includes(k) ? label : `${label} · ${rows.length}`);
    const moves = [
      { label: 'Move up', action: 'up', disabled: !prev, detail: prev ? `Puts ${label} above ${labelOf(prev)}` : 'It is the first group', run: () => place(k, prev, false) },
      { label: 'Move down', action: 'down', disabled: !next, detail: next ? `Puts it below ${labelOf(next)}` : 'It is the last group', run: () => place(k, next, true) },
      { label: 'Move to top', action: 'top', disabled: !prev, detail: 'Makes it the first group', run: () => keep([k, ...full.filter(x => x !== k)]) },
      { label: 'Reset order', action: 'reset', detail: `Back to ${labelOf(fallback.find(x => byKey.has(x)))} first`, run: () => { remembered.remove(orderKey); redraw(); } },
    ];
    let lead, grip, more = null;
    if (groups.menu) {
      grip = lead = h('span', { class: 'kit-group-grip', draggable: 'true', title: 'Drag to move', 'aria-hidden': 'true' }, '⠿');
      more = rowMenu({
        label: `More for ${label}`,
        buttonClass: 'kit-row-more kit-group-more',
        items: [...moves, { separator: true }, ...groups.menu(k, inGroup)],
      });
    } else {
      lead = rowMenu({ label: `Move ${label}`, buttonClass: 'kit-group-grip', glyph: '⠿', wrapClass: 'kit-group-grip-menu', items: moves });
      grip = lead.querySelector('.kit-group-grip');
      grip.draggable = true;
      grip.title = 'Drag, or press for Move up and Move down';
    }
    const act = groups.action?.(k, inGroup);
    const sec = h('section', { class: 'kit-card kit-group', 'data-group': k },
      h('div', { class: 'kit-group-line' }, lead, headBox ? headBox(inGroup) : null, head, act ? h('span', { class: 'kit-group-act' }, act instanceof Node ? act : button(act)) : null, more),
      rowList(rows, cols, label));
    const foldKey = `${name}.folded.${k}`;
    const set = on => {
      sec.classList.toggle('kit-folded', on);
      head.setAttribute('aria-expanded', String(!on));
    };
    const kept = remembered.get(foldKey);
    set(kept === null ? startFolded.includes(k) : kept === '1');
    head.addEventListener('click', () => {
      const on = !sec.classList.contains('kit-folded');
      set(on);
      remembered.set(foldKey, on ? '1' : '');
      onFold?.();
    });
    grip.addEventListener('dragstart', e => {
      dragging = { key: k, list: orderKey };
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', label);
      }
    });
    grip.addEventListener('dragend', () => { dragging = null; });
    const half = e => {
      const r = sec.getBoundingClientRect();
      return e.clientY > r.top + r.height / 2;
    };
    const mine = () => dragging && dragging.list === orderKey && dragging.key !== k;
    sec.addEventListener('dragover', e => {
      if (!mine()) return;
      e.preventDefault();
      const after = half(e);
      sec.classList.toggle('kit-drop-before', !after);
      sec.classList.toggle('kit-drop-after', after);
    });
    sec.addEventListener('dragleave', () => sec.classList.remove('kit-drop-before', 'kit-drop-after'));
    sec.addEventListener('drop', e => {
      if (!mine()) return;
      e.preventDefault();
      const from = dragging.key;
      dragging = null;
      place(from, k, half(e));
    });
    return sec;
  });
}

function group({ key, title, rows, empty, edge }, startFolded, onFold) {
  const head = h('button', { class: 'kit-label kit-group-head', type: 'button' }, `${title} · ${rows.length}`);
  const sec = h('section', { class: `kit-card kit-group${edge ? ` edge-${edge}` : ''}`, 'data-group': key },
    head,
    rows.length ? h('ul', { class: 'kit-group-rows' }, rows) : h('p', { class: 'kit-empty' }, empty));
  const set = on => {
    sec.classList.toggle('kit-folded', on);
    head.setAttribute('aria-expanded', String(!on));
  };
  head.addEventListener('click', () => {
    const on = !sec.classList.contains('kit-folded');
    set(on);
    onFold(key, on);
  });
  set(startFolded);
  return sec;
}

// groupList draws named groups of rows (each an <li>), each a card that folds
// in place. folded holds the keys that start folded; onFold hears each press
// with the key and whether it is now folded.
export function groupList({ groups, folded, onFold }) {
  return h('div', { class: 'kit-groups' }, groups.map(g => group(g, folded.includes(g.key), onFold)));
}

// rowMenu is a row's ⋯ button and its menu, as diazo's front page rows have:
// a press opens it, and a press on an item, outside it or Esc closes it. Each
// item is a menuitem button: action and walk become data-action and data-walk,
// so a caller keeps its hooks, and danger marks a destructive one. An item
// with href is a menuitem link instead, { separator: true } a line between
// items, and a disabled item never runs. An item's detail is a muted line
// under its label (kit-row-detail), and a menu holding any caps its width so
// the lines wrap. { heading: '…' } is a muted label over the items after it
// (kit-row-head): not a menuitem, never focused, and a press on it leaves the
// menu open. A press on an item closes the menu, then runs it. The menu shows
// in the top layer, placed from the ⋯ button as pickField's is (placePop): on
// the button's right edge, 4px below it, or above it near the window's foot,
// never taller than the room and scrolling inside itself, and it stays at the
// button while the page scrolls. Opening or closing it moves nothing on the
// page: the page grows no longer and does not scroll. onMenu hears it open and close. open draws it already open,
// as the one open menu on the page, for a caller that redraws its rows: it
// neither scrolls nor takes focus, and onMenu does not hear that opening (the
// caller asked for it), only the closing; the menu it replaces closes without
// telling onMenu, so a caller keeping open from onMenu keeps it through every
// redraw. buttonClass replaces kit-row-more
// on the ⋯ button. A menu with one item (headings and lines aside) hides a
// single thing, so it is drawn as that item's button instead (a kit-btn,
// danger and disabled as the item is, its href a link) in the same
// div.kit-row-menu, with no ⋯; its detail becomes the button's title and its
// accessible description. keepMenu draws the ⋯ even for one item (the band's
// lone entry once the band has folded for room). align 'left' puts the menu on
// the button's left edge first (the bar's sections).
export function rowMenu(o) {
  const real = o.items.filter(it => !it.separator && it.heading === undefined);
  if (real.length === 1 && !o.keepMenu) return h('div', { class: 'kit-row-menu' }, itemButton(real[0]));
  return menuButton(o);
}

let described = 0;

// itemButton is one menu item drawn as a button.kit-btn (a.kit-btn with href),
// with what the menu honoured: its hooks, danger, disabled, and its detail as
// a title and a description (a hidden span after it that aria-describedby names).
function itemButton(it) {
  const hooks = { class: `kit-btn${it.danger ? ' danger' : ''}`, 'data-action': it.action, 'data-walk': it.walk };
  const detail = it.detail ? h('span', { id: `kit-row-detail-${++described}`, class: 'kit-row-detail', hidden: true }, it.detail) : null;
  if (detail) Object.assign(hooks, { title: it.detail, 'aria-describedby': detail.id });
  const el = it.href !== undefined
    ? h('a', { ...hooks, href: it.href, onclick: () => it.run?.() }, it.label)
    : h('button', { ...hooks, type: 'button', disabled: it.disabled || undefined, onclick: e => e.currentTarget.disabled || it.run() }, it.label);
  return detail ? [el, detail] : el;
}

// menuButton is rowMenu's ⋯ and its menu, whatever it holds. glyph replaces
// the ⋯, lead goes before the button in the wrapper and wrapClass is added to
// it (comboButton's ▾).
function menuButton({ label, items, onMenu, open = false, align, buttonClass = 'kit-row-more', glyph = '⋯', lead = [], wrapClass = '' }) {
  const btn = h('button', {
    class: buttonClass,
    type: 'button',
    'aria-label': label,
    'aria-haspopup': 'menu',
    'aria-expanded': 'false',
  }, glyph);
  const pop = h('div', { class: 'kit-row-pop', role: 'menu', popover: 'manual' }, items.map(menuItem));
  pop.hidden = true;
  const wrap = h('div', { class: `kit-row-menu${wrapClass ? ` ${wrapClass}` : ''}` }, lead, btn, pop);
  // A menu is as wide as its widest line, so each action reads on one; placePop
  // caps it to the room. A menu with details has its own width (kit.css).
  const fit = () => {
    Object.assign(pop.style, { width: '', maxWidth: '' });
    if (pop.querySelector('.kit-row-detail')) return;
    pop.style.width = 'max-content';
  };
  const place = e => {
    if (e?.type !== 'scroll') fit();
    placePop(btn, pop, { right: align !== 'left' });
  };
  const { show, close } = popOut({ wrap, btn, pop, onToggle: onMenu, place });
  btn.addEventListener('click', () => {
    if (!pop.hidden) {
      close();
      return;
    }
    show();
  });
  // A press on an item closes the menu, then does what the item does; a press
  // on a disabled one or a heading leaves it open.
  pop.addEventListener('click', e => {
    if (!e.target.closest?.(':disabled, .kit-row-head')) close();
  }, true);
  if (open) show(true);
  return wrap;
}

function menuItem(it) {
  if (it.separator) return h('hr', { role: 'separator' });
  if (it.heading !== undefined) return h('div', { class: 'kit-row-head', role: 'presentation' }, it.heading);
  const hooks = { role: 'menuitem', class: it.danger ? 'danger' : undefined, 'data-action': it.action, 'data-walk': it.walk, 'aria-current': it.current ? 'page' : undefined };
  const body = [it.label, it.detail ? h('span', { class: 'kit-row-detail' }, it.detail) : null];
  if (it.href !== undefined) return h('a', { ...hooks, href: it.href, target: it.target, onclick: () => it.run?.() }, body);
  // A script's click reaches a disabled button's listener too: it still never runs.
  return h('button', { ...hooks, type: 'button', disabled: it.disabled || undefined, onclick: e => e.currentTarget.disabled || it.run() }, body);
}

// rowSlots lays a row's actions out in fixed columns: div.kit-row-slots with
// one span.kit-slot per slot, widths[i] wide (a number is px, a string any
// CSS width; 96px when left out). A slot given null stays empty and keeps
// its width, so the buttons line up across rows and don't move when a row's
// state changes. On a phone (640px or less) the first slot takes its own line
// and the rest share the next while their buttons fit whole, wrapping when
// they don't; an empty slot takes no room.
export function rowSlots(slots, widths = []) {
  const width = i => {
    const w = widths[i] ?? 96;
    return typeof w === 'number' ? `${w}px` : w;
  };
  const el = h('div', { class: 'kit-row-slots' }, slots.map(n => h('span', { class: 'kit-slot' }, n ?? null)));
  el.style.setProperty('--row-slots', slots.map((_, i) => width(i)).join(' '));
  el.style.setProperty('--row-slots-rest', String(Math.max(1, slots.length - 1)));
  return el;
}

// comboButton is one action done in more than one way: div.kit-combo holding
// the main button.kit-btn (fill or danger), whose press runs run, and a ▾ that
// opens the kit's row menu listing more ([{ label, run, danger? }], any
// rowMenu item), placed by placePop so it stays on screen. With more empty it
// is the main button alone.
// disabled turns off both, and title and data are the main button's (button).
export function comboButton({ label, fill = false, danger = false, run, more = [], title, data, disabled }) {
  const tone = `${fill ? ' fill' : ''}${danger ? ' danger' : ''}`;
  const main = button({ label, fill, danger, run, title, data, disabled });
  if (!more.length) return h('div', { class: 'kit-combo' }, main);
  const el = menuButton({
    label: `More ways: ${label}`,
    items: more,
    buttonClass: `kit-btn kit-combo-more${tone}`,
    glyph: '▾',
    lead: [main],
    wrapClass: 'kit-combo',
  });
  if (disabled) el.querySelector('.kit-combo-more').disabled = true;
  return el;
}
