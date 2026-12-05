// The page's layout and its rules, apart from the DOM so a test can run them.
// Wide, the page is split, or has one side closed (the terminal or the tabs);
// narrow, it shows one side at a time, the view, and never changes the wide
// layout, so widening brings the split back as it was left.

import type { PlaceTool, TabList } from '../wire.d.ts';

export type Layout = 'split' | 'term-closed' | 'tabs-closed';
export type View = 'terminal' | 'pages';

export interface State {
  layout: Layout; // the wide layout, kept for the browser tab (sessionStorage)
  narrow: boolean; // the window is the page kit's narrow width or less
  view: View; // the side a narrow page shows
  known: boolean; // the page has heard its tabs, so a narrow page knows its side
}

// The page kit's narrow width.
export const narrowQuery = '(max-width: 640px)';
// While dragging, the divider stops this far from each edge; let go nearer
// than this, it closes the side next to that edge.
export const edge = 120;
export const layoutKey = 'splitpage.layout';

// widthKey is where the divider's width is kept (localStorage): one per page
// address, so cast's sessions share one width and lwc keeps its own.
export function widthKey(host: string, path: string): string {
  return `splitpage.width ${host}${path}`;
}

export function storedLayout(v: string | null): Layout {
  return v === 'term-closed' || v === 'tabs-closed' ? v : 'split';
}

// storedWidth is a kept width in pixels, or null for none or nonsense.
export function storedWidth(v: string | null): number | null {
  if (v === null || !/^\d+$/.test(v)) return null;
  const n = Number(v);
  return n >= edge ? n : null;
}

// arrow is the layout after a click on the divider's ◀ (left) or ▶ (right):
// each closes the side it points at, and from a closed side opens the split.
// Only one side is ever closed.
export function arrow(layout: Layout, dir: 'left' | 'right'): Layout {
  if (dir === 'left') return layout === 'tabs-closed' ? 'split' : 'term-closed';
  return layout === 'term-closed' ? 'split' : 'tabs-closed';
}

// toggleTerminal is the layout after the Terminal button:
// a closed terminal opens the split, and a terminal that shows closes, the
// pages filling the window (from the split, as the divider's ◀ does).
export function toggleTerminal(layout: Layout): Layout {
  return layout === 'term-closed' ? 'split' : 'term-closed';
}

// terminalPress is the state after the Terminal button: wide, the layout
// toggles; narrow, the side shown does, the terminal or the pages.
export function terminalPress(s: State): State {
  if (s.narrow) return show(s, s.view === 'terminal' ? 'pages' : 'terminal');
  return { ...s, layout: toggleTerminal(s.layout) };
}

// leaveTo is where the terminal's × sends the browser tab, leaving the split
// page: the address of the tab showing on the right; with none, the place's
// home; with no home either, the page's own server's /.
export function leaveTo(list: TabList, home: string, origin: string): string {
  const tab = (list.tabs ?? []).find((t) => t.id === list.selected);
  if (tab) return tab.address;
  return home || `${origin}/`;
}

// brandTool is the tool the bar's brand names: the tool of the tab in front
// while the pages show; else the page's host, the place's tool on the page's
// own origin, else cast; undefined with no place.
export function brandTool(tools: PlaceTool[], list: TabList, pagesShow: boolean, origin: string): PlaceTool | undefined {
  if (pagesShow) {
    const front = (list.tabs ?? []).find((t) => t.id === list.selected)?.tool;
    const t = front ? tools.find((x) => x.name === front) : undefined;
    if (t) return t;
  }
  const own = tools.find((x) => {
    try {
      return x.href !== '' && new URL(x.href).origin === origin;
    } catch {
      return false;
    }
  });
  return own ?? tools.find((x) => x.name === 'cast');
}

// plainClick says a click on one of the bar's tools leaves for it: a plain
// left click. A middle or modified click is left to the link (a browser tab
// of its own).
export function plainClick(ev: { button: number; metaKey: boolean; ctrlKey: boolean; shiftKey: boolean; altKey: boolean }): boolean {
  return ev.button === 0 && !ev.metaKey && !ev.ctrlKey && !ev.shiftKey && !ev.altKey;
}

// startedAt is where the bar leaves for once POST /api/split/tool has started
// a tool: the address of the tab its answer shows, else the tool's href.
export function startedAt(list: TabList, href: string): string {
  return (list.tabs ?? []).find((t) => t.id === list.selected)?.address ?? href;
}

// released is the side a drag let go at x closes, or null: within edge of
// the left edge the terminal, within edge of the right the tabs. total is the
// page's width and divider the divider's.
export function released(x: number, total: number, divider: number): Layout | null {
  if (x < edge) return 'term-closed';
  if (total - divider - x < edge) return 'tabs-closed';
  return null;
}

// The view a new window opens on, narrow: Pages when there is a tab.
export function firstView(tabs: number): View {
  return tabs > 0 ? 'pages' : 'terminal';
}

// firstList is the state once the page hears its first list of tabs, of
// tabs many: a narrow page knows its side (firstView), and with none the
// terminal fills the window (tabs-closed), whatever layout the browser tab
// kept; with tabs the kept layout stands. The first tab to come later opens
// the split again (afterTabs).
export function firstList(s: State, tabs: number): State {
  return { ...s, view: firstView(tabs), known: true, layout: tabs === 0 ? 'tabs-closed' : s.layout };
}

// termShows says the terminal shows. A narrow page shows neither side until
// it has heard its tabs: it may open on Pages.
export function termShows(s: State): boolean {
  return s.narrow ? s.known && s.view === 'terminal' : s.layout !== 'term-closed';
}

// What a new tab list did to the tabs.
export interface Change {
  front: boolean; // a tab opened in front (or an open one opened again)
  first: boolean; // the first tab, in front or behind
  behind: boolean; // a tab opened behind, beside others
  last: boolean; // the last tab closed
}

// tabChange compares the list the page showed with the next one. prev is
// null for the first list the page hears, which changes nothing. again says
// the server sent the same list it sent last: an address already showing,
// opened in front again (the only call that changes nothing in the list).
export function tabChange(prev: TabList | null, next: TabList, again = false): Change {
  const change = { front: false, first: false, behind: false, last: false };
  if (prev === null) return change;
  if (again) return { ...change, front: next.selected !== '' };
  const was = new Set((prev.tabs ?? []).map((t) => t.id));
  const now = new Set((next.tabs ?? []).map((t) => t.id));
  const added = [...now].filter((id) => !was.has(id));
  const moved = next.selected !== '' && next.selected !== prev.selected;
  // A selection that moves while the tab that showed is still there was
  // opened; one that moves because that tab closed is its neighbour.
  change.front = moved && (added.includes(next.selected) || now.has(prev.selected));
  change.first = was.size === 0 && now.size > 0;
  change.behind = added.length > 0 && !change.front && !change.first;
  change.last = was.size > 0 && now.size === 0;
  return change;
}

// afterTabs is the state after a change to the tabs: wide, a tab in front or
// the first opens closed tabs and closing the last closes them; narrow, the
// same switch the side shown. A tab opened behind changes nothing: the tab
// marks itself, on the switch or the row of tabs.
export function afterTabs(s: State, c: Change): State {
  if (c.last) return s.narrow ? { ...s, view: 'terminal' } : { ...s, layout: 'tabs-closed' };
  if (c.front || c.first) {
    if (s.narrow) return show(s, 'pages');
    return s.layout === 'tabs-closed' ? { ...s, layout: 'split' } : s;
  }
  return s;
}

// afterTyped is the state once a tab types into the terminal: it shows.
export function afterTyped(s: State): State {
  if (s.narrow) return { ...s, view: 'terminal' };
  return s.layout === 'term-closed' ? { ...s, layout: 'split' } : s;
}

// show switches a narrow page to view.
export function show(s: State, view: View): State {
  return { ...s, view };
}
