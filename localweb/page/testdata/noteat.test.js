import { test, eq, assert, fixture } from './harness.js';

// A window of its own (an iframe width wide), with the kit loaded in it.
async function page(width, height = 700) {
  const f = document.createElement('iframe');
  f.style.cssText = `width:${width}px;height:${height}px;border:0;display:block`;
  f.srcdoc = `<!doctype html><link rel="stylesheet" href="/_kit/kit.css"><body>
    <script type="module">import * as kit from '/_kit/kit.js'; window.kit = kit;</script>`;
  fixture().append(f);
  for (let i = 0; i < 200 && !f.contentWindow.kit; i++) await new Promise(r => setTimeout(r, 20));
  const win = f.contentWindow;
  const heard = [];
  const open = (o = {}) => win.kit.noteAt({ on: 'heading · Dot the cow', at: new win.DOMRect(100, 100, 200, 40), onSend: t => heard.push(t), ...o });
  const key = (el, k) => {
    const e = new win.KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true });
    el.dispatchEvent(e);
    return e;
  };
  return { win, doc: win.document, heard, open, key };
}

test('noteAt: below the spot, above it near the window\'s foot, and never outside the window at 390', async () => {
  const wide = await page(1280);
  const n = wide.open();
  const box = () => n.el.getBoundingClientRect();
  assert(n.el.matches('.kit-float'), 'a kit-float');
  eq([box().width, box().left], [320, 100]);
  assert(box().top >= 140 && box().top < 160, `below the spot (${box().top})`);
  assert(wide.doc.activeElement === n.el.querySelector('textarea'), 'the box has the focus');
  n.move(new wide.win.DOMRect(100, 640, 200, 40));
  assert(box().bottom <= 640 && box().bottom > 620, `above the spot (${box().bottom})`);
  n.close();
  const phone = await page(390);
  for (const at of [[-40, -60, 20, 20], [370, 10, 60, 20], [300, 690, 80, 60], [0, 0, 390, 700]]) {
    const p = phone.open({ at: new phone.win.DOMRect(...at) });
    const r = p.el.getBoundingClientRect();
    assert(r.left >= 8 && r.top >= 8 && r.right <= 382 && r.bottom <= 692, `at ${at}: ${r.left},${r.top} to ${r.right},${r.bottom}`);
    p.close();
  }
});

test('noteAt: Enter sends the trimmed words once, an empty box sends nothing, Esc closes and is marked used', async () => {
  const p = await page(1280);
  let closed = 0;
  const n = p.open({ onClose: () => closed++ });
  const box = n.el.querySelector('textarea');
  box.value = '  \n ';
  p.key(box, 'Enter');
  eq([p.heard, n.el.isConnected], [[], true], 'empty: nothing sent, still open');
  box.value = '  Make it bigger. ';
  p.key(box, 'Enter');
  p.key(box, 'Enter');
  eq([p.heard, n.el.isConnected, closed], [['Make it bigger.'], false, 1]);
  const again = p.open({ onClose: () => closed++ });
  const e = p.key(again.el.querySelector('textarea'), 'Escape');
  eq([again.el.isConnected, e.defaultPrevented, closed, p.heard.length], [false, true, 2, 1]);
});

test('noteAt: more\'s buttons come between send and Cancel', async () => {
  const p = await page(1280);
  const n = p.open({ more: [{ label: 'Open the picture', run() {} }, { label: 'Use my own', run() {} }] });
  eq([...n.el.querySelectorAll('button')].map(b => b.textContent), ['Add instruction', 'Open the picture', 'Use my own', 'Cancel']);
  eq(n.el.querySelector('.kit-label').textContent, 'On heading · Dot the cow');
  eq(n.el.querySelector('textarea').placeholder, 'What should change here?');
});

test('noteAt: with many lines in a 390px-high window, the whole box and its buttons stay inside the window', async () => {
  const p = await page(1180, 390);
  const frame = p.win.frameElement;
  const inside = (n, words) => {
    for (const el of [n.el, ...n.el.querySelectorAll('button')]) {
      const r = el.getBoundingClientRect();
      assert(r.top >= 8 && r.bottom <= 382, `${words}: ${el.className} is at ${r.top} to ${r.bottom}`);
    }
    const box = n.el.querySelector('textarea');
    assert(box.scrollHeight > box.clientHeight, `${words}: the text box scrolls`);
  };
  const fill = n => {
    const box = n.el.querySelector('textarea');
    box.value = Array.from({ length: 40 }, (_, i) => `line ${i}`).join('\n');
    box.dispatchEvent(new p.win.Event('input', { bubbles: true }));
  };
  const n = p.open();
  fill(n);
  inside(n, 'typed in a short window');
  n.close();
  // The keyboard comes up once the box has the focus, so the window shortens
  // under it. (The runner never draws, so the resize is sent by hand.)
  frame.style.height = '700px';
  const later = p.open();
  fill(later);
  frame.style.height = '390px';
  p.win.visualViewport.dispatchEvent(new p.win.Event('resize'));
  inside(later, 'the window shortened');
});
