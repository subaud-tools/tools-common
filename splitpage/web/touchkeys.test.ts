import assert from 'node:assert/strict';
import { test } from 'node:test';
import { keyData, shortHeight, typed } from './touchkeys.ts';

const plain = { ctrl: false, application: false };

test('a key sends what the same key on a keyboard does', () => {
  assert.equal(keyData('Esc', plain), '\x1b');
  assert.equal(keyData('Tab', plain), '\t');
  assert.equal(keyData('ArrowUp', plain), '\x1b[A');
  assert.equal(keyData('ArrowDown', plain), '\x1b[B');
  assert.equal(keyData('ArrowRight', plain), '\x1b[C');
  assert.equal(keyData('ArrowLeft', plain), '\x1b[D');
  assert.equal(keyData('ArrowUp', { ctrl: false, application: true }), '\x1bOA');
});

test('with Ctrl an arrow says so, and Esc and Tab are as they were', () => {
  assert.equal(keyData('ArrowUp', { ctrl: true, application: false }), '\x1b[1;5A');
  assert.equal(keyData('ArrowUp', { ctrl: true, application: true }), '\x1b[1;5A');
  assert.equal(keyData('Esc', { ctrl: true, application: false }), '\x1b');
  assert.equal(keyData('Tab', { ctrl: true, application: false }), '\t');
});

test('with Ctrl lit the next character is its control character, and Ctrl goes out', () => {
  assert.deepEqual(typed('c'), { data: '\x03', ctrl: false });
  assert.deepEqual(typed('C'), { data: '\x03', ctrl: false });
  assert.deepEqual(typed('['), { data: '\x1b', ctrl: false });
  assert.deepEqual(typed(' '), { data: '\x00', ctrl: false });
});

test('a character with no control character goes as it is, and Ctrl goes out', () => {
  assert.deepEqual(typed('1'), { data: '1', ctrl: false });
  assert.deepEqual(typed('\r'), { data: '\r', ctrl: false });
});

test("a swipe's mouse report leaves Ctrl lit", () => {
  assert.deepEqual(typed('\x1b[<64;3;4M'), { data: '\x1b[<64;3;4M', ctrl: true });
});

test('the page shortens only for a keyboard over the focused terminal', () => {
  assert.equal(shortHeight({ height: 420, scale: 1 }, 820, true), 420);
  assert.equal(shortHeight({ height: 420, scale: 1 }, 820, false), null);
  assert.equal(shortHeight({ height: 420, scale: 1.5 }, 820, true), null);
  assert.equal(shortHeight({ height: 820, scale: 1 }, 820, true), null);
});
