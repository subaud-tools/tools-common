// The row of keys under the terminal on a touch screen, and the page's height
// while an on-screen keyboard covers it, apart from the DOM so a test can run
// them.

export type TouchKey = 'Esc' | 'Tab' | 'ArrowLeft' | 'ArrowUp' | 'ArrowDown' | 'ArrowRight';

const arrows = { ArrowUp: 'A', ArrowDown: 'B', ArrowRight: 'C', ArrowLeft: 'D' };

// keyData is what a key sends the program, as a terminal's own keyboard does.
// application says the program asked for application cursor keys.
export function keyData(key: TouchKey, o: { ctrl: boolean; application: boolean }): string {
  if (key === 'Esc') return '\x1b';
  if (key === 'Tab') return '\t';
  if (o.ctrl) return `\x1b[1;5${arrows[key]}`;
  return `\x1b${o.application ? 'O' : '['}${arrows[key]}`;
}

// typed is what goes to the program for data typed with Ctrl lit, and whether
// Ctrl stays lit: a character that has a control character becomes it. Data
// that starts with Esc wasn't typed: a swipe's mouse reports arrive that way.
export function typed(data: string): { data: string; ctrl: boolean } {
  if (data.startsWith('\x1b')) return { data, ctrl: true };
  if (data === ' ') return { data: '\x00', ctrl: false };
  if (/^[@-_a-z]$/.test(data)) return { data: String.fromCharCode(data.charCodeAt(0) & 0x1f), ctrl: false };
  return { data, ctrl: false };
}

// shortHeight is the body's height in px while a keyboard covers the page, or
// null for its usual one. v is the window's visualViewport: Safari leaves
// innerHeight as it was when its keyboard opens. A zoomed page sees less of
// itself with no keyboard, and a keyboard for a box elsewhere isn't the
// terminal's. innerHeight is a whole number, so at some of the browser's zooms
// height is a part of a pixel less with no keyboard.
export function shortHeight(v: { height: number; scale: number }, innerHeight: number, focused: boolean): number | null {
  return focused && v.scale === 1 && innerHeight - v.height > 1 ? v.height : null;
}
