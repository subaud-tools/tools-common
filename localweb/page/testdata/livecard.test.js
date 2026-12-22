import { test, eq, assert, fixture, focusEl } from './harness.js';

// Each test draws the page in a window of its own (an iframe width wide, its
// media queries its own) from the kit's modules loaded there: the bar, then
// frame's three columns with the live card in the middle one, as a tool has it.
async function page(width, height = 800) {
  const f = document.createElement('iframe');
  f.style.cssText = `width:${width}px;height:${height}px;border:0;display:block`;
  f.srcdoc = `<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><body><div class="kit-app"></div>
    <script type="module">import * as kit from '/_kit/kit.js'; window.kit = kit;</script>`;
  fixture().append(f);
  const win = f.contentWindow;
  await until(() => win.kit, 'the kit loads');
  const { kit, document: doc } = win;
  const app = doc.querySelector('.kit-app');
  const cols = kit.frame({
    name: 'livetest',
    left: { panel: 'index', label: 'Index' }, centre: { label: 'The design' }, right: { panel: 'thread', label: 'Thread' },
  });
  app.append(kit.bar({ brand: { name: 'tool' }, guideUrl: 'data:application/json,{}' }).el, cols.left, cols.centre, cols.right);
  kit.narrowMode({ root: app, left: cols.left, right: cols.right });
  cols.foot(kit.sendBar({ count: '1 draft', sends: 1, discard() {}, send() {} }));
  return { win, doc, kit, centre: cols.centre };
}

async function until(ok, what) {
  for (let i = 0; i < 200; i++) {
    if (ok()) return;
    await new Promise(r => setTimeout(r, 20));
  }
  throw new Error(`never: ${what}`);
}

// card puts a live card in p's middle column: a switch at its start, a switch
// and the screen menu at its end, and a box to type in as what is live.
function card(p, o = {}) {
  const stage = p.doc.createElement('div');
  stage.innerHTML = '<input aria-label="Live">';
  const pick = (label, ...names) => p.kit.joinedSwitch({ label, choices: names.map(n => ({ value: n, label: n })) }).el;
  const c = p.kit.liveCard({
    title: 'Dot the cow', start: [pick('Options', 'Today', 'Bake sale', 'Pressed')],
    end: [pick('Use or change', 'Use', 'Change'), p.kit.screenPick().el], stage, ...o,
  });
  p.centre.prepend(c.el);
  return { ...c, card: c, stage, grow: c.el.querySelector('.kit-grow'), close: c.el.querySelector('.kit-live-close') };
}

const esc = (p, el) => el.dispatchEvent(new p.win.KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
const box = el => {
  const r = el.getBoundingClientRect();
  return [r.left, r.top, r.width, r.height];
};

test('liveCard: going full and back never reloads an iframe in the stage', async () => {
  const p = await page(1280);
  p.win.loads = 0;
  const holder = p.doc.createElement('div');
  holder.innerHTML = '<iframe srcdoc="<input><script>parent.loads++</script>"></iframe>';
  const heard = [];
  const c = card(p, { stage: holder, onFull: on => heard.push(on) });
  const inner = () => holder.firstChild.contentDocument.querySelector('input');
  await until(() => p.win.loads === 1 && inner(), 'the page in the stage loads');
  inner().value = 'typed';
  c.grow.click();
  await new Promise(r => setTimeout(r, 200));
  eq([c.card.full, p.win.loads, inner().value], [true, 1, 'typed'], 'full');
  c.close.click();
  await new Promise(r => setTimeout(r, 200));
  eq([c.card.full, p.win.loads, inner().value], [false, 1, 'typed'], 'and back');
  eq(heard, [true, false]);
});

for (const [w, h] of [[1280, 800], [390, 844]]) {
  test(`liveCard: inside frame, full covers the whole window at ${w}`, async () => {
    const p = await page(w, h);
    const c = card(p);
    c.card.setFull(true);
    eq(box(c.el), [0, 0, w, h]);
    // In front everywhere: over the bar, both side columns and the send bar.
    for (const [x, y] of [[4, 4], [w - 4, 4], [4, h / 2], [w - 4, h / 2], [w / 2, h - 4]]) {
      assert(c.el.contains(p.doc.elementFromPoint(x, y)), `the card is in front at ${x},${y}`);
    }
    const s = c.stage.parentElement.getBoundingClientRect();
    assert(s.height > h - 130 && s.bottom <= h, `the stage takes the room under the row (${s.top} to ${s.bottom})`);
  });
}

test('liveCard: Esc leaves full, but not when a note box in front used it', async () => {
  const p = await page(1280);
  const c = card(p);
  c.card.setFull(true);
  const note = p.doc.createElement('div');
  note.className = 'kit-float';
  note.innerHTML = '<textarea></textarea>';
  p.doc.body.append(note);
  const uses = e => e.preventDefault();
  note.addEventListener('keydown', uses);
  esc(p, note.firstChild);
  eq(c.card.full, true, 'the note box used it');
  note.remove();
  esc(p, c.close);
  eq(c.card.full, false);
});

test('liveCard: focus moves to Close, stays inside, and returns to ⤢', async () => {
  const p = await page(1280);
  const c = card(p);
  const at = () => p.doc.activeElement;
  c.grow.click();
  assert(at() === c.close, 'on Close');
  const [before, after] = c.el.querySelectorAll('.kit-live-guard');
  // Tab past the last control lands on the guard after it, Shift-Tab past the
  // first on the guard before it (a real Tab can't be sent from a page).
  focusEl(after);
  assert(at() === c.el.querySelector('.kit-switch button'), 'past the last: the first control');
  focusEl(before);
  assert(at() === c.stage.querySelector('input'), 'past the first: the last control');
  focusEl(p.doc.querySelector('.kit-col-toggle'));
  assert(at() === c.close, 'behind the card: back on Close');
  c.close.click();
  assert(at() === c.grow, 'back on ⤢');
  assert([before, after].every(g => g.hidden), 'no stop left in the page');
});

test('liveCard: at 390 the row is two lines and nothing passes the card\'s edge', async () => {
  const p = await page(390, 844);
  const c = card(p);
  const check = words => {
    const edge = c.el.getBoundingClientRect();
    const row = [...c.el.querySelectorAll('.kit-live-head :is(b, button)')].filter(b => b.offsetWidth).map(b => b.getBoundingClientRect());
    for (const r of row) assert(r.left >= edge.left && r.right <= edge.right, `${words}: ${r.left} to ${r.right} is inside ${edge.left} to ${edge.right}`);
    const lines = new Set(row.map(r => Math.round((r.top + r.bottom) / 2 / 8)));
    eq(lines.size, 2, `${words}: two lines`);
    const top = sel => c.el.querySelector(sel).getBoundingClientRect().top;
    assert(top('.kit-live-end') > top('.kit-live-start') + 28, `${words}: end under start`);
    assert(top('.kit-live-stage') >= c.el.querySelector('.kit-live-head').getBoundingClientRect().bottom, `${words}: the stage under the row`);
  };
  check('in the page');
  c.card.setFull(true);
  check('full');
});
