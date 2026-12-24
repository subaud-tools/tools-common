// fields.js: the parts a step's or a setting's form is made of, inside a
// settingLine's control: one line of inputs, menus and buttons with its help
// under it (fieldRow), rows whose parts line up (fieldGrid), and a list typed
// one item a row (rowsField). A tool gives the parts and what a change does;
// the widths, the wrapping and the lines under are the kit's.
import { h, linkButton } from './dom.js';

const GROWS = 'input.kit-input, textarea.kit-input, textarea.kit-note';
const list = xs => [xs].flat(Infinity).filter(x => x !== null && x !== undefined && x !== false && x !== '');
const size = w => (typeof w === 'number' ? `${w}px` : w);

// part draws one of a fieldRow's parts: a string is a muted unit, an input or
// a textarea grows, any other node keeps its width, and { node, grow, width }
// says otherwise.
function part(p) {
  if (typeof p === 'string') return h('span', { class: 'kit-meta' }, p);
  const o = p instanceof Node ? { node: p } : p;
  const grow = o.grow ?? (o.width === undefined && o.node instanceof Element && o.node.matches(GROWS));
  const el = h('span', { class: `kit-field-part${grow ? ' grow' : ''}` }, o.node);
  if (o.width !== undefined) el.style.flexBasis = size(o.width);
  return el;
}

// fieldRow is one line of a field: div.kit-field-row, its parts centred on it
// (align 'start' puts them at its top, beside a part of several lines), 8px
// apart, wrapping only when they don't fit. Under it a muted help line and a
// red problem line, each drawn only while it has words. It returns { el,
// help(words), problem(words) }, which change those lines in place.
export function fieldRow(parts, { help, problem, align } = {}) {
  const line = cls => h('p', { class: cls, hidden: true });
  const under = line('kit-field-help');
  const wrong = line('kit-field-problem');
  wrong.setAttribute('role', 'alert');
  const say = el => words => {
    const xs = list(words);
    el.replaceChildren(...xs);
    el.hidden = !xs.length;
  };
  const o = { help: say(under), problem: say(wrong) };
  o.help(help);
  o.problem(problem);
  return {
    el: h('div', { class: 'kit-field-lines' },
      h('div', { class: `kit-field-row${align === 'start' ? ' start' : ''}` }, list(parts).map(part)), under, wrong),
    ...o,
  };
}

// fieldGrid is rows whose parts are in the same places on every row: a
// setting's name, its kind, its value and Remove. widths is each column's (a
// number is px, 'auto', or any grid width such as '1fr'); a row is its nodes in order, null
// for an empty place. Where the grid itself is narrower than 360px each row
// stacks: its parts one under another, the last beside the one before it.
export function fieldGrid({ widths, rows }) {
  const cols = widths.map(w => (typeof w === 'string' && /^[\d.]+fr$/.test(w) ? `minmax(0, ${w})` : size(w))).join(' ');
  const el = h('div', { class: 'kit-field-grid' }, rows.map(row =>
    h('div', { class: 'kit-field-cells' }, row.map(n => h('span', { class: 'kit-field-cell' }, n ?? null)))));
  el.style.setProperty('--field-cols', cols);
  return el;
}

// rowsField is a list typed one item a row, each with Remove, and a button
// under them that adds an empty one. inputs names the inputs of a row, [{
// label, placeholder, mono }]: one for a list, two for names and values; rows
// holds each row's words, in the same order. A row's change counts when it is
// left or on Enter: onChange(i, values) for a row that was there,
// onAdd(values) for a new one once every input has words, onRemove(i) for
// Remove, or for a one-input row emptied. A row of several keeps its first
// words when they are emptied. required: the last row has no Remove and can't
// be emptied. max: no adder at that many rows. blank: with no rows it starts
// with an empty one. It keeps its own rows, so a page that redraws nothing is
// still right; set(rows) puts others in place.
// It returns { el, values(), set(rows), add() }: values() is every row with
// words, and add() is the adder's press.
export function rowsField(o) {
  const inputs = o.inputs || [{ label: o.label }];
  const several = inputs.length > 1;
  let lines = [];
  const body = h('div', { class: 'kit-typed-list' });
  const adder = h('button', { class: 'kit-btn', type: 'button', 'data-action': 'add-row', onclick: () => add() }, o.adder || '+ item');
  const el = h('div', { class: 'kit-typed', role: 'group', 'aria-label': o.label }, body, adder);
  const kept = () => lines.filter(l => l.was);
  const face = () => {
    adder.hidden = o.max !== undefined && lines.length >= o.max;
    lines.forEach((l, i) => {
      l.remove.hidden = l.was ? !!o.required && kept().length === 1 : lines.length === 1 && !!o.blank;
      l.remove.setAttribute('aria-label', `Remove ${l.inputs[0].value.trim() || `${inputs[0].label} ${i + 1}`}`);
    });
  };
  const drop = l => {
    const i = kept().indexOf(l);
    lines = lines.filter(x => x !== l);
    l.el.remove();
    if (!lines.length && o.blank) make(null);
    face();
    if (l.was) o.onRemove?.(i);
  };
  const commit = l => {
    if (!lines.includes(l)) return;
    const now = l.inputs.map(x => x.value);
    if (!now[0].trim()) {
      if (!l.was) return;
      if (several || l.remove.hidden) l.inputs[0].value = l.was[0];
      else drop(l);
      return;
    }
    if (!l.was) {
      if (!now.every(v => v.trim())) return;
      l.was = now;
      // It joins the end of the page's list, so it goes after every row
      // already there: a row's number is its place in both.
      const after = lines.filter(x => x.was && x !== l).at(-1);
      if (after && lines.indexOf(after) > lines.indexOf(l)) {
        lines = lines.filter(x => x !== l);
        lines.splice(lines.indexOf(after) + 1, 0, l);
        after.el.after(l.el);
      }
      face();
      o.onAdd?.(now);
    } else if (now.some((v, i) => v !== l.was[i])) {
      l.was = now;
      face();
      o.onChange?.(kept().indexOf(l), now);
    }
  };
  function make(values) {
    const l = { was: values ? values.map(String) : null };
    l.inputs = inputs.map((x, i) => {
      const input = h('input', { class: `kit-input${x.mono === false ? '' : ' mono'}`, type: 'text', 'aria-label': x.label, placeholder: x.placeholder || '', value: l.was?.[i] ?? '' });
      input.addEventListener('change', () => commit(l));
      input.addEventListener('keydown', e => {
        if (e.key !== 'Enter' || e.isComposing) return;
        e.preventDefault();
        input.blur();
      });
      return input;
    });
    l.remove = linkButton({ label: 'Remove', run: () => {
      drop(l);
      adder.focus();
    } });
    l.el = fieldRow([...l.inputs, l.remove]).el;
    lines.push(l);
    body.append(l.el);
    return l;
  }
  const add = () => {
    const l = make(null);
    face();
    l.inputs[0].focus();
  };
  const set = rows => {
    lines = [];
    body.replaceChildren();
    for (const r of rows || []) make([r].flat());
    if (!lines.length && o.blank) make(null);
    face();
  };
  set(o.rows);
  return { el, values: () => lines.map(l => l.inputs.map(x => x.value)).filter(v => v[0].trim()), set, add };
}
