// The split page's bar across the top: the kit's quieter bar (kit-bar,
// kit-brand, kit-bar-brand-menu, kit-row-menu, kit-ctl, from /_kit/kit.css),
// drawn from the place the page's host gives (GET /api/split/place): the
// brand names the tool whose page is in front on the right (the page's host,
// cast, with none), after the kit's icon of it (/_kit/icons/), and its ▾
// opens a menu of the workspace, ⌂ Workspace tools (when the place names a
// launcher; on a person's own machine the machine's name alone, then ⌂ Home)
// and the place's tools, the brand's
// marked here, drawn with the markup the kit's bar() uses for its brand
// menu. A plain click on the brand or a tool leaves the split page for that
// tool's front page, starting a stopped tool first. A host that gives no
// place leaves only the Terminal button, which entry.ts draws.

import type { Place, PlaceTool, TabList } from '../wire.d.ts';
import { brandTool, plainClick, startedAt } from './layout.ts';

const api = '/api/split/';

export interface BarView {
  // draw names the brand for list (the tool of the tab in front while pages
  // shows, else the host), marks it here in the menu, and marks a tool whose
  // tab was opened behind and hasn't shown, on its row and on the ▾.
  draw(list: TabList, pagesShow: boolean): void;
  // home is the place's home, or '' before the place is heard or with none.
  home(): string;
  // signInEnded shows, once, that the billet workspace's sign-in ended, in
  // the kit's red signed-out pill before the Terminal button: "Your billet
  // sign-in ended:" with Sign in, whose press runs press, or the
  // words alone while going. Later calls do
  // nothing.
  signInEnded(going: boolean, press: () => void): void;
}

// listenForAsksAt opens the kit's masked sheet for the signed-in person's
// asks for a secret on a hosted place (its home billet's start page, an
// absolute address): the split page listens itself, since the kit pages in
// its frames don't. The kit's asks.js is loaded from the page's server at
// run time (esbuild leaves /_kit/ out of the bundle); on this device's own
// split page (home "/", or none on a person's own machine) nothing loads and
// nothing is asked. The secret's source is the tool whose page this is: the
// place's tool on this host, cast's.
function listenForAsksAt(p: Place): void {
  if (!/^https?:\/\//.test(p.home)) return;
  const tool = p.tools?.find((t) => t.href !== '' && new URL(t.href, location.href).origin === location.origin)?.name ?? 'cast';
  import('/_kit/asks.js')
    .then((m) => m.listenForAsks({ home: p.home, workspace: p.workspace, tool }))
    .catch((err: unknown) => console.warn('splitpage: the kit’s ask listener didn’t load:', err));
}

// startBar draws the bar's place. leave takes the page to a tool's front
// page: the split page is left, its terminal's session keeps running.
// signedOut hears every answer the bar gets and says whether it was billet's
// sign-in answer (entry.ts then shows it with signInEnded).
export function startBar(session: string, leave: (href: string) => void, signedOut: (res: Response) => boolean): BarView {
  const brand = document.getElementById('bar-brand') as HTMLAnchorElement;
  const brandMenu = document.getElementById('bar-brand-menu')!;
  const note = document.getElementById('tool-note')!;
  const noteText = document.getElementById('tool-note-text')!;
  const rows = new Map<string, HTMLAnchorElement>();
  let more: HTMLButtonElement | null = null;
  let place: Place | null = null;
  let pending = ''; // the tool pressed, until its call answers
  let last: { list: TabList; pagesShow: boolean } = { list: { session, tabs: [], selected: '' }, pagesShow: false };
  let named = ''; // the tool the brand shows, so drawing it again changes nothing
  const noIcon = new Set<string>(); // the tools the kit has no icon of
  let noteFor = ''; // the selected tab when the note last showed: a new one clears it
  let signInPill: HTMLElement | null = null;

  const say = (text: string): void => {
    noteText.textContent = text;
    note.hidden = text === '';
    noteFor = last.list.selected;
  };
  // The note lies over the page under the bar until a click puts it away.
  note.addEventListener('click', () => {
    if (pending === '') say('');
  });

  // A page restored from the back/forward cache comes back as it was left,
  // a start in flight and its note included: it hears presses again.
  addEventListener('pageshow', (ev) => {
    if (!ev.persisted) return;
    pending = '';
    say('');
  });

  // now is tool as the place says it is now, a tool can stop after the page
  // loaded; or as it was, when the place can't be read.
  const now = async (tool: PlaceTool): Promise<PlaceTool> => {
    try {
      const res = await fetch(`${api}place?session=${encodeURIComponent(session)}`);
      if (res.ok) return ((await res.json()) as Place).tools?.find((t) => t.name === tool.name) ?? tool;
    } catch {
      // asked again by the start below, which says why it can't
    }
    return tool;
  };

  // go leaves for tool's front page, starting it first when it is down.
  const go = async (pressed: PlaceTool): Promise<void> => {
    // One press at a time: a press while a tool starts asks nothing more.
    if (pending !== '') return;
    pending = pressed.name;
    const tool = await now(pressed);
    pressed.up = tool.up;
    if (tool.up && tool.href !== '') {
      pending = '';
      leave(tool.href);
      return;
    }
    say(`Starting ${tool.name}…`);
    try {
      const res = await fetch(`${api}tool`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ session, name: tool.name }),
      });
      // billet's sign-in answer: the pill says so, nothing here does
      if (signedOut(res)) {
        pending = '';
        say('');
        return;
      }
      if (res.ok) {
        const list = (await res.json()) as TabList;
        pressed.up = true;
        // Once the page is asked to leave, it hears presses again: the
        // browser may not follow (a blocked navigation).
        pending = '';
        say('');
        leave(startedAt(list, tool.href));
        return;
      }
      // Only a 500 is the host's Start failing; any other refusal (no such
      // tool, no Start, a page it won't frame) is the tool not opening.
      const why = (await res.text()).trim();
      pending = '';
      say(res.status === 500 ? `Starting ${tool.name} failed: ${why}` : `Opening ${tool.name} failed: ${why}`);
    } catch {
      pending = '';
      say(`Opening ${tool.name} failed: no answer`);
    }
  };

  // A real link, so a middle-click or a modified click opens the tool in a
  // browser tab of its own; a plain click leaves for it.
  const onPress = (a: HTMLAnchorElement, tool: () => PlaceTool | undefined): void => {
    a.addEventListener('click', (ev) => {
      const t = tool();
      if (!t || !plainClick(ev)) return;
      ev.preventDefault();
      void go(t);
    });
  };
  onPress(brand, () => brandTool(place?.tools ?? [], last.list, last.pagesShow, location.origin));

  // showName puts the tool's icon and its name on the brand. The name goes
  // into the icon's address, so it is only ever one from the place's list. A tool
  // the kit has no icon of shows its name alone, and isn't asked for again.
  const showName = (tool: string): void => {
    if (tool === named) return;
    named = tool;
    if (noIcon.has(tool)) {
      brand.replaceChildren(tool);
      return;
    }
    const icon = document.createElement('img');
    icon.alt = '';
    icon.addEventListener('error', () => {
      noIcon.add(tool);
      icon.remove();
    });
    icon.src = `/_kit/icons/${encodeURIComponent(tool)}.svg`;
    brand.replaceChildren(icon, tool);
  };

  const view: BarView = {
    draw(list, pagesShow) {
      last = { list, pagesShow };
      if (pending === '' && !note.hidden && list.selected !== noteFor) say('');
      const tools = place?.tools ?? [];
      const b = brandTool(tools, list, pagesShow, location.origin);
      brand.hidden = !b;
      brandMenu.hidden = !b || !more;
      if (!b) return;
      showName(b.name);
      if (b.href !== '') brand.href = b.href;
      else brand.removeAttribute('href');
      more?.setAttribute('aria-label', `${b.name}: workspace and tools`);
      const tabs = list.tabs ?? [];
      let anyNew = false;
      for (const [name, a] of rows) {
        const here = name === b.name;
        a.querySelector('.kit-bar-here')?.remove();
        if (here) {
          const mark = document.createElement('span');
          mark.className = 'kit-bar-here';
          mark.textContent = 'here';
          a.append(mark);
          a.setAttribute('aria-current', 'page');
        } else a.removeAttribute('aria-current');
        const isNew = tabs.some((t) => t.tool === name && t.new === true && t.id !== list.selected);
        a.classList.toggle('new', isNew);
        anyNew ||= isNew;
      }
      more?.classList.toggle('new', anyNew);
    },
    home() {
      return place?.home ?? '';
    },
    signInEnded(going, press) {
      if (signInPill) return;
      const pill = document.createElement('span');
      pill.className = 'kit-live kit-signedout';
      pill.dataset.state = 'signin';
      pill.setAttribute('role', 'status');
      const words = document.createElement('span');
      words.className = 'kit-live-text';
      words.textContent = going ? 'Your billet sign-in ended' : 'Your billet sign-in ended:';
      pill.append(document.createElement('i'), words);
      if (!going) {
        const btn = document.createElement('button');
        btn.className = 'kit-signin';
        btn.type = 'button';
        btn.textContent = 'Sign in';
        btn.addEventListener('click', press);
        pill.append(btn);
      }
      document.getElementById('term-toggle')!.before(pill);
      signInPill = pill;
    },
  };

  // The ▾ and its menu, as the kit's rowMenu draws them: a top-layer pop
  // placed under the ▾, closed by a press outside, Esc or a press on a row.
  const drawMenu = (p: Place): void => {
    const btn = document.createElement('button');
    btn.className = 'kit-ctl kit-bar-brand-more';
    btn.type = 'button';
    btn.setAttribute('aria-haspopup', 'menu');
    btn.setAttribute('aria-expanded', 'false');
    btn.textContent = '▾';
    const pop = document.createElement('div');
    pop.className = 'kit-row-pop';
    pop.setAttribute('role', 'menu');
    pop.setAttribute('popover', 'manual');
    pop.hidden = true;
    const row = (label: string, href: string, action: string): HTMLAnchorElement => {
      const a = document.createElement('a');
      a.setAttribute('role', 'menuitem');
      a.dataset.action = action;
      if (href !== '') a.href = href;
      a.target = '_top';
      a.textContent = label;
      pop.append(a);
      return a;
    };
    if (p.workspace) {
      if (p.home && !p.machine) row(`${p.workspace} workspace`, p.home, 'kit-workspace');
      else {
        const head = document.createElement('div');
        head.className = 'kit-row-head';
        head.setAttribute('role', 'presentation');
        head.textContent = p.machine ? p.workspace : `${p.workspace} workspace`;
        pop.append(head);
      }
    }
    if (p.launcher?.href) row(p.machine ? '⌂ Home' : '⌂ Workspace tools', p.launcher.href, 'kit-launcher');
    for (const tool of p.tools ?? []) {
      const a = row(tool.name, tool.href, 'kit-tool');
      a.dataset.tool = tool.name;
      onPress(a, () => tool);
      rows.set(tool.name, a);
    }
    const wrap = document.createElement('div');
    wrap.className = 'kit-row-menu';
    wrap.append(btn, pop);

    const placePop = (): void => {
      // As the kit's placePop for a row menu: on the ▾'s right edge when it
      // fits from there, else its left edge; 4px below it.
      const r = btn.getBoundingClientRect();
      Object.assign(pop.style, { top: `${r.bottom + 4}px`, left: `${r.left}px`, right: 'auto', bottom: 'auto' });
      const w = pop.offsetWidth;
      if (w <= r.right) pop.style.left = `${r.right - w}px`;
      else pop.style.maxWidth = `${document.documentElement.clientWidth - r.left}px`;
    };
    const outside = (ev: Event): void => {
      if (!wrap.contains(ev.target as Node)) close();
    };
    const esc = (ev: KeyboardEvent): void => {
      if (ev.key === 'Escape') close();
    };
    function close(): void {
      if (pop.hidden) return;
      pop.hidden = true;
      if (pop.matches(':popover-open')) pop.hidePopover();
      btn.setAttribute('aria-expanded', 'false');
      document.removeEventListener('click', outside, true);
      document.removeEventListener('keydown', esc);
      removeEventListener('resize', placePop);
    }
    const show = (): void => {
      pop.hidden = false;
      pop.showPopover();
      placePop();
      btn.setAttribute('aria-expanded', 'true');
      document.addEventListener('click', outside, true);
      document.addEventListener('keydown', esc);
      addEventListener('resize', placePop);
    };
    btn.addEventListener('click', () => (pop.hidden ? show() : close()));
    pop.addEventListener('click', () => close(), true);
    brandMenu.replaceChildren(wrap);
    more = btn;
  };

  void (async () => {
    try {
      const res = await fetch(`${api}place?session=${encodeURIComponent(session)}`);
      if (signedOut(res) || !res.ok) return; // no place: only the Terminal button
      place = (await res.json()) as Place;
    } catch {
      return;
    }
    drawMenu(place);
    view.draw(last.list, last.pagesShow);
    listenForAsksAt(place);
  })();

  return view;
}
