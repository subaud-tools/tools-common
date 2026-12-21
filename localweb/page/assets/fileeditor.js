// fileeditor.js: one file in a card, read as rendered Markdown or typed as
// text. The tool keeps the file and its save: the part tells it the text as
// it is typed (onInput) and takes the text back (setText).
import { h, card, cardLine, textField, copyButton } from './dom.js';
import { sortSwitch } from './frontpage.js';
import { renderMarkdown } from './prose.js';

// The leading front matter renderMarkdown leaves out: a rule, `key:` lines,
// a rule.
const FRONT = /^---\r?\n([\w-]+:.*\r?\n(?:.*\r?\n)*?)---(?:\r?\n|$)/;

// frontMatter is the leading block's keys in order, each with its value as
// written; a line that names no key goes on the value before it.
function frontMatter(text) {
  const m = FRONT.exec(text);
  if (!m) return [];
  const rows = [];
  for (const line of m[1].split(/\r?\n/)) {
    const kv = /^([\w-]+):\s?(.*)$/.exec(line);
    if (kv) rows.push([kv[1], kv[2]]);
    else if (rows.length && line !== '') rows[rows.length - 1][1] += (rows[rows.length - 1][1] ? '\n' : '') + line;
  }
  return rows;
}

let editors = 0;

// fileEditor is a file in a card (div.kit-card.kit-file-ed): a head line with
// its name and where it is from, and for Markdown a Preview | Edit switch
// (Preview | Text read only) at its right; the path with a copy button; then
// Preview (the front matter as a table, the body through renderMarkdown) or
// the text in a mono textarea. Markdown opens in Preview; any other file shows
// only its text box. Read only, the box takes no typing and readOnlyWords is a
// line under the head. onInput hears the text as the reader types. setText
// replaces the text without calling onInput, and leaves the box be while the
// reader is typing in it. It has no save: that stays with the tool.
export function fileEditor(o) {
  const md = !!o.markdown;
  let view = md ? 'preview' : 'edit';
  const field = textField({ label: 'The file', id: `kit-file-ed-${++editors}`, mono: true, lines: 28, value: o.text || '',
    onInput: o.readOnly ? undefined : t => o.onInput?.(t) });
  const box = field.input;
  box.spellcheck = false;
  box.readOnly = !!o.readOnly;
  const head = cardLine({ main: [h('b', null, o.name), o.from ? ` · ${o.from}` : ''] });
  head.classList.add('kit-file-ed-head');
  const views = [{ value: 'preview', label: 'Preview' }, { value: 'edit', label: o.readOnly ? 'Text' : 'Edit' }];
  const drawSwitch = () => {
    const s = sortSwitch({ orders: views, chosen: view, label: 'show', onPick: pick });
    s.setAttribute('role', 'group');
    s.setAttribute('aria-label', 'Show the file as');
    return s;
  };
  let sw = md ? drawSwitch() : null;
  if (sw) head.append(sw);
  const body = h('div', { class: 'kit-file-ed-view' });
  const el = card({ body: [
    head,
    h('div', { class: 'kit-file-ed-path' }, h('span', null, o.path), copyButton({ text: o.path, label: 'Copy the path' })),
    o.readOnly && o.readOnlyWords ? h('div', { class: 'kit-file-ed-readonly' }, o.readOnlyWords) : null,
    body,
  ] });
  el.classList.add('kit-file-ed');

  function preview() {
    const text = box.value;
    const rows = frontMatter(text);
    const prose = h('div', { class: 'kit-md kit-prose' });
    prose.innerHTML = renderMarkdown(text, { headingIds: false });
    return [
      rows.length ? h('table', { class: 'kit-file-ed-front' }, h('caption', null, 'Front matter'),
        h('tbody', null, rows.map(([k, v]) => h('tr', null, h('th', { scope: 'row' }, k), h('td', null, v))))) : null,
      prose,
    ];
  }
  function draw() {
    body.replaceChildren(...(view === 'preview' ? preview() : [field.el]).filter(Boolean));
  }
  function pick(value) {
    if (value === view) return;
    view = value;
    const next = drawSwitch();
    sw.replaceWith(next);
    sw = next;
    draw();
  }
  draw();

  return {
    el,
    setText(text) {
      if (box.ownerDocument.activeElement === box || box.value === text) return;
      box.value = text;
      if (view === 'preview') draw();
    },
    text: () => box.value,
  };
}
