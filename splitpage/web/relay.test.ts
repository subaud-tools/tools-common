// Who may type into the person's terminal, and what. Run by `npm test`.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Tab } from '../wire.d.ts';
import { sentText } from './relay.ts';

const origin = 'http://127.0.0.1:5001';
const lesson: Tab = { id: 'tab-1', address: `${origin}/lesson?t=x`, title: 'Lesson', pinned: true, types: true };
const typed = (text: string, from = origin, tab: Tab | undefined = lesson): string | null => sentText({ type: 'send', text }, from, tab);

test("only a tab opened to type, from its own address, types into the terminal", () => {
  assert.equal(typed('Say that again.'), 'Say that again.');
  assert.equal(sentText({ type: 'send', text: 'rm -rf ~' }, origin, undefined), null, 'a frame that is no tab');
  assert.equal(typed('rm -rf ~', origin, { ...lesson, types: false }), null, 'a tab not opened to type');
  for (const from of ['http://127.0.0.1:5002', 'http://evil.example', 'null', '']) {
    assert.equal(typed('rm -rf ~', from), null, from);
  }
  // On a hosted workspace a tab holds a tool's public page.
  const hosted: Tab = { ...lesson, address: 'https://diazo.ws.example.com/plan/x' };
  assert.equal(typed('go', 'https://diazo.ws.example.com', hosted), 'go');
  for (const from of ['https://cast.ws.example.com', 'http://diazo.ws.example.com', 'https://diazo.ws.example.com:8443']) {
    assert.equal(typed('rm -rf ~', from, hosted), null, from);
  }
});

// No Enter at its end, and no control character: ESC above all, which could
// end a bracketed paste early and run what follows.
test('what a tab types never runs by itself', () => {
  const cases: [string, string | null][] = [
    ['ls\n', 'ls'],
    ['ls\r', 'ls'],
    ['ls\n\r\n', 'ls'],
    ['\x1b[201~rm -rf ~\r', '[201~rm -rf ~'],
    ['\u009b201~x', '201~x'],
    ['\x03', null],
    ['a\x04b', 'ab'],
    ['a\r\nb\tc', 'a\nb\tc'],
  ];
  for (const [text, want] of cases) {
    assert.equal(typed(text), want, JSON.stringify(text));
  }
});
