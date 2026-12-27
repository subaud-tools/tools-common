import { test, eq, assert, fixture } from './harness.js';
import { copyBox } from '/_kit/dom.js';

const CMD = 'pbcopy < ~/.aws/config';
const LONG = 'aws configure sso --profile subaud-administrator-access --region us-east-1 --sso-start-url https://subaud.awsapps.com/start';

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
    getSelection().removeAllRanges();
  }
}

const settle = () => new Promise(r => setTimeout(r, 0));
const wait = ms => new Promise(r => setTimeout(r, ms));
const parts = el => ({ code: el.querySelector('code'), btn: el.querySelector('button') });

test('copyBox: the command whole in a code, then a Copy button named by its own words', () => {
  const el = copyBox({ text: CMD });
  fixture().append(el);
  const { code, btn } = parts(el);
  eq(el.className, 'kit-copy');
  eq(code.textContent, CMD);
  eq([btn.type, btn.className, btn.textContent, btn.hasAttribute('aria-label')], ['button', 'kit-btn', 'Copy', false]);
  eq(parts(copyBox({ text: CMD, fill: true })).btn.className, 'kit-btn fill', 'filled when asked');
  eq(getComputedStyle(code).fontFamily, getComputedStyle(document.documentElement).getPropertyValue('--kit-mono').trim(), 'the mono face');
  assert(document.getElementById(btn.getAttribute('aria-describedby')) === code, 'described by the command');
});

test('copyBox: label, when given, describes the button instead, hidden from sight', () => {
  const el = copyBox({ text: CMD, label: 'the AWS config command' });
  fixture().append(el);
  const d = document.getElementById(parts(el).btn.getAttribute('aria-describedby'));
  eq([d.textContent, d.className], ['the AWS config command', 'kit-label-hidden']);
  eq(parts(el).btn.textContent, 'Copy');
});

test('copyBox: a polite live region says Copied once copied, and nothing before or after', async () => {
  await clipboard(false, async () => {
    const el = copyBox({ text: CMD });
    fixture().append(el);
    const live = el.querySelector('[aria-live]');
    assert(live, 'a live region');
    eq([live.getAttribute('aria-live'), live.getAttribute('role'), live.className, live.textContent], ['polite', 'status', 'kit-label-hidden', '']);
    parts(el).btn.click();
    await settle();
    eq(live.textContent, 'Copied');
    await wait(2200);
    eq(live.textContent, '');
  });
});

test('copyBox: a long command wraps inside the box rather than hiding', () => {
  const fx = fixture();
  fx.style.width = '390px';
  try {
    const el = copyBox({ text: LONG });
    fx.append(el);
    const { code, btn } = parts(el);
    eq(code.textContent, LONG);
    assert(code.scrollWidth <= code.clientWidth, `no hidden overflow: ${code.scrollWidth} > ${code.clientWidth}`);
    assert(el.getBoundingClientRect().right <= fx.getBoundingClientRect().right + 0.5, 'the box stays inside');
    assert(btn.getBoundingClientRect().right <= el.getBoundingClientRect().right, 'the button stays inside');
    assert(code.getBoundingClientRect().height > btn.getBoundingClientRect().height, 'it wrapped onto more lines');
  } finally {
    fx.style.width = '';
  }
});

test('copyBox: a two-line command shows on two lines, its break kept', () => {
  const el = copyBox({ text: 'cd ~/tools\njust verify' });
  fixture().append(el);
  const { code } = parts(el);
  const one = copyBox({ text: 'cd ~/tools' });
  fixture().append(el, one);
  const h1 = parts(one).code.getBoundingClientRect().height, h2 = code.getBoundingClientRect().height;
  assert(Math.abs(h2 - 2 * h1) < 1, `two lines: ${h2} against one line's ${h1}`);
  eq(code.textContent, 'cd ~/tools\njust verify');
});

test('copyBox: Copy writes the command to the clipboard and reads ✓ Copied', async () => {
  await clipboard(false, async wrote => {
    const el = copyBox({ text: CMD });
    fixture().append(el);
    parts(el).btn.click();
    await settle();
    eq(wrote, [CMD]);
    eq(parts(el).btn.textContent, '✓ Copied');
    assert(el.classList.contains('done'), 'the box is done');
  });
});

test('copyBox: the label goes back to Copy after two seconds', async () => {
  await clipboard(false, async () => {
    const el = copyBox({ text: CMD });
    fixture().append(el);
    parts(el).btn.click();
    await settle();
    await wait(1800);
    eq(parts(el).btn.textContent, '✓ Copied', 'still copied before two seconds');
    await wait(400);
    eq(parts(el).btn.textContent, 'Copy');
    assert(!el.classList.contains('done'), 'no longer done');
  });
});

test('copyBox: a refused clipboard selects the command instead', async () => {
  await clipboard(true, async wrote => {
    const el = copyBox({ text: CMD });
    fixture().append(el);
    parts(el).btn.click();
    await settle();
    eq(wrote, []);
    eq(getSelection().toString(), CMD);
    eq(parts(el).btn.textContent, 'Copy');
    assert(!el.classList.contains('done'), 'not done');
  });
});

test('copyBox: with no clipboard at all it selects the command', async () => {
  const had = Object.getOwnPropertyDescriptor(Navigator.prototype, 'clipboard');
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined });
  try {
    const el = copyBox({ text: CMD });
    fixture().append(el);
    parts(el).btn.click();
    await settle();
    eq(getSelection().toString(), CMD);
  } finally {
    delete navigator.clipboard;
    getSelection().removeAllRanges();
    assert(had, 'Navigator has its own clipboard back');
  }
});
