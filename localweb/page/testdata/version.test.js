import { test, eq, assert, fixture } from './harness.js';
import { versionField } from '/_kit/version.js';

// npm:pi-hail as kempt's right column shows it: pinned at 0.8.0, installed
// 0.8.0, the newest 0.8.3, with 0.8.0 a major release.
const releases = [
  { version: '0.8.3', date: '2026-12-02' },
  { version: '0.8.2', date: '2026-11-28' },
  { version: '0.8.1', date: '2026-11-20' },
  { version: '0.8.0', date: '2026-11-02', major: true },
];
const field = (heard, o = {}) => versionField({ label: 'version in kempt.toml', pinned: true, version: '0.8.0', releases, installed: '0.8.0', onChange: v => heard.push(v), ...o });
const parts = el => ({
  pinned: el.querySelector('.kit-switch button[data-value="pinned"]'),
  rolling: el.querySelector('.kit-switch button[data-value="rolling"]'),
  pick: el.querySelector('.kit-ver-pick'),
  list: el.querySelector('.kit-ver-list'),
  opts: [...el.querySelectorAll('.kit-ver-list [role="option"]')],
  type: el.querySelector('.kit-ver-type'),
  input: el.querySelector('.kit-ver-pick input'),
  now: el.querySelector('.kit-ver-now'),
});
const chosen = el => parts(el).opts.filter(b => b.getAttribute('aria-selected') === 'true').map(b => b.querySelector('.kit-ver-v').textContent);
const key = (el, k) => el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));

test('version: draws the switch, the releases with their dates, the major mark, and installed and newest', () => {
  const el = field([]).el;
  fixture().append(el);
  const p = parts(el);
  assert(el.matches('div.kit-ver-field'), 'div.kit-ver-field');
  eq(el.querySelector('.kit-ver-label').textContent, 'version in kempt.toml');
  eq([p.pinned.textContent, p.pinned.getAttribute('aria-pressed'), p.rolling.textContent, p.rolling.getAttribute('aria-pressed')], ['Stays at a version', 'true', 'Follows new versions', 'false']);
  eq(p.list.getAttribute('role'), 'listbox');
  assert(!p.pick.hidden, 'pinned: the releases show');
  assert(!p.list.contains(p.type) && p.pick.contains(p.type), 'Type a version… sits beside the listbox, not in it');
  eq([p.type.tagName, p.type.getAttribute('role')], ['BUTTON', null]);
  eq(p.opts.map(b => b.querySelector('.kit-ver-v').textContent), ['0.8.3', '0.8.2', '0.8.1', '0.8.0']);
  eq(p.opts.map(b => b.querySelector('.kit-ver-sub').textContent), ['newest · 2026-12-02', '2026-11-28', '2026-11-20', '2026-11-02 · installed']);
  eq(p.opts.map(b => !!b.querySelector('.kit-pill.kit-ver-major')), [false, false, false, true], 'a major release is marked');
  eq(chosen(el), ['0.8.0']);
  eq(p.type.textContent, 'Type a version…');
  eq(p.now.textContent, 'newest 0.8.3 · here 0.8.0 (there is a newer one)');
});

test('versionField: Pinned and Rolling are a kit-switch named by the visible label', () => {
  const el = field([]).el;
  fixture().append(el);
  const sw = el.querySelector('.kit-ver-head > .kit-switch');
  assert(sw, 'a kit-switch');
  eq([...sw.querySelectorAll('button')].map(b => b.textContent), ['Stays at a version', 'Follows new versions']);
  eq(sw.getAttribute('aria-labelledby'), el.querySelector('.kit-ver-label').id);
});

test('version: a newest the installed one is behind is marked, and not otherwise', () => {
  const behind = field([]).el;
  const n = behind.querySelector('.kit-ver-newest');
  assert(n.classList.contains('behind'), 'behind: marked');
  eq(n.textContent, '0.8.3');
  const current = field([], { installed: '0.8.3' }).el.querySelector('.kit-ver-newest');
  assert(!current.classList.contains('behind'), 'current: not marked');
  eq(field([], { installed: '0.8.3' }).el.querySelector('.kit-ver-now').textContent, 'newest 0.8.3 · here 0.8.3');
  const tens = versionField({ pinned: false, releases: [{ version: '0.10.0' }], installed: '0.9.9', onChange() {} }).el;
  assert(tens.querySelector('.kit-ver-newest').classList.contains('behind'), '0.9.9 is behind 0.10.0: compared by number');
  const ahead = versionField({ pinned: false, releases: [{ version: '0.9.0' }], installed: '0.10.0', onChange() {} }).el;
  assert(!ahead.querySelector('.kit-ver-newest').classList.contains('behind'), '0.10.0 is not behind 0.9.0');
  const none = versionField({ pinned: false, releases: [], onChange() {} }).el;
  eq(none.querySelector('.kit-ver-now'), null, 'nothing installed and no newest: no line');
});

test('version: Rolling and back to Pinned each call onChange; the releases hide while rolling', () => {
  const heard = [];
  const el = field(heard).el;
  fixture().append(el);
  parts(el).rolling.click();
  eq(heard, [{ pinned: false, version: null }]);
  eq([parts(el).pinned.getAttribute('aria-pressed'), parts(el).rolling.getAttribute('aria-pressed')], ['false', 'true']);
  assert(parts(el).pick.hidden, 'rolling: no releases');
  parts(el).rolling.click();
  eq(heard.length, 1, 'a press on the one on does nothing');
  parts(el).pinned.click();
  eq(heard, [{ pinned: false, version: null }, { pinned: true, version: '0.8.0' }], 'back at the version it had');
  assert(!parts(el).pick.hidden, 'the releases show again');
  const fresh = [];
  const roll = field(fresh, { pinned: false, version: null }).el;
  parts(roll).pinned.click();
  eq(fresh, [{ pinned: true, version: '0.8.0' }], 'from rolling with no version: the installed one');
});

test('version: a press on a release pins it', () => {
  const heard = [];
  const el = field(heard).el;
  fixture().append(el);
  parts(el).opts[0].click();
  eq(heard, [{ pinned: true, version: '0.8.3' }]);
  eq(chosen(el), ['0.8.3']);
  parts(el).opts[0].click();
  eq(heard.length, 1, 'the chosen one again changes nothing');
});

test('version: Type a version… takes a version on Enter, Esc puts it back', () => {
  const heard = [];
  const el = field(heard).el;
  fixture().append(el);
  parts(el).type.click();
  let input = parts(el).input;
  assert(input && document.activeElement === input, 'a field takes the button\'s place, focused');
  eq(input.getAttribute('aria-label'), 'Type a version');
  input.value = '0.7.9';
  key(input, 'Escape');
  eq(heard, [], 'Esc takes nothing');
  assert(!parts(el).input && parts(el).type, 'and the button is back');
  parts(el).type.click();
  input = parts(el).input;
  input.value = '   ';
  key(input, 'Enter');
  eq(heard, [], 'blank takes nothing');
  input.value = ' 0.9.0-rc.1 ';
  key(input, 'Enter');
  eq(heard, [{ pinned: true, version: '0.9.0-rc.1' }]);
  eq(chosen(el), [], 'no release is chosen');
  const typed = parts(el).type;
  eq([typed.getAttribute('aria-pressed'), typed.querySelector('.kit-ver-v').textContent, typed.querySelector('.kit-ver-sub').textContent], ['true', '0.9.0-rc.1', 'typed']);
  parts(el).opts[1].click();
  eq(heard[1], { pinned: true, version: '0.8.2' });
  eq(parts(el).type.textContent, 'Type a version…', 'a release picked: the typed one goes');
});

test('version: a pinned version no release names shows as typed; set redraws', () => {
  const heard = [];
  const f = field(heard, { version: '0.7.0' });
  fixture().append(f.el);
  eq(chosen(f.el), []);
  eq(parts(f.el).type.querySelector('.kit-ver-v').textContent, '0.7.0');
  f.set({ pinned: true, version: '0.8.1' });
  eq(chosen(f.el), ['0.8.1']);
  f.set({ pinned: false, version: null });
  assert(parts(f.el).pick.hidden, 'set rolling');
  eq(heard, [], 'set calls no onChange');
});

test('version: the releases are one Tab stop; ↑ ↓ Home End move, Enter and Space pick', () => {
  const heard = [];
  const el = field(heard).el;
  fixture().append(el);
  const stops = () => parts(el).opts.filter(b => b.tabIndex === 0).map(b => b.dataset.version);
  eq(stops(), ['0.8.0'], 'the chosen release is the one stop');
  eq(parts(el).opts.filter(b => b.tabIndex === -1).length, 3, 'the rest are out of the Tab order');
  parts(el).opts[3].focus();
  assert(key(parts(el).opts[3], 'ArrowUp') === false, '↑ is handled');
  assert(document.activeElement === parts(el).opts[2], '↑ moves up');
  eq(stops(), ['0.8.1'], 'the stop follows');
  key(document.activeElement, 'Home');
  assert(document.activeElement === parts(el).opts[0], 'Home: the first');
  key(document.activeElement, 'ArrowUp');
  assert(document.activeElement === parts(el).opts[0], '↑ on the first stays');
  key(document.activeElement, 'End');
  assert(document.activeElement === parts(el).opts[3], 'End: the last');
  key(document.activeElement, 'ArrowDown');
  assert(document.activeElement === parts(el).opts[3], '↓ on the last stays');
  key(document.activeElement, 'ArrowUp');
  key(document.activeElement, 'Enter');
  eq(heard, [{ pinned: true, version: '0.8.1' }], 'Enter picks');
  assert(document.activeElement === parts(el).opts[2], 'the focus stays on it');
  key(document.activeElement, 'ArrowUp');
  key(document.activeElement, ' ');
  eq(heard[1], { pinned: true, version: '0.8.2' }, 'Space picks');
  eq(heard.length, 2);
  const none = field([], { version: '0.7.0' }).el;
  eq([...none.querySelectorAll('.kit-ver-list [role="option"]')].map(b => b.tabIndex), [0, -1, -1, -1], 'no release chosen: the first is the stop');
});

test('versionField: in a phone\'s detail both choices of the switch read whole', () => {
  const { el } = versionField({ pinned: true, version: '1.0.0', releases: [], onChange() {} });
  const at = document.createElement('div');
  at.style.width = '230px';
  at.append(el);
  fixture().append(at);
  const right = at.getBoundingClientRect().right;
  for (const b of el.querySelectorAll('.kit-switch button')) assert(b.getBoundingClientRect().right <= right + 0.5 && b.scrollWidth <= b.clientWidth, `${b.textContent} is whole`);
});
