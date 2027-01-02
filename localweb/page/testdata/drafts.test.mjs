// What a person wrote is kept until it has gone. Run by `just kit-tests`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createApi } from '../assets/api.js';
import { uploadAttachments } from '../assets/attach.js';
import { createDrafts } from '../assets/drafts.js';
import { fakeFetch } from './fakes.js';

test('discarding drops the choices and the drafts it is for, and no other draft', () => {
  const d = createDrafts();
  d.picks.set('DCSN1', 'A');
  d.restore('note:a', 'one');
  d.restore('thread:a', 'two');
  d.discard('note:');
  assert.deepEqual([d.picks.size, d.get('note:a'), d.get('thread:a')], [0, '', 'two']);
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
