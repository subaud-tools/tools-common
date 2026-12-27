// wizard.js: a flow that asks several things one after another, one question
// to a screen. The band holds the title, "step N of M" and the stage track;
// the middle holds one card: the step's label, the question, the why, choice
// tiles or a body, and a foot of Next, Back (Cancel on the first step), Skip
// and a hint.
import { h, band } from './dom.js';
import { frame } from './frame.js';
import { stageTrack } from './track.js';
import { choiceTiles } from './tiles.js';

// wizard draws the band and the centre for a step. title and steps
// ({ key, label }) stay for the whole flow; at names the step shown. A step
// may carry its own state ('done', 'now' or '', as a stage's): when any does,
// the track draws the given states (a step with none is to come), and when
// none does, the steps before at are done and at is now. An at that names no
// step is a card that is no step: no stage is now by position, no "step N of
// M" is written, and the card's top line is the label given with it ("Install
// · stopped"), or none. The rest
// is the step's own: question, why, tiles (choiceTiles' options, named by the
// question unless they bring a label), body (a node or nodes), next and skip
// ({ label, run }), back ({ label, run }, or false or left out for none) and
// hint. It returns el (the centre, main.kit-mid, to put after the bar and
// band.el in a kit-app), band (band's handle) and show(step), which draws
// another step in place: a new card, the track and "step N of M" moved, the
// band itself kept. A step's title or steps, when given, replace the flow's.
export function wizard(o) {
  let title = o.title;
  let steps = o.steps;
  const f = frame({ name: 'wizard', centre: { label: title } });
  const top = band({ title });
  let card = null;

  // reach scrolls the band's track, where it is longer than its line (a
  // phone), to the step shown, in its middle; on a card that is no step, to
  // the stage that is now. A track is drawn anew, unscrolled, each time.
  const reach = at => {
    const track = top.el.querySelector('.kit-stages');
    const stage = [...(track?.querySelectorAll('.kit-stage') || [])].find(x => x.dataset.stage === at) || track?.querySelector('.kit-stage.now');
    if (!stage) return;
    const t = track.getBoundingClientRect(), r = stage.getBoundingClientRect();
    track.scrollLeft += (r.left + r.right - t.left - t.right) / 2;
  };

  const draw = s => {
    const i = steps.findIndex(x => x.key === s.at);
    const n = i < 0 ? '' : `step ${i + 1} of ${steps.length}`;
    const given = steps.some(x => x.state != null);
    top.setBeside(n ? [h('span', { class: 'kit-meta' }, n)] : []);
    top.setUnder([stageTrack({
      label: s.trackLabel || 'Where it stands',
      stages: steps.map((x, j) => ({ key: x.key, label: x.label, state: given ? x.state || '' : j < i ? 'done' : j === i ? 'now' : '' })),
    })]);
    // the page appends a new wizard's band in the same task it makes it
    if (top.el.isConnected) reach(s.at);
    else queueMicrotask(() => reach(s.at));
    const back = s.back ? h('button', { class: 'kit-btn', type: 'button', onclick: () => s.back.run() }, s.back.label || (i === 0 ? 'Cancel' : 'Back')) : null;
    const next = s.next ? h('button', { class: 'kit-btn fill', type: 'button', onclick: () => s.next.run() }, s.next.label || 'Next') : null;
    const skip = s.skip ? h('button', { class: 'kit-btn', type: 'button', onclick: () => s.skip.run() }, s.skip.label || 'Skip') : null;
    const q = h('h2', { class: 'kit-wiz-q', tabindex: '-1' }, s.question);
    const fresh = h('section', { class: 'kit-card kit-wiz' },
      i < 0 ? (s.label ? h('p', { class: 'kit-wiz-step' }, s.label) : null) : h('p', { class: 'kit-wiz-step' }, `${steps[i].label} · ${n}`),
      q,
      s.why ? h('p', { class: 'kit-wiz-why' }, s.why) : null,
      s.tiles ? choiceTiles({ label: s.question, ...s.tiles }).el : null,
      s.body ? h('div', { class: 'kit-wiz-body' }, s.body) : null,
      h('div', { class: 'kit-wiz-foot' }, next, back, skip, s.hint ? h('span', { class: 'kit-wiz-hint' }, s.hint) : null));
    // A press in the old card (a tile, Next) would leave the focus on the
    // page's body: it goes to the new question instead.
    const had = card && card.contains(card.ownerDocument.activeElement);
    if (card) card.replaceWith(fresh);
    else f.centre.append(fresh);
    card = fresh;
    if (had) q.focus();
  };

  draw(o);
  return {
    el: f.centre,
    band: top,
    show(s) {
      if (s.title && s.title !== title) {
        title = s.title;
        top.setTitle(title);
        f.centre.setAttribute('aria-label', title);
      }
      if (s.steps) steps = s.steps;
      draw(s);
    },
  };
}
