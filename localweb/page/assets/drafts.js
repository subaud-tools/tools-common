// drafts.js: what the reader says before it goes. Choices and notes stay drafts
// through every redraw until Send takes them together; the question buttons go
// at once, and say so. The action names and what a batch holds are the caller's.
import { attachBox } from './attach.js';
import { buttons, h } from './dom.js';
import { confirm } from './sheet.js';

// The three questions a card can always be asked.
export const QUESTIONS = {
  explain: 'Explain this more',
  examples: 'Show examples',
  need: 'Do we need this?',
};

// questionButton is a button for buttons(): once asked it reads Sent and stays
// off until the agent answers, so a second press can't queue a copy.
export function questionButton({ label, asked, run }) {
  return asked ? { label: `✓ Sent: ${label}`, disabled: true, run: () => {} } : { label, run };
}

// The boxes drawn for key: none where there is no page (node).
function boxesOf(key) {
  return globalThis.document?.querySelectorAll(`[data-draft="${CSS.escape(key)}"]`) ?? [];
}

// createDrafts keeps text by key and choices in picks, apart from the page, so
// a box drawn again for a key holds what was typed. wrap(box, key), when given,
// is what holds the box (a tool's thumbnails under it); it returns the element.
// files ({store(key), zoom}) makes every box take files (attachBox), each
// draft's kept in store(key); a tool's own wrap wins over it.
export function createDrafts(o = {}) {
  const wrap = o.wrap ?? (o.files ? (t, key) => attachBox(t, o.files.store(key), key, { zoom: o.files.zoom }) : null);
  const texts = new Map();
  const picks = new Map();
  const take = key => {
    const v = texts.get(key) ?? '';
    texts.delete(key);
    for (const t of boxesOf(key)) t.value = '';
    return v;
  };
  return {
    picks,
    box(key, placeholder, rows = 2) {
      const t = h('textarea', { class: 'kit-note kit-draft', rows, placeholder, 'data-draft': key, 'aria-label': placeholder });
      t.value = texts.get(key) ?? '';
      t.addEventListener('input', () => texts.set(key, t.value));
      return { el: wrap ? wrap(t, key) : h('div', { class: 'kit-draft-box' }, t), box: t };
    },
    get: key => texts.get(key) ?? '',
    keys: () => texts.keys(),
    take,
    restore(key, text) {
      texts.set(key, text);
      for (const t of boxesOf(key)) t.value = text;
    },
    notes(prefix) {
      const out = new Map();
      for (const [k, v] of texts) if (k.startsWith(prefix)) out.set(k.slice(prefix.length), v);
      return out;
    },
    dirty: () => picks.size > 0 || [...texts.values()].some(v => v.trim() !== ''),
    discard(prefix) {
      picks.clear();
      for (const k of [...texts.keys()]) if (k.startsWith(prefix)) take(k);
    },
  };
}

// askDiscard asks before the drafts go, naming how many: o.discard runs only
// once the question is answered with Discard.
export function askDiscard(o, ask = confirm) {
  return ask({
    title: `Discard ${o.sends} draft${o.sends === 1 ? '' : 's'}?`,
    action: { label: 'Discard', tone: 'danger' },
    run: async () => o.discard(),
  });
}

// sendBar is the bar at the foot of a page of drafts: count and hint are its
// words, sends how many go. discard and send are the caller's; extra buttons go
// before Send. Discard drafts stands apart from Send and asks first, naming how
// many go. frame's foot places it, locked to the centre's bottom edge.
export function sendBar(o) {
  const discard = buttons([{ label: 'Discard drafts', disabled: o.sends === 0, run: () => askDiscard(o) }]);
  discard.classList.add('kit-sendbar-discard');
  return h('div', { class: 'kit-sendbar' },
    h('span', { class: 'kit-sendbar-count' }, o.count),
    discard,
    h('span', { class: 'kit-sendbar-hint' }, o.hint),
    buttons([
      ...(o.extra ?? []),
      { label: `Send ${o.sends}`, fill: true, disabled: o.sends === 0, run: o.send },
    ]));
}
