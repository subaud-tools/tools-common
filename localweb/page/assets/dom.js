import { createSelection } from './selection.js';
import { MESSAGE_STATES } from './msgstate.js';
import { submitOnEnter } from './enter.js';
import { openGuide, guideForBar, markIfBeta } from './guide.js';
import { rowMenu, rowSlots } from './frontpage.js';
import { listenForAsks } from './asks.js';
import { signInEnded, onSignInEnded, goToSignIn, SIGNIN_TEXT } from './signin.js';

// DOM builders for the kit's components. Each returns plain elements styled by
// kit.css; the CSS classes are the contract and also work from static HTML.

// h creates an element. attrs: class → className, on<event> → listener,
// dataset → data-*, booleans set or remove the attribute; string children are
// text (never HTML). null, undefined and false children are skipped.
export function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null) continue;
    if (k === 'class') el.className = v;
    else if (k === 'dataset') Object.assign(el.dataset, v);
    else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
    else if (typeof v === 'boolean') {
      if (k in el) el[k] = v;
      else el.toggleAttribute(k, v);
    } else if (k in el && k !== 'list' && k !== 'form') el[k] = v;
    else el.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : String(c));
  }
  return el;
}

const count = n => (n === undefined || n === null || n === '' ? null : h('span', { class: 'kit-n' }, String(n)));

const LIVE_TEXT = { live: 'live', polling: 'polling', down: 'offline' };

// alsoOpen is the bar's "also open" area: other work a click away (diazo's
// other plans). It is one button of fixed width, so the bar never moves as
// the work changes: it says how many need the user ("2 need you"),
// else how many are open ("3 open"), and opens a floating list with every item
// in full. On a phone it shows its dot and that number alone (data-n, drawn
// by kit.css). The page you are on is in the list but isn't counted as needing
// you: you are looking at it.
function alsoOpen() {
  const dot = h('i');
  const text = h('span', { class: 'kit-also-text' });
  const btn = h('button', { class: 'kit-also-btn', type: 'button', 'aria-haspopup': 'true', 'aria-expanded': 'false' }, dot, text);
  const el = h('span', { class: 'kit-also', hidden: true }, btn);
  let items = [];
  let menu = null;

  // The page you are on is listed in its place, so the list reads the same
  // on every page; its row says so and only closes the list.
  const row = it => h('button', {
    class: 'kit-also-row', type: 'button', role: 'menuitem', dataset: { tone: it.tone || 'idle' },
    'aria-current': it.current ? 'page' : null,
    onclick: () => { closeMenu(); if (!it.current) it.onClick(); },
  }, h('i'), h('span', { class: 'kit-also-name' }, it.label, it.current ? h('span', { class: 'kit-also-here' }, 'you are here') : null),
  it.detail ? h('span', { class: 'kit-also-detail' }, it.detail) : null);

  const onKey = e => { if (e.key === 'Escape' && !e.isComposing) closeMenu(); };
  const onDown = e => { if (!menu.contains(e.target) && !btn.contains(e.target)) closeMenu(); };
  function closeMenu() {
    if (!menu) return;
    menu.remove();
    menu = null;
    btn.setAttribute('aria-expanded', 'false');
    document.removeEventListener('keydown', onKey, true);
    document.removeEventListener('pointerdown', onDown, true);
  }
  function openMenu() {
    menu = h('div', { class: 'kit-float kit-also-menu', role: 'menu' }, items.map(row));
    document.body.append(menu);
    const r = btn.getBoundingClientRect();
    menu.style.top = `${r.bottom + 4}px`;
    menu.style.right = `${Math.max(8, document.documentElement.clientWidth - r.right)}px`;
    btn.setAttribute('aria-expanded', 'true');
    document.addEventListener('keydown', onKey, true);
    document.addEventListener('pointerdown', onDown, true);
  }
  btn.addEventListener('click', () => (menu ? closeMenu() : openMenu()));

  return {
    el,
    set(next) {
      closeMenu();
      items = next.slice();
      const you = items.filter(it => it.tone === 'you' && !it.current).length;
      btn.dataset.tone = you ? 'you' : 'idle';
      btn.dataset.n = String(you || items.length);
      text.textContent = you ? `${you} ${you === 1 ? 'needs' : 'need'} you` : `${items.length} open`;
      el.hidden = !items.length;
    },
  };
}

// tabIcon is the page's own tab icon (its link rel="icon"), drawn before the
// name in the bar: decoration, so it has no words. A page links one icon, for
// light and dark alike: the first is taken. With no such link there is none,
// and one that doesn't load goes, so the name stands alone.
function tabIcon() {
  const link = document.querySelector('link[rel~="icon"][href]');
  return link && h('img', { alt: '', src: link.href, onerror: e => e.currentTarget.remove() });
}

// bar is the top bar: brand and its ▾, section controls with counts, status
// text, the "also open" button, the live pill, Guide, and the one filled
// primary button. Light or dark is set in Kempt, for every page (theme.js). The brand links home; its ▾ lists the tool's own
// lists (o.lists) and, on a hosted machine (the guide answer carries
// pageserve's place), the workspace's ⌂ and tools with the page's own marked
// here. The bar draws no workspace, ⌂ or switch of its own.
export function bar(o) {
  const ctls = new Map();
  let sectionsShown = true;
  const sectionButton = s => h('button', { class: 'kit-ctl', type: 'button', hidden: !sectionsShown, dataset: { id: s.id, walk: `section-${s.id}` }, onclick: () => o.onSection && o.onSection(s.id) }, s.label, count(s.count));
  for (const s of o.sections || []) ctls.set(s.id, sectionButton(s));
  // The section buttons sit between the brand and the status text, in their
  // own span (display: contents above 640px, so they draw as the bar's own
  // children; on a phone a line that scrolls sideways when they don't fit).
  // A redraw (setSections) puts the new ones in it.
  const sectionsEl = h('span', { class: 'kit-bar-sections' }, ...ctls.values());
  // Where even that is short of room, they are one button naming the section
  // you are on, whose menu lists them all (data-pick on the bar, set by fit),
  // so none is ever out of sight.
  const sectionPick = h('span', { class: 'kit-bar-section-pick' });
  let sections = o.sections || [];
  const counts = new Map(sections.map(s => [s.id, s.count]));
  let current = null;
  const drawPick = () => {
    const name = s => (count(counts.get(s.id)) ? h('span', null, s.label, count(counts.get(s.id))) : s.label);
    const on = sections.find(s => s.id === current);
    const had = sectionPick.contains(document.activeElement);
    sectionPick.hidden = !sectionsShown || sections.length < 2;
    sectionPick.replaceChildren(sections.length < 2 ? '' : rowMenu({
      label: on ? `Sections: ${on.label}` : 'Sections', buttonClass: `kit-ctl${on ? ' on' : ''}`, align: 'left',
      glyph: [h('span', null, on ? on.label : 'Go to'), ' ▾'],
      items: sections.map(s => ({ label: name(s), action: `section-${s.id}`, walk: `section-${s.id}`, current: s === on, run: () => o.onSection && o.onSection(s.id) })),
    }));
    if (had) sectionPick.querySelector('button')?.focus();
  };
  const status = h('span', { class: 'kit-status' }, o.status || '');
  const also = alsoOpen();
  const pill = h('span', { class: 'kit-live', hidden: true, role: 'status' });
  // Guide is on every page (guide.js).
  const guideControl = h('button', { class: 'kit-ctl kit-guide-btn', type: 'button', onclick: () => void openGuide() }, 'Guide');
  // Sign in again asks the server (localweb's POST /signin) to open a
  // signed-in tab of this page; the token never comes back to the page.
  // o.signIn swaps fetch, setTimeout, close and reload (tests).
  const env = o.signIn || {};
  const doFetch = env.fetch || ((...a) => fetch(...a));
  const setT = env.setTimeout || ((f, ms) => setTimeout(f, ms));
  const closeTab = env.close || (() => window.close());
  const reload = env.reload || (() => location.reload());
  // The window whose billet sign-in the pill shows (signin.js): o.signIn's
  // window in tests, else the page's.
  const signInWin = env.window || globalThis.window;
  function signInButton() {
    const btn = h('button', { class: 'kit-signin', type: 'button' }, 'Sign in again');
    btn.addEventListener('click', async () => {
      btn.disabled = true;
      let line = 'Opened a signed-in tab';
      let opened = false;
      try {
        const res = await doFetch('/signin', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'same-origin',
          body: JSON.stringify({ page: location.pathname + location.search + location.hash }),
        });
        if (!res.ok) line = `Sign-in failed (HTTP ${res.status}). Ask your session for a link.`;
        else opened = true;
      } catch {
        line = 'Sign-in failed: no answer. Ask your session for a link.';
      }
      const note = h('span', { class: 'kit-signin-note' }, line);
      btn.replaceWith(note);
      if (opened) waitForSignIn();
    });
    return btn;
  }
  // The new tab's sign-in sets the cookie for the whole browser. localweb
  // checks the token before routing any /api/ path, so a probe of /api/poll
  // answers 401 while signed out and anything else once signed in (404 where
  // a tool has no /api/poll, as casebook). Then this tab closes when the
  // browser allows (one page of history, not in a frame), else reloads. It
  // checks once a second for a minute, then stops; a network error just means
  // check again.
  function waitForSignIn() {
    let checks = 0;
    const check = async () => {
      checks++;
      let ok = false; // signed in
      try {
        ok = (await doFetch('/api/poll', { credentials: 'same-origin' })).status !== 401;
      } catch {
        // the server is away for now: check again
      }
      if (ok) {
        closeTab();
        setT(reload, 300);
      } else if (checks < 60) setT(check, 1000);
    };
    setT(check, 1000);
  }
  const primary = h('button', { class: 'kit-primary', type: 'button', hidden: true });
  // words puts a label, and the short one a phone shows instead of it.
  const words = (label, short) => (short ? [h('span', { class: 'kit-wide-words' }, label), h('span', { class: 'kit-phone-words', 'aria-hidden': 'true' }, short)] : [label]);
  // Whoever is signed in, before the primary: a menu, or plain words with no items.
  const account = h('span', { class: 'kit-bar-account' });
  // The primary's other ways: right after it in the bar while it has any. asked
  // is what setPrimary was last given (a press runs its run, however long ago
  // the press began), drawn what is on the bar.
  const primaryWays = h('span', { class: 'kit-primary-ways' });
  let asked = null;
  let drawn = null;
  // lost is which of the two had the focus when busy took it away (a disabled
  // button can't hold it): it gets it back once pressable, unless something
  // else has it by then.
  let lost = '';
  // The width of the button with its ▾ as it was when busy began, 0 while not
  // busy: a shorter busy label keeps it.
  let kept = 0;
  const controlWidth = () => primary.getBoundingClientRect().width + primaryWays.getBoundingClientRect().width;
  // keep holds the button at what the kept width leaves beside its ▾.
  const keep = () => {
    if (!kept) return;
    primary.dataset.kept = '';
    primary.style.setProperty('--kit-kept', `${kept - primaryWays.getBoundingClientRect().width}px`);
  };
  primary.addEventListener('click', () => asked?.run?.());

  const brand = h(o.brand.href ? 'a' : 'span', { class: 'kit-brand', href: o.brand.href || null }, o.brand.mark || tabIcon(), o.brand.name);
  // The brand's ▾, right after it: a menu of the tool's own lists (o.lists),
  // then, on a hosted machine or a person's own, its ⌂ and its tools, this one
  // marked here. With neither there is no ▾ and the brand is as it was.
  const brandMenu = h('span', { class: 'kit-bar-brand-menu', hidden: true });
  const drawBrandMenu = placeItems => {
    const items = (o.lists || []).map(l => ({ label: l.label, href: l.href, detail: l.detail || undefined }));
    if (items.length && placeItems.length) items.push({ separator: true });
    items.push(...placeItems);
    brandMenu.replaceChildren(items.length ? rowMenu({
      label: `${o.brand.name}: lists and tools`, items, keepMenu: true,
      buttonClass: 'kit-ctl kit-bar-brand-more', glyph: '▾',
    }) : '');
    brandMenu.hidden = !items.length;
  };
  drawBrandMenu([]);
  // One guide fetch for both: a beta tool (its guide entry says so) carries
  // " · beta" after its name, and a hosted machine's place adds the
  // workspace's tools to the ▾. Inside a frame (cast's split page, whose own
  // bar carries them) they are left out; a guide that doesn't load adds none.
  // Their links open in the top window.
  const guide = guideForBar({ url: o.guideUrl });
  // o.tool is the page's own tool, where the guide opens at another one
  const beta = guide.then(d => markIfBeta(brand, d && o.tool ? { ...d, tool: o.tool } : d));
  const here = name => h('span', null, name, h('span', { class: 'kit-bar-here' }, 'here'));
  const place = guide.then(d => {
    const p = d && d.place;
    if (!p || window.self !== window.top) return;
    // The workspace links to its start page on billet, as its name on the bar
    // did. A person's own machine is headed by its name alone, over its home page.
    const items = [p.machine ? { heading: p.workspace } : p.home ? { label: `${p.workspace} workspace`, href: p.home, target: '_top', action: 'kit-workspace' } : { heading: `${p.workspace} workspace` }];
    const l = p.launcher;
    const home = p.machine ? '⌂ Home' : '⌂ Workspace tools';
    if (l && l.href) items.push({ label: l.current ? here(home) : home, href: l.href, target: '_top', current: !!l.current, action: 'kit-launcher' });
    for (const t of p.tools || []) items.push({ label: t.current ? here(t.name) : t.name, href: t.href, target: '_top', current: !!t.current, action: 'kit-tool' });
    drawBrandMenu(items);
  });
  // On a hosted workspace the top window listens for the signed-in person's
  // asks for a secret and opens the masked sheet for each (asks.js); a page
  // in a frame leaves it to cast's split page around it. o.asks swaps
  // listenForAsks' fetch and timers (tests).
  const asks = guide.then(d => {
    const p = d && d.place;
    if (!p || window.self !== window.top) return null;
    return listenForAsks({ home: p.home, workspace: p.workspace, tool: d.tool || o.brand.name, ...(o.asks || {}) });
  });
  let newer = false; // setLive('newer') was called: it stays until a reload
  // The ⋯'s tray: the status while the bar is folded, the live pill, a
  // line and Guide. Signed out, the pill stands on the bar instead (kit.css),
  // with Sign in in reach until you are back in.
  const signedOut = () => pill.classList.contains('kit-signedout');
  const more = barMore(() => [[...(el.hasAttribute('data-fold') && status.textContent ? [status] : []), ...(signedOut() ? [] : [pill])], [guideControl]]);
  // out puts the pill on the bar: an open ⋯ gives it back first.
  const out = () => {
    pill.classList.add('kit-signedout');
    more.dot.hidden = true;
    more.close();
  };
  // Inside a frame (cast's split page, whose own bar has the rest) the header
  // is its sections, as a row or the menu, and its main button with the ▾
  // (data-framed, kit.css). With fewer than two sections shown it is hidden
  // whole; kit.css keeps it a grid row of no height in a .kit-app, so the
  // page's rows after it stay where they are.
  const framed = window.self !== window.top;
  const bare = () => framed && (!sectionsShown || sections.length < 2);
  const el = h('header', { class: 'kit-bar', hidden: bare(), 'data-framed': framed ? '' : null },
    brand, brandMenu,
    sectionsEl, sectionPick, status, h('span', { class: 'kit-sp' }), also.el, pill, guideControl, more.el, primary);
  // Folding by measurement: the bar is data-fold, and its status goes into
  // the ⋯ (kit.css), whenever the bar's parts don't fit its line unfolded, at
  // any width, a phone's included. Fit is decided from need, the bar's
  // width with every part on its line at its whole width (laid out
  // max-content, unfolded), measured again at every check: a resize (a
  // tool's width-keyed rules can resize the parts), and anything in the bar
  // changing (the status, the also-open count, the live pill, a section, the
  // primary: a MutationObserver, whose records from the fit's own measuring
  // are dropped). The measure is always taken unfolded and put back before
  // anything is drawn, so the bar folds and unfolds at the same width and
  // never flickers at the edge. While the ⋯'s tray is open on a folded bar
  // the status is in the tray, not on the line, so need is not measured: the
  // last one is kept, and once it says the parts fit (the window grew) the
  // tray closes, which puts the status back, and need is measured with it in
  // place. On an unfolded bar the tray stays open unless the bar must fold.
  // The bar's own size is observed (folding never changes it, so the
  // observer never loops), and its window's resize too, for a window that
  // draws no frames to deliver the observer's (the kit's test browser). The
  // bar watches from the window it is in, bound a microtask after it was
  // made, when the guide's place is drawn and at each setter; one that leaves
  // the page stops at its next check.
  let need = null;
  let ro = null;
  let mo = null;
  let win = null;
  // least is that width with the status in the ⋯: where even it doesn't fit,
  // the sections become their one button (data-pick).
  let least = null;
  const measure = () => {
    const folded = el.hasAttribute('data-fold');
    const picked = el.hasAttribute('data-pick');
    const width = el.style.width;
    el.removeAttribute('data-fold');
    el.removeAttribute('data-pick');
    el.style.width = 'max-content';
    need = el.getBoundingClientRect().width;
    el.toggleAttribute('data-fold', true);
    least = el.getBoundingClientRect().width;
    el.style.width = width;
    el.toggleAttribute('data-fold', folded);
    el.toggleAttribute('data-pick', picked);
  };
  const fit = () => {
    if (!el.isConnected) {
      unwatch();
      return;
    }
    const room = () => el.getBoundingClientRect().width + 0.5;
    if (more.open) {
      if (!el.hasAttribute('data-fold')) {
        measure();
        if (need > room()) more.close();
      } else if (need === null || need <= room()) more.close();
    }
    if (!more.open) measure();
    el.toggleAttribute('data-fold', need > room());
    el.toggleAttribute('data-pick', least > room());
    mo?.takeRecords();
  };
  const unwatch = () => {
    ro?.disconnect();
    ro = null;
    mo?.disconnect();
    mo = null;
    win?.removeEventListener('resize', onResize);
    win = null;
  };
  const onResize = () => fit();
  const watch = () => {
    if (!el.isConnected) return;
    const w = el.ownerDocument.defaultView;
    if (!w?.ResizeObserver || !w.MutationObserver) return;
    if (win !== w) {
      unwatch();
      win = w;
      ro = new w.ResizeObserver(onResize);
      ro.observe(el);
      mo = new w.MutationObserver(() => fit());
      mo.observe(el, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['hidden', 'class', 'style'] });
      w.addEventListener('resize', onResize);
      fit();
    }
  };
  queueMicrotask(watch);
  place.then(watch, () => {});
  const handle = {
    beta,
    place,
    asks,
    el,
    guideControl,
    moreControl: more.button,
    setSection(id) {
      current = id;
      drawPick();
      for (const [k, el] of ctls) {
        el.classList.toggle('on', k === id);
        if (k === id) el.setAttribute('aria-current', 'page');
        else el.removeAttribute('aria-current');
      }
    },
    setSectionsShown(shown) {
      sectionsShown = !!shown;
      for (const el of ctls.values()) el.hidden = !shown;
      el.hidden = bare();
      drawPick();
    },
    // setSections redraws the section buttons where they were, with the
    // same look and onSection, for one bar kept across pages. They keep
    // setSectionsShown's state; active (or none) is the one on.
    setSections(next, active) {
      sections = next || [];
      counts.clear();
      ctls.clear();
      for (const s of sections) {
        counts.set(s.id, s.count);
        ctls.set(s.id, sectionButton(s));
      }
      sectionsEl.replaceChildren(...ctls.values());
      el.hidden = bare();
      handle.setSection(active);
    },
    setCount(id, n) {
      const el = ctls.get(id);
      if (!el) return;
      counts.set(id, n);
      drawPick();
      el.querySelector('.kit-n')?.remove();
      const c = count(n);
      if (c) el.append(c);
    },
    setStatus(text, opts = {}) {
      status.textContent = text;
      if (opts.tone && opts.tone !== 'muted') status.dataset.tone = opts.tone;
      else status.removeAttribute('data-tone');
    },
    setLive(s, text) {
      pill.hidden = false;
      const wasOut = pill.dataset.state === 'stale' && signedOut();
      newer ||= s === 'newer';
      // Once billet's sign-in for the workspace ended (signin.js), the pill
      // says so whatever else is asked of it: the red signed-out pill with
      // "Your billet sign-in ended:" and Sign in (which goes to billet's
      // start page, coming back here), or the words alone while the page goes
      // by itself.
      const ended = signInEnded(signInWin);
      if (s === 'signin' || ended) {
        pill.dataset.state = 'signin';
        out();
        if (ended?.going) {
          pill.replaceChildren(h('i'), h('span', { class: 'kit-live-text' }, SIGNIN_TEXT));
          return;
        }
        const go = () => (signInEnded(signInWin) ? goToSignIn(signInWin) : reload());
        pill.replaceChildren(h('i'), h('span', { class: 'kit-live-text' }, `${SIGNIN_TEXT}:`),
          h('button', { class: 'kit-signin', type: 'button', onclick: go }, 'Sign in'));
        return;
      }
      // setLive('stale') with no text is what every tool's onStale (and
      // onStatus, on live()'s stale) calls on a 401: the page is signed out,
      // whatever the tool's staleText says.
      if (s === 'stale' && text == null) {
        pill.dataset.state = s;
        out();
        pill.replaceChildren(h('i'), h('span', { class: 'kit-live-text' }, 'Signed out:'), signInButton());
        return;
      }
      // Another build than this page's is served (onNewBuild tells it once):
      // it stays, whatever the connection says after, until the page reloads.
      // Told while signed out, it waits for the next state.
      if (newer) {
        if (pill.dataset.state === 'newer' || (s === 'newer' && wasOut)) return;
        pill.dataset.state = 'newer';
        pill.classList.remove('kit-signedout');
        more.dot.hidden = false;
        more.dot.dataset.state = 'newer';
        pill.replaceChildren(h('i'), h('span', { class: 'kit-live-text' }, 'New version'),
          h('button', { class: 'kit-btn', type: 'button', onclick: () => reload() }, 'Reload'));
        return;
      }
      pill.dataset.state = s;
      pill.classList.remove('kit-signedout');
      // the ⋯'s dot, in the pill's tone: red while down
      more.dot.hidden = false;
      more.dot.dataset.state = s;
      pill.replaceChildren(h('i'), text ?? (LIVE_TEXT[s] || s));
    },
    // The same words, ways and busy again draw nothing: a press begun on them,
    // the focus and an open menu stay, and only what a press runs is new, and
    // plain, which is only its look.
    setPrimary(p) {
      asked = p;
      primary.classList.toggle('plain', !!p?.plain);
      const next = p && { label: p.label, short: p.short, busy: !!p.busy, more: (p.more || []).map(it => ({ ...it })) };
      if (drawn && samePrimary(drawn, next)) return;
      if (next?.busy && drawn && !drawn.busy) kept = controlWidth();
      if (!next?.busy) kept = 0;
      primary.removeAttribute('data-kept');
      primary.style.removeProperty('--kit-kept');
      drawn = next;
      if (next?.busy) lost ||= document.activeElement === primary ? 'main' : primaryWays.contains(document.activeElement) ? 'more' : '';
      const back = next && !next.busy && document.activeElement === document.body ? lost : '';
      if (!next?.busy) lost = '';
      primary.hidden = !p;
      primary.disabled = !!p?.busy;
      if (p?.busy) primary.setAttribute('aria-busy', 'true');
      else primary.removeAttribute('aria-busy');
      primary.replaceChildren(...(p ? words(p.label, p.short) : []));
      if (p?.short) primary.setAttribute('aria-label', p.label);
      else primary.removeAttribute('aria-label');
      if (!next?.more.length) {
        primaryWays.remove();
        keep();
        if (back) primary.focus({ preventScroll: true });
        return;
      }
      primaryWays.replaceChildren(rowMenu({
        label: `More ways: ${p.label}`, keepMenu: true, buttonClass: 'kit-primary-more', glyph: h('span', null, '▾'),
        items: next.more.map((it, i) => ({ ...it, run: () => asked.more[i].run?.() })),
      }));
      primaryWays.querySelector('.kit-primary-more').disabled = next.busy;
      primary.after(primaryWays);
      keep();
      if (back) (back === 'main' ? primary : primaryWays.querySelector('.kit-primary-more')).focus({ preventScroll: true });
    },
    setAccount(a) {
      if (a) primary.before(account);
      else account.remove();
      account.replaceChildren(...(!a ? [] : a.items?.length
        ? [rowMenu({ label: a.label, items: a.items, keepMenu: true, buttonClass: 'kit-ctl', glyph: h('span', null, words(a.label, a.short), ' ▾') })]
        : [h('span', { class: 'kit-meta' }, words(a.label, a.short))]));
    },
    setElsewhere(items) {
      also.set(items || []);
    },
  };
  // a bar put on the page after its first microtask watches from its next setter
  for (const k of ['setSectionsShown', 'setSections', 'setCount', 'setStatus', 'setLive', 'setPrimary', 'setAccount', 'setElsewhere']) {
    const set = handle[k];
    handle[k] = (...a) => {
      set(...a);
      watch();
    };
  }
  handle.setSection(o.active);
  handle.setPrimary(o.primary || null);
  handle.setAccount(o.account || null);
  // A page's sign-in ending shows on its bar, whichever request heard it;
  // a page in a frame draws nothing (its parent, cast's split page, does).
  onSignInEnded(st => {
    if (!st.framed) handle.setLive('signin');
  }, signInWin);
  return handle;
}

// samePrimary says whether two primaries draw the same: the same words, busy
// and ways, whatever each runs.
function samePrimary(a, b) {
  const same = (x, y) => [...new Set([...Object.keys(x), ...Object.keys(y)])].every(k => k === 'run' || k === 'more' || x[k] === y[k]);
  return !!b && same(a, b) && a.more.length === b.more.length && a.more.every((it, i) => same(it, b.more[i]));
}

// barMore is the bar's ⋯, at every width: its tray, a top-layer pop, holds
// the parts groups() names when it opens (the live pill and Guide,
// with the status first while the bar is folded: data-fold, when the bar's
// parts don't fit its line), each group set off from the next by a line. The
// parts it holds are hidden on the bar (kit.css). They are the same elements,
// moved into the tray while it is open and back to their places (a marker
// each) when it closes, so each keeps working and a page that reaches them by
// reference changes nothing. The ⋯ carries a dot (dot) in the live pill's
// tone, hidden until the bar hears a live state. A press on Guide closes the
// tray, since it opens something of its own; Reload leaves it open.
function barMore(groups) {
  const dot = h('i', { class: 'kit-bar-more-dot', hidden: true });
  const button = h('button', { class: 'kit-ctl kit-bar-more-btn', type: 'button', 'aria-label': 'More', 'aria-haspopup': 'true', 'aria-expanded': 'false' }, dot, '⋯');
  const tray = h('div', { class: 'kit-bar-tray', popover: 'manual' });
  tray.hidden = true;
  const el = h('div', { class: 'kit-bar-more' }, button, tray);
  let marks = [];
  const putBack = () => {
    for (const [mark, part] of marks) if (mark.parentNode) mark.replaceWith(part);
    marks = [];
  };
  const pop = popOut({
    wrap: el, btn: button, pop: tray,
    // every close puts the parts back, a quiet one too (the bar left the
    // page while open, another pop opened)
    onClose: putBack,
    place: () => placePop(button, tray, { right: true }),
  });
  button.addEventListener('click', () => {
    if (pop.open) { pop.close(); return; }
    putBack();
    const lines = [];
    for (const group of groups()) {
      const parts = group.filter(p => p.parentNode && !p.hidden);
      if (!parts.length) continue;
      if (lines.length) lines.push(h('hr', { class: 'kit-bar-tray-line' }));
      for (const p of parts) {
        const mark = document.createComment('');
        p.replaceWith(mark);
        marks.push([mark, p]);
        lines.push(p);
      }
    }
    tray.replaceChildren(...lines);
    pop.show();
  });
  tray.addEventListener('click', e => {
    if (e.target.closest?.('.kit-guide-btn')) pop.close();
  });
  return { el, button, dot, close: () => pop.close(), get open() { return pop.open; } };
}

// band is the strip under the bar with the page's title, 104px high at
// every width; only badges under the title that wrap on a phone add a line.
// Its places, the same on every page: on the title line, the
// title, beside (a state pill, a size, an email), fold (beside nodes that move
// into the band's ⋯ on a phone), then at the line's right end end (the page's
// actions), search (a field: { placeholder, value, onInput }) and the one ⋯;
// on the second line, under (a stage track, status pills, a back link), then
// at its right end underEnd (the needs-you pill) and sort (a list's switch,
// sortedList's band). fold is [{ node, item, at, shrink }]: node shows beside
// the title on a wide page (with at: 'end', in the title line's end place,
// before end), and on a phone it hides and item (a rowMenu item, optional)
// shows in the ⋯, first. menu is the tool's own ⋯ items, at every width. The
// title stays whole while the rest of its line gives way: the last beside
// node shrinks with an ellipsis, then the search to its 96px floor, then the
// fold entries beside the title with shrink: true (an agent's latest words),
// with an ellipsis, to nothing; the rest of the fold and the end nodes never
// shrink. Then the title shrinks, with the fold on the line never under its
// floor (320px, or its own width when shorter): where it would be, on any
// width, the band is measured short of room, kit-band-folded, and the fold
// (an end fold too) goes into the ⋯ as on a phone, back as soon as it fits
// (a band with fold entries or something beside its title watches its line). On a phone, where
// the line would cut the last thing beside the title, what is
// beside it goes on a small line of its own under the title. A title too long for the line
// alone shrinks last. setPicked holds a list's picked actions (sortedList's
// pick actions set them): fold entries after the page's own, kept apart so
// neither setter replaces the other's. The band draws one ⋯ (rowMenu), only while there is
// something to put in it, and only for two or more entries: one entry
// (a single menu item, or on a phone a single fold item) is drawn as its own
// button at the line's end instead, unless keepMenu: true, which keeps the
// menu's ⋯ for its single item (an occasional page action that should stay out
// of sight, as the front page's Pick plans…). Each setter changes its own part in place; an
// empty place draws nothing.
export function band(o) {
  const title = h('h1', { class: 'kit-band-title' }, o.title);
  const line = h('div', { class: 'kit-band-line' }, title);
  const el = h('header', { class: 'kit-band' }, line);
  const nodes = xs => [xs || []].flat().filter(x => x !== null && x !== undefined && x !== false);
  const s = { beside: [], fold: [], picked: [], end: [], search: null, menu: [], under: [], underEnd: [], sort: null };
  const keepOne = !!o.keepMenu;
  // the page's fold, then sortedList's picked actions (setPicked)
  const allFold = () => [...s.fold, ...s.picked];
  let under = null;
  let field = null;
  // The title line's parts are kept and changed in place, never rebuilt: the
  // search field is never moved, so a setter called while the reader types in
  // it leaves it focused with its caret and selection.
  const foldEl = h('span', { class: 'kit-band-fold' });
  const foldEndEl = h('span', { class: 'kit-band-fold kit-band-fold-end' });
  const endEl = h('div', { class: 'kit-band-end' });
  // On a phone, where the line would cut the last thing beside the title,
  // what is beside it goes on a small line of its own under it (tuck).
  const subEl = h('div', { class: 'kit-band-sub' });
  let besideEls = [];
  const drawLine = () => {
    subEl.remove();
    for (const c of [...line.childNodes]) if (c !== title && c !== foldEl && c !== endEl) c.remove();
    const anchor = foldEl.parentNode === line ? foldEl : endEl.parentNode === line ? endEl : null;
    besideEls = s.beside.map(n => (typeof n === 'string' ? document.createTextNode(n) : n));
    for (const n of besideEls) line.insertBefore(n, anchor);
    const shown = fs => fs.map(f => f.node).filter(n => n !== null && n !== undefined && n !== false);
    const fold = allFold();
    for (const f of fold) f.node?.classList?.toggle('kit-band-shrink', !!f.shrink);
    const folds = shown(fold.filter(f => f.at !== 'end'));
    const endFolds = shown(fold.filter(f => f.at === 'end'));
    if (folds.length) {
      foldEl.replaceChildren(...folds);
      if (foldEl.parentNode !== line) line.insertBefore(foldEl, endEl.parentNode === line ? endEl : null);
    } else foldEl.remove();
    // The ⋯ holds the menu on a wide page, and the fold's items first, then
    // the menu, on a phone or while the band is folded. Where it would hold
    // one entry, that entry is drawn as its button instead (rowMenu does).
    const items = fold.filter(f => f.item).map(f => f.item);
    const more = [];
    // keepMenu (band's option) keeps the menu's ⋯ for a single item
    const moreEl = (xs, cls, keepMenu = xs === s.menu && keepOne) => {
      const m = h('div', { class: `kit-band-more${cls}` }, rowMenu({ label: 'More', buttonClass: 'kit-row-more', items: xs, keepMenu }));
      // the fold's items show only on a phone, where their nodes are hidden
      m.querySelectorAll('.kit-row-pop > *').forEach((it, i) => { if (xs !== s.menu && i < items.length) it.classList.add('kit-band-fold-item'); });
      return m;
    };
    if (!items.length && s.menu.length) more.push(moreEl(s.menu, ''));
    // a lone fold entry is its button on a phone while it fits; once the band
    // folds for room (kit-band-folded, which keeps the title whole) it goes
    // into a ⋯ like any fold entry
    else if (items.length === 1 && !s.menu.length) more.push(moreEl(items, ' kit-band-phone kit-band-lone'), moreEl(items, ' kit-band-lone-more', true));
    else if (items.length && !s.menu.length) more.push(moreEl(items, ' kit-band-phone'));
    else if (items.length && s.menu.length === 1) more.push(moreEl(s.menu, ' kit-band-wide'), moreEl([...items, ...s.menu], ' kit-band-phone'));
    else if (items.length) more.push(moreEl([...items, ...s.menu], ''));
    for (const c of [...endEl.childNodes]) if (c !== field) c.remove();
    if (field && field.parentNode !== endEl) endEl.append(field);
    foldEndEl.replaceChildren(...endFolds);
    const lead = [...(endFolds.length ? [foldEndEl] : []), ...s.end];
    if (field) field.before(...lead);
    else endEl.append(...lead);
    // two forms of the ⋯ (one per width or state) share one box, so the one
    // showing always takes the push to the line's end
    if (more.length > 1) endEl.append(h('div', { class: 'kit-band-mores' }, more));
    else endEl.append(...more);
    if (!endEl.childNodes.length) endEl.remove();
    else if (endEl.parentNode !== line) line.append(endEl);
    watch();
  };
  // Folding by measurement: a band with fold entries on the page watches its
  // title line's width, and the fold's nodes for a control coming or going
  // inside them with no setter (a Cancel), and measures again on each
  // setter. The title's floor is 320px, or its own width when shorter;
  // whenever the title would be under it with the fold on the line
  // (everything else on the line already at its least, as the title shrinks
  // last), the band is kit-band-folded and the fold goes into the ⋯. Each
  // check lays the line out with the fold on it, so the band folds and
  // unfolds at the same width and never flickers at the edge. Only the line
  // is size-observed (folding never changes its size, so the observer never
  // loops); the fold's nodes are watched for changes (a MutationObserver,
  // which folding never trips: it changes only the band's own class). A band
  // that leaves the page stops watching at its next check; one put on the
  // page watches from its own window, bound a microtask after it was made or
  // set, or at its next setter.
  let ro = null;
  let mo = null;
  let win = null;
  const fit = () => {
    if (!el.isConnected) {
      unwatch();
      return;
    }
    if (subEl.isConnected) {
      title.after(...besideEls);
      subEl.remove();
    }
    const short = () => title.clientWidth < Math.min(320, title.scrollWidth);
    if (el.classList.contains('kit-band-folded') || short()) {
      el.classList.remove('kit-band-folded');
      if (allFold().length && short()) el.classList.add('kit-band-folded');
    }
    tuck();
  };
  const tuck = () => {
    const last = besideEls.at(-1);
    if (el.clientWidth > 640) return;
    if (last?.nodeType !== 1 || last.scrollWidth <= last.clientWidth + 1) return;
    subEl.replaceChildren(...besideEls);
    line.after(subEl);
  };
  const unwatch = () => {
    ro?.disconnect();
    ro = null;
    mo?.disconnect();
    mo = null;
    win?.removeEventListener('resize', fit);
    win = null;
  };
  let pending = false;
  function watch() {
    if (!allFold().length && !s.beside.length) {
      unwatch();
      el.classList.remove('kit-band-folded');
      return;
    }
    // A band made off the page is watched from the window it goes into: the
    // tool appends it in the same task, so a microtask later it is there.
    if (!el.isConnected && !pending) {
      pending = true;
      queueMicrotask(() => {
        pending = false;
        if (allFold().length || s.beside.length) bind();
      });
    }
    if (el.isConnected) bind();
  }
  const bind = () => {
    if (!el.isConnected) return;
    const w = el.ownerDocument.defaultView;
    if (!w?.ResizeObserver || !w.MutationObserver) return;
    if (win !== w) {
      unwatch();
      win = w;
      // made in the band's own window, the one that lays its line out
      ro = new w.ResizeObserver(fit);
      ro.observe(line);
      mo = new w.MutationObserver(fit);
      // its resize heard too, for a window that draws no frames to deliver
      // the observer's (the kit's test browser)
      w.addEventListener('resize', fit);
    }
    mo.disconnect();
    for (const f of allFold()) {
      if (f.node?.nodeType) mo.observe(f.node, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['hidden', 'class', 'style'] });
    }
    fit();
  };
  const drawUnder = () => {
    const tail = [...s.underEnd, s.sort].filter(Boolean);
    if (!s.under.length && !tail.length) {
      under?.remove();
      under = null;
      return;
    }
    if (!under) el.append(under = h('div', { class: 'kit-band-under' }));
    under.replaceChildren(...s.under, ...(tail.length ? [h('div', { class: 'kit-band-under-end' }, tail)] : []));
  };
  const handle = {
    el,
    get search() { return field; },
    setTitle(t) {
      title.replaceChildren(t);
      if (ro) fit();
    },
    setBeside(xs) { s.beside = nodes(xs); drawLine(); },
    setFold(fs) { s.fold = [fs || []].flat().filter(Boolean); drawLine(); },
    setPicked(fs) { s.picked = [fs || []].flat().filter(Boolean); drawLine(); },
    setEnd(xs) { s.end = nodes(xs); drawLine(); },
    setMenu(items) { s.menu = items || []; drawLine(); },
    setSearch(q) {
      field = q ? h('input', {
        class: 'kit-input kit-band-search', type: 'search', name: 'search',
        placeholder: q.placeholder || 'Search', 'aria-label': q.label || q.placeholder || 'Search',
        oninput: e => q.onInput && q.onInput(e.target.value),
      }) : null;
      if (field) field.value = q.value || '';
      drawLine();
    },
    setUnder(xs) { s.under = nodes(xs); drawUnder(); },
    setUnderEnd(xs) { s.underEnd = nodes(xs); drawUnder(); },
    setSort(node) { s.sort = node || null; drawUnder(); },
  };
  s.beside = nodes(o.beside);
  s.fold = [o.fold || []].flat().filter(Boolean);
  s.end = nodes(o.end);
  s.menu = o.menu || [];
  s.under = nodes(o.under);
  s.underEnd = nodes(o.underEnd);
  s.sort = o.sort || null;
  handle.setSearch(o.search || null);
  drawUnder();
  return handle;
}

function chipRow(group, chips, onChip) {
  return (chips || []).map(c =>
    h('button', { class: 'kit-chip' + (c.on ? ' on' : ''), type: 'button', dataset: { id: c.id }, onclick: () => onChip && onChip(group, c.id) }, c.label, count(c.count)));
}

// list is the list panel: a section label, view and filter chips, rows, and
// a footer. It satisfies the keyboard layer's ListNav. The cursor (.cur) is
// where j/k are; the open row (.open) is the one in the reading column.
export function list(o) {
  let items = [];
  let keys = [];
  let rows = [];
  let cur = -1;
  let opened = -1;
  // Selection lives in a store (shared with other views when o.selection is
  // given), keyed by row identity: the row's id, else a private key + title
  // identity that only this list uses. It covers rows not rendered and
  // survives setItems.
  const store = o.selection || createSelection();
  const views = h('div', { class: 'kit-chips', dataset: { group: 'view' } });
  const filters = h('div', { class: 'kit-chips', dataset: { group: 'filter' } });
  const body = h('div', { class: 'kit-rows', role: 'list' });
  // The optional search field: onInput on every input event (no debounce;
  // debounce in the page if the query is costly). Esc in it clears the text
  // first, then leaves the field (the keyboard layer's field rule).
  const search = o.search
    ? h('input', { class: 'kit-search', type: 'search', placeholder: o.search.placeholder || 'search', value: o.search.value || '', 'aria-label': o.search.placeholder || 'search' })
    : null;
  if (search) {
    search.addEventListener('input', () => o.search.onInput(search.value));
    search.addEventListener('keydown', e => {
      if (e.key !== 'Escape' || e.isComposing || !search.value) return;
      e.preventDefault(); // handled: the keyboard layer won't also blur
      search.value = '';
      o.search.onInput('');
    });
  }
  const el = h('aside', { class: 'kit-list' },
    h('div', { class: 'kit-lh' }, h('div', { class: 'kit-eyebrow' }, o.label), views, filters, search),
    body,
    o.foot ? h('div', { class: 'kit-foot' }, o.foot) : null);

  const PRIVATE = '\u0000';
  const keyOf = (item, i) => {
    const r = o.row(item);
    if (r.id !== undefined) return String(r.id);
    return PRIVATE + (r.key !== undefined ? r.key + PRIVATE + r.title : 'i' + i);
  };
  const clamp = i => Math.max(0, Math.min(items.length - 1, i));
  const isSel = i => store.has(keys[i]);
  const selectable = i => !!o.row(items[i]).selectable;
  // What onSelect reports on: the id set and which rendered rows are selected.
  const snapshot = () => store.ids().join('\n') + '\u0001' + keys.filter(k => store.has(k)).join('\n');
  let last = snapshot();

  function paint() {
    rows.forEach((r, i) => {
      r.classList.toggle('cur', i === cur);
      r.classList.toggle('open', i === opened);
      r.classList.toggle('sel', isSel(i));
      if (i === opened) r.setAttribute('aria-current', 'true');
      else r.removeAttribute('aria-current');
      const box = r.querySelector('.kit-box');
      if (box) box.setAttribute('aria-checked', String(isSel(i)));
    });
  }

  // Every change to the store, from this list or another view, repaints and
  // reports once.
  let quiet = false; // setItems' own store changes: it reports once itself
  function changed() {
    if (quiet) return;
    paint();
    const now = snapshot();
    if (now === last) return;
    last = now;
    if (o.onSelect) o.onSelect(handle.selected());
  }
  const unsubscribe = store.onChange(changed);

  function render() {
    rows = items.map((item, i) => {
      const r = o.row(item);
      const box = r.selectable
        ? h('span', { class: 'kit-box', role: 'checkbox', 'aria-checked': 'false', onclick: e => { e.stopPropagation(); e.shiftKey ? handle.toggleRange(i) : handle.toggle(i); } })
        : null;
      return h('div', { class: 'kit-row' + (box ? ' has-box' : ''), role: 'listitem', onclick: e => (e.shiftKey && box ? handle.toggleRange(i) : handle.open(i)) },
        box,
        h('div', { class: 'kit-row-main' },
          r.key !== undefined ? h('div', { class: 'kit-kicker' }, r.key) : null,
          h('div', { class: 'kit-title' }, r.title),
          r.sub ? h('div', { class: 'kit-sub' }, r.sub) : null),
        r.meta !== undefined ? h('span', { class: 'kit-meta' }, r.meta) : null);
    });
    body.replaceChildren(...rows);
  }

  const handle = {
    el,
    selection: store,
    setItems(next) {
      const openKey = opened >= 0 ? keys[opened] : null;
      const curKey = cur >= 0 ? keys[cur] : null;
      items = next.slice();
      keys = items.map(keyOf);
      opened = openKey === null ? -1 : keys.indexOf(openKey);
      const was = cur;
      cur = curKey === null ? -1 : keys.indexOf(curKey);
      if (cur < 0 && items.length) cur = was >= 0 ? clamp(was) : opened >= 0 ? opened : 0;
      render();
      // Rows without an id belong to this page only: drop their stale identities.
      const gone = store.ids().filter(k => k.startsWith(PRIVATE) && !keys.includes(k));
      if (gone.length) {
        quiet = true;
        try {
          store.deselect(gone);
        } finally {
          quiet = false;
        }
      }
      changed(); // the one paint and report
    },
    setChips(group, chips) {
      (group === 'view' ? views : filters).replaceChildren(...chipRow(group, chips, o.onChip));
    },
    move(d) {
      if (!items.length) return;
      cur = clamp((cur < 0 ? 0 : cur) + d);
      paint();
      rows[cur].scrollIntoView?.({ block: 'nearest' });
      if (o.openOnMove) handle.open(cur);
    },
    open(i = cur) {
      if (i < 0 || i >= items.length) return;
      cur = opened = i;
      paint();
      if (o.onOpen) o.onOpen(items[i], i);
    },
    toggle(i = cur) {
      if (i < 0 || i >= items.length || !selectable(i)) return;
      store.toggle(keys[i]);
    },
    toggleRange(i = cur) {
      if (i < 0 || i >= items.length) return;
      const order = keys.filter((_, j) => selectable(j));
      const anchor = store.anchor();
      if (anchor === null || !order.includes(anchor)) return handle.toggle(i);
      if (selectable(i)) store.range(anchor, keys[i], order);
    },
    selected: () => items.filter((_, i) => isSel(i)),
    selectedIds: () => store.ids().filter(k => !k.startsWith(PRIVATE)),
    selectAll: ids => store.all(ids.map(String)),
    deselect: ids => store.deselect(ids.map(String)),
    clearSelection: () => store.clear(),
    current: () => cur,
    setSearch(text) {
      if (search) search.value = text;
    },
    destroy() {
      unsubscribe();
    },
  };
  if (search) handle.focusSearch = () => search.focus();
  handle.setChips('view', o.views);
  handle.setChips('filter', o.filters);
  return handle;
}

// facts is the reading column's facts line: muted labels, bold values.
export function facts(pairs) {
  return h('div', { class: 'kit-facts' }, pairs.map(([label, value]) =>
    h('span', null, label, ' ', value instanceof Node && value.tagName === 'B' ? value : h('b', null, value))));
}

// button is one kit button: fill marks the one primary, danger is a destructive
// verb (red text). title is its aria-label and its words on hover, when the
// label alone doesn't say what it acts on; data its data-* attributes; submit
// makes it its form's.
export function button(b) {
  return h('button', {
    class: 'kit-btn' + (b.fill ? ' fill' : '') + (b.danger ? ' danger' : ''),
    type: b.submit ? 'submit' : 'button',
    disabled: !!b.disabled,
    'aria-label': b.title || null,
    title: b.title || null,
    dataset: b.data,
    onclick: () => b.run && b.run(),
  }, b.label);
}

// buttons is a row of lowercase mono buttons, each as button draws it.
export function buttons(bs) {
  return h('div', { class: 'kit-btns' }, bs.map(button));
}

// notTwice keeps the second press of a double press off btn, when btn came to
// stand where the first one landed: it runs nothing but ignored(). On a touch
// screen each of two quick taps can count as one (detail 1), so there a tap
// within half a second of since(), the time (performance.now()) btn came to
// stand there, is ignored too. A key (detail 0) always presses.
export function notTwice(btn, { since, ignored }) {
  btn.addEventListener('click', e => {
    const touch = () => (e.pointerType ? e.pointerType === 'touch' : matchMedia('(pointer: coarse)').matches);
    if (e.detail > 1 || (e.detail === 1 && e.timeStamp - since() < 500 && touch())) {
      e.stopImmediatePropagation();
      if (ignored) ignored();
    }
  }, true);
}

// card is a colour-edged card that holds its own actions. edge: signal (needs
// you), agent (the agent's), wait (queued / draft). A head that is a string is
// its crumb, so it gets the header's ellipsis when it doesn't fit. stack puts
// 12px between the body's parts and takes a paragraph's own margins away.
// sticky 'top' keeps it in view while a long page scrolls under it, at most 45%
// of the window high; end is a small control at the right of the head (a compact
// switch); stickyActions keeps its buttons in view at the foot of a
// card longer than the window.
export function card(o) {
  const head = typeof o.head === 'string' ? h('span', { class: 'kit-card-crumb' }, o.head) : o.head;
  return h('div', { class: 'kit-card' + (o.edge ? ' edge-' + o.edge : '') + (o.sticky ? ' kit-sticky-top' : '') + (o.stickyActions ? ' kit-sticky-acts' : '') },
    head || o.end ? h('div', { class: 'kit-card-head' }, head, o.end ? h('span', { class: 'kit-card-end' }, o.end) : null) : null,
    o.body !== undefined ? h('div', { class: 'kit-card-body' + (o.stack ? ' kit-stack' : '') }, o.body) : null,
    o.actions && o.actions.length ? buttons(o.actions) : null);
}

// linkButton is an action drawn as a link, in a card's line, beside a thread's
// name or at a row's end: { label, run, danger, disabled, title, data }, title
// its aria-label and data its data-* attributes.
export function linkButton(a) {
  return h('button', {
    class: 'kit-label-link kit-card-line-act' + (a.danger ? ' danger' : ''),
    type: 'button',
    disabled: !!a.disabled,
    'aria-label': a.title || null,
    dataset: a.data,
    onclick: () => a.run && a.run(),
  }, a.label);
}

// lineSide is the right side of a card's line (cardLine, settingLine): its
// small mono meta, or null, and its actions as link-buttons. An action is
// { label, run, danger, disabled, title, data }: title is its aria-label and
// data its data-* attributes.
function lineSide(o) {
  const meta = o.meta !== undefined && o.meta !== null && o.meta !== '' ? h('small', { class: 'kit-card-line-meta' }, o.meta) : null;
  const acts = (o.actions || []).map(linkButton);
  return { meta, acts };
}
const dotted = xs => xs.flatMap((x, i) => (i ? [' · ', x] : [x]));

// cardLine is one line in a card: its words on the left, and on the right its
// small mono meta and link-buttons, a dot between each. Lines in a card have a
// rule between them. keep holds that side at the right however long the words
// are, which then wrap beside it (on a phone it goes under them); under is
// nodes on lines of their own beneath, one step in.
export function cardLine(o) {
  const { meta, acts } = lineSide(o);
  const side = meta ? [meta, ...acts] : acts;
  return h('div', { class: 'kit-card-line' + (o.keep ? ' keep' : '') },
    h('span', { class: 'kit-card-line-main' }, o.main),
    side.length ? h('span', { class: 'kit-card-line-side' }, dotted(side)) : null,
    o.under ? h('div', { class: 'kit-card-line-under' }, o.under) : null);
}

// inlineDetail is an opened row's detail, under a tree row (a tree node's
// under) or a list row: div.kit-detail.kit-stack, the container padding on
// every side and --kit-gap between its lines, its setting lines on one label
// column and one value column. body is its lines (settingLine, cardLine, a
// field); actions and danger, when given, end it with detailActions, each on a
// line of its own with lines, so none reads as acting on the one beside it.
// corner is nodes at its top right (+ Add, a binButton), on its first line: a
// bin alone shares that line with the detail's own, which keep clear of it.
// A tool appends more lines to it, or replaces them, as to any element; it adds
// no padding or margins of its own.
export function inlineDetail(o = {}) {
  const actions = o.actions?.length || o.danger ? detailActions(o.actions || [], o.danger) : null;
  if (o.lines) actions?.classList.add('kit-own-lines');
  return h('div', { class: 'kit-detail kit-stack' }, o.corner?.length ? h('div', { class: 'kit-detail-corner' }, o.corner) : null, o.body ?? null, actions);
}

// detailActions is an inline detail's last line, under the stack's rule:
// adds (buttons) in slots from the left, each its button's width, and danger
// alone at the right end, the room between them empty (rowSlots). On a phone
// the slots wrap rather than cut a button.
export function detailActions(adds = [], danger = null) {
  const slots = danger ? [...adds, null, danger] : adds;
  const widths = danger ? [...adds.map(() => 'auto'), 'minmax(0, 1fr)', 'auto'] : adds.map(() => 'auto');
  return h('div', { class: 'kit-card-line kit-detail-actions' }, rowSlots(slots, widths));
}

// formActions is a form's buttons, right under its last field: a setting line
// with no name, so they start in the value column, and no rule above them.
export function formActions(bs) {
  const line = settingLine({ name: '', control: h('span', { class: 'kit-btns' }, bs) });
  line.classList.add('kit-form-actions');
  return line;
}

let fieldIds = 0;

// nameless finds what in a setting's control the setting's name should name:
// the control itself when it is a form control or has a role, else the one
// input, select or textarea inside it; and only when that has no name of its
// own (an aria-label, an aria-labelledby, a label for it or around it).
function nameless(control) {
  if (!(control instanceof Element)) return null;
  const FIELD = 'input, select, textarea';
  let el = control;
  if (!control.matches(FIELD + ', button, [role]')) {
    const inside = control.querySelectorAll(FIELD);
    if (inside.length !== 1) return null;
    [el] = inside;
  }
  if (el.hasAttribute('aria-label') || el.hasAttribute('aria-labelledby') || el.closest('label')) return null;
  if (el.id && [...control.querySelectorAll('label')].some(l => l.htmlFor === el.id)) return null;
  return el;
}

// settingLine is one setting in a card, a card line whose height never
// depends on its right side: the name (and a muted hint after it) in a fixed
// first column, its control next, and the side (meta, then actions, as
// cardLine's) at the right end. On a phone the name and the side share the
// first row and the control is under them at full width; with no control the
// name, its hint and a meta with no actions are whole there, on as many lines
// as they take. The side never goes
// under the control: a meta too long for its row is cut with an ellipsis (its
// title says it whole) and the actions keep their width. The name is one line,
// cut with an ellipsis when it doesn't fit (its title says it whole). With no
// control it is the name and the side on one row; actions that don't fit
// beside the name go under it. A control with no name of its own (nameless)
// is named by the setting's name: id, or one the kit makes, ties them. top puts
// the name level with the first row of a control that has several (a rowsField),
// so what is under that row reads as under it.
export function settingLine(o) {
  const { meta, acts } = lineSide(o);
  const has = o.control !== undefined && o.control !== null && o.control !== false && o.control !== '';
  const label = h('span', { class: 'kit-setting-line-label', id: o.id || null }, o.name);
  const target = has ? nameless(o.control) : null;
  if (target) {
    if (!label.id) label.id = `kit-setting-${++fieldIds}`;
    target.setAttribute('aria-labelledby', label.id);
  }
  if (meta) meta.title = meta.textContent;
  return h('div', { class: 'kit-card-line kit-setting-line' + (has ? ' with-control' : '') + (o.top ? ' kit-setting-top' : '') },
    h('span', { class: 'kit-setting-line-name', title: o.name + (o.hint ? ' ' + o.hint : '') }, label,
      o.hint ? h('small', { class: 'kit-setting-line-hint' }, ' ' + o.hint) : null),
    has ? h('span', { class: 'kit-setting-line-control' }, o.control) : null,
    meta || acts.length ? h('span', { class: 'kit-card-line-side kit-setting-line-side' }, meta,
      acts.length ? h('span', { class: 'kit-setting-line-acts' }, meta ? ' · ' : null, dotted(acts)) : null) : null);
}

// textField is a label over a text input, with an optional hint line under it;
// onInput gets the value on every input. mono sets the input in the mono face
// (a repo, a code). lines of 2 or more draws a textarea of that many rows in
// place of the input (a pasted config). secret makes it a masked field for a
// secret's value: a password input with no autocomplete, spellcheck or
// capitals, carrying the attributes password managers skip a field by
// (1Password's data-1p-ignore and data-op-ignore, LastPass's data-lpignore,
// Bitwarden's data-bwignore, Dashlane's data-form-type="other"), so none
// offers to save it as a login. type is the input's own (date, url, number,
// email), labelHidden keeps the label for a screen reader alone, required marks
// it, and suggest is what it offers as you type. It returns { el, input }.
export function textField(o) {
  const cls = 'kit-input' + (o.mono ? ' mono' : '');
  const id = o.id || `kit-field-${++fieldIds}`;
  const input = o.lines >= 2
    ? h('textarea', { class: cls, id, rows: o.lines, value: o.value || '', placeholder: o.placeholder || '' })
    : h('input', { class: cls, type: o.secret ? 'password' : o.type || 'text', id, value: o.value || '', placeholder: o.placeholder || '' });
  if (o.secret && input.tagName === 'INPUT') {
    input.spellcheck = false;
    for (const [k, v] of [['autocomplete', 'off'], ['autocapitalize', 'none'], ['data-1p-ignore', ''], ['data-op-ignore', ''],
      ['data-lpignore', 'true'], ['data-bwignore', ''], ['data-form-type', 'other']]) input.setAttribute(k, v);
  }
  if (o.required) input.required = true;
  const picks = o.suggest?.length ? h('datalist', { id: `${id}-suggest` }, o.suggest.map(v => h('option', { value: v }))) : null;
  if (picks) input.setAttribute('list', picks.id);
  if (o.onInput) input.addEventListener('input', () => o.onInput(input.value));
  const el = h('div', { class: 'kit-field' },
    h('label', { class: 'kit-field-label' + (o.labelHidden ? ' kit-label-hidden' : ''), for: input.id }, o.label),
    input, picks,
    o.hint ? h('p', { class: 'kit-field-hint' }, o.hint) : null);
  return { el, input };
}

// tick is a checkbox and its words in one label, the box centred on the
// words; onChange gets checked on every change. It returns { el, input }.
export function tick(o) {
  const input = h('input', { type: 'checkbox', checked: !!o.checked, value: o.value !== undefined ? o.value : null });
  if (o.onChange) input.addEventListener('change', () => o.onChange(input.checked));
  return { el: h('label', { class: 'kit-tick' }, input, h('span', null, o.label)), input };
}

// tickList is a list of ticks, one per line, stacked one under another at
// every width: each a tick with its words and, given detail, a muted line
// (kit-meta) under them. onChange gets the tick's value and checked on every
// change. A disabled item is fixed: its box can't change, so onChange never
// hears it, and its words read muted. It returns { el, ticks }, each tick
// { el, input }, so the caller reads input.checked and input.value.
export function tickList(o) {
  const ticks = (o.items || []).map(it => {
    const t = tick({ label: it.label, value: it.value, checked: it.checked,
      onChange: o.onChange ? checked => o.onChange(t.input.value, checked) : undefined });
    if (it.disabled) t.input.disabled = true;
    if (it.detail) t.el.querySelector('span').append(h('span', { class: 'kit-meta' }, it.detail));
    return t;
  });
  return { el: h('div', { class: 'kit-tick-list' }, ticks.map(t => t.el)), ticks };
}

// The one pop-out open on the page (a row's ⋯ menu, a dropdown): opening
// another closes it.
let popOpen = null;

// popOut is the open and close of a button's pop-out, shared by rowMenu and
// pickField: show opens pop and closes whichever was open; a press outside
// wrap, or Esc, closes it. onToggle hears it open and close unless the call
// was quiet; onClose hears every close, quiet ones too. It listens on the document wrap lives in. A pop with the popover
// attribute shows in the top layer, over any card or sheet that would clip it,
// so it adds nothing to the page's size. place, when given, puts the pop where
// it belongs (placePop): called once it shows, and again when the window is
// resized or anything but the pop itself scrolls, so it stays at its button.
// A pop opened before it is in the page, or taken out of the top layer by the
// browser when its row is moved, shows there once it is in the page.
export function popOut({ wrap, btn, pop, onToggle, place, onClose }) {
  let doc = null, win = null, watch = null, was = false, kind = null;
  const moved = e => {
    if (e.target !== pop) place(e);
  };
  // Into the top layer, and to its place: at once when the pop is in the
  // page, else when the page next changes with it in. The browser takes a
  // pop out of the top layer when its row leaves the page or moves in it; one
  // that has left the page and is not back by the end of that change is
  // closed, quietly: nothing of it listens on.
  const top = () => {
    if (pop.hidden) return;
    if (!pop.isConnected) {
      if (was) close(true);
      return;
    }
    was = true;
    if (kind !== null) {
      // Drawn before it was in the page (wait): a top-layer pop again, with
      // the focus the caller gave one of its lines meanwhile.
      const had = doc.activeElement;
      pop.setAttribute('popover', kind);
      kind = null;
      Object.assign(pop.style, { position: '', opacity: '' });
      pop.showPopover();
      if (pop.contains(had) && doc.activeElement !== had) had.focus({ preventScroll: true });
    } else if (pop.hasAttribute('popover')) {
      if (pop.matches(':popover-open')) return;
      pop.showPopover();
    }
    raise(doc);
    place?.();
  };
  // A top-layer pop shown before it is in the page cannot show, and nothing
  // in it could take the focus until it does. A caller that redraws a row
  // with its menu open gives a line the focus as soon as the row is in (a
  // microtask queued while building it, which runs before the watch below
  // hears of the row). So until then the pop is an ordinary element, fixed
  // (it adds nothing to the page's size and a focus scrolls nothing) and not
  // drawn; top makes it the top-layer pop before the page is next drawn.
  const wait = () => {
    kind = pop.getAttribute('popover');
    pop.removeAttribute('popover');
    Object.assign(pop.style, { position: 'fixed', opacity: '0' });
  };
  const outside = e => {
    if (!wrap.contains(e.target)) close();
  };
  const esc = e => {
    if (e.key === 'Escape') close();
  };
  function close(quiet) {
    if (pop.hidden) return;
    pop.hidden = true;
    // A pop whose document went away (a removed frame) refuses to hide; it is
    // gone with it.
    try {
      if (pop.matches(':popover-open')) pop.hidePopover();
    } catch { /* its document is gone */ }
    watch?.disconnect();
    watch = null;
    if (kind !== null) {
      pop.setAttribute('popover', kind);
      kind = null;
      Object.assign(pop.style, { position: '', opacity: '' });
    }
    win?.removeEventListener('scroll', moved, true);
    win?.removeEventListener('resize', moved);
    win = null;
    btn.setAttribute('aria-expanded', 'false');
    doc?.removeEventListener('click', outside, true);
    doc?.removeEventListener('keydown', esc);
    if (popOpen === close) popOpen = null;
    if (!quiet) onToggle?.(false);
    onClose?.();
  }
  function show(quiet) {
    popOpen?.(quiet);
    doc = wrap.ownerDocument;
    pop.hidden = false;
    was = false;
    const layer = pop.hasAttribute('popover');
    if (layer && !pop.isConnected) wait();
    top();
    if (layer) {
      watch = new MutationObserver(top);
      watch.observe(doc, { childList: true, subtree: true });
    }
    if (place) {
      win = doc.defaultView;
      win?.addEventListener('scroll', moved, true);
      win?.addEventListener('resize', moved);
    }
    btn.setAttribute('aria-expanded', 'true');
    doc.addEventListener('click', outside, true);
    doc.addEventListener('keydown', esc);
    popOpen = close;
    if (!quiet) onToggle?.(true);
  }
  return { show, close, get open() { return !pop.hidden; } };
}

// A walk's ring and note (spotlight.js) and the tour's overlay (tour.js) are
// in the top layer too, and stay above any pop-out: the top layer draws in
// the order things entered it, so a pop-out shown after them puts them in
// again, keeping the focus and the scroll they had.
const ABOVE = '.kit-spot-ring, .kit-spot-card, .kit-tour';
function raise(doc) {
  for (const el of doc.querySelectorAll(ABOVE)) {
    if (!el.matches(':popover-open')) continue;
    const had = doc.activeElement, y = el.scrollTop;
    el.hidePopover();
    el.showPopover();
    el.scrollTop = y;
    if (had && had.isConnected && doc.activeElement !== had) had.focus({ preventScroll: true });
  }
}

// placePop puts a top-layer pop (position fixed) at its button, for pickField
// and rowMenu alike: 4px below the button when it fits there or there is more
// room below than above, else 4px above it; either way never taller than the
// room, scrolling inside itself. Across, pickField's menu (the default) goes
// on the button's left edge when it fits from there within the nearest card
// or sheet and the window, else on its right edge when it fits from that,
// else on the left edge wrapped to the room it has, and is never narrower
// than the button. right is a row menu's: on the button's right edge when it
// fits from there within the window, else its left edge when it fits from
// that, else the edge with more room, wrapped to it.
export function placePop(btn, pop, { right = false } = {}) {
  const doc = btn.ownerDocument;
  const b = btn.getBoundingClientRect();
  const c = right ? null : btn.closest('.kit-card, .kit-float')?.getBoundingClientRect();
  const fromLeft = Math.min(doc.documentElement.clientWidth, c ? c.right : Infinity) - b.left;
  const fromRight = b.right - Math.max(0, c ? c.left : 0);
  Object.assign(pop.style, { top: `${b.bottom + 4}px`, left: `${b.left}px`, right: 'auto', bottom: 'auto', minWidth: right ? '' : `${b.width}px`, maxWidth: '', maxHeight: '' });
  const w = pop.offsetWidth;
  const onRight = right ? w <= fromRight || (w > fromLeft && fromRight >= fromLeft) : w > fromLeft && w <= fromRight;
  const room = onRight ? fromRight : fromLeft;
  if (w > room) pop.style.maxWidth = `${Math.max(room, b.width)}px`;
  if (onRight) pop.style.left = `${b.right - pop.offsetWidth}px`;
  // Below the button when it fits there or there is more room below than
  // above; else above it. Either way capped to the room, scrolling inside.
  const winH = doc.defaultView.innerHeight;
  const below = winH - b.bottom - 4 - 8, above = b.top - 4 - 8;
  const tall = pop.offsetHeight;
  if (tall > below && above > below) {
    const ht = Math.min(tall, above);
    Object.assign(pop.style, { top: `${b.top - 4 - ht}px`, maxHeight: `${ht}px` });
  } else {
    pop.style.maxHeight = `${Math.max(0, below)}px`;
  }
}

// scrollerOf is what scrolls btn up and down the page.
function scrollerOf(btn) {
  const doc = btn.ownerDocument;
  for (let el = btn.parentElement; el; el = el.parentElement) {
    if (/auto|scroll/.test(doc.defaultView.getComputedStyle(el).overflowY)) return el;
  }
  return doc.scrollingElement;
}

// placeList puts pickField's long menu (menu: 'list') under its button,
// whatever the room, its list scrolling inside when even that is short; on a
// phone it is the window's width.
function placeList(btn, pop) {
  const win = btn.ownerDocument.defaultView;
  const b = btn.getBoundingClientRect();
  const wide = btn.ownerDocument.documentElement.clientWidth - 12;
  const phone = win.matchMedia('(width <= 640px)').matches;
  Object.assign(pop.style, { top: `${b.bottom + 4}px`, left: '6px', right: 'auto', bottom: 'auto', minWidth: `${phone ? wide : b.width}px`, maxWidth: phone ? `${wide}px` : '',
    maxHeight: `${Math.max(120, win.innerHeight - b.bottom - 12)}px` });
  if (!phone) pop.style.left = `${Math.max(6, Math.min(b.left, 6 + wide - pop.offsetWidth))}px`;
}

// roomFor scrolls btn's row up until pop, open under it, shows whole, never
// under the band; a row near the end of its column gets room under it meanwhile.
// It returns what takes that room away again.
function roomFor(btn, pop) {
  const doc = btn.ownerDocument;
  const win = doc.defaultView;
  pop.style.maxHeight = 'none';
  const tall = pop.offsetHeight;
  const at = btn.getBoundingClientRect();
  const box = scrollerOf(btn);
  // A sheet is no taller than it needs: room added in it would show as a gap.
  if (box.closest('.kit-sheet')) return () => {};
  const top = Math.max(box === doc.scrollingElement ? 0 : box.getBoundingClientRect().top, doc.querySelector('.kit-band')?.getBoundingClientRect().bottom ?? 0);
  const by = Math.min(tall - (win.innerHeight - at.bottom - 12), at.top - top - 8);
  if (by <= 0) return () => {};
  const short = by - (box.scrollHeight - box.clientHeight - box.scrollTop);
  const was = box.style.paddingBottom;
  if (short > 0) box.style.paddingBottom = `calc(${win.getComputedStyle(box).paddingBottom} + ${Math.ceil(short)}px)`;
  box.scrollBy({ top: by, behavior: 'instant' });
  return () => { if (short > 0) box.style.paddingBottom = was; };
}

// pickField is the kit's dropdown: a label over a button drawn as kit-input
// with a chevron, naming the current choice, that opens the kit's menu surface
// (kit-row-pop) listing each choice ({ value, label, detail?, blank? }) with
// its muted detail line and the current one in the soft signal fill. A blank
// choice (one that stands for none picked yet) reads muted on the button. The
// menu shows in the top layer, placed by placePop: 4px below the button on its
// left edge, or its right edge when the left would run past the nearest card,
// sheet or the window (neither fitting, the left edge with its lines wrapped),
// and is never narrower than the button.
// Enter, Space or an arrow opens it on the current choice, arrows move, Enter,
// Space or a press picks, Esc closes and gives the button the focus back. onPick hears a value that differs from the current one. It
// returns { el, button, value, set(value) }; set picks without onPick.
// more ({ label, choices }) ends the menu with one line reading label, set off
// by a rule: a press, Enter or Space on it picks nothing and leaves the menu
// open, with the line replaced by more.choices and the focus on the first of
// them. The menu opens collapsed every time, unless the current value is only
// in more.choices: then it opens on the longer list, so the current choice is
// always in the menu. labelHidden keeps the label for a screen reader and
// does not draw it (a grid or a table cell that already names the dropdown).
// size 'compact' is the dropdown for a bar or a band (kit-pick-compact on the
// field): the button 28px high with 12px words, the menu's rows as ever.
// reads is what the button shows instead of the current choice's label: a
// string, or a function of the current choice (undefined when the value is no
// choice), asked again on every pick and every set, so set(value) with the
// value it has reads again. With reads the button's title is those words in
// full, and the button is named by its label then those words. The menu
// reads each choice's own label. onCurrent hears a press, Enter or Space on
// the choice that is already the current one, after the menu has closed;
// onPick does not hear it. Without onCurrent that press only closes the menu.
// choices may hold { heading: '…' }, a muted label over the choices after it,
// and { separator: true }, a line between them, drawn as rowMenu draws them
// (div.kit-row-head and hr, both role presentation): neither is an option,
// takes the focus, is reached by the arrows or picks anything.
// menu 'list' is for a long menu whose choices each have a detail (what a new
// step does): its rows close together and up to 560px wide, always under the
// button, the page scrolled up to make the room, so all of it shows at once.
// search, the words in an empty field, puts a field over the choices that
// narrows them to those whose label or detail holds what is typed; it has the
// focus when the menu opens, ↓ goes to the first choice left and Enter picks it
// (with nothing typed it closes the menu and changes nothing).
// disabled turns the button off, and data is its data-* attributes.
export function pickField(o) {
  const rest = o.more?.choices || [];
  const shown = o.choices.filter(c => !c.separator && c.heading === undefined);
  const all = [...shown, ...rest];
  let value = o.value ?? shown[0]?.value;
  const name = h('span', { class: 'kit-pick-label' });
  const says = o.reads !== undefined && o.reads !== null;
  const btn = h('button', {
    class: 'kit-input kit-pick-btn', type: 'button', id: o.id || `kit-field-${++fieldIds}`,
    'aria-haspopup': 'listbox', 'aria-expanded': 'false', disabled: !!o.disabled, dataset: o.data,
  }, name);
  const opts = all.map(c => h('button', {
    class: 'kit-pick-opt', type: 'button', role: 'option', dataset: { value: c.value },
    onclick: () => pick(c.value),
  }, h('span', { class: 'kit-pick-name' }, c.label), c.detail ? h('span', { class: 'kit-pick-detail' }, c.detail) : null));
  // The menu's lines in choices' order: each choice's option, each heading
  // and line where it stands.
  let nth = 0;
  const menuLines = o.choices.map(c => {
    if (c.separator) return h('hr', { role: 'presentation' });
    if (c.heading !== undefined) return h('div', { class: 'kit-row-head', role: 'presentation' }, c.heading);
    return opts[nth++];
  });
  // The line that opens the rest, and the rule over it: kept in the menu and
  // hidden once pressed, so the press's target stays in the page.
  const moreLine = rest.length
    ? h('button', { class: 'kit-pick-opt kit-pick-more', type: 'button', role: 'option', 'aria-selected': 'false', onclick: () => expand() }, o.more.label)
    : null;
  const rule = moreLine ? h('hr', { role: 'presentation' }) : null;
  const find = o.search ? h('input', { class: 'kit-input kit-pick-find', type: 'search', placeholder: o.search, 'aria-label': o.search, oninput: () => narrow() }) : null;
  // While there are words every choice is looked through, the rest behind the
  // more line too, which goes meanwhile; the menu moves back to its button as
  // it shrinks.
  const narrow = () => {
    const words = find.value.trim().toLowerCase();
    if (moreLine) moreLine.hidden = !!words || wide;
    opts.forEach((b, i) => { b.hidden = words ? !`${all[i].label} ${all[i].detail || ''}`.toLowerCase().includes(words) : i >= shown.length && !wide; });
    for (const n of pop.querySelectorAll(':scope > .kit-row-head, :scope > hr')) n.hidden = !!words || (n === rule && wide);
    if (p.open) place();
  };
  const pop = h('div', { class: 'kit-row-pop kit-pick-pop' + (o.menu === 'list' ? ' kit-pick-list' : ''), role: 'listbox', 'aria-labelledby': btn.id, popover: 'manual' }, find, menuLines, opts.slice(shown.length), rule, moreLine);
  pop.hidden = true;
  const box = h('div', { class: 'kit-pick' }, btn, pop);
  const label = h('label', { class: 'kit-field-label' + (o.labelHidden ? ' kit-label-hidden' : ''), for: btn.id }, o.label);
  const el = h('div', { class: 'kit-field' + (o.size === 'compact' ? ' kit-pick-compact' : '') }, label, box);
  // With reads, the button is named by its label and then its words: ids of
  // the kit's own, since the caller's id may hold a space.
  if (says) {
    const n = ++fieldIds;
    label.id = `kit-pick-label-${n}`;
    name.id = `kit-pick-reads-${n}`;
    btn.setAttribute('aria-labelledby', `${label.id} ${name.id}`);
  }
  const place = () => (o.menu === 'list' ? placeList : placePop)(btn, pop);
  let roomBack = null;
  const p = popOut({ wrap: box, btn, pop, onToggle: on => on || closed(), place, onClose: () => { roomBack?.(); roomBack = null; } });
  // Whether the rest shows: the lines the arrows walk are the choices shown,
  // then the more line while it is there.
  let wide = false;
  const walk = () => (moreLine && !wide && !find?.value.trim() ? [...opts.slice(0, shown.length), moreLine] : opts).filter(b => !find || !b.hidden);
  const onlyInRest = () => !shown.some(c => c.value === value) && rest.some(c => c.value === value);
  function widen(on) {
    wide = on;
    if (!moreLine) return;
    opts.slice(shown.length).forEach(b => { b.hidden = !on; });
    moreLine.hidden = rule.hidden = on;
  }
  function expand() {
    widen(true);
    place();
    show(opts[shown.length]);
  }
  const at = () => Math.max(0, all.findIndex(c => c.value === value));

  function set(v) {
    value = v;
    const c = all.find(x => x.value === v);
    const words = !says ? (c ? c.label : '') : String(typeof o.reads === 'function' ? o.reads(c) : o.reads);
    name.textContent = words;
    if (says) btn.title = words;
    btn.classList.toggle('blank', !!c?.blank);
    opts.forEach((b, i) => {
      const on = all[i].value === v;
      b.classList.toggle('on', on);
      b.setAttribute('aria-selected', String(on));
    });
    if (p.open && !wide && onlyInRest()) widen(true);
  }
  // An option given the focus is scrolled into view inside the menu.
  const show = opt => {
    opt?.focus({ preventScroll: true });
    opt?.scrollIntoView({ block: 'nearest' });
  };
  // Esc is the menu's while it is open: taken at the window, before a sheet's
  // own Esc would close the sheet.
  const esc = e => {
    if (!p.open) return closed();
    // A field taken off the page while open: close quietly and let the key by.
    if (!pop.isConnected) {
      p.close(true);
      return closed();
    }
    if (e.key !== 'Escape' || e.isComposing) return;
    e.preventDefault();
    e.stopPropagation();
    close();
  };
  let win = null;
  function open() {
    widen(onlyInRest());
    if (find) {
      find.value = '';
      narrow();
    }
    p.show();
    if (o.menu === 'list') {
      roomBack = roomFor(btn, pop);
      place();
    }
    win = box.ownerDocument.defaultView;
    win.addEventListener('keydown', esc, true);
    if (find) find.focus({ preventScroll: true });
    else show(opts[at()]);
  }
  function closed() {
    win?.removeEventListener('keydown', esc, true);
    win = null;
  }
  function close() {
    p.close();
    btn.focus();
  }
  function pick(v) {
    const changed = v !== value;
    set(v);
    close();
    if (changed) o.onPick?.(v);
    else o.onCurrent?.(v);
  }
  btn.addEventListener('click', () => (p.open ? p.close() : open()));
  btn.addEventListener('keydown', e => {
    if (!['Enter', ' ', 'ArrowDown', 'ArrowUp'].includes(e.key)) return;
    e.preventDefault();
    if (p.open) p.close();
    else open();
  });
  pop.addEventListener('keydown', e => {
    const lines = walk();
    if (e.target === find) {
      if (e.key === 'ArrowDown' || e.key === 'Enter') {
        e.preventDefault();
        if (e.key === 'ArrowDown') show(lines[0]);
        else if (e.isComposing) return;
        else if (!find.value.trim()) close();
        else if (lines.length) pick(all[opts.indexOf(lines[0])].value);
      } else if (e.key === 'Tab') p.close();
      return;
    }
    const i = lines.indexOf(e.target);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const n = lines.length;
      show(lines[((i < 0 ? Math.max(0, lines.indexOf(opts[at()])) : i) + (e.key === 'ArrowDown' ? 1 : n - 1)) % n]);
    } else if ((e.key === 'Enter' || e.key === ' ') && i >= 0) {
      e.preventDefault();
      if (lines[i] === moreLine) expand();
      else pick(all[opts.indexOf(lines[i])].value);
    } else if (e.key === 'Tab') {
      p.close();
    }
  });
  widen(false);
  set(value);
  return { el, button: btn, get value() { return value; }, set };
}

// The last part of a folder's path (~/code/shop-api/ gives shop-api), which a
// new workspace's name starts as.
const lastPart = path => String(path || '').split(/[/\\]+/).filter(Boolean).pop() || '';

const LOCAL_PLACE = 'This device only';

// addWorkspaceForm is the one form every tool adds a workspace with (a
// workspace is a name one or more folders share), built from textField and
// pickField: Folder (mono, a path), then Workspace name, which starts as the
// folder's last part and follows the folder until the person types a name
// (an emptied name follows again; a name given in o.name is the person's).
// Its state, under it, reads new, or joins <name> when the name is one of
// o.workspaces (each a name, or { name }).
// With o.places (pickField choices; an empty list too) and a new name, a
// third field, Specs and plans go to, picks one: "This device only"
// (value '') first and chosen, then the places, with o.placesHint under it;
// while the name is a workspace's the field is hidden and place is ''.
// The form is inset under the field that opens it (kit-add-inset: a rule
// down its left edge); inset false draws it flush, for a card of its own.
// onChange hears { folder, name, place } on every change, the name trimmed;
// the form saves nothing. o.error, or setError(text), puts a line under
// Folder (the hint line, role alert, since a field has no error look), which
// a change to the folder clears before onChange, so onChange may set it
// again. setPlaces(places, hint) replaces the places (those of the folder
// typed), keeping the pick when it is still there, without onChange. It
// returns { el, value, setError, setPlaces }.
export function addWorkspaceForm(o = {}) {
  const known = (o.workspaces || []).map(w => (typeof w === 'string' ? { name: w } : w));
  let typed = !!o.name;
  let place = '';
  const error = h('p', { class: 'kit-field-hint', role: 'alert' });
  const folder = textField({ label: 'Folder', mono: true, value: o.folder || '', onInput: () => {
    if (!typed) name.input.value = lastPart(folder.input.value);
    setError('');
    changed();
  } });
  folder.el.append(error);
  const name = textField({ label: 'Workspace name', value: o.name || lastPart(o.folder), hint: 'new', onInput: v => {
    typed = v !== '';
    changed();
  } });
  const hint = name.el.querySelector('.kit-field-hint');
  const el = h('div', { class: 'kit-add-workspace' + (o.inset === false ? '' : ' kit-add-inset') }, folder.el, name.el);
  let pick = null;
  const joins = () => known.find(w => w.name === name.input.value.trim());
  const value = () => ({ folder: folder.input.value, name: name.input.value.trim(), place: pick && !pick.el.hidden ? place : '' });
  function setError(text) {
    error.textContent = text || '';
    error.hidden = !text;
  }
  function draw() {
    const w = joins();
    hint.textContent = w ? `joins ${w.name}` : 'new';
    if (pick) pick.el.hidden = !!w;
  }
  function changed() {
    draw();
    if (o.onChange) o.onChange(value());
  }
  function setPlaces(places, placesHint) {
    if (pick) pick.el.remove();
    pick = null;
    if (!places) return;
    if (!places.some(c => c.value === place)) place = '';
    pick = pickField({ label: 'Specs and plans go to', choices: [{ value: '', label: LOCAL_PLACE }, ...places], value: place,
      onPick: v => { place = v; changed(); } });
    if (placesHint) pick.el.append(h('p', { class: 'kit-field-hint' }, placesHint));
    el.append(pick.el);
    draw();
  }
  setError(o.error);
  setPlaces(o.places, o.placesHint);
  draw();
  return { el, get value() { return value(); }, setError, setPlaces };
}

// The chip press being handled: a chipPick of the same label drawn during it
// is the redraw, and takes the focus back.
let chipPress = null;

// chipPick is a group of chips to choose from, named by its label: one
// button.kit-chip per chip ({ value, label, remove? }), those in chosen on
// with aria-pressed. One-of (the default): a press on the chip that is on
// does nothing, a press on another calls onToggle(value). many: every press
// calls onToggle(value). A chip with remove gets a ✕ button beside it (a
// sibling, named by remove) that calls onRemove(value). The caller keeps the
// state and redraws, as with sortSwitch; when the press had the focus and the
// group is redrawn during it, the chip pressed gets the focus back (after a
// remove, the ✕ that took its place, else the one before it). labelHidden
// keeps the label for a screen reader and does not draw it.
export function chipPick(o) {
  const chosen = new Set(o.chosen || []);
  const id = `kit-chips-${++fieldIds}`;
  const chips = [], xs = [];
  const set = h('div', { class: 'kit-chip-set' }, o.chips.map(c => {
    const on = chosen.has(c.value);
    const chip = h('button', {
      class: 'kit-chip' + (on ? ' on' : ''), type: 'button', dataset: { value: c.value }, 'aria-pressed': String(on),
      onclick: () => {
        if (o.many || !on) press(chip, { label: o.label, value: c.value }, () => o.onToggle(c.value));
      },
    }, c.label);
    chips.push(chip);
    if (!c.remove) return chip;
    const x = h('button', {
      class: 'kit-chip-x', type: 'button', 'aria-label': c.remove, title: c.remove,
      onclick: () => press(x, { label: o.label, x: xs.indexOf(x) }, () => o.onRemove?.(c.value)),
    }, '✕');
    xs.push(x);
    return h('span', { class: 'kit-chip-rm' + (on ? ' on' : '') }, chip, x);
  }));
  const el = h('div', { class: 'kit-chip-pick', role: 'group', 'aria-labelledby': id },
    h('span', { class: 'kit-field-label' + (o.labelHidden ? ' kit-label-hidden' : ''), id }, o.label), set);
  if (chipPress && !chipPress.made && chipPress.label === o.label) {
    chipPress.made = chipPress.x === undefined
      ? chips[o.chips.findIndex(c => c.value === chipPress.value)]
      : xs[Math.min(chipPress.x, xs.length - 1)];
  }
  function press(from, what, run) {
    const had = from.ownerDocument.activeElement === from;
    const p = chipPress = { ...what, made: null };
    try {
      run();
    } finally {
      chipPress = null;
    }
    if (had && p.made?.isConnected) p.made.focus();
  }
  return el;
}

// confirmBox is a tinted box inside a card for an error, or for something an
// agent proposes: its words, then a row of buttons. A question that removes or
// stops something is confirm's (sheet.js). tone signal (the default) or danger.
export function confirmBox(o) {
  const tone = o.tone === 'danger' ? 'danger' : 'signal';
  return h('div', { class: 'kit-confirm ' + tone, role: 'group' },
    h('div', { class: 'kit-confirm-body' }, o.body),
    o.buttons && o.buttons.length ? buttons(o.buttons) : null);
}

// emptyCard is the card a list shows with nothing in it: a centred line of
// muted words and one button, { label, run, fill }.
export function emptyCard(o) {
  const a = o.action;
  return h('div', { class: 'kit-card kit-empty-card' },
    h('p', { class: 'kit-empty-card-text' }, o.text),
    a ? h('button', { class: 'kit-btn' + (a.fill ? ' fill' : ''), type: 'button', onclick: () => a.run && a.run() }, a.label) : null);
}

// keyedRows keeps a list's rows by key, so a poll changes only what changed:
// set(items) draws a row for a new key, removes the row of a key gone, calls
// update(row, item) only for an item whose data (as JSON) differs from last
// time, and puts the rows in the items' order by moving them. An open menu,
// details or input inside an unchanged row is never replaced. Without update,
// a changed row is drawn anew in its place. The container holds only the rows.
export function keyedRows(container, o) {
  let rows = new Map(); // key → { el, data }
  const place = (el, ref) => {
    if (el === ref) return;
    // moveBefore keeps a moved row's focus and state where the browser has it.
    if (container.moveBefore && el.parentNode === container && container.isConnected) {
      try {
        container.moveBefore(el, ref);
        return;
      } catch {
        // fall through to the plain move
      }
    }
    container.insertBefore(el, ref);
  };
  return {
    set(items) {
      const next = new Map();
      for (const item of items) {
        const key = String(o.key(item));
        if (next.has(key)) continue;
        const data = JSON.stringify(item);
        const had = rows.get(key);
        let el;
        if (!had) el = o.draw(item);
        else if (had.data === data) el = had.el;
        else if (o.update) {
          el = had.el;
          o.update(el, item);
        } else {
          el = o.draw(item);
          had.el.replaceWith(el);
        }
        next.set(key, { el, data });
      }
      for (const [key, r] of rows) if (!next.has(key)) r.el.remove();
      let ref = container.firstChild;
      for (const { el } of next.values()) {
        place(el, ref);
        ref = el.nextSibling;
      }
      rows = next;
    },
    get: key => rows.get(String(key))?.el ?? null,
  };
}

// codeBlock shows source with line numbers: a gutter <pre> and a source <pre>,
// two text nodes however long the file. It scrolls sideways, never wraps.
export function codeBlock(src, o = {}) {
  const start = o.start ?? 1;
  const lines = src.split(/\r?\n/);
  if (lines.length > 1 && lines[lines.length - 1] === '') lines.pop();
  const text = lines.join('\n');
  const gutter = lines.map((_, i) => start + i).join('\n');
  return h('div', { class: 'kit-code' },
    h('pre', { class: 'kit-gutter', 'aria-hidden': 'true' }, gutter),
    h('pre', { class: 'kit-src' }, o.highlight ? o.highlight(text) : text));
}

// fold is a collapsible section: a small-caps label with a disclosure. plain
// writes the label as it is given, for a fold among a detail's lines (More
// options), whose setting lines keep the detail's two columns.
export function fold(label, content, o = {}) {
  return h('details', { class: 'kit-fold' + (o.plain ? ' plain' : ''), open: !!o.open },
    h('summary', { class: 'kit-label' }, label),
    h('div', { class: 'kit-fold-body' }, content));
}

// noteField is an inline note: ↵ or blur commits a changed value, Esc
// reverts and leaves. While it has focus the keyboard layer ignores page keys.
export function noteField(o) {
  let committed = o.value || '';
  const input = h('input', { class: 'kit-note', type: 'text', value: committed, placeholder: o.placeholder || '' });
  const commit = () => {
    if (input.value === committed) return;
    committed = input.value;
    o.onCommit(committed);
  };
  submitOnEnter(input, commit);
  input.addEventListener('keydown', e => {
    if (e.key === 'Escape') {
      input.value = committed;
      input.blur();
    }
  });
  input.addEventListener('blur', commit);
  return input;
}

const stateLabel = new Map(MESSAGE_STATES.map(s => [s.state, s.label]));

// messagePill is where one message the user sent stands: the state's pill, its
// label from tools-common/msgstate's list (msgstate.js), and the line under it
// (who has it, or what the agent is doing). An unknown state shows as itself.
export function messagePill(state, line, label) {
  return h('span', { class: 'kit-msg' },
    h('span', { class: 'kit-pill', dataset: { state } }, label || (stateLabel.get(state) ?? state)),
    line ? h('span', { class: 'kit-msg-line' }, line) : null);
}

// copyBox shows a command to run whole, in the mono face, wrapping rather than
// hiding, with a Copy button that writes it to the clipboard and reads
// ✓ Copied for two seconds. It is a plain button; fill makes it the screen's
// one filled one. The button keeps its words as its name, described
// by the command (or by label, hidden from sight); a polite live region says
// Copied. Where the clipboard is refused or missing it selects the command
// instead, for the reader to copy by hand.
export function copyBox(o) {
  const id = `kit-copy-${++fieldIds}`;
  const code = h('code', { id: o.label ? null : id }, o.text);
  const desc = o.label ? h('span', { class: 'kit-label-hidden', id }, o.label) : null;
  const live = h('span', { class: 'kit-label-hidden', role: 'status', 'aria-live': 'polite' });
  let timer = null;
  const reset = () => {
    timer = null;
    el.classList.remove('done');
    btn.textContent = 'Copy';
    live.textContent = '';
  };
  const select = () => {
    const sel = code.ownerDocument.getSelection();
    sel.removeAllRanges();
    sel.selectAllChildren(code);
  };
  const copy = () => {
    const clip = navigator.clipboard;
    if (!clip?.writeText) {
      select();
      return;
    }
    clip.writeText(o.text).then(() => {
      el.classList.add('done');
      btn.textContent = '✓ Copied';
      live.textContent = 'Copied';
      clearTimeout(timer);
      timer = setTimeout(reset, 2000);
    }, select);
  };
  const btn = h('button', { class: 'kit-btn' + (o.fill ? ' fill' : ''), type: 'button', 'aria-describedby': id, onclick: copy }, 'Copy');
  const el = h('div', { class: 'kit-copy' }, code, btn, desc, live);
  return el;
}

const SVG = 'http://www.w3.org/2000/svg';

// icon draws a 14px stroked SVG, hidden from screen readers, from its shapes:
// [tag, attributes] pairs.
function icon(shapes) {
  const svg = document.createElementNS(SVG, 'svg');
  for (const [k, v] of Object.entries({ viewBox: '0 0 16 16', width: '14', height: '14', 'aria-hidden': 'true' })) svg.setAttribute(k, v);
  for (const [tag, attrs] of shapes) {
    const s = document.createElementNS(SVG, tag);
    for (const [k, v] of Object.entries({ fill: 'none', stroke: 'currentColor', ...attrs })) s.setAttribute(k, v);
    svg.append(s);
  }
  return svg;
}

const copyIcon = () => icon([
  ['rect', { x: '5', y: '5', width: '8.5', height: '8.5', rx: '1.5', 'stroke-width': '1.4' }],
  ['path', { d: 'M10.5 3.2V3a1.5 1.5 0 0 0-1.5-1.5H3A1.5 1.5 0 0 0 1.5 3v6A1.5 1.5 0 0 0 3 10.5h.2', 'stroke-width': '1.4' }],
]);
const checkIcon = () => icon([
  ['path', { d: 'M3 8.5l3.2 3L13 4.5', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }],
]);

const binIcon = () => icon(['M2.5 4h11', 'M6 4V2.5h4V4', 'M3.8 4l.8 9.5h6.8l.8-9.5', 'M6.5 6.5v4.5', 'M9.5 6.5v4.5']
  .map(d => ['path', { d, 'stroke-width': '1.4', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }]));

// binButton is a Remove drawn as a bin, for a detail's corner: 28px square,
// label its name and its title, data its data-* attributes.
export function binButton(o) {
  return h('button', {
    class: 'kit-bin', type: 'button', disabled: !!o.disabled, 'aria-label': o.label, title: o.label, dataset: o.data,
    onclick: () => o.run(),
  }, binIcon());
}

// copiedLive is the one polite region every copyButton says Copied in, kept
// in the body: a button's own children are not read as a live region.
function copiedLive(doc) {
  let live = doc.querySelector('body > .kit-copy-live');
  if (!live) {
    live = h('span', { class: 'kit-label-hidden kit-copy-live', role: 'status', 'aria-live': 'polite' });
    doc.body.append(live);
  }
  return live;
}

// copyButton is an icon-only copy button (two overlapping squares, no words),
// named by label (default Copy) as its aria-label and title. A press writes
// text to the clipboard the way copyBox does and, once written, shows a check
// with the button marked done for 1.5 seconds while a polite live region says
// Copied. Where the clipboard is refused or missing nothing changes.
export function copyButton(o) {
  const label = o.label || 'Copy';
  let timer = null;
  const reset = () => {
    timer = null;
    btn.classList.remove('done');
    btn.replaceChildren(copyIcon());
    const live = btn.ownerDocument.querySelector('body > .kit-copy-live');
    if (live) live.textContent = '';
  };
  const copy = () => {
    const clip = navigator.clipboard;
    if (!clip?.writeText) return;
    clip.writeText(o.text).then(() => {
      btn.classList.add('done');
      btn.replaceChildren(checkIcon());
      copiedLive(btn.ownerDocument).textContent = 'Copied';
      clearTimeout(timer);
      timer = setTimeout(reset, 1500);
    }, () => {});
  };
  const btn = h('button', { class: 'kit-copy-btn', type: 'button', 'aria-label': label, title: label, onclick: copy }, copyIcon());
  return btn;
}
