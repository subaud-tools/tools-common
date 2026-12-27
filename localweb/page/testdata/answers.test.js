import { test, eq, assert, fixture } from './harness.js';
import { answerBar } from '/_kit/answers.js';
import { createDrafts } from '/_kit/drafts.js';

function type(box, text) {
  box.value = text;
  box.dispatchEvent(new Event('input', { bubbles: true }));
}
const press = (el, label) => [...el.querySelectorAll('button')].find(b => b.textContent === label).click();

function draw(more = {}) {
  const got = [];
  const drafts = createDrafts();
  const box = drafts.box('note:DCSN1', 'Goes with your choice');
  const el = answerBar({ box, answers: [
    { label: 'Choose A', fill: true, run: t => got.push(['A', t]) },
    { label: 'Choose B', run: t => got.push(['B', t]) },
    { label: 'Skip', disabled: true, run: t => got.push(['skip', t]), ...more },
  ] });
  fixture().append(el);
  return { got, drafts, box, el };
}

test('answerBar: the words reach the answer pressed, trimmed', () => {
  const { got, box, el } = draw();
  type(box.box, '  but only in muster\n');
  press(el, 'Choose B');
  eq(got, [['B', 'but only in muster']]);
});

test('answerBar: an empty box sends an empty text, and asks for nothing', () => {
  const { got, box, el } = draw();
  press(el, 'Choose A');
  type(box.box, '   ');
  press(el, 'Choose A');
  eq(got, [['A', ''], ['A', '']]);
});

test('answerBar: a press keeps the words, for a send that is refused', () => {
  const { drafts, box, el } = draw();
  type(box.box, 'keep me');
  press(el, 'Choose A');
  eq([box.box.value, drafts.get('note:DCSN1')], ['keep me', 'keep me']);
  drafts.take('note:DCSN1');
  eq(box.box.value, '', 'the caller empties it once the send succeeded');
});

test('answerBar: the box is above one row of the answers, the filled one as given', () => {
  const { box, el } = draw();
  eq([...el.children].map(c => c.className), ['kit-draft-box', 'kit-btns']);
  assert(box.el.getBoundingClientRect().bottom < el.querySelector('.kit-btns').getBoundingClientRect().top, 'above');
  const bs = [...el.querySelectorAll('button')];
  eq(bs.map(b => [b.textContent, b.classList.contains('fill'), b.disabled]), [['Choose A', true, false], ['Choose B', false, false], ['Skip', false, true]]);
  eq(new Set(bs.map(b => b.getBoundingClientRect().top)).size, 1, 'one row');
});
