// A double press where a question's action comes to stand, on fakes. Run by
// `just kit-tests`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { notTwice } from '../assets/dom.js';

// node's own EventTarget takes the press. since is when the button came to
// stand there, at is when it is pressed.
function presses(...clicks) {
  const btn = new EventTarget(), said = [];
  let since;
  notTwice(btn, { since: () => since, ignored: () => said.push('back to the start') });
  btn.addEventListener('click', () => said.push('answered'));
  for (const { after, ...click } of clicks) {
    const e = Object.assign(new Event('click'), click);
    since = e.timeStamp - after;
    btn.dispatchEvent(e);
  }
  return said;
}

test('on a touch screen a tap within half a second answers nothing, as each tap of two can count as one', t => {
  const tap = { detail: 1, pointerType: 'touch' };
  assert.deepEqual(presses({ ...tap, after: 400 }, { ...tap, after: 600 }), ['back to the start', 'answered']);
  let coarse = true;
  globalThis.matchMedia = q => ({ matches: q === '(pointer: coarse)' && coarse });
  t.after(() => { delete globalThis.matchMedia; });
  assert.deepEqual(presses({ detail: 1, after: 400 }, { detail: 0, after: 400 }), ['back to the start', 'answered'], 'a browser that names no pointer');
  coarse = false;
  assert.deepEqual(presses({ detail: 1, after: 400 }), ['answered']);
});
