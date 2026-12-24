// marks.js: the small parts that say how a thing stands: a badge, a dot, a
// notice, a progress bar, steps, facts, and a walk's bar. Each takes a tone
// from one list, and one meaning goes with each tone wherever it is drawn:
// you (it needs the reader), agent (an agent has it), wait (it is waiting),
// ok, danger, muted.
import { button, h } from './dom.js';

// badge is a word or two on a row or in a card's head: span.kit-pill.kit-badge
// in its tone (muted with none), planned a dashed outline for what isn't there
// yet. title says more on hover.
export function badge(label, tone, { title } = {}) {
  return h('span', { class: `kit-pill kit-badge${tone ? ` t-${tone}` : ''}`, title: title || null }, label);
}

// statusDot is a row's state as a dot: ok, you, agent, wait, danger, idle (grey)
// and stopped (hollow). label says it to a screen reader and on hover; with
// none the dot is only a mark beside words that say it.
export function statusDot(tone, label) {
  return h('i', { class: `kit-dot t-${tone}`, role: label ? 'img' : null, 'aria-label': label || null, title: label || null, 'aria-hidden': label ? null : 'true' });
}

// notice is a strip that says one thing and what to do about it: its words,
// then its actions (Button values, or nodes) at the right end, under them when
// there is no room. at 'page' it is about the whole page: the first thing in
// the middle column (never between the band and the columns, which it would
// push down), flush under the band and as wide as the column; else it is a
// tinted box in a card or over one. A danger notice is an alert, any other a
// status.
export function notice({ tone = 'you', body, actions = [], at = 'card' }) {
  return h('div', { class: `kit-notice t-${tone}${at === 'page' ? ' page' : ''}`, role: tone === 'danger' ? 'alert' : 'status' },
    h('div', { class: 'kit-notice-body' }, body),
    actions.length ? h('div', { class: 'kit-btns' }, actions.map(a => (a instanceof Node ? a : button(a)))) : null);
}

// progressBar is how far a thing is, over the width it is given (compact, 72px,
// for a row): one fill for value, 0 to 1, in its tone (ok with none); or
// segments, one per part, [{ state: 'done' | 'now' | 'waiting' | 'todo', label }].
// marks are limits drawn as thin lines over a fill, each 0 to 1 (a disk's 0.7 and
// 0.9). label names it. It returns { el, set({ value, segments, label }) }.
export function progressBar(o) {
  const el = h('div', { class: `kit-bar-progress${o.compact ? ' compact' : ''}${o.tone ? ` t-${o.tone}` : ''}`, role: 'progressbar', 'aria-valuemin': '0' });
  const set = next => {
    o = { ...o, ...next };
    const seg = o.segments;
    el.classList.toggle('segments', !!seg);
    el.setAttribute('aria-label', o.label || 'Progress');
    el.setAttribute('aria-valuemax', String(seg ? seg.length : 100));
    if (seg) {
      el.setAttribute('aria-valuenow', String(seg.filter(s => s.state === 'done').length));
      el.replaceChildren(...seg.map(s => h('i', { 'data-state': s.state, title: s.label || null })));
      return;
    }
    const part = Math.min(1, Math.max(0, Number(o.value) || 0)) * 100;
    el.setAttribute('aria-valuenow', String(Math.round(part)));
    const fill = h('i');
    fill.style.width = `${part}%`;
    el.replaceChildren(fill, ...(o.marks || []).map(m => {
      const line = h('b');
      line.style.left = `${m * 100}%`;
      return line;
    }));
  };
  set({});
  return { el, set };
}

const MARK = { done: '✓', now: '●', failed: '✕', todo: '○' };
const SAID = { done: 'done', now: 'now', failed: 'failed', todo: 'to do' };

// stepList is a run's steps in a card, one per line, nothing to press: its
// mark (✓ done, a pulsing dot now, ✕ failed, ○ to do), its words, and a muted
// meta (a time) at the right end. A step's under is a line beneath its words.
export function stepList(steps) {
  return h('ol', { class: 'kit-step-list' }, steps.map(s => {
    const state = s.state || 'todo';
    return h('li', { class: state, 'aria-current': state === 'now' ? 'step' : null },
      h('span', { class: 'kit-step-mark', role: 'img', 'aria-label': SAID[state] }, MARK[state]),
      h('span', { class: 'kit-step-text' }, s.text, s.under ? h('span', { class: 'kit-say' }, s.under) : null),
      s.meta ? h('span', { class: 'kit-meta' }, s.meta) : null);
  }));
}

// factList is labels beside their values, one label column (labelWidth, 160px),
// each value wrapping whole; on a phone the label sits over its value. A row
// whose value is null isn't drawn.
export function factList({ rows, labelWidth }) {
  const el = h('dl', { class: 'kit-fact-list' }, rows.filter(r => r && r[1] !== null && r[1] !== undefined && r[1] !== '').map(([label, value]) =>
    h('div', null, h('dt', null, label), h('dd', null, value))));
  if (labelWidth) el.style.setProperty('--fact-label', typeof labelWidth === 'number' ? `${labelWidth}px` : labelWidth);
  return el;
}

// walkBar is the thin bar over a walk through several pages: its title, a dot
// per step (done, now, to come), n of N, then Back, Skip and Stop, each drawn
// when its press is given (Back off on the first step). It returns { el,
// set({ title, n }) }.
export function walkBar({ title, n = 1, of, onBack, onSkip, onStop }) {
  const name = h('span', { class: 'kit-walk-bar-title' });
  const dots = h('span', { class: 'kit-walk-bar-dots', 'aria-hidden': 'true' });
  const count = h('span', { class: 'kit-meta' });
  const press = (label, action, run) => (run ? h('button', { class: 'kit-ctl', type: 'button', 'data-action': action, onclick: () => run() }, label) : null);
  const back = press('Back', 'walk-back', onBack);
  const el = h('div', { class: 'kit-walk-bar', role: 'group' }, name, dots, count, h('span', { class: 'kit-sp' }),
    back, press('Skip', 'walk-skip', onSkip), press('Stop', 'walk-stop', onStop));
  const set = next => {
    ({ title, n } = { title, n, ...next });
    name.textContent = title;
    el.setAttribute('aria-label', title);
    count.textContent = `${n} of ${of}`;
    dots.replaceChildren(...Array.from({ length: of }, (_, i) => h('i', { class: i + 1 < n ? 'done' : i + 1 === n ? 'now' : null })));
    if (back) back.disabled = n <= 1;
  };
  set({});
  return { el, set };
}
