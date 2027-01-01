import assert from 'node:assert/strict';
import { test } from 'node:test';
import { steps } from './swipe.ts';

test('a finger makes one wheel step for each five lines it moves, and keeps the rest', () => {
  assert.deepEqual(steps(100, 174, 15), { steps: 0, from: 100 });
  assert.deepEqual(steps(100, 180, 15), { steps: -1, from: 175 });
  assert.deepEqual(steps(180, 100, 15), { steps: 1, from: 105 });
});
