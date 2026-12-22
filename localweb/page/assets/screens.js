// screens.js: the screen sizes a page is looked at in, the one place they are
// kept, and the menu that picks one.
import { pickField } from './dom.js';

// KIT_SCREENS are the nine sizes in the menu's order, each in CSS pixels, group
// the heading it is listed under.
export const KIT_SCREENS = Object.freeze([
  { id: 'desktop-large', label: 'Large desktop', group: 'Desktop', w: 1920, h: 1080 },
  { id: 'laptop', label: 'Laptop', group: 'Desktop', w: 1280, h: 800 },
  { id: 'ipad-13-side', label: 'iPad 13″ sideways', group: 'iPad 13″', w: 1376, h: 1032 },
  { id: 'ipad-13-up', label: 'iPad 13″ upright', group: 'iPad 13″', w: 1032, h: 1376 },
  { id: 'ipad-11-side', label: 'iPad 11″ sideways', group: 'iPad 11″', w: 1180, h: 820 },
  { id: 'ipad-11-up', label: 'iPad 11″ upright', group: 'iPad 11″', w: 820, h: 1180 },
  { id: 'ipad-mini-side', label: 'iPad mini sideways', group: 'iPad mini', w: 1133, h: 744 },
  { id: 'ipad-mini-up', label: 'iPad mini upright', group: 'iPad mini', w: 744, h: 1133 },
  { id: 'phone', label: 'Phone', group: 'Phone', w: 390, h: 844 },
].map(Object.freeze));

const byId = id => KIT_SCREENS.find(s => s.id === id);

// screenPick is pickField's compact dropdown over KIT_SCREENS, a heading for
// each group and the size under each choice. It starts on value, else on the
// laptop. onPick hears the screen picked; set changes it without telling
// onPick (an id that is none of the nine changes nothing). setScale puts how
// big the screen is drawn after its name on the button, and it stays there
// until the next setScale; in a window 640px wide or less, where it would cut
// the name, it is left out.
export function screenPick(o = {}) {
  let scale = null;
  const phone = matchMedia('(width <= 640px)');
  const choices = KIT_SCREENS.flatMap((s, i) => {
    const line = { value: s.id, label: s.label, detail: `${s.w} × ${s.h}` };
    return s.group === KIT_SCREENS[i - 1]?.group ? [line] : [{ heading: s.group }, line];
  });
  const pick = pickField({
    label: 'Screen size', labelHidden: true, size: 'compact', choices,
    value: byId(o.value) ? o.value : 'laptop',
    reads: c => (scale === null || phone.matches ? c.label : `${c.label} · ${scale}%`),
    onPick: id => o.onPick?.(byId(id)),
  });
  pick.el.classList.add('kit-screen-pick');
  phone.addEventListener('change', () => pick.set(pick.value));
  return {
    el: pick.el,
    get value() { return byId(pick.value); },
    set(id) {
      if (byId(id)) pick.set(id);
    },
    setScale(percent) {
      scale = Math.round(percent);
      pick.set(pick.value);
    },
  };
}
