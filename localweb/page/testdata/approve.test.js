import { test, eq, assert, fixture } from './harness.js';
import { approveButton } from '/_kit/approve.js';
import { createDrafts } from '/_kit/drafts.js';

test('approveButton: held, a click does nothing and the agent\'s line shows under it', () => {
  let ran = 0;
  const a = approveButton({ label: 'Approve this look', run: () => { ran++; }, held: { line: 'Redrawing the bar with the next check time' } });
  fixture().append(a.el);
  const b = a.el.querySelector('button.kit-btn.fill');
  eq(b.textContent, 'Approve this look');
  assert(b.disabled, 'disabled while held');
  eq(b.getAttribute('aria-disabled'), 'true');
  b.click();
  eq(ran, 0);
  eq(a.el.querySelector('p.kit-msg-line').textContent,
    'working: Redrawing the bar with the next check time');
  a.set({ line: '' });
  eq(a.el.querySelector('p.kit-msg-line').textContent, 'working');
});

test('approveButton: set(null) makes it live and removes the line', () => {
  let ran = 0;
  const a = approveButton({ label: 'Sign off', run: () => { ran++; }, held: { line: 'Checking the build' } });
  fixture().append(a.el);
  a.set(null);
  const b = a.el.querySelector('button');
  assert(!b.disabled, 'live again');
  assert(!b.hasAttribute('aria-disabled'), 'no aria-disabled when live');
  assert(!a.el.querySelector('.kit-msg-line'), 'the line is gone');
  b.click();
  eq(ran, 1);
});

test('approveButton: with the box beside it, the press takes the words; without one, none', () => {
  const got = [];
  const { el, box } = createDrafts().box('note:SPEC1', 'Goes with your answer');
  const a = approveButton({ label: 'Approve', run: (...args) => got.push(args), box: { el, box } });
  const plain = approveButton({ label: 'Approve', run: (...args) => got.push(args) });
  fixture().append(el, a.el, plain.el);
  box.value = ' read it twice ';
  a.el.querySelector('button').click();
  plain.el.querySelector('button').click();
  eq(got, [['read it twice'], []]);
  eq(box.value, ' read it twice ', 'the caller empties it');
});
