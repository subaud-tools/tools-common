// A swipe in the terminal, as wheel steps.

// How many lines a finger moves for one wheel step. tmux scrolls five for one, so
// its text runs ahead of the finger: at the finger's own speed the owner found
// it too slow on an iPad.
export const linesPerStep = 2;

// steps says how many wheel steps a finger's move from `from` to `to` makes
// (negative scrolls back, as deltaY does), and where the next move counts from.
export function steps(from: number, to: number, lineHeight: number): { steps: number; from: number } {
  const step = lineHeight * linesPerStep;
  const n = Math.trunc((from - to) / step) || 0; // never -0
  return { steps: n, from: from - n * step };
}
