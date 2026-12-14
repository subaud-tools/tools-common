// vault.js: saves and removes the signed-in person's key in billet's vault,
// straight from the browser to billet's API at the place's home origin
// (PUT and DELETE /api/me/secrets/<name>), with billet's cookie, its
// X-Billet change header and the body's hash. The value travels only in the
// PUT's body: never in a URL, a header, a log, an error or the result.
// billet's sign-in cookie lasts an hour and only billet's own page renewed
// it: a request that comes back signed out renews it once, as that page does
// (session.js), and is sent again.

// sha256 is text's SHA-256 in hex: CloudFront signs requests to billet's
// API function with origin access control, and Lambda then needs every
// request's body hash in x-amz-content-sha256 (billet's own page sends it).
async function sha256(text) {
  const sum = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)));
  return [...sum].map(b => b.toString(16).padStart(2, '0')).join('');
}

const SIGNED_OUT = 'you\'re signed out. Sign in again and press Save.';
const UNREACHED = 'billet couldn\'t be reached.';

// secretURL is billet's address for the key name at home's origin.
function secretURL(home, name) {
  return new URL(`/api/me/secrets/${encodeURIComponent(name)}`, new URL(home).origin).href;
}

// send makes one request to billet and settles {ok: true} on a 2xx, else
// {ok: false, error}: billet's JSON {error}, a 401 saying to sign in, or that
// billet couldn't be reached. A thrown error's text is never passed on.
async function send(doFetch, home, url, method, body) {
  try {
    const init = {
      method,
      credentials: 'include',
      headers: { 'X-Billet': '1', 'x-amz-content-sha256': await sha256(body) },
    };
    if (body !== '') {
      init.headers = { 'Content-Type': 'application/json', ...init.headers };
      init.body = body;
    }
    let res = await doFetch(url, init);
    if (res.status === 401 && (await renew(doFetch, home))) res = await doFetch(url, init);
    if (res.ok) return { ok: true };
    return { ok: false, error: res.status === 401 ? SIGNED_OUT : await reason(res) };
  } catch {
    return { ok: false, error: UNREACHED };
  }
}

// renew asks billet for a fresh sign-in cookie; true when it gave one.
async function renew(doFetch, home) {
  try {
    const r = await doFetch(new URL('/api/session/refresh', new URL(home).origin).href, {
      method: 'POST',
      credentials: 'include',
      headers: { 'X-Billet': '1', 'x-amz-content-sha256': await sha256('') },
    });
    return r.ok;
  } catch {
    return false;
  }
}

// vaultSave PUTs {value, source: tool} to billet's /api/me/secrets/<name> at
// home's origin. o.fetch is for tests.
export function vaultSave(o) {
  const doFetch = o.fetch || ((...a) => fetch(...a));
  let url;
  try {
    url = secretURL(o.home, o.name);
  } catch {
    return Promise.resolve({ ok: false, error: UNREACHED });
  }
  return send(doFetch, o.home, url, 'PUT', JSON.stringify({ value: o.value, source: o.tool || '' }));
}

// vaultRemove DELETEs billet's /api/me/secrets/<name> at home's origin.
// o.fetch is for tests.
export function vaultRemove(o) {
  const doFetch = o.fetch || ((...a) => fetch(...a));
  let url;
  try {
    url = secretURL(o.home, o.name);
  } catch {
    return Promise.resolve({ ok: false, error: UNREACHED });
  }
  return send(doFetch, o.home, url, 'DELETE', '');
}

// reason is billet's refusal in words: its JSON {error}, else its status.
async function reason(res) {
  try {
    const b = await res.json();
    if (b && typeof b.error === 'string' && b.error.trim()) return b.error.trim();
  } catch {
    // not JSON
  }
  return `HTTP ${res.status}`;
}
