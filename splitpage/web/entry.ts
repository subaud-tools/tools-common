// The split page: the kit's quieter bar across the top (bar.ts), xterm.js over the
// tool's terminal websocket on the left under its own header, the tabs on the
// right, and a divider between them. The wire is splitpage's
// (wire.go): binary frames carry terminal bytes both ways, a text frame from
// here is a resize, and the first frame from the server is the replay.

import { FitAddon } from '@xterm/addon-fit';
import { Unicode11Addon } from '@xterm/addon-unicode11';
import { WebLinksAddon } from '@xterm/addon-web-links';
import { WebglAddon } from '@xterm/addon-webgl';
import { Terminal } from '@xterm/xterm';
import type { PasteResponse, Resize } from '../wire.d.ts';
import { type BarView, startBar } from './bar.ts';
import { handleKey } from './keys.ts';
import {
  afterTabs,
  afterTyped,
  arrow,
  edge,
  firstList,
  layoutKey,
  leaveTo,
  narrowQuery,
  released,
  type State,
  storedLayout,
  storedWidth,
  tabChange,
  termShows,
  terminalPress,
  widthKey,
} from './layout.ts';
import { sentText } from './relay.ts';
import { frameSignIn, goesBySelf, signInAddress, signInHeader, socketScheme, typedBox } from './socket.ts';
import { linesPerStep, steps } from './swipe.ts';
import { startTabs, type TabsView } from './tabs.ts';
import { keyData, shortHeight, type TouchKey, typed } from './touchkeys.ts';

const fontFamily =
  'ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace';
const encoder = new TextEncoder();
// wire.go's close codes.
const closeNoSession = 4404;
const closeReplaced = 4409;
const closeStopped = 4410;
// The image types POST /api/split/paste takes.
const pasteTypes = ['image/png', 'image/jpeg', 'image/gif', 'image/webp'];

// What the tool filled in (splitpage.Config). The page is authenticated by
// localweb's cookie, so no address here carries a token. A page opened with
// ?session= is for that session (cast serves many from one server), and its
// own query goes on to the terminal socket.
const pageQuery = new URLSearchParams(location.search);
pageQuery.delete('t');
// take=1 in the page's own address (a tool opening its window) takes the
// terminal once: it leaves the address, so a reload or a window the browser
// restores never takes it again.
const takeOnLoad = pageQuery.get('take') === '1';
if (pageQuery.has('take')) {
  pageQuery.delete('take');
  const kept = pageQuery.toString();
  history.replaceState(null, '', location.pathname + (kept ? `?${kept}` : '') + location.hash);
}
const socketPath = document.body.dataset.socket ?? '';
const session = pageQuery.get('session') ?? document.body.dataset.session ?? '';
const canRestart = document.body.dataset.restart === 'true';
const canTake = document.body.dataset.take === 'true';
const script = document.body.dataset.script ?? '';
const withSession = (path: string): string =>
  `${path}?session=${encodeURIComponent(session)}`;

// socketURL is the terminal socket's address: Config.Socket with the page's
// own query and the session added, and take=1 when taking the terminal from
// another page.
function socketURL(take: boolean): string {
  const [path, own = ''] = socketPath.split('?', 2);
  const q = new URLSearchParams(own);
  for (const [k, v] of pageQuery) q.set(k, v);
  q.set('session', session);
  if (take) q.set('take', '1');
  return `${socketScheme(location.protocol)}//${location.host}${path}?${q}`;
}

const notice = document.getElementById('stopped')!;
const noticeText = document.getElementById('stopped-text')!;
const startAgain = document.getElementById('start-again') as HTMLButtonElement;
const takeHere = document.getElementById('take-here') as HTMLButtonElement;
const reloadPage = document.getElementById('reload-page') as HTMLButtonElement;
reloadPage.addEventListener('click', () => location.reload());

// showNotice says text, with one of the three buttons or none.
function showNotice(text: string, button: HTMLButtonElement | null = null): void {
  noticeText.textContent = text;
  startAgain.hidden = button !== startAgain;
  takeHere.hidden = button !== takeHere;
  reloadPage.hidden = button !== reloadPage;
  notice.hidden = false;
  button?.focus();
}

// billet's sign-in for the workspace ended (socket.ts): the split page's own
// answers (its reconnect's check among them) and its frames' kit pages (the
// kit's {type: "kit.signin", to}) tell it, and it says so once in its bar.
// It goes to billet's start page by itself, coming back to its own address,
// only as the whole tab with no tool tab open and no typed text on its own
// page (goesBySelf): a tool frame's boxes are another origin's, out of its
// reach. Otherwise Sign in waits for a press. Either moves the whole tab.
// The terminal keeps its last output.
let signInTo = '';
function typedOnPage(): boolean {
  for (const el of document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('textarea, input')) {
    // xterm's own box only ever holds what is on its way to the program
    if (el.classList.contains('xterm-helper-textarea')) continue;
    if (typedBox({ localName: el.localName, type: el.getAttribute('type') ?? '', value: el.value, defaultValue: el.defaultValue, readOnly: el.readOnly, disabled: el.disabled })) return true;
  }
  return false;
}
function goToSignIn(): void {
  if (signInTo !== '') leave(signInAddress(signInTo, location.href));
}
function endSignIn(to: string): void {
  if (signInTo !== '') return;
  signInTo = to;
  let whole = true;
  try {
    whole = window.top === window.self;
  } catch {
    whole = false;
  }
  const going = goesBySelf({ whole, tabs: tabs?.list().tabs?.length ?? 0, typed: typedOnPage() });
  bar?.signInEnded(going, goToSignIn);
  if (going) goToSignIn();
}
// signedOut says whether res is billet's sign-in answer, and shows it if so.
function signedOut(res: Response): boolean {
  const to = signInHeader(res.headers);
  if (to === null) return false;
  endSignIn(to);
  return true;
}
addEventListener('message', (ev) => {
  if (!tabs?.from(ev.source)) return; // only its own frames' pages
  const to = frameSignIn(ev.data, bar?.home() ?? '');
  if (to !== null) endSignIn(to);
});

// leave takes the whole tab to href. The browser suite stands in its own
// (window.splitPageLeave) to see a leave the browser doesn't follow.
function leave(href: string): void {
  const stand = (window as { splitPageLeave?: (href: string) => void }).splitPageLeave;
  if (stand) stand(href);
  else location.assign(href);
}

// Once the server has gone nothing replaces this notice until it answers again
// (an update restarts it): the page asks every two seconds, and then the
// terminal connects where it was. The server keeps its tabs in memory, so after
// a restart its list is empty and the frames close.
// away says a proxy answered for a server that isn't there (billet's 502).
const away = (res: Response): boolean => res.status >= 500;
let serverGone = false;
// The session ended: nothing more comes for it, so the page holds no stream
// open. A tool's own script and pages ask splitPage.ended(), and the window
// hears splitpage:ended once.
let sessionEnded = false;
function endSession(): void {
  sessionEnded = true;
  tabs?.end();
  dispatchEvent(new Event('splitpage:ended'));
}
let reconnect = (): void => {}; // set by startTerminal
function sayServerGone(): void {
  if (serverGone) return;
  serverGone = true;
  showNotice('Server stopped');
  const ask = async (): Promise<void> => {
    let res: Response;
    try {
      res = await fetch(withSession('/api/split/tabs'));
      if (away(res)) throw new Error(`HTTP ${res.status}`);
    } catch {
      setTimeout(() => void ask(), 2000);
      return;
    }
    serverGone = false;
    notice.hidden = true;
    if (signedOut(res)) return;
    tabs?.listen();
    reconnect();
  };
  setTimeout(() => void ask(), 2000);
}

// A browser that keeps no storage (or refuses it) still shows the page.
function stored(storage: () => Storage, key: string): string | null {
  try {
    return storage().getItem(key);
  } catch {
    return null;
  }
}
function keep(storage: () => Storage, key: string, value: string): void {
  try {
    storage().setItem(key, value);
  } catch {
    // not kept: the page still works for this load
  }
}

// The layout (layout.ts): a closed side lasts for the browser tab, and the
// divider's width is kept per page address.
const body = document.body;
const widthAt = widthKey(location.host, location.pathname);
const narrowMedia = matchMedia(narrowQuery);
let state: State = {
  layout: storedLayout(stored(() => sessionStorage, layoutKey)),
  narrow: narrowMedia.matches,
  view: 'terminal',
  known: false,
};
const keptWidth = storedWidth(stored(() => localStorage, widthAt));
if (keptWidth !== null) body.style.setProperty('--term-width', `${keptWidth}px`);
// termShown fits the terminal and says its size, once, as it shows again:
// set by startTerminal.
let termShown = (): void => {};

const closeTerm = document.getElementById('close-term') as HTMLButtonElement;
const closeTabs = document.getElementById('close-tabs') as HTMLButtonElement;
const termToggle = document.getElementById('term-toggle') as HTMLButtonElement;
const termClose = document.getElementById('term-close') as HTMLButtonElement;
document.getElementById('term-name')!.textContent = `terminal · ${session}`;
// Set once the tabs and the bar have started; draw runs before.
let tabs: TabsView | null = null;
let bar: BarView | null = null;

function draw(): void {
  body.dataset.layout = state.layout;
  // A narrow page shows neither side until it has heard its tabs.
  body.dataset.view = state.known || !state.narrow ? state.view : '';
  body.classList.toggle('narrow', state.narrow);
  // The Terminal button is highlighted while the terminal shows.
  const shows = termShows(state);
  termToggle.classList.toggle('on', shows);
  termToggle.setAttribute('aria-pressed', String(shows));
  const pagesShow = state.narrow ? body.dataset.view === 'pages' : state.layout !== 'tabs-closed';
  if (tabs && bar) bar.draw(tabs.list(), pagesShow);
  const left = state.layout === 'tabs-closed' ? 'Open the tabs' : 'Close the terminal';
  const right = state.layout === 'term-closed' ? 'Open the terminal' : 'Close the tabs';
  closeTerm.title = left;
  closeTerm.setAttribute('aria-label', left);
  closeTabs.title = right;
  closeTabs.setAttribute('aria-label', right);
}

// apply moves the page to next: it keeps a changed layout, draws it, and fits
// the terminal if it has just come back.
function apply(next: State): void {
  const was = termShows(state);
  if (next.layout !== state.layout) keep(() => sessionStorage, layoutKey, next.layout);
  state = next;
  draw();
  if (!was && termShows(state)) termShown();
}

// keepAboveKeyboard gives the page the height an on-screen keyboard leaves
// while the terminal is typed in, so the row of keys and the line under the
// cursor stay above it. The terminal fits itself to what is left.
function keepAboveKeyboard(): void {
  const view = window.visualViewport;
  if (!view) return;
  let focused = false;
  const fitPage = (): void => {
    const height = shortHeight(view, innerHeight, focused);
    body.style.height = height === null ? '' : `${height}px`;
    // Little is left above a keyboard: the terminal gets the bar's and its header's room.
    body.classList.toggle('typing', height !== null);
    if (height !== null) scrollTo(0, 0); // Safari scrolls the page to the cursor
  };
  const term = document.getElementById('term')!;
  for (const type of ['focusin', 'focusout']) {
    term.addEventListener(type, () => {
      focused = type === 'focusin';
      fitPage();
    });
  }
  view.addEventListener('resize', fitPage);
  view.addEventListener('scroll', fitPage);
}

// startSwipe makes one finger's move up or down in the terminal wheel steps,
// which xterm passes to the program as it does a mouse's.
function startSwipe(term: Terminal): void {
  const panel = document.getElementById('term-screen')!;
  let from: number | null = null; // where the next step counts from
  const start = (ev: TouchEvent): void => {
    from = ev.touches.length === 1 ? ev.touches[0]!.clientY : null;
  };
  for (const type of ['touchstart', 'touchend', 'touchcancel'] as const) panel.addEventListener(type, start, { passive: true });
  panel.addEventListener(
    'touchmove',
    (ev) => {
      const finger = ev.touches[0];
      const screen = panel.querySelector('.xterm-screen');
      // A terminal hidden mid-swipe has no lines to count.
      if (from === null || !finger || !screen?.clientHeight) return;
      const moved = steps(from, finger.clientY, screen.clientHeight / term.rows);
      from = moved.from;
      if (moved.steps === 0) return; // it may still be a tap
      ev.preventDefault();
      for (let i = 0; i < Math.abs(moved.steps); i++) {
        screen.dispatchEvent(
          new WheelEvent('wheel', {
            deltaY: Math.sign(moved.steps) * linesPerStep,
            deltaMode: WheelEvent.DOM_DELTA_LINE,
            clientX: finger.clientX,
            clientY: finger.clientY,
            bubbles: true,
            cancelable: true,
          }),
        );
      }
    },
    { passive: false },
  );
}

function startTerminal(): void {
  const term = new Terminal({
    fontFamily,
    fontSize: 13,
    allowProposedApi: true,
    macOptionIsMeta: true,
    macOptionClickForcesSelection: true,
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new Unicode11Addon());
  // A link the program prints opens in a browser tab of its own: an outside
  // site can't be framed, and is reached by a click (spec: outside sites open
  // from a link).
  term.loadAddon(new WebLinksAddon((_ev, uri) => window.open(uri, '_blank', 'noopener')));
  term.unicode.activeVersion = '11';
  term.open(document.getElementById('term-screen')!);
  try {
    const webgl = new WebglAddon();
    webgl.onContextLoss(() => webgl.dispose());
    term.loadAddon(webgl);
  } catch {
    // no WebGL here: xterm's DOM renderer still draws
  }
  // A closed terminal is never fitted and never says a size: the program
  // keeps its own until the terminal shows again.
  const fitShown = (): void => {
    if (termShows(state)) fit.fit();
  };
  if (termShows(state)) {
    fit.fit();
    term.focus();
  }

  let ws: WebSocket;
  // xterm answers any terminal queries in the kept output as it writes them, and
  // those answers are old: nothing goes to the program until the replay, the first
  // frame, has been written.
  let replayed = false;
  const canSend = (): boolean => replayed && ws.readyState === WebSocket.OPEN;
  const send = (data: string): void => {
    if (canSend()) ws.send(encoder.encode(data));
  };
  const sendSize = (): void => {
    if (termShows(state) && ws.readyState === WebSocket.OPEN) {
      const msg: Resize = { type: 'resize', cols: term.cols, rows: term.rows };
      ws.send(JSON.stringify(msg));
    }
  };

  term.attachCustomKeyEventHandler((ev) => {
    // Only left Option is Alt; right Option still types its characters. The
    // modifier's own keydown is the one event that tells them apart.
    if (ev.type === 'keydown' && ev.key === 'Alt') {
      term.options.macOptionIsMeta = ev.code === 'AltLeft';
    }
    return handleKey(ev, send);
  });
  // The row of keys. Ctrl stays lit for one key, from the row or typed.
  const keys = document.getElementById('term-keys')!;
  const ctrlKey = keys.querySelector('[aria-pressed]')!;
  let ctrl = false;
  const lightCtrl = (on: boolean): void => {
    ctrl = on;
    ctrlKey.setAttribute('aria-pressed', String(on));
  };
  // A press never moves the focus: that would open or close the on-screen keyboard.
  for (const type of ['pointerdown', 'mousedown']) keys.addEventListener(type, (ev) => ev.preventDefault());
  keys.addEventListener('click', (ev) => {
    const button = (ev.target as Element).closest('button');
    if (button === ctrlKey) lightCtrl(!ctrl);
    const key = button?.dataset.key as TouchKey | undefined;
    if (!key) return;
    const data = keyData(key, { ctrl, application: term.modes.applicationCursorKeysMode });
    lightCtrl(false);
    term.input(data);
  });
  term.onData((data) => {
    if (ctrl) {
      const next = typed(data);
      data = next.data;
      lightCtrl(next.ctrl);
    }
    send(data);
  });
  startSwipe(term);
  term.onBinary((data) => {
    if (canSend()) {
      ws.send(Uint8Array.from(data, (c) => c.charCodeAt(0)));
    }
  });
  term.onResize(sendSize);
  term.onTitleChange((title) => {
    document.title = title;
  });
  term.onSelectionChange(() => {
    const text = term.getSelection();
    if (text) void navigator.clipboard.writeText(text).catch(() => {});
  });
  // A program copies through OSC 52.
  term.parser.registerOscHandler(52, (data) => {
    const b64 = data.slice(data.indexOf(';') + 1);
    if (b64 !== '?') {
      const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
      const text = new TextDecoder().decode(bytes);
      void navigator.clipboard.writeText(text).catch(() => {});
    }
    return true;
  });
  new ResizeObserver(fitShown).observe(document.getElementById('term-screen')!);
  termShown = (): void => {
    // A fit that changes the size says it (onResize); one that doesn't still
    // says it once, since nothing was said while closed.
    let said = false;
    const heard = term.onResize(() => {
      said = true;
    });
    fit.fit();
    heard.dispose();
    if (!said) sendSize();
    term.focus();
  };

  // xterm passes on only text, so a pasted image is saved by the page's
  // server and its path typed instead, as a paste with no Enter: pi and Claude
  // Code attach an image named by its path. Caught before xterm sees it; a
  // paste with no image goes on to xterm. A failed save types nothing.
  term.element!.addEventListener(
    'paste',
    (ev) => {
      const image = Array.from(ev.clipboardData?.files ?? []).find((f) => pasteTypes.includes(f.type));
      if (!image) return;
      ev.preventDefault();
      ev.stopPropagation();
      void (async () => {
        try {
          const res = await fetch('/api/split/paste', {
            method: 'POST',
            headers: { 'Content-Type': image.type },
            body: image,
          });
          if (signedOut(res)) return;
          if (!res.ok) {
            console.warn(`splitpage: the pasted image wasn’t saved: ${res.status} ${await res.text()}`);
            return;
          }
          const { path } = (await res.json()) as PasteResponse;
          term.paste(path);
          term.focus();
        } catch (err) {
          console.warn('splitpage: the pasted image wasn’t saved:', err);
        }
      })();
    },
    { capture: true },
  );

  // A tab opened with types (lwc's lesson) types into the terminal as a paste
  // does, with no Enter: the user reads it and sends it. A closed terminal
  // opens first.
  addEventListener('message', (ev) => {
    const text = sentText(ev.data, ev.origin, tabs?.from(ev.source));
    if (text !== null) {
      apply(afterTyped(state));
      term.paste(text);
      term.focus();
    }
  });

  let since = 0; // when it last connected
  const connect = (take = false): void => {
    const socket = new WebSocket(socketURL(take));
    socket.binaryType = 'arraybuffer';
    ws = socket;
    replayed = false;
    since = Date.now();
    socket.onopen = sendSize;
    socket.onmessage = (ev) => {
      term.write(new Uint8Array(ev.data as ArrayBuffer), () => {
        replayed = true;
      });
    };
    socket.onclose = (ev) => void closed(ev);
    // What the browser tests read and wait on.
    // fit sizes the terminal to its panel again: a tool's script that pads the
    // terminal (lwc's first-run note) calls it.
    Object.assign(window, { splitPage: { term, socket, canSend, tabs, fit: fitShown, ended: () => sessionEnded } });
  };

  const closed = async (ev: CloseEvent): Promise<void> => {
    if (serverGone) return;
    switch (ev.code) {
      case closeStopped:
        showNotice('Session stopped', canRestart ? startAgain : null);
        return;
      case closeReplaced:
        if (canTake) showNotice('Opened somewhere else', takeHere);
        else showNotice('Opened somewhere else', reloadPage);
        return;
      case closeNoSession:
        showNotice('Session ended');
        endSession();
        return;
    }
    // Only a server that still answers can be reconnected to by reloading.
    // billet's sign-in answer is no server's: the bar says so, and the
    // terminal keeps what it showed.
    try {
      const res = await fetch(withSession('/api/split/tabs'));
      if (signedOut(res)) return;
      if (away(res)) {
        sayServerGone();
        return;
      }
      // An ended session has nothing to reconnect to. Any other close with the
      // server there (it restarted) connects again, unless it only just did.
      if (ev.reason === 'session ended') {
        term.write('\r\n[session ended]\r\n');
        endSession();
      } else if (Date.now() - since > 5000) {
        tabs?.listen();
        connect();
      } else {
        term.write(`\r\n[${ev.reason || 'connection lost'}]\r\n`);
        showNotice('Connection lost', reloadPage);
      }
    } catch {
      sayServerGone();
    }
  };

  startAgain.addEventListener('click', () => {
    startAgain.disabled = true;
    void (async () => {
      try {
        const res = await fetch(withSession('/api/split/restart'), { method: 'POST' });
        if (signedOut(res)) return;
        if (res.ok) {
          notice.hidden = true;
          term.focus();
          connect();
        } else {
          showNotice(`Start failed: ${await res.text()}`, startAgain);
        }
      } catch {
        sayServerGone();
      } finally {
        startAgain.disabled = false;
      }
    })();
  });

  takeHere.addEventListener('click', () => {
    notice.hidden = true;
    term.focus();
    connect(true);
  });

  reconnect = connect;
  connect(takeOnLoad);
}

function startDivider(): void {
  const divider = document.getElementById('divider')!;
  let dragging = false;
  let from = ''; // the width before the drag, kept if the drag closes a side
  let dragged: number | null = null;
  divider.addEventListener('pointerdown', (ev) => {
    // The arrows are buttons, and a closed side's divider doesn't drag.
    if (state.layout !== 'split' || (ev.target as Element).closest('button')) return;
    dragging = true;
    from = body.style.getPropertyValue('--term-width');
    dragged = null;
    try {
      divider.setPointerCapture(ev.pointerId);
    } catch {
      // a pointer the browser doesn't know (a synthetic one) can't be captured
    }
    divider.classList.add('dragging');
  });
  divider.addEventListener('pointermove', (ev) => {
    if (!dragging) return;
    const most = body.clientWidth - divider.offsetWidth - edge;
    dragged = Math.min(Math.max(ev.clientX, edge), most);
    body.style.setProperty('--term-width', `${dragged}px`);
  });
  // Let go within edge of an edge, the drag closes that side and the split
  // keeps the width it had; anywhere else the new width is kept.
  const end = (ev: PointerEvent, letGo: boolean): void => {
    if (!dragging) return;
    dragging = false;
    divider.classList.remove('dragging');
    if (dragged === null) return;
    const closes = letGo ? released(ev.clientX, body.clientWidth, divider.offsetWidth) : null;
    if (closes === null) {
      keep(() => localStorage, widthAt, String(Math.round(dragged)));
      return;
    }
    if (from) body.style.setProperty('--term-width', from);
    else body.style.removeProperty('--term-width');
    apply({ ...state, layout: closes });
  };
  divider.addEventListener('pointerup', (ev) => end(ev, true));
  divider.addEventListener('pointercancel', (ev) => end(ev, false));
  closeTerm.addEventListener('click', () => apply({ ...state, layout: arrow(state.layout, 'left') }));
  closeTabs.addEventListener('click', () => apply({ ...state, layout: arrow(state.layout, 'right') }));
}

// The Terminal button closes and opens the terminal (narrow, it switches the
// side shown). The terminal's × leaves the split page for the page showing on
// the right, at any width: the session keeps running. The page goes narrow
// and wide again as the window changes.
termToggle.addEventListener('click', () => apply(terminalPress(state)));
termClose.addEventListener('click', () => {
  location.assign(leaveTo(tabs?.list() ?? { session, tabs: [], selected: '' }, bar?.home() ?? '', location.origin));
});
narrowMedia.addEventListener('change', () => apply({ ...state, narrow: narrowMedia.matches }));

draw();
// A tab opened in front, or the first, opens closed tabs; closing the last
// closes them. The first list the page hears picks a narrow page's side, and
// with no tab the terminal fills the window.
tabs = startTabs(session, body.dataset.stream ?? '', (prev, next, again) => {
  if (prev === null) apply(firstList(state, next.tabs?.length ?? 0));
  else apply(afterTabs(state, tabChange(prev, next, again)));
});
// The brand, or a tool in its ▾, leaves the split page for the tool's front
// page, as the terminal's × leaves it: the session keeps running.
bar = startBar(session, leave, signedOut);
draw();
keepAboveKeyboard();
startTerminal();
startDivider();
// The tool's own script (Config.Script), from its own assets, once
// window.splitPage is set.
if (script !== '') {
  const url = new URL(script, location.href);
  if (url.origin === location.origin) await import(url.href);
}
