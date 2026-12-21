import { test, eq, assert, fixture } from './harness.js';
import { fileEditor } from '/_kit/kit.js';

const SKILL = '---\nname: release-notes\ndescription: Write the notes: newest first\n---\n\n# Release notes\n\nWrite the notes for a release.\n';
const PATH = '~/.local/share/kempt/layers/mine/skills/release-notes/SKILL.md';

const draw = o => {
  const ed = fileEditor({ name: 'SKILL.md', from: 'mine', path: PATH, text: SKILL, markdown: true, ...o });
  fixture().append(ed.el);
  return ed;
};
const chips = el => [...el.querySelectorAll('.kit-file-ed-head .kit-sort .kit-chip')];
const chip = (el, words) => chips(el).find(c => c.textContent === words);
const type = (input, text) => {
  input.focus();
  input.value += text;
  input.dispatchEvent(new Event('input', { bubbles: true }));
};

test('fileEditor: a Markdown file opens in Preview, its front matter a table and its body rendered', () => {
  const { el } = draw();
  assert(el.classList.contains('kit-card') && el.classList.contains('kit-file-ed'), 'a kit card');
  eq(el.querySelector('.kit-file-ed-head .kit-card-line-main').textContent, 'SKILL.md · mine');
  eq(el.querySelector('.kit-sort-label').textContent, 'show');
  eq(chips(el).map(c => [c.textContent, c.getAttribute('aria-pressed')]), [['Preview', 'true'], ['Edit', 'false']]);
  eq(el.querySelector('.kit-file-ed-path span').textContent, PATH);
  eq(el.querySelector('.kit-file-ed-path .kit-copy-btn').getAttribute('aria-label'), 'Copy the path');
  const t = el.querySelector('table.kit-file-ed-front');
  assert(t, 'a front matter table');
  eq(t.querySelector('caption').textContent, 'Front matter');
  eq([...t.querySelectorAll('tr')].map(r => [r.querySelector('th').textContent, r.querySelector('td').textContent]),
    [['name', 'release-notes'], ['description', 'Write the notes: newest first']]);
  eq(el.querySelector('.kit-md h1')?.textContent, 'Release notes');
  assert(!el.querySelector('.kit-md').textContent.includes('release-notes'), 'the front matter is not in the body');
  assert(!el.querySelector('textarea'), 'no text box in Preview');
});

test('fileEditor: Edit shows the text whole, front matter intact, in a mono box', () => {
  const ed = draw();
  chip(ed.el, 'Edit').click();
  const box = ed.el.querySelector('textarea');
  assert(box, 'a text box');
  eq(box.value, SKILL);
  eq([box.classList.contains('mono'), box.spellcheck, box.readOnly], [true, false, false]);
  eq(chips(ed.el).map(c => c.getAttribute('aria-pressed')), ['false', 'true']);
  assert(!ed.el.querySelector('.kit-file-ed-front'), 'no table in Edit');
  eq(ed.text(), SKILL);
});

test('fileEditor: typing tells onInput the text, and Preview draws it', () => {
  const heard = [];
  const ed = draw({ onInput: t => heard.push(t) });
  chip(ed.el, 'Edit').click();
  type(ed.el.querySelector('textarea'), '\n## Added\n');
  eq(heard, [SKILL + '\n## Added\n']);
  eq(ed.text(), SKILL + '\n## Added\n');
  chip(ed.el, 'Preview').click();
  eq(ed.el.querySelector('.kit-md h2')?.textContent, 'Added');
  eq(ed.el.querySelectorAll('.kit-file-ed-front tr').length, 2);
});

test('fileEditor: setText replaces the text quietly, but not over the reader typing', () => {
  const heard = [];
  const ed = draw({ onInput: t => heard.push(t) });
  ed.setText('---\nname: other\n---\n\n# Other\n');
  eq(ed.el.querySelector('.kit-md h1')?.textContent, 'Other');
  eq(ed.el.querySelector('.kit-file-ed-front td').textContent, 'other');
  chip(ed.el, 'Edit').click();
  const box = ed.el.querySelector('textarea');
  eq(box.value, '---\nname: other\n---\n\n# Other\n');
  type(box, 'x');
  ed.setText('from the server\n');
  eq(box.value, '---\nname: other\n---\n\n# Other\nx', 'what the reader typed stays');
  box.blur();
  ed.setText('from the server\n');
  eq(box.value, 'from the server\n');
  eq(heard, ['---\nname: other\n---\n\n# Other\nx']);
});

test('fileEditor: a file that is not Markdown has no switch, only its text box', () => {
  const { el } = draw({ name: 'kempt.toml', path: '/x/kempt.toml', text: 'a = 1\n', markdown: false });
  eq(chips(el).length, 0);
  assert(!el.querySelector('.kit-sort'), 'no switch');
  eq(el.querySelector('textarea')?.value, 'a = 1\n');
  assert(!el.querySelector('.kit-md'), 'no preview');
});

test('fileEditor: read only, the box takes no typing and a line says why', () => {
  const heard = [];
  const { el } = draw({ from: 'starter, followed', readOnly: true, readOnlyWords: 'Read only. starter is followed.', onInput: t => heard.push(t) });
  eq(el.querySelector('.kit-file-ed-readonly')?.textContent, 'Read only. starter is followed.');
  eq(chips(el).map(c => c.textContent), ['Preview', 'Text']);
  chip(el, 'Text').click();
  const box = el.querySelector('textarea');
  eq(box.readOnly, true);
  box.focus();
  document.execCommand('insertText', false, 'typed');
  eq(box.value, SKILL, 'nothing typed reaches the text');
  eq(heard, []);
});
