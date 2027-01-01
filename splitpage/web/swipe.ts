// A swipe in the terminal, as wheel steps.

// How many lines a finger moves for one wheel step: what tmux scrolls for one.
export const linesPerStep = 5;

// steps says how many wheel steps a finger's move from `from` to `to` makes
// (negative scrolls back, as deltaY does), and where the next move counts from.
export function steps(from: number, to: number, lineHeight: number): { steps: number; from: number } {
  const step = lineHeight * linesPerStep;
  const n = Math.trunc((from - to) / step) || 0; // never -0
  return { steps: n, from: from - n * step };
}
