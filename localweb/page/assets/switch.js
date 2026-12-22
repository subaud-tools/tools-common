// switch.js: the joined switch, a pick of one from a few short choices drawn as
// one bordered group (Pinned | Rolling, Use | Change, Before | After).
import { h } from './dom.js';

// joinedSwitch draws the choices in a group named by label, the current one
// filled in the signal colour. It starts on value, else on the first choice,
// and keeps the pick from then on. onPick hears a press on a choice that isn't
// the current one; set changes the current one without telling onPick.
export function joinedSwitch(o) {
  let value = o.value ?? o.choices[0]?.value;
  const btns = o.choices.map(c => h('button', {
    type: 'button', dataset: { value: c.value },
    onclick: () => {
      if (c.value === value) return;
      set(c.value);
      o.onPick?.(c.value);
    },
  }, c.label));
  const el = h('div', { class: 'kit-switch', role: 'group', 'aria-label': o.label }, btns);
  function set(v) {
    value = v;
    for (const b of btns) b.setAttribute('aria-pressed', String(b.dataset.value === v));
  }
  set(value);
  return { el, get value() { return value; }, set };
}
