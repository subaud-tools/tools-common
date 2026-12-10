// JSON API client for a tool's /api/. A browser page is authenticated by
// localweb's HttpOnly cookie, and a same-origin fetch write carries the Origin
// localweb requires, so the page never handles the token. A caller that has
// the token (a test, a non-browser client) passes it and it is sent as
// X-Local-Token.
//
// A 401 means this page's cookie no longer matches the server's token (the
// token is kept across restarts, so it changed or the cookie went): the
// error's isStale is true, and onStale (if given) is called once, so the page
// can show it signed out (bar's setLive('stale') with no text, which offers
// Sign in again).
//
// Every API response carries the serve's build (pageserve's X-Tool-Build).
// onNewBuild (if given) is called once, when one differs from the first this
// page saw, so the page can offer a reload. live()'s onNewBuild hears a stale
// event instead, which comes while this serve still runs the old code: say a
// newer build is installed, but don't reload then, since the same page comes
// back. newBuild() calls onNewBuild, for a page that has heard it another way.
//
// An answer carrying billet's X-Billet-Signin (signin.js) means the billet
// workspace's sign-in ended, whatever its status: the request throws an
// ApiError whose isSignInEnded is true and whose message is "Your billet
// sign-in ended", never the answer's body, and signin.js stops the page's
// live updates and goes to sign in or has the bar offer it. opts.window is
// the window it acts on (tests); pages leave it out.
import { signInSeen, SIGNIN_TEXT } from './signin.js';

export class ApiError extends Error {
  #signInEnded;

  constructor(status, message, o = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.#signInEnded = !!o.signInEnded;
  }

  /** The answer carried billet's X-Billet-Signin: the workspace's sign-in ended. */
  get isSignInEnded() {
    return this.#signInEnded;
  }

  /** 401: this page's cookie no longer matches the server's token: signed out. */
  get isStale() {
    return this.status === 401;
  }
}

export function createApi(opts = {}) {
  const base = opts.base ?? '/api';
  const doFetch = opts.fetch || ((...a) => fetch(...a));
  let staleSeen = false;
  let firstBuild = null;
  let newBuildSeen = false;

  function newBuild() {
    if (newBuildSeen) return;
    newBuildSeen = true;
    if (opts.onNewBuild) opts.onNewBuild();
  }

  async function request(method, path, body, query) {
    let url = base + path;
    if (query) {
      const q = new URLSearchParams(query).toString();
      if (q) url += (url.includes('?') ? '&' : '?') + q;
    }
    const headers = {};
    if (opts.token) headers['X-Local-Token'] = opts.token;
    const init = { method, headers, credentials: 'same-origin' };
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(body);
    }
    const res = await doFetch(url, init);
    const build = res.headers?.get('X-Tool-Build');
    if (build) {
      firstBuild ??= build;
      if (build !== firstBuild) newBuild();
    }
    if (signInSeen(res, opts.window)) throw new ApiError(res.status, SIGNIN_TEXT, { signInEnded: true });
    const text = res.status === 204 ? '' : await res.text();
    if (!res.ok) {
      let message = text.trim();
      try {
        const j = JSON.parse(text);
        if (j && typeof j.error === 'string') message = j.error;
      } catch {
        // plain text (localweb's http.Error): keep it
      }
      const err = new ApiError(res.status, message || res.statusText || `HTTP ${res.status}`);
      if (err.isStale && !staleSeen) {
        staleSeen = true;
        if (opts.onStale) opts.onStale(err);
      }
      throw err;
    }
    return text ? JSON.parse(text) : null;
  }

  return {
    get: (path, query) => request('GET', path, undefined, query),
    post: (path, body) => request('POST', path, body),
    put: (path, body) => request('PUT', path, body),
    del: path => request('DELETE', path),
    newBuild,
  };
}
