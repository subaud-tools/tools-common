import { test, eq, assert, fixture } from './harness.js';
import { band, card, h } from '/_kit/dom.js';
import { badge, factList, notice, progressBar, statusDot, stepList, walkBar } from '/_kit/marks.js';
import { agoText, timeText } from '/_kit/time.js';

const box = el => el.getBoundingClientRect();

test('timeText: the clock today, the date this year, the year before that', () => {
  const now = new Date(2026, 11, 23, 18, 0);
  const at = (...d) => timeText(new Date(...d), { now });
  const has = (s, ...parts) => assert(parts.every(p => s.includes(p)), `${s} has ${parts}`);
  assert(!at(2026, 11, 23, 16, 5).includes('23'), 'today is the clock alone');
  has(at(2026, 11, 23, 16, 5), '05');
  has(at(2026, 11, 3, 16, 5), 'Dec', '3', '05');
  assert(!at(2026, 11, 3, 16, 5).includes('2026'), 'no year in this one');
  has(at(2025, 11, 3, 16, 5), 'Dec', '3', '2025');
  eq([timeText(new Date(2026, 11, 23, 1), { now, day: true }), timeText('soon'), timeText('')], ['Today', 'soon', '']);
  assert(!timeText(new Date(2026, 11, 3, 16, 5), { now, day: true }).includes('05'), 'day has no clock');
});

test('agoText: one wording, the day itself from a month on', () => {
  const now = new Date(2026, 11, 23, 18, 0);
  const ago = ms => agoText(new Date(now - ms), { now });
  eq([ago(5e3), ago(-5e3), ago(12 * 60e3), ago(3.5 * 3600e3), ago(25 * 3600e3), ago(5 * 86400e3)], ['just now', 'just now', '12 min ago', '3 h ago', '1 day ago', '5 days ago']);
  assert(ago(50 * 86400e3).includes('Nov'), ago(50 * 86400e3));
  eq(agoText('soon'), 'soon');
});

test('badge and statusDot: a tone each, a dot named only when it says something itself', () => {
  eq([badge('planned', 'planned').className, badge('Yours').className], ['kit-pill kit-badge t-planned', 'kit-pill kit-badge']);
  const dot = statusDot('stopped', 'stopped');
  fixture().append(dot, statusDot('ok'));
  eq([dot.getAttribute('role'), dot.getAttribute('aria-label'), getComputedStyle(dot).backgroundColor], ['img', 'stopped', 'rgba(0, 0, 0, 0)']);
  eq(document.querySelectorAll('.kit-dot[aria-hidden="true"]').length, 1);
});

test('notice: its actions sit at the right end and work; danger is an alert', () => {
  let ran = 0;
  const n = notice({ body: 'A newer build is ready.', actions: [{ label: 'Reload', run: () => ran++, data: { action: 'reload' } }] });
  const bad = notice({ tone: 'danger', body: 'It failed.', at: 'page' });
  fixture().append(h('div', { style: 'width: 700px' }, n, bad));
  n.querySelector('[data-action="reload"]').click();
  eq([ran, n.getAttribute('role'), bad.getAttribute('role'), bad.classList.contains('page')], [1, 'status', 'alert', true]);
  assert(box(n).right - box(n.querySelector('.kit-btn')).right < 20, 'at the right end');
});

test('progressBar: a fill or a segment per part, said to a screen reader, changed in place', () => {
  const p = progressBar({ label: 'Plan', value: 0.25 });
  fixture().append(h('div', { style: 'width: 200px' }, p.el));
  eq([Math.round(box(p.el.firstChild).width), p.el.getAttribute('aria-valuenow'), p.el.getAttribute('aria-label')], [50, '25', 'Plan']);
  p.set({ segments: [{ state: 'done' }, { state: 'now' }, { state: 'todo' }] });
  eq([p.el.children.length, p.el.getAttribute('aria-valuenow'), p.el.getAttribute('aria-valuemax')], [3, '1', '3']);
  assert(Math.abs(box(p.el.children[0]).width - box(p.el.children[2]).width) < 1, 'equal parts');
});

test('stepList: each step says its state, and nothing in it is pressed', () => {
  const l = stepList([{ text: 'Install Go', state: 'done', meta: '4:05 PM' }, { text: 'Link files', state: 'now', under: 'one of three' }, { text: 'Check' }]);
  fixture().append(l);
  eq([...l.querySelectorAll('.kit-step-mark')].map(m => m.getAttribute('aria-label')), ['done', 'now', 'to do']);
  eq([l.querySelectorAll('button').length, l.querySelector('[aria-current]').textContent], [0, '●Link filesone of three']);
});

test('factList: values start at one place, and a row with no value is left out', () => {
  const l = factList({ rows: [['from', 'a very long value '.repeat(20)], ['nothing', null], ['to', 'b']] });
  fixture().append(h('div', { style: 'width: 500px' }, l));
  const dds = [...l.querySelectorAll('dd')];
  eq([dds.length, box(dds[0]).left], [2, box(dds[1]).left]);
});

test('walkBar: where you are, and its presses', () => {
  const heard = [];
  const w = walkBar({ title: 'Getting started', n: 1, of: 3, onBack: () => heard.push('back'), onStop: () => heard.push('stop') });
  fixture().append(w.el);
  const at = a => w.el.querySelector(`[data-action="walk-${a}"]`);
  assert(at('back').disabled && !at('skip'), 'no Back on the first, no Skip unless asked');
  w.set({ n: 2, title: 'Diazo' });
  eq([w.el.querySelector('.kit-meta').textContent, w.el.querySelectorAll('.done').length, w.el.getAttribute('aria-label')], ['2 of 3', 1, 'Diazo']);
  at('back').click();
  at('stop').click();
  eq(heard, ['back', 'stop']);
});

test('badge: whole in a card\'s head, and as high as a pill in the band', () => {
  const inHead = badge('planned', 'you'), inBand = badge('planned', 'you');
  const c = card({ head: 'PLAN1', body: 'x' });
  c.querySelector('.kit-card-head').append(inHead);
  const b = band({ title: 'x', beside: [inBand] });
  fixture().append(c, b.el);
  const head = box(c.querySelector('.kit-card-head'));
  assert(box(inHead).top >= head.top - 0.5 && box(inHead).bottom <= head.bottom + 0.5, 'whole');
  eq(box(inBand).height, 24);
});
