import { test, eq, assert } from './harness.js';
import { vaultSave, vaultRemove } from '/_kit/vault.js';
import * as kit from '/_kit/kit.js';

const HOME = 'https://billet.example.test/?w=tools';
const SECRET = 'not-a-real-key-0123456789';
const URL_KEY = 'https://billet.example.test/api/me/secrets/WANDB_API_KEY';

// net is a fake fetch that records every request and answers each with the
// next of its replies (a status and a JSON body, or an Error to reject).
function net(...replies) {
  const n = {
    calls: [],
    fetch(url, init = {}) {
      n.calls.push({ url: String(url), init, body: init.body === undefined ? '' : String(init.body) });
      const r = replies.shift() || { status: 200, body: {} };
      if (r instanceof Error) return Promise.reject(r);
      if (r.status === 204) return Promise.resolve(new Response(null, { status: 204 }));
      return Promise.resolve(new Response(JSON.stringify(r.body), { status: r.status, headers: { 'Content-Type': 'application/json' } }));
    },
  };
  return n;
}

const hash = async text => [...new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)))]
  .map(b => b.toString(16).padStart(2, '0')).join('');

// noValue asserts the value is in no request but the one PUT body, and not in the result.
function noValue(n, result) {
  for (const c of n.calls) {
    assert(!c.url.includes(SECRET), 'no value in a URL');
    assert(!JSON.stringify(c.init.headers || {}).includes(SECRET), 'no value in a header');
  }
  assert(!JSON.stringify(result).includes(SECRET), 'no value in the result');
}

test('vault: the kit exports vaultSave and vaultRemove', () => {
  assert(kit.vaultSave === vaultSave && kit.vaultRemove === vaultRemove);
});

test('vault: save PUTs the value only in its body, with billet\'s cookie, change header and body hash', async () => {
  const n = net({ status: 201, body: { name: 'WANDB_API_KEY', state: 'added' } });
  const r = await vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(r, { ok: true });
  eq(n.calls.length, 1);
  const c = n.calls[0];
  eq([c.url, c.init.method, c.init.credentials], [URL_KEY, 'PUT', 'include']);
  eq(JSON.parse(c.body), { value: SECRET, source: 'diazo' });
  eq(c.init.headers['Content-Type'], 'application/json');
  eq(c.init.headers['X-Billet'], '1');
  eq(c.init.headers['x-amz-content-sha256'], await hash(c.body), 'the body\'s hash');
  noValue(n, r);
});

test('vault: a name is escaped in the path', async () => {
  const n = net({ status: 200, body: {} });
  await vaultSave({ home: HOME, name: 'A/B', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(n.calls[0].url, 'https://billet.example.test/api/me/secrets/A%2FB');
});

test('vault: a refusal returns billet\'s error, a 401 says to sign in, no reach says so', async () => {
  let n = net({ status: 400, body: { error: 'that name is not allowed' } });
  let r = await vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(r, { ok: false, error: 'that name is not allowed' });
  noValue(n, r);

  n = net({ status: 500, body: 'oops' });
  r = await vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(r, { ok: false, error: 'HTTP 500' });

  n = net({ status: 401, body: { error: 'unauthorized' } }, { status: 401, body: {} });
  r = await vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(r, { ok: false, error: 'you\'re signed out. Sign in again and press Save.' }, 'a 401 that no renewal mends');

  n = net(new Error(`failed ${SECRET}`));
  r = await vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(r, { ok: false, error: 'billet couldn\'t be reached.' });
  noValue(n, r);
});

test('vault: a save that comes back signed out renews the sign-in once and saves again', async () => {
  const n = net({ status: 401, body: { error: 'sign in again' } }, { status: 204 }, { status: 201, body: {} });
  const r = await vaultSave({ home: HOME, name: 'WANDB_API_KEY', value: SECRET, tool: 'diazo', fetch: n.fetch });
  eq(r, { ok: true });
  eq(n.calls.map(c => [c.url, c.init.method]), [[URL_KEY, 'PUT'], ['https://billet.example.test/api/session/refresh', 'POST'], [URL_KEY, 'PUT']]);
  eq(n.calls[1].body, '', 'the refresh carries no value');
  noValue(n, r);
});

test('vault: remove DELETEs the key with the empty body\'s hash', async () => {
  const n = net({ status: 204 });
  const r = await vaultRemove({ home: HOME, name: 'WANDB_API_KEY', fetch: n.fetch });
  eq(r, { ok: true });
  eq(n.calls.length, 1);
  const c = n.calls[0];
  eq([c.url, c.init.method, c.init.credentials, c.body], [URL_KEY, 'DELETE', 'include', '']);
  eq(c.init.headers['X-Billet'], '1');
  eq(c.init.headers['x-amz-content-sha256'], await hash(''));

  const refused = net({ status: 404, body: { error: 'no such secret' } });
  eq(await vaultRemove({ home: HOME, name: 'WANDB_API_KEY', fetch: refused.fetch }), { ok: false, error: 'no such secret' });
});
