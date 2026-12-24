import { test, eq, assert, fixture } from './harness.js';
import { h } from '/_kit/dom.js';
import { thread, threadMessage, timeText } from '/_kit/thread.js';

const AT = '2026-10-30T12:00:00Z';
const noteBox = () => {
  const box = document.createElement('textarea');
  return { el: box, box };
};

test('threadMessage: yours is drawn as You with where it stands', () => {
  const m = threadMessage({ id: 7, from: 'user', words: 'your note', at: AT, text: 'Why this?', state: 'working', stateLine: 'reading it' });
  eq([m.tagName, m.className, m.dataset.msg], ['LI', 'kit-thread-msg user', '7']);
  const head = m.querySelector('.kit-thread-msg-head');
  eq(head.children[0].textContent, 'You');
  eq(head.children[1].textContent, 'your note');
  assert(head.querySelector('.kit-meta').textContent, 'when it went');
  const pill = head.querySelector('.kit-pill');
  eq([pill.dataset.state, pill.textContent], ['working', 'working']);
  eq(head.querySelector('.kit-msg-line').textContent, 'reading it');
  eq(m.querySelector('.kit-thread-msg-text').textContent, 'Why this?');
});

test('threadMessage: the agent has no state to show', () => {
  const m = threadMessage({ id: 8, from: 'agent', at: AT, text: 'Because.', state: 'answered' });
  eq(m.className, 'kit-thread-msg agent');
  eq(m.querySelector('b').textContent, 'Agent');
  assert(!m.querySelector('.kit-pill'), 'no pill');
  eq(m.querySelector('.kit-thread-msg-head').children.length, 2);
});

test('threadMessage: a date it cannot read shows as it came', () => {
  eq(threadMessage({ id: 1, from: 'agent', at: 'soon' }).querySelector('.kit-meta').textContent, 'soon');
});

test('threadMessage: a link goes after the words and opens through the caller', () => {
  let opened = 0;
  const m = threadMessage({ id: 1, from: 'user', at: AT, words: 'your note', link: { text: 'DCSN1', href: '#DCSN1', open: () => opened++ } });
  const words = m.querySelector('.kit-thread-msg-head').children[1];
  eq(words.textContent, 'your note · DCSN1');
  const a = words.querySelector('a');
  eq([a.className, a.getAttribute('href')], ['kit-thread-ref', '#DCSN1']);
  const e = new MouseEvent('click', { cancelable: true, bubbles: true });
  a.dispatchEvent(e);
  eq([opened, e.defaultPrevented], [1, true]);
});

test('threadMessage: attachments come from the caller, under its text', () => {
  const shot = document.createElement('figure');
  const m = threadMessage({ id: 1, from: 'user', at: AT, text: 'see', shot }, v => v.shot);
  assert(m.lastChild === shot, 'last in the message');
});

test('threadMessage: with no renderer, the text is plain', () => {
  const m = threadMessage({ id: 1, from: 'agent', at: AT, text: '**bold**' });
  const p = m.querySelector('.kit-thread-msg-text');
  eq([p.tagName, p.className, p.textContent], ['P', 'kit-thread-msg-text', '**bold**']);
});

test('threadMessage: a renderer draws the text as the caller says', () => {
  const m = threadMessage({ id: 1, from: 'agent', at: AT, text: '**bold**' }, null, v => {
    const b = document.createElement('b');
    b.textContent = v.text.replaceAll('*', '');
    return b;
  });
  const body = m.querySelector('.kit-thread-msg-text');
  eq([body.tagName, body.className, body.innerHTML], ['DIV', 'kit-thread-msg-text kit-thread-msg-md', '<b>bold</b>']);
});

test('threadMessage: with a renderer, no text still draws no body', () => {
  let called = 0;
  const m = threadMessage({ id: 1, from: 'agent', at: AT, text: '' }, null, () => (called++, document.createElement('div')));
  eq([m.querySelector('.kit-thread-msg-text'), called], [null, 0]);
});

test('thread: the renderer reaches each message', () => {
  const t = thread({ id: 'a', name: 'n', messages: [{ id: 1, from: 'user', at: AT, text: 'x' }, { id: 2, from: 'agent', at: AT, text: 'y' }], render: m => document.createTextNode(`<${m.text}>`) });
  eq([...t.querySelectorAll('.kit-thread-msg-md')].map(d => d.textContent), ['<x>', '<y>']);
});

test('thread: its parts in order, with one message each', () => {
  const t = thread({ id: 'DCSN1', name: 'Offline sends', key: 'a/b/DCSN1', messages: [{ id: 1, from: 'agent', at: AT, text: 'x' }, { id: 2, from: 'user', at: AT, text: 'y' }], note: noteBox() });
  eq([t.className, t.dataset.thread], ['kit-thread', 'DCSN1']);
  eq([...t.children].map(c => c.className), ['kit-label', 'kit-thread-name', 'kit-key kit-thread-key', 'kit-thread-msgs', 'kit-note-line']);
  eq([t.children[0].textContent, t.children[1].textContent], ['Thread', 'Offline sends']);
  eq(t.querySelectorAll('.kit-thread-msg').length, 2);
});

test('thread: attachments reach each message', () => {
  const t = thread({ id: 'a', name: 'n', messages: [{ id: 1, from: 'user', at: AT }], attachments: () => document.createElement('figure') });
  assert(t.querySelector('.kit-thread-msg figure'), 'drawn');
});

test('thread: with no id, it asks for a card', () => {
  const t = thread({ empty: 'Select a card to see its thread.' });
  eq([t.className, t.children.length, t.firstChild.className, t.textContent], ['kit-thread', 1, 'kit-empty', 'Select a card to see its thread.']);
});

test('thread: no messages says so', () => {
  const t = thread({ id: 'a', name: 'n', messages: [] });
  eq(t.querySelector('.kit-empty').textContent, 'No messages yet.');
});

test('thread: no key, no key line', () => {
  assert(!thread({ id: 'decisions', name: 'n', messages: [] }).querySelector('.kit-thread-key'), 'none');
});

test('thread: the key copies the link to the card, then says so', async () => {
  const wrote = [];
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async s => wrote.push(s) } });
  try {
    const t = thread({ id: 'plan', link: 'overview', name: 'n', key: 'a/b/plan', messages: [] });
    const b = t.querySelector('.kit-thread-key button');
    eq([b.className, b.title, b.textContent], ['kit-label-link', 'Copy link', 'a/b/plan']);
    b.click();
    await Promise.resolve();
    await Promise.resolve();
    eq(wrote, [`${location.origin}${location.pathname}${location.search}#overview`]);
    eq(b.textContent, 'Copied');
  } finally {
    delete navigator.clipboard;
  }
});

test('thread: read only, the key is plain and there is no note box', () => {
  const t = thread({ id: 'a', name: 'n', key: 'a/b/c', messages: [], readOnly: true, note: noteBox() });
  eq(t.querySelector('.kit-thread-key').textContent, 'a/b/c');
  assert(!t.querySelector('.kit-thread-key button'), 'no copy');
  assert(!t.querySelector('.kit-note-line'), 'no note');
});

test('thread: Enter in the note box sends, and so does its button', () => {
  let sent = 0;
  const note = { ...noteBox(), send: () => sent++ };
  const t = thread({ id: 'a', name: 'n', messages: [], note });
  note.box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  eq(sent, 1);
  const b = t.querySelector('.kit-note-line .kit-btn');
  eq(b.textContent, 'Send note');
  b.click();
  eq(sent, 2);
});

test('thread: the note button takes a label', () => {
  const t = thread({ id: 'a', name: 'n', messages: [], note: { ...noteBox(), send: () => {}, label: 'Send' } });
  eq(t.querySelector('.kit-note-line .kit-btn').textContent, 'Send');
});

test('thread: the note button defaults to Send note', () => {
  const t = thread({ id: 'a', name: 'n', messages: [], note: { ...noteBox(), send: () => {} } });
  eq(t.querySelector('.kit-note-line .kit-btn').textContent, 'Send note');
});

test('thread: the column draws messages with their edge', () => {
  const t = thread({ id: 'a', name: 'n', messages: [{ id: 1, from: 'agent', at: AT }] });
  fixture().append(t);
  eq(getComputedStyle(t.querySelector('.kit-thread-msg')).borderLeftWidth, '3px');
});

test('thread: with no messages given, it says there are none', () => {
  const t = thread({ id: 'a', name: 'Example' });
  eq(t.querySelector('.kit-empty').textContent, 'No messages yet.');
});

test('thread: the room under its last part is the room over its first', () => {
  const t = thread({ id: 'DCSN1', name: 'Which?', messages: [] });
  fixture().append(t);
  const r = t.getBoundingClientRect(), kids = [...t.children];
  eq(Math.round(kids[0].getBoundingClientRect().top - r.top), Math.round(r.bottom - kids.at(-1).getBoundingClientRect().bottom));
  fixture().replaceChildren();
});

test('timeText: the clock today, the date this year, the year before that', () => {
  const now = new Date(2026, 11, 23, 18, 0);
  const at = (...d) => timeText(new Date(...d), { now });
  const has = (s, ...parts) => assert(parts.every(p => s.includes(p)), `${s} has ${parts}`);
  assert(!at(2026, 11, 23, 16, 5).includes('23'), 'today is the clock alone');
  has(at(2026, 11, 23, 16, 5), '05');
  has(at(2026, 11, 3, 16, 5), 'Dec', '3', '05');
  assert(!at(2026, 11, 3, 16, 5).includes('2026'), 'no year in this one');
  has(at(2025, 11, 3, 16, 5), 'Dec', '3', '2025');
  eq([timeText(new Date(2026, 11, 23, 1), { now, day: true }), timeText('soon'), timeText('')], ['Today', 'soon', '']);
  assert(!timeText(new Date(2026, 11, 3, 16, 5), { now, day: true }).includes('05'), 'day has no clock');
});

test('thread: an action sits at the name\'s right end, and a status over the note box', () => {
  let closed = 0;
  const box = h('textarea', { class: 'kit-note' });
  const t = thread({ id: 'a', name: 'Agent · Install Go', messages: [], actions: [{ label: 'Close', run: () => closed++, data: { action: 'close-thread' } }],
    status: h('p', { class: 'mine' }, 'working'), note: { el: box, box, send() {} } });
  fixture().append(t);
  t.querySelector('[data-action="close-thread"]').click();
  eq(closed, 1);
  assert(t.querySelector('.mine').nextElementSibling.matches('.kit-note-line'), 'the status is right over the box');
  const [name, act] = t.querySelector('.kit-thread-top').children;
  assert(act.getBoundingClientRect().left > name.getBoundingClientRect().left && act.getBoundingClientRect().top < name.getBoundingClientRect().bottom, 'on the name\'s line');
});
