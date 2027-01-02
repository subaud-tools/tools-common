// draftlist.js: a list of drafts for the right column. Where each draft is
// stored is the tool's: the list shows what it is given and says what changed.
import { buttons, h, notTwice } from './dom.js';
import { submitOnEnter } from './enter.js';

// draftWords keeps the words of one draft last saved. changed(shown) says
// whether what the box shows is new, and counts it as saved; arrive(next, shown)
// takes the tool's words and returns what the box should show: next, or the
// reader's own when they haven't saved them.
export function draftWords(text) {
  let saved = text;
  return {
    saved: () => saved,
    changed(shown) {
      if (shown === saved) return false;
      saved = shown;
      return true;
    },
    arrive(next, shown) {
      const show = shown === saved ? next : shown;
      saved = next;
      return show;
    },
  };
}

// makeRow is one draft ({ id, quote, text, meta }): the item it quotes, its words
// in a box, edit and discard. Escape in the box puts back the words last saved. The row marks itself when pressed, so onSelect needn't
// redraw. wentAt says when a row above this one last went: this one moved up, maybe
// under the pointer, then. update takes what the tool now says of the draft without touching
// words the reader hasn't saved; forget lets the words go unsaved when the row leaves.
function makeRow({ draft, on, onEdit, onDelete, onSelect, wentAt = () => -Infinity }) {
  const { id } = draft;
  const words = draftWords(draft.text);
  const save = () => {
    if (words.changed(box.value) && onEdit) onEdit(id, box.value);
  };
  const forget = () => {
    words.changed(box.value);
  };
  const select = () => {
    for (const r of li.parentElement?.querySelectorAll('.kit-draft-row.on') ?? []) r.classList.remove('on');
    li.classList.add('on');
    if (onSelect) onSelect(id);
  };
  const box = h('textarea', { class: 'kit-draft-words', rows: 1, value: draft.text, 'aria-label': `Your words on ${draft.quote}` });
  submitOnEnter(box, () => {
    save();
    box.blur();
  });
  box.addEventListener('keydown', e => {
    if (e.key !== 'Escape') return;
    e.preventDefault();
    box.value = words.saved();
    forget();
    box.blur();
  });
  box.addEventListener('blur', () => {
    li.classList.remove('editing');
    save();
  });
  box.addEventListener('focus', () => {
    li.classList.add('editing');
    if (!li.classList.contains('on')) select();
  });
  // Edit shows the words as a field with the caret at their end. The class is
  // set here too: a headless page can withhold the focus event.
  const startEdit = () => {
    box.focus();
    const end = box.value.length;
    box.setSelectionRange(end, end);
    li.classList.add('editing');
  };
  const foot = buttons([{ label: 'Edit', run: startEdit }, { label: 'Discard', run: () => {
    forget(); // the words go with the draft: its leaving the page must not save them
    if (onDelete) onDelete(id);
  } }]);
  // The second press of a double press on the Discard of the row before this one.
  notTwice(foot.lastElementChild, { since: () => wentAt(li) });
  // The box keeps the focus through the press: a save on its blur could redraw
  // the row between the button's press and its release, and lose the click.
  foot.addEventListener('mousedown', e => e.preventDefault());
  const quote = h('button', { class: 'kit-draft-quote', type: 'button' }, draft.quote);
  let meta = draft.meta ? h('span', { class: 'kit-meta' }, draft.meta) : null;
  const li = h('li', { class: `kit-draft-row${on ? ' on' : ''}`, 'data-draft-id': id }, quote, box, meta, foot);
  li.addEventListener('click', e => {
    if (e.target !== box && !foot.contains(e.target)) select();
  });
  const update = (next, nextOn) => {
    li.classList.toggle('on', nextOn);
    quote.textContent = next.quote;
    box.setAttribute('aria-label', `Your words on ${next.quote}`);
    if (next.meta && !meta) {
      meta = h('span', { class: 'kit-meta' });
      li.insertBefore(meta, foot);
    }
    if (next.meta) {
      meta.textContent = next.meta;
    } else if (meta) {
      meta.remove();
      meta = null;
    }
    const show = words.arrive(next.text, box.value);
    if (box.value !== show) box.value = show;
  };
  return { li, update, forget };
}

// draftRow is one draft's row, on its own.
export function draftRow(o) {
  return makeRow(o).li;
}

// place puts the rows in order. A node that moves loses the focus, so the others
// move around the row that holds it, and a row already in place isn't touched.
function place(ul, lis) {
  const held = lis.find(li => li.contains(document.activeElement)) ?? lis[0];
  if (held.parentElement !== ul) ul.append(held);
  const at = lis.indexOf(held);
  let next = held;
  for (const li of lis.slice(0, at).reverse()) {
    if (li.nextSibling !== next) ul.insertBefore(li, next);
    next = li;
  }
  let prev = held;
  for (const li of lis.slice(at + 1)) {
    if (prev.nextSibling !== li) ul.insertBefore(li, prev.nextSibling);
    prev = li;
  }
}

// draftList draws the rows, or the tool's empty line when there are none.
// selected is the id of the row to mark. redraw({ drafts, selected }) draws again:
// a row whose draft id is still there is the same element, with its box, caret and
// unsaved words, so a live update can arrive while the reader types.
export function draftList({ drafts, empty, selected, onEdit, onDelete, onSelect }) {
  const rows = new Map();
  const moved = new WeakMap();
  const ul = h('ul', { class: 'kit-draft-rows' });
  const none = h('p', { class: 'kit-empty' }, empty);
  const el = h('div', { class: 'kit-draft-list' });
  const redraw = ({ drafts, selected }) => {
    const ids = new Set(drafts.map(d => d.id));
    for (const [id, row] of rows) {
      if (ids.has(id)) continue;
      row.forget(); // removing a focused box can fire its blur
      for (let li = row.li.nextElementSibling; li; li = li.nextElementSibling) moved.set(li, performance.now());
      row.li.remove();
      rows.delete(id);
    }
    for (const draft of drafts) {
      const on = draft.id === selected;
      if (rows.has(draft.id)) rows.get(draft.id).update(draft, on);
      else rows.set(draft.id, makeRow({ draft, on, onEdit, onDelete, onSelect, wentAt: li => moved.get(li) ?? -Infinity }));
    }
    if (!drafts.length) {
      el.replaceChildren(none);
      return;
    }
    if (ul.parentElement !== el) el.replaceChildren(ul);
    place(ul, drafts.map(d => rows.get(d.id).li));
  };
  redraw({ drafts, selected });
  return { el, redraw };
}
