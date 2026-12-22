import { test, eq, assert, fixture } from './harness.js';
import { pinLayer } from '/_kit/pins.js';

// A design 400 by 300 with a layer over it; heard is every click that reaches it.
function design() {
  const under = document.createElement('div');
  under.style.cssText = 'position:relative;width:400px;height:300px';
  under.innerHTML = '<button type="button" style="position:absolute;inset:0;width:100%">the design</button>';
  const heard = [];
  under.addEventListener('click', () => heard.push('design'));
  const layer = pinLayer();
  under.append(layer.el);
  fixture().append(under);
  const at = (x, y) => {
    const r = under.getBoundingClientRect();
    return document.elementFromPoint(r.left + x, r.top + y);
  };
  return { under, layer, heard, at };
}

test('pinLayer: a click between pins reaches what is under the layer; a click on a pin calls onPress', () => {
  const { under, layer, heard, at } = design();
  layer.set([
    { n: 1, x: 100, y: 80, label: 'picture · The cutter', on: true, onPress: () => heard.push('pin 1') },
    { n: 2, x: 200, y: 80, label: 'text · Keep this line', faded: true, onPress: () => heard.push('pin 2') },
  ]);
  assert(at(150, 80) === under.firstChild, 'between the pins: the design');
  at(150, 80).click();
  eq(heard, ['design']);
  const pin = at(100, 80);
  eq([pin.textContent, pin.getAttribute('aria-label')], ['1', 'picture · The cutter']);
  const r = pin.getBoundingClientRect(), u = under.getBoundingClientRect();
  eq([r.width, r.height, r.left - u.left + 14, r.top - u.top + 14], [28, 28, 100, 80], '28px, centred on its spot');
  pin.click();
  eq(heard, ['design', 'pin 1'], 'a pin keeps its click from the design');
  eq(getComputedStyle(at(200, 80)).opacity, '0.3', 'a hidden spot');
});

test('pinLayer: set again keeps the same button for the same number', () => {
  const { layer, heard, at } = design();
  layer.set([{ n: 1, x: 100, y: 80, label: 'one' }, { n: 2, x: 200, y: 80, label: 'two' }]);
  const two = at(200, 80);
  two.focus();
  layer.set([{ n: 2, x: 220, y: 90, label: 'two', onPress: () => heard.push('now') }, { n: 3, x: 300, y: 80, label: 'three' }]);
  assert(at(220, 90) === two && document.activeElement === two, 'the same button, moved, its focus kept');
  two.click();
  eq(heard, ['now'], 'with what it does now');
  eq([...layer.el.children].map(b => b.textContent), ['2', '3'], 'the pin left out is gone');
});
