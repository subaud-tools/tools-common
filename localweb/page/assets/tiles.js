// tiles.js: choice tiles, a pick among a few options drawn as a grid of
// tiles, each its title, a line under it and an optional tag. One pick (radio
// buttons) or several (checkboxes); arrows move between them, Enter or Space
// picks.
import { h } from './dom.js';

const NEXT = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 };

// choiceTiles draws the tiles in a group named by label. chosen is what is
// picked at first; the tiles keep the picks from then on, and chosen() reads
// them. onPick(value, chosen) hears every press: with one pick it fires on
// each press, the tile already on included, so a wizard step can go on.
export function choiceTiles(o) {
  const multi = !!o.multi;
  let picked = new Set(o.chosen || []);
  if (!multi && picked.size > 1) picked = new Set([[...picked][0]]);
  const els = [];
  const draw = () => {
    for (const el of els) {
      const on = picked.has(el.dataset.value);
      el.classList.toggle('on', on);
      el.setAttribute('aria-checked', String(on));
    }
  };
  // One tile takes the Tab stop: the focused one once the arrows have moved,
  // else the first one on, else the first.
  const stop = el => {
    for (const x of els) x.tabIndex = x === el ? 0 : -1;
  };
  const chosen = () => o.tiles.map(t => t.value).filter(v => picked.has(v));
  const pick = value => {
    if (multi) {
      if (picked.has(value)) picked.delete(value);
      else picked.add(value);
    } else picked = new Set([value]);
    draw();
    stop(els.find(x => x.dataset.value === value));
    o.onPick?.(value, chosen());
  };
  const keydown = e => {
    const i = els.indexOf(e.currentTarget);
    let to = null;
    if (e.key in NEXT) to = (i + NEXT[e.key] + els.length) % els.length;
    else if (e.key === 'Home') to = 0;
    else if (e.key === 'End') to = els.length - 1;
    else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      pick(e.currentTarget.dataset.value);
      return;
    } else return;
    e.preventDefault();
    stop(els[to]);
    els[to].focus();
  };
  // The button would click on Space's keyup as well: keydown has picked.
  const keyup = e => {
    if (e.key === ' ') e.preventDefault();
  };
  for (const t of o.tiles) {
    els.push(h('button', {
      class: 'kit-choice', type: 'button', role: multi ? 'checkbox' : 'radio', dataset: { value: t.value },
      onclick: () => pick(t.value), onkeydown: keydown, onkeyup: keyup,
    }, t.tag ? h('small', null, t.tag) : null, h('b', null, t.title), t.line ? h('span', null, t.line) : null));
  }
  draw();
  stop(els.find(x => picked.has(x.dataset.value)) || els[0]);
  const el = h('div', { class: 'kit-choices', role: multi ? 'group' : 'radiogroup', 'aria-label': o.label }, els);
  return { el, chosen };
}
