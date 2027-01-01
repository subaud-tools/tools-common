import { test, eq, assert, fixture } from './harness.js';
import { band, bar } from '/_kit/dom.js';

// The bar folds whenever its parts don't fit its line: the layout starter's
// item page (served with the kit at /_kit/layout/) in a window of each width,
// its drawn bar swapped for the kit's own bar() with every part in it. The ⋯
// shows at every width, holding the live pill, Guide and theme; folding puts
// the status in it too. The also-open stays on the bar.

const sleep = ms => new Promise(r => setTimeout(r, ms));

const fullBar = () => {
  const b = bar({
    brand: { name: 'diazo', href: '/' },
    lists: [{ label: 'Plans', href: '/' }, { label: 'Later', href: '/?later' }],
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
const TRAY = b => [b.el.querySelector('.kit-live'), b.guideControl];
const status = b => b.el.querySelector('.kit-status') || b.el.querySelector('.kit-bar-tray .kit-status');
// need: the bar's width with every part on its line unfolded, on this
// machine's fonts
const needOf = b => {
  const fold = b.el.hasAttribute('data-fold');
  b.el.removeAttribute('data-fold');
  b.el.style.width = 'max-content';
  const need = Math.ceil(b.el.getBoundingClientRect().width);
  b.el.style.width = '';
  b.el.toggleAttribute('data-fold', fold);
  return need;
};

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
  assert(shown(b.moreControl), `${w}: the ⋯ shows`);
  assert(shown(b.el.querySelector('.kit-also')), `${w}: the also-open is on the bar`);
  for (const n of TRAY(b)) assert(!shown(n), `${w}: ${n.className} is in the ⋯, not on the bar`);
  eq(shown(status(b)), !folded, `${w}: the status is ${folded ? 'in the ⋯' : 'on the bar'}`);
  return folded;
}

for (const w of [1655, 1280, 1180, 1032, 390]) {
  test(`bar fold: the item page at ${w}px: one 52px line, nothing past the edge, the status in the ⋯ exactly when folded`, async () => {
    const { doc, b } = await itemPage(w);
    try {
      const folded = laidOut(doc, b, w);
      if (w >= 1280) eq(folded, false, 'nothing is folded where it all fits');
      if (w === 390) eq(folded, true, 'the long status folds on a phone');
    } finally { fixture().replaceChildren(); }
  });
}

test('bar fold: resizing narrow → wide → narrow changes the fold once each way', async () => {
  const { doc, b } = await itemPage(1655);
  try {
    const need = needOf(b);
    const narrow = need - 40, wide = need + 40;
    assert(narrow > 640, `the fold point is above a phone's width (${need})`);
    await resize(doc, narrow);
    assert(laidOut(doc, b, narrow), `folded at ${narrow}`);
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
    await resize(doc, wide);
    eq(changes.length, 1, 'one change growing');
    eq(laidOut(doc, b, wide), false, `unfolded at ${wide}`);
    await resize(doc, narrow);
    eq(changes.length, 2, 'one change shrinking');
    eq(laidOut(doc, b, narrow), true, `folded again at ${narrow}`);
    mo.disconnect();
  } finally { fixture().replaceChildren(); }
});

for (const phone of [false, true]) {
  test(`bar fold: the ⋯ open on a folded bar${phone ? ' on a phone' : ''}, the window widened to 1655: the tray closes and the status is back on the bar`, async () => {
    const { doc, b } = await itemPage(1655);
    try {
      const from = phone ? 390 : needOf(b) - 40;
      await resize(doc, from);
      assert(laidOut(doc, b, from), `folded at ${from}`);
      const tray = b.el.querySelector('.kit-bar-tray');
      b.moreControl.click();
      await sleep(50);
      assert(!tray.hidden, 'the tray opened');
      for (const n of [status(b), ...TRAY(b)]) assert(tray.contains(n), `${n.className} is in the tray`);
      await resize(doc, 1655);
      assert(tray.hidden, 'the tray closed');
      eq(b.moreControl.getAttribute('aria-expanded'), 'false', 'the ⋯ says closed');
      eq(b.el.hasAttribute('data-fold'), false, 'unfolded at 1655');
      for (const n of [status(b), ...TRAY(b)]) assert(!tray.contains(n) && b.el.contains(n), `${n.className} is back in its place`);
      eq(laidOut(doc, b, 1655), false, 'laid out unfolded at 1655');
    } finally { fixture().replaceChildren(); }
  });
}

test('bar fold: the ⋯ open on an unfolded bar stays open as the window grows', async () => {
  const { doc, b } = await itemPage(1655);
  try {
    eq(laidOut(doc, b, 1655), false, 'unfolded at 1655');
    const tray = b.el.querySelector('.kit-bar-tray');
    b.moreControl.click();
    await sleep(50);
    assert(!tray.hidden, 'the tray opened');
    assert(!tray.contains(status(b)), 'the status stays on the bar');
    await resize(doc, 1700);
    assert(!tray.hidden, 'the tray is still open');
    for (const n of TRAY(b)) assert(tray.contains(n), `${n.className} is still in the tray`);
    b.moreControl.click();
  } finally { fixture().replaceChildren(); }
});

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

test('bar fold: sections that don\'t fit become one button that lists them all, back once they fit', async () => {
  const { doc, b: old } = await itemPage(390);
  try {
    const went = [];
    const names = ['Layers', 'Workspaces', 'Versions', 'Update', 'Doctor'];
    const b = bar({ brand: { name: 'kempt', href: '/' }, active: 'layers', onSection: id => went.push(id),
      sections: names.map(label => ({ id: label.toLowerCase(), label })), primary: { label: 'Update 4', run() {} } });
    old.el.replaceWith(b.el);
    await sleep(50);
    const pick = b.el.querySelector('.kit-bar-section-pick');
    const buttons = b.el.querySelector('.kit-bar-sections');
    assert(!shown(buttons.firstChild) && shown(pick), 'one button');
    const btn = pick.querySelector('button');
    eq(btn.textContent, 'Layers ▾');
    for (const n of [btn, b.moreControl, b.el.querySelector('.kit-primary')]) assert(n.getBoundingClientRect().right <= 390, `${n.textContent} is in the window`);
    b.setCount('doctor', 2);
    pick.querySelector('button').click();
    const items = [...pick.querySelectorAll('[role="menuitem"]')];
    eq(items.map(i => i.textContent), ['Layers', 'Workspaces', 'Versions', 'Update', 'Doctor2']);
    eq(items[0].getAttribute('aria-current'), 'page');
    items[3].click();
    eq(went, ['update']);
    b.setSection('update');
    eq(pick.querySelector('button').textContent, 'Update ▾');
    await resize(doc, 1280);
    assert(shown(buttons.firstChild) && !shown(pick), 'all of them again');
  } finally { fixture().replaceChildren(); }
});

test('band: what is beside the title goes on a line of its own where the line would cut it to a few letters', async () => {
  const { doc } = await itemPage(390);
  try {
    const sub = Object.assign(doc.createElement('span'), { className: 'kit-pill', textContent: 'this device · 6 layers in all' });
    const btn = t => Object.assign(doc.createElement('button'), { className: 'kit-btn', textContent: t });
    const b = band({ title: 'Layers', beside: [sub], end: [btn('Ask an agent')], search: { placeholder: 'Find' }, under: [btn('All')] });
    doc.querySelector('.kit-band').replaceWith(b.el);
    await sleep(50);
    const title = b.el.querySelector('.kit-band-title');
    assert(sub.getBoundingClientRect().top >= title.getBoundingClientRect().bottom - 1, 'under the title');
    assert(sub.scrollWidth <= sub.clientWidth + 1, 'whole');
    const r = b.el.getBoundingClientRect();
    eq(r.height, 104);
    for (const n of b.el.querySelectorAll('button')) assert(n.getBoundingClientRect().bottom <= r.bottom, 'inside the band');
    await resize(doc, 1280);
    assert(sub.parentNode === title.parentNode && title.nextElementSibling === sub, 'back beside it');
  } finally { fixture().replaceChildren(); }
});

test('bar fold: a long primary on a phone leaves the section its name, or shows its short words', async () => {
  const { doc, b: old } = await itemPage(390);
  try {
    const b = bar({ brand: { name: 'kempt', href: '/' }, active: 'layers', sections: ['Layers', 'Workspaces', 'Versions', 'Update'].map(label => ({ id: label.toLowerCase(), label })),
      primary: { label: 'Save 4 changes to your layer', run() {} } });
    old.el.replaceWith(b.el);
    await sleep(50);
    const pick = b.el.querySelector('.kit-bar-section-pick'), primary = b.el.querySelector('.kit-primary');
    assert(pick.getBoundingClientRect().width >= 56 && primary.getBoundingClientRect().right <= 390, `${pick.getBoundingClientRect().width}, ${primary.getBoundingClientRect().right}`);
    b.setPrimary({ label: 'Save 4 changes to your layer', short: 'Save 4', run() {} });
    await sleep(50);
    const name = pick.querySelector('.kit-ctl > span');
    assert(name.scrollWidth <= name.clientWidth, 'the whole name');
    eq(primary.innerText, 'Save 4');
  } finally { fixture().replaceChildren(); }
});

test('band: one fold entry and no menu ends the line at the band\'s own edge', async () => {
  const { doc } = await itemPage(1280);
  try {
    const btn = Object.assign(doc.createElement('button'), { className: 'kit-btn', textContent: 'History' });
    const b = band({ title: 'Doc', fold: [{ node: btn, at: 'end', item: { label: 'History', run() {} } }] });
    doc.querySelector('.kit-band').replaceWith(b.el);
    await sleep(50);
    eq(Math.round(b.el.getBoundingClientRect().right - btn.getBoundingClientRect().right), 24);
  } finally { fixture().replaceChildren(); }
});

const withWays = b => b.setPrimary({ label: 'Save and update · 1', short: 'Update · 1', run() {},
  more: [{ label: 'Save only', detail: 'Keep your change in your setup. Update this device later', run() {} }] });

test('bar fold: the ▾ is joined to the primary at 1280 and 390', async () => {
  for (const w of [1280, 390]) {
    const { doc, b } = await itemPage(w);
    try {
      withWays(b);
      await sleep(50);
      const p = b.el.querySelector('.kit-primary').getBoundingClientRect();
      const m = b.el.querySelector('.kit-primary-more').getBoundingClientRect();
      assert(Math.abs(m.left - p.right) <= 0.5, `${w}: no gap (${p.right}, ${m.left})`);
      eq([m.top, m.height], [p.top, p.height], `${w}: one height`);
      const edge = b.el.getBoundingClientRect().right;
      for (const n of b.el.children) assert(n.getBoundingClientRect().right <= edge + 0.5, `${w}: ${n.className} is in the bar`);
    } finally { fixture().replaceChildren(); }
  }
});

test('bar fold: the primary\'s open menu stays in the window at 390', async () => {
  const { b } = await itemPage(390);
  try {
    withWays(b);
    await sleep(50);
    b.el.querySelector('.kit-primary-more').click();
    await sleep(50);
    const r = b.el.querySelector('.kit-primary-ways .kit-row-pop').getBoundingClientRect();
    assert(r.width > 0 && r.right <= 382 && r.left >= 8, `${r.left} to ${r.right}`);
  } finally { fixture().replaceChildren(); }
});

// A tool's page beside the terminal in cast's split page (framedbar.html): its
// bar is its sections and its main button.
const FIVE = ['Configured', 'Layers', 'Versions', 'Update', 'Doctor'];
async function framedPage(w, sections, primary = '') {
  const win = document.createElement('iframe');
  win.style.cssText = `width:${w}px; height:300px; border:0; display:block`;
  win.src = '/framedbar.html?' + new URLSearchParams({ guide: 'data:application/json,{}', sections, primary });
  fixture().append(win);
  const end = Date.now() + 3000;
  while (!win.contentWindow?.barDone) {
    assert(Date.now() < end, 'the framed bar never drew');
    await sleep(20);
  }
  await sleep(50);
  return { doc: win.contentDocument, b: win.contentWindow.bar };
}
const PARTS = { brand: '.kit-brand', status: '.kit-status', live: '.kit-live', guide: '.kit-guide-btn', more: '.kit-bar-more',
  sections: '.kit-bar-sections button', pick: '.kit-bar-section-pick', primary: '.kit-primary', ways: '.kit-primary-more' };
const showing = b => Object.keys(PARTS).filter(k => { const n = b.el.querySelector(PARTS[k]); return n && shown(n); });

for (const [w, as] of [[760, 'sections'], [420, 'pick']]) {
  test(`bar fold: framed at ${w}px: ${as === 'pick' ? 'the sections\' one menu' : 'the sections'} and the main button with its ▾, at the bar's end, and nothing else`, async () => {
    const { b } = await framedPage(w, FIVE, 'Update all');
    try {
      eq(showing(b), [as, 'primary', 'ways']);
      const box = b.el.getBoundingClientRect();
      const [p, m, s] = [PARTS.primary, PARTS.ways, PARTS[as]].map(q => b.el.querySelector(q).getBoundingClientRect());
      assert(Math.abs(m.left - p.right) <= 0.5, `the ▾ is joined (${p.right}, ${m.left})`);
      assert(s.right < p.left, `the button is after the sections (${s.right}, ${p.left})`);
      eq(box.right - m.right, parseFloat(getComputedStyle(b.el).paddingRight), 'it ends at the bar\'s own edge');
      eq(box.height, 52, 'one line');
    } finally { fixture().replaceChildren(); }
  });
}

test('bar fold: framed with no main button the bar is its sections, a row for as long as they fit; with one section it is hidden, main button or not', async () => {
  const { doc, b } = await framedPage(600, FIVE);
  try {
    eq(showing(b), ['sections']);
    const last = [...b.el.querySelectorAll(PARTS.sections)].at(-1).getBoundingClientRect().right;
    const need = Math.ceil(last + parseFloat(getComputedStyle(b.el).paddingRight));
    assert(need < 600, `a phone's width, as it was measured at (${need})`);
    await resize(doc, need);
    eq(showing(b), ['sections'], `a row at ${need}, where they just fit`);
  } finally { fixture().replaceChildren(); }
  const one = await framedPage(760, ['Update'], 'Update all');
  try {
    assert(one.b.el.hidden && one.b.el.getBoundingClientRect().height === 0, 'one section: no bar');
  } finally { fixture().replaceChildren(); }
});

test('bar: the needs-you count fits without a long tail of empty space', async () => {
  const { b } = await itemPage(1280);
  const words = b.el.querySelector('.kit-also-text');
  const spare = words.parentElement.getBoundingClientRect().right - words.getBoundingClientRect().right;
  assert(words.scrollWidth <= words.clientWidth && spare <= 18, `${spare}px after ${words.textContent}`);
});
