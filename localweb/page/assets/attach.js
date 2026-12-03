// attach.js: the files in a box whose text reaches an agent, pasted (Cmd+V)
// or dropped on it. Any file is taken: held in memory with the draft and
// shown under the box (an image as a thumbnail, any other file as a chip with
// its name), each with a × that removes it. Nothing reaches serve before
// Send, which uploads each (uploadAttachments: an image as a screenshot, any
// other file as a document; pageserve.SaveUpload saves it) and sends the
// paths it gets back. Lifted from diazo's shots.
import { h } from './dom.js';

// The image types a screenshot may be; any other file is a document.
const IMAGES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp'];

const isImage = f => IMAGES.includes(f.blob.type);

// Each strip as last drawn, with its store and options, so a change through
// one box redraws every strip drawn for the same draft.
const drawn = new WeakMap();

function stripsOf(key, own) {
  const out = new Set(document.querySelectorAll(`[data-attach="${CSS.escape(key)}"]`));
  if (own) out.add(own);
  return out;
}

function redraw(key, own) {
  for (const s of stripsOf(key, own)) {
    const d = drawn.get(s);
    if (d) drawAttachments(s, d.store, d.o);
  }
}

// attachBox holds a textarea with its files: the box, the strip under it and
// a line saying why an upload was refused (attachWhy). store is the draft's
// files; key names the draft, so every box drawn for it shows the same strip.
// o.zoom(holder, img, caption), the tool's own, makes a thumbnail open bigger.
export function attachBox(box, store, key, o = {}) {
  const strip = h('div', { class: 'kit-attach', 'data-attach': key });
  const why = h('p', { class: 'kit-attach-why', role: 'alert' });
  why.hidden = true;
  const el = h('div', { class: 'kit-draft-box' }, box, strip, why);
  drawAttachments(strip, store, o);

  const take = files => {
    if (!files.length) return false;
    store.set([...store.get(), ...files.map(blob => ({ blob, url: URL.createObjectURL(blob), name: blob.name }))]);
    redraw(key, strip);
    return true;
  };
  box.addEventListener('paste', e => {
    const d = e.clipboardData;
    const files = d ? [...d.files] : [];
    // A file alone pastes no text; text with it still goes in the box.
    if (take(files) && !d?.types.includes('text/plain')) e.preventDefault();
  });
  const hasFiles = e => !!e.dataTransfer?.types.includes('Files');
  el.addEventListener('dragover', e => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    el.classList.add('kit-attach-drop');
  });
  el.addEventListener('dragleave', () => el.classList.remove('kit-attach-drop'));
  el.addEventListener('drop', e => {
    el.classList.remove('kit-attach-drop');
    if (!hasFiles(e)) return;
    e.preventDefault();
    take([...(e.dataTransfer?.files ?? [])]);
  });
  return el;
}

// drawAttachments draws a draft's files into its strip: an image as a
// thumbnail, any other file as a chip with its name, each with its ×. The
// strip is hidden while there are none.
export function drawAttachments(strip, store, o = {}) {
  drawn.set(strip, { store, o });
  const files = store.get();
  strip.hidden = !files.length;
  const drop = f => () => {
    URL.revokeObjectURL(f.url);
    store.set(store.get().filter(x => x !== f));
    redraw(strip.dataset.attach ?? '', strip);
  };
  const x = (f, title, label) => h('button', { class: 'kit-attach-x', type: 'button', title, 'aria-label': label, onclick: drop(f) }, '×');
  strip.replaceChildren(...files.map((f, i) => {
    if (!isImage(f)) {
      return h('div', { class: 'kit-attach-item kit-attach-chip' },
        h('span', null, f.name ?? 'file'),
        x(f, 'Remove this file', `Remove ${f.name ?? 'file'}`));
    }
    const caption = `Screenshot ${i + 1}`;
    const img = h('img', { src: f.url, alt: caption });
    const holder = h('div', { class: 'kit-attach-item' }, img, x(f, 'Remove this screenshot', `Remove screenshot ${i + 1}`));
    return o.zoom ? o.zoom(holder, img, caption) : holder;
  }));
}

// attachWhy says why under every box drawn for a draft (an upload was
// refused), or clears it with ''.
export function attachWhy(key, text) {
  for (const s of document.querySelectorAll(`[data-attach="${CSS.escape(key)}"]`)) {
    const why = s.parentElement?.querySelector('.kit-attach-why');
    if (!why) continue;
    why.textContent = text;
    why.hidden = !text;
  }
}

// uploadAttachments posts each file to url in order, with ?name= and, when
// asShots, ?shot=1 for an image, and returns the paths serve gave them; it
// throws with serve's reason when one is refused.
export async function uploadAttachments(fetchFn, url, files, asShots = true) {
  const out = [];
  for (const f of files) {
    const q = new URLSearchParams({ name: f.name ?? '' });
    if (asShots && isImage(f)) q.set('shot', '1');
    const res = await fetchFn(`${url}?${q}`, {
      method: 'POST',
      body: f.blob,
      credentials: 'same-origin',
      headers: { 'Content-Type': f.blob.type || 'application/octet-stream' },
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok || !body.path) throw new Error(`${f.name ?? 'file'} not saved: ${body.error ?? `serve answered ${res.status}`}`);
    out.push(body.path);
  }
  return out;
}
