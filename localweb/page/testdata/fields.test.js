import { test, eq, assert, fixture } from './harness.js';
import { h, pickField, button, binButton, inlineDetail, settingLine, formActions } from '/_kit/dom.js';
import { fieldGrid, fieldRow, rowsField } from '/_kit/fields.js';
import { joinedSwitch } from '/_kit/switch.js';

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
const box = el => el.getBoundingClientRect();
const type = (input, v) => {
  input.value = v;
  input.dispatchEvent(new Event('change', { bubbles: true }));
};
const inputs = r => [...r.el.querySelectorAll('input')];
const removes = r => [...r.el.querySelectorAll('.kit-label-link')];

test('fieldRow: an input takes the room its button and menu leave, on one line, its help and problem changed in place', () => {
  const input = h('input', { class: 'kit-input' });
  const menu = pickField({ label: 'as', labelHidden: true, size: 'compact', choices: [{ value: 'a', label: 'a file' }] }).el;
  const btn = h('button', { class: 'kit-btn', type: 'button' }, 'Open file');
  const r = fieldRow([menu, input, 'seconds', btn, null], { help: 'Where it goes.' });
  const at = h('div', { style: 'width: 600px' }, r.el);
  fixture().append(at);
  const mid = e => box(e).top + box(e).height / 2;
  assert([menu, btn].every(e => Math.abs(mid(e) - mid(input)) <= 1), `centred on one line: ${[menu, btn, input].map(mid)}`);
  assert(box(input).width >= 100, `the input grows: ${box(input).width}`);
  const help = r.el.querySelector('.kit-field-help');
  const problem = r.el.querySelector('.kit-field-problem');
  eq([help.textContent, help.hidden, problem.hidden, problem.getAttribute('role')], ['Where it goes.', false, true, 'alert']);
  r.help(null);
  r.problem(['No such file: ', h('b', null, 'x')]);
  eq([help.hidden, problem.hidden, problem.textContent], [true, false, 'No such file: x']);
});

test('fieldRow: a width given is kept, and the row wraps inside a phone', async () => {
  const doc = await windowOf(390);
  const input = h('input', { class: 'kit-input' });
  const r = fieldRow([{ node: h('input', { class: 'kit-input' }), width: 260 }, input, h('button', { class: 'kit-btn' }, 'Remove')]);
  doc.body.append(r.el);
  eq(box(r.el.querySelector('input')).width, 260);
  assert(box(input).top > box(r.el.querySelector('input')).top, 'the second input wraps');
  assert(doc.documentElement.scrollWidth <= 390, 'nothing past the edge');
  fixture().replaceChildren();
});

test('fieldGrid: every row\'s parts line up, and each row stacks when the grid is narrow', () => {
  const row = (name, act) => [h('input', { class: 'kit-input', value: name }), h('button', { class: 'kit-btn' }, 'Text'), h('input', { class: 'kit-input' }), act];
  const g = fieldGrid({ widths: ['1fr', 128, '1.2fr', 56], rows: [row('a', h('button', { class: 'kit-label-link' }, 'Remove')), row('longer', null)] });
  const at = h('div', { style: 'width: 640px' }, g);
  fixture().append(at);
  const lefts = () => [...g.children].map(r => [...r.children].map(c => Math.round(box(c).left)));
  const [one, two] = lefts();
  eq(one, two, 'the same places on both rows, an empty one kept');
  at.style.width = '300px';
  const cells = [...g.children[0].children].map(box);
  assert(cells[1].top > cells[0].top && cells[2].top > cells[1].top, 'stacked');
  assert(cells[3].left > cells[2].left && cells[3].top < cells[2].bottom, 'Remove beside the value');
});

test('rowsField: a row added counts once it has words, a row changed or emptied tells the page', () => {
  const heard = [];
  const r = rowsField({ label: 'arguments', rows: ['--one', '--two'], adder: '+ argument',
    onAdd: v => heard.push(['add', ...v]), onChange: (i, v) => heard.push(['change', i, ...v]), onRemove: i => heard.push(['remove', i]) });
  fixture().append(r.el);
  eq([r.el.getAttribute('role'), r.el.getAttribute('aria-label')], ['group', 'arguments']);
  r.el.querySelector('.kit-btn').click();
  assert(document.activeElement === inputs(r)[2], 'the new row has the focus');
  eq(heard, [], 'an empty row is nothing yet');
  type(inputs(r)[2], '--three');
  type(inputs(r)[2], '--three');
  type(inputs(r)[0], '--uno');
  type(inputs(r)[1], '');
  removes(r)[1].click();
  eq(heard, [['add', '--three'], ['change', 0, '--uno'], ['remove', 1], ['remove', 1]]);
  eq(r.values(), [['--uno']]);
  eq(removes(r)[0].getAttribute('aria-label'), 'Remove --uno');
});

test('rowsField: two inputs a row are added when both have words, and a name emptied comes back', () => {
  const heard = [];
  const r = rowsField({ label: 'environment', rows: [['A', '1']], inputs: [{ label: 'name', placeholder: 'NAME' }, { label: 'value' }],
    onAdd: v => heard.push(['add', ...v]), onChange: (i, v) => heard.push(['change', i, ...v]) });
  fixture().append(r.el);
  type(inputs(r)[0], '');
  eq([inputs(r)[0].value, heard.length], ['A', 0]);
  type(inputs(r)[1], '');
  eq(heard, [['change', 0, 'A', '']], 'a value may be empty');
  r.add();
  type(inputs(r)[2], 'B');
  eq(heard.length, 1, 'a name alone is not a row yet');
  type(inputs(r)[3], '2');
  eq(heard[1], ['add', 'B', '2']);
});

test('rowsField: required keeps the last row, blank starts with one, max takes the adder away', () => {
  const need = rowsField({ label: 'names', rows: ['go'], required: true });
  const node = rowsField({ label: 'version', blank: true, max: 1 });
  fixture().append(need.el, node.el);
  assert(removes(need)[0].hidden, 'no Remove on the last');
  type(inputs(need)[0], '');
  eq(need.values(), [['go']]);
  eq([inputs(node).length, node.values().length, node.el.querySelector('.kit-btn').hidden], [1, 0, true]);
  assert(removes(node)[0].hidden, 'nor on the one empty row');
});

test('pickField: a list menu opens whole under its button near the foot of the column, and takes its room back', () => {
  const choices = Array.from({ length: 20 }, (_, i) => ({ value: `v${i}`, label: `Choice ${i}`, detail: 'What it does, in one line that is long enough to need the width it is given' }));
  const p = pickField({ label: 'does', choices, menu: 'list' });
  const col = h('div', { style: 'height: 700px; overflow-y: auto; padding-bottom: 10px' }, h('div', { style: 'height: 900px' }), h('div', { style: 'width: 320px' }, p.el));
  fixture().append(col);
  col.scrollTop = 1e6;
  p.button.click();
  const pop = p.el.querySelector('.kit-pick-pop');
  assert(box(pop).top >= box(p.button).bottom, 'under the button');
  assert(pop.scrollHeight <= pop.clientHeight + 1, `all of it shows: ${pop.scrollHeight} in ${pop.clientHeight}`);
  assert(box(pop).bottom <= innerHeight, 'inside the window');
  assert(box(pop).width > 340 && box(pop).width <= 560, `wide: ${box(pop).width}`);
  p.button.click();
  eq(col.style.paddingBottom, '10px');
});

test('fieldRow: a switch wider than its room wraps inside it', () => {
  const s = joinedSwitch({ label: 'where', choices: [{ value: 'a', label: 'On this device' }, { value: 'b', label: 'On the internet' }] });
  const at = h('div', { style: 'width: 180px' }, fieldRow(s.el).el);
  fixture().append(at);
  assert(box(s.el).right <= box(at).right + 0.5 && s.el.scrollWidth <= s.el.clientWidth, 'inside');
  assert(box(s.el.children[1]).top > box(s.el.children[0]).top, 'on two lines');
});

test('rowsField: rows added out of order keep the numbers the page has for them', () => {
  const page = ['x'];
  const r = rowsField({ label: 'a', rows: page, onAdd: ([v]) => page.push(v), onChange: (i, [v]) => { page[i] = v; }, onRemove: i => page.splice(i, 1) });
  fixture().append(r.el);
  r.add();
  r.add();
  const first = inputs(r)[1];
  type(inputs(r)[2], 'b');
  type(first, 'a');
  eq([page, r.values().flat()], [['x', 'b', 'a'], ['x', 'b', 'a']]);
  removes(r)[1].click();
  eq([page, r.values().flat()], [['x', 'a'], ['x', 'a']]);
});

test('rowsField: a row emptied as you leave it does not take the focus from where you went', () => {
  const r = rowsField({ label: 'a', rows: ['x', 'y'] });
  fixture().append(r.el);
  const [one, two] = inputs(r);
  two.focus();
  type(one, '');
  assert(document.activeElement === two, 'still in the next row');
});

test('pickField: search with nothing typed changes nothing on Enter, and finds what is behind the more line', () => {
  const picked = [];
  const p = pickField({ label: 'k', search: 'Find', value: 'b', choices: [{ value: 'a', label: 'aa' }, { value: 'b', label: 'bb' }],
    more: { label: 'All…', choices: [{ value: 'z', label: 'zebra' }] }, onPick: v => picked.push(v) });
  fixture().append(p.el);
  const enter = () => p.el.querySelector('.kit-pick-find').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  p.button.click();
  enter();
  eq([picked, p.value, p.button.getAttribute('aria-expanded')], [[], 'b', 'false']);
  p.button.click();
  const find = p.el.querySelector('.kit-pick-find');
  find.value = 'zeb';
  find.dispatchEvent(new Event('input'));
  assert(p.el.querySelector('.kit-pick-more').hidden, 'the line goes while you type');
  enter();
  eq(picked, ['z']);
});

test('binButton is named and draws a bin', () => {
  let ran = 0;
  const b = binButton({ label: 'Remove tool', run: () => ran++, data: { action: 'remove-tool' } });
  fixture().append(b);
  assert(b.matches('button.kit-bin[type="button"]'), b.outerHTML);
  eq([b.getAttribute('aria-label'), b.title, b.dataset.action, b.textContent], ['Remove tool', 'Remove tool', 'remove-tool', '']);
  eq(b.querySelectorAll('svg[aria-hidden=true]').length, 1);
  eq([box(b).width, box(b).height], [28, 28]);
  b.click();
  eq(ran, 1);
});

test('a detail\'s corner is at its top right and its lines keep clear', () => {
  const add = button({ label: '+ Add to tools', run() {} });
  const bin = binButton({ label: 'Remove tools', run() {} });
  const lines = ['name', 'notes'].map(name => settingLine({ name, control: h('input', { class: 'kit-input' }) }));
  const d = inlineDetail({ corner: [add, bin], body: lines });
  fixture().append(h('div', { style: 'width: 700px' }, d));
  eq([box(d).right - box(bin).right, box(bin).left - box(add).right], [16, 24]);
  assert(box(bin).top - box(d).top <= 16, `on the first line: ${box(bin).top - box(d).top}`);
  const over = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
  for (const l of lines) for (const c of [add, bin]) assert(!over(box(l), box(c)), `${l.textContent} is clear of ${c.title || c.textContent}`);
});

test('lines puts each action on its own line', () => {
  const acts = ['+ tool', '+ note', '+ only on'].map(label => button({ label, run() {} }));
  fixture().append(h('div', { style: 'width: 700px' }, inlineDetail({ actions: acts, lines: true })));
  eq(new Set(acts.map(a => box(a).top)).size, 3, 'three lines');
  eq(new Set(acts.map(a => box(a).left)).size, 1, 'one left');
});

test('top levels a setting\'s name with its control\'s first row', async () => {
  const doc = await windowOf(1200);
  const line = settingLine({ name: 'names', top: true, control: rowsField({ label: 'names', rows: ['go', 'jq', 'tmux'] }).el });
  doc.body.append(line);
  const mid = e => box(e).top + box(e).height / 2;
  const [name, first] = [mid(line.querySelector('.kit-setting-line-label')), mid(line.querySelector('input'))];
  assert(Math.abs(name - first) <= 2, `${name} and ${first}`);
  fixture().replaceChildren();
});

test('formActions is in the value column, with no rule above', () => {
  const input = h('input', { class: 'kit-input' });
  const add = button({ label: 'Add to this device', fill: true, run() {} });
  const foot = formActions([add, button({ label: 'Cancel', run() {} })]);
  fixture().append(h('div', { class: 'kit-stack', style: 'width: 700px' }, settingLine({ name: 'name', control: input }), foot));
  eq(box(add).left, box(input).left);
  eq(getComputedStyle(foot, '::before').content, 'none');
});

test('fields: a form in a detail has the detail\'s 160px label column, its controls as wide as before', () => {
  const line = () => settingLine({ name: 'program', control: h('input', { style: 'width: 100%' }) });
  const own = line(), form = line(), alone = line();
  fixture().append(h('div', { style: 'width: 900px' }, inlineDetail({ body: [own, h('div', { class: 'kit-stack' }, form)] }), h('div', { class: 'kit-stack' }, alone)));
  const at = l => { const i = l.querySelector('input').getBoundingClientRect(); return [Math.round(i.left - l.getBoundingClientRect().left), Math.round(i.width)]; };
  eq(at(form)[0], at(own)[0], 'one column with the detail\'s own lines');
  eq(at(form), [160 + 12, 320]);
  eq(at(alone), [200 + 12, 320], 'outside a detail nothing changes');
});
