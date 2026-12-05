import { test, eq, assert, fixture } from './harness.js';

// mockup.js is a classic script a mockup inlines: each test draws a page in
// its own iframe (srcdoc, so it is framed as in diazo) at a given width, with
// the kit's stylesheet and mockup.js and nothing else, and reads it there.

const STEPS = `
<section data-step="open" data-title="Open the plan" data-where="Your device" data-say="Or say: open it">
  <div class="kit-app"><header class="kit-bar"><span class="kit-brand">tool</span><span class="kit-sp"></span><button class="kit-ctl" type="button" data-go="sent">Send</button></header>
  <main class="kit-read kit-col kit-mid"><section class="kit-card">The first step</section></main></div>
</section>
<section data-step="move" data-title="Press Move">
  <div class="kit-app"><header class="kit-bar"><span class="kit-brand">tool</span></header>
  <main class="kit-read kit-col kit-mid"><section class="kit-card"><button type="button" data-go="open"><span>Back to the start</span></button></section></main></div>
</section>
<section data-step="sent" data-title="It's on its way, a title long enough to crowd a phone's bar" data-where="timewalk on billet, a long place name">
  <div class="kit-app"><header class="kit-bar"><span class="kit-brand">tool</span></header>
  <main class="kit-read kit-col kit-mid"><section class="kit-card">The last step</section></main></div>
</section>`;

const APP = `<div class="kit-app"><header class="kit-bar"><span class="kit-brand">tool</span></header>
  <aside class="kit-list kit-col kit-left-col"><button class="kit-col-toggle" type="button">‹</button><div class="kit-col-body">left</div></aside>
  <main class="kit-read kit-col kit-mid"><section class="kit-card">middle</section></main>
  <aside class="kit-rail kit-col kit-right-col"><button class="kit-col-toggle" type="button">›</button><div class="kit-col-body">right</div></aside></div>`;

// (not requestAnimationFrame: under the runner's virtual time it never fires)
const frames = () => new Promise(r => setTimeout(r, 50));

// page draws body in an iframe width wide, the address's hash set to hash
// before mockup.js runs, and returns its window, every message it posted to
// this page, and the errors and console errors it raised.
async function page(body, { width = 1280, height = 700, hash = '' } = {}) {
  const f = document.createElement('iframe');
  f.style.cssText = `width:${width}px;height:${height}px;border:0;display:block`;
  const posted = [];
  const listen = e => { if (e.source === f.contentWindow) posted.push(e.data); };
  addEventListener('message', listen);
  const pre = `window.errs=[];addEventListener('error',function(e){errs.push(String(e.message))});` +
    `var ce=console.error;console.error=function(){errs.push([].join.call(arguments,' '));ce.apply(console,arguments)};` +
    (hash ? `history.replaceState(null,'',location.href.split('#')[0]+'${hash}');` : '');
  f.srcdoc = `<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="/_kit/kit.css"><script>${pre}</script>` +
    `<body>${body}<script src="/_kit/mockup.js"></script></body>`;
  const loaded = new Promise(r => { f.onload = r; });
  fixture().append(f);
  await loaded;
  await frames();
  removeEventListener('message', listen);
  const w = f.contentWindow;
  return { f, w, d: w.document, posted, errs: w.errs };
}

const shown = d => [...d.querySelectorAll('section[data-step]')]
  .filter(s => getComputedStyle(s).display !== 'none').map(s => s.dataset.step);
const bar = d => d.querySelector('.kit-walk');
const btn = (d, text) => [...bar(d).querySelectorAll('button')].find(b => b.textContent.includes(text));

test('mockup: a page with no data-step sections gets no bar', async () => {
  const { d, errs } = await page(APP);
  eq(d.querySelectorAll('.kit-walk').length, 0);
  eq(errs, []);
});

test('mockup: one section shows at a time, the first to start', async () => {
  const { d, errs } = await page(STEPS);
  eq(shown(d), ['open']);
  assert(bar(d), 'the bar is drawn');
  assert(bar(d).parentElement === d.body && d.body.lastElementChild === bar(d), 'at the bottom of body');
  eq(getComputedStyle(bar(d)).position, 'fixed');
  eq(errs, []);
});

test('mockup: the bar holds its label, Back, the picker, the where pill, Next and the say line', async () => {
  const { d } = await page(STEPS);
  const b = bar(d);
  assert(b.textContent.includes('Mockup walkthrough:'), 'the label');
  const sel = b.querySelector('select');
  eq([...sel.options].map(o => o.textContent), ['1 of 3 · Open the plan', '2 of 3 · Press Move', `3 of 3 · It's on its way, a title long enough to crowd a phone's bar`]);
  eq(b.querySelector('.kit-walk-where').textContent, 'Your device');
  eq(b.querySelector('.kit-walk-say').textContent, 'Or say: open it');
  assert(btn(d, 'Back').disabled, 'Back disabled on the first step');
  assert(!btn(d, 'Next').disabled, 'Next enabled');
});

test('mockup: Next and Back step, disabling at the ends, the where and say hidden when empty', async () => {
  const { d } = await page(STEPS);
  btn(d, 'Next').click();
  eq(shown(d), ['move']);
  eq(bar(d).querySelector('select').value, '1');
  assert(bar(d).querySelector('.kit-walk-where').hidden, 'no where on step 2');
  assert(bar(d).querySelector('.kit-walk-say').hidden, 'no say on step 2');
  btn(d, 'Next').click();
  eq(shown(d), ['sent']);
  assert(btn(d, 'Next').disabled && !btn(d, 'Back').disabled, 'Next disabled at the end');
  assert(!bar(d).querySelector('.kit-walk-where').hidden, 'where back on step 3');
  btn(d, 'Back').click();
  eq(shown(d), ['move']);
});

// A step that draws the kit's confirm sheet draws its backdrop, which covers
// the window: the bar is mockup chrome and stays above it, so Next still works.
test('mockup: Next works on a step that shows a sheet over its backdrop', async () => {
  const { d, w } = await page(`
<section data-step="ask" data-title="Delete asks"><div class="kit-card">rows</div>
  <div class="kit-backdrop"></div>
  <div class="kit-float kit-sheet" role="dialog"><p class="kit-sheet-head">Delete 2 profiles?</p></div>
</section>
<section data-step="done" data-title="Deleted"><div class="kit-card">gone</div></section>`);
  const r = btn(d, 'Next').getBoundingClientRect();
  const hit = d.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
  eq(hit && hit.className, 'kit-walk-next');
  hit.dispatchEvent(new w.MouseEvent('click', { bubbles: true }));
  eq(shown(d), ['done']);
});

test('mockup: the picker jumps to the step it names', async () => {
  const { d, w } = await page(STEPS);
  const sel = bar(d).querySelector('select');
  sel.value = '2';
  sel.dispatchEvent(new w.Event('change', { bubbles: true }));
  eq(shown(d), ['sent']);
});

test('mockup: a press on data-go, or on something inside one, shows its step', async () => {
  const { d } = await page(STEPS);
  d.querySelector('[data-go="sent"]').click();
  eq(shown(d), ['sent']);
  btn(d, 'Back').click();
  d.querySelector('[data-go="open"] span').click();
  eq(shown(d), ['open']);
});

test('mockup: data-go is outlined dashed on a walkthrough page only', async () => {
  const { d } = await page(STEPS);
  const s = getComputedStyle(d.querySelector('[data-go="sent"]'));
  eq(s.outlineStyle, 'dashed');
  const plain = await page(`<button type="button" data-go="x">x</button>`);
  eq(getComputedStyle(plain.d.querySelector('[data-go]')).outlineStyle, 'none');
});

test('mockup: #step= opens on its step, and the hash follows the shown step', async () => {
  const { d, w } = await page(STEPS, { hash: '#step=move' });
  eq(shown(d), ['move']);
  btn(d, 'Next').click();
  eq(w.location.hash, '#step=sent');
  const other = await page(STEPS, { hash: '#step=nope' });
  eq(shown(other.d), ['open']);
  eq(other.w.location.hash, '#step=open');
  const bad = await page(STEPS, { hash: '#step=100%' });
  eq(shown(bad.d), ['open']);
  eq(bad.errs, []);
});

test('mockup: each shown step posts kit:walk-step to the parent', async () => {
  const { d, w, posted } = await page(STEPS);
  eq(posted, [{ type: 'kit:walk-step', id: 'open', title: 'Open the plan', n: 1, of: 3 }]);
  const more = [];
  const listen = e => { if (e.source === w) more.push(e.data); };
  addEventListener('message', listen);
  btn(d, 'Next').click();
  d.querySelector('[data-go="open"]').click();
  await new Promise(r => setTimeout(r, 20));
  removeEventListener('message', listen);
  eq(more, [
    { type: 'kit:walk-step', id: 'move', title: 'Press Move', n: 2, of: 3 },
    { type: 'kit:walk-step', id: 'open', title: 'Open the plan', n: 1, of: 3 },
  ]);
});

test('mockup: kit-narrow at 390 wide, kit-two at 1280, neither at 1400, following a resize', async () => {
  const phone = await page(APP, { width: 390 });
  const a = phone.d.querySelector('.kit-app');
  eq([a.classList.contains('kit-narrow'), a.classList.contains('kit-two')], [true, false]);
  const tablet = await page(APP, { width: 1280 });
  const t = tablet.d.querySelector('.kit-app');
  eq([t.classList.contains('kit-narrow'), t.classList.contains('kit-two'), t.classList.contains('kit-two-right')], [false, true, true]);
  const wide = await page(APP, { width: 1400 });
  const x = wide.d.querySelector('.kit-app');
  eq([x.classList.contains('kit-narrow'), x.classList.contains('kit-two')], [false, false]);
  wide.f.style.width = '390px';
  await frames();
  wide.w.dispatchEvent(new wide.w.Event('resize')); // the runner has no rendering steps to fire it
  assert(x.classList.contains('kit-narrow'), 'follows the window to narrow');
  eq([phone.errs, tablet.errs, wide.errs], [[], [], []]);
});

test('mockup: a front page (no right column) opens its left side in two columns', async () => {
  const { d } = await page(APP.replace(/<aside class="kit-rail[\s\S]*?<\/aside>/, ''), { width: 1280 });
  const a = d.querySelector('.kit-app');
  eq([a.classList.contains('kit-two-left'), a.classList.contains('kit-two-right')], [true, false]);
});

test('mockup: at 390 wide neither the bar nor the step overflow, the label hidden', async () => {
  const { d, w, errs } = await page(STEPS, { width: 390 });
  for (const step of ['open', 'move', 'sent']) {
    d.querySelector(`select`).value = String(['open', 'move', 'sent'].indexOf(step));
    d.querySelector('select').dispatchEvent(new w.Event('change', { bubbles: true }));
    await frames();
    eq(d.documentElement.scrollWidth, 390, `page width on ${step}`);
    const r = bar(d).getBoundingClientRect();
    assert(r.left >= 0 && r.right <= 390, `bar inside the window on ${step}: ${r.left}..${r.right}`);
    for (const el of bar(d).children) {
      if (el.hidden || getComputedStyle(el).display === 'none') continue;
      const e = el.getBoundingClientRect();
      assert(e.right <= 390.5, `${el.className || el.tagName} ends at ${e.right} on ${step}`);
    }
  }
  eq(getComputedStyle(bar(d).querySelector('.kit-walk-tag')).display, 'none');
  eq(errs, []);
});

test('mockup: each step clears the bar at its foot', async () => {
  const { d } = await page(STEPS, { width: 390 });
  const s = d.querySelector('section.kit-walk-on');
  const pad = parseFloat(getComputedStyle(s).paddingBottom);
  assert(pad >= bar(d).getBoundingClientRect().height, `padding ${pad} under a bar ${bar(d).getBoundingClientRect().height} high`);
});

// The starter's ?page=wizard, as a mockup author opens it: three steps, one
// shown at a time, each band 104px with the card 24px under it, at desktop
// and phone width with nothing scrolling sideways.
for (const width of [1280, 390]) {
  test(`mockup: the starter's wizard page at ${width}, three steps under one band`, async () => {
    const f = document.createElement('iframe');
    f.style.cssText = `width:${width}px;height:800px;border:0;display:block`;
    f.src = '/_kit/layout/?page=wizard';
    const loaded = new Promise(r => { f.onload = r; });
    fixture().append(f);
    await loaded;
    await frames();
    const d = f.contentDocument, w = f.contentWindow;
    eq(d.querySelectorAll('#item, #front, #walk').length, 0, 'only the wizard page');
    eq(shown(d), ['pick']);
    const ids = [...d.querySelectorAll('section[data-step]')].map(s => s.dataset.step);
    eq(ids.length, 3);
    for (const id of ids) {
      d.querySelector('select').value = String(ids.indexOf(id));
      d.querySelector('select').dispatchEvent(new w.Event('change', { bubbles: true }));
      await frames();
      const s = d.querySelector('section.kit-walk-on');
      const band = s.querySelector('.kit-band').getBoundingClientRect();
      eq(band.height, 104, `the band on ${id}`);
      eq(s.querySelector('.kit-wiz').getBoundingClientRect().top - band.bottom, 24, `the card under the band on ${id}`);
      eq(d.documentElement.scrollWidth, width, `nothing scrolls sideways on ${id}`);
      eq(s.querySelector('.kit-meta').textContent, `step ${ids.indexOf(id) + 1} of 3`);
    }
  });
}
