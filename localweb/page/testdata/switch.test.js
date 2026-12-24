import { test, eq, assert, fixture } from './harness.js';
import { joinedSwitch } from '/_kit/switch.js';

const draw = o => {
  const sw = joinedSwitch({ label: 'Use or change', choices: [{ value: 'use', label: 'Use' }, { value: 'change', label: 'Change' }], ...o });
  fixture().append(sw.el);
  return sw;
};
const btn = (sw, value) => sw.el.querySelector(`button[data-value="${value}"]`);
const pressed = sw => [...sw.el.querySelectorAll('button')].map(b => b.getAttribute('aria-pressed'));

test('joinedSwitch: a press picks, reports once, and pressing the current one reports nothing', () => {
  const heard = [];
  const sw = draw({ onPick: v => heard.push(v) });
  assert(sw.el.matches('div.kit-switch'), 'div.kit-switch');
  eq([sw.el.getAttribute('role'), sw.el.getAttribute('aria-label')], ['group', 'Use or change']);
  eq([sw.value, pressed(sw)], ['use', ['true', 'false']], 'it starts on the first');
  eq(btn(sw, 'use').getBoundingClientRect().height, 28);
  btn(sw, 'change').click();
  eq([sw.value, pressed(sw), heard], ['change', ['false', 'true'], ['change']]);
  btn(sw, 'change').click();
  eq(heard, ['change'], 'the current one again');
});

test('joinedSwitch: set changes the current choice without reporting', () => {
  const heard = [];
  const sw = draw({ value: 'change', onPick: v => heard.push(v) });
  eq(pressed(sw), ['false', 'true'], 'it starts on value');
  sw.set('use');
  eq([sw.value, pressed(sw), heard], ['use', ['true', 'false'], []]);
});

test('joinedSwitch: locked, it keeps its choice and hears nothing', () => {
  const heard = [];
  const s = joinedSwitch({ label: 'on', disabled: true, choices: [{ value: 'on', label: 'On', count: 2 }, { value: 'off', label: 'Off' }], onPick: v => heard.push(v) });
  fixture().append(s.el);
  s.el.lastChild.click();
  eq([s.value, heard, s.el.firstChild.textContent], ['on', [], 'On2']);
  s.setDisabled(false);
  s.el.lastChild.click();
  eq(heard, ['off']);
});
