// A swipe in the terminal, as wheel steps.

// How many lines a finger moves for one wheel step. pi moves one line for each,
// so its text stays under the finger. tmux's own scrollback moves five.
export const linesPerStep = 1;

// steps says how many wheel steps a finger's move from `from` to `to` makes
// (negative scrolls back, as deltaY does), and where the next move counts from.
export function steps(from: number, to: number, lineHeight: number): { steps: number; from: number } {
  const step = lineHeight * linesPerStep;
  const n = Math.trunc((from - to) / step) || 0; // never -0
  return { steps: n, from: from - n * step };
}
