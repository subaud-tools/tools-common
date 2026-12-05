import { test, eq, assert, fixture } from './harness.js';
import { approveButton } from '/_kit/approve.js';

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
    'Approve this look waits while the agent works on your note: Redrawing the bar with the next check time. You can still add a note.');
  a.set({ line: '' });
  eq(a.el.querySelector('p.kit-msg-line').textContent, 'Approve this look waits while the agent works on your note. You can still add a note.');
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
