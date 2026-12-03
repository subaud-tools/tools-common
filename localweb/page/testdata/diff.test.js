import { test, eq, assert, fixture } from './harness.js';
import { lineDiff, diffBox, sentences } from '/_kit/diff.js';
import * as kit from '/_kit/kit.js';
import { h } from '/_kit/dom.js';

const text = el => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();
const ops = hk => hk.lines.map(l => l.op[0] + l.text).join('|');
const rows = box => [...box.querySelectorAll('.kit-diff-lines > *')].map(el =>
  el.classList.contains('kit-dl')
    ? `${el.className}:${[...el.children].map(c => c.textContent).join('/')}`
    : `${el.className}:${el.textContent}`);

// diazo's internal/record/diff_test.go TestLineDiffFoldsWhatDidntChange.
test('lineDiff folds what did not change, with each hunk under its section', () => {
  const a = ['# Title', '', '## One'];
  for (let i = 0; i < 20; i++) a.push(`line ${i}`);
  a.push('## Two');
  for (let i = 20; i < 40; i++) a.push(`line ${i}`);
  const b = [...a];
  b[5] = 'line 2, reworded'; // under One
  b.splice(30, 0, 'new'); // under Two
  const d = lineDiff(a.join('\n') + '\n', b.join('\n') + '\n');
  eq([d.added, d.removed, d.hunks.length], [2, 1, 2]);
  eq(d.hunks.map(x => x.section), ['One', 'Two']);
  let shown = d.after;
  for (const x of d.hunks) {
    shown += x.before + x.lines.length;
    assert(x.lines[0].op === 'same' && x.lines.at(-1).op === 'same', `a hunk without its context: ${ops(x)}`);
  }
  eq(shown, b.length + 1, 'folded and shown lines'); // every new line, and the one removed
});

test('lineDiff: a changed line is removed then added, with three lines of context and folds either side', () => {
  const a = 'a\nb\nc\nd\ne\nf\ng\nh\ni\n';
  const d = lineDiff(a, a.replace('e\n', 'E\n'));
  eq([d.added, d.removed, d.after], [1, 1, 1]);
  eq(d.hunks.length, 1);
  eq(d.hunks[0].before, 1);
  eq(ops(d.hunks[0]), 'sb|sc|sd|de|aE|sf|sg|sh');
});

test('lineDiff: added and removed lines alone', () => {
  const add = lineDiff('a\nb\n', 'a\nb\nc\n');
  eq([add.added, add.removed], [1, 0]);
  eq(ops(add.hunks[0]), 'sa|sb|ac');
  const del = lineDiff('a\nb\nc\n', 'b\nc\n');
  eq([del.added, del.removed], [0, 1]);
  eq(ops(del.hunks[0]), 'da|sb|sc');
  const fromNothing = lineDiff('', 'x\ny');
  eq([fromNothing.added, fromNothing.removed, fromNothing.after], [2, 0, 0]);
  eq(ops(fromNothing.hunks[0]), 'ax|ay');
});

test('lineDiff: changes close together share a hunk; far apart, the lines between are folded', () => {
  const a = Array.from({ length: 30 }, (_, i) => `l${i}`);
  const near = [...a];
  near[5] = 'X';
  near[11] = 'Y'; // 5 unchanged between: within two contexts
  eq(lineDiff(a.join('\n'), near.join('\n')).hunks.length, 1);
  const far = [...a];
  far[5] = 'X';
  far[20] = 'Y';
  const d = lineDiff(a.join('\n'), far.join('\n'));
  eq(d.hunks.length, 2);
  eq([d.hunks[0].before, d.hunks[1].before, d.after], [2, 8, 6]);
});

test('lineDiff: no change is no hunks, every line folded', () => {
  const d = lineDiff('a\nb\n', 'a\nb\n');
  eq([d.added, d.removed, d.hunks, d.after], [0, 0, [], 2]);
  eq(lineDiff('', '').hunks, []);
});

test('lineDiff: each line carries its old and new numbers', () => {
  const d = lineDiff('a\nb\nc\n', 'a\nB\nc\nd\n');
  eq(d.hunks[0].lines.map(l => [l.op, l.old ?? null, l.new ?? null]), [
    ['same', 1, 1], ['del', 2, null], ['add', null, 2], ['same', 3, 3], ['add', null, 4],
  ]);
});

test('lineDiff: the section is the nearest heading above the change, a removed heading not counted', () => {
  const a = '## One\nx\n## Two\ny\nz\n';
  eq(lineDiff(a, a.replace('y\n', 'Y\n')).hunks[0].section, 'Two');
  eq(lineDiff('intro\nx\n', 'intro\nX\n').hunks[0].section, '');
  eq(lineDiff('#hashtag\nx\n', '#hashtag\nX\n').hunks[0].section, '', 'a # without a space is not a heading');
  // A heading removed in the first hunk is not the section of the second.
  const long = ['## A', ...Array.from({ length: 12 }, (_, i) => `p${i}`), 'q'];
  const b = ['## B', ...long.slice(1, -1), 'Q'];
  const d = lineDiff(long.join('\n'), b.join('\n'));
  eq(d.hunks.map(x => x.section), ['', 'B']);
});

test('lineDiff: sections false names none; a function names them from a line', () => {
  const a = '## One\nx\n';
  eq(lineDiff(a, '## One\nX\n', { sections: false }).hunks[0].section, '');
  const group = l => (l.startsWith('[') ? l.slice(1, -1) : null);
  eq(lineDiff('[What you said]\nx\n', '[What you said]\nX\n', { sections: group }).hunks[0].section, 'What you said');
});

test('lineDiff: context sets how many unchanged lines show', () => {
  const a = 'a\nb\nc\nd\ne\n';
  const d = lineDiff(a, a.replace('c\n', 'C\n'), { context: 1 });
  eq(ops(d.hunks[0]), 'sb|dc|aC|sd');
  eq([d.hunks[0].before, d.after], [1, 1]);
});

test('diffBox: head, why, then the lines with signs, struck removals and folds', () => {
  const box = diffBox({
    head: 'Changed since you confirmed it: 1 line',
    why: h('span', null, 'Why: ', h('a', { href: '#DCSN1' }, 'DCSN1')),
    a: 'a\nb\nc\nd\ne\nf\ng\nh\ni\n',
    b: 'a\nb\nc\nd\nE\nf\ng\nh\ni\n',
  });
  fixture().append(box);
  eq([box.tagName, box.className], ['SECTION', 'kit-diff']);
  eq(box.getAttribute('aria-label'), 'Changed since you confirmed it: 1 line');
  eq([...box.children].map(c => c.className), ['kit-diff-head', 'kit-diff-why', 'kit-diff-lines']);
  eq(text(box.querySelector('.kit-diff-why')), 'Why: DCSN1');
  assert(box.querySelector('.kit-diff-why a[href="#DCSN1"]'), 'the why keeps its link');
  eq(rows(box), [
    'kit-fold:1 line unchanged',
    'kit-dl same:/b', 'kit-dl same:/c', 'kit-dl same:/d',
    'kit-dl del:−/e', 'kit-dl add:+/E',
    'kit-dl same:/f', 'kit-dl same:/g', 'kit-dl same:/h',
    'kit-fold:1 line unchanged',
  ]);
  const del = box.querySelector('.kit-dl.del .kit-t');
  eq(getComputedStyle(del).textDecorationLine, 'line-through');
  assert(getComputedStyle(box.querySelector('.kit-dl.add')).backgroundColor !== getComputedStyle(box.querySelector('.kit-dl.same')).backgroundColor, 'an added line is tinted');
});

test('diffBox: a why string; no head or why when not given', () => {
  const withWhy = diffBox({ why: 'Why: your note', a: 'a\n', b: 'b\n' });
  eq([...withWhy.children].map(c => c.className), ['kit-diff-why', 'kit-diff-lines']);
  eq(text(withWhy.querySelector('.kit-diff-why')), 'Why: your note');
  eq([...diffBox({ a: 'a\n', b: 'b\n' }).children].map(c => c.className), ['kit-diff-lines']);
});

test('diffBox: folds before, between and after hunks, each hunk under its section heading', () => {
  const a = ['# T', '## One', ...Array.from({ length: 12 }, (_, i) => `x${i}`), '## Two', ...Array.from({ length: 12 }, (_, i) => `y${i}`)];
  const b = [...a];
  b[7] = 'X5';
  b[20] = 'Y5';
  const box = diffBox({ a: a.join('\n'), b: b.join('\n') });
  const got = rows(box).filter(r => !r.startsWith('kit-dl'));
  eq(got, [
    'kit-fold:4 lines unchanged',
    'kit-diff-section:One',
    'kit-fold:6 lines unchanged',
    'kit-diff-section:Two',
    'kit-fold:3 lines unchanged',
  ]);
});

test('diffBox: a diff given whole is drawn as it is', () => {
  const d = lineDiff('a\n', 'b\n');
  eq(rows(diffBox({ diff: d })), ['kit-dl del:−/a', 'kit-dl add:+/b']);
});

test('diffBox: no change says so in the tool\'s words, and is nothing without them', () => {
  const box = diffBox({ a: 'same\n', b: 'same\n', numbers: true, none: 'No change: the file stays as it is.' });
  eq(box.className, 'kit-diff numbered');
  eq([...box.children].map(c => c.className), ['kit-diff-none']);
  eq(text(box), 'No change: the file stays as it is.');
  eq(diffBox({ a: 'same\n', b: 'same\n' }), null);
});

test('diffBox: numbers draw the old and new columns, and the section line gives the lines', () => {
  const a = '# Rules\n\n- Always run the suite.\n- Use worktrees.\n';
  const b = '# Rules\n\n- Run the suite for code.\n- Use worktrees.\n';
  const off = diffBox({ a, b });
  assert(!off.querySelector('.kit-n'), 'numbers are off by default');
  eq(off.querySelector('.kit-dl').children.length, 2);
  const on = diffBox({ a, b, numbers: true });
  eq(on.className, 'kit-diff numbered');
  eq(rows(on), [
    'kit-diff-section:@@ lines 1–4 · Rules',
    'kit-dl same:1/1//# Rules',
    'kit-dl same:2/2//',
    'kit-dl del:3//−/- Always run the suite.',
    'kit-dl add:/3/+/- Run the suite for code.',
    'kit-dl same:4/4//- Use worktrees.',
  ]);
  eq(rows(diffBox({ a: 'a\n', b: 'b\n', numbers: true }))[0], 'kit-diff-section:@@ line 1');
});

test('diffBox: a marked old line is drawn with ! and the mark class', () => {
  const box = diffBox({ a: 'a\nb\nc\n', b: 'a\nB\nc\n', numbers: true, marks: new Set([2, 3]) });
  eq(rows(box).slice(1), [
    'kit-dl same:1/1//a',
    'kit-dl del mark:2//!/b',
    'kit-dl add:/2/+/B',
    'kit-dl same:3/3//c',
  ]);
  const plain = diffBox({ a: 'a\n', b: 'b\n' });
  fixture().append(box, plain);
  const mark = getComputedStyle(box.querySelector('.kit-dl.mark')).backgroundColor;
  const del = getComputedStyle(plain.querySelector('.kit-dl.del')).backgroundColor;
  assert(mark !== del, `a marked line has its own tint: ${mark}`);
});

test('diffBox: removed and added text reach a screen reader as del and ins, and a node head still labels the box', () => {
  const head = document.createElement('span');
  head.append('Changed since you approved it: 2 lines');
  const box = diffBox({ head, a: 'a\nb\n', b: 'a\nB\n' });
  fixture().append(box);
  eq(box.querySelector('.kit-dl.del .kit-t').tagName, 'DEL');
  eq(box.querySelector('.kit-dl.add .kit-t').tagName, 'INS');
  eq(box.querySelector('.kit-dl.same .kit-t').tagName, 'SPAN');
  eq(getComputedStyle(box.querySelector('.kit-dl.add .kit-t')).textDecorationLine, 'none');
  eq(box.getAttribute('aria-label'), 'Changed since you approved it: 2 lines');
});

// words: a removed line paired with its added line, word by word.
const pieces = l => l.pieces.map(p => p.op[0] + p.text).join('|');

test('lineDiff words: a two-word change in a long line is one edit, with its pieces', () => {
  const a = 'intro\nAccuracy is checked once a day on its own schedule, daily by default and settable.\noutro\n';
  const b = 'intro\nAccuracy is checked twice a week on its own schedule, daily by default and settable.\noutro\n';
  const d = lineDiff(a, b, { words: true });
  eq(ops(d.hunks[0]), 'sintro|eAccuracy is checked twice a week on its own schedule, daily by default and settable.|soutro');
  const e = d.hunks[0].lines[1];
  eq([e.old, e.new], [2, 2]);
  eq(e.was, 'Accuracy is checked once a day on its own schedule, daily by default and settable.');
  eq(pieces(e), 'sAccuracy is checked |donce|atwice|s a |dday|aweek|s on its own schedule, daily by default and settable.');
  // Changed words with only a space between them are drawn as one piece.
  const two = lineDiff('run it once daily, then stop\n', 'run it twice weekly, then stop\n', { words: true });
  eq(pieces(two.hunks[0].lines[0]), 'srun it |donce daily|atwice weekly|s, then stop');
});

test('lineDiff words: a rewrite past three pieces stays removed then added', () => {
  const d = lineDiff('the quick brown fox jumps over the lazy dog\n', 'a quick red fox leaps over one lazy cat\n', { words: true });
  eq(ops(d.hunks[0]), 'dthe quick brown fox jumps over the lazy dog|aa quick red fox leaps over one lazy cat');
  // Three pieces is still an edit.
  const three = lineDiff('the quick brown fox jumps over the lazy dog\n', 'a quick red fox leaps over the lazy dog\n', { words: true });
  eq(three.hunks[0].lines.map(l => l.op), ['edit']);
});

test('lineDiff words: removed lines pair with added lines in order, the rest stay removed', () => {
  const a = 'x\none line here\ntwo line here\nthree line here\ny\n';
  const b = 'x\none line there\ntwo line there\ny\n';
  const d = lineDiff(a, b, { words: true });
  eq(d.hunks[0].lines.map(l => [l.op, l.old ?? null, l.new ?? null]), [
    ['same', 1, 1], ['edit', 2, 2], ['edit', 3, 3], ['del', 4, null], ['same', 5, 4],
  ]);
  eq(d.hunks[0].lines[2].was, 'two line here');
  eq([d.added, d.removed], [2, 3], 'an edit counts as one added and one removed');
});

test('lineDiff words: a pair that fails keeps today\'s order, removals then additions', () => {
  const a = 'x\nthe quick brown fox jumps over the lazy dog\nalpha beta gamma delta epsilon zeta eta\ny\n';
  const b = 'x\na quick red fox leaps over one lazy cat\none two three four five six seven\ny\n';
  eq(ops(lineDiff(a, b, { words: true }).hunks[0]), ops(lineDiff(a, b).hunks[0]));
});

test('lineDiff words: a removed line above a changed one stays removed, and the changed line is one edit', () => {
  const d = lineDiff('x\nfoo bar\nthe quick brown fox\ny\n', 'x\nthe quick brown cat\ny\n', { words: true });
  eq(ops(d.hunks[0]), 'sx|dfoo bar|ethe quick brown cat|sy');
  eq(d.hunks[0].lines[2].was, 'the quick brown fox');
});

test('lineDiff words: a blank line against new text stays removed then added', () => {
  eq(ops(lineDiff('x\n\ny\n', 'x\nnew text here\ny\n', { words: true }).hunks[0]), 'sx|d|anew text here|sy');
});

test('lineDiff words: a line inserted in a run does not drag the lines after it into wrong pairs', () => {
  const a = 'x\nAlpha one is here.\nBeta two is here.\ny\n';
  const b = 'x\nAlpha one is there.\nGamma totally new line.\nBeta two is there.\ny\n';
  eq(ops(lineDiff(a, b, { words: true }).hunks[0]), 'sx|eAlpha one is there.|aGamma totally new line.|eBeta two is there.|sy');
});

test('lineDiff: without words a changed line is never an edit', () => {
  const a = 'Accuracy is checked once a day.\n';
  const b = 'Accuracy is checked twice a day.\n';
  eq(ops(lineDiff(a, b).hunks[0]), 'dAccuracy is checked once a day.|aAccuracy is checked twice a day.');
  eq(JSON.stringify(lineDiff(a, b, { words: false })), JSON.stringify(lineDiff(a, b)));
});

test('diffBox words: an edit is one ~ row, its text plain, then struck, then added', () => {
  const a = 'intro\nRun aws sso login --profile fde now\noutro\n';
  const b = 'intro\nRun aws sso login --profile fde-admin today\noutro\n';
  const box = diffBox({ a, b, words: true });
  fixture().append(box);
  eq(rows(box), [
    'kit-dl same:/intro',
    'kit-dl edit:~/Run aws sso login --profile fde-admin nowtoday',
    'kit-dl same:/outro',
  ]);
  const t = box.querySelector('.kit-dl.edit .kit-t');
  eq([...t.childNodes].map(n => `${n.nodeName}:${n.textContent}`), [
    '#text:Run aws sso login --profile fde', 'INS:-admin', '#text: ', 'DEL:now', 'INS:today',
  ]);
  eq(getComputedStyle(t.querySelector('del')).textDecorationLine, 'line-through');
  eq(getComputedStyle(t.querySelector('ins')).textDecorationLine, 'none');
  eq(getComputedStyle(t).textDecorationLine, 'none', 'the unchanged words are not struck');
  const tint = el => getComputedStyle(el).backgroundColor;
  assert(tint(t.querySelector('del')) !== tint(t.querySelector('ins')), 'removed and added words have their own tints');
  const sign = box.querySelector('.kit-dl.edit .kit-sign');
  assert(getComputedStyle(sign).color !== getComputedStyle(box.querySelector('.kit-dl.same .kit-sign')).color, 'the ~ is in the signal colour');
});

test('diffBox: unit names what the folds count', () => {
  const a = Array.from({ length: 12 }, (_, i) => `s${i + 1}`).join('\n');
  const box = diffBox({ a, b: a.replace('s6', 'S6'), unit: 'sentence' });
  eq(rows(box).filter(r => r.startsWith('kit-fold')), ['kit-fold:2 sentences unchanged', 'kit-fold:3 sentences unchanged']);
  const one = diffBox({ diff: lineDiff('a\nb\nc\n', 'a\nB\nc\n', { context: 0, unit: 'sentence' }) });
  eq(rows(one).filter(r => r.startsWith('kit-fold')), ['kit-fold:1 sentence unchanged', 'kit-fold:1 sentence unchanged']);
  eq(rows(diffBox({ diff: lineDiff('a\nb\nc\n', 'a\nB\nc\n', { context: 0 }) }))[0], 'kit-fold:1 line unchanged');
});

test('diffBox words: with numbers, a diff computed with words draws as today', () => {
  const a = '# Rules\n\n- Always run the suite.\n- Use worktrees.\n';
  const b = '# Rules\n\n- Run the suite for code.\n- Use worktrees.\n';
  const today = rows(diffBox({ a, b, numbers: true, marks: new Set([3]) }));
  eq(rows(diffBox({ diff: lineDiff(a, b, { words: true }), numbers: true, marks: new Set([3]) })), today);
  eq(rows(diffBox({ a, b, words: true, numbers: true, marks: new Set([3]) })), today);
  // Two edits in a run draw as both removals, then both additions.
  const a2 = 'x\none line here\ntwo line here\nthree line here\ny\n';
  const b2 = 'x\none line there\ntwo line there\ny\n';
  eq(rows(diffBox({ diff: lineDiff(a2, b2, { words: true }), numbers: true })), rows(diffBox({ a: a2, b: b2, numbers: true })));
});

// A settled line like TOPIC4's in the spec's mockup: five sentences.
const TOPIC4 = 'Monitoring is for Fundamental, in MLflow, in two checks on the shared coordinator. '
  + 'Inputs are checked at the end of every prediction run, e.g. this one, against a training profile (hashed, only the model\'s columns). '
  + 'Accuracy is checked on its own schedule, with the follow-ups recorded for later (LATER17) as they come. '
  + 'Is it daily? "Daily by default," and settable!';

test('sentences: prose splits into one sentence per line', () => {
  eq(sentences(TOPIC4).split('\n'), [
    'Monitoring is for Fundamental, in MLflow, in two checks on the shared coordinator.',
    'Inputs are checked at the end of every prediction run, e.g. this one, against a training profile (hashed, only the model\'s columns).',
    'Accuracy is checked on its own schedule, with the follow-ups recorded for later (LATER17) as they come.',
    'Is it daily?',
    '"Daily by default," and settable!',
  ]);
  assert(kit.sentences === sentences, 'kit.js exports sentences');
});

test('sentences: e.g. and a bracket inside a sentence do not split it; a bracket opening one does', () => {
  eq(sentences('Use a short name, e.g. this one. Then stop.').split('\n'), ['Use a short name, e.g. this one.', 'Then stop.']);
  eq(sentences('Kept for later (LATER17) as noted.'), 'Kept for later (LATER17) as noted.');
  eq(sentences('Done. (LATER17) follows it.').split('\n'), ['Done.', '(LATER17) follows it.']);
  eq(sentences('Version 1.2 ships. 3 of them.'), 'Version 1.2 ships. 3 of them.');
});

test('sentences: a paragraph break is kept as its own boundary', () => {
  eq(sentences('One here. Two here.\n\nThree here.\n'), 'One here.\nTwo here.\n\nThree here.');
  eq(sentences('One here.\n\n\nTwo here.'), 'One here.\n\nTwo here.', 'blank lines are one break');
  eq(sentences(''), '');
  // The break keeps a sentence from one paragraph off another in the diff.
  const d = lineDiff(sentences('A one. A two.\n\nB one.'), sentences('A one. A two, changed.\n\nB one.'), { words: true, unit: 'sentence' });
  eq(d.hunks[0].lines.map(l => l.op), ['same', 'edit', 'same', 'same']);
});
