import assert from 'node:assert/strict';
import { test } from 'node:test';
import { steps } from './swipe.ts';

test('a finger makes one wheel step for each line it moves, and keeps the rest', () => {
  assert.deepEqual(steps(100, 114, 15), { steps: 0, from: 100 });
  assert.deepEqual(steps(100, 140, 15), { steps: -2, from: 130 });
  assert.deepEqual(steps(140, 100, 15), { steps: 2, from: 110 });
});
