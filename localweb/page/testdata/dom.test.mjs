// The kit's own parts drawn in a made-up page (fakedom.js), typed in and
// pressed: what a person wrote stays, and nothing goes before its question is
// answered. Run by `just kit-tests`.
import { show, type, key, button, sheets } from './fakedom.js';
import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { listenForAsks } from '../assets/asks.js';
import { answerBar } from '../assets/answers.js';
import { draftList } from '../assets/draftlist.js';
import { createDrafts, sendBar } from '../assets/drafts.js';
import { fileEditor } from '../assets/fileeditor.js';
import { sortedList } from '../assets/frontpage.js';
import { submitOnEnter } from '../assets/enter.js';
import { noteAt } from '../assets/noteat.js';
import { createSelection } from '../assets/selection.js';
import { tagAdd } from '../assets/tags.js';
import { fakeFetch, fakeTimers, flush } from './fakes.js';

beforeEach(() => show());

// asked is the one question on the page, which reads title.
function asked(title) {
  assert.deepEqual(sheets().map(s => s.querySelector('.kit-sheet-head').textContent), [title], 'the question asked');
  return sheets()[0];
}

test('words typed in a draft\'s box are there when the page draws it again, and back in it after a refused send', () => {
  const d = createDrafts();
  show(d.box('note:a', 'Your note').el);
  type(document.querySelector('textarea'), 'my words');
  const again = d.box('note:a', 'Your note'); // an update from the agent redraws the card
  show(again.el);
  assert.equal(again.box.value, 'my words');
  assert.equal(d.take('note:a'), 'my words');
  assert.equal(again.box.value, '', 'gone to be sent');
  d.restore('note:a', 'my words');
  assert.equal(again.box.value, 'my words', 'refused: back in the box');
  assert.equal(show(d.box('note:a', 'Your note').el).querySelector('textarea').value, 'my words', 'and there at the next drawing');
});

test('an update from the agent leaves words being written in a list of drafts as they are', () => {
  const saved = [];
  const draft = (id, text) => ({ id, quote: `on ${id}`, text });
  const list = draftList({ drafts: [draft('a', 'one'), draft('b', 'two')], empty: 'none', onEdit: (id, text) => saved.push([id, text]), onDelete() {} });
  show(list.el);
  const box = () => document.querySelector('[data-draft-id="a"] textarea');
  const first = box();
  type(first, 'one, and more');
  list.redraw({ drafts: [draft('c', 'new'), draft('a', 'one, changed elsewhere')] }); // b is gone, c came, a was changed
  assert.equal(box(), first, 'the same box');
  assert.deepEqual([box().value, document.activeElement === box(), saved], ['one, and more', true, []]);
  box().blur();
  assert.deepEqual(saved, [['a', 'one, and more']], 'and they are saved when the box is left');
  list.redraw({ drafts: [draft('a', 'from elsewhere')] });
  assert.equal(box().value, 'from elsewhere', 'nothing unsaved: the update shows');
});

test('a double press on a draft\'s Discard takes that draft, not the one that moves up under it', () => {
  const gone = [];
  let drafts = ['a', 'b'].map(id => ({ id, quote: `on ${id}`, text: id }));
  const list = draftList({ drafts, empty: 'none', onEdit() {}, onDelete: id => { gone.push(id); drafts = drafts.filter(d => d.id !== id); list.redraw({ drafts }); } });
  show(list.el);
  button(document.body, 'Discard').click();
  button(document.body, 'Discard').dispatchEvent({ type: 'click', detail: 2, stopImmediatePropagation() { this.stopped = this.stoppedNow = true; }, preventDefault() {} });
  assert.deepEqual(gone, ['a']);
  button(document.body, 'Discard').click();
  assert.deepEqual(gone, ['a', 'b'], 'a press of its own takes it');
});

test('an update from the agent leaves a file being typed in as it is', () => {
  const ed = fileEditor({ name: 'notes.txt', path: '/notes.txt', text: 'before', onInput() {} });
  show(ed.el);
  const box = document.querySelector('textarea');
  type(box, 'before, and mine');
  ed.setText('the agent\'s');
  assert.equal(ed.text(), 'before, and mine');
});

// The note a reader leaves on a spot: its box, and what its send answers.
function note(onSend) {
  const n = noteAt({ at: { top: 0, left: 0, bottom: 0 }, on: 'the heading', onSend });
  return { box: n.el.querySelector('textarea'), send: () => button(n.el, 'Add instruction').click(), said: () => n.el.querySelector('.kit-note-said').textContent, el: n.el };
}

test('a note whose send is refused stays open with its words and the reason, and goes once it is sent', async () => {
  const answers = [Promise.reject(new Error('the plan changed')), Promise.resolve()];
  const sent = [];
  const n = note(text => { sent.push(text); return answers.shift(); });
  type(n.box, 'make it shorter');
  key(n.box, 'Enter', { isComposing: true });
  key(n.box, 'Enter', { keyCode: 229 });
  assert.deepEqual(sent, [], 'an Enter that picks a word sends nothing');
  n.send();
  key(n.box, 'Escape');
  assert.ok(n.el.isConnected, 'still there while the send is out');
  assert.ok(n.box.readOnly, 'and takes no words that would not go');
  await flush();
  assert.deepEqual([n.el.isConnected, n.box.value, n.box.readOnly, n.said()], [true, 'make it shorter', false, 'the plan changed']);
  n.send();
  await flush();
  assert.deepEqual([n.el.isConnected, sent], [false, ['make it shorter', 'make it shorter']]);

  const box = show(document.createElement('textarea'));
  let times = 0;
  for (let i = 0; i < 2; i++) submitOnEnter(box, () => times++); // the page drew what is round it again
  key(box, 'Enter');
  assert.equal(times, 1, 'one Enter sends once');
});

test('a tag that is refused stays in its box, and goes from it once it is taken', async () => {
  for (const [answer, left] of [[() => false, 'billet'], [async () => false, 'billet'], [async () => { throw new Error('no'); }, 'billet'], [async () => {}, '']]) {
    const el = show(tagAdd({ onAdd: answer }));
    const box = el.querySelector('input');
    type(box, 'billet');
    button(el, 'Add').click();
    await flush();
    assert.equal(box.value, left);
  }
});

test('an answer pressed takes the words in its box along and leaves them there, for the tool to clear once sent', () => {
  const heard = [];
  const box = createDrafts().box('note:a', 'Your note');
  show(answerBar({ box, answers: [{ label: 'Approve', run: text => heard.push(text) }] }));
  type(box.box, ' but shorter ');
  button(document.body, 'Approve').click();
  assert.deepEqual([heard, box.box.value], [['but shorter'], ' but shorter ']);
});

test('Discard drafts does nothing until its question is answered with Discard: not Cancel, Esc, a press outside it or a double press', async () => {
  let gone = 0;
  show(sendBar({ count: '3 drafts', hint: '', sends: 3, discard: () => gone++, send() {} }));
  const ask = () => {
    button(document.body, 'Discard drafts').click();
    const s = asked('Discard 3 drafts?');
    assert.equal(gone, 0);
    assert.equal(document.activeElement, button(s, 'Cancel'), 'an Enter by habit cancels');
    return s;
  };
  for (const leave of [
    s => button(s, 'Cancel').click(),
    () => key(document.activeElement, 'Escape'),
    () => document.querySelector('.kit-backdrop').click(),
  ]) {
    leave(ask());
    assert.deepEqual([sheets().length, gone], [0, 0]);
  }
  const s = ask();
  const second = { type: 'click', detail: 2, bubbles: true, stopImmediatePropagation() { this.stopped = this.stoppedNow = true; }, preventDefault() {} };
  button(s, 'Discard').dispatchEvent(second);
  await flush();
  assert.equal(gone, 0, 'the second press of the one that opened it');
  button(s, 'Discard').click();
  await flush();
  assert.deepEqual([sheets().length, gone], [0, 1]);
  show(sendBar({ count: '1 draft', hint: '', sends: 1, discard: () => gone++, send() {} }));
  button(document.body, 'Discard drafts').click();
  asked('Discard 1 draft?');
  assert.equal(gone, 1, 'a single one too');
});

// A list with a box on each row and a Remove picked action, as a button in the
// band or in the band's menu.
function picking(actionsMenu) {
  const removed = [];
  let band = [];
  const selection = createSelection();
  const list = sortedList({
    name: 'plans', orders: [{ value: 'name', label: 'name', compare: (a, b) => a.id.localeCompare(b.id) }],
    items: ['a', 'b', 'c', 'd'].map(id => ({ id })), empty: 'none',
    row: it => { const li = document.createElement('li'); li.append(it.id); return li; },
    band: { setSort() {}, setPicked: items => { band = items; } },
    pick: { selection, id: it => it.id, noun: 'plan', actionsMenu, actions: [{ label: 'Remove picked', danger: true, run: ids => { removed.push(...ids); } }] },
  });
  show(list.el);
  return {
    removed, list,
    tick: id => document.querySelectorAll('.kit-pickrow').find(li => li.textContent === id).querySelector('.kit-box').click(),
    press: () => (actionsMenu ? band[0].item.run() : band[0].node.click()),
  };
}

for (const menu of [false, true]) {
  test(`removing ticked rows ${menu ? 'from the menu' : 'with its button'} asks first and takes only the rows it named that are still there`, async () => {
    const p = picking(menu);
    for (const id of ['a', 'b', 'c']) p.tick(id);
    p.press();
    assert.deepEqual(p.removed, []);
    button(asked('Remove 3 plans?'), 'Cancel').click();
    await flush();
    assert.deepEqual(p.removed, []);
    p.press();
    p.tick('a'); // unticked while the question stands
    p.tick('d'); // ticked after it was asked
    p.list.set(['a', 'c', 'd'].map(id => ({ id }))); // b went meanwhile
    button(sheets()[0], 'Remove').click();
    await flush();
    assert.deepEqual(p.removed, ['c']);
    const one = picking(menu);
    one.tick('a');
    one.press();
    asked('Remove 1 plan?');
    assert.deepEqual(one.removed, [], 'a single one is asked about too');
  });
}

test('a secret typed in the sheet an agent\'s ask opens goes to billet alone, and stays in its box when billet refuses it', async () => {
  const SECRET = 'not-a-real-key-0123456789';
  const logged = [];
  const was = { ...console };
  for (const k of ['log', 'info', 'warn', 'error', 'debug']) console[k] = (...a) => logged.push(a.map(x => x?.stack ?? JSON.stringify(x) ?? String(x)).join(' '));
  try {
    const f = fakeFetch(), timers = fakeTimers();
    f.queue.push(f.json([{ id: 'ask-1', name: 'WANDB_API_KEY', why: 'to log the runs' }]));
    const asks = listenForAsks({ home: 'https://billet.example.test/?w=tools', tool: 'diazo', fetch: f.fetch, setTimeout: timers.setTimeout, clearTimeout: timers.clearTimeout });
    await flush();
    const [s] = sheets();
    const box = s.querySelectorAll('input').find(i => !i.readOnly);
    assert.equal(box.getAttribute('type'), 'password');
    type(box, SECRET);
    f.queue.push(f.json({ error: 'the vault is locked' }, 503), f.json({}, 201), f.json({}, 200));
    button(s, 'Save').click();
    await flush();
    assert.deepEqual([box.value, s.querySelector('.kit-sheet-error').textContent, s.isConnected], [SECRET, 'Not saved: the vault is locked', true]);
    button(s, 'Save').click();
    await flush();
    assert.equal(s.isConnected, false);
    assert.equal(box.value, '', 'nothing of it stays on the page');
    const [feed, refused, put, answer] = f.calls;
    assert.equal(f.calls.length, 4);
    for (const c of [refused, put]) {
      const { body, ...rest } = c.init;
      assert.deepEqual([c.url, c.init.method, JSON.parse(body).value], ['https://billet.example.test/api/me/secrets/WANDB_API_KEY', 'PUT', SECRET]);
      assert.ok(!JSON.stringify([c.url, rest]).includes(SECRET));
    }
    assert.deepEqual([answer.url, answer.init.body], ['/_billet/asks/ask-1/answer', '{"answer":"saved"}'], 'the tool hears only that it was saved');
    assert.ok(!JSON.stringify([feed, answer, logged]).includes(SECRET));
    asks.stop();
  } finally {
    Object.assign(console, was);
  }
});
