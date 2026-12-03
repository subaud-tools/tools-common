// diff.js: what changed between two texts, line by line, and the box that
// draws it (from diazo's internal/record/diff.go LineDiff and web/docs.ts
// diffView; the numbers and marks from sift's file diff). The diff is
// computed in the browser, so a page can diff a version the server has not
// seen. Styled by kit.css (.kit-diff).
import { h } from './dom.js';

// cells caps the table the line diff fills (old by new lines, after the
// common start and end are cut); a bigger change is shown as every line
// removed and added.
const CELLS = 4_000_000;

// headingOf is a markdown heading's text, or null.
function headingOf(line) {
  const t = line.replace(/^#+/, '');
  if (t === line || !t.startsWith(' ')) return null;
  return t.trim();
}

// lines splits s into its lines, without a last empty one.
function lines(s) {
  if (!s) return [];
  return (s.endsWith('\n') ? s.slice(0, -1) : s).split('\n');
}

// middle is the ops of a and b that share no first or last line: the longest
// common subsequence kept, the rest removed then added.
function middle(a, b, out) {
  if (a.length * b.length > CELLS) {
    for (const l of a) out.push({ op: 'del', text: l });
    for (const l of b) out.push({ op: 'add', text: l });
    return;
  }
  // lcs[i*w+j] is the longest common subsequence of a[i:] and b[j:].
  const w = b.length + 1;
  const lcs = new Int32Array((a.length + 1) * w);
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      lcs[i * w + j] = a[i] === b[j]
        ? lcs[(i + 1) * w + j + 1] + 1
        : Math.max(lcs[(i + 1) * w + j], lcs[i * w + j + 1]);
    }
  }
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      out.push({ op: 'same', text: a[i] });
      i++;
      j++;
    } else if (j === b.length || (i < a.length && lcs[(i + 1) * w + j] >= lcs[i * w + j + 1])) {
      out.push({ op: 'del', text: a[i] });
      i++;
    } else {
      out.push({ op: 'add', text: b[j] });
      j++;
    }
  }
}

// diffOps is b against a as one op per line, each with its old and new
// line numbers.
function diffOps(a, b) {
  let p = 0;
  while (p < a.length && p < b.length && a[p] === b[p]) p++;
  let q = 0;
  while (q < a.length - p && q < b.length - p && a[a.length - 1 - q] === b[b.length - 1 - q]) q++;
  const out = a.slice(0, p).map(text => ({ op: 'same', text }));
  middle(a.slice(p, a.length - q), b.slice(p, b.length - q), out);
  for (const text of a.slice(a.length - q)) out.push({ op: 'same', text });
  let o = 0;
  let n = 0;
  for (const l of out) {
    if (l.op !== 'add') l.old = ++o;
    if (l.op !== 'del') l.new = ++n;
  }
  return out;
}

// PIECES is how many changed pieces a pair of lines may have and still be
// drawn as one edited line (galley's rule, measured on 174 real revisions:
// past three, the line reads better struck and added whole).
const PIECES = 3;

// TOKEN splits a line into words, runs of spaces and single marks, so the
// tokens joined give the line back.
const TOKEN = /\s+|[\p{L}\p{N}_]+|[^\s\p{L}\p{N}_]/gu;

// wordPieces is b against a word by word: how many pieces changed (a piece
// is one run of changed tokens, a space left as it was ending it) and the
// runs of same, del and add text to draw, in order, each changed piece as
// its del then its add. A replaced piece and the piece after it, with only
// spaces between them, are drawn as one, the spaces in both.
function wordPieces(a, b) {
  const ops = [];
  middle(a.match(TOKEN) ?? [], b.match(TOKEN) ?? [], ops);
  const out = [];
  let count = 0;
  let del = '';
  let add = '';
  const flush = () => {
    if (del) out.push({ op: 'del', text: del });
    if (add) out.push({ op: 'add', text: add });
    del = '';
    add = '';
  };
  for (let i = 0; i < ops.length;) {
    if (ops[i].op !== 'same') {
      if (i === 0 || ops[i - 1].op === 'same') count++;
      if (ops[i].op === 'del') del += ops[i].text;
      else add += ops[i].text;
      i++;
      continue;
    }
    let j = i;
    let same = '';
    while (j < ops.length && ops[j].op === 'same') same += ops[j++].text;
    if (del && add && j < ops.length && !same.trim()) {
      del += same;
      add += same;
    } else {
      flush();
      out.push({ op: 'same', text: same });
    }
    i = j;
  }
  flush();
  return { pieces: out, count };
}

// PAIR_MIN is how alike two lines must be to pair (galley's pairMin):
// below it they are unrelated text that happens to sit in the same place.
const PAIR_MIN = 0.35;

// WORD is galley's Words: runs of word characters, and every other
// non-space character on its own.
const WORD = /[\p{L}\p{Nd}_]+|[^\s\p{L}\p{Nd}_]/gu;

// matchingSize is how many items a and b share in difflib's
// SequenceMatcher (no junk, no autojunk): the longest matching block,
// earliest in a then in b, and the same either side of it, as galley's
// seqmatch.go ports it.
function matchingSize(a, b) {
  const b2j = new Map();
  b.forEach((e, j) => {
    if (!b2j.has(e)) b2j.set(e, []);
    b2j.get(e).push(j);
  });
  let total = 0;
  const queue = [[0, a.length, 0, b.length]];
  while (queue.length) {
    const [alo, ahi, blo, bhi] = queue.pop();
    let besti = alo;
    let bestj = blo;
    let best = 0;
    let j2len = new Map();
    for (let i = alo; i < ahi; i++) {
      const next = new Map();
      for (const j of b2j.get(a[i]) ?? []) {
        if (j < blo) continue;
        if (j >= bhi) break;
        const k = (j2len.get(j - 1) ?? 0) + 1;
        next.set(j, k);
        if (k > best) [besti, bestj, best] = [i - k + 1, j - k + 1, k];
      }
      j2len = next;
    }
    if (!best) continue;
    total += best;
    if (alo < besti && blo < bestj) queue.push([alo, besti, blo, bestj]);
    if (besti + best < ahi && bestj + best < bhi) queue.push([besti + best, ahi, bestj + best, bhi]);
  }
  return total;
}

// ratio is difflib's similarity over two lines' words (galley's Ratio):
// twice the words they share over the words in both, 1 for two empty lines.
function ratio(a, b) {
  const wa = a.match(WORD) ?? [];
  const wb = b.match(WORD) ?? [];
  const n = wa.length + wb.length;
  return n ? (2 * matchingSize(wa, wb)) / n : 1;
}

// pairByLikeness is galley's pair: the removed lines aligned with the added
// ones in order by similarity, looking one ahead on both sides so an added
// line in the middle of a run is an addition rather than dragging every line
// after it into a wrong pair. Each step is [del, add] (a pair), [del, null]
// or [null, add].
function pairByLikeness(dels, adds) {
  const out = [];
  let i = 0;
  let j = 0;
  while (i < dels.length && j < adds.length) {
    const r = ratio(dels[i].text, adds[j].text);
    const altA = i + 1 < dels.length ? ratio(dels[i + 1].text, adds[j].text) : 0;
    const altB = j + 1 < adds.length ? ratio(dels[i].text, adds[j + 1].text) : 0;
    if (r >= PAIR_MIN && r >= altA && r >= altB) out.push([dels[i++], adds[j++]]);
    else if (altA > r && altA >= PAIR_MIN) out.push([dels[i++], null]);
    else if (altB > r && altB >= PAIR_MIN) out.push([null, adds[j++]]);
    else out.push([dels[i++], null], [null, adds[j++]]);
  }
  for (; i < dels.length; i++) out.push([dels[i], null]);
  for (; j < adds.length; j++) out.push([null, adds[j]]);
  return out;
}

// pairEdits pairs, in each run of removed lines followed by added lines,
// the removed lines with the added ones by similarity (pairByLikeness): a
// pair of PIECES changed pieces or fewer becomes one edit op; every other
// line keeps today's order, the removed lines before the added ones.
function pairEdits(lines) {
  const out = [];
  for (let i = 0; i < lines.length;) {
    if (lines[i].op !== 'del' && lines[i].op !== 'add') {
      out.push(lines[i++]);
      continue;
    }
    const dels = [];
    while (i < lines.length && lines[i].op === 'del') dels.push(lines[i++]);
    const adds = [];
    while (i < lines.length && lines[i].op === 'add') adds.push(lines[i++]);
    let held = [[], []];
    const flush = () => {
      out.push(...held[0], ...held[1]);
      held = [[], []];
    };
    for (const [d, a] of pairByLikeness(dels, adds)) {
      const w = d && a ? wordPieces(d.text, a.text) : null;
      if (w && w.count > 0 && w.count <= PIECES) {
        flush();
        out.push({ op: 'edit', text: a.text, was: d.text, pieces: w.pieces, old: d.old, new: a.new });
      } else {
        if (d) held[0].push(d);
        if (a) held[1].push(a);
      }
    }
    flush();
  }
  return out;
}

// lineDiff is the line diff of b against a: each run of changes with context
// unchanged lines either side, and the unchanged lines folded before each
// run and after the last. A run's section is the nearest heading above it
// (markdown's by default; sections false names none, a function names one
// from a line, or returns null). With words, a removed line and the added
// line it pairs with are one edit op when few words changed. A unit (line
// by default) is kept on the diff for the box's folds to count in.
export function lineDiff(a, b, { context = 3, sections, words = false, unit } = {}) {
  const head = sections === false ? () => null : typeof sections === 'function' ? sections : headingOf;
  const ops = diffOps(lines(a), lines(b));
  const d = { added: 0, removed: 0, hunks: [], after: 0 };
  let heading = '';
  let last = -1; // the index of the last op in a hunk
  for (let i = 0; i < ops.length;) {
    if (ops[i].op === 'same') {
      heading = head(ops[i].text) ?? heading;
      i++;
      continue;
    }
    const start = Math.max(i - context, last + 1);
    // The run goes on until more unchanged lines follow it than two hunks'
    // context would show.
    let end = i;
    for (let j = i; j < ops.length && j - end <= 2 * context; j++) {
      if (ops[j].op !== 'same') end = j;
    }
    const stop = Math.min(end + context, ops.length - 1);
    // The section is the last heading before the change, from the last
    // before start on.
    let section = heading;
    for (const o of ops.slice(start, i)) section = head(o.text) ?? section;
    const hunk = { section, before: start - (last + 1), lines: [] };
    for (const o of ops.slice(start, stop + 1)) {
      if (o.op === 'add') d.added++;
      if (o.op === 'del') d.removed++;
      if (o.op !== 'del') heading = head(o.text) ?? heading;
      hunk.lines.push(o);
    }
    if (words) hunk.lines = pairEdits(hunk.lines);
    d.hunks.push(hunk);
    last = stop;
    i = stop + 1;
  }
  d.after = ops.length - (last + 1);
  if (unit) d.unit = unit;
  return d;
}

const SIGN = { same: '', del: '−', add: '+', edit: '~' };

const fold = (n, unit) => (n ? h('div', { class: 'kit-fold' }, `${n} ${unit}${n === 1 ? '' : 's'} unchanged`) : null);

// unpaired is a hunk's lines as a diff without words has them: each edit
// back as its removed line and its added line, and in each run of changes
// the removed lines before the added ones.
function unpaired(lines) {
  const out = [];
  for (let i = 0; i < lines.length;) {
    if (lines[i].op === 'same') {
      out.push(lines[i++]);
      continue;
    }
    const dels = [];
    const adds = [];
    for (; i < lines.length && lines[i].op !== 'same'; i++) {
      const l = lines[i];
      if (l.op === 'edit') {
        dels.push({ op: 'del', text: l.was, old: l.old });
        adds.push({ op: 'add', text: l.text, new: l.new });
      } else (l.op === 'del' ? dels : adds).push(l);
    }
    out.push(...dels, ...adds);
  }
  return out;
}

// wordsOf is an edit's text: unchanged words plain, removed ones in del and
// added ones in ins.
const wordsOf = l => l.pieces.map(p => (p.op === 'same' ? p.text : h(TAG[p.op], null, p.text)));

// sectionLine is a hunk's heading: with numbers, the lines it spans (the old
// file's, or the new one's for a hunk of only added lines) and its section.
function sectionLine(hk, numbers) {
  let label = hk.section || '';
  if (numbers) {
    const olds = hk.lines.filter(l => l.old !== undefined);
    const ns = olds.length ? olds.map(l => l.old) : hk.lines.map(l => l.new);
    const [from, to] = [ns[0], ns.at(-1)];
    label = `@@ ${from === to ? `line ${from}` : `lines ${from}–${to}`}${label ? ` · ${label}` : ''}`;
  }
  return label ? h('div', { class: 'kit-diff-section' }, label) : null;
}

// TAG is each line's text element: a removed line is del and an added one
// ins, so a screen reader says which is which.
const TAG = { del: 'del', add: 'ins' };

// diffBox is the diff drawn: the tool's head and why, then each hunk under
// its section with the folds counted (in lines, or the unit given). An edit
// is one ~ row with its changed words marked; with numbers it is drawn as
// its removed line and its added line. With no change it is the tool's none
// words, or null without them.
export function diffBox({ head, why, diff, a, b, numbers = false, marks, none, words = false, unit } = {}) {
  const d = diff ?? lineDiff(a ?? '', b ?? '', words && !numbers ? { words } : {});
  const hunks = numbers ? (d.hunks ?? []).map(hk => ({ ...hk, lines: unpaired(hk.lines ?? []) })) : d.hunks ?? [];
  const noun = unit ?? d.unit ?? 'line';
  if (!hunks.length && !none) return null;
  const row = l => {
    const mark = l.op === 'del' && !!marks?.has(l.old);
    return h(
      'div',
      { class: `kit-dl ${l.op}${mark ? ' mark' : ''}` },
      numbers ? h('span', { class: 'kit-n', 'aria-hidden': 'true' }, l.old ? String(l.old) : '') : null,
      numbers ? h('span', { class: 'kit-n', 'aria-hidden': 'true' }, l.new ? String(l.new) : '') : null,
      h('span', { class: 'kit-sign', 'aria-hidden': 'true' }, mark ? '!' : SIGN[l.op]),
      l.op === 'edit' ? h('span', { class: 'kit-t' }, wordsOf(l)) : h(TAG[l.op] ?? 'span', { class: 'kit-t' }, l.text),
    );
  };
  return h(
    'section',
    { class: `kit-diff${numbers ? ' numbered' : ''}`, 'aria-label': typeof head === 'string' ? head : head?.textContent || undefined },
    head ? h('div', { class: 'kit-diff-head' }, head) : null,
    why ? h('div', { class: 'kit-diff-why' }, why) : null,
    hunks.length
      ? h(
        'div',
        { class: 'kit-diff-lines' },
        hunks.flatMap(hk => [fold(hk.before, noun), sectionLine(hk, numbers), ...(hk.lines ?? []).map(row)]),
        fold(d.after, noun),
      )
      : h('div', { class: 'kit-diff-none' }, none),
  );
}

// END is where a sentence ends: a full stop, question or exclamation mark,
// then spaces, then a capital letter or an opening quote or bracket.
const END = /(?<=[.?!])[ \t]+(?=[\p{Lu}"'“‘([{])/u;

// sentences is prose with one sentence per line, so a paragraph diffs
// sentence by sentence (with unit 'sentence'). A line break starts a new
// line and a paragraph break stays as one empty line between paragraphs.
export function sentences(text) {
  const out = [];
  for (const line of (text ?? '').split('\n')) {
    if (!line.trim()) {
      if (out.length && out.at(-1) !== '') out.push('');
      continue;
    }
    for (const s of line.trim().split(END)) out.push(s);
  }
  while (out.at(-1) === '') out.pop();
  return out.join('\n');
}
