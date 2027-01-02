// Nothing is deleted or discarded before its question is answered: ask stands
// in for the kit's confirm sheet. Run by `just kit-tests`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { askDiscard } from '../assets/drafts.js';
import { pressPicked } from '../assets/frontpage.js';
import { startsOn } from '../assets/sheet.js';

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
