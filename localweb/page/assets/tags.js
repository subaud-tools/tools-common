// tags: a short list of words as chips. tagField is the Tags field (the tags
// with ✕, then tagAdd), tagAdd the adder alone (a field with Add, then picks
// that add with one press), tags a row's tags as small chips that filter.
// Lifted from cast's Models card. The caller keeps the state and redraws.
import { h, textField, chipPick } from './dom.js';

const nameOf = t => t.label || t.value;

// The add or remove being handled: an adder of the same key drawn during it
// is the redraw, and takes over the typed text and the focus.
let adding = null;

// The keys of the adders whose onAdd answered a promise not yet settled: a
// second add on one (or on its redraw) does nothing until it settles.
const pending = new Set();

// carry runs fn with what an adder of key drawn during it takes over: its
// text, and the focus when focus names the input or the Add button. It
// returns fn's result and the redrawn adder's parts, if one was drawn.
function carry(key, text, focus, fn) {
  const c = adding = { key, text, focus, made: null };
  let out;
  try {
    out = fn();
  } finally {
    adding = null;
  }
  return { out, made: c.made };
}

// tagAdd is the adder alone: div.kit-tag-adder holding div.kit-tag-add (a
// textField with an Add button), then the picks chipPick when picks has any.
export function tagAdd(o) {
  return adder(o, o.id || o.inputLabel || 'A tag to add');
}

function adder(o, key) {
  const field = textField({ id: o.id, label: o.inputLabel || 'A tag to add', placeholder: o.placeholder ?? 'e.g. billet', mono: true });
  field.el.querySelector('.kit-field-label').classList.add('kit-label-hidden');
  const input = field.input;
  const addBtn = h('button', { class: 'kit-btn', type: 'button', onclick: () => submit(addBtn) }, o.addLabel || 'Add');
  const picks = o.picks || [];
  const pick = picks.length ? chipPick({
    label: o.picksLabel || 'In this workspace', many: true, chosen: [],
    chips: picks.map(t => ({ value: t.value, label: nameOf(t) })),
    onToggle: v => run(v, null),
  }) : null;
  const pickChips = pick ? [...pick.querySelectorAll('button.kit-chip')] : [];
  // Typing narrows the picks to those whose label holds the text; with none
  // left, the group hides.
  const narrow = () => {
    const q = input.value.trim().toLowerCase();
    let any = false;
    pickChips.forEach((b, i) => {
      b.hidden = !!q && !nameOf(picks[i]).toLowerCase().includes(q);
      any = any || !b.hidden;
    });
    if (pick) pick.hidden = !any;
  };
  input.addEventListener('input', narrow);
  input.addEventListener('keydown', e => {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    submit(input);
  });
  const el = h('div', { class: 'kit-tag-adder' }, h('div', { class: 'kit-tag-add' }, field.el, addBtn), pick);
  if (adding && !adding.made && adding.key === key) {
    adding.made = { input, addBtn };
    input.value = adding.text;
    narrow();
    // Focused once the redraw is in the page: see submit.
  }

  // submit adds the trimmed text unless it is empty or already there.
  function submit(from) {
    const value = input.value.trim();
    if (!value || o.has?.(value)) return;
    run(value, from);
  }

  // run calls onAdd with value (the typed text, or a pick's value: from is
  // null), unless an add of this adder is still pending. Typed text goes from
  // the field when onAdd's answer is not false (a promise: once it resolves to
  // anything but false) and it still is what was sent; false or a rejection
  // keeps it, and so does a pick, which leaves what was being typed.
  function run(value, from) {
    if (pending.has(key)) return;
    const had = !!from && from.ownerDocument.activeElement === from;
    const sent = input.value;
    const { out, made } = carry(key, sent, had ? (from === input ? 'input' : 'add') : null, () => o.onAdd(value));
    const target = made || { input, addBtn };
    if (had && target.input.isConnected) (from === input ? target.input : target.addBtn).focus();
    const empty = ok => {
      if (ok === false || !from || target.input.value !== sent) return;
      target.input.value = '';
      target.input.dispatchEvent(new Event('input'));
    };
    if (out && typeof out.then === 'function') {
      pending.add(key);
      const settle = () => pending.delete(key);
      out.then(ok => { settle(); empty(ok); }, settle);
    } else empty(out);
  }
  return el;
}

// tagField is the Tags field: div.kit-tag-field holding a chipPick (many) of
// the tags, each with ✕ named "Remove the tag <label>", then tagAdd with
// every adder option, has saying whether a value is a tag (case-insensitive).
// The typed text and the focus survive a redraw made during onAdd or onRemove.
export function tagField(o) {
  const key = 'tags:' + (o.id || o.label);
  const have = new Set(o.tags.flatMap(t => [t.value, nameOf(t)]).map(s => s.toLowerCase()));
  const add = adder({ ...o, has: v => have.has(v.toLowerCase()) }, key);
  const input = add.querySelector('input');
  const chips = chipPick({
    label: o.label, many: true, chosen: [],
    chips: o.tags.map(t => ({ value: t.value, label: nameOf(t), remove: `Remove the tag ${nameOf(t)}` })),
    onToggle() {},
    onRemove: v => carry(key, input.value, null, () => o.onRemove(v)),
  });
  return h('div', { class: 'kit-tag-field' }, chips, add);
}

// tags is a row's tags: span.kit-tags (a group named Tags) with one
// button.kit-tag per tag, titled "Show <label>", whose press calls onPick
// and goes no further (not to a link around it). No tags: hidden and empty.
export function tags(o) {
  const el = h('span', { class: 'kit-tags', role: 'group', 'aria-label': 'Tags' }, o.tags.map(t => h('button', {
    class: 'kit-tag', type: 'button', title: `Show ${nameOf(t)}`,
    onclick: e => {
      e.preventDefault();
      e.stopPropagation();
      o.onPick?.(t.value);
    },
  }, nameOf(t))));
  el.hidden = o.tags.length === 0;
  return el;
}
