// Types for /_kit/kit.js, the tools-common localweb/page kit.
//
// TypeScript consumers bundle with esbuild and leave the kit external:
//   esbuild --external:/_kit/*
//   tsconfig "paths": { "/_kit/kit.js": ["<tools-common dir>/localweb/page/assets/kit.d.ts"] }
// where <tools-common dir> is `go list -m -f '{{.Dir}}' github.com/subaud-tools/tools-common`.

// ---- theme.js

/** system follows prefers-color-scheme; light and dark are set in Layers under Pages. */
export type ThemeMode = 'system' | 'light' | 'dark';

/** The look of every page, from ~/.config/subaud/pages.json, which your kempt layer writes; boot.js applies it before first paint. */
export interface Theme {
  get(): ThemeMode;
  /** Force a look on this page alone, never stored (a tool's ?theme= screenshots). */
  set(mode: ThemeMode): void;
}

/** Read the page's look (boot.js set it as the root's data-theme; absent is the system). The setting is in Kempt, under Pages. Nothing is stored in the browser. */
export function initTheme(tool: string): Theme;

// ---- keys.js

/** Anything the family defaults can drive; list() returns one. */
export interface ListNav {
  move(d: number): void;
  open(): void;
  toggle(): void;
  toggleRange(): void;
  /** When present, createKeys binds / to it. */
  focusSearch?(): void;
}

export interface KeyBinding {
  /** "j", "1", "?", "↵", "↑", "↓", "Esc", modifiers "⌃⌥⇧⌘" as prefixes, sequences space-separated ("g a"). */
  keys: string;
  label: string;
  /** Return false to leave the event unhandled (not preventDefault-ed). */
  run(e: KeyboardEvent): void | boolean;
  /** Overlay group; defaults to "page". The family's own are "family". */
  group?: string;
  /** Fire even while a text field has focus (e.g. "⌘↵"). Single chords only. */
  inField?: boolean;
}

export interface Keys {
  /** Throws on a clash with a default or an earlier key. Returns an unregister function. */
  register(b: KeyBinding): () => void;
  /** Toggle, or force open/closed, the ? overlay. */
  showHelp(open?: boolean): void;
  bindings(): Array<{ keys: string; label: string; group: string }>;
  destroy(): void;
}

/** One thing the page's Esc closes (a menu, a composer, a panel). */
export interface EscCloser {
  /** Shown in the ? overlay as an Esc row, in the order tried. */
  label: string;
  /** Close it if it is open and return true; return false when there is nothing to close. */
  close(): boolean;
}

/**
 * Family defaults: j/↓ k/↑ move, o/↵ open, x select, ⇧x range (when list is given), / search (when the list has one,
 * or search is given; not both); ? keys; Esc closes or leaves a field.
 * esc: on Esc, in a text field too, each closer is tried in order and the first that returns true takes the key;
 * with none closing, Esc leaves the field as before. While a sheet or the ? overlay is open, Esc is the sheet's.
 * search: binds / alone, without the list keys.
 */
export function createKeys(opts?: {
  list?: ListNav;
  esc?: EscCloser[];
  search?: () => void;
  target?: EventTarget;
  now?: () => number;
}): Keys;

// ---- api.js

export class ApiError extends Error {
  status: number;
  /** status 401: this page's cookie no longer matches the server's token (signed out). The name is kept from when a 401 meant a restart. */
  readonly isStale: boolean;
  /** The answer carried billet's X-Billet-Signin (signin.js): the billet workspace's sign-in ended. Its message is then "Your billet sign-in ended", never the answer's body, and status is the answer's (403). */
  readonly isSignInEnded: boolean;
  constructor(status: number, message: string, o?: { signInEnded?: boolean });
}

export interface Api {
  get<T = unknown>(path: string, query?: Record<string, string>): Promise<T>;
  post<T = unknown>(path: string, body?: unknown): Promise<T>;
  put<T = unknown>(path: string, body?: unknown): Promise<T>;
  del<T = unknown>(path: string): Promise<T>;
  /** Calls onNewBuild, if it has not run yet: live()'s onNewBuild takes this. */
  newBuild(): void;
}

/** JSON over the tool's /api/. 204 or an empty body resolves null; non-2xx throws ApiError. onStale runs once, on the first 401. onNewBuild runs once, when a response's X-Tool-Build differs from the first this page saw, or on api.newBuild(). Every answer goes to signInSeen: one carrying X-Billet-Signin, whatever its status, throws an ApiError whose isSignInEnded is true. window is the window signin.js acts on (tests); pages leave it out. */
export function createApi(opts?: { base?: string; token?: string; fetch?: typeof fetch; onStale?(err: ApiError): void; onNewBuild?(): void; window?: SignInWindow }): Api;

// ---- signin.js

/** The header billet puts on its sign-in answer (CloudFront's 403 for a workspace address whose cookie ran out): billet's start page for the workspace, https://billet.subaud.io/?w=<workspace>. */
export const SIGNIN_HEADER: 'X-Billet-Signin';
/** "Your billet sign-in ended": an ApiError's message, and the bar's words, once an answer carried the header. */
export const SIGNIN_TEXT: 'Your billet sign-in ended';

/** A window's billet sign-in once it ended: to is the header's address; going, the top window with no typed text went to sign in by itself; framed, a page in a frame told its parent instead. */
export interface SignInState {
  to: string;
  going: boolean;
  framed: boolean;
}

/** The parts of a window signin.js uses (a fake one in tests). */
export type SignInWindow = Pick<Window, 'top' | 'self' | 'parent' | 'document'> & { location: Pick<Location, 'href' | 'assign'> };

/** The message a page in a frame posts to its parent (cast's split page) when its billet sign-in ends: to is the header's address. */
export interface SignInMessage {
  type: 'kit.signin';
  to: string;
}

/** The answer's X-Billet-Signin when it is an http(s) address, else null. */
export function signInHeader(res: Response | null | undefined): string | null;
/** header (billet's start page, with or without ?w=) with then=open and to added. */
export function signInAddress(header: string, to: string): string;
/** Whether a box on the page holds text that differs from what it was drawn with: a textarea or text-like input whose value differs from its defaultValue (read-only and disabled ones aside), or a contenteditable whose text changed since it first took the focus (one never focused counts as drawn). */
export function typedText(doc?: Pick<Document, 'querySelectorAll'>): boolean;
/** Whether a page whose sign-in ended goes to sign in by itself: never from a frame, and never while a box holds typed text. boxes are the page's: value, what each was drawn with (undefined for a contenteditable that never took the focus), an input's type, and off when it can't be typed in. */
export function goesByItself(o: { framed: boolean; boxes: { value: string; drawn?: string; type?: string; off?: boolean }[] }): boolean;
/** The window's state once an answer carried the header, else null. */
export function signInEnded(win?: SignInWindow): SignInState | null;
/** Calls fn when the window's sign-in ends, at once when it already has; returns a function that stops it. */
export function onSignInEnded(fn: (st: SignInState) => void, win?: SignInWindow): () => void;
/** Takes the window to billet's start page (the header's address, then=open, to= its address); nothing before the sign-in ended. */
export function goToSignIn(win?: SignInWindow): void;
/** Ends the window's sign-in with header's address, the first time only: every live() of the window stops with status signin; in a frame it posts a SignInMessage to its parent and draws nothing; in the top window with no typedText it goes to sign in (going), else the bar offers Sign in. Returns the state. */
export function endSignIn(header: string, win?: SignInWindow): SignInState;
/** Ends the window's sign-in when res carries X-Billet-Signin, and says whether it did. createApi and live() call it on every answer. */
export function signInSeen(res: Response | null | undefined, win?: SignInWindow): boolean;

// ---- live.js

/** stale: a poll got 401 (this page's cookie no longer matches the token: signed out); the client has stopped for good. signin: an answer carried billet's X-Billet-Signin (signin.js), a poll's or any of the page's requests'; the client has stopped for good, and one started after starts stopped. */
export type LiveStatus = 'live' | 'polling' | 'down' | 'stale' | 'signin';

export interface LiveEvent<T = unknown> {
  type: string;
  data: T;
  cursor: string;
}

export interface LiveOptions {
  /** SSE endpoint: GET ?tab=&page=&since=; flush headers on connect; every message is the default event, id = cursor, data = JSON {type, data}. */
  events: string;
  /** Poll endpoint: GET ?tab=&page=&since=<cursor> → {cursor, events: [{type, data}]}. A hidden tab checks in through it once a minute. */
  poll: string;
  /** Every event except show events, which go to onShow, and spotlight events, which every kit page draws itself (spotlight.js). */
  onEvent(e: LiveEvent): void;
  onStatus?(s: LiveStatus): void;
  /** A stale event arrived (a new install; this serve runs the old code). Pass createApi's newBuild, so it and a changed X-Tool-Build make one notice. */
  onNewBuild?(): void;
  /** What this tab shows, in the tool's words, sent as page on every request; default "" (the front page). */
  page?: string;
  /** A {type: "show", data: {tab, page}} event naming this tab arrived: show page (e.g. navigate to it). */
  onShow?(page: string): void;
  cursor?: string;
  /** Poll interval in ms while the stream is down; default 2000. */
  interval?: number;
  /** Check-in interval in ms while the tab is hidden; default 60000. */
  hiddenInterval?: number;
  /** Makes the tab id; default crypto.randomUUID. */
  randomUUID?: () => string;
  EventSource?: typeof EventSource;
  fetch?: typeof fetch;
  setTimeout?: (fn: () => void, ms: number) => unknown;
  clearTimeout?: (id: unknown) => void;
  /** Takes visibilitychange; default globalThis.document. */
  document?: Pick<Document, 'visibilityState' | 'addEventListener' | 'removeEventListener'>;
  /** Hears {type: "kit.shown", shown} from its parent (cast's split page); default globalThis.window. */
  window?: Pick<Window, 'parent' | 'addEventListener' | 'removeEventListener'>;
  /** false: don't draw the step the serve holds (GET /api/kit/spotlight) when the stream first opens. Default true. */
  spotlight?: boolean;
}

/** tab(): this page load's id, sent as tab on every request (send it when asking the server to move this tab). */
export function live(opts: LiveOptions): { stop(): void; cursor(): string; tab(): string };

// ---- selection.js

/** A set of row ids that several views bind to (a flat list and a board of the same items). */
export interface Selection {
  ids(): string[];
  has(id: string): boolean;
  toggle(id: string): void;
  /** Set every id between anchorId and id (in orderedIds) to the anchor's state. If either anchorId or id is not in orderedIds, this toggles id. */
  range(anchorId: string, id: string, orderedIds: string[]): void;
  all(ids: string[]): void;
  deselect(ids: string[]): void;
  clear(): void;
  /** The id last toggled or ranged to; null after clear(). */
  anchor(): string | null;
  /** Called with the ids after every change; returns an unsubscribe function. */
  onChange(cb: (ids: string[]) => void): () => void;
}

export function createSelection(): Selection;

// ---- sheet.js

export interface SheetHandle {
  el: HTMLElement;
  /** Idempotent; always closes (canDismiss is not asked); returns focus to where it was and calls onClose. */
  close(): void;
  /** Shows msg in the error spot at the end of the button row (a sheet with actions); empty or missing clears it. */
  error(msg?: string): void;
  /** Changes its i-th action's button in place: its words, off or on, hidden or shown. */
  setAction(i: number, next: { label?: string; disabled?: boolean; hidden?: boolean }): void;
}

/** A small modal sheet over a backdrop: Esc or a backdrop click closes it, focus stays inside, page keys wait. */
/** returnFocus: where focus goes on close if the opener has left the page (default: the main region, else body). */
/** canDismiss: asked before Esc or a backdrop click closes it; false keeps it open (a draft to keep). */
/** With actions, the button row ends with an empty `.kit-sheet-error` (role alert) that error() fills. */
/** wide: `.kit-sheet-wide`, min(720px, 92vw), for a sheet holding a list; an element in its body marked `.kit-sheet-scroll` is then the only part that scrolls, so the head, the rest of the body and the buttons stay in view. Without it the sheet is 480px. */
/** start: given the sheet, where its focus starts and comes back to when it leaves (default: its first control). */
export function sheet(o?: { title?: string; body?: Node | string; actions?: Button[]; onClose?(): void; returnFocus?: HTMLElement; canDismiss?(): boolean; wide?: boolean; start?(el: HTMLElement): HTMLElement | null | undefined }): SheetHandle;

export interface ConfirmHandle {
  el: HTMLElement;
  /** Idempotent; closes it with run not called (or its result ignored), also while run runs. */
  close(): void;
  /** Turns the action button off or on; it stays off while run runs. */
  setDisabled(disabled: boolean): void;
}

/** Where a question's focus starts: one that takes something away (danger) on Cancel, or in the field its body has, and it comes back there when it leaves the sheet, so an Enter pressed again by habit takes nothing away; any other on its action. */
export function startsOn(tone: 'danger' | 'fill', hasField: boolean): 'action' | 'cancel' | 'field';
/** open: nothing on its way; held: run is on its way; late: still, after 10 seconds; stoppable: on its way, and the question never holds for it. */
export type AnswerState = 'open' | 'held' | 'late' | 'stoppable';
/** A question's action, one press at a time (confirm's): show hears each new state, done that run worked, failed (after open) why it didn't. */
export function oneAnswer(o: { run(): unknown; stoppable?: boolean; show(state: AnswerState): void; done(): void; failed(why: string): void }): { state(): AnswerState; press(): Promise<void> };
/** A sheet that asks one question, before removing, deleting, replacing or stopping something: title (the question, with what would be lost in it), body (a list or a field for a name to type, never a sentence), the action (danger or fill) and Cancel; focus starts where startsOn says; Esc, backdrop or Cancel close it with nothing done; the action awaits run() and is off meanwhile, and the question holds (Cancel off, Esc and backdrop do nothing): resolved closes, rejected shows the reason in `.kit-sheet-error` and turns the buttons on again. With no answer after 10 seconds it says No answer yet and can be closed, its Cancel reading Close; an answer after that is dropped. stoppable: for a run that stops once its sheet is gone; Cancel, Esc and backdrop work while it runs. */
export function confirm(o: { title: string; body?: Node | string; action: { label: string; tone: 'danger' | 'fill' }; run(): Promise<unknown>; disabled?: boolean; stoppable?: boolean }): ConfirmHandle;

/** Whether any sheet is open (the keyboard layer suspends page keys while one is). */
export function sheetOpen(): boolean;

// ---- asks.js

/** A running ask listener (listenForAsks). */
export interface AsksHandle {
  /** Asks the feed now (it also asks every two seconds while the page is visible); settles once the sheets follow it. */
  poll(): Promise<void>;
  /** Stops polling and closes an open sheet without answering it. */
  stop(): void;
}

/** One open ask for a secret, as billet-agent's feed (GET /_billet/asks on the page's own host) lists them for the signed-in person, oldest first. */
export interface SecretAsk {
  id: string;
  /** The secret's name: read-only on the sheet, and the name billet saves it under. */
  name: string;
  /** The work that asked (a session's title), in brackets after the workspace. */
  work: string;
  /** Why the agent asked, appended to the sheet's line ("… asked for this to run the live W&B test."). */
  why?: string;
  /** The workspace that asked; the place's workspace when left out. */
  workspace?: string;
}

/**
 * On a hosted workspace, listens for the signed-in person's asks for a secret and opens the masked sheet for each: a kit sheet titled "Your agent wants a secret", the line "Your agent in <workspace> (<work>) asked for this" and the ask's why, Name (read-only), Value (a password field, autocomplete off), Save, Cancel and the error line. One sheet at a time, the oldest ask first; Esc and the backdrop never close it.
 * It polls GET /_billet/asks on the page's own host every two seconds while the page is visible, and once more when it comes back. Save with an empty value sends nothing and puts the focus on it; else it PUTs {value, source: tool} to billet's /api/me/secrets/<name> at home's origin through vaultSave, the one request that carries the value; on a 2xx it POSTs {answer: "saved"} to /_billet/asks/<id>/answer, empties the field and closes. While it saves, the value and both buttons are off. A refusal turns them on again, the value kept, and reads "Not saved: " and billet's JSON {error} (a 401: "you're signed out. Sign in again."). Cancel POSTs {answer: "cancelled"} and closes. A sheet whose ask leaves the feed closes at the next poll, answering nothing.
 * Returns null, making no request, when home is not an absolute http(s) address (a device's own pages). Only the top window listens: the bar starts it from the guide's place (BarHandle.asks) only there, never in a frame, and cast's split page, the top window around those frames, starts it from its own place. One listener runs per window: a new one stops the last. fetch, setTimeout and clearTimeout are for tests.
 */
export function listenForAsks(o: {
  home: string; workspace: string; tool: string;
  fetch?: typeof fetch; setTimeout?: (f: () => void, ms: number) => unknown; clearTimeout?: (id: unknown) => void;
}): AsksHandle | null;

// ---- vault.js

/** What billet answered a save or a removal: ok on a 2xx, else billet's refusal in words. Never holds the value. */
export type VaultResult = { ok: true } | { ok: false; error: string };

/**
 * Saves the signed-in person's key in billet's vault from the browser: PUTs {value, source: tool} to /api/me/secrets/<name> (name escaped) at home's origin, with credentials 'include', Content-Type application/json, X-Billet: 1 and x-amz-content-sha256, the body's SHA-256 in hex. The value travels only in that body: never in a URL, a header, an error or the result.
 * Settles { ok: true } on a 2xx; else { ok: false, error } with billet's JSON {error} (else "HTTP <status>"). A 401 renews the sign-in once (POST /api/session/refresh, no body) and sends it again; still signed out, error reads "you're signed out. Sign in again.". A request that fails, or a home that is no address, reads "no answer from billet.". It never rejects. fetch is for tests.
 */
export function vaultSave(o: { home: string; name: string; value: string; tool: string; fetch?: typeof fetch }): Promise<VaultResult>;

/** Removes the signed-in person's key from billet's vault: DELETE /api/me/secrets/<name> at home's origin, with credentials 'include', X-Billet: 1 and the empty body's hash; settles as vaultSave does. fetch is for tests. */
export function vaultRemove(o: { home: string; name: string; fetch?: typeof fetch }): Promise<VaultResult>;

// ---- dom.js

type Child = Node | string | number | null | undefined | false;

/** Create an element: class, on<event>, dataset, boolean attributes; string children are text. */
export function h(tag: string, attrs?: Record<string, unknown> | null, ...children: Array<Child | Child[]>): HTMLElement;

export interface Section {
  id: string;
  label: string;
  /** Any string: "46", "37/150". */
  count?: string | number;
}

export interface Primary {
  label: string;
  /** Its words on a phone (640px or less), where the label is too long for the bar; the label stays its name for a screen reader. */
  short?: string;
  run(): void;
  /** Other ways to do it, in a ▾ joined to the button (span.kit-primary-ways, right after button.kit-primary in the bar, holding button.kit-primary-more and its row menu): never the button's own. None, or empty, and there is no ▾. */
  more?: ComboWay[];
  /** Shown but not pressable, with aria-busy, while what it started runs; its ▾ too, whose open menu closes. The focus it held comes back once it is pressable again. The button with its ▾ stays at least as wide as it was before (less where the bar has no room), until busy ends. */
  busy?: boolean;
  /** No fill, at the same size (button.kit-primary.plain, its ▾ too), while the page's next thing to do is a filled button in the middle. Filled when left out. Turning it keeps the focus and an open menu. */
  plain?: boolean;
}

export type StatusTone = 'muted' | 'signal' | 'danger';

export interface BarHandle {
  el: HTMLElement;
  /** Settles once the bar has asked the guide whether the page's tool is beta (and, if so, put " · beta" after the brand). */
  beta: Promise<void>;
  /** Settles once the bar has added the hosted machine's place from the same guide answer to the brand's ▾ (after the lists and a line: a heading "<workspace> workspace", then "⌂ Workspace tools" linking to place.launcher.href when the place has a launcher (on a person's own machine, place.machine, a heading of its name alone, then "⌂ Home"), then the place's tools in order, the workspace's PAGE_PUBLIC_TOOLS list, else diazo | cast | galley; each opens in the top window, and the page's own, the launcher on its own page, carries aria-current="page" and a "here" chip, span.kit-bar-here), or knows there is none, as on a device or inside a frame (cast's split page, whose own bar carries them). The bar never draws the workspace, a ⌂ or a switch itself. */
  place: Promise<void>;
  /** Settles with the ask listener the bar started from the guide's place (listenForAsks, with the place's home and workspace and the guide's tool), or null with no place, on a person's own machine (its place has no home) or inside a frame. */
  asks: Promise<AsksHandle | null>;
  /** The Guide button every page's bar has, in the ⋯'s tray under the live pill: it opens openGuide() and closes the tray. */
  guideControl: HTMLElement;
  /** The bar's ⋯, at every width, before the primary. Its tray (.kit-bar-tray, a top-layer pop) holds the live pill, a line (hr.kit-bar-tray-line) and Guide, and first the status while the bar is folded (header.kit-bar[data-fold]: whenever its parts don't fit its line unfolded, measured at their whole widths, at any width, a phone's included). They are the same elements, moved there while the tray is open and back whenever it closes, so each keeps working; on the bar's line they are hidden. Signed out, the live pill stands on the bar's line instead, before the ⋯, with its Sign in button (on a phone the button alone, the primary and the also-open leaving it the room), until setLive hears another state. The ⋯ carries a dot (i.kit-bar-more-dot, data-state live, polling, down, stale or newer) on its corner in the live pill's tone, not drawn while live or signed out, red while down, hidden until setLive. The brand and its ▾, the section buttons, the also-open button and the primary stay on the line at every width. The section buttons sit in span.kit-bar-sections (display: contents wider than a phone); where they don't fit even with the status in the ⋯ (header.kit-bar[data-pick], measured as data-fold is) they are one button naming the section you are on, whose menu lists them all (span.kit-bar-section-pick). */
  moreControl: HTMLElement;
  setSection(id: string): void;
  /** Show or hide every section button, for one bar kept across pages. */
  setSectionsShown(shown: boolean): void;
  /** Redraw the section buttons in place, beside the brand, with the same look and onSection, for one bar kept across pages (Plans · Later on one page, Plan · Record on another). active is the one on (none without it); the buttons keep setSectionsShown's state, and setSection and setCount act on the new ones. */
  setSections(sections: Section[], active?: string): void;
  setCount(id: string, count?: string | number | null): void;
  /** tone: muted (default), signal, or danger (e.g. "offline · 3 queued"). */
  setStatus(text: string, opts?: { tone?: StatusTone }): void;
  /** The pill, in the ⋯'s tray (on the bar while signed out), and the ⋯'s dot; text overrides the pill's label. stale with no text (what onStale and live()'s stale call for on a 401) shows "Signed out:" with a Sign in again button, which posts /signin {page} so the server opens a signed-in tab of this page. stale with text is the tool's own words for a server that is gone. newer (what onNewBuild calls for: another build than this page's is served) reads "New version" with a Reload button that reloads the page, whatever text says; it stays through every later state until the page reloads, except signed out, after which it is there again. Calling it from onNewBuild is all a tool does. signin (and any state once the page's billet sign-in ended, signin.js, which calls it itself on a page not in a frame) shows the same red signed-out pill reading "Your billet sign-in ended:" with a Sign in button that goes to billet's start page (goToSignIn, no POST /signin), or those words alone, with no button, while the page goes by itself. */
  setLive(s: LiveStatus | 'newer', text?: string): void;
  /** The bar's one button, filled unless plain; null hides it. Given the same words, ways and busy again it keeps its elements, the focus and an open menu, and a press runs the newest run, one begun before the call too: call it on every redraw. */
  setPrimary(p: Primary | null): void;
  /** The "also open" button, on the bar before the ⋯ at every width, and its list in this order. It reads "2 need you" (counting items with tone you but the page you are on; "1 needs you"), else "3 open"; on a phone only its dot and that number (its data-n). An empty array hides it. */
  setElsewhere(items: ElsewhereItem[]): void;
}

/** The signed-in person on the bar (span.kit-bar-account): with items a menu, else plain words. short is its words on a phone. */
export interface BarAccount { label: string; short?: string; items?: RowMenuItem[] }

/** An item in the bar's "also open" list: other work a click away. The bar shows one fixed-width button that counts the items that need you (else those open) and opens the list. */
export interface ElsewhereItem {
  label: string;
  /** Muted line under the label in the list, e.g. "needs you · Decisions". */
  detail?: string;
  /** Who it waits on: you (signal dot and edge), working (the agent's dot), idle (muted, the default). */
  tone?: 'you' | 'working' | 'idle';
  /** The page you are on: listed in its place, not counted as needing you, marked "you are here"; its row only closes the list. */
  current?: boolean;
  onClick(): void;
}

/** One of a tool's lists in the brand's ▾: a menuitem link, its detail the muted line under it. */
export interface BarList {
  label: string;
  href: string;
  detail?: string;
}

export function bar(o: {
  /** With href, the brand links there (the tool's home page, one click); without it, plain text. It always shows. Before the name stands the page's own tab icon (link rel="icon", read when the bar is made), 18px square; with no such link, or when it doesn't load, the name stands alone. mark draws another in its place: leave it out. */
  brand: { name: string; mark?: Node; href?: string };
  /** The tool's own lists (diazo: Plans, the front page, and Later), first in the brand's ▾: span.kit-bar-brand-menu right after the brand, joined to it, holding a rowMenu whose button is button.kit-ctl.kit-bar-brand-more reading ▾. On a hosted machine the workspace's ⌂ and tools follow (see place). With no lists and no place there is no ▾ and the brand is plain. */
  lists?: BarList[];
  sections?: Section[];
  active?: string;
  onSection?(id: string): void;
  status?: string;
  primary?: Primary | null;
  account?: BarAccount | null;
  /** The page's own tool, for the beta mark, where the guide opens at another one. */
  tool?: string;
  /** No longer shown: a 401 shows the kit's "signed out" pill, and a newer build shows setLive('newer'). Kept so tools that set it still type-check. */
  staleText?: string;
  /** Swaps what Sign in again uses after its press (tests): the requests, the one-second checks, and closing or reloading the tab. */
  signIn?: { fetch?: typeof fetch; setTimeout?: (fn: () => void, ms: number) => unknown; close?(): void; reload?(): void; window?: SignInWindow };
  /** Where the bar loads the guide for the beta mark and the place (tests); /api/kit/guide by default. */
  guideUrl?: string;
  /** Swaps the ask listener's requests and timers (tests): listenForAsks' fetch, setTimeout and clearTimeout. */
  asks?: { fetch?: typeof fetch; setTimeout?: (f: () => void, ms: number) => unknown; clearTimeout?: (id: unknown) => void };
}): BarHandle & {
  /** Whoever is signed in, right before the primary; null hides it. Apart from BarHandle, which a tool may build itself (one bar passed between pages). */
  setAccount(a: BarAccount | null): void;
};

export interface BandHandle {
  /** header.kit-band: on the app grid it spans every column in row 2, between the bar and the columns, wherever it is appended. */
  el: HTMLElement;
  /** input.kit-input.kit-band-search, the band's search field, or null with none. */
  readonly search: HTMLInputElement | null;
  /** The title's words, in place: the h1 stays the same element. */
  setTitle(title: string | Node): void;
  /** Replaces the nodes on the title's line beside the title; the title, the fold, the end and the second line stay. */
  setBeside(nodes?: Array<Node | string> | null): void;
  /** Replaces the fold (see BandFold); the ⋯ follows. */
  setFold(fold?: BandFold[] | null): void;
  /** Replaces a list's picked actions: fold entries drawn after the page's own (setFold), each setter leaving the other's alone. sortedList's pick actions set them; a page does not. */
  setPicked(fold?: BandFold[] | null): void;
  /** Replaces the nodes at the title line's right end (the page's actions), before the search and the ⋯. */
  setEnd(nodes?: Array<Node | string> | null): void;
  /** Draws the search field at the title line's end, or takes it away with null. */
  setSearch(search?: BandSearch | null): void;
  /** Replaces the tool's own ⋯ items. */
  setMenu(items?: RowMenuItem[] | null): void;
  /** Replaces the start of the second line (the track, the status pills, a back link); the end stays. Empty with no end takes the line away. */
  setUnder(nodes?: Array<Node | string> | null): void;
  /** Replaces the nodes at the second line's right end (the needs-you pill), before the sort. */
  setUnderEnd(nodes?: Array<Node | string> | null): void;
  /** Puts node (a list's sort; sortedList's band does this) last on the second line, or takes it away with null. */
  setSort(node?: Node | null): void;
}

/** The band's search: a field at the title line's end. onInput hears its value on every input. label names it to a screen reader (default placeholder). */
export interface BandSearch {
  placeholder?: string;
  value?: string;
  label?: string;
  onInput?(value: string): void;
}

/** A node beside the title (in span.kit-band-fold, which lays its nodes out on the title line itself) that moves into the band's ⋯ on a phone (640 wide or less) and on any width where the title would go under its floor (320px, or its own width when shorter) with the fold on the line: the band is then header.kit-band.kit-band-folded, node hides and item, when given, shows in the ⋯, before the tool's menu items; the band measures its line and unfolds as soon as the fold fits again. With at: 'end' the node sits in the title line's end place instead (span.kit-band-fold-end, before end), as galley's History and HTML preview do, and folds the same way: the way to give an end action that leaves a phone's line. With shrink: true (beside the title, not at the end) node gives way with an ellipsis, down to nothing, after what is beside the title and the search and before the title (it gets class kit-band-shrink); without it a fold node never shrinks. */
export interface BandFold {
  node: Node;
  item?: RowMenuItem;
  at?: 'end';
  shrink?: boolean;
}

/**
 * The strip under the bar with the page's title, measured from diazo's: 104px
 * high at every width, a phone included, with or without its second line, and a
 * line higher only when badges under a title on a phone need one, so a tool
 * sets no height of its own. The title stands at one height either way (on a phone with words under the title and a second line, as high as they leave room for). An 18px bold title, then on its line beside
 * (a state pill, a size, an email), fold, and at the line's right end
 * (div.kit-band-end) the fold entries with at: 'end', end (the page's actions),
 * search (input.kit-band-search, 240px when there is room, never under 96px,
 * still a field on a phone) and the one ⋯ (rowMenu, with the kit's bordered
 * control look). The second line
 * (div.kit-band-under): under (a stage track, status pills, a back link), and
 * at its right end (div.kit-band-under-end) underEnd (the needs-you pill) then
 * sort (a list's sort: pass the band to sortedList). The second line is one
 * line at every width: a track or pills too long scroll sideways. The ⋯ holds
 * the fold's items (on a phone, or while the band is folded) and menu (the tool's, at every width);
 * it is drawn only when it would hold two or more entries, so a page never has two. Where it would
 * hold one (a single menu item, or on a phone or folded a single fold item), that entry is drawn
 * as its own button.kit-btn at the line's end instead (rowMenu's one-item rule), with its label,
 * danger and disabled: one menu item beside fold items is a button on a wide page and joins them
 * in the ⋯ on a phone. A lone fold item is its button on a phone only while it fits: once the band
 * folds for room (kit-band-folded) it goes into a ⋯, so the title stays whole. A lone menu item with
 * no fold items stays a button at every width, unless keepMenu: true: then the menu keeps its ⋯ for a
 * single item at every width, beside fold items too. Use it for an occasional page action that should
 * stay out of sight, where a button would draw the eye (diazo's front page: Pick plans… sits in the ⋯
 * beside Search plans). Two forms of the ⋯ for different widths share one
 * div.kit-band-mores, so the one showing always ends the title line.
 * No place given, no empty container. The title stays whole while the rest of
 * its line gives way: the last thing beside it shrinks first, with an ellipsis
 * (a long email on a phone), then the search down to 96px, then the fold
 * entries with shrink; end nodes and the rest of the fold stay whole. The
 * title then shrinks, with an ellipsis, never under its floor (320px, or its
 * own width when shorter) while the fold is on the line: short of that room
 * the fold goes into the ⋯ (BandFold). A title too long for the line alone
 * shrinks last.
 * Search and sort go only through the band: nothing sits between the band and
 * the columns.
 */
export function band(o: {
  title: string | Node;
  beside?: Array<Node | string>;
  under?: Array<Node | string>;
  end?: Array<Node | string>;
  search?: BandSearch | null;
  underEnd?: Array<Node | string>;
  sort?: Node | null;
  fold?: BandFold[];
  menu?: RowMenuItem[];
  /** Keep the ⋯ for a single menu item instead of drawing it as a button: for an occasional page action that should stay out of sight. */
  keepMenu?: boolean;
}): BandHandle;

export interface Chip {
  id: string;
  label: string;
  count?: string | number;
  on?: boolean;
}

export interface Row {
  /** The row's identity across setItems; without it, key + title is. */
  id?: string;
  /** The mono kicker line. */
  key?: string;
  title: string;
  meta?: string;
  sub?: string;
  selectable?: boolean;
}

export interface ListHandle<T> extends ListNav {
  el: HTMLElement;
  /** The store this list binds to: the one passed in, or its own. */
  selection: Selection;
  /** Keeps the open row, cursor and selection by row id (else key + title); calls onSelect if the selection changed. Tested to 500 rows; paginate beyond that. */
  setItems(items: T[]): void;
  setChips(group: 'view' | 'filter', chips: Chip[]): void;
  move(d: number): void;
  open(i?: number): void;
  toggle(i?: number): void;
  toggleRange(i?: number): void;
  /** The selected items among those rendered now. */
  selected(): T[];
  /** Every selected row id, rendered or not (other pages, select-all-in-view). Rows need an id. */
  selectedIds(): string[];
  selectAll(ids: string[]): void;
  deselect(ids: string[]): void;
  clearSelection(): void;
  /** The cursor row's index, -1 when empty. */
  current(): number;
  /** Set the search text (e.g. restored from the URL) without calling onInput. */
  setSearch(text: string): void;
  /** Present only when the list has a search field; the keyboard layer binds / to it. */
  focusSearch?(): void;
  /** Stop listening to a shared selection (call when the list is discarded). */
  destroy(): void;
}

export function list<T>(o: {
  label: string;
  views?: Chip[];
  filters?: Chip[];
  onChip?(group: 'view' | 'filter', id: string): void;
  row(item: T): Row;
  onOpen?(item: T, i: number): void;
  onSelect?(selected: T[]): void;
  /** A search field in the header. onInput runs on every input (no debounce). Esc clears it, then leaves it; / focuses it. */
  search?: { placeholder?: string; value?: string; onInput(text: string): void };
  /** Bind to a shared selection store; rows need an id. Default: the list's own. */
  selection?: Selection;
  /** Open the row the cursor moves to (the reading column follows j/k). */
  openOnMove?: boolean;
  foot?: Node;
}): ListHandle<T>;

export function facts(pairs: Array<[string, string | Node]>): HTMLElement;

export interface Button {
  label: string;
  run?(): void;
  /** The one primary in a card. */
  fill?: boolean;
  /** A destructive verb: red text. */
  danger?: boolean;
  disabled?: boolean;
  /** Its aria-label and its words on hover, when the label alone doesn't say what it acts on ("Remove alice@example.com"). */
  title?: string;
  /** Set as data-* attributes on it ({ action: 'add', walk: 'reply' }), so a page can find it. */
  data?: Record<string, string>;
  /** It submits the form it is in. */
  submit?: boolean;
}

/** One kit button (button.kit-btn). */
export function button(b: Button): HTMLButtonElement;

export function buttons(bs: Button[]): HTMLElement;
/** Keeps the second press of a double press off btn, when btn came to stand where the first one landed: it runs nothing but ignored. On a touch screen a tap within half a second of since (performance.now() when btn came to stand there) is ignored too, as each of two quick taps can count as one. A key always presses. confirm's danger action and draftList's Discard have it. */
export function notTwice(btn: HTMLElement, o: { since(): number; ignored?(): void }): void;

/** A colour-edged card, `--kit-pad-y` by `--kit-pad-x` padding (14px by 16px). With stack, its body (div.kit-card-body.kit-stack) puts `--kit-gap` (12px) between its parts, gives its parts no margins and its card lines no padding of their own (a line's rule sits in the middle of the gap), and leaves no gap for a hidden part. end is a small control at the right of the head (a compact joinedSwitch). sticky 'top' keeps the card in view while a long page scrolls under it, at most 45% of the window high; stickyActions keeps its buttons in view at the foot of a card longer than the window. */
export function card(o: { end?: Node; sticky?: 'top'; stickyActions?: boolean; edge?: 'signal' | 'agent' | 'wait'; head?: string; body?: Node | string | Array<Node | string>; actions?: Button[]; stack?: boolean }): HTMLElement;

/** An action drawn as a link (button.kit-label-link.kit-card-line-act), as cardLine and a thread's name draw theirs. */
export function linkButton(a: CardLineAction): HTMLButtonElement;

export interface CardLineAction {
  label: string;
  run?(): void;
  /** A destructive verb: in the danger colour. */
  danger?: boolean;
  disabled?: boolean;
  /** Its aria-label, when the label alone doesn't say what it acts on ("Remove alice@example.com"). */
  title?: string;
  /** Set as data-* attributes on its button (`{ action: 'clear-setting' }` is `data-action="clear-setting"`), so a page can find it. */
  data?: Record<string, string>;
}

/** One line in a card: its words on the left, its small mono meta and link-buttons on the right with a dot between each, a rule between lines. No meta and no actions, no right side. keep holds that side at the right however long the words are, which wrap beside it (on a phone it goes under them). under is nodes on lines of their own beneath, one step in. */
export function cardLine(o: { keep?: boolean; under?: Node | Array<Node | null>; main: Node | string | Array<Node | string>; meta?: Node | string; actions?: CardLineAction[] }): HTMLElement;

/**
 * One setting in a card: a card line (`div.kit-card-line.kit-setting-line`, the same rule, paddings and type as cardLine) whose height never depends on whether it has a meta or actions.
 *
 * Its children, in order: `span.kit-setting-line-name` (holding `span.kit-setting-line-label`, the name, then `small.kit-setting-line-hint` when there is a hint), `span.kit-setting-line-control` (only with a control; the line then carries `with-control`), and `span.kit-card-line-side.kit-setting-line-side` (only with a meta or an action: `small.kit-card-line-meta`, then `span.kit-setting-line-acts` holding the `button.kit-card-line-act`s with a dot between each).
 *
 * Wide, with a control: one row. The name is in a fixed first column (`--kit-setting-name`, 200px) so the controls of consecutive lines share a left edge; the control is next, at most `--kit-setting-control` (320px) wide; the side is at the right end. When the window is 640px wide or less: the name and the side share the first row and the control is under them at full width. Set either custom property on the line or anything around it to change a width.
 *
 * The side is one row and never goes under the control. Its actions are never cut; its meta takes the room left and is cut with an ellipsis, with its whole text in its `title`. The name is one line, cut with an ellipsis when it doesn't fit, with the name and hint in its `title`.
 *
 * With no control the name and the side share one row; when the actions don't fit beside the name they go under it, at the right, whatever the meta says. When the window is 640px wide or less, such a line shows its value whole: the name with its hint, and a meta with no actions beside it, wrap on as many lines as they take (a meta beside actions is a mark, still cut).
 *
 * The setting's name becomes the control's accessible name (`aria-labelledby` the label, whose id is `id` or one the kit makes) when the control has none of its own: the control itself when it is an input, select, textarea, button or has a `role`, else the one input, select or textarea inside it. A control with an `aria-label`, an `aria-labelledby` or a `label` (a pickField, a chipPick, a textField) is left as it is.
 */
export function settingLine(o: {
  /** The setting's name. */
  name: string;
  /** Small muted words after the name, drawn as given after a space ("· top to bottom", "· 2 of 17 on"). */
  hint?: string;
  /** Its control: a pickField's el, a chipPick (it returns its element), an input with a button, or words. */
  control?: Node | string;
  /** As cardLine's: small mono words on the right ("changed here"). */
  meta?: Node | string;
  /** As cardLine's: link-buttons on the right (Reset, All, None). */
  actions?: CardLineAction[];
  /** The id of the name's label, when the page wants to choose it; the kit makes one only when it ties the name to the control. */
  id?: string;
  /** The control has several rows (a rowsField): the name is level with the first of them. Above 640px only; on a phone the name is over its control. */
  top?: boolean;
}): HTMLElement;

/**
 * An opened row's detail, under a tree row (a tree node's `under`) or a list row: `div.kit-detail.kit-stack`, padded `--kit-pad-y` by `--kit-pad-x` on every side with `--kit-gap` between its lines, its setting lines on one 160px label column and one value column (wider than 640px). body is its lines (settingLine, cardLine, a field); actions and danger, when given, end it with detailActions; lines puts each of actions on a line of its own, the danger action still at the right end. corner is nodes at its top right (`div.kit-detail-corner`), 24px apart, on a first line of their own; a binButton alone takes no line, and every line keeps clear of it. Append or replace its lines as on any element; the tool adds no padding or margins of its own.
 */
export function inlineDetail(o?: { body?: Node | string | Array<Node | string>; actions?: HTMLElement[]; danger?: HTMLElement | null; corner?: HTMLElement[]; lines?: boolean }): HTMLElement;

/** A Remove drawn as a bin (button.kit-bin), for a detail's corner: 28px square (a 44px press on a touch screen), muted, red on hover and focus. label is its name and its title; data its data-* attributes. */
export function binButton(o: { label: string; run(): void; data?: Record<string, string>; disabled?: boolean }): HTMLButtonElement;

/** A form's buttons, right under its last field (div.kit-form-actions): a settingLine with no name, so they start in the value column, with no rule above them. */
export function formActions(bs: HTMLElement[]): HTMLElement;

/** An inline detail's last line (`div.kit-card-line.kit-detail-actions`), under the stack's rule: the adds in slots from the left, each its button's width, the danger action alone at the right end (rowSlots). On a phone the slots wrap rather than cut a button. */
export function detailActions(adds?: HTMLElement[], danger?: HTMLElement | null): HTMLElement;

/** The options of textField. */
export interface TextFieldOptions {
  label: string;
  value?: string;
  placeholder?: string;
  mono?: boolean;
  hint?: string;
  id?: string;
  /** A masked field for a secret's value: type password, autocomplete off, no spellcheck or autocapitalize, and the attributes password managers skip a field by (data-1p-ignore, data-op-ignore, data-lpignore="true", data-bwignore, data-form-type="other"). Ignored with lines. */
  secret?: boolean;
  onInput?(value: string): void;
  /** The input's own type; text when left out. Ignored with secret or lines. */
  type?: 'text' | 'date' | 'url' | 'number' | 'email';
  /** Keeps the label for a screen reader and does not draw it. */
  labelHidden?: boolean;
  required?: boolean;
  /** What it offers as you type; anything else may still be typed. */
  suggest?: string[];
}

/** A label over a text input (its id, given or made, ties them), with an optional hint line; onInput gets the value on every input. mono sets the input in the mono face. */
export function textField(o: TextFieldOptions & { lines?: undefined }): { el: HTMLElement; input: HTMLInputElement };
/** With lines (2 or more) the field is a textarea of that many rows, for text with line breaks such as a pasted config. */
export function textField(o: TextFieldOptions & { lines: number }): { el: HTMLElement; input: HTMLInputElement | HTMLTextAreaElement };

/** A checkbox and its words in one label.kit-tick, the box centred on the words, drawn as a list's tick box, the words 26px in (`--kit-indent`); a press on the words ticks the box. onChange gets checked on every change. */
export function tick(o: {
  label: Node | string;
  checked?: boolean;
  /** The input's value attribute. */
  value?: string;
  onChange?(checked: boolean): void;
}): { el: HTMLLabelElement; input: HTMLInputElement };

/** One tick of a tickList. */
export interface TickListItem {
  label: Node | string;
  /** A muted line (span.kit-meta) under the words. */
  detail?: string;
  /** The input's value attribute. */
  value: string;
  checked?: boolean;
  /** Fixed: the input is disabled, so it can't change and onChange never fires for it; its words read muted. */
  disabled?: boolean;
}

/** Ticks one per line in div.kit-tick-list, stacked one under another at every width, 8px apart: each a tick (label.kit-tick) with its words and an optional muted detail under them, a disabled one fixed and muted. onChange gets the tick's value and checked on every change. ticks follow items' order; read each input's checked and value. */
export function tickList(o: {
  items: TickListItem[];
  onChange?(value: string, checked: boolean): void;
}): { el: HTMLDivElement; ticks: { el: HTMLLabelElement; input: HTMLInputElement }[] };

/** One choice of a pickField. */
export interface PickChoice {
  value: string;
  label: string;
  /** A muted second line under the label in the menu. */
  detail?: string;
  /** It stands for nothing picked yet (Agent picks): the button reads muted while it is the current choice. */
  blank?: boolean;
}

/** A muted label over the pickField choices after it (div.kit-row-head, role presentation, as rowMenu draws one): not an option, never focused, skipped by the arrows; a press on it leaves the menu open. */
export interface PickHeading { heading: string }

/** A line between pickField choices (hr, role presentation): not an option, never focused, skipped by the arrows. */
export interface PickSeparator { separator: true }

export interface PickField {
  /** The .kit-field: the label over the dropdown. */
  el: HTMLElement;
  /** The kit-input button that opens the menu. */
  button: HTMLButtonElement;
  /** The current choice's value. */
  readonly value: string;
  /** Makes value the current choice, without calling onPick or onCurrent. With reads, the button's words are worked out again, also when value is the one it has. */
  set(value: string): void;
}

/** The last line of a pickField's menu, and the choices it opens in place. */
export interface PickMore {
  /** The line's words (All models…). */
  label: string;
  /** The choices that replace the line when it is pressed, in order after choices. With none, no line is drawn. A value should be in choices or here, not both. */
  choices: PickChoice[];
}

/**
 * The kit's dropdown: a label over a button drawn as kit-input with a chevron, naming the current choice, that opens the kit's menu surface (kit-row-pop) listing each choice with its muted detail line and the current one in the soft signal fill.
 * The menu hangs 4px below the button on its left edge, or its right edge when the left would run past the nearest .kit-card or .kit-float (a sheet) or the window (when neither fits, on its left edge with its lines wrapped to the room there), and is never narrower than the button. It opens above the button when there is more room above than below, and is capped to the room it has, scrolling inside with the focused choice kept in view. One pop-out is open on the page at a time (rowMenu's too).
 * Enter, Space or an arrow opens it on the current choice, arrows move, Enter, Space or a press picks, Esc closes and returns the focus to the button; a press outside closes it.
 * value starts as the current choice (the first choice when left out); onPick hears a value that differs from the current one.
 * more ends the menu with one line reading more.label (button.kit-pick-opt.kit-pick-more, under an hr): the arrows reach it like a choice, and a press, Enter or Space on it picks nothing and leaves the menu open, with the line and its rule hidden, more.choices shown after choices, the menu placed again for its new height and the focus on the first of more.choices. The menu opens collapsed every time, unless the current value is only in more.choices (and not in choices): then it opens on the longer list, on the current choice, so the current choice is always in the menu. value and set(value) take a value from more.choices, and the button then reads that choice's label. With more.choices empty, no line is drawn.
 * labelHidden keeps the label in the page for a screen reader (label.kit-field-label.kit-label-hidden, still naming the button) and does not draw it: for a grid or a table cell that already names the dropdown.
 * size 'compact' is the dropdown for a bar or a band: the field (el) carries kit-pick-compact and its button is 28px high with 12px words and no padding above or below; the menu's rows are an ordinary dropdown's. The button is as wide as the field, so the page gives el its width. Left out, the dropdown is as before.
 * reads is what the button shows instead of the current choice's label: a string (the same words whatever is chosen), or a function given the current choice (undefined when the value is none of the choices) that returns the words. It is asked at the start and again on every pick and every set(value), so set(field.value) reads again when what it depends on changed; arrows in the menu move the focus only and change no words. With reads the button's title is always those words in full (for when its width cuts them), kept by the kit on every pick and set, and the button is named for a screen reader by its label then those words (aria-labelledby the label and span.kit-pick-label). The menu still reads each choice's own label, and a blank choice still reads muted. Left out, the button reads the choice's label and has no title or aria-labelledby, as before.
 * onCurrent hears a press, Enter or Space on the choice that is already the current one, with its value, once, after the menu has closed and the button has the focus back; onPick does not hear that press. Left out, that press only closes the menu, as before.
 * choices may hold headings ({ heading }) and lines ({ separator: true }) among the choices, drawn where they stand as rowMenu draws them (div.kit-row-head and hr, both role presentation): neither is an option, takes the focus, is reached by the arrows or is ever picked, and value left out is the first choice that is neither. more.choices are choices only.
 * menu 'list' is for a long menu whose choices each have a detail (what a new step does): its rows are close together and up to 560px wide, it always opens under the button, and the page scrolls up to make the room, so about twenty show at once; on a phone it is the window's width.
 * search, the words in an empty field (Find a kind), puts a field over the choices that narrows them to those whose label or detail holds what is typed: it has the focus when the menu opens, ↓ goes to the first choice left and Enter picks it (with nothing typed it closes the menu and changes nothing).
 * disabled turns the button off; data is its data-* attributes.
 */
export function pickField(o: { label: string; choices: Array<PickChoice | PickHeading | PickSeparator>; value?: string; id?: string; onPick?(value: string): void; more?: PickMore; labelHidden?: boolean; size?: 'compact'; menu?: 'list'; search?: string; disabled?: boolean; data?: Record<string, string>; reads?: string | ((choice: PickChoice | undefined) => string); onCurrent?(value: string): void }): PickField;

/** A workspace addWorkspaceForm knows: its name; folders is no longer drawn. */
export interface KnownWorkspace { name: string; folders?: string[] }

/** What addWorkspaceForm answers: the folder as typed, the name trimmed, and the place picked ('' is kept on this device only, and also while the field isn't shown). */
export interface AddWorkspaceValue { folder: string; name: string; place: string }

/** The options of addWorkspaceForm. */
export interface AddWorkspaceFormOptions {
  /** The folder the form starts with. */
  folder?: string;
  /** The name the form starts with; given, it counts as typed and no longer follows the folder. Left out, the folder's last part. */
  name?: string;
  /** The workspaces there are: a name that is one of them (exactly, trimmed) joins it. A string is a name alone. */
  workspaces?: Array<string | KnownWorkspace>;
  /** Where a new workspace's specs and plans can go besides this device. Given (an empty list too), the form draws Specs and plans go to while the name is new; left out, never (cast). A choice's value must not be ''. */
  places?: PickChoice[];
  /** A muted line under Specs and plans go to (Or a repo in this folder: acme/shop-api.). */
  placesHint?: string;
  /** A line under Folder to start with (Not a folder.). */
  error?: string;
  /** false draws the form flush, without the inset's rule: for a card of its own. Left out, inset. */
  inset?: boolean;
  /** Hears the three values on every change: a typed folder or name, a picked place. */
  onChange?(value: AddWorkspaceValue): void;
}

export interface AddWorkspaceForm {
  /** div.kit-add-workspace, with kit-add-inset unless inset is false. */
  el: HTMLDivElement;
  /** The three values now. */
  readonly value: AddWorkspaceValue;
  /** Puts text under Folder, or with '' takes it away. A change to the folder takes it away too, before onChange. */
  setError(text?: string): void;
  /** Replaces the places and the line under them (those of the folder typed), keeping the pick when it is still among them, without calling onChange. Without places the field is taken out. */
  setPlaces(places?: PickChoice[], placesHint?: string): void;
}

/**
 * The one form every tool adds a workspace with (a workspace is a name one or more folders share), built from textField and pickField: div.kit-add-workspace holding Folder (mono, a path), then Workspace name, then, given places and a new name, Specs and plans go to.
 * The name starts as the folder's last path part (~/code/shop-api/ gives shop-api) and follows the folder until the person types in the name; a name they empty follows again.
 * The name's state, under it, reads new, or joins shop when the name is one of workspaces.
 * Specs and plans go to is a pickField with "This device only" (value '') first and chosen, then places. While the name is a workspace's it is hidden and place is ''; the pick comes back with a new name.
 * The form is inset under the field that opens it (kit-add-inset: 10px under it, 12px in, a 2px rule down its left edge). It draws no button and saves nothing: onChange hears { folder, name, place } and the page adds the workspace.
 * An error (error, setError) is a p.kit-field-hint with role alert under Folder: the kit's fields have no error look of their own.
 */
export function addWorkspaceForm(o?: AddWorkspaceFormOptions): AddWorkspaceForm;

/** One chip of a chipPick. */
export interface PickChip {
  value: string;
  label: string;
  /** Gives the chip a ✕ button beside it, with this as its accessible name (Unpin claude-opus-4-8); a press calls onRemove. */
  remove?: string;
}

/**
 * A group of chips to choose from (div.kit-chip-pick, role group, named by its label): span.kit-field-label reading label, then div.kit-chip-set holding one button.kit-chip per chip with data-value, those whose value is in chosen on with aria-pressed="true".
 * One-of (the default): a press on the chip that is on does nothing, a press on another calls onToggle with its value. many: every press calls onToggle with the chip's value, on or off.
 * A chip with remove is drawn in span.kit-chip-rm with button.kit-chip-x (✕) after it: a sibling of the chip's button, never inside it, named by remove, whose press calls onRemove with the chip's value and not onToggle.
 * The caller keeps the state and redraws, as with sortSwitch. When the press had the focus and a chipPick of the same label is drawn during onToggle or onRemove, the redrawn chip of that value gets the focus back; after a remove, the ✕ that took the removed one's place, else the last ✕. A redraw after the call returns (after a save, say) moves no focus.
 * labelHidden keeps the label in the page for a screen reader (kit-label-hidden) and does not draw it.
 */
export function chipPick(o: { label: string; chips: PickChip[]; chosen: string[]; many?: boolean; labelHidden?: boolean; onToggle(value: string): void; onRemove?(value: string): void }): HTMLElement;

/** One tag of a tagField, tagAdd or tags(): label is what it reads (value when left out). */
export interface TagValue { value: string; label?: string }

/** The options of tagAdd, which tagField passes through too. */
export interface TagAddOptions {
  /** The text input's id, so a label[for] elsewhere names it; the kit makes one when left out. */
  id?: string;
  /** The text input's label, kept for a screen reader and not drawn. Default "A tag to add". */
  inputLabel?: string;
  /** The input's placeholder. Default "e.g. billet". */
  placeholder?: string;
  /** The Add button's words. Default "Add". */
  addLabel?: string;
  /** Words that add with one press, as chips under the field; none, no group. */
  picks?: TagValue[];
  /** The picks' label. Default "In this workspace". */
  picksLabel?: string;
  /** Says a value is already there, so Add and Enter add nothing (any case-insensitivity is the caller's). Left out, nothing is. */
  has?(value: string): boolean;
  /**
   * Hears a value to add: the trimmed text on Add or Enter, or a pick's value on its press.
   * While a promise it answered is unsettled, another Enter (a held key too), Add or pick press does nothing.
   * A pick leaves what is typed in the field. After Add or Enter the field empties (every pick shows again) when the answer is not false: at once for undefined or true, once a promise resolves to anything but false. false, a promise resolving to false, or a rejected promise keeps the typed text (a refused save).
   */
  onAdd(value: string): boolean | void | Promise<boolean | void>;
}

/**
 * The adder alone (div.kit-tag-adder): div.kit-tag-add holding a textField (mono, its label inputLabel kept for a screen reader, placeholder) and an Add kit-btn, then a chipPick (many) of picks labelled picksLabel, left out when picks is empty.
 * Typing narrows the picks to those whose label holds the typed text (case-insensitive), and hides the group when none does.
 * Add or Enter calls onAdd with the trimmed text when it is not empty and has does not say it is there; a press on a pick calls onAdd with its value and leaves the typed text. The field empties or keeps its text by onAdd's answer (TagAddOptions.onAdd).
 * The caller keeps the state and redraws: an adder with the same id (else the same inputLabel) drawn during onAdd keeps the typed text, its narrowed picks and, when the press had it, the focus on the field or the Add button.
 */
export function tagAdd(o: TagAddOptions): HTMLElement;

/**
 * The Tags field (div.kit-tag-field): a chipPick (many) labelled label of the tags, each with ✕ named `Remove the tag <label>`, then tagAdd with every adder option given, its has saying whether the text is already a tag (value or label, case-insensitive).
 * ✕ calls onRemove with the tag's value; the rest is tagAdd's.
 * The caller keeps the state and redraws; the field keeps its text and focus across a redraw made during onAdd or onRemove (the ✕ after a remove, as chipPick keeps its focus).
 */
export function tagField(o: TagAddOptions & {
  label: string;
  tags: TagValue[];
  picks: TagValue[];
  onRemove(value: string): void;
}): HTMLElement;

/**
 * A row's tags (span.kit-tags, role group, aria-label "Tags"): one button.kit-tag per tag reading its label, title `Show <label>`, whose press calls onPick with its value and stops the press reaching a link around it (no navigation, no click handler). No tags: an empty span with hidden set.
 */
export function tags(o: { tags: TagValue[]; onPick?(value: string): void }): HTMLElement;

/** One box of a boxGrid group. */
export interface GridBox {
  /** Names the box in onMove (and its li's data-key). */
  key: string;
  /** Its name, beside the grip (.kit-title). */
  title: string;
  /** A muted line under the title (.kit-sub); none, no line. */
  sub?: string | Node;
  /** Along its foot (div.kit-tile-foot), before the ⋯: a .kit-meta here takes the room left. */
  foot?: Array<Node | string>;
  /** Given (even empty), the box has a ⋯ (rowMenu, aria-label `More for <title>`) holding Move earlier and Move later (data-action earlier, later; disabled on the first and last box), then a line and these items. Left out, no ⋯. */
  menu?: RowMenuItem[];
}

/** One group of a boxGrid: its key in onMove, its label and its boxes in order. */
export interface GridGroup { key: string; label: string; boxes: GridBox[] }

/**
 * Groups of boxes (div.kit-box-grid), as billet's workspace launcher draws its tools: each group a card (section.kit-card.kit-group.kit-box-group, data-group its key) headed `label · n`, then ul.kit-boxes, a grid as many to a line as fit with columns 240px at the least (one to a line on a phone). Each box (li.kit-tile, data-key) has a draggable ⠿ grip (span.kit-group-grip) and its title, its sub, and its foot with the optional ⋯.
 * Dragging a box by its grip onto another box puts it before it (the box's left half, marked .kit-drop-before) or after it (its right half, .kit-drop-after), within its group or in another; onto anywhere else on a group's card, at that group's end (its list marked .kit-drop-zone while over it). The dragged box is .kit-dragging until the drag ends. Each drop, and Move earlier or Move later, calls onMove with the box's key, its group and index, the place it takes among that group's boxes once moved; a drop that leaves it where it was calls nothing. The caller saves and redraws. No touch drag: the ⋯'s Move items cover a phone.
 */
export function boxGrid(o: { groups: GridGroup[]; onMove(key: string, group: string, index: number): void }): HTMLElement;

/** A version badge on a tree node (span.kit-tree-ver, data-mark): pinned reads with a pin before it, rolling with ↻; aria-label `<mark> <label>`. No mark, the plain bordered badge (a git ref, a Node major, brew's own). */
export interface TreeBadge { label: string; mark?: 'pinned' | 'rolling'; /** Its words on hover. */ title?: string; /** A kit-pill in that tone instead: { label: 'Read-only', tone: 'muted' }. */ tone?: 'muted' | 'wait' | 'ok' }

/** One node of a tree. */
export interface TreeNode {
  /** Unique in the tree: onPick and onToggle hear it, picked names it, and its li carries it as data-id. */
  id: string;
  /** Its label (span.kit-tree-label): bold on a branch, in the mono face on a leaf (an entry). */
  label: string | Node;
  /** A muted mono word before the label (span.kit-tree-kind): layer, package, install. Hidden on a phone. */
  kind?: string;
  /** After the label: a string is a span.kit-pill, a TreeBadge a version badge, a node goes in as it is. */
  badges?: Array<string | Node | TreeBadge>;
  /** A muted line after the badges (span.kit-tree-meta), taking the room left, one line cut with an ellipsis. */
  meta?: string | Node;
  /** Its children: with any it is a branch. */
  children?: TreeNode[];
  /** A branch whose children come later: called once, the first time it is drawn open (at once for one that starts open) (Loading… shows under it until it answers; a failure shows `Couldn't load: <message>`, and opening it again after a close tries again). Used only while children is empty. */
  load?(): TreeNode[] | Promise<TreeNode[]>;
  /** Starts open, until the reader opens or closes it. */
  open?: boolean;
  /** Marked changed: the line carries the wait colour's edge (an edit not saved yet), and "changed" for a screen reader. */
  changed?: boolean;
  /** Its label bold in the sans face, as a branch's, though it is a leaf. */
  strong?: boolean;
  /** Never cut (.kit-tree-wrap): its label and meta wrap; on a phone the meta takes a line of its own and an open under the tree's whole width. */
  wrap?: boolean;
  /** A control at the line's end (span.kit-tree-control), as it is: a text field, a picker, On and Off. On a phone it goes under the label. A press or a key inside it is its own: it never picks or moves in the tree. */
  control?: Node;
  /** A node on a line of its own beneath the line (span.kit-tree-under), the row's width, starting under the label: a list's lines. A press or a key inside it is its own, as control's. */
  under?: Node;
}

export interface TreeHandle {
  /** ul.kit-tree, role tree. */
  el: HTMLElement;
  /** Redraw with new nodes, keeping what the reader opened, the picked node and the focus. */
  set(nodes: TreeNode[]): void;
  /** Mark id picked (null for none) without calling onPick: the page's own pick, from elsewhere. */
  pick(id: string | null): void;
  /** Open or close a branch (toggle with open left out), as a press on its ▸ does, onToggle hearing it. */
  toggle(id: string, open?: boolean): void;
  /** Opens or closes every branch whose children are here, drawn once; onToggle hears each that changed (parents first opening, children first closing), onPick nothing. */
  openAll(open: boolean): void;
  /** Opens every branch above id so its line shows, onToggle hearing each; false when id isn't in the tree. It moves no focus and picks nothing. */
  reveal(id: string): boolean;
  /** The kit's button for it (button.kit-btn, data-action expand-all): Collapse all while every branch is open (with folds, while any branch it picks is), else Expand all, kept true by the tree and hidden with no branch. Put it where the tree's own actions go. */
  readonly expandAll: HTMLButtonElement;
}

/**
 * An outline whose branches open in place (ul.kit-tree, role tree, aria-label label), as kempt's Layers draws a machine's config.
 * Each node is li.kit-tree-item (role treeitem, data-id, aria-selected, and on a branch aria-expanded) holding one line, div.kit-tree-node: span.kit-tree-tw (▸ closed, ▾ open, empty on a leaf), the kind, the label, the badges, the meta, then the node's control at its end and its under beneath; a line holding either wraps. An open branch holds its children in ul.kit-tree-group (role group), joined to it by connector lines; a closed branch's children are not drawn. On a phone (640px or less) the indent narrows and the kind hides.
 * A press on ▸ or ▾ opens or closes the branch in place (onToggle hears it); a press anywhere else on the line (not on a link or button the label or meta holds, nor inside its control or under) picks the node: it is marked (.sel, aria-selected true, one at a time), takes the focus, and onPick hears it.
 * Keys, only while one of its nodes has the focus: ↑ ↓ move through the nodes showing, → opens a closed branch or steps into an open one's first child, ← closes an open branch or steps out to the parent, ↵ picks. They are handled on the tree itself and go no further, so they never reach the page's createKeys (a page with a list keeps its own ↑ ↓ ↵), and a key on a control beside the tree (a versionField in the right column) stays with that control. One node is the tab stop (the picked one, else the first).
 */
export function tree(o: {
  label: string;
  nodes: TreeNode[];
  picked?: string | null;
  onPick?(id: string, node: TreeNode): void;
  onToggle?(id: string, open: boolean): void;
  /** Which branches the expandAll button speaks for: it reads Collapse all, and closes everything, while any of them is open. Left out, it reads so only while every branch is open. */
  folds?(n: TreeNode): boolean;
}): TreeHandle;

/** One release a versionField offers. */
export interface VersionRelease {
  version: string;
  /** When it came out, shown muted at the line's right: 2026-12-02. */
  date?: string;
  /** A major release: marked span.kit-pill.kit-ver-major reading major. */
  major?: boolean;
}

/** What a versionField says: pinned at version, or rolling (version null). */
export interface VersionState { pinned: boolean; version: string | null }

/**
 * One entry's version (div.kit-ver-field), as kempt's right column edits a pin: span.kit-ver-label reading label (default version) and a joinedSwitch (named by the label) of Stays at a version and Follows new versions (data-value pinned, rolling).
 * While pinned, div.kit-ver-pick holds div.kit-ver-list (role listbox, aria-label Releases) with one button.kit-ver-opt (role option, aria-selected on the pinned one, data-version) per release in the order given (newest first), each its span.kit-ver-v, the major mark, and span.kit-ver-sub joining newest (on the newest), its date and installed (on the installed one) with ·. The listbox is one Tab stop (roving tabindex: the chosen release, else the first): ↑ ↓ Home End move the focus and the stop, Enter and Space pick the release with the focus. Beside it, under the listbox and not one of its options, button.kit-ver-type reads Type a version…; a press turns it into a mono text field (aria-label Type a version, focused): Enter takes the trimmed text (blank takes nothing), Esc puts the button back. A pinned version no release names is that button, aria-pressed true, reading the version and typed. Rolling hides div.kit-ver-pick.
 * Then p.kit-ver-now: `newest <v> · here <v>` (either alone when only one is known; no line with neither), the newest in span.kit-ver-newest, with class behind (the signal colour) and " (there is a newer one)" for a screen reader when the installed version is behind it, compared by number (0.9.9 is behind 0.10.0; a pre-release is behind its release).
 * newest is releases[0]'s version when left out. A press on Follows new versions calls onChange({ pinned: false, version: null }); on Stays at a version, onChange({ pinned: true, version }) with the version it had, else installed, else newest; on a release or Enter in the field, onChange({ pinned: true, version }). A press on what already holds calls nothing. The field shows each press at once; set redraws it from the page's state and calls nothing.
 */
export function versionField(o: { label?: string; pinned: boolean; version?: string | null; releases: VersionRelease[]; installed?: string | null; newest?: string | null; onChange?(state: VersionState): void }): { el: HTMLElement; set(state: VersionState): void };

/**
 * The open and close of a button's pop-out, as rowMenu and pickField use it: show opens pop (closing whichever pop-out was open on the page), and a press outside wrap or Esc closes it. onToggle hears it open and close unless the call was quiet. It listens on the document wrap lives in. A pop with the popover attribute shows in the top layer, adding nothing to the page's size; place puts it where it belongs (placePop): called once it shows, and again when the window is resized or anything but the pop scrolls. A pop opened before it is in the page shows once it is.
 */
export function popOut(o: { wrap: HTMLElement; btn: HTMLElement; pop: HTMLElement; onToggle?(open: boolean): void; place?(e?: Event): void; /** Hears every close, quiet ones included (onToggle doesn't hear a quiet one). */ onClose?(): void }): { show(quiet?: boolean): void; close(quiet?: boolean): void; readonly open: boolean };

/** Puts a top-layer pop (one with the popover attribute, position fixed) at its button, as pickField and rowMenu do: 4px below the button when it fits there or there is more room below than above, else 4px above it; never taller than the room, scrolling inside itself. Across, the default is pickField's: on the button's left edge when it fits within the nearest card or sheet and the window, else its right edge when it fits from that, else the left edge wrapped to the room, never narrower than the button. right is a row menu's: on the button's right edge when it fits within the window, else its left edge, else the edge with more room, wrapped to it. Give it to popOut as place. */
export function placePop(btn: HTMLElement, pop: HTMLElement, o?: { right?: boolean }): void;

/** A tinted box inside a card, for an error or for something an agent proposes; removing, deleting, replacing or stopping something asks with confirm instead. Its words, then a row of buttons (none, no row). tone: signal (the default) or danger. */
export function confirmBox(o: { tone?: 'signal' | 'danger'; body: Node | string | Array<Node | string>; buttons?: Button[] }): HTMLElement;

/** The card a list shows with nothing in it: a centred line of muted words and one button (none, no button). */
export function emptyCard(o: { text: string; action?: { label: string; run?(): void; fill?: boolean } }): HTMLElement;

export interface KeyedRows<T> {
  /**
   * Draws a row for each new key, removes the rows of keys gone, calls update
   * only for an item whose data (compared as JSON) differs from the last set,
   * and moves the rows into the items' order. An unchanged row is the same
   * element, so an open menu, details or input in it is never replaced. A
   * repeated key keeps its first item.
   */
  set(items: T[]): void;
  /** The row drawn for a key, or null. */
  get(key: string | number): HTMLElement | null;
}

/**
 * Keeps a list's rows by key in container, which holds only the rows: a poll
 * changes only the rows whose state changed. update changes a row in place;
 * without it, a changed row is drawn anew in its place.
 */
export function keyedRows<T>(container: HTMLElement, o: {
  key(item: T): string | number;
  draw(item: T): HTMLElement;
  update?(row: HTMLElement, item: T): void;
}): KeyedRows<T>;

/** Line-numbered source: two <pre>s, scrolls sideways; highlight returns the source's content. */
export function codeBlock(src: string, o?: { start?: number; highlight?(src: string): Node }): HTMLElement;

/** plain writes the label as it is given and stacks the content, for a fold among a detail's lines (More options): its setting lines keep the detail's two columns. */
export function fold(label: string, content: Node | string | Array<Node | string | null>, o?: { open?: boolean; plain?: boolean }): HTMLDetailsElement;

/** ↵ or blur commits a changed value; Esc reverts and leaves. Page keys don't fire while it has focus. */
export function noteField(o: { value?: string; placeholder?: string; onCommit(v: string): void }): HTMLInputElement;

/** A message's state: tools-common/msgstate's State. */
export type MessageState = 'sent' | 'with_agent' | 'working' | 'answered' | 'declined' | 'failed' | 'no_reply';

/** A message's state pill (its label from msgstate.js) with the line under it; no line, no line element. */
export function messagePill(state: MessageState, line?: string, label?: string): HTMLSpanElement;

/**
 * A command to run (div.kit-copy): the text whole in a code, in the mono face, wrapping rather than hidden and keeping its line breaks, then a plain Copy button (button.kit-btn) whose words are its name, described (aria-describedby) by the command, or by label when given (a span.kit-label-hidden).
 * A press writes text to the clipboard and, once written, reads ✓ Copied with the box marked done for two seconds, then reads Copy again; a polite live region (span.kit-label-hidden, role status) says Copied meanwhile. Where the clipboard is refused or missing, the press selects the text instead, for the reader to copy by hand.
 * fill makes its Copy the screen's one filled button. */
export function copyBox(o: { text: string; label?: string; fill?: boolean }): HTMLDivElement;

/**
 * An icon-only copy button (button.kit-copy-btn, 24px square): an inline SVG of two overlapping squares and no words, named by label (default Copy) as its aria-label and title.
 * A press writes text to the clipboard and, once written, shows a check with the button marked done for 1.5 seconds; one polite live region in the body (span.kit-label-hidden.kit-copy-live, role status) says Copied meanwhile. Where the clipboard is refused or missing, nothing changes.
 */
export function copyButton(o: { text: string; label?: string }): HTMLButtonElement;

// ---- msgstate.js (generated from tools-common/msgstate)

/** Every state in order, with the words its pill shows. */
export const MESSAGE_STATES: ReadonlyArray<{ state: MessageState; label: string }>;
/** The states in which a note holds its thing with the agent (msgstate's Holds): sent, with_agent, working. */
export const HOLDING_STATES: ReadonlyArray<MessageState>;
/** Whether a note in this state holds its thing with the agent: it leaves Needs you and its approve greys out; no_reply gives it back. */
export function holds(s: MessageState | string): boolean;

// ---- enter.js

/**
 * A plain Enter calls submit and prevents its new line; Shift-Enter, a repeat
 * and an IME's Enter (isComposing or keyCode 229) keep the key's usual meaning.
 * A field given again has only the newest submit, so one Enter sends once.
 * Returns the field.
 */
export function submitOnEnter<T extends { addEventListener(type: 'keydown', listener: (e: KeyboardEvent) => void): void }>(
  field: T,
  submit: () => void,
): T;

// ---- share.js (styled by share.css, which kit.css imports, through --share-* properties)

export const SHARE_LABEL: 'Share ▾';
export const SHARE_DOWNLOAD_HTML: 'Download HTML';
export const SHARE_DOWNLOAD_MD: 'Download Markdown';
export const SHARE_SHARE_HTML: 'Share HTML';
export const SHARE_SHARE_MD: 'Share Markdown';
export const SHARE_COPY_LINK: 'Copy link';
export const SHARE_PRINT: 'Print or save as PDF';
export const SHARE_SEND: 'Send…';
export const SHARE_DOWNLOAD: 'Download';
/** How long a Share's copied line stays on the status line, in ms. */
export const SHARE_REPLY_MS: number;

/** The status line after a Share put the file at path on the clipboard: "<base name> copied · paste to attach". */
export function sharedLine(path: string): string;

/** One menu row; act is the tool's own name for what it does. */
export interface ShareRow<A extends string = string> {
  label: string;
  act: A;
}

/** A label over the rows after it: not a menuitem, not pressable, not in the tab order. */
export interface ShareHeading {
  label: string;
  heading: true;
}

export type ShareItem<A extends string = string> = ShareRow<A> | ShareHeading;

export interface ShareMenu {
  el: HTMLElement;
  open(): void;
  close(): void;
  toggle(): void;
  isOpen(): boolean;
  /** Removes the menu and its listeners, the button's toggle included. */
  destroy(): void;
}

/** Builds button's menu from items, hidden, and makes the button toggle it, right-aligned under it. A pick closes it and calls onPick; an outside click, Escape and a resize close it. */
export function shareMenu<A extends string>(button: HTMLElement, items: ShareItem<A>[], onPick: (act: A, item: ShareRow<A>) => void): ShareMenu;

/** Whether the system's share sheet would take file: false with no navigator.share or navigator.canShare, else navigator.canShare({ files: [file] }), false if that throws. Offer Download when it is false. */
export function canSendFile(file: File): boolean;

/** Hands file to the system's share sheet: true when it went, false when the user closed the sheet (an AbortError); any other refusal is thrown. */
export function sendFile(file: File): Promise<boolean>;

// ---- tip.js

/** Makes trigger open tip (a .kit-tip) inside box (a .kit-tip-at): on hover, keyboard focus, Enter or a tap; Esc, leaving by keyboard or a tap elsewhere closes it. when says whether there is anything to show; a press with nothing to show goes to what is under it. */
export function wireTip(box: HTMLElement, trigger: HTMLElement, tip: HTMLElement, when?: () => boolean): void;
/** A tip of one plain line. */
export function lineTip(text: string): HTMLElement;

// ---- frame.js

export interface CollapsibleOptions {
  col: HTMLElement;
  body: HTMLElement;
  /** Names the panel to the reader ("Show the index") and in the key. */
  panel: string;
  side: 'left' | 'right';
  /** The tool's name: the fold is remembered in localStorage["<name>.collapsed.<panel>"]. */
  name: string;
  /** Start folded whatever the page remembers, and leave what it remembers alone. */
  folded?: boolean;
  /** Hears each press of the toggle. */
  onPress?(): void;
}

/** Puts a toggle and body in col: the side folds to a thin strip and the page remembers it. Returns a function that folds or opens the side without remembering it. */
export function collapsible(o: CollapsibleOptions): (folded: boolean) => void;

export interface FrameSide {
  panel: string;
  /** The column's aria-label. */
  label: string;
  folded?: boolean;
}

export interface FrameOptions {
  /** The tool's name; see CollapsibleOptions.name. */
  name: string;
  left?: FrameSide;
  centre: { label: string };
  right?: FrameSide;
  /** The ⚙ Settings row at the foot of the left column, under a rule: the one place every tool reaches its settings from. Without it nothing is drawn. With it and no left, the frame draws a left column for the row (panel index, label Index). */
  settings?: FrameSettings;
}

/** Where the Settings row goes: href, a page (the row is a link), or run, a view in the page (the row is a button calling it). A tool's row is href '/api/kit/settings?of=<section>', which every serve answers by opening kempt's Layers with that section's settings picked (pageserve.SettingsPath): that link opens in a new tab, any other href in this one. */
export type FrameSettings =
  | { href: string; run?: undefined; /** Marks the row as the page you are on (aria-current="page", the selected look; the look only while no row in leftBody is on). */ current?: boolean }
  | { run: () => void; href?: undefined; current?: boolean };

export interface Frame {
  left: HTMLElement | null;
  /** Where the caller draws the index. With settings it is a box (kit-col-main) before the Settings row, so what the caller appends, or replaces, stays above the row. */
  leftBody: HTMLElement | null;
  /** Marks the Settings row as the current page, or not, for a page that switches views without a new frame. Does nothing without settings. */
  setSettingsCurrent(on: boolean): void;
  /** The centre column, which the caller draws into. */
  centre: HTMLElement;
  right: HTMLElement | null;
  /** Where the caller draws the thread. */
  rightBody: HTMLElement | null;
  /** Locks node (a sendBar) to the centre's bottom edge: a kit-sendfoot, full width, made the centre's last child, so call it after drawing the centre. null takes it away. The band spans the kit's 24px side padding, so keep it. */
  foot(node: Node | null): void;
  /** The wide view (a Design's topic chat): true runs the centre over the right column's space, the right column hidden, and lifts the 1100px cap on its cards; the band, the left column and the centre's left edge and first item stay where they are. On a page narrowMode shows in one or two columns (kit-narrow, kit-two) it changes nothing: the right column stays there, as a strip or open. false puts it back. */
  wide(on: boolean): void;
}

/**
 * The three columns of a .kit-app grid; the caller appends left, centre and right after its bar (and band).
 * Where they start: the centre's first card 24px under the band, a side column's first label (an index section's or a filter row's, the thread's) 16px under it; the left column is 288px.
 * Every card in the centre (.kit-mid .kit-card; an empty-state card, emptyCard, keeps its own 26px by 10px padding) has the kit's shape, 14px by 16px padding and an 8px corner, and fills the centre up to 1100px, left-aligned, whatever a tool's own card class says.
 * With no right (a front page), the centre runs to the window's edge, its cards still stopping at the cap.
 */
export function frame(o: FrameOptions): Frame;

/** A side of the frame, or null for the centre. */
export type NarrowSide = 'left' | 'right' | null;

export interface NarrowOptions {
  /** The .kit-app grid. */
  root: HTMLElement;
  /** Columns collapsible (or frame) drew. */
  left?: HTMLElement | null;
  right?: HTMLElement | null;
  /** Hears each change of what has the frame. */
  onShow?(side: NarrowSide): void;
}

export interface NarrowMode {
  /** Gives the frame to a side, or to the centre with null; in two columns null folds both sides. Does nothing while the page is wide. */
  show(side: NarrowSide): void;
  /** Goes back to the middle: in one at a time it gives the frame to the centre; in two columns, where the middle already shows beside the open side, and at wide widths, it moves nothing. Use it, not show(null), after a navigation (a link, a pick, a hash change). */
  centre(): void;
  /** Puts n under a strip's toggle, none at zero. It shows on a closed strip in one or two columns, and on a closed right strip at wide widths. */
  setCount(side: 'left' | 'right', n: number): void;
  /** Lets go of the window, when the page goes. */
  stop(): void;
}

/** The kit's width lines, kept in this one place: phone (640) wide or less is a phone, as kit.css has it; at oneAtATime (999) wide or less a page shows one column at a time, up to twoColumns (1319) two, and wider all three. A tool's own width rule is built from these, as `(width <= ${KIT_WIDTHS.oneAtATime}px)`, never a copy; its CSS, which can't read them, asks for the class narrowMode puts on the frame (.kit-narrow, .kit-two). */
export const KIT_WIDTHS: Readonly<{ phone: number; oneAtATime: number; twoColumns: number }>;

/**
 * Lays the frame out by the window's width, in three layouts.
 * At KIT_WIDTHS.oneAtATime or less (kit-narrow), one thing at a time: the centre, or a side in its place with the other a strip. A page opens on the centre.
 * Up to KIT_WIDTHS.twoColumns (kit-two, with kit-two-left or kit-two-right for the open side), one side open beside the centre at its usual width and the other a 44px strip: a page opens on its right side, or its left with no right; a press on a strip opens it and folds the other; a press on the open side's toggle leaves two strips.
 * Wider, the frame is as frame draws it. The fold and what is remembered of it are ignored and never written in the first two layouts, so they come back when the window widens; moving to another layout goes to its default.
 */
export function narrowMode(o: NarrowOptions): NarrowMode;

// ---- index.js

/** A row's needs-you dot, which says so in a tip. */
export function attentionDot(): HTMLElement;

export interface IndexRowOptions {
  /** What the row opens: its data-card, and what select gets. */
  id: string;
  title: string;
  /** Where it lives (repo · folder): a muted line of its own (span.kit-meta.kit-place) between the title and the meta, muted whatever the row's state. */
  place?: string;
  meta?: string;
  /** Where a search matched (galley's "in the text: …"): a line of its own inside the row's button after the meta (span.kit-found, 12px, muted); a <mark> in it gets the signal-soft ground. */
  found?: Node | string;
  /** The row in front of the reader. */
  on?: boolean;
  /** It needs the reader: a dot, and its meta in the signal colour. */
  attention?: boolean;
  /** Its meta in the wait colour. */
  waits?: boolean;
  /** It holds a draft: a wait-coloured edge and meta. */
  draft?: boolean;
  /** A mark before the title, such as ✓, ●, ○ or ✕ (a step list's). No mark, no mark element. */
  mark?: string;
  /** The mark's colour: done (ok), now (signal), later (muted), fail (danger). */
  markState?: 'done' | 'now' | 'later' | 'fail';
  /** Nodes after the row's button, before the dot. */
  extra?: Node[];
  select?(id: string): void;
}

/** One row of the left index; add a class of your own for anything further. */
export function indexRow(o: IndexRowOptions): HTMLElement;

export interface IndexSectionOptions {
  name: string;
  rows: HTMLElement[];
  /** The words when there are no rows. */
  empty: string;
  /** Turns the name into a link: "<name> ›". */
  open?: () => void;
  /** Drawn on the right of the name, in one heading row (div.kit-index-head): a "+ Add" button. It is centred on the name's line and adds nothing to its height, so the name sits where a name alone does (16px under the band in a first section). Without it the name stands alone as before. */
  action?: Node;
}

/** A named group of rows. */
export function indexSection(o: IndexSectionOptions): HTMLElement;

// ---- thread.js

/** One message, as plain values; the caller may carry more on it for attachments. */
export interface ThreadMessageValue {
  id: number | string;
  from: 'user' | 'agent';
  /** An agent's own name (Claude Code, pi); none, the thread's agent's, else Agent. Yours is always You. */
  name?: string;
  /** RFC 3339; anything else shows as it came. None, no time. */
  at?: string;
  /** What the caller says about it, in the head: "your note". */
  words?: string;
  /** A link after the words, opening through the caller. */
  link?: { text: string; href: string; open(): void } | null;
  /** Where one of the user's stands: a msgstate state, drawn with messagePill. */
  state?: string;
  /** The line under the state's pill. */
  stateLine?: string;
  /** The pill's words in place of the state's own (sent, with no agent there yet: waiting for an agent). */
  stateLabel?: string;
  text?: string;
}

/** Draws what a message carries, under its text. */
export type ThreadAttachments<M> = (m: M) => Node | null;

/** Draws a message's text in place of the plain paragraph, in a div.kit-thread-msg-md; a message with no text draws no body. */
export type ThreadRender<M> = (m: M) => Node;

export function threadMessage<M extends ThreadMessageValue>(
  m: M,
  attachments?: ThreadAttachments<M> | null,
  render?: ThreadRender<M> | null,
): HTMLElement;

/** The note box: el goes in the column; Enter in box, or Send, calls send. */
export interface ThreadNote {
  el: HTMLElement;
  box: HTMLTextAreaElement;
  send(): void;
  /** The button's words; none, Send. */
  label?: string;
}

/** Where a thread's agent stands. Its words and tone are the kit's: opening, sent, working, answered, needs you. */
export type ThreadAgentState = 'opening' | 'sent' | 'working' | 'answered' | 'needs_you';

/**
 * Who a thread is with and where it stands, on one line: its name, one state word (a badge) and one button at the right end.
 * The line is the agent's newest message's; while the newest message is yours, or there is none, it stands alone at the end.
 * It says where the whole thread stands, so leave state off your own messages when you give it.
 */
export interface ThreadAgent {
  /** Claude Code, pi; none, Agent. It names the agent's messages that have no name of their own. */
  name?: string;
  state?: ThreadAgentState;
  /** What it is doing, as a working line under its line: "Reading settings.json". */
  working?: string;
  /** Open, say. */
  button?: Button;
}

export interface ThreadOptions<M extends ThreadMessageValue> {
  /** What the thread is on; with none it draws only empty. */
  id?: string | null;
  /** The words with no id. */
  empty?: string;
  name?: string;
  /** The card's key: a button that copies a link to it, plain when readOnly; none, no line. */
  key?: string | null;
  /** The address's #fragment the key copies; default the id. */
  link?: string;
  messages?: M[];
  note?: ThreadNote | null;
  readOnly?: boolean;
  attachments?: ThreadAttachments<M>;
  /** Draws each message's text; none, it is plain. */
  render?: ThreadRender<M>;
  /** Link-buttons at the name's right end (div.kit-thread-top): Close. */
  actions?: CardLineAction[];
  /** Who it is with and where it stands. With it, a thread with no messages has the agent's line in place of "No messages yet." */
  agent?: ThreadAgent;
  /** Between the messages and the note box: a workingLine, a line saying what went wrong. */
  status?: Node | Array<Node | null> | null;
}

/** The thread column's content. */
export function thread<M extends ThreadMessageValue>(o: ThreadOptions<M>): HTMLElement;

// ---- tabs.js

export interface RailTab {
  id: string;
  label: string;
  /** Shown after the label; 0 shows, and null or undefined leaves none. */
  count?: number | string | null;
  /** The tab's content. It stays in the page while hidden; to redraw, the tool changes what's inside its own element. */
  body: Node;
}

export interface RailTabsOptions {
  /** The tool's name: the tab last pressed is remembered under <name>.railTab. */
  name: string;
  tabs: RailTab[];
  /** The tab to start on when the page remembers none. Default the first. */
  open?: string;
  /** Hears each press with the tab's id; setOpen doesn't call it. */
  onOpen?(id: string): void;
}

export interface RailTabs {
  /** Goes in the frame's rightBody, so the toggle folds the column around it. */
  el: HTMLElement;
  /** Shows a tab for the tool, without remembering it: only a press is the reader's choice. An unknown id changes nothing. */
  setOpen(id: string): void;
  setCount(id: string, n: number | string | null | undefined): void;
}

/** Tabs in the right column, under its fold toggle's line, one body shown at a time. */
export function railTabs(o: RailTabsOptions): RailTabs;

/** What the kit remembers for a reader, in localStorage. Where localStorage throws (a frame sandboxed without allow-same-origin), get answers null and set and remove do nothing, so the page still draws. */
export const remembered: {
  get(key: string): string | null;
  set(key: string, value: string): void;
  remove(key: string): void;
};

// ---- track.js

export interface StageDetail {
  title: string;
  rows?: { id?: string; text: string; meta?: string }[];
  note?: string;
}

/** One stage, as plain values, so each tool or job gives its own. */
export interface StageValue {
  key: string;
  label: string;
  /** Drawn after the label: "Findings · 3 of 5". */
  count?: string;
  /** The class it draws in; done adds a tick, now is the aria-current step. */
  /** failed: ✕, in the danger colour. */
  state?: 'done' | 'now' | 'flagged' | 'failed' | '';
  /** A pulsing dot: something runs in it. */
  live?: boolean;
  /** The current stage's move is someone else's: drawn outlined, not filled. */
  other?: boolean;
  /** Something on it waits on you: drawn with a signal outline and text, no fill, at the same size. The fill (now) is where you are; ignored on a now stage. */
  needs?: boolean;
  /** Adds an ⓘ with this in its tip. */
  detail?: StageDetail;
  /** What it opens: stageTrack passes this to open. Unset, the stage is plain. */
  opens?: string | null;
}

/** One stage; open, when given, makes it a button. */
export function stagePill(s: StageValue, open?: (() => void) | null): HTMLElement;

export interface StageTrackOptions {
  /** A stage, or an element (a tab of the caller's) that takes its place as it is. */
  stages: (StageValue | HTMLElement)[];
  open?: (opens: string) => void;
  /** The track's aria-label. */
  label?: string;
  /** Greys it out and stops its pulse. */
  parked?: boolean;
  /** What follows on the line: wait badges, counts. */
  after?: (Node | null)[];
  /** Progress nobody presses (.kit-steps, a group and not a nav): words with an arrow between them, done ✓, the current one bold, one that needs something in the wait colour; no borders and no fill, so nothing reads as a button or a filter. opens and open are then ignored. */
  plain?: boolean;
}

/** The stages as one joined bar (nav.kit-stages holding span.kit-stages-bar): no arrows and no gaps, one border and radius round the segments, a hairline between them; it wraps onto a second line on a narrow page. A caller's element in stages takes its place in the bar; after follows the bar on the line, after a gap. */
export function stageTrack(o: StageTrackOptions): HTMLElement;

export interface WaitValue {
  text: string;
  /** Who it waits on; 'you' is the reader. */
  who: string;
}

/** One badge, on you if any wait is, and the rest behind "and N more"; [] with no waits. */
export function waitBadges(waits: WaitValue[]): HTMLElement[];

export interface WorkingLineOptions {
  text: string | null;
  /** Draw it as a message not settled yet. */
  pending?: boolean;
  /** Hold one line's height with or without text; a long line gets a tip. */
  slot?: boolean;
}

/** The agent's one line with a pulsing dot. */
export function workingLine(o: WorkingLineOptions & { slot: true }): HTMLElement;
export function workingLine(o: WorkingLineOptions): HTMLElement | null;

// ---- drafts.js

/** The three questions a card can always be asked, in the page's words. */
export const QUESTIONS: { explain: string; examples: string; need: string };

/** A button for buttons(): once asked it reads "✓ Sent: <label>" and stays off until the agent answers. */
export function questionButton(o: { label: string; asked: boolean; run(): void }): Button;

export interface DraftBox {
  /** What holds the box; put this in the page. */
  el: HTMLElement;
  box: HTMLTextAreaElement;
}

export interface Drafts {
  /** The reader's choices until Send, by what they answer. The caller redraws after changing it. */
  picks: Map<string, string>;
  /** A text box for key; drawn again, it holds what was typed. */
  box(key: string, placeholder: string, rows?: number): DraftBox;
  get(key: string): string;
  keys(): IterableIterator<string>;
  /** Returns the text, forgets it and empties every box drawn for key. */
  take(key: string): string;
  /** Puts text back in a box after a refused send. */
  restore(key: string, text: string): void;
  /** The drafts whose key starts with prefix, by what follows it. */
  notes(prefix: string): Map<string, string>;
  /** Any pick, or any text that is more than space: a reload would lose it. */
  dirty(): boolean;
  /** Clears the picks and the drafts whose key starts with prefix. */
  discard(prefix: string): void;
}

/** Keeps drafts apart from the page, so they survive a redraw. wrap holds the box in something of the tool's own. files makes every box take files (attachBox), each draft's kept in files.store(key), with files.zoom on each thumbnail; a wrap given as well wins over it. */
export function createDrafts(o?: {
  wrap?(box: HTMLTextAreaElement, key: string): HTMLElement;
  files?: { store(key: string): AttachStore; zoom?: AttachZoom };
}): Drafts;

/** One file waiting in a draft: its bytes, its thumbnail's object URL and its own name. */
export interface AttachedFile {
  blob: Blob;
  url: string;
  name?: string;
}

/** A draft's files: where the box reads and changes them. */
export interface AttachStore {
  get(): AttachedFile[];
  set(files: AttachedFile[]): void;
}

/** The tool's hook that makes a thumbnail open bigger: it gets the thumbnail (.kit-attach-item), its img and a caption ("Screenshot 1") and returns what goes in the strip. */
export type AttachZoom = (holder: HTMLElement, img: HTMLImageElement, caption: string) => HTMLElement;

/**
 * Holds a text box whose text reaches an agent with its files: any file pasted or dropped on it is taken into store (text pasted with a file still goes in the box). Under the box, a strip (.kit-attach, data-attach=key) shows each: an image (PNG, JPEG, GIF or WebP by its type) as a thumbnail (.kit-attach-item, passed through o.zoom when given), any other file as a chip with its name (.kit-attach-chip), each with a × (.kit-attach-x) that removes it. The box is outlined (.kit-attach-drop) while a file is dragged over it. Every strip drawn for key is redrawn when the files change. Returns the holder (.kit-draft-box) with the box, the strip and the refusal line (.kit-attach-why, see attachWhy).
 */
export function attachBox(box: HTMLTextAreaElement, store: AttachStore, key: string, o?: { zoom?: AttachZoom }): HTMLElement;

/** Draws a draft's files into its strip, hidden while there are none. */
export function drawAttachments(strip: HTMLElement, store: AttachStore, o?: { zoom?: AttachZoom }): void;

/** Says why under every box drawn for key (an upload was refused, as uploadAttachments throws it), or clears it with ''. */
export function attachWhy(key: string, text: string): void;

/** Posts each file to url in order (POST url?name=<its name>, with &shot=1 for an image when asShots, the default) and returns the paths serve gave them; throws "<name> not saved: <serve's reason>" when one is refused. pageserve.SaveUpload is the server's side. */
export function uploadAttachments(
  fetchFn: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
  url: string,
  files: AttachedFile[],
  asShots?: boolean,
): Promise<string[]>;

export interface SendBarOptions {
  /** Where the page stands: "1 of 2 answered". */
  count: string;
  /** How many go on Send; none leaves both off. Discard's question names it too. */
  sends: number;
  hint: string;
  /** Discard drafts, once its question ("Discard 3 drafts?", in the kit's confirm sheet) is answered with Discard. */
  discard(): void;
  send(): void;
  /** Buttons before Send. */
  extra?: Button[];
}

/** sendBar's question before the drafts go ("Discard 3 drafts?"): discard runs only once it is answered with Discard. ask is the kit's confirm (another in tests). */
export function askDiscard(o: Pick<SendBarOptions, 'sends' | 'discard'>, ask?: (o: Parameters<typeof confirm>[0]) => unknown): unknown;

/** The bar at the foot of a page of drafts; place it with frame's foot, which locks it to the centre's bottom edge. Discard drafts stands apart from Send, after the count. */
export function sendBar(o: SendBarOptions): HTMLElement;

// ---- draftlist.js

export interface DraftListItem {
  id: string;
  /** The item the draft is on, drawn as given. */
  quote: string;
  /** The draft's words. */
  text: string;
  /** A line under the words. */
  meta?: string;
}

export interface DraftCallbacks {
  /** Hears the new words on blur or Enter, when they changed. The row already shows them, so it needn't redraw. */
  onEdit?(id: string, text: string): void;
  /** Hears Discard. Unsaved words go with the draft. The tool removes the row. */
  onDelete?(id: string): void;
  /** Hears a press on the row, or the focus moving into its box: show the item. The row marks itself, so it needn't redraw. */
  onSelect?(id: string): void;
}

/** The words of one draft last saved (draftRow's). changed says whether what the box shows is new, and counts it as saved; arrive takes the tool's words and returns what the box should show: them, or the reader's own while those are unsaved. */
export function draftWords(text: string): { saved(): string; changed(shown: string): boolean; arrive(next: string, shown: string): string };

/** One draft's row, an <li>: its quote, its words in a box, Edit and Discard. Edit focuses the box with the caret at the end and marks the row `editing` while it has the focus; Escape in the box puts back the words last saved and saves nothing. */
export function draftRow(o: DraftCallbacks & { draft: DraftListItem; on?: boolean }): HTMLElement;

export interface DraftList {
  el: HTMLElement;
  /** Draws again, at any moment. A row whose draft id is still there stays the same element, with its focus, caret and unsaved words; only what changed is updated. New words from the tool replace a box's only when it has nothing unsaved. A draft no longer given goes, unsaved words with it. */
  redraw(o: { drafts: DraftListItem[]; selected?: string }): void;
}

/** The drafts list, for a tab of the right column. The tool stores the drafts. Put el in the page once and call redraw on updates: taking el out of the page takes the focus from its box. */
export function draftList(o: DraftCallbacks & { drafts: DraftListItem[]; empty: string; selected?: string }): DraftList;

// ---- elsewhere.js

/** The call to make whenever the bar's "also open" list may have changed. Each runs read() for the items and sets the bar only when they changed (their onClick aside), so an open list stays open. A call during a read reads once more after it, never twice at once; a failed read leaves the list as it was. */
export function keepElsewhere(bar: Pick<BarHandle, 'setElsewhere'>, read: () => Promise<ElsewhereItem[]> | ElsewhereItem[]): () => Promise<void>;

// ---- frontpage.js

/** A value to filter by, with how many it holds. */
export interface FilterItem {
  value: string;
  label: string;
  /** How many it holds; left out, no number is drawn (and filterRow's All has one only when an item does). */
  count?: number;
  /** statusPills: shown though it has no count (Turned on), where a pill with none is hidden unless chosen. */
  always?: boolean;
  /** filterRow: rows nested under this one (a repo's folders), each drawn indented (li.kit-sub) right after it, only while it or one of them is chosen. A press on one calls onToggle with its value. Not counted in All. One level only: a sub-item's own subs are ignored. */
  subs?: FilterItem[];
}

/** A section of the left column: All with the total of the top items, then one row per item with its count, each followed by its subs while it or one of them is chosen. Several can be chosen; All is on when none is. onToggle hears the value pressed, '' for All. */
export function filterRow(o: { label: string; items: FilterItem[]; chosen: string[]; onToggle(value: string): void }): HTMLElement;

/** The status pills, drawn in the stage track's joined bar (nav.kit-stages holding span.kit-stages-bar), each count after a dot in its span.kit-pill-n: Open · 8. A pill with no count is hidden unless chosen or always is set. A chosen one is tinted with the signal's edge (nav.kit-stages[data-filters]), not filled as a track's current stage is. The value '' is the tool's All, on when none is chosen. onToggle hears the value pressed. */
export function statusPills(o: { pills: FilterItem[]; chosen: string[]; onToggle(value: string): void; label?: string }): HTMLElement;

/** Appends a compact filter menu to a statusPills row in the band's under. Lists only real choices: a choice with value '' is dropped (no All item); with nothing chosen (the default, '' or null) the button reads label alone. A nonempty value tints the button as a chosen pill, reads the choice alone (its accessible name and title are “label: choice”) and shows a × (button.kit-pick-x, “Clear label”) that clears it: onPick hears ''. The button is as wide as the longest of the label and the choices, at most 12 characters, whatever is chosen; a longer reading ends in an ellipsis. Returns the mounted pickField; set updates it quietly. */
export function statusPick(row: HTMLElement, o: { label: string; choices: PickChoice[]; value?: string; onPick?(value: string): void; search?: string }): PickField;

/** An order a sort switch offers. */
export interface SortOrder {
  value: string;
  /** The chip's words. */
  label: string;
}

/** The line over a list that orders it (div.kit-sort): a muted span.kit-sort-label reading label (default sort), then one button.kit-chip per order, the chosen one on with aria-pressed="true". onPick hears the order pressed; the caller keeps it (with remembered) and redraws. Placed directly over its list, never in the left column; a list whose page has a band passes the band to sortedList, which puts its switch in the band's sort place. When the press had the focus in the switch and onPick redraws it at once, the new switch's chosen chip gets the focus. */
export function sortSwitch(o: { orders: SortOrder[]; chosen: string; onPick(value: string): void; label?: string }): HTMLElement;

/** An order a sorted list offers: a sort switch's chip, and how it compares two items (as Array.prototype.sort's). */
export interface SortedOrder<T> extends SortOrder {
  compare(a: T, b: T): number;
}

export interface SortedList<T> {
  /** div.kit-sorted: the sort switch (none when given a band), then one section.kit-card, or with groups one section.kit-card.kit-group per group that has rows. */
  el: HTMLElement;
  /** Redraw with new items, in the order chosen; groups, when given (and the list has no groupings), replaces the grouping (another grouping draws its own kept order). With no groups it keeps the current grouping: a grouped list stays grouped. A page that wants the plain list again builds a new sortedList. */
  set(items: T[], groups?: SortedGroups<T>): void;
  /** With pick.onDemand (SortedPick), shows the tick boxes and the band's picked actions (true) or takes them away and clears the selection (false), redrawing in place; the page's own control (its Pick… and Done) calls it. A no-op when it is already so, and on a list whose pick is not on demand or that has no pick. */
  picking(on: boolean): void;
}

/** One group an item is in: its key (kept in the groups' order and its fold) and the words its heading shows. */
export interface SortedGroup {
  key: string;
  label: string;
}

/**
 * sortedList's groups: rows grouped into cards that fold and move, sorted inside each by the chosen order.
 * Each heading (div.kit-group-line) holds the grip, a rowMenu (div.kit-row-menu.kit-group-grip-menu) whose button is button.kit-group-grip (⠿, aria-label `Move <label>`, draggable: drop it on another group, on its upper or lower half, to put it before or after that group; pressed, it opens Move up, Move down, Move to top and Reset order, data-action up, down, top, reset), then button.kit-label.kit-group-head (the fold, aria-expanded, reading `label · n`, or label alone for a key in uncounted). Without menu the group has no ⋯ of its own. With menu (a grouping giving the page's own items) the grip is instead a drag-only span.kit-group-grip (⠿, draggable, title "Drag to move", aria-hidden) and the heading ends, after the fold, with a rowMenu whose button is button.kit-row-more.kit-group-more (⋯, aria-label `More for <label>`): the same four Move items, a line ({ separator: true }), then menu(key, rows) in order. A move or a drop redraws in the new order and keeps it under <listname>.order.<name> as a JSON array of keys (removed when it equals the default); Reset order removes it. A group with no rows is hidden and keeps its place; a move goes past it.
 * The order drawn: the kept one, with keys that no longer exist left out (a key exists while order names it or an item has it); they are left out only when drawing, and a move keeps every kept key a filter hides in its kept place (right after the kept key before it that is shown, else right before the one after it); then each key of order missing from it, right after the key before it in order; then the rest A to Z by label. With nothing kept, order, then the rest A to Z.
 * Folds are kept under <listname>.folded.<key> ('1' folded, '' open); a key in folded starts folded while nothing is kept. Every heading and row is drawn alike: no edge or colour of its own.
 */
export interface SortedGroups<T> {
  /** The grouping's name: its order is kept under <listname>.order.<name>. */
  name: string;
  /** The group an item is in. */
  key(item: T): SortedGroup;
  /** The default order of the keys; keys it doesn't name follow, A to Z. */
  order: string[];
  /** Keys whose heading shows no count. */
  uncounted?: string[];
  /** Keys that start folded while no fold is kept for them. */
  folded?: string[];
  /** The page's own items for a group, given its key and the items in it (rows in the chosen order). With it, each heading's ⠿ is only dragged and a ⋯ at the heading's end holds Move up, Move down, Move to top and Reset order, a line, then these items in order; without it, the ⠿ opens the Move items and there is no ⋯. Called on every draw. */
  menu?(key: string, rows: T[]): RowMenuItem[];
  /** One button at a group's heading's end, before its ⋯ (New work): a Button, or a node of the page's (a comboButton); null for none. */
  action?(key: string, rows: T[]): Button | Node | null;
}

/**
 * sortedList's pick: tick boxes bound to a selection store. Each row (the element row(item) returns) gets class kit-pickrow, class sel while ticked, and starts with span.kit-box (role="checkbox", aria-checked "true" or "false"); each group's heading gets a span.kit-box between its grip and its fold, and with no groups the card opens with div.kit-group-line holding the box and then title's heading, if any. A head's box reads "true" when every row under it is ticked, "mixed" when only some are, else "false", and a press ticks every row under it, or unticks them all when all are (a folded group's too). A press on a box goes no further: it neither opens a row nor folds a group. Shift-click on a row's box sets the rows showing from the store's anchor to it (Selection.range; a folded group's rows are left out), a plain press toggles it. Ticks are kept by id across presses and set, and after each draw an id no item drawn has (gone from set's items, or filtered out by the page) is deselected. actions (SortedPickAction) puts the actions for the ticked rows in the list's band; without them, or without a band, the kit adds no actions.
 */
export interface SortedPick<T> {
  /** The store the boxes read and write (createSelection); the page keeps it, and its changes from anywhere repaint the boxes. */
  selection: Selection;
  /** The item's id in the store. */
  id(item: T): string;
  /** The actions for the ticked rows, in order: with a band, each is a fold entry at the end of its title line (band.setPicked, at: 'end'), a button.kit-btn (danger, else fill when asked) with data-action, and on a phone its item first in the band's ⋯. Each reads `<label> (n)`, with … after a danger one or one with asks, n the ticked rows showing (after the page's filters, and not in a folded group), and is disabled at 0; the labels follow every tick, set and group fold. */
  actions?: SortedPickAction<T>[];
  /** What a row is, for a danger action's sheet: one word given ('session', plural with s), or [one, many]. Default 'item'. */
  noun?: string | [string, string];
  /** The actions as one band control instead of a button each, for actions too rare to keep a button: one fold entry at the end of the band's title line, div.kit-row-menu holding a filled button.kit-btn.fill reading `<n> picked ▾` (n the ticked rows showing; aria-haspopup menu) whose menu (div.kit-row-pop) lists each action as a menuitem reading `<label> (count)`, with no … after a danger one or one with asks, its detail as a muted line under it (span.kit-row-detail), disabled at 0, a danger one red (danger). A press runs it as its button would (a danger one asks first in the kit's confirm sheet). On a phone each action is its own item in the band's ⋯ instead. The button and its menu are kept and changed in place as the ticks change. Left out, one button per action, as before. */
  actionsMenu?: boolean;
  /** Boxes only while picking: the list (div.kit-sorted.kit-pick-ondemand) draws as a list with no pick (no span.kit-box, no kit-pickrow, no head line of its own, no picked actions in the band) until the page calls the returned list's picking(true); then it draws exactly as a pick list does, with kit-picking on div.kit-sorted, and nothing moves: its rows (ul.kit-group-rows), a columns header and each head keep a 22px left gutter at all times, picking or not (the 14px box and 8px before the text), and each row's box, the header's and each head's are drawn in it only while picking (a group's left of its grip), so no row's content and no heading moves; a ticked row's tint runs across the gutter and the card's padding. A row's box sits over the row and takes the click even over a link stretched across the whole row. picking(false) takes the boxes and actions away and clears the selection, with nothing moving either. A tick set from outside while not picking is kept, and counted once picking. Left out, the boxes always show, as before. */
  onDemand?: boolean;
}

/** One of sortedList's pick actions. A press runs run(ids) with the ids ticked and showing. A danger one asks first in the kit's confirm sheet, titled `<label> <n> <noun>?` with a trailing " picked" dropped from label (Remove picked asks "Remove 3 sessions?"), its action reading `<label> <n> <noun>`, its body confirm(ids) when given; the action runs run on the ids it named that are still ticked and showing, and Cancel runs nothing. A run that returns a promise holds the sheet open until it settles; a rejection shows its reason there. */
export interface SortedPickAction<T = unknown> {
  /** The words before the count: Remove picked. */
  label: string;
  /** data-action on its button and its ⋯ item. */
  action?: string;
  run(ids: string[]): void | Promise<unknown>;
  danger?: boolean;
  /** The page asks before acting (its own sheet or question, as Park… or Move… do): the label reads `<label> (n)…`. A danger action reads so already; asks changes nothing else (no kit sheet, no danger look). */
  asks?: boolean;
  /** The main action, drawn filled (a danger one is never filled). */
  fill?: boolean;
  /** A danger action's sheet body: what it does to these rows. */
  confirm?(ids: string[]): string | Node;
  /** One line on what it does, under its item in a menu: the band's ⋯ on a phone, or the actions' menu (SortedPick.actionsMenu). */
  detail?: string;
  /** Which rows the action is for (Restore picked: the stopped ones). Given, its count, its enabled state, the ids run gets and those a danger sheet names cover only the ticked rows showing whose item it is true for; left out, every ticked row showing. */
  applies?(item: T): boolean;
}

/** A press on a pick action for the ids mine() gives: a danger one asks first ("Remove 3 sessions?", one or many after the count) and runs only once answered, on the ids it named that mine() still gives. ask is the kit's confirm (another in tests). */
export function pressPicked(a: Pick<SortedPickAction, 'label' | 'danger' | 'confirm' | 'run'>, o: { mine(): string[]; one: string; many: string; ask?: (o: Omit<Parameters<typeof confirm>[0], 'run'> & { run(): void | Promise<unknown> }) => unknown }): void | Promise<unknown>;

/**
 * One grouping a sorted list offers on its group switch: a chip reading label, and the groups it draws (SortedGroups), or null for one card of every row.
 * Each grouping's groups keep their own order and folds under their own name, so switching back keeps the reader's arrangement.
 */
export interface SortedGrouping<T> {
  value: string;
  /** The chip's words. */
  label: string;
  groups: SortedGroups<T> | null;
}

/**
 * One column of a sortedList with columns. Given columns, row(item)'s children are its cells, one per column in order (the pick box is none). The list (div.kit-sorted, with kit-cols-list and --cols) is one grid of the columns, and every card, its rows, the header and each row take its columns as a subgrid, so the cells line up across every group whatever their widths (an auto column is as wide as its widest cell in any group); the list caps at 1100px in place of each card. Each list of rows (each group's, or the card's) is ul.kit-group-rows.kit-cols (role table, aria-label the group's label) whose first li is the header (li.kit-cols-head, role row, with kit-cols-pick when the list has pick), each column's header a span.kit-col-head (role columnheader, data-col); every row is li.kit-cols-row (role row) and each cell gets role cell, data-col (its column's key) and, but in the first column and a column with no label, data-label. With pick, the row's box goes in span.kit-cols-box (role cell) out of the columns, and the header starts with an empty span.kit-cols-box (role columnheader, aria-label Picked).
 * A column whose sort names an order heads with button.kit-col-sort inside its header (aria-pressed, .on while that order is chosen, title `Sort by <label>`): a press is the same choice as the sort switch in the band's sort place (remembered, the switch and the band's picker following), and a press that had the focus leaves it on the same header. The band stays where the sort lives.
 * On a phone (640px or less) the header hides and each row folds to one line per cell, its data-label before it in the muted colour: the first column is the row's title and reads alone. The pick boxes and the band's actions are sortedList's own, unchanged. No rows: no header, the empty line as before.
 */
export interface SortedColumn {
  /** Names the column: data-col on its header and its cells. */
  key: string;
  /** Its header's words, and each cell's label on a phone; '' for none (an actions column). */
  label: string;
  /** Its width in the grid: a number is px, a string any CSS track (1.2fr, auto, 196px). Default minmax(0, 1fr). */
  width?: number | string;
  /** The value of one of orders: the header is a button that chooses it. Left out (or naming no order), the header is only words. */
  sort?: string;
}

/** One list in the order chosen on its sort switch (div.kit-sorted): the switch, then one section.kit-card holding ul.kit-group-rows with row(item) for each item in that order, or p.kit-empty reading empty when there are none. With groups (SortedGroups), the switch is followed instead by one folding section.kit-card.kit-group per group that has rows, each with its ul.kit-group-rows in the chosen order, and title is not drawn; with no items, the one card with the empty line. Without groups it draws exactly as before. The choice is remembered under <name>.sort; with none, or one no order has, the first order. A press re-sorts and redraws in place; the items given are not reordered. label replaces the switch's sort. title, when given, opens the card with div.kit-label.kit-group-head reading title(n) for the n rows shown, redrawn on every press and set (it doesn't fold). After a press with the focus in the switch, the chosen chip has it. band, a band's handle, puts the switch in the band's sort place (band.setSort) instead of over the cards, so el holds the cards alone: a div.kit-band-sort holding the switch and a compact pickField (labelled label, default sort, displaying “sort: recent” for recent) that takes the switch's place on a phone (640 wide or less); a pick on either re-sorts, and the picker stays in place, keeping the focus. pick (SortedPick) adds tick boxes; without it nothing changes. groupings (SortedGrouping, at least one) puts a group switch (sortSwitch labelled group, one chip per grouping) before the sort switch: over the cards, or given a band in its sort place, which is then div.kit-band-sorts holding div.kit-band-sort.kit-band-group (the group chips and their own compact pickField, labelled group, for a phone) and then the sort's div.kit-band-sort. A press on either regroups in place as set(items, groups) does, keeping the sort and the ticks; while the grouping chosen has groups the sort switch and its picker are labelled "sort in groups", otherwise label (default sort). The choice is remembered under <name>.group; with none, or one no grouping has, the first grouping. With groupings, groups is ignored, in the call and in set: the page passes groups only inside a grouping. Without groupings nothing changes. columns (SortedColumn, as kempt's Versions lists its entries) lays every row's cells on shared columns; without it nothing changes. note is a muted line (p.kit-meta) right under the card's title. With one order no sort switch is drawn, over the cards or in the band (band.setSort is not called). */
export function sortedList<T>(o: { name: string; orders: SortedOrder<T>[]; items: T[]; row(item: T): HTMLElement; empty: string; label?: string; title?(n: number): string; note?: string; groups?: SortedGroups<T>; band?: BandHandle; pick?: SortedPick<T>; groupings?: SortedGrouping<T>[]; columns?: SortedColumn[] }): SortedList<T>;

export interface ListGroup {
  key: string;
  title: string;
  /** The group's rows, each an <li>. */
  rows: HTMLElement[];
  /** The line shown when it has no rows. */
  empty: string;
  /** The edge of a group that needs you. */
  edge?: 'signal' | 'agent' | 'wait';
}

/** Named groups of rows, each a card that folds in place. folded holds the keys that start folded; onFold hears each press with the key and whether it is now folded. The tool decides which groups to pass, and keeps what it hears for its next draw. */
export function groupList(o: { groups: ListGroup[]; folded: string[]; onFold(key: string, folded: boolean): void }): HTMLElement;

/** An item of a row's menu that runs: a menuitem button. action and walk become data-action and data-walk, so a caller keeps its hooks; danger reads it in the danger colour; disabled greys it out and it never runs. */
export interface RowMenuButton {
  label: string;
  /** A muted line under the label (.kit-row-detail); a menu holding any caps its width so the lines wrap. */
  detail?: string;
  /** Runs once the menu has closed. */
  run(): void;
  danger?: boolean;
  disabled?: boolean;
  action?: string;
  walk?: string;
}

/** An item of a row's menu that goes somewhere: a menuitem link (<a href>), keeping action and walk as data-action and data-walk. run, when given, runs once the menu has closed. */
export interface RowMenuLink {
  label: string;
  href: string;
  /** A muted line under the label (.kit-row-detail), as on a button. */
  detail?: string;
  run?(): void;
  danger?: boolean;
  action?: string;
  walk?: string;
  /** The link's target (_top opens it in the top window, out of a frame). */
  target?: string;
  /** The page you are on: the link carries aria-current="page". */
  current?: boolean;
}

/** A line between a row menu's items (<hr role="separator">). */
export interface RowMenuSeparator {
  separator: true;
}

/** A heading over the row menu's items after it (<div class="kit-row-head" role="presentation">): a small muted label, not a menuitem, never focused; a press on it leaves the menu open. */
export interface RowMenuHeading {
  heading: string;
}

/** An item of a row's menu: a button, a link, a separator or a heading. */
export type RowMenuItem = RowMenuButton | RowMenuLink | RowMenuSeparator | RowMenuHeading;

/** A row's ⋯ button and its menu (.kit-row-menu): a press opens it, and a press on an item, outside it or Esc closes it; a press on a disabled item or a heading leaves it open. An item's detail is a muted line under its label, and a menu holding any caps its width (min(340px, 100vw - 16px)) so the lines wrap. The menu (.kit-row-pop, hidden while closed) stays inside the wrapper in the page's markup and shows in the top layer (the popover attribute), placed from the ⋯ button by placePop: on the button's right edge 4px below it, on its left edge when the right would run past the window, above it when there is more room above, never taller than the room (it scrolls inside itself), and kept at the button while the page scrolls or the window is resized. Opening or closing it moves nothing: the page grows no longer and does not scroll. It draws above everything in the page, a sheet included; a walk's ring and note (spotlight) and the tour stay above it. Its width is what it had inside the wrapper (140px at least, no wider than the wrapper unless a word needs it). rowMenu sets top, left, right, bottom, width, max-width and max-height on the menu's own style, so a page's CSS for those on .kit-row-pop no longer places or sizes it; min-width still applies. One is open on the page at a time: opening another closes it. label is the button's aria-label; onMenu hears it open and close. open draws it already open, as the one open menu on the page (closing any other), without scrolling it into view or taking focus, for a caller that redraws its rows and keeps which menu is open from onMenu; onMenu does not hear that opening, only the closing. A menu drawn open before it is in the page has hidden off at once and shows at its button once it is in the page, before the page is next drawn; a focus the caller gives one of its items as soon as the row is in (a queued microtask) lands. An open menu taken off the page and not put back in the same change closes without telling onMenu. buttonClass replaces kit-row-more on the ⋯ button (kit-ctl for a header's bordered look). With one item (headings and lines aside) a ⋯ would hide a single thing, so rowMenu draws that item as its button instead: div.kit-row-menu holding button.kit-btn (danger and disabled as the item is, data-action and data-walk kept; a.kit-btn for an item with href) whose press runs it, with no ⋯ and no menu (label, onMenu, open and buttonClass then do nothing); its detail becomes the button's title and its accessible description (aria-describedby names a hidden span.kit-row-detail after it). keepMenu draws the ⋯ even for one item. */
export function rowMenu(o: { label: string; items: RowMenuItem[]; onMenu?(open: boolean): void; open?: boolean; buttonClass?: string; keepMenu?: boolean; align?: 'left' }): HTMLElement;

/** A row's actions in fixed columns (div.kit-row-slots): one span.kit-slot per slot, in order, each widths[i] wide (a number is px, a string any CSS width; 96px when left out), 8px apart, what it holds filling it (a kit-btn, a comboButton, a pickField). A slot given null stays empty and keeps its width, so the buttons line up across rows and don't move when a row's state changes. On a phone (640px or less) the first slot takes its own line and the rest share the next while their buttons fit whole, each at least its button's width, wrapping onto more lines when they don't; an empty slot takes no room. The widths ride on the element as --row-slots (and --row-slots-rest, the slots after the first). Put the main action first, the danger action last; fill the main one only on a row that needs the reader. */
export function rowSlots(slots: Array<Node | null>, widths?: Array<number | string>): HTMLElement;

/** One way of a comboButton: a rowMenu item, usually { label, run, danger? }. */
export type ComboWay = RowMenuItem;

/** One action done in more than one way (div.kit-combo): the main button.kit-btn reading label (fill or danger), whose press runs run, joined to a button.kit-btn.kit-combo-more reading ▾ (aria-label `More ways: <label>`) that opens the kit's row menu (.kit-row-pop, as rowMenu's: placed by placePop so it stays on screen, closed by a press on an entry, outside it or Esc) listing more, whatever its length; a press on an entry closes the menu, then runs it. The wrapper is also .kit-row-menu. With more empty it is the main button alone, with no ▾. title and data are the main button's (Button's); disabled turns off both. */
export function comboButton(o: { label: string; fill?: boolean; danger?: boolean; run(): void; more?: ComboWay[]; title?: string; data?: Record<string, string>; disabled?: boolean }): HTMLElement;

// ---- approve.js

/** Why an approve is held: the agent's working line on the reader's note ('' for none). */
export interface ApproveHeld { line: string }

export interface ApproveButton {
  /** div.kit-approve: the button, and while held the line under it. */
  el: HTMLElement;
  /** null makes it live and removes the line; { line } holds it. */
  set(held: ApproveHeld | null): void;
}

/** The one approve control (Approve, Confirm, Looks right, Sign off and the like): button.kit-btn.fill reading label, whose press runs run, in div.kit-approve. Held (while a note of the reader's on its thing is with the agent, msgstate's holds) it is disabled and aria-disabled, greyed by .kit-btn:disabled, and p.kit-msg-line under it reads "working: <line>" ("working" when line is empty). box is the note box beside it, which the tool places and which stays usable: run hears its trimmed text ('' when there is none), and the tool empties it once the send succeeded. Without box, run hears nothing. */
export function approveButton(o: { label: string; run(text: string): void; held?: ApproveHeld | null; box: DraftBox }): ApproveButton;
export function approveButton(o: { label: string; run(): void; held?: ApproveHeld | null }): ApproveButton;

// ---- answers.js

/** One answer: a Button whose run hears the box's words. fill is the caller's: the recommended or main one, the only filled one. */
export type Answer = Omit<Button, 'run'> & {
  /** Hears the box's trimmed text, '' when there is none. */
  run?(text: string): void;
};

/** A box and its answers (div.kit-answers): box.el, then one row (div.kit-btns) of the answers under it. What is written goes with whichever is pressed. A press leaves the words in the box: the caller empties it once the send succeeded (createDrafts' take(key)), so a refused send keeps them. Every answer stands in the row, Skip and To Later too; none asks for words. */
export function answerBar(o: { box: DraftBox; answers: Answer[] }): HTMLElement;

// ---- needs.js

/** One thing that needs the reader. */
export interface NeedsItem {
  id: string;
  label: string;
  /** A second line in the menu. */
  detail?: string;
  /** The agent is working on a note of the reader's on it (msgstate's holds): the pill and nextLine leave it out until it clears. */
  withAgent?: boolean;
}

export interface NeedsPill {
  el: HTMLButtonElement;
  /** The list now. Items that haven't changed (withAgent included) leave an open menu and its rows alone. */
  set(items: NeedsItem[]): void;
  /** Closes the menu. A page that takes el out for good calls this. */
  close(): void;
}

/** The count of what needs the reader, as a button: one item opens on a press, several open a menu naming each in the order given, none hides it. Items withAgent are left out of the count and the menu. open hears the item's id. */
export function needsPill(o: { items: NeedsItem[]; open(id: string): void }): NeedsPill;

/** The line after an answer: how many are left and a button naming next, which calls open. Given items (the pill's list), it counts left itself, leaving out items withAgent, and a next withAgent gives way to the first item left; left is then ignored. With none left it says so, with no button. It never moves the page. */
export function nextLine(o: { left?: number; items?: NeedsItem[]; next?: NeedsItem | null; open(id: string): void; done?: string }): HTMLElement;

/** Shows el with its answer control on screen: the element marked data-answer, else a text box in it. A card in the middle column stops 24px under the band, where the first card stands. On an el too tall for the screen the control wins. A text box is focused. */
export function arrive(el: Element): void;

// ---- prose.js

/** A heading's id: its text, lower case, words joined by hyphens, markup and entities dropped. */
export function slug(text: string): string;

export interface RenderMarkdownOptions {
  /** `## ` and `### ` headings get ids from their text (slug). Default true; false for text drawn more than once on a page (a card's). */
  headingIds?: boolean;
}

/** Whether an address an agent wrote may be a link: http(s) or a #fragment, never a script. renderMarkdown's links and decision's evidence go by it. */
export function safeHref(href: string): boolean;

/** GitHub-flavoured markdown as HTML, safe to set as innerHTML: raw HTML comes out as text, a link goes only to http(s) or a #fragment, a mermaid fence is left as <pre class="mermaid"> for the page's renderer, and a leading header block (front matter) is not drawn. marked is vendored at /_kit/vendor/marked.esm.js. */
export function renderMarkdown(src: string, o?: RenderMarkdownOptions): string;

// ---- decision.js

/** Card text: a string is markdown (renderMarkdown, no heading ids); a Node is drawn as it is, so a caller keeps plain text. */
export type CardText = string | Node;

/** One evidence entry: what it shows and where it comes from. */
export interface EvidenceEntry {
  text: string;
  /** The run, job, file, resource or bill line it names, drawn by sourceLine: each web address in it is its own short link. */
  source?: string;
  /** Where source's words link to, when they aren't an address themselves: only http(s) or a #fragment; any other url is ignored. With no source, the link reads as url's short label. */
  url?: string;
  /** A command's output, folded under the entry. */
  output?: string;
}

export interface EvidenceListOptions {
  /** Draws a run of a source's words as the caller's own Node (a file it can open); null leaves it a span. Passed to sourceLine as word. */
  source?(words: string): Node | null;
}

/** Each entry's text, then its sourceLine under it, then its output folded. null for none. */
export function evidenceList(entries: EvidenceEntry[] | null | undefined, o?: EvidenceListOptions): HTMLUListElement | null;

/** A tag on a source line: the cases in ok, the assumed mark in signal. */
export interface SourceTag {
  text: string;
  tone: 'ok' | 'signal';
}

export interface SourceLineOptions {
  /** Drawn first, in order, as span.kit-tag.<tone>. */
  tags?: SourceTag[];
  /** May draw a run of words (the text between addresses) as the caller's own Node; null leaves it a span. */
  word?(words: string): Node | null;
  /** A link for the whole source: http(s) or a #fragment makes the words one link there (or, with no source, url's short label); any other url is ignored. */
  url?: string;
}

/**
 * One source on a line under the text it backs (div.kit-source-line): the tags,
 * then the source cut in order into links and words. Each http(s) address, less
 * a trailing , ; . ) ], is a link reading "host · last path segment" (the host
 * alone with no path), its full address the title, opening in a new tab; each
 * run of words between, trimmed of , ; and spaces, is a span or o.word's Node.
 * It wraps anywhere rather than spill. null with neither a source nor a tag.
 */
export function sourceLine(source: string | null | undefined, o?: SourceLineOptions): HTMLDivElement | null;

export interface OptionValue {
  id: string;
  title: string;
  /** Folded under What it includes. */
  includes?: CardText;
  /** Under Also needs. */
  pullsIn?: CardText;
  recommended?: boolean;
  chosen?: boolean;
  /** Was the reader's choice before the card was reopened. */
  was?: boolean;
  /** The reader's pick, not sent yet. */
  picked?: boolean;
  /** The caller's visual (a mockup frame, a diagram, a table), under the head. */
  visual?: Node | Node[] | null;
  /** Buttons, or a Node drawn as it is (fields and buttons of the caller's). */
  actions?: Button[] | Node | null;
  /** No actions. */
  readOnly?: boolean;
}

/** One option: id, title and pills, the visual, Also needs, What it includes (folded), then its actions. */
export function optionBlock(o: OptionValue): HTMLElement;

export interface CallValue {
  /** Heads the row, when given (the call's question or name); read-only, a reversed one says so beside it. */
  name?: Node | string;
  took: CardText;
  instead: CardText;
  why: CardText;
  reversed?: boolean;
  /** A Reverse button (Reversed and off once reversed); none without it. */
  onReverse?: (text?: string) => void;
  /** More buttons after Reverse, in its row. */
  actions?: (Button | Answer)[];
  /** The box over the buttons (createDrafts().box()): Reverse and the others hear its trimmed text, as answerBar's answers do. */
  box?: DraftBox;
  /** Listed unfolded between the facts and the buttons. */
  evidence?: EvidenceEntry[];
  /** As evidenceList's source. */
  source?(source: string): Node | null;
  /** No buttons. */
  readOnly?: boolean;
}

/** One of the agent's calls: Took, Instead of and Why, its evidence, then Reverse and the caller's buttons. Listed on a decision card it has the agent's rule at its left; alone (a call's own card) it has none. */
export function callRow(o: CallValue): HTMLElement;

export interface DecisionHead {
  /** The crumb: the card's id or where it is. */
  crumb?: Node | string | (Node | string)[];
  /** A string is a grey pill; a Node (the caller's pill, in its tone) is drawn as it is. */
  state?: Node | string | null;
  /** After the state on the header's line. */
  after?: (Node | null)[];
  /** The card's key, at the header's end. */
  key?: string;
}

export interface DecisionCardOptions {
  /** The card is section#card-<id>[data-card=<id>]. */
  id?: string;
  /** Its left edge: signal while it needs the reader, agent while it is the agent's. */
  edge?: 'signal' | 'agent' | 'wait' | '';
  /** More classes on the card. */
  class?: string;
  head?: DecisionHead;
  /** One sentence ending in a question mark, the card's title. */
  question?: Node | string;
  /** Above the example (a test under way, and what it waits on). */
  lead?: (Node | null | false | undefined)[];
  /** The problem, with its example, in plain words. */
  example?: CardText;
  /** Between the example and the options: reopened, with the agent, waiting, a revision line. */
  notes?: (Node | null | false | undefined)[];
  /** Each drawn with optionBlock (readOnly carried down), or a Node as it is. None leaves the options out. */
  options?: (OptionValue | Node)[];
  /** Under the options: the caller's choose bar (an answerBar: the box, then Choose A, Choose B). */
  bar?: Node | null;
  /** Under the options: one dated line per later post of the card (pull request opened, merged, verified). */
  since?: { at: string; text: string }[];
  /** Option <option> · why, with the recommendation's own evidence listed under it, unfolded. */
  recommendation?: { option: string; why?: CardText; evidence?: EvidenceEntry[] } | null;
  /** What happens next: what the reader sees after choosing, and how it is proved. */
  next?: CardText;
  /** The agent's calls on this card, each a callRow. */
  calls?: CallValue[];
  /** The card's evidence, folded last with its count. */
  evidence?: EvidenceEntry[];
  /** As evidenceList's source. */
  source?(source: string): Node | null;
  /** After the evidence: depends-on lines, the reader's note. */
  after?: (Node | null | false | undefined)[];
  /** The questions row: buttons, or a Node. */
  questions?: Button[] | Node | null;
  /** Last: a waiting line, a note box. */
  foot?: (Node | null | false | undefined)[];
  /** Leaves out the bar, the questions, foot and every button: the card as a record. */
  readOnly?: boolean;
}

/** A decision card: header and question; lead, example, notes; options and bar; Since then; recommendation; what happens next; calls; evidence folded; after, questions, foot. The caller passes every pill, note and press: the card knows no tool's states. */
export function decisionCard(o: DecisionCardOptions): HTMLElement;

// ---- record.js

/** Text split into plain runs and the ids in known, each its own piece. An id is capitals then digits (DCSN1, F2, F-002). */
export function idPieces(text: string, known: Set<string>): (string | { id: string })[];

/** Makes each id in known a link in root's text, outside code, pre, links and a card's header: link(id) draws it, by default <a class="kit-ref" href="#id">. */
export function linkIds(root: Element, known: Set<string>, link?: (id: string) => Node): void;

/** One searchable part of a record: a section of a tab, and its text. */
export interface RecordEntry {
  tab: string;
  id: string;
  label: string;
  text: string;
}

export interface RecordHit {
  tab: string;
  id: string;
  label: string;
  /** The words around the first match, with … where cut. */
  snippet: string;
}

/** The entries holding q (any case); nothing for an empty q. */
export function searchHits(entries: RecordEntry[], q: string, max?: number): RecordHit[];

/** Takes every control out of el: .kit-btns, .kit-note-line, .kit-sendbar, textarea, and whatever more (a selector) names. Returns el. */
export function readOnly<T extends Element>(el: T, more?: string): T;

export interface RecordCardOptions<M extends ThreadMessageValue> {
  /** The card's name for search (data-sec). */
  label: string;
  /** Its one edge in the record; none leaves it without. */
  edge?: 'signal' | 'agent' | 'wait' | '';
  /** Its thread, drawn under its body; none, no thread. */
  messages?: M[];
  /** Draws one message; default threadMessage with attachments and render. */
  message?: (m: M) => Node;
  attachments?: ThreadAttachments<M>;
  render?: ThreadRender<M>;
  /** More to take out, as readOnly's more. */
  more?: string;
}

/** A card as a record shows it: read-only, named for search, with its thread under it. Returns el. */
export function recordCard<T extends HTMLElement, M extends ThreadMessageValue>(el: T, o: RecordCardOptions<M>): T;

/** What a record file carries in <script type="application/json" id=id>, and the file itself as parsed (without the theme the page set), for a Download of it. null on a served page. Read it before anything is drawn. */
export function embeddedData<T = unknown>(id: string): { data: T; self: string } | null;

/** One tab of a record. */
export interface RecordTab {
  id: string;
  label: string;
  /** Shown after the label: "3 files". */
  count?: string;
}

/** A section of a tab, for the index. */
export interface RecordSection {
  id: string;
  label: string;
  depth?: number;
}

export interface RecordPageOptions {
  /** The page's .kit-app, after its bar: the band and the three columns go in it. */
  root: HTMLElement;
  /** The tool's name: each column's fold is remembered under it. */
  name: string;
  tabs: RecordTab[];
  /** Each tab's content, drawn once; every [data-sec] element in it is a part search reads. */
  draw(tab: RecordTab): { el: Node; secs?: RecordSection[] };
  /** The search box's words; false for no search. Default "Search the record". */
  search?: string | false;
  /** Ids turned into links in every tab's text: passing it links ids on every pane. A caller that wants links only on some panes leaves it out and calls linkIds itself on those. */
  known?: Set<string>;
  /** Draws one such link. */
  link?: (id: string) => Node;
  /** Draws the band; find is the search (null with none), select(tab) shows a tab. Default the tabs as a stage track with their counts, then find. */
  band?(o: { tabs: RecordTab[]; open: string; find: HTMLElement | null; select(tab: string): void }): Node;
  /** Draws the index; default the open tab's sections. */
  index?(open: string, selected: string | null): Node | null;
  /** Draws the thread column: the selected card's, else the open tab's. */
  thread?(open: string, selected: string | null): Node | null;
  /** Where a link goes; default a tab by its id, a card (#F2) by card-F2, else the element with that id. */
  target?(hash: string): { tab: string; id: string } | null;
  /** Hears each tab shown, with the element shown in it. */
  onShow?(tab: string, at: string | null): void;
  /** Whether a hashchange is the page's to follow; false ignores it (the address has moved on to another page). Default always. The first draw doesn't ask. */
  route?(): boolean;
  /** Writes the address (#id) for a search hit or a tab pressed. Default history.pushState. */
  go?(hash: string): void;
}

export interface RecordPage {
  band: HTMLElement;
  index: HTMLElement;
  main: HTMLElement;
  thread: HTMLElement;
  find: HTMLElement | null;
  /** Each tab's section.kit-rec-tab, by id. */
  panes: Map<string, HTMLElement>;
  /** Shows a tab, at an element in it (a card-<id> selects that card). */
  show(tab: string, at?: string | null): void;
  open(): string;
  selected(): string | null;
  /** Draws the band, the index and the thread again. */
  redraw(): void;
  /** Lets go of the address, the window and the page's listeners. */
  stop(): void;
}

/** A Record: every card of a piece of work read-only in one page, in tabs with counts, searchable, a link to a card opening its tab with its thread. What each tab holds is the tool's. */
export function recordPage(o: RecordPageOptions): RecordPage;

/** One step of Show me around: the control it outlines (a selector on the real page) and a short note. before() readies the step (opens a pane); false skips it. */
export interface TourStep {
  id: string;
  target: string;
  note: string;
  before?: () => unknown | Promise<unknown>;
}

export interface TourOptions {
  /** The localStorage flag marking it seen, per tool's origin (default kit.tour). */
  seenKey?: string;
  /** How long a step waits for its control before it is skipped, in ms (default 4000). */
  wait?: number;
  /** Runs as it starts: hold what moves under it (a live stream). */
  onStart?: () => void;
  /** Runs as it ends; restore is false when the user's own navigation ended it. */
  onEnd?: (restore: boolean) => void;
}

export interface Tour {
  steps: TourStep[];
  /** Shows it now: an overlay outlines each control in turn; → or next goes on, Esc or Stop ends it. */
  start(): void;
  /** Shows it unless it was done or stopped before in this browser. */
  startOnce(): void;
  seen(): boolean;
}

/** Show me around: registers the page's tour (the Guide offers it on the page's own section) and returns it. */
export function tour(steps: TourStep[], o?: TourOptions): Tour;
/** The tour this page registered last, or null. */
export function registeredTour(): Tour | null;
/** Where a tour's note goes: below the control, else above, else left, else right, else the middle, always inside the window. */
export function placeNote(
  target: { x: number; y: number; width: number; height: number },
  card: { width: number; height: number },
  view: { width: number; height: number },
  gap?: number,
): { x: number; y: number };

/** One step of the getting-started walk, as pageserve's POST /api/kit/spotlight takes it and a spotlight event carries it. */
export interface SpotlightStep {
  n: number;
  of: number;
  tool: string;
  /** The control's data-walk hook: [data-walk="<walk>"]. */
  walk: string;
  /** A data-walk hook that is on the page once the step is ready though its control isn't yet: while it is there and the control isn't, the note shows the title and note with no ring. */
  ready?: string;
  /** "ok": the note's ok button is the step's click. */
  press?: string;
  /** The note while the agent prepares the step and the control isn't on the page yet; empty: the title with "Your agent is getting this ready…". */
  prepare?: string;
  /** The note's first line once the control is there: what to press. */
  title: string;
  /** The rest: what is happening. */
  note?: string;
  /** The control in words, for the agent; the page doesn't draw it. */
  look?: string;
  /** An ok button on the note: pressing it is the step's click (a click on the control isn't). */
  ok?: boolean;
  /** A second note once the control is pressed: the press reaches the tool, the note changes to these words beside what opened (never over a menu), and its ok button is then the step's done. */
  after?: { title: string; note: string };
  /** The note is a strip along the window's foot, which the page's own area ends above. The page never scrolls to the control by itself; while it is out of view the strip has a button named after it that goes there. */
  foot?: boolean;
  /** The data-walk hook of a control to ring while the step's own isn't on the page (galley's Add instruction in the box); prepare then says what to do meanwhile. A press on it isn't the step's done. */
  wait_ring?: string;
  /** The tab id the serve asks to come forward. */
  forward?: string;
}

/** A walk's intro card, as a spotlight body: {intro: {...}}. */
export interface SpotlightIntroCard {
  intro: {
    tool: string;
    /** What the tool is for, in a line. */
    title: string;
    /** What the learner will do in the walk. */
    text: string;
  };
}
/** A walk's end card, as a spotlight body: {end: {...}}. */
export interface SpotlightEndCard {
  end: {
    tool: string;
    /** What the learner learned, one line each. */
    learned: string[];
    /** What comes next. */
    next: string;
    /** The next walk's tool; empty after the last (the button says Done). */
    next_tool: string;
  };
}
/** Rings the step's control with its note beside it (n of N), following the page as it moves; nothing blocks the page. The learner's click on the control (for a text box or form, its submit; for an ok step, the ok button) clears it and posts {type: "kit:spotlight-done", n, tool, walk} to window.parent; a press on another data-walk control in a text box's form also ends it, naming that control as also. While the control isn't on the page the note shows the step's prepare line off the page's text with no ring, and switches to the title and note with the ring the moment the control appears. With after, the click changes the note to that one, and its ok button clears and posts. Nothing scrolls while a mouse button is down or words are selected. An intro card shows centred with its title, text and one button, Start, which posts {type: "kit:walk-start", tool} to window.parent. An end card shows centred with what was learned and one button, "Go on to ‹next_tool›" or Done, which posts {type: "kit:walk-next", tool, next_tool} to window.parent. */
export function spotlight(step: SpotlightStep | SpotlightIntroCard | SpotlightEndCard): Promise<void>;
/** The message an intro card's Start posts to window.parent: the walk's first step shows. */
export interface WalkStart {
  type: 'kit:walk-start';
  tool: string;
}
/** The message an end card's button posts to window.parent: next_tool is empty for Done. */
export interface WalkNext {
  type: 'kit:walk-next';
  tool: string;
  next_tool: string;
}
/** The message spotlight() posts to window.parent when the learner's click lands. */
export interface SpotlightDone {
  type: 'kit:spotlight-done';
  n: number;
  tool: string;
  walk: string;
  /** Another walk control in a text box's form that the press used (diazo's "This is the direction" under the reply box): the walk passes over that step too. */
  also?: string;
}
/** Takes the step shown away. */
export function clearSpotlight(): void;
/** Draws the step the serve holds now (GET url, default /api/kit/spotlight; 204 for none). live() calls it when its stream first opens. */
export function resumeSpotlight(url?: string): Promise<void>;

/** One tool's section in the Guide, from tools-common's guide package. */
export interface GuideTool {
  name: string;
  summary: string;
  core: boolean;
  /** It works, but it is still changing: the kit badges it. */
  beta?: boolean;
  asks: string[];
  when: string;
  skip?: string;
  where?: string;
  pointers?: string;
  /** Its public guide page, where one exists. */
  guide?: string;
}

/** What GET /api/kit/guide answers: the tool this page is, the installed tools (core first), how they fit together, what each word on the pages means, and the family's site. */
export interface GuideData {
  tool: string;
  family: string;
  fit: string;
  words: string;
  tools: GuideTool[];
  /** Only on a hosted machine (PAGE_PUBLIC_DOMAIN set) or a person's own (machine.json): where the page sits, which the bar draws as the workspace link and the tool switch. */
  place?: GuidePlace;
}

/** A hosted machine's place, from pageserve: the workspace, billet's start page for it, and the tools of the bar's switch in order; or a person's own machine's (machine). */
export interface GuidePlace {
  /** The workspace's name, or the machine's on a person's own machine. */
  workspace: string;
  /** billet's start page for the workspace: https://<domain>/?w=<ws>. Empty on a person's own machine. */
  home: string;
  /** True on a person's own machine: the ▾ is headed by its name alone, over "⌂ Home". */
  machine?: boolean;
  /** Each tool's page on the machine; current marks the page's own tool, when it is one of them. */
  tools: { name: string; href: string; current?: boolean }[];
}

export interface GuideViewOptions {
  /** Copies an ask (the clipboard by default). */
  copy?: (text: string) => unknown;
  /** The page's tour, offered as Show me around on its own tool's section. */
  tour?: Tour | null;
  /** Runs as Show me around starts. */
  onTour?: () => void;
}

/** The Guide: the installed tools down the side, the tool you're in open first (when, skip, asks with Copy; where it sits and pointers behind More). */
export function guideView(data: GuideData, o?: GuideViewOptions): HTMLElement;
/** Loads /api/kit/guide and opens the Guide in a sheet over the page, offering the registered tour, with Close at its top right and focus on the tool shown. The bar's Guide button calls it. */
export function openGuide(o?: { url?: string; tour?: Tour | null; copy?: (text: string) => unknown }): Promise<SheetHandle>;
/**
 * What an empty front page says, drawn in el from GET /api/kit/guide: the page tool's asks each with Copy,
 * and More in the Guide, which opens the Guide. Leaves el as it was, and resolves false, when the guide has no section for the tool or doesn't load.
 */
export function guideAsks(el: HTMLElement, o?: { url?: string; copy?: (text: string) => unknown }): Promise<boolean>;
/** The mark after a beta tool's name: " · beta" in the kit's muted meta text (.kit-meta). The space and the dot keep it apart from the name for a screen reader. */
export function betaMark(): HTMLSpanElement;
/** Loads /api/kit/guide and, when the page's tool is beta, appends betaMark() to el. The bar calls it on its brand. A page not served over http(s) (a Record opened from disk) asks for nothing. */
export function badgeIfBeta(el: HTMLElement, o?: { url?: string; protocol?: string }): Promise<void>;
/** Loads /api/kit/guide once for the bar, which draws the beta mark and the place from it: the answer, or null when it doesn't load or the page isn't served over http(s). */
export function guideForBar(o?: { url?: string; protocol?: string }): Promise<GuideData | null>;
/** Appends betaMark() to el when data (a guide answer, or null) says the page's tool is beta. */
export function markIfBeta(el: HTMLElement, data: GuideData | null): void;
/** Draws the Guide as the whole page in root, as /_kit/guide/ does. */
export function guidePage(root: HTMLElement, o?: { url?: string; copy?: (text: string) => unknown }): Promise<void>;

export interface ZoomableOptions {
  /** true: only the ⤢ mark opens the viewer; a click on the holder stays the holder's (a table's text stays selectable). Default false: a click anywhere on the holder but a button or link opens it too, with a zoom-in cursor (.kit-zoom-click). */
  markOnly?: boolean;
}
/**
 * Shows el bigger over the whole window (.kit-viewer, a dialog on a dark backdrop) with caption in its head and a Close button, which takes the focus.
 * An SVG (el, or an svg in it) is copied without its width and height and fills the window; an image is copied by its src and scaled to fill the window;
 * anything else, and anything holding a table, is deep-copied (without ids or contenteditable) onto a white panel (.kit-viewer-panel) at its own width,
 * at most the window's, scrolling both ways when bigger. Close, Esc or a click on the backdrop outside the picture closes it, and focus goes back to back,
 * else to what had the focus when it opened.
 */
export function viewer(el: Element, caption: string, back?: HTMLElement | null): void;
/**
 * Adds the ⤢ mark (button.kit-grow, title "See it bigger", aria-label "See ‹caption› bigger") on holder's top-right corner and marks holder .kit-zoomable
 * (position: relative). A press on the mark opens viewer(pic(), caption, mark); pic is asked at each press, and null opens nothing.
 * Returns the mark: hide it with mark.hidden, or take it off and append it to holder again, to show it only while it is wanted.
 */
export function zoomable(holder: HTMLElement, pic: () => Element | null, caption: string, opts?: ZoomableOptions): HTMLButtonElement;

// ---- switch.js

export interface JoinedSwitchOptions {
  /** The group's name, read by a screen reader and not drawn (aria-label). */
  label: string;
  choices: { value: string; label: string; /** A muted number after its words. */ count?: number }[];
  /** compact is 22px high, for a card's head (card's end). */
  size?: 'compact';
  /** Locks it as it stands. */
  disabled?: boolean;
  /** The current choice at first; the first choice when left out. */
  value?: string;
  /** Hears a press on a choice that isn't the current one. */
  onPick?(value: string): void;
}

export interface JoinedSwitch {
  el: HTMLElement;
  /** The current choice's value. */
  readonly value: string;
  /** Changes the current choice without calling onPick. */
  set(value: string): void;
  setDisabled(on: boolean): void;
}

/**
 * A pick of one from a few short choices, drawn joined in one border (div.kit-switch, role group): Pinned | Rolling, Use | Change, Before | After.
 * Each choice is a button 28px high with data-value and aria-pressed, the current one filled in the signal colour. A press shows at once and calls onPick; a press on the current one does nothing.
 */
export function joinedSwitch(o: JoinedSwitchOptions): JoinedSwitch;

// ---- screens.js

/** One screen size: w and h in CSS pixels, group the menu's heading it is listed under. */
export interface KitScreen { id: string; label: string; group: string; w: number; h: number }
/** The nine screen sizes, in the menu's order: desktop-large, laptop, ipad-13-side, ipad-13-up, ipad-11-side, ipad-11-up, ipad-mini-side, ipad-mini-up, phone. */
export const KIT_SCREENS: readonly KitScreen[];

export interface ScreenPick {
  el: HTMLElement;
  /** The current screen. */
  readonly value: KitScreen;
  /** Changes the screen by id without calling onPick; an id that is none of the nine changes nothing. */
  set(id: string): void;
  /** How big the screen is drawn, rounded to a whole percent and read after its name on the button ("Laptop · 60%") until the next setScale. Before the first, and in a window 640px wide or less, the button reads the name alone. */
  setScale(percent: number): void;
}

/**
 * The menu of screen sizes: a compact pickField (.kit-screen-pick, its label not drawn) over KIT_SCREENS, with a heading for each group and each choice's size as its detail, its button 30px high in the mono face to sit beside a joinedSwitch.
 * value is an id, laptop when left out. onPick hears the screen picked when it differs from the current one.
 */
export function screenPick(o?: { value?: string; onPick?(screen: KitScreen): void }): ScreenPick;

// ---- livecard.js

export interface LiveCardOptions {
  /** What is live (dot.html), shown at the row's start in the full view only, and in ⤢'s name ("See ‹title› bigger"). */
  title: string;
  /** Controls at the row's left. */
  start?: Node[];
  /** Controls at the row's right, before ⤢. */
  end?: Node[];
  /** What is live: an iframe's holder, a canvas. It is put in the card once, when the card is made, and never moved after. */
  stage: HTMLElement;
  /** Hears the full view open and close, setFull's included, after the card has its new size. */
  onFull?(full: boolean): void;
}

export interface LiveCard {
  el: HTMLElement;
  readonly full: boolean;
  /** Opens or closes the full view, moving the focus as a press on ⤢ or Close does. */
  setFull(full: boolean): void;
}

/**
 * A card (div.kit-card.kit-live-card) for something that keeps running: a row of controls (div.kit-live-head: start, end, then ⤢, a button.kit-grow) over div.kit-live-stage, which holds stage and scrolls when it is bigger.
 * ⤢ shows the card itself over the whole window (class kit-live-full, role dialog) in the viewer's colours, with title at the row's start and Close at its end in ⤢'s place. Nothing is copied or moved in the document, so an iframe never reloads and a canvas is never blanked. It is over the bar and the columns and under .kit-float, so a noteAt opens over it. No ancestor may have a transform, a filter or contain, which would hold it in.
 * Esc closes the full view unless something in front already used the key (event.defaultPrevented). A key pressed inside an iframe in the stage is that page's and isn't heard. The focus goes to Close on opening and back to ⤢ on closing, and Tab stays inside while it is full.
 * At 640px wide or less the row is two lines: start on the first, end and ⤢ on the second. The page never moves el while its stage holds an iframe.
 */
export function liveCard(o: LiveCardOptions): LiveCard;

// ---- pins.js

export interface KitPin {
  /** Its number, drawn on it. One pin to a number. */
  n: number;
  /** Its spot, in px from the layer's top left; the pin is centred on it. */
  x: number;
  y: number;
  /** What it is on: its accessible name and its title. */
  label: string;
  /** The pin picked: it has a ring. */
  on?: boolean;
  /** Its spot is hidden (round the back of a model): drawn at 30%, and still pressed. */
  faded?: boolean;
  onPress?(): void;
}

/**
 * Numbered pins over a design (div.kit-pins): put el last in the design's holder, which must be positioned; it covers the holder and lets every click through but a pin's.
 * set draws these pins (button.kit-pin, 28px round in the signal colour) and takes away the others. A number that was there keeps its button, moved and relabelled, so a press or the focus on it isn't lost: call it again whenever the design scrolls, turns or changes size. A press calls the pin's onPress and goes no further, so the design never hears it.
 */
export function pinLayer(): { el: HTMLElement; set(pins: KitPin[]): void };

// ---- noteat.js

export interface NoteAtOptions {
  /** What the note is on ("heading · Dot the cow"), read after "On" at the box's top. */
  on: string;
  /** The spot, in the window (an element's getBoundingClientRect(), or a DOMRect of no size at a click). */
  at: DOMRect;
  /** Default "What should change here?"; also the text box's accessible name. */
  placeholder?: string;
  /** The filled button's words, default "Add instruction". */
  sendLabel?: string;
  /** Send with no fill, for a page that has a filled button of its own in sight. */
  plain?: boolean;
  /** Extra buttons between send and Cancel. They don't close the box. They are off while a send is out and while sending is held. */
  more?: Button[];
  /** Where the usable window ends, in px from the window's top (a docked send bar's top): the box stays 8px above it. Read each time the box is placed. Default, the window's end. */
  foot?(): number;
  /**
   * Hears the trimmed words on Enter or send, once; the box then closes. An empty box sends nothing and says "say something first".
   * Answer a promise and the box stays until it settles, saying "sending…", its words read only and its buttons and Esc off. Resolved, it closes. Rejected, it says why in red (the Error's message, or the words rejected with; "not sent" for none) and keeps the words to send again. If the page calls close() first, nothing is said here and the refusal is the page's to tell.
   */
  onSend(text: string): void | Promise<unknown>;
  /** Asked first on every Esc the box would take. True means the page used the key (it closed a menu over the box): the box stays, and the key is marked used. */
  onEsc?(): boolean;
  /** Hears every close: after a send, by Esc or Cancel, and by close(). */
  onClose?(): void;
}

export interface NoteAt {
  el: HTMLElement;
  /** Places it again, when the design scrolls or changes size: the spot's new place in the window. */
  move(at: DOMRect): void;
  /** Writes a line under the buttons (div.kit-note-said, muted, read out); '' takes it away. An empty send, a send out and a refusal write the same line. */
  say(text: string): void;
  /** Turns send, Enter and more's buttons off, with why on that line until something else is said; null turns them on again. Cancel and Esc still close it. */
  hold(why: string | null): void;
  /** Changes what it is on: its label and its accessible name. */
  rename(on: string): void;
  /** false puts it aside with its words kept, while the reader does something on the page (drags a region): only a line said still shows, at the box's place, presses go through it, and Esc is the page's. true brings it back with the focus. */
  show(on: boolean): void;
  /** Closes it with nothing sent. */
  close(): void;
}

/**
 * Opens a small box (div.kit-float.kit-note-at, 320px wide, over the page and over a full liveCard) beside a spot, for a note on it, and gives its text box the focus.
 * It sits below the spot, above it when it doesn't fit below, and is kept 8px inside the window. The side is picked when it opens, on move and as a keyboard comes up, by the height it opens at; typing never moves it over its spot, since its text box is held to the room on that side and scrolls. A spot with no room on either side is covered. Enter sends (submitOnEnter; Shift-Enter breaks the line). Esc closes it and marks the key used (preventDefault), so what is behind it stays as it is. On closing the focus goes back to what had it.
 */
export function noteAt(o: NoteAtOptions): NoteAt;

// ---- fileeditor.js

export interface FileEditorOptions {
  /** The file's name, bold at the head line's start (SKILL.md). */
  name: string;
  /** Where it is from, after the name and a dot (mine; starter, followed); left out, the name alone. */
  from?: string;
  /** The file's full path, in the mono face under the head line, with a copyButton labelled Copy the path. */
  path: string;
  /** The file's text. */
  text: string;
  /** A Markdown file: it opens in Preview and has the Preview | Edit switch. Otherwise there is no switch and only the text box shows. */
  markdown?: boolean;
  /** The text box is readonly and takes no typing, onInput is never called, and the switch reads Preview | Text. */
  readOnly?: boolean;
  /** Read only: why, in div.kit-file-ed-readonly under the path. */
  readOnlyWords?: string;
  /** Hears the whole text on every input the reader types. */
  onInput?(text: string): void;
}

export interface FileEditor {
  /** The card: put it in the page's middle column. */
  el: HTMLElement;
  /** Replaces the text without calling onInput, redrawing Preview when it shows; while the text box has the focus (the reader is typing) it is left as it is. */
  setText(text: string): void;
  /** The text as it stands now, typing included. */
  text(): string;
}

/**
 * A file in a card (div.kit-card.kit-file-ed), read as rendered Markdown or typed as text; it has no save, which stays with the tool.
 * The head line (div.kit-card-line.kit-file-ed-head) holds the name and from, and for a Markdown file a sortSwitch labelled show (role group, aria-label "Show the file as") at its right: Preview | Edit, or Preview | Text read only. Under it div.kit-file-ed-path holds the path and its copyButton, then, read only, the readOnlyWords line.
 * Preview draws a leading front matter block (the one renderMarkdown leaves out) as table.kit-file-ed-front captioned Front matter, one row per key in order with its value as written (a line naming no key goes on the value before it; each label above its value on a phone), then the text through renderMarkdown (no heading ids) in div.kit-md.kit-prose. It is drawn from the current text each time it is chosen.
 * Edit, and a file that isn't Markdown, show a textField labelled The file: a mono textarea of 28 rows with spellcheck off. The text itself is never changed by the part, so the front matter is kept byte for byte.
 */
export function fileEditor(o: FileEditorOptions): FileEditor;

// ---- diff.js

export type DiffOp = 'same' | 'del' | 'add' | 'edit';

/** One run of an edit's words: unchanged, removed or added. */
export interface DiffWords {
  op: 'same' | 'del' | 'add';
  text: string;
}

/** One line of a hunk, with its line number in the old text (same, del and edit) and in the new one (same, add and edit). An edit (only with lineDiff's words) is a removed line and the added line it pairs with: text is the new line, was the old one, and pieces its words in order, each changed piece as its del then its add. */
export interface DiffLine {
  op: DiffOp;
  text: string;
  old?: number;
  new?: number;
  /** edit: the old line. */
  was?: string;
  /** edit: its words, unchanged, removed and added, in order. */
  pieces?: DiffWords[];
}

/** One run of changes with its context. */
export interface DiffHunk {
  /** The heading the change is under ('' for none). */
  section: string;
  /** Unchanged lines folded before it. */
  before: number;
  lines: DiffLine[];
}

export interface LineDiff {
  /** Lines added and removed; an edit counts as one of each. */
  added: number;
  removed: number;
  hunks: DiffHunk[];
  /** Unchanged lines folded after the last hunk (every line when nothing changed). */
  after: number;
  /** The unit given to lineDiff, which diffBox's folds count in. */
  unit?: string;
}

export interface LineDiffOptions {
  /** Unchanged lines shown on each side of a change. Default 3. */
  context?: number;
  /** How a line names a section: markdown headings by default (the text after its #s); false names none; a function returns a line's section, or null when the line names none. A hunk's section is the nearest one above its change; a removed line names none. */
  sections?: false | ((line: string) => string | null | undefined);
  /** Pair, within each run of removed lines followed by added lines, the removed lines with the added ones in order by similarity, as galley does (difflib's ratio over their words, at least 0.35, looking one line ahead on each side), and diff each pair word by word: three changed pieces or fewer (a piece is one run of changed words, a removal next to an addition one piece) make one edit op; any other pair, and any line left over, stays removed then added. Default false: no edit ops. */
  words?: boolean;
  /** The noun diffBox's folds count in ('sentence': "2 sentences unchanged"), kept on the diff. Default: none, so the box counts lines. */
  unit?: string;
}

/** The line diff of b against a (a port of diazo's LineDiff): the longest common subsequence kept, the rest removed then added; a change too big to table (old × new lines past 4,000,000) is every line removed and added. */
export function lineDiff(a: string, b: string, o?: LineDiffOptions): LineDiff;

export interface DiffBoxOptions {
  /** The tool's heading (.kit-diff-head), and the box's aria-label when a string. */
  head?: string | Node;
  /** The tool's Why line (.kit-diff-why), drawn as given. */
  why?: string | Node;
  /** A diff already computed; otherwise a and b are diffed with the defaults. */
  diff?: LineDiff;
  a?: string;
  b?: string;
  /** Draw the old and new line numbers (.kit-diff.numbered), and give each section line the lines it spans ("@@ lines 3–6 · Git"). */
  numbers?: boolean;
  /** Old line numbers to mark: a removed line among them is .kit-dl.mark, a darker tint with ! for its sign. */
  marks?: Set<number>;
  /** The tool's words when nothing changed (.kit-diff-none). */
  none?: string;
  /** Diff a and b with lineDiff's words, so a line with few words changed is one edit row. Ignored with numbers. */
  words?: boolean;
  /** The noun the folds count in ("3 sentences unchanged"); default the diff's unit, else line. */
  unit?: string;
}

/** The diff drawn (section.kit-diff): head, why, then each hunk under its section (.kit-diff-section) as .kit-dl rows (same, del struck on red, add on green, edit as one .kit-dl.edit row signed ~ with its removed words in del and added words in ins), unchanged lines counted in .kit-fold ("11 lines unchanged"). With numbers, an edit is drawn as its removed line and its added line. With no change: the box with the none words, or null without them. */
export function diffBox(o: DiffBoxOptions): HTMLElement | null;

/** Prose with one sentence per line, to diff a paragraph sentence by sentence (lineDiff with unit 'sentence'). A sentence ends at . ? or ! followed by spaces and a capital letter or an opening quote or bracket, so "e.g. this" and "later (LATER17) as" stay whole. A line break starts a new line; a paragraph break (blank lines) stays as one empty line. */
export function sentences(text: string): string;

// ---- repopick.js

/** A repo the picker lists: its owner/name, whether it is private, and when it was last updated (RFC 3339). */
export interface PickRepo {
  name: string;
  private?: boolean;
  updated: string;
}

export interface RepoPickOptions {
  /** The repos, drawn newest first; null while they are listed (until setRepos), as is leaving it out without typed. Left out with typed, only the typed field draws. */
  repos?: PickRepo[] | null;
  /** Repos already chosen elsewhere: drawn ticked, greyed (.kit-repo-had) and labelled with label; tick-all skips them and chosen() leaves them out. */
  have?: { names: string[]; label: string };
  /** The "Not in the list?" field (label and placeholder may be given): owner/name, a repo's GitHub link (with or without .git or a trailing path), or an org's link, which ticks every listed repo of that owner. A repo not in the list joins chosen() as typed; anything else shows a one-line .kit-repo-typed-error under it once committed (Enter or leaving the field). */
  typed?: boolean | { label?: string; placeholder?: string };
  /** One mark on a ticked repo (the setup page's ★): on (the marked repo's words), off (the other ticked repos'), title (a string, or the repo's name to one). It sits on the first ticked unless pressed elsewhere, and follows the first ticked when its repo is unticked. */
  mark?: { on: string; off: string; title?: string | ((name: string) => string) };
  /** The repos to start ticked, in this order: a name in o.have is left out; a name not in the list stays chosen and is drawn first, marked not in the list. */
  chosen?: string[];
  /** The ticked repo to start marked; otherwise the first ticked. */
  marked?: string;
  /** Hears every change: a tick, tick-all, a mark, the typed field, or valid() turning (from setRepos too, when the list makes a typed org link readable; one already entered is taken then). */
  onChange?(state: { chosen: string[]; marked: string }): void;
}

export interface RepoPick {
  el: HTMLElement;
  /** The list's element (.kit-repo-rows): in a wide sheet, mark it kit-sheet-scroll. */
  scroll: HTMLElement;
  /** The ticked repos in the order they were ticked, then the typed one. */
  chosen(): string[];
  /** The marked repo ('' with no mark or nothing chosen). */
  marked(): string;
  /** false while the typed field holds words that would be left out: no owner/name or GitHub link, or an org with no listed repo. Turn the page's own button off then. */
  valid(): boolean;
  /** Draws the list (ending listing or failed). With start, its chosen and marked replace the ticks and the mark as o.chosen and o.marked would; without it, it keeps the ticks there are. */
  setRepos(list: PickRepo[], start?: { chosen?: string[]; marked?: string }): void;
  /** Puts text in the list's place (default: the list couldn't be read); the typed field still works. */
  failed(text?: string): void;
}

/** The repo picker (.kit-repo-pick): a search over owner/name, owner chips with counts and all (when there are two owners or more), the tick-all line in the setup chooser's words ("Tick all 30", "Tick all 12 in b", "Tick all 3 matches"; half-ticked when only some are, a press then unticking them all) with the count chosen, the list ten to a page with Previous and Next (each row a checkbox, the name and "private · 2 days ago"), and the optional typed field. Listing shows "Listing your repos…" with the search off. The page hands it the repos; it never calls GitHub. */
export function repoPick(o?: RepoPickOptions): RepoPick;

// ---- tiles.js

/** One choice tile: its value, its title, the muted line under it and an optional tag over it (recommended, portal). */
export interface ChoiceTile {
  value: string;
  title: string;
  line?: string;
  tag?: string;
}

export interface ChoiceTilesOptions {
  /** The group's accessible name (aria-label): the question it answers. */
  label: string;
  tiles: ChoiceTile[];
  /** Several picks: a group of checkboxes, each press toggling its tile. Left out, one pick: a radiogroup. */
  multi?: boolean;
  /** The values on at first; with one pick only the first counts. */
  chosen?: string[];
  /** Hears every press (a click, or Enter or Space on the focused tile) with the tile's value and every value on after it, in the tiles' order. With one pick it fires on each press, the tile already on included, so a wizard step can go on. */
  onPick?(value: string, chosen: string[]): void;
}

export interface ChoiceTiles {
  el: HTMLElement;
  /** The values on, in the tiles' order. */
  chosen(): string[];
}

/**
 * Choice tiles (div.kit-choices, role radiogroup, or group when multi, named by label): a pick among a few options as a grid, as many to a row as fit at 220px or more and one column on a phone.
 * Each tile is a button.kit-choice with data-value, role radio (checkbox when multi) and aria-checked, holding small (the tag), b (the title) and span (the line); on, it is .on, with the signal's border and ground and a ✓.
 * One tile takes the Tab stop (the first on, else the first); the arrow keys move the focus and the Tab stop between tiles, wrapping, Home and End to the ends, picking nothing; Enter or Space picks the focused tile. The tiles keep the picks; the page reads them with chosen() or onPick.
 */
export function choiceTiles(o: ChoiceTilesOptions): ChoiceTiles;

// ---- wizard.js

/** One step of a wizard's track: its key (a step's at names it) and its label on the track and over the question. */
export interface WizardStepKey {
  key: string;
  label: string;
  /** The step's own state on the track, as a stage's: done (✓), now (the current one) or '' (to come). When any step of the list carries one, the track draws the given states and a step with none is to come; when none does, the steps before at are done and at is now. */
  state?: 'done' | 'now' | '';
}

/** A press in a wizard's foot: its words, and what it does. */
export interface WizardPress {
  label?: string;
  run(): void;
}

/** One step of a wizard: what show() takes, and wizard() with the flow's title and steps. */
export interface WizardStep {
  /** The key of the step shown. A key that names no step (or none) is a card that is no step: no stage is now by position, no "step N of M" is written, and the card's top line is label. */
  at?: string;
  /** The card's top line (p.kit-wiz-step) when at names no step ("Install · stopped"); left out, no line. Unused when at names a step, whose top line is the step's label and "step N of M". */
  label?: string;
  /** The one question, in h2.kit-wiz-q. */
  question: string;
  /** A muted line under the question, for a lesson or a guide; a tool's own screen leaves it out (Words on a screen). */
  why?: string;
  /** Choice tiles under the why: choiceTiles' options, named by the question unless they bring a label. */
  tiles?: Omit<ChoiceTilesOptions, 'label'> & { label?: string };
  /** What the step holds (a field, a copy box, a list), in div.kit-wiz-body after the tiles. */
  body?: Node | Node[];
  /** Next, filled and first in the foot (label default Next); left out, no Next, for a step that goes on with a tile's press. */
  next?: WizardPress;
  /** Back (label default Back, or Cancel on the first step); false or left out, none. */
  back?: WizardPress | false;
  /** Skip, after Back (label default Skip). */
  skip?: WizardPress;
  /** Muted words at the foot's end ("Pick one to go on"). */
  hint?: string;
  /** The track's accessible name (default "Where it stands"). */
  trackLabel?: string;
  /** In show(): a new title for the band and the centre. */
  title?: string;
  /** In show(): new steps for the track. */
  steps?: WizardStepKey[];
}

export interface Wizard {
  /** The centre (main.kit-read.kit-col.kit-mid, named by the title) holding the step's card: put it after the bar and band.el in a kit-app. */
  el: HTMLElement;
  /** The band's handle: band.el is the band, its title the flow's, beside it "step N of M" (nothing for a card that is no step), under it the stage track. */
  band: BandHandle;
  /** Draws another step in place: a new card in the old one's place, the track and "step N of M" moved, the band itself kept. When the focus was in the old card (a tile or Next was pressed), it goes to the new question. */
  show(step: WizardStep): void;
}

/**
 * The kit wizard: a flow that asks several things one after another, one question to a screen, built on band, stageTrack, frame and choiceTiles.
 * The band holds title, "step N of M" (span.kit-meta beside the title) and the stage track, scrolled to the step shown where it is longer than its line (done before the step, now on it, nothing after; or each step's own state, when any step carries one). A card whose at names no step has no "step N of M", no stage now by position, and its label as the top line. The middle holds one section.kit-card.kit-wiz: p.kit-wiz-step ("Size · step 2 of 5"), h2.kit-wiz-q, p.kit-wiz-why, the tiles (div.kit-choices), div.kit-wiz-body, and div.kit-wiz-foot with Next (button.kit-btn.fill, only when given), Back or Cancel, Skip and span.kit-wiz-hint, in that order.
 */
export function wizard(o: WizardStep & { title: string; steps: WizardStepKey[] }): Wizard;

// ---- fields.js

/** One of a fieldRow's parts: a string is a muted unit, an input or a textarea grows, any other node keeps its width; { node, grow, width } says otherwise. */
export type FieldPart = Node | string | { node: Node; grow?: boolean; width?: number | string } | null | undefined | false;
/** Words for a line under a field; none, or empty, and the line is not drawn. */
export type FieldWords = string | Node | Array<string | Node> | null | undefined;

/** One line of a field, inside a settingLine's control: its parts centred on one line (div.kit-field-row; align 'start' at its top), 8px apart, wrapping only when they don't fit; under it a muted help line (p.kit-field-help: a value or an example, never how it works) and a red problem line (p.kit-field-problem, role alert), each drawn only while it has words. help and problem on the handle change them in place. */
export function fieldRow(parts: FieldPart | FieldPart[], o?: { help?: FieldWords; problem?: FieldWords; align?: 'start' }): { el: HTMLElement; help(words: FieldWords): void; problem(words: FieldWords): void };

/** Rows whose parts are in the same places on every row (div.kit-field-grid): a setting's name, kind, value and Remove. widths is each column's (a number is px; 'auto', '1fr' or any grid width), a row its nodes in order, null for an empty place. Narrower than 360px of its own width, each row stacks, its last part beside the one before it. */
export function fieldGrid(o: { widths: Array<number | string>; rows: Array<Array<Node | null>> }): HTMLElement;

/** One input of a rowsField's rows. mono false draws it in the sans face. */
export interface RowsInput { label: string; placeholder?: string; mono?: boolean }

export interface RowsField {
  /** div.kit-typed, a group named label. */
  el: HTMLElement;
  /** Every row with words, in order, a new one not yet whole too. */
  values(): string[][];
  /** Other rows in place of these; onAdd, onChange and onRemove hear nothing. */
  set(rows: Array<string | string[]>): void;
  /** The adder's press: an empty row, focused. */
  add(): void;
}

/**
 * A list typed one item a row, each with Remove, and a button under them that adds an empty one. inputs names a row's inputs (default one, named label): one for a list, two for names and values; rows holds each row's words in the same order.
 * A row's change counts when it is left or on Enter: onChange(i, values) for a row that was there, onAdd(values) for a new one once every input has words, onRemove(i) for Remove, or for a one-input row emptied. A row of several keeps its first words when they are emptied.
 * required: the last row has no Remove and can't be emptied. max: no adder at that many rows. blank: with no rows it starts with an empty one (a form that reads values() on its own button).
 */
export function rowsField(o: { label: string; rows?: Array<string | string[]>; inputs?: RowsInput[]; adder?: string; required?: boolean; max?: number; blank?: boolean; onAdd?(values: string[]): void; onChange?(i: number, values: string[]): void; onRemove?(i: number): void }): RowsField;

// ---- time.js

/** A moment as every page writes it: "4:05 PM" today, "Dec 3, 4:05 PM" this year, "Dec 3, 2025" before that, in the reader's own locale. day leaves the clock out: "Today", "Dec 3". now is the moment it is read from (default this one). What isn't a date is given back as it is. A thread's messages use it, their title the whole moment. */
export function timeText(at: string | number | Date | null | undefined, o?: { day?: boolean; now?: Date }): string;

/** How long ago a moment was: "just now", "12 min ago", "3 h ago", "5 days ago", and from 30 days on the day itself ("Nov 3"). What isn't a date is given back as it is. */
export function agoText(at: string | number | Date | null | undefined, o?: { now?: Date }): string;

// ---- marks.js

/** What a colour means wherever it is drawn: you, it needs the reader; agent, an agent has it; wait, it is waiting; ok; danger; muted. */
export type Tone = 'you' | 'agent' | 'wait' | 'ok' | 'danger' | 'muted';

/** A word or two on a row or in a card's head (span.kit-pill.kit-badge), muted with no tone; planned is a dashed outline for what isn't there yet. title says more on hover. */
export function badge(label: string, tone?: Tone | 'planned', o?: { title?: string }): HTMLSpanElement;

/** A row's state as a dot (i.kit-dot): a tone's colour, idle grey, stopped hollow. label says it to a screen reader and on hover; with none it is a mark beside words that say it. */
export function statusDot(tone: Tone | 'idle' | 'stopped', label?: string): HTMLElement;

/** A strip that says one thing and what to do about it (div.kit-notice): its words, then its actions at the right end, under them when there is no room. at 'page' is about the whole page: put it first in the middle column, where it sits flush under the band, as wide as the column (never between the band and the columns); else it is a tinted box in a card. tone's default is you; danger is an alert, any other a status. */
export function notice(o: { tone?: Tone; body: Node | string | Array<Node | string>; actions?: Array<Button | Node>; at?: 'card' | 'page' }): HTMLElement;

/** One part of a progressBar: done, being done, waiting for someone, or to do. */
export interface ProgressSegment { state: 'done' | 'now' | 'waiting' | 'todo'; label?: string }
export interface ProgressOptions { label?: string; value?: number; segments?: ProgressSegment[]; /** Limits drawn as thin lines over a fill, each 0 to 1. */ marks?: number[] }
/** How far a thing is, as wide as its place (compact, 72px, for a row): one fill for value (0 to 1) in its tone (default ok), or a segment per part. label names it for a screen reader. */
export function progressBar(o: ProgressOptions & { tone?: Tone; compact?: boolean }): { el: HTMLElement; set(next: ProgressOptions): void };

/** One step of a stepList. under is a line beneath its words, meta a time at the right end. */
export interface ListStep { text: Node | string; state?: 'done' | 'now' | 'failed' | 'todo'; meta?: string; under?: Node | string }
/** A run's steps in a card, one per line and nothing to press (ol.kit-step-list): ✓ done, a pulsing dot now, ✕ failed, ○ to do. */
export function stepList(steps: ListStep[]): HTMLElement;

/** Labels beside their values (dl.kit-fact-list), one label column (labelWidth, default 160px), each value wrapping whole; on a phone the label sits over its value. A row with no value isn't drawn. */
export function factList(o: { rows: Array<[string, Node | string | Array<Node | string> | null | undefined] | null>; labelWidth?: number | string }): HTMLElement;

/** The thin bar over a walk through several pages (div.kit-walk-bar): its title, a dot per step (done, now, to come), "n of N", then Back (off on the first step), Skip and Stop, each drawn when its press is given (data-action walk-back, walk-skip, walk-stop). */
export function walkBar(o: { title: string; n?: number; of: number; onBack?(): void; onSkip?(): void; onStop?(): void }): { el: HTMLElement; set(next: { title?: string; n?: number }): void };
