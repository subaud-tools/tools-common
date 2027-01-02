// A person's key goes to billet's vault and nowhere else. Run by `just kit-tests`.
import './fakedom.js';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { vaultSave, vaultRemove } from '../assets/vault.js';
import { listenForAsks } from '../assets/asks.js';
import { fakeFetch } from './fakes.js';

const HOME = 'https://billet.example.test/?w=tools';
const SECRET = 'not-a-real-key-0123456789';
const KEY_URL = 'https://billet.example.test/api/me/secrets/WANDB_API_KEY';
const sha = text => createHash('sha256').update(text).digest('hex');

const save = (f, o = {}) => vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: f.fetch, ...o });

test('a key\'s value travels only in the body of the PUT to billet', async () => {
  const f = fakeFetch();
  f.queue.push(f.json({}, 201));
  assert.deepEqual(await save(f), { ok: true });
  assert.equal(f.calls.length, 1);
  const { url, init } = f.calls[0];
  const { body, ...rest } = init;
  assert.equal(url, KEY_URL);
  assert.deepEqual(JSON.parse(body), { value: SECRET, source: 'diazo' });
  assert.deepEqual(rest, {
    method: 'PUT',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', 'X-Billet': '1', 'x-amz-content-sha256': sha(body) },
  });
});

test('a key\'s name can\'t lead the value to another address', async () => {
  const f = fakeFetch();
  f.queue.push(f.json({}));
  await save(f, { name: '../../x?y' });
  assert.equal(f.calls[0].url, 'https://billet.example.test/api/me/secrets/..%2F..%2Fx%3Fy');
});

test('a save that fails says why: billet\'s reason, or that it didn\'t answer, without the value', async () => {
  const f = fakeFetch();
  f.queue.push(f.json({ error: 'that name is not allowed' }, 400));
  assert.deepEqual(await save(f), { ok: false, error: 'that name is not allowed' });
  f.queue.push(new Error(`failed ${SECRET}`));
  assert.deepEqual(await save(f), { ok: false, error: 'no answer from billet.' });
});

test('a save that comes back signed out renews the sign-in once, without the value, and saves again', async () => {
  const f = fakeFetch();
  f.queue.push(f.json({}, 401), f.text(null, 204), f.json({}, 201));
  assert.deepEqual(await save(f), { ok: true });
  assert.deepEqual(f.calls.map(c => [c.url, c.init.method]),
    [[KEY_URL, 'PUT'], ['https://billet.example.test/api/session/refresh', 'POST'], [KEY_URL, 'PUT']]);
  assert.ok(!JSON.stringify(f.calls[1]).includes(SECRET));

  f.queue.push(f.json({}, 401), f.json({}, 401));
  assert.deepEqual(await save(f), { ok: false, error: 'you\'re signed out. Sign in again.' });
});

test('removing a key deletes that one name, and a refusal is not taken for done', async () => {
  const f = fakeFetch();
  f.queue.push(f.text(null, 204), f.json({ error: 'no such secret' }, 404));
  const remove = () => vaultRemove({ home: HOME, name: 'WANDB_API_KEY', fetch: f.fetch });
  assert.deepEqual(await remove(), { ok: true });
  const { url, init } = f.calls[0];
  assert.deepEqual([url, init.method, init.credentials, init.body ?? ''], [KEY_URL, 'DELETE', 'include', '']);
  assert.deepEqual([init.headers['X-Billet'], init.headers['x-amz-content-sha256']], ['1', sha('')]);
  assert.deepEqual(await remove(), { ok: false, error: 'no such secret' });
});

test('a page asks for a key only where its value would travel over https', () => {
  const f = fakeFetch();
  for (const home of [undefined, '', '/', 'http://billet.example.test/']) {
    const asks = listenForAsks({ home, fetch: f.fetch, setTimeout() {}, clearTimeout() {} });
    asks?.stop();
    assert.equal(asks, null, `it asks at ${home}`);
  }
  assert.equal(f.calls.length, 0);
});
