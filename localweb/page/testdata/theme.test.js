import { test, eq, assert, fixture } from './harness.js';
import { initTheme } from '/_kit/theme.js';

const root = document.documentElement;
const bg = () => getComputedStyle(document.body).backgroundColor;

function signalProbe() {
  const el = document.createElement('span');
  el.style.color = 'var(--kit-signal)';
  fixture().append(el);
  return () => getComputedStyle(el).color;
}

// look sets the root's data-theme as boot.js does from pages.json.
function look(mode) {
  if (mode === 'light' || mode === 'dark') root.dataset.theme = mode;
  else root.removeAttribute('data-theme');
}

function reset() {
  localStorage.clear();
  look('system');
  root.style.removeProperty('--tool-signal-light');
}

// stopNavigation cancels the page's next navigations, recording where each
// went, so pressing the control doesn't leave the test page.
function stopNavigation() {
  const went = [];
  const stop = e => { went.push(new URL(e.destination.url).pathname + new URL(e.destination.url).search); e.preventDefault(); };
  navigation.addEventListener('navigate', stop);
  return { went, done: () => navigation.removeEventListener('navigate', stop) };
}

test('theme: light and dark resolve tokens', () => {
  reset();
  look('light');
  eq(bg(), 'rgb(244, 245, 248)', 'light bg');
  look('dark');
  eq(bg(), 'rgb(20, 22, 29)', 'dark bg');
  reset();
});

test('theme: default signal is tackle rust', () => {
  reset();
  look('light');
  eq(signalProbe()(), 'rgb(164, 81, 42)');
  look('dark');
  eq(signalProbe()(), 'rgb(217, 143, 102)');
  reset();
});

test('theme: tool input sets signal', () => {
  reset();
  look('light');
  root.style.setProperty('--tool-signal-light', '#123456');
  eq(signalProbe()(), 'rgb(18, 52, 86)');
  reset();
});

test('theme: initTheme reads the look boot.js set, absent is the system', () => {
  reset();
  eq(initTheme('t1').get(), 'system');
  look('dark');
  eq(initTheme('t1').get(), 'dark');
  eq(root.dataset.theme, 'dark', 'initTheme leaves the look as it is');
  eq(Object.keys(localStorage), [], 'nothing is remembered in the browser');
  reset();
});

test('theme: the control says where the look is set and opens Layers at Pages', () => {
  reset();
  look('light');
  const btn = document.createElement('button');
  fixture().append(btn);
  const th = initTheme('t4', btn);
  eq(btn.title, 'Light or dark: light, set in Layers under Pages');
  const nav = stopNavigation();
  try {
    btn.click();
  } finally { nav.done(); }
  eq(nav.went, ['/api/kit/settings?of=pages'], 'a press opens the settings at Pages');
  eq(th.get(), 'light', 'a press changes nothing on the page');
  eq(localStorage.getItem('t4.theme'), null, 'and remembers nothing');
  reset();
});

test('theme: boot.js with no look follows the system', async () => {
  reset();
  localStorage.setItem('t5.theme', 'dark'); // an old page's remembered look is no longer read
  await new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = '/_kit/boot.js';
    s.onload = resolve;
    s.onerror = reject;
    document.head.append(s);
  });
  assert(!root.hasAttribute('data-theme'), `data-theme ${root.dataset.theme}`);
  reset();
});
