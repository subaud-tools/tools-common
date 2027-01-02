// Nothing is deleted or discarded before its question is answered: ask stands
// in for the kit's confirm sheet. Run by `just kit-tests`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { notTwice } from '../assets/dom.js';
import { askDiscard } from '../assets/drafts.js';
import { pressPicked } from '../assets/frontpage.js';
import { oneAnswer, startsOn } from '../assets/sheet.js';

test('Discard drafts asks first, naming how many, and discards only once answered', async () => {
  let gone = 0;
  const asked = [];
  const press = sends => askDiscard({ sends, discard: () => gone++ }, q => asked.push(q));
  press(3);
  press(1);
  assert.deepEqual(asked.map(q => q.title), ['Discard 3 drafts?', 'Discard 1 draft?']);
  assert.equal(gone, 0);
  await asked[0].run();
  assert.equal(gone, 1);
});

// A list with rows ticked, and a Remove picked action that deletes them.
function remove(ticked) {
  const removed = [], asked = [];
  const a = { label: 'Remove picked', danger: true, run: ids => { removed.push(...ids); } };
  pressPicked(a, { mine: () => ticked, one: 'plan', many: 'plans', ask: q => asked.push(q) });
  return { removed, asked };
}

test('removing ticked rows asks first, naming how many, and removes only once answered', () => {
  const { removed, asked } = remove(['a', 'b']);
  assert.deepEqual([asked.length, asked[0].title, asked[0].action], [1, 'Remove 2 plans?', { label: 'Remove', tone: 'danger' }]);
  assert.deepEqual(removed, []);
  asked[0].run();
  assert.deepEqual(removed, ['a', 'b']);
});

test('removing takes only the rows its question named that are still ticked', () => {
  const ticked = ['a', 'b'];
  const { removed, asked } = remove(ticked);
  ticked.splice(0, 2, 'b', 'c');
  asked[0].run();
  assert.deepEqual(removed, ['b']);
});

test('removing does nothing when no row its question named is ticked any more', () => {
  const ticked = ['a'];
  let ran = 0;
  let q;
  pressPicked({ label: 'Remove picked', danger: true, run: () => { ran++; } }, { mine: () => ticked, one: 'plan', many: 'plans', ask: o => { q = o; } });
  ticked.length = 0;
  q.run();
  assert.equal(ran, 0);
});

test('a question that takes something away never starts on the button that does it, so Enter by habit does nothing', () => {
  assert.equal(startsOn('danger', false), 'cancel');
  assert.equal(startsOn('danger', true), 'field');
});

test('any other question starts on its action, as it did', () => {
  assert.equal(startsOn('fill', false), 'action');
  assert.equal(startsOn('fill', true), 'action');
});

test('a question holds while its action runs, and lets go with the reason once it fails', async () => {
  let fail, ran = 0;
  const said = [];
  const a = oneAnswer({
    run: () => { ran++; return new Promise((_, no) => { fail = no; }); },
    hold: on => said.push(on ? 'held' : 'let go'),
    done: () => said.push('closed'),
    failed: why => said.push(why),
  });
  assert.equal(a.busy(), false);
  const out = a.press();
  a.press();
  assert.deepEqual([a.busy(), ran, said], [true, 1, ['held']]);
  fail(new Error('the vault is locked'));
  await out;
  assert.deepEqual([a.busy(), said], [false, ['held', 'let go', 'the vault is locked']]);
});

test('a question whose action worked closes, and holds until it has', async () => {
  const said = [];
  const a = oneAnswer({ run: async () => {}, hold: on => said.push(on), done: () => said.push(`closed, ${a.busy() ? 'held' : 'let go'}`), failed: why => said.push(why) });
  await a.press();
  assert.deepEqual(said, [true, 'closed, held']);
});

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

test('the second press of a double press answers nothing and puts the focus back; a single one or a key answers at once', () => {
  assert.deepEqual(presses({ detail: 2, pointerType: 'mouse', after: 900 }), ['back to the start']);
  assert.deepEqual(presses({ detail: 1, pointerType: 'mouse', after: 5 }, { detail: 0, pointerType: '', after: 5 }), ['answered', 'answered']);
});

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
