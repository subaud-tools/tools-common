// pins.js: numbered pins drawn over a design, each on the spot its note is on.
// Where a spot is as the design scrolls or changes size is the tool's: it
// calls set again with the new places.
import { h } from './dom.js';

// pinLayer is a layer over its parent (which must be positioned) that takes no
// clicks but on a pin. set draws the pins given and takes away the others; a
// number that was there keeps its button, so a pin being pressed, or holding
// the focus, isn't replaced. A press on a pin is the pin's alone: what is
// under the layer never hears it.
export function pinLayer() {
  const el = h('div', { class: 'kit-pins' });
  const drawn = new Map(); // a pin's number → { btn, pin }
  const add = n => {
    const p = { btn: null, pin: null };
    p.btn = h('button', {
      class: 'kit-pin', type: 'button',
      onclick: e => {
        e.stopPropagation();
        p.pin.onPress?.();
      },
    }, String(n));
    drawn.set(n, p);
    return p;
  };
  function set(pins) {
    const kept = new Set(pins.map(p => p.n));
    for (const [n, p] of drawn) {
      if (kept.has(n)) continue;
      p.btn.remove();
      drawn.delete(n);
    }
    let last = null;
    for (const pin of pins) {
      const was = drawn.get(pin.n);
      const p = was || add(pin.n);
      p.pin = pin;
      p.btn.title = pin.label;
      p.btn.setAttribute('aria-label', pin.label);
      p.btn.classList.toggle('on', !!pin.on);
      p.btn.classList.toggle('faded', !!pin.faded);
      Object.assign(p.btn.style, { left: `${pin.x}px`, top: `${pin.y}px` });
      // Only a new pin is put in: moving one in the document would drop its press.
      if (!was) last ? last.after(p.btn) : el.prepend(p.btn);
      last = p.btn;
    }
  }
  return { el, set };
}
