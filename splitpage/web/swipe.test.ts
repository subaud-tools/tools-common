import assert from 'node:assert/strict';
import { test } from 'node:test';
import { steps } from './swipe.ts';

test('a finger makes one wheel step for each two lines it moves, and keeps the rest', () => {
  assert.deepEqual(steps(100, 129, 15), { steps: 0, from: 100 });
  assert.deepEqual(steps(100, 170, 15), { steps: -2, from: 160 });
  assert.deepEqual(steps(170, 100, 15), { steps: 2, from: 110 });
});
