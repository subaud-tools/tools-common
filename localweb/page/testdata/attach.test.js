import { test, eq, assert, fixture } from './harness.js';
import { attachBox, attachWhy, drawAttachments, uploadAttachments } from '/_kit/attach.js';
import { createDrafts } from '/_kit/drafts.js';

const png = () => new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])], 'pasted.png', { type: 'image/png' });
const pdf = () => new File(['%PDF-1.7 the statement of work'], 'SOW v2.pdf', { type: 'application/pdf' });

// A draft's files kept by key, as a tool keeps them.
function stores() {
  const m = new Map();
  return { m, store: key => ({ get: () => m.get(key) ?? [], set: v => m.set(key, v) }) };
}

function files(...fs) {
  const dt = new DataTransfer();
  for (const f of fs) dt.items.add(f);
  return dt;
}

function paste(box, ...fs) {
  const e = new ClipboardEvent('paste', { clipboardData: files(...fs), bubbles: true, cancelable: true });
  box.dispatchEvent(e);
  return e;
}

function drop(el, ...fs) {
  const dt = files(...fs);
  el.dispatchEvent(new DragEvent('dragover', { dataTransfer: dt, bubbles: true, cancelable: true }));
  const lit = el.classList.contains('kit-attach-drop');
  el.dispatchEvent(new DragEvent('drop', { dataTransfer: dt, bubbles: true, cancelable: true }));
  return lit;
}

function boxIn(store, key = 'note:a', o) {
  const box = document.createElement('textarea');
  const el = attachBox(box, store, key, o);
  fixture().append(el);
  return { box, el, strip: el.querySelector('.kit-attach') };
}

test('attachBox: a pasted image is a thumbnail and a dropped PDF a chip with its name', () => {
  const { m, store } = stores();
  const { box, el, strip } = boxIn(store('note:a'));
  eq([el.className, strip.dataset.attach, strip.hidden], ['kit-draft-box', 'note:a', true]);
  const e = paste(box, png());
  assert(e.defaultPrevented, 'an image alone pastes no text');
  eq(drop(el, pdf()), true, 'the box is outlined while a file is over it');
  eq(el.classList.contains('kit-attach-drop'), false, 'the outline goes on drop');
  eq(m.get('note:a').map(f => f.name), ['pasted.png', 'SOW v2.pdf']);
  eq(strip.hidden, false);
  eq(strip.querySelectorAll('.kit-attach-item img').length, 1);
  const chips = strip.querySelectorAll('.kit-attach-chip');
  eq([...chips].map(c => c.textContent.replace('×', '')), ['SOW v2.pdf']);
  eq(el.querySelector('.kit-attach-why').hidden, true, 'any file is taken: nothing to refuse');
});

test('attachBox: × removes that one file and leaves the other', () => {
  const { m, store } = stores();
  const { box, el, strip } = boxIn(store('k'));
  paste(box, png());
  drop(el, pdf());
  strip.querySelector('.kit-attach-chip .kit-attach-x').click();
  eq(m.get('k').map(f => f.name), ['pasted.png']);
  eq([strip.querySelectorAll('img').length, strip.querySelectorAll('.kit-attach-chip').length], [1, 0]);
  strip.querySelector('.kit-attach-x').click();
  eq([m.get('k').length, strip.hidden], [0, true]);
});

test('attachBox: text pasted with a file still goes in the box', () => {
  const { store } = stores();
  const { box } = boxIn(store('k'));
  const dt = files(pdf());
  dt.setData('text/plain', 'hello');
  const e = new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true });
  box.dispatchEvent(e);
  eq(e.defaultPrevented, false);
});

test('attachBox: a drag with no files is not taken', () => {
  const { m, store } = stores();
  const { el } = boxIn(store('k'));
  const dt = new DataTransfer();
  dt.setData('text/plain', 'words');
  const over = new DragEvent('dragover', { dataTransfer: dt, bubbles: true, cancelable: true });
  el.dispatchEvent(over);
  eq([over.defaultPrevented, el.classList.contains('kit-attach-drop'), m.has('k')], [false, false, false]);
});

test('attachBox: zoom is the tool\'s hook on each image thumbnail', () => {
  const { store } = stores();
  const seen = [];
  const zoom = (holder, img, caption) => {
    seen.push([holder.className, img.tagName, caption]);
    holder.dataset.zoomed = '1';
    return holder;
  };
  const { box, el, strip } = boxIn(store('k'), 'k', { zoom });
  paste(box, png());
  drop(el, pdf());
  // Each draw passes the image through the hook, and never the chip.
  eq([...new Set(seen.map(s => JSON.stringify(s)))], [JSON.stringify(['kit-attach-item', 'IMG', 'Screenshot 1'])]);
  eq(strip.querySelector('.kit-attach-item').dataset.zoomed, '1');
});

test('drawAttachments: every strip drawn for a key shows the same files', () => {
  const { store } = stores();
  const fx = fixture();
  const a = document.createElement('textarea');
  const b = document.createElement('textarea');
  fx.append(attachBox(a, store('k'), 'k'), attachBox(b, store('k'), 'k'));
  paste(a, png());
  const strips = fx.querySelectorAll('[data-attach="k"]');
  eq([...strips].map(s => s.querySelectorAll('img').length), [1, 1]);
  store('k').set([]);
  drawAttachments(strips[1], store('k'));
  eq([strips[1].hidden, strips[1].children.length], [true, 0]);
});

test('attachWhy: says why under every box of a draft, and clears it', () => {
  const { store } = stores();
  const { el } = boxIn(store('k'), 'k');
  const why = el.querySelector('.kit-attach-why');
  attachWhy('k', 'big.bin not saved: a file is at most 10 MB');
  eq([why.hidden, why.textContent, why.getAttribute('role')], [false, 'big.bin not saved: a file is at most 10 MB', 'alert']);
  attachWhy('k', '');
  eq(why.hidden, true);
});

test('uploadAttachments: posts each in order, shot=1 only for an image, and returns the paths', async () => {
  const calls = [];
  const fetchFn = async (url, init) => {
    calls.push([url, init.method, init.headers['Content-Type']]);
    const shot = new URL(url, location.href).searchParams.get('shot') === '1';
    return new Response(JSON.stringify({ path: shot ? 'screenshots/shot-1.png' : 'documents/SOW v2.pdf' }), { status: 200 });
  };
  const list = [png(), pdf()].map(blob => ({ blob, url: '', name: blob.name }));
  eq(await uploadAttachments(fetchFn, '/api/files', list), ['screenshots/shot-1.png', 'documents/SOW v2.pdf']);
  eq(calls, [
    ['/api/files?name=pasted.png&shot=1', 'POST', 'image/png'],
    ['/api/files?name=SOW+v2.pdf', 'POST', 'application/pdf'],
  ]);
  calls.length = 0;
  await uploadAttachments(fetchFn, '/api/files', list, false);
  eq(calls.map(c => c[0]), ['/api/files?name=pasted.png', '/api/files?name=SOW+v2.pdf'], 'asShots false: no screenshots');
});

test('uploadAttachments: throws with the server\'s reason', async () => {
  const fetchFn = async () => new Response(JSON.stringify({ error: 'a file is at most 10 MB' }), { status: 413 });
  const list = [{ blob: pdf(), url: '', name: 'big.pdf' }];
  let msg = '';
  try {
    await uploadAttachments(fetchFn, '/api/files', list);
  } catch (e) {
    msg = e.message;
  }
  eq(msg, 'big.pdf not saved: a file is at most 10 MB');
});

test('createDrafts: files wraps every box, and a tool\'s own wrap still wins', () => {
  const { m, store } = stores();
  const d = createDrafts({ files: { store } });
  const { el, box } = d.box('note:x', 'A note');
  fixture().append(el);
  eq([el.className, el.querySelector('.kit-attach').dataset.attach], ['kit-draft-box', 'note:x']);
  assert(box.parentElement === el, 'the box is inside');
  paste(box, pdf());
  eq(m.get('note:x').map(f => f.name), ['SOW v2.pdf']);
  const own = createDrafts({ files: { store }, wrap: b => { const f = document.createElement('figure'); f.append(b); return f; } });
  eq(own.box('k', 'p').el.tagName, 'FIGURE');
});
