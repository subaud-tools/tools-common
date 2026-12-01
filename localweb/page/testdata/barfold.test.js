import { test, eq, assert, fixture } from './harness.js';
import { bar } from '/_kit/dom.js';

// The bar folds whenever its parts don't fit its line: the layout starter's
// item page (served with the kit at /_kit/layout/) in a window of each width,
// its drawn bar swapped for the kit's own bar() with every part in it.

const sleep = ms => new Promise(r => setTimeout(r, ms));

const fullBar = () => {
  const b = bar({
    brand: { name: 'diazo', href: '/' },
    sections: [{ id: 'plan', label: 'Plan' }, { id: 'record', label: 'Record', count: 12 }],
    active: 'plan',
    status: 'synced 2m ago · courts-macbook-pro · 3 sessions attached',
    primary: { label: 'Share', run() {} },
  });
  b.setElsewhere([
    { label: 'Shared store', tone: 'you', onClick() {} },
    { label: 'Top bar formatting check', onClick() {} },
    { label: 'Shared pipeline service', onClick() {} },
  ]);
  b.setLive('live');
  return b;
};

async function itemPage(w, style) {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:800px; border:0; display:block`;
  win.src = '/_kit/layout/?page=item';
  const loaded = new Promise(r => win.addEventListener('load', r, { once: true }));
  fixture().append(win);
  await loaded;
  await sleep(50);
  const doc = win.contentDocument;
  if (style) doc.head.append(Object.assign(doc.createElement('style'), { textContent: style }));
  const b = fullBar();
  doc.querySelector('.kit-bar').replaceWith(b.el);
  await sleep(50);
  return { doc, b };
}

// the test browser runs on virtual time and draws no frames, so the frame's
// new width is laid out but no ResizeObserver callback or resize event ever
// reaches the page (the harness drives Chrome with --dump-dom, no DevTools):
// fire the window's resize as the browser would. The bar's ResizeObserver
// and its window's resize call the same fit.
async function resize(doc, w) {
  doc.defaultView.frameElement.style.width = `${w}px`;
  await sleep(50);
  doc.defaultView.dispatchEvent(new Event('resize'));
  await sleep(50);
}

const shown = n => n.getBoundingClientRect().width > 0;
const MOVED = b => [b.el.querySelector('.kit-status'), b.el.querySelector('.kit-also'), b.el.querySelector('.kit-live'), b.guideControl, b.themeControl];

function laidOut(doc, b, w) {
  eq(b.el.getBoundingClientRect().height, 52, `${w}: the bar is 52px`);
  const edge = doc.documentElement.clientWidth;
  for (const n of b.el.querySelectorAll('*')) {
    // what a sideways-scrolling sections region holds is clipped to it
    if (n.parentElement?.closest('.kit-bar-sections')) continue;
    const r = n.getBoundingClientRect();
    if (!r.width) continue;
    assert(r.right <= edge + 0.5, `${w}: ${n.className || n.tagName} ends at ${r.right}, past ${edge}`);
  }
  // one line: a part squeezed onto two (the status wrapping) is no fit either
  const texts = doc.createTreeWalker(b.el, doc.defaultView.NodeFilter.SHOW_TEXT);
  for (let t; (t = texts.nextNode());) {
    const range = doc.createRange();
    range.selectNodeContents(t);
    const lines = new Set([...range.getClientRects()].map(r => Math.round(r.top)));
    assert(lines.size <= 1, `${w}: "${t.textContent}" is on one line (${lines.size})`);
  }
  const folded = b.el.hasAttribute('data-fold');
  eq(shown(b.moreControl), folded, `${w}: the ⋯ shows exactly when the bar is folded`);
  for (const n of MOVED(b)) eq(shown(n), !folded, `${w}: ${n.className} is ${folded ? 'in the ⋯' : 'on the bar'}`);
  return folded;
}

for (const w of [1655, 1280, 1180, 1032, 390]) {
  test(`bar fold: the item page at ${w}px: one 52px line, nothing past the edge, the ⋯ exactly when folded`, async () => {
    const { doc, b } = await itemPage(w);
    try {
      const folded = laidOut(doc, b, w);
      if (w === 1655) eq(folded, false, 'nothing is folded where it all fits');
    } finally { fixture().replaceChildren(); }
  });
}

test('bar fold: resizing 1180 → 1655 → 1180 changes the fold once each way', async () => {
  const { doc, b } = await itemPage(1180);
  try {
    assert(laidOut(doc, b, 1180), 'folded at 1180');
    // what the page sees once each check is done: the measure takes the fold
    // off and puts it back within the check, where nothing is drawn
    const changes = [];
    let was = true;
    const mo = new doc.defaultView.MutationObserver(() => {
      const now = b.el.hasAttribute('data-fold');
      if (now !== was) changes.push(now);
      was = now;
    });
    mo.observe(b.el, { attributes: true, attributeFilter: ['data-fold'] });
    await resize(doc, 1655);
    eq(changes.length, 1, 'one change growing');
    eq(laidOut(doc, b, 1655), false, 'unfolded at 1655');
    await resize(doc, 1180);
    eq(changes.length, 2, 'one change shrinking');
    eq(laidOut(doc, b, 1180), true, 'folded again at 1180');
    mo.disconnect();
  } finally { fixture().replaceChildren(); }
});

for (const from of [1180, 390]) {
  test(`bar fold: the ⋯ open at ${from}px, the window widened to 1655: the tray closes and every part is back on the bar`, async () => {
    const { doc, b } = await itemPage(from);
    try {
      assert(laidOut(doc, b, from), `folded at ${from}`);
      const tray = b.el.querySelector('.kit-bar-tray');
      b.moreControl.click();
      await sleep(50);
      assert(!tray.hidden, 'the tray opened');
      for (const n of MOVED(b)) assert(tray.contains(n), `${n.className} is in the tray`);
      await resize(doc, 1655);
      assert(tray.hidden, 'the tray closed');
      eq(b.moreControl.getAttribute('aria-expanded'), 'false', 'the ⋯ says closed');
      eq(b.el.hasAttribute('data-fold'), false, 'unfolded at 1655');
      for (const n of MOVED(b)) assert(!tray.contains(n) && b.el.contains(n), `${n.className} is back on the bar`);
      eq(laidOut(doc, b, 1655), false, 'laid out unfolded at 1655');
    } finally { fixture().replaceChildren(); }
  });
}

// A tool's own width-keyed rules resize bar parts (diazo's narrow bar): the
// fit is measured again at the new width, never kept from the old one.
// The widths come from the bar's own unfolded width on this machine, since
// fonts (and so the width) differ between machines.
test('bar fold: a part a narrow window draws narrower is measured again when the window grows', async () => {
  const { doc, b } = await itemPage(1655);
  try {
    eq(laidOut(doc, b, 1655), false, 'unfolded at 1655');
    b.el.style.width = 'max-content';
    const need = Math.ceil(b.el.getBoundingClientRect().width);
    b.el.style.width = '';
    const status = b.el.querySelector('.kit-status').getBoundingClientRect().width;
    assert(status > 200, `the status is wide enough to matter (${status}px)`);
    const wide = need - 5, narrowW = need - 60, cut = need - 10;
    doc.head.append(Object.assign(doc.createElement('style'), {
      textContent: `@media (width < ${cut}px) { .kit-bar .kit-status { max-width: 80px; overflow: hidden; white-space: nowrap } }`,
    }));
    await resize(doc, narrowW);
    eq(laidOut(doc, b, narrowW), false, `unfolded at ${narrowW}, its status drawn narrow`);
    await resize(doc, wide);
    eq(laidOut(doc, b, wide), true, `folded at ${wide}, where the status is whole and the parts no longer fit (need ${need})`);
    await resize(doc, narrowW);
    eq(laidOut(doc, b, narrowW), false, `unfolded again at ${narrowW}`);
  } finally { fixture().replaceChildren(); }
});
