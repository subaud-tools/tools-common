// The terminal socket's scheme, and how the page tells billet's sign-in
// answer from the server's own, apart from the DOM so a test can run them.

// socketScheme is the websocket scheme for a page served over protocol
// (location.protocol): wss: on an https page, since a browser blocks a ws:
// socket from one as mixed content, and ws: otherwise.
export function socketScheme(protocol: string): 'ws:' | 'wss:' {
  return protocol === 'https:' ? 'wss:' : 'ws:';
}

// On a billet workspace, CloudFront answers any request whose workspace
// cookie ran out (12 hours) with HTTP 403 and billet's sign-in page, marked
// with X-Billet-Signin: billet's start page for the workspace
// (https://billet.subaud.io/?w=tools). The terminal socket can't read it, so
// the page reads it on its own requests, the reconnect's check among them,
// as the kit's signin.js does on a kit page's.

const httpAddress = (v: unknown): string | null => {
  if (typeof v !== 'string' || v === '') return null;
  try {
    return /^https?:$/.test(new URL(v).protocol) ? v : null;
  } catch {
    return null;
  }
};

// signInHeader is an answer's X-Billet-Signin when it is an http(s) address,
// else null: any other answer is the server's own.
export function signInHeader(headers: Pick<Headers, 'get'>): string | null {
  return httpAddress(headers.get('X-Billet-Signin'));
}

// signInAddress is billet's start page (header, with or without ?w=) with
// then=open and to= the split page's own address, less a ?t= token.
export function signInAddress(header: string, page: string): string {
  const back = new URL(page);
  back.searchParams.delete('t');
  const u = new URL(header);
  u.searchParams.set('then', 'open');
  u.searchParams.set('to', back.href);
  return u.href;
}

// frameSignIn is the address a frame's {type: "kit.signin", to} names (the
// kit's signin.js posts it when a kit page in a frame finds its sign-in
// ended), or null when the message is not one: to must be an http(s)
// address on the origin of the place's home, which must be an absolute
// https address (billet's start page). A split page with no billet home (on
// this machine, home "/") ignores every kit.signin, so a frame that went
// elsewhere can't move the whole tab.
export function frameSignIn(data: unknown, home: string): string | null {
  if (typeof data !== 'object' || data === null) return null;
  const at = httpAddress(home);
  if (at === null || new URL(at).protocol !== 'https:') return null;
  const { type, to } = data as { type?: unknown; to?: unknown };
  const address = type === 'kit.signin' ? httpAddress(to) : null;
  return address !== null && new URL(at).origin === new URL(address).origin ? address : null;
}

// What typedBox reads of a textarea or an input.
export interface TypedBox {
  localName: string;
  type: string;
  value: string;
  defaultValue: string;
  readOnly: boolean;
  disabled: boolean;
}

const textTypes = new Set(['', 'text', 'search', 'url', 'tel', 'email', 'password', 'number']);

// typedBox says whether a textarea or text-like input holds text that differs
// from what it was drawn with, as the kit's typedText does.
export function typedBox(box: TypedBox): boolean {
  if (box.readOnly || box.disabled) return false;
  if (box.localName === 'input' && !textTypes.has(box.type.toLowerCase())) return false;
  return box.value !== box.defaultValue;
}

// goesBySelf says whether the split page goes to billet's sign-in by itself:
// only as the whole tab (whole), with no tool tab open (tabs) and no typed
// text on its own page. A tool frame is another origin whose boxes it can't
// read, so with any tab open it shows Sign in and waits for the press.
export function goesBySelf(o: { whole: boolean; tabs: number; typed: boolean }): boolean {
  return o.whole && o.tabs === 0 && !o.typed;
}
