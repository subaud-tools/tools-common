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

test('noteAt: its send is filled, or plain where the page has a filled button of its own', async () => {
  const p = await page(1280);
  const filled = n => [...n.el.querySelectorAll('.kit-btn')].map(b => b.classList.contains('fill'));
  const a = p.open();
  eq(filled(a), [true, false]);
  a.close();
  eq(filled(p.open({ plain: true })), [false, false]);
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

const words = n => n.el.querySelector('textarea');
const said = n => n.el.querySelector('.kit-note-said').textContent;
const button = (n, label) => [...n.el.querySelectorAll('button')].find(b => b.textContent === label);
function type(p, n, text) {
  words(n).value = text;
  words(n).dispatchEvent(new p.win.Event('input', { bubbles: true }));
}
const lines = n => Array.from({ length: n }, (_, i) => `line ${i}`).join('\n');
// A send whose answer the test gives.
function answered() {
  const a = {};
  a.sent = [];
  a.onSend = text => {
    a.sent.push(text);
    return new Promise((yes, no) => { a.yes = yes; a.no = no; });
  };
  return a;
}
const soon = () => new Promise(r => setTimeout(r, 0));

test('noteAt: sixty lines typed never move it over its spot, below or above it; the text box scrolls', async () => {
  const p = await page(1280, 600);
  const n = p.open({ at: new p.win.DOMRect(100, 276, 400, 85) });
  const box = () => n.el.getBoundingClientRect();
  const top = box().top;
  eq(top, 369, 'opens below');
  const held = where => {
    assert(box().top >= 8 && box().bottom <= 592, `${where}: inside the window (${box().top} to ${box().bottom})`);
    assert(words(n).scrollHeight > words(n).clientHeight, `${where}: the text box scrolls`);
  };
  type(p, n, lines(60));
  eq(box().top, top, 'typed: still where it opened');
  held('below');
  n.move(new p.win.DOMRect(100, 275, 400, 85));
  eq(box().top, top - 1, 'moved a little: still below');
  held('moved');
  n.move(new p.win.DOMRect(100, 400, 400, 85));
  assert(box().bottom <= 392 && box().bottom > 380, `moved low: above the spot (${box().bottom})`);
  type(p, n, '');
  assert(box().bottom <= 392 && box().bottom > 380, `emptied: against the spot (${box().bottom})`);
  type(p, n, lines(60));
  assert(box().bottom <= 392, `typed above: clear of the spot (${box().bottom})`);
  held('above');
});

test('noteAt: foot is where the usable window ends, read each time it is placed', async () => {
  const p = await page(1280, 900);
  let foot = 848;
  const n = p.open({ at: new p.win.DOMRect(100, 540, 200, 20), foot: () => foot });
  const box = () => n.el.getBoundingClientRect();
  type(p, n, lines(12));
  eq(box().top, 568, 'below');
  assert(box().bottom <= 840, `above the send bar (${box().bottom})`);
  foot = 640;
  n.move(new p.win.DOMRect(100, 540, 200, 20));
  assert(box().bottom <= 532, `no room over the bar: above the spot (${box().bottom})`);
});

test('noteAt: while onSend\'s promise is out it stays, locked, and closes when it settles well', async () => {
  const p = await page(1280);
  const opener = p.doc.body.appendChild(p.doc.createElement('button'));
  opener.focus();
  const a = answered();
  let closed = 0, asked = 0;
  const n = p.open({ onSend: a.onSend, onClose: () => closed++, more: [{ label: 'Mark a region', run: () => asked++ }] });
  type(p, n, ' Make it bigger. ');
  button(n, 'Add instruction').focus();
  button(n, 'Add instruction').click();
  eq([said(n), words(n).readOnly, n.el.getAttribute('aria-busy')], ['sending…', true, 'true']);
  eq([...n.el.querySelectorAll('button')].map(b => b.disabled), [true, true, true]);
  p.key(words(n), 'Enter');
  const esc = p.key(words(n), 'Escape');
  eq([a.sent, n.el.isConnected, esc.defaultPrevented, closed], [['Make it bigger.'], true, true, 0], 'sent once, and Esc leaves it');
  a.yes();
  await soon();
  eq([n.el.isConnected, closed], [false, 1]);
  assert(p.doc.activeElement === opener, 'the focus goes back to what had it');
});

test('noteAt: a refusal shows its reason with the words kept, and they can be sent again', async () => {
  const p = await page(1280);
  const a = answered();
  let closed = 0;
  const n = p.open({ onSend: a.onSend, onClose: () => closed++, more: [{ label: 'Off', disabled: true }, { label: 'On' }] });
  type(p, n, 'Make it bigger.');
  button(n, 'Add instruction').focus();
  button(n, 'Add instruction').click();
  a.no(new Error('"age" matched 2 times'));
  await soon();
  eq([said(n), words(n).value, words(n).readOnly, closed], ['"age" matched 2 times', 'Make it bigger.', false, 0]);
  eq([...n.el.querySelectorAll('button')].map(b => b.disabled), [false, true, false, false], 'each button as it was');
  eq(p.win.getComputedStyle(n.el.querySelector('.kit-note-said')).color, danger(p), 'in the colour of a failure');
  assert(p.doc.activeElement === words(n), 'the words have the focus');
  p.key(words(n), 'Enter');
  eq([a.sent.length, said(n)], [2, 'sending…']);
  a.no('no answer');
  await soon();
  eq(said(n), 'no answer', 'a reason given as words');
  n.hold('the review has ended');
  assert(p.win.getComputedStyle(n.el.querySelector('.kit-note-said')).color !== danger(p), 'why it is held is no failure');
  n.hold(null);
  p.key(words(n), 'Enter');
  a.no(new Error(''));
  await soon();
  eq(said(n), 'not sent', 'no reason given');
  n.close();
});
function danger(p) {
  const el = p.doc.body.appendChild(p.doc.createElement('i'));
  el.style.color = 'var(--kit-danger)';
  return p.win.getComputedStyle(el).color;
}

test('noteAt: closed by the page while a send is out, a late refusal does nothing', async () => {
  const p = await page(1280);
  const a = answered();
  let closed = 0;
  const n = p.open({ onSend: a.onSend, onClose: () => closed++ });
  type(p, n, 'Make it bigger.');
  p.key(words(n), 'Enter');
  n.close();
  a.no(new Error('too late'));
  await soon();
  eq([n.el.isConnected, closed, said(n)], [false, 1, 'sending…']);
});

test('noteAt: an empty send says "say something first"', async () => {
  const p = await page(1280);
  const n = p.open();
  eq(said(n), '');
  button(n, 'Add instruction').click();
  eq([said(n), p.heard, n.el.isConnected], ['say something first', [], true]);
});

test('noteAt: say writes a line in the box, kept inside the room it has', async () => {
  const p = await page(1280, 600);
  const n = p.open({ at: new p.win.DOMRect(100, 300, 200, 40) });
  type(p, n, lines(60));
  const top = n.el.getBoundingClientRect().top;
  n.say('The page has moved on. '.repeat(40));
  const r = n.el.getBoundingClientRect();
  assert(said(n).startsWith('The page has moved on.'), 'the words');
  assert(r.top === top && r.bottom <= 592, `${r.top} to ${r.bottom}`);
  n.say('');
  eq([said(n), n.el.querySelector('.kit-note-said').offsetHeight], ['', 0], 'no line, no room taken');
});

test('noteAt: hold turns sending off and says why, until it is let go', async () => {
  const p = await page(1280);
  const n = p.open({ more: [{ label: 'Mark a region' }] });
  type(p, n, 'Make it bigger.');
  n.hold('not in the document yet');
  const off = () => [...n.el.querySelectorAll('button')].map(b => b.disabled);
  eq([said(n), off()], ['not in the document yet', [true, true, false]], 'Cancel still works');
  n.say('something else');
  p.key(words(n), 'Enter');
  eq([p.heard, n.el.isConnected, said(n)], [[], true, 'not in the document yet'], 'Enter sends nothing and says why again');
  n.hold(null);
  eq([said(n), off(), words(n).value], ['', [false, false, false], 'Make it bigger.']);
  p.key(words(n), 'Enter');
  eq(p.heard, ['Make it bigger.']);
});

test('noteAt: held while a send is out, a refusal leaves Send off', async () => {
  const p = await page(1280);
  const a = answered();
  const n = p.open({ onSend: a.onSend });
  type(p, n, 'Make it bigger.');
  p.key(words(n), 'Enter');
  n.hold('approved');
  eq(said(n), 'sending…');
  a.no(new Error('the review has ended'));
  await soon();
  eq([said(n), button(n, 'Add instruction').disabled, button(n, 'Cancel').disabled], ['the review has ended', true, false]);
});

test('noteAt: rename changes what it is on, in its label and its name', async () => {
  const p = await page(1280);
  const n = p.open({ on: 'this figure' });
  type(p, n, 'Make it bigger.');
  n.rename('a region of this figure');
  eq([n.el.querySelector('.kit-label').textContent, n.el.getAttribute('aria-label'), words(n).value],
    ['On a region of this figure', 'On a region of this figure', 'Make it bigger.']);
});

test('noteAt: show(false) puts it aside with its words kept, leaving only a line said and Esc to the page', async () => {
  const p = await page(1280);
  let asked = 0;
  const n = p.open({ onEsc: () => { asked++; return false; } });
  const at = n.el.getBoundingClientRect().top;
  type(p, n, 'Make it bigger.');
  n.show(false);
  eq(n.el.getClientRects().length, 0, 'nothing of it shows');
  n.say('drag across the figure · esc goes back');
  const strip = n.el.getBoundingClientRect();
  assert(strip.top === at && strip.height > 0 && strip.height < 80, `the line alone (${strip.top}, ${strip.height} high)`);
  eq([words(n).getClientRects().length, p.win.getComputedStyle(n.el).pointerEvents], [0, 'none'], 'a drag goes through it');
  const e = p.key(p.doc.body, 'Escape');
  eq([e.defaultPrevented, asked, n.el.isConnected], [false, 0, true], 'Esc is the page\'s');
  n.move(new p.win.DOMRect(100, 640, 200, 40));
  n.say('');
  n.show(true);
  eq([words(n).value, n.el.getBoundingClientRect().bottom <= 632], ['Make it bigger.', true], 'back, at the spot\'s new place');
  assert(p.doc.activeElement === words(n), 'with the focus');
});

test('noteAt: onEsc is asked first; true keeps the box and marks the key used', async () => {
  const p = await page(1280);
  let menu = true;
  const n = p.open({ onEsc: () => { const was = menu; menu = false; return was; } });
  type(p, n, 'Make it bigger.');
  const first = p.key(words(n), 'Escape');
  eq([first.defaultPrevented, n.el.isConnected, words(n).value], [true, true, 'Make it bigger.'], 'the menu\'s');
  const second = p.key(words(n), 'Escape');
  eq([second.defaultPrevented, n.el.isConnected], [true, false]);
});
