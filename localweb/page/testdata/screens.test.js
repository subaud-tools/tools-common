import { test, eq, assert, fixture } from './harness.js';
import { KIT_SCREENS, screenPick } from '/_kit/screens.js';

test('KIT_SCREENS: nine sizes, ids unique, laptop is 1280 by 800, ipad-11-up is 820 by 1180', () => {
  const size = id => {
    const s = KIT_SCREENS.find(x => x.id === id);
    return [s.w, s.h];
  };
  eq(KIT_SCREENS.length, 9);
  eq(new Set(KIT_SCREENS.map(s => s.id)).size, 9);
  eq(size('laptop'), [1280, 800]);
  eq(size('ipad-11-up'), [820, 1180]);
});

test('screenPick: picking iPad 11″ upright reports its w and h, and setScale(60) reads "iPad 11″ upright · 60%"', () => {
  const heard = [];
  const pick = screenPick({ onPick: s => heard.push([s.w, s.h]) });
  fixture().append(pick.el);
  const btn = pick.el.querySelector('.kit-pick-btn');
  eq([pick.value.id, btn.textContent], ['laptop', 'Laptop']);
  eq(btn.getBoundingClientRect().height, 30);
  btn.click();
  eq([...pick.el.querySelectorAll('.kit-row-head')].map(x => x.textContent), ['Desktop', 'iPad 13″', 'iPad 11″', 'iPad mini', 'Phone']);
  const opt = pick.el.querySelector('[data-value="ipad-11-up"]');
  eq(opt.querySelector('.kit-pick-detail').textContent, '820 × 1180');
  opt.click();
  eq([heard, pick.value.id], [[[820, 1180]], 'ipad-11-up']);
  pick.setScale(60);
  eq(btn.textContent, 'iPad 11″ upright · 60%');
});

test("screenPick: at 390 the button reads the name alone and isn't cut, at 1280 the percent is back", async () => {
  // In a live card in the kit's frame, in a window of its own, as a phone has it.
  const f = document.createElement('iframe');
  f.style.cssText = 'width:390px;height:844px;border:0;display:block';
  f.srcdoc = `<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><body><div class="kit-app"></div>
    <script type="module">import * as kit from '/_kit/kit.js'; window.kit = kit;</script>`;
  fixture().append(f);
  for (let i = 0; i < 200 && !f.contentWindow.kit; i++) await new Promise(r => setTimeout(r, 20));
  const { kit, document: doc } = f.contentWindow;
  // The runner never draws, so no media query says it changed: the test does.
  const queries = [], real = f.contentWindow.matchMedia.bind(f.contentWindow);
  f.contentWindow.matchMedia = q => queries[queries.push(real(q)) - 1];
  const app = doc.querySelector('.kit-app');
  const cols = kit.frame({ name: 'screenstest', left: { panel: 'index', label: 'Index' }, centre: { label: 'The design' }, right: { panel: 'thread', label: 'Thread' } });
  app.append(cols.left, cols.centre, cols.right);
  kit.narrowMode({ root: app, left: cols.left, right: cols.right });
  const pick = kit.screenPick({ value: 'phone' });
  const mode = kit.joinedSwitch({ label: 'Use or change', choices: [{ value: 'use', label: 'Use' }, { value: 'change', label: 'Change' }] });
  cols.centre.append(kit.liveCard({ title: 'Dot the cow', end: [mode.el, pick.el], stage: doc.createElement('div') }).el);
  pick.setScale(51);
  const label = pick.el.querySelector('.kit-pick-label');
  eq(label.textContent, 'Phone');
  assert(label.scrollWidth <= label.clientWidth, `not cut (${label.scrollWidth} in ${label.clientWidth})`);
  f.style.width = '1280px';
  for (const q of queries) q.dispatchEvent(new Event('change'));
  eq(label.textContent, 'Phone · 51%');
});
