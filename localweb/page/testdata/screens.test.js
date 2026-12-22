import { test, eq, fixture } from './harness.js';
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
