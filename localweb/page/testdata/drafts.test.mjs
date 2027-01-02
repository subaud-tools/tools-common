// What a person wrote is kept until it has gone. Run by `just kit-tests`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createApi } from '../assets/api.js';
import { uploadAttachments } from '../assets/attach.js';
import { draftWords } from '../assets/draftlist.js';
import { createDrafts } from '../assets/drafts.js';
import { submitOnEnter } from '../assets/enter.js';
import { fakeFetch } from './fakes.js';

test('a draft is taken once to be sent, and can be put back', () => {
  const d = createDrafts();
  d.restore('note:a', 'my words');
  assert.equal(d.take('note:a'), 'my words');
  assert.equal(d.take('note:a'), '', 'not sent twice');
  d.restore('note:a', 'my words');
  assert.equal(d.get('note:a'), 'my words');
});

test('a page knows it holds a draft: any choice, or any text but spaces', () => {
  const d = createDrafts();
  assert.equal(d.dirty(), false);
  d.restore('k', '  \n');
  assert.equal(d.dirty(), false);
  d.restore('k', 'x');
  assert.equal(d.dirty(), true);
  d.take('k');
  d.picks.set('DCSN1', 'A');
  assert.equal(d.dirty(), true);
});

test('discarding drops the choices and the drafts it is for, and no other draft', () => {
  const d = createDrafts();
  d.picks.set('DCSN1', 'A');
  d.restore('note:a', 'one');
  d.restore('thread:a', 'two');
  d.discard('note:');
  assert.deepEqual([d.picks.size, d.get('note:a'), d.get('thread:a')], [0, '', 'two']);
});

test('an update from the tool never replaces words not saved yet', () => {
  const w = draftWords('first');
  assert.equal(w.arrive('from elsewhere', 'first'), 'from elsewhere', 'nothing unsaved');
  assert.equal(w.saved(), 'from elsewhere');
  assert.equal(w.arrive('again from elsewhere', 'mine'), 'mine');
  assert.equal(w.saved(), 'again from elsewhere', 'what Esc puts back');
  assert.equal(w.changed('mine'), true, 'still to be saved');
});

test('a draft\'s words are saved when they changed, once', () => {
  const w = draftWords('first');
  assert.equal(w.changed('first'), false);
  assert.equal(w.changed('second'), true);
  assert.equal(w.changed('second'), false);
  assert.equal(w.saved(), 'second');
});

test('a send the tool refuses fails with its reason, so the words are not taken for sent', async () => {
  const f = fakeFetch();
  const api = createApi({ fetch: f.fetch });
  f.queue.push(f.json({ error: 'the plan changed' }, 409), new TypeError('no network'));
  await assert.rejects(api.post('/send', { text: 'x' }), { status: 409, message: 'the plan changed' });
  await assert.rejects(api.post('/send', { text: 'x' }), /no network/);
});

test('a file that was not saved stops the send and is named', async () => {
  const f = fakeFetch();
  const file = name => ({ name, url: '', blob: new Blob(['x'], { type: 'application/pdf' }) });
  const files = [file('a.pdf'), file('big.pdf')];
  f.queue.push(f.json({ path: 'documents/a.pdf' }), f.json({ path: 'documents/big.pdf' }));
  assert.deepEqual(await uploadAttachments(f.fetch, '/api/files', files), ['documents/a.pdf', 'documents/big.pdf']);
  assert.deepEqual(f.calls.map(c => [c.url, c.init.method, c.init.headers['Content-Type']]),
    [['/api/files?name=a.pdf', 'POST', 'application/pdf'], ['/api/files?name=big.pdf', 'POST', 'application/pdf']]);
  f.queue.push(f.json({ path: 'documents/a.pdf' }), f.json({ error: 'a file is at most 10 MB' }, 413));
  await assert.rejects(uploadAttachments(f.fetch, '/api/files', files), { message: 'big.pdf not saved: a file is at most 10 MB' });
  f.queue.push(f.json({}));
  await assert.rejects(uploadAttachments(f.fetch, '/api/files', files), /a\.pdf not saved/, 'an answer with no path');
});

// node's own EventTarget takes the key; pressing one in a page is checked by hand.
function press(field, o = {}) {
  const e = Object.assign(new Event('keydown', { cancelable: true }), { key: 'Enter', ...o });
  field.dispatchEvent(e);
  return e.defaultPrevented;
}

test('only a plain Enter sends: not a new line, a held key, or one that ends a composed word', () => {
  let sent = 0;
  const field = submitOnEnter(new EventTarget(), () => sent++);
  for (const o of [{ shiftKey: true }, { repeat: true }, { isComposing: true }, { keyCode: 229 }, { key: 'a' }]) {
    assert.equal(press(field, o), false, JSON.stringify(o));
  }
  assert.equal(sent, 0);
  assert.equal(press(field), true);
  assert.equal(sent, 1);
});

test('a box kept over a redraw sends once for one Enter', () => {
  const sent = [];
  const field = new EventTarget();
  submitOnEnter(field, () => sent.push('old'));
  submitOnEnter(field, () => sent.push('new'));
  press(field);
  assert.deepEqual(sent, ['new']);
});
