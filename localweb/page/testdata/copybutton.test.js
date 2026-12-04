import { test, eq, assert, fixture } from './harness.js';
import { copyButton } from '/_kit/dom.js';

const PATH = '/srv/billet/shared/plans/2026-12-04-multiple-look-cards-per-plan';

// clipboard stands navigator.clipboard in for fn's run: writeText resolves,
// or rejects when refuse is set, and wrote keeps what it was given.
async function clipboard(refuse, fn) {
  const wrote = [];
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: async s => { if (refuse) throw new DOMException('denied', 'NotAllowedError'); wrote.push(s); } },
  });
  try {
    await fn(wrote);
  } finally {
    delete navigator.clipboard;
  }
}

const settle = () => new Promise(r => setTimeout(r, 0));
const wait = ms => new Promise(r => setTimeout(r, ms));
const btnOf = el => el;
// live is the one polite region every copyButton says Copied in, kept in the
// body (a button's own children are not read as a live region).
const live = () => document.querySelector('body > .kit-copy-live');

test('copyButton: an icon with no words, named by its label', () => {
  const el = copyButton({ text: PATH, label: 'Copy the folder path' });
  fixture().append(el);
  const btn = btnOf(el);
  eq([btn.tagName, btn.type, btn.className, btn.textContent], ['BUTTON', 'button', 'kit-copy-btn', '']);
  eq([btn.getAttribute('aria-label'), btn.title], ['Copy the folder path', 'Copy the folder path']);
  assert(btn.querySelector('svg[aria-hidden="true"]'), 'an inline icon hidden from screen readers');
  const r = btn.getBoundingClientRect();
  eq([Math.round(r.width), Math.round(r.height)], [24, 24], '24px square');
});

test('copyButton: label defaults to Copy', () => {
  const el = copyButton({ text: PATH });
  fixture().append(el);
  eq(btnOf(el).getAttribute('aria-label'), 'Copy');
});

test('copyButton: a press writes the text, shows done and says Copied, then clears', async () => {
  await clipboard(false, async wrote => {
    const el = copyButton({ text: PATH, label: 'Copy the folder path' });
    fixture().append(el);
    const btn = btnOf(el), before = btn.innerHTML;
        btn.click();
    await settle();
    eq(wrote, [PATH]);
    assert(btn.classList.contains('done'), 'done after the copy');
    assert(btn.innerHTML !== before, 'the check icon in place of the copy icon');
    eq(btn.textContent, '', 'still no words');
    eq(btn.getAttribute('aria-label'), 'Copy the folder path', 'keeps its name');
    const r = live();
    assert(r, 'a live region in the body');
    eq([r.getAttribute('aria-live'), r.getAttribute('role'), r.className, r.textContent], ['polite', 'status', 'kit-label-hidden kit-copy-live', 'Copied']);
    await wait(1700);
    assert(!btn.classList.contains('done'), 'no longer done');
    eq(btn.innerHTML, before, 'the copy icon back');
    eq(live().textContent, '');
  });
});

test('copyButton: a refused clipboard is not done', async () => {
  await clipboard(true, async wrote => {
    const el = copyButton({ text: PATH });
    fixture().append(el);
    btnOf(el).click();
    await settle();
    eq(wrote, []);
    assert(!btnOf(el).classList.contains('done'), 'not done');
    eq(live()?.textContent ?? '', '');
  });
});
