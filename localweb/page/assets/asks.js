// asks.js: the masked sheet an agent's ask for a secret opens, on a hosted
// workspace's pages (billet). listenForAsks polls billet-agent's feed of the
// signed-in person's open asks on the page's own host (GET /_billet/asks)
// every two seconds while the page is visible, and once more when it comes
// back. An ask in the feed with no sheet open opens one, the oldest first:
// its name read-only and one password field. Save puts the value (with none
// it stays on the box) straight to
// billet's API at the place's home origin (PUT /api/me/secrets/<name>, with
// billet's cookie and its X-Billet change header), never to the tool, a URL,
// storage or the answer; on a 2xx it answers the ask saved on the page's own
// host (POST /_billet/asks/<id>/answer) and closes. A refusal keeps the sheet
// open with billet's reason in its error line. The PUT is vault.js's
// vaultSave. Cancel answers cancelled and closes. Esc and the backdrop never
// close it. A sheet whose ask has left the feed (answered on another page, or
// timed out) closes at the next poll.
//
// It listens only with a hosted place: home an absolute http(s) address.
// Anything else, a device's own pages, makes no request. Only the
// top window listens: the bar starts it only there (a page inside cast's
// split page leaves it to the split page, which starts it itself), and one
// listener runs per window.

import { h, textField } from './dom.js';
import { sheet } from './sheet.js';
import { vaultSave } from './vault.js';

const FEED = '/_billet/asks';
const EVERY = 2000;
// The listener running in this window: a new one (a page that draws its bar
// again) stops it, so one window never shows two sheets for one ask.
let running = null;

// listenForAsks starts listening for o.home (the place's home, billet's start
// page), o.workspace (the place's workspace, named on the sheet when the ask
// names none) and o.tool (the page's tool, sent as the secret's source). It
// returns { poll(), stop() }, or null when it doesn't listen. o.fetch,
// o.setTimeout and o.clearTimeout are for tests.
export function listenForAsks(o = {}) {
  let billet;
  try {
    billet = new URL(o.home || '');
  } catch {
    return null;
  }
  if (billet.protocol !== 'https:') return null; // the value only ever travels over https
  const doFetch = o.fetch || ((...a) => fetch(...a));
  const setT = o.setTimeout || ((f, ms) => setTimeout(f, ms));
  const clearT = o.clearTimeout || (id => clearTimeout(id));
  const doc = document;
  running?.stop();

  let stopped = false;
  let timer = null;
  let polling = null;
  let open = null; // { ask, sheet, input }
  const answered = new Set(); // ids answered here, until they leave the feed
  const unsent = new Map(); // id -> answer whose post didn't arrive: sent again each poll while the ask is open

  const visible = () => doc.visibilityState !== 'hidden';
  const schedule = () => {
    if (timer !== null) clearT(timer);
    timer = null;
    if (!stopped && visible()) timer = setT(() => {
      timer = null;
      if (visible()) void poll(); // hidden since: the next visibilitychange asks
    }, EVERY);
  };

  async function poll() {
    if (stopped) return;
    if (polling) return polling;
    polling = (async () => {
      let list = null;
      try {
        const res = await doFetch(FEED, { credentials: 'same-origin', headers: { Accept: 'application/json' } });
        if (res.ok) list = await res.json();
      } catch {
        // no feed this time: leave things as they are and ask again
      }
      if (!stopped && Array.isArray(list)) sync(list.filter(a => a && a.id && a.name));
    })();
    try {
      await polling;
    } finally {
      polling = null;
      schedule();
    }
  }

  function sync(list) {
    const ids = new Set(list.map(a => String(a.id)));
    for (const id of answered) if (!ids.has(id)) answered.delete(id);
    for (const [id, what] of unsent) {
      if (!ids.has(id)) unsent.delete(id);
      else void answer({ id }, what);
    }
    if (open && !ids.has(String(open.ask.id))) close();
    if (open) return;
    const next = list.find(a => !answered.has(String(a.id)));
    if (next) show(next);
  }

  function answer(ask, what) {
    const id = String(ask.id);
    answered.add(id);
    unsent.set(id, what);
    return Promise.resolve(doFetch(`${FEED}/${encodeURIComponent(id)}/answer`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ answer: what }),
    })).then(res => { if (res && res.ok) unsent.delete(id); }, () => {});
  }

  function close() {
    if (!open) return;
    const s = open.sheet;
    open.input.value = '';
    open = null;
    s.close();
  }

  function show(ask) {
    const work = ask.work ? ` (${ask.work})` : '';
    const why = ask.why ? ` ${String(ask.why).trim()}` : '';
    const end = /[.!?]$/.test(why) ? '' : '.';
    const name = textField({ label: 'Name', value: ask.name, mono: true });
    name.input.readOnly = true;
    const value = textField({ label: 'Value', mono: true, secret: true });
    let busy = false;
    const s = sheet({
      title: 'Your agent wants a secret',
      body: [
        h('p', null, 'Your agent in ', h('b', null, ask.workspace || o.workspace || ''), `${work} asked for this${why}${end}`),
        name.el,
        value.el,
      ],
      actions: [{ label: 'Save', fill: true, run: () => void save() }, { label: 'Cancel', run: cancel }],
      canDismiss: () => false,
    });
    const mine = { ask, sheet: s, input: value.input };
    open = mine;
    value.input.focus();

    // While a save is out, the value and both buttons are off: what is sent is
    // what stands there, and nothing else answers the ask.
    function saving(on) {
      busy = on;
      value.input.disabled = on;
      s.setAction(0, { disabled: on });
      s.setAction(1, { disabled: on });
    }

    async function save() {
      if (busy || open !== mine) return;
      if (!value.input.value.trim()) {
        value.input.focus();
        return;
      }
      saving(true);
      s.error();
      const r = await vaultSave({ home: o.home, name: ask.name, value: mine.input.value, tool: o.tool || '', fetch: doFetch });
      saving(false);
      if (r.ok) {
        if (open === mine) close();
        void answer(ask, 'saved');
        return;
      }
      if (open !== mine) return;
      s.error(`Not saved: ${r.error}`);
      value.input.focus();
    }

    function cancel() {
      if (open !== mine) return;
      close();
      void answer(ask, 'cancelled');
    }
  }

  const onVisible = () => {
    if (visible()) void poll();
    else schedule();
  };
  doc.addEventListener('visibilitychange', onVisible);

  const handle = {
    poll,
    stop() {
      if (running === handle) running = null;
      stopped = true;
      if (timer !== null) clearT(timer);
      timer = null;
      doc.removeEventListener('visibilitychange', onVisible);
      close();
    },
  };
  running = handle;
  void poll();
  return handle;
}
