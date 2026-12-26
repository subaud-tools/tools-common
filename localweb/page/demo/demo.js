import { demoRecord, DEMO } from './record.js';
import { h, bar, band, cardLine, settingLine, textField, pickField, chipPick, confirmBox, emptyCard, list, facts, card, buttons, codeBlock, fold, noteField, messagePill, MESSAGE_STATES, createKeys, initTheme, frame, narrowMode, lineTip, wireTip, indexRow, indexSection, thread, railTabs, draftList, stageTrack, workingLine, waitBadges, createDrafts, questionButton, QUESTIONS, sendBar, keepElsewhere, filterRow, statusPills, groupList, sortedList, needsPill, nextLine, arrive, renderMarkdown, decisionCard, repoPick, sheet, tagField, tags, createSelection, rowSlots, comboButton, copyButton, addWorkspaceForm, liveCard, joinedSwitch, screenPick, pinLayer, noteAt } from '/_kit/kit.js';

const MARK = `<svg viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#14161d"/><path d="M13 22H28M13 32H26M13 42H28" stroke="#9aa0ab" stroke-width="3.6" stroke-linecap="round"/><path d="M13 22H28" stroke="#d98f66" stroke-width="3.6" stroke-linecap="round"/><path d="M33 17V47" stroke="#d98f66" stroke-width="2.4"/><rect x="38" y="18" width="14" height="28" rx="3" fill="none" stroke="#d98f66" stroke-width="2.4"/></svg>`;
const mark = () => {
  const s = h('span');
  s.innerHTML = MARK; // a fixed, trusted literal
  return s.firstChild;
};

const app = document.getElementById('app');
const view = new URLSearchParams(location.search).get('view') || 'attention';

// ------------------------------------------------------------ casebook: attention
const ITEMS = [
  ['pr', 'bettor-help-platform#673', 'bump vitest from 4.1.10 to 5.0.0', '14d'],
  ['pr', 'bettor-help-platform#672', 'bump the minor-and-patch group (5 updates)', '14d'],
  ['pr', 'bettor-help-platform#671', 'bump eslint-plugin-simple-import-sort to 14', '14d'],
  ['pr', 'bettor-help-platform#670', 'bump the minor-and-patch group (3 updates)', '14d'],
  ['issue', 'muster#112', 'nudge intermittently fails to submit into Codex panes', '39d', 'pi proposes keep'],
  ['issue', 'codex-reviewer#4', 'Your plugin is featured on the HOL Registry', '86d'],
  ['issue', 'codex-reviewer#3', 'Add plugin icon for Codex marketplace display', '134d'],
  ['issue', 'cdk-create-ami#194', 'Updating an already creating image does not work', '3y'],
  ['pr', 'aws-samples/amazon-chime-sdk#241', 'fix: add basic IVR', '4y'],
].map(([kind, key, title, age, sub]) => ({ kind, key, title, age, sub }));

function attention(b) {
  const read = h('main', { class: 'kit-read' });
  const count = h('span', { class: 'kit-n' }, '0 selected');
  const l = list({
    label: 'attention',
    views: [
      { id: 'waiting', label: 'waiting on you', count: 46, on: true },
      { id: 'new', label: 'new', count: 131 },
      { id: 'due', label: 'due', count: 6 },
      { id: 'proposed', label: 'proposed', count: 18 },
      { id: 'board', label: '▦ board' },
    ],
    row: it => ({ key: `${it.kind} · ${it.key}`, title: it.title, meta: it.age, sub: it.sub, selectable: true }),
    onOpen: it => read.replaceChildren(item(it)),
    onSelect: sel => {
      count.textContent = `${sel.length} selected`;
      b.setPrimary(sel.length ? { label: `Decide ${sel.length}`, run() {} } : null);
    },
    foot: h('span', { style: 'display:contents' }, count, h('span', { style: 'margin-left:auto' }), buttons([{ label: 'make rule…' }])),
  });
  l.setItems(ITEMS);
  for (let i = 0; i < 4; i++) l.toggle(i);
  l.open(4);
  createKeys({ list: l });
  return [l.el, read];
}

// One line per message state, as a tool would write it under the pill.
const MESSAGE_LINES = {
  sent: 'mid-turn: read when this turn ends',
  with_agent: 'in pi · 2s ago',
  working: 'rewriting the understanding',
  answered: 'posted the corrected understanding',
  declined: 'already covered by DCSN2',
  failed: 'the folder is locked by another session',
  no_reply: 'the turn ended without a reply',
};

function item(it) {
  return h('div', { class: 'kit-doc' },
    h('div', { class: 'kit-kick' }, `${it.kind} · schuettc/${it.key} · incoming`),
    h('h1', { class: 'kit-h1' }, it.title),
    facts([['status', 'new'], ['waiting on you', it.age], ['opened', '2026-08-18'], ['last reply', 'none from you']]),
    h('p', null, "The Enter is absorbed by Codex's paste-burst heuristic."),
    card({ edge: 'agent', head: 'pi proposes · keep', body: h('span', null, 'Still valid after #151; the race is in ', h('code', null, 'nudge.go:88'), '.'), actions: [{ label: 'accept', fill: true }, { label: 'change…' }, { label: 'reject' }] }),
    h('div', { class: 'kit-label' }, 'card headers: the same height with or without a pill'),
    h('div', { style: 'display:grid; grid-template-columns:1fr 1fr; gap:14px' },
      card({ edge: 'signal', head: [h('span', { class: 'kit-card-crumb' }, 'build › build1'), h('span', { class: 'kit-pill wait' }, 'waiting · 4 of 6'), h('span', { class: 'kit-card-key' }, 'schuettc/cast/BUILD1')], body: 'With a pill.' }),
      card({ edge: 'signal', head: [h('span', { class: 'kit-card-crumb' }, 'build'), h('span', { class: 'kit-card-key' }, 'schuettc/cast/build')], body: 'Without one.' })),
    h('div', { class: 'kit-label' }, 'decide'),
    buttons([{ label: 'keep' }, { label: 'wait…' }, { label: 'watch…' }, { label: 'close', danger: true }, { label: 'ignore' }]),
    h('div', { class: 'kit-label' }, 'messages'),
    h('div', { style: 'display:flex; flex-wrap:wrap; gap:14px 22px' }, MESSAGE_STATES.map(({ state }) => messagePill(state, MESSAGE_LINES[state]))),
    h('div', { class: 'kit-label' }, 'evidence'),
    h('p', null, 'Linked branch ', h('code', null, 'fix/codex-enter'), ' exists locally, 0 unpushed.'),
    h('div', { class: 'kit-label' }, 'history'),
    h('p', null, h('code', null, '09-24'), ' pi ran ', h('code', null, 'gh issue view 112')));
}

// ------------------------------------------------------------------ cull: label
const TESTS = ['TestEnvLoadsDotenv', 'TestEnvRejectsWorldReadable', 'TestExecPassesKey', 'TestExecMissingKey', 'TestPopupCancel', 'TestPopupWritesAtomically']
  .map((name, i) => ({ name, file: i < 4 ? 'internal/creel/env_test.go' : 'internal/creel/popup_test.go', label: i < 2 ? ['keep', 'cut'][i] : '' }));

function source(name) {
  const body = Array.from({ length: 560 }, (_, i) => `\tif got := env.Get("KEY_${i}"); got != want[${i}] {\n\t\tt.Fatalf("KEY_${i} = %q, want %q", got, want[${i}])\n\t}`);
  return `func ${name}(t *testing.T) {\n\tdir := t.TempDir()\n${body.slice(0, 180).join('\n')}\n}\n`;
}

function labelView(b) {
  const read = h('main', { class: 'kit-read' });
  let open = null;
  const done = () => TESTS.filter(t => t.label).length;
  const l = list({
    label: 'label · blind',
    views: [
      { id: 'unlabeled', label: 'unlabeled', count: TESTS.length - done(), on: true },
      { id: 'keep', label: 'keep' }, { id: 'cut', label: 'cut' }, { id: 'review', label: 'review' },
    ],
    row: t => ({ key: `go · ${t.file}`, title: t.name, meta: t.label || '·' }),
    openOnMove: true,
    onOpen: t => { open = t; read.replaceChildren(test(t)); },
  });
  l.setItems(TESTS);
  l.open(2);
  const history = [];
  const setLabel = v => {
    if (!open) return;
    history.push([open, open.label]);
    open.label = v;
    l.setItems(TESTS);
    b.setCount('label', `${done()}/${TESTS.length}`);
    l.move(1);
  };
  const keys = createKeys({ list: l });
  keys.register({ keys: '1', label: 'keep', run: () => setLabel('keep'), group: 'label' });
  keys.register({ keys: '2', label: 'cut', run: () => setLabel('cut'), group: 'label' });
  keys.register({ keys: '3', label: 'review', run: () => setLabel('review'), group: 'label' });
  keys.register({ keys: 'n', label: 'note', run: () => document.querySelector('.kit-note')?.focus(), group: 'label' });
  keys.register({ keys: 'u', label: 'undo', group: 'label', run: () => {
    const last = history.pop();
    if (!last) return;
    last[0].label = last[1];
    l.setItems(TESTS);
    b.setCount('label', `${done()}/${TESTS.length}`);
  } });

  function test(t) {
    const src = source(t.name);
    return h('div', { class: 'kit-doc' },
      h('div', { class: 'kit-kick' }, `go · ${t.file}`),
      h('h1', { class: 'kit-h1' }, t.name),
      facts([['repo', 'schuettc/creel'], ['lines', String(src.split('\n').length - 1)], ['size', `${(src.length / 1024).toFixed(1)} KB`]]),
      h('div', { style: 'display: flex; align-items: center; gap: 6px' }, h('code', {}, t.file), copyButton({ text: t.file, label: 'Copy the file path' })),
      codeBlock(src, { start: 41 }),
      fold('setup', codeBlock('func newEnv(t *testing.T) *Env {\n\tt.Helper()\n\treturn &Env{dir: t.TempDir()}\n}\n', { start: 12 })),
      fold('code under test', codeBlock('func (e *Env) Get(k string) string {\n\treturn e.vals[k]\n}\n', { start: 88 })),
      h('div', { class: 'kit-label' }, 'label'),
      buttons([{ label: '1 keep', run: () => setLabel('keep') }, { label: '2 cut', danger: true, run: () => setLabel('cut') }, { label: '3 review', run: () => setLabel('review') }]),
      h('div', { class: 'kit-label' }, 'note'),
      noteField({ placeholder: 'why (n)', onCommit() {} }));
  }
  b.setCount('label', `${done()}/${TESTS.length}`);
  return [l.el, read];
}

// ----------------------------------------------- the parts tools share (diazo's)
function parts(tabbed) {
  const f = frame({
    name: 'kitdemo',
    left: { panel: 'index', label: 'The index' },
    centre: { label: 'The centre' },
    right: { panel: 'thread', label: 'Thread' },
    // The ⚙ Settings row at the left column's foot; a press marks it current,
    // as a tool's Settings view would.
    settings: { run: () => f.setSettingsCurrent(true) },
  });
  const more = h('button', { class: 'kit-ctl', type: 'button' }, 'a tip');
  const tip = lineTip('Opens on hover, focus or a tap, and no column clips it.');
  const box = h('span', { class: 'kit-tip-at' }, more, tip);
  wireTip(box, more, tip);
  f.centre.append(h('div', { class: 'kit-label' }, 'frame and tip'), box);
  f.centre.append(
    h('div', { class: 'kit-label' }, 'stage track'),
    workingLine({ text: 'Reading the last ten builds', slot: true }),
    stageTrack({
      label: 'Where this job stands',
      open() {},
      stages: [
        { key: 'baseline', label: 'Baseline', state: 'done', opens: 'baseline' },
        { key: 'findings', label: 'Findings', count: '3 of 5', state: 'now', live: true, opens: 'findings', detail: {
          title: 'Open',
          rows: [{ id: 'F1', text: 'Cache misses on every build', meta: 'needs you' }, { id: 'F4', text: 'Waiting on another finding', meta: 'waiting' }],
          note: 'Answer them in place.',
        } },
        { key: 'plan', label: 'Fix plan', state: 'flagged', opens: 'plan' },
        { key: 'verify', label: 'Verify', state: '' },
      ],
      after: waitBadges([{ text: 'waiting on you · 2', who: 'you' }, { text: 'waiting on Alex · 1', who: 'Alex' }]),
    }),
    h('div', { class: 'kit-label' }, 'stage track, parked'),
    stageTrack({
      label: 'Where this plan stands',
      parked: true,
      stages: [
        { key: 'start', label: 'Start', state: 'done' },
        { key: 'spec', label: 'Spec', state: 'done' },
        { key: 'plans', label: 'Plans', count: '1 to write', state: 'now' },
        { key: 'build', label: 'Build', state: '' },
      ],
      after: [h('span', { class: 'kit-meta' }, 'parked · waits on ASK2')],
    }));
  const drafts = createDrafts();
  const note = drafts.box('thread:F2', 'A note on this', 3);
  const chat = thread({
    id: 'F2',
    name: 'The row in front of you',
    key: 'demo/project/F2',
    messages: [
      { id: 1, from: 'agent', at: '2026-10-30T12:00:00Z', text: 'Measured on the last ten builds.' },
      { id: 2, from: 'user', at: '2026-10-30T12:05:00Z', words: 'your note', text: 'Which ten?' },
    ],
    agent: { name: 'Claude Code', state: 'working', working: 'Reading the runs', button: { label: 'Open', title: 'Open Claude Code' } },
    note: { el: note.el, box: note.box, send() {} },
  });
  f.rightBody.append(tabbed ? tabsDemo(f, chat).el : chat);
  f.centre.append(
    h('div', { class: 'kit-label' }, 'questions, drafts and Send'),
    buttons([
      questionButton({ label: QUESTIONS.explain, asked: false, run() {} }),
      questionButton({ label: QUESTIONS.smaller, asked: true, run() {} }),
      questionButton({ label: QUESTIONS.breaks, asked: false, run() {} }),
    ]),
    drafts.box('note:F1', 'A note on F1: it goes with your choice, or on its own.', 3).el);
  const select = id => f.centre.dataset.open = id;
  f.leftBody.append(
    indexSection({ name: 'Findings', open() {}, empty: '', rows: [
      indexRow({ id: 'F1', title: 'Cache misses on every build', meta: 'needs you', attention: true, select }),
      indexRow({ id: 'F2', title: 'The row in front of you', meta: 'measured', on: true, select }),
      indexRow({ id: 'F3', title: 'A draft waits for Send', meta: 'draft · A', draft: true, select }),
      indexRow({ id: 'F4', title: 'Waiting on another finding', meta: 'waiting on F1', waits: true, select }),
    ] }),
    indexSection({ name: 'Later', rows: [], empty: 'Nothing for later.' }),
    indexSection({ name: 'Artifacts', open() {}, empty: 'No files yet.', rows: [],
      action: h('button', { class: 'kit-chip', type: 'button', onclick() {} }, '+ Add') }));
  // A front page's band: the search at the title line's end, the status pills
  // on the second line and the grouped list's sort at its end (frontPage).
  f.band = band({ title: 'Reviews', beside: [h('span', { class: 'kit-meta' }, '4 open')], search: { placeholder: 'Search reviews', onInput() {} } });
  frontPage(f, f.band);
  needsDemo(f);
  proseDemo(f);
  f.foot(sendBar({ count: '1 of 2 answered', sends: 1, hint: 'Unanswered ones stay open.', discard() {}, send() {} }));
  return f;
}

// ?view=tabs: the right column with tabs, the thread in one and the drafts in
// the other. Where the drafts live, and what a press shows, are the tool's own.
function tabsDemo(f, chat) {
  let drafts = [
    { id: 'd1', quote: '“Deleted records are purged weekly”', text: 'Is weekly right? Legal said 72 hours.', meta: 'draft · goes with the next Send' },
    { id: 'd2', quote: '“open it to everyone in March”', text: 'Drop the month; we have no date yet.', meta: 'draft · goes with the next Send' },
  ];
  const shows = h('p', { class: 'kit-empty' }, 'Press a draft to show its item here.');
  const list = draftList({
    drafts,
    selected: 'd1',
    empty: 'Nothing drafted yet.',
    onEdit(id, text) { drafts = drafts.map(d => (d.id === id ? { ...d, text } : d)); },
    onDelete(id) {
      drafts = drafts.filter(d => d.id !== id);
      t.setCount('drafts', drafts.length);
      list.redraw({ drafts, selected: 'd1' });
    },
    onSelect(id) { shows.textContent = `Showing ${drafts.find(d => d.id === id).quote}`; },
  });
  const t = railTabs({
    name: 'kitdemo',
    open: 'drafts',
    tabs: [
      { id: 'drafts', label: 'Drafts', count: drafts.length, body: list.el },
      { id: 'chat', label: 'Chat', count: 2, body: chat },
    ],
  });
  f.centre.prepend(h('div', { class: 'kit-label' }, 'the item a draft is on'), shows);
  return t;
}

// What is on the list, and what opening an item shows, are the tool's own.
function needsDemo(f) {
  const items = [
    { id: 'F1', label: 'Decision: Cache misses on every build', detail: 'Choose one of three' },
    { id: 'reply', label: 'Question on the spec', detail: 'The agent is waiting for your reply' },
  ];
  const reply = h('textarea', { 'aria-label': 'A reply', placeholder: 'A reply' });
  const open = id => { if (id === 'reply') arrive(reply); };
  f.centre.append(
    h('div', { class: 'kit-label' }, 'what needs you: one, several, and the line after an answer'),
    h('p', null, needsPill({ items: items.slice(1), open }).el, ' ', needsPill({ items, open }).el),
    nextLine({ left: 1, next: items[1], open }),
    nextLine({ left: 0, open }),
    reply);
}

// Card and document text as markdown: what the text says is the tool's own.
function proseDemo(f) {
  const doc = h('div', { class: 'kit-prose' });
  doc.innerHTML = renderMarkdown([
    '### Rendered text',
    'Paragraphs, **bold**, `code`, [a link](https://subaud.tools) and a list:',
    '',
    '- raw HTML such as <b>this</b> shows as text',
    '- a [script link](javascript:alert(1)) is only its words',
    '',
    '| Build | Minutes |',
    '|---|---|',
    '| cold | 14 |',
    '| cached | 3 |',
  ].join('\n'));
  f.centre.append(h('div', { class: 'kit-label' }, 'markdown (renderMarkdown)'), doc);
}

// A decided card, as a record keeps it: what was chosen, what came since, and
// the agent's calls, one reversed. The pills and the presses are the tool's.
function decisionDemo() {
  return decisionCard({
    id: 'F2',
    head: { crumb: 'galley · fix plan · F2', state: h('span', { class: 'kit-pill kit-badge t-done' }, 'decided'), key: 'muda/galley/F2' },
    question: 'Should galley pin its Node version?',
    example: 'Today each CI run installs whatever Node the runner has, so the cache key changes and `npm ci` starts cold: **14 minutes** where a warm run takes 3.',
    options: [
      { id: 'A', title: 'Pin Node 22 in .nvmrc', pullsIn: 'One file, read by CI and by `nvm`.', includes: 'The `.nvmrc` file and `node-version-file` in the workflow.', recommended: true, chosen: true },
      { id: 'B', title: 'Not yet', pullsIn: 'Nothing; cold installs go on.' },
      { id: 'C', title: 'Exempt', pullsIn: 'A reason and a review date.' },
    ],
    since: [
      { at: '2026-11-03', text: 'Pull request #12 opened' },
      { at: '2026-11-05', text: 'Merged; the next ten runs took 3 minutes each' },
    ],
    recommendation: { option: 'A', why: 'It saves about **11 minutes** on every push for one line of config.' },
    next: 'A pull request with the file; the next ten runs are measured against the baseline.',
    calls: [
      { name: 'Which version', took: 'Node 22, the version the last green run used', instead: 'Node 20, the oldest still supported', why: 'Matching the last green run changes nothing else.', onReverse() {} },
      { name: 'Where it is read', took: 'The workflow reads `.nvmrc`', instead: 'The version written in the workflow', why: 'One place for CI and for local work.', reversed: true, onReverse() {} },
    ],
    evidence: [
      { text: 'Cold install, 14m 02s', source: 'run 11873024551', url: 'https://github.com/subaud-tools/galley/actions' },
      { text: 'The workflow has no node-version', source: '.github/workflows/ci.yml:18' },
    ],
  });
}

// Which ones are chosen is the tool's own, and so is the redraw after a press.
function frontPage(f, top) {
  const slot = h('div');
  const left = h('div');
  let projects = [];
  let statuses = [];
  const folded = ['built'];
  // A sorted list keeps its own order (kitdemo.sort); its rows name their place.
  const reviews = [
    { name: 'spec.md', place: 'tools-ops · docs', meta: 'waiting on you · 2 rounds · 1 h ago', you: true, at: 3 },
    { name: 'plan.md', place: 'tools-ops · plans', meta: 'with the agent · 1 round · 2 days ago', at: 1, found: ['in the text: …each ', 'Lambda', ' function gets its own role…'] },
    { name: 'guide-text.md', place: 'diazo · docs', meta: 'approved Nov 17 · 3 rounds · 5 min ago', at: 9 },
  ];
  const sorted = sortedList({
    name: 'kitdemo',
    orders: [
      { value: 'needs', label: 'needs you', compare: (a, b) => (b.you ? 1 : 0) - (a.you ? 1 : 0) || b.at - a.at },
      { value: 'recent', label: 'recent', compare: (a, b) => b.at - a.at },
      { value: 'name', label: 'name', compare: (a, b) => a.name.localeCompare(b.name) },
    ],
    items: reviews,
    row: r => indexRow({
      id: r.name, title: r.name, place: r.place, meta: r.meta, attention: r.you, select() {},
      found: r.found && h('span', {}, r.found[0], h('mark', {}, r.found[1]), r.found[2]),
    }),
    empty: 'No reviews open.',
    title: n => `${n} review${n === 1 ? '' : 's'}`,
  });
  // The same rows grouped: each group folds and moves (kitdemo-groups.*), sorted inside.
  const groupedReviews = sortedList({
    name: 'kitdemo-groups',
    orders: [
      { value: 'recent', label: 'recent', compare: (a, b) => b.at - a.at },
      { value: 'name', label: 'name', compare: (a, b) => a.name.localeCompare(b.name) },
    ],
    label: 'sort in groups',
    items: [...reviews, { name: 'old-notes.md', place: 'tools-ops · docs', meta: 'approved Nov 2', at: 0, done: true }],
    // each row's actions in fixed slots: an empty slot keeps its width, the
    // main action a combo button with its other ways under ▾, the danger last
    row: r => indexRow({
      id: r.name, title: r.name, place: r.place, meta: r.meta, select() {},
      extra: rowSlots([
        r.done ? null : h('button', { class: 'kit-btn', type: 'button' }, 'Share'),
        comboButton({ label: 'Open', fill: true, run() {}, more: r.done ? [] : [{ label: 'Open in a new tab', run() {} }, { label: 'Open its record', run() {} }] }),
        h('button', { class: 'kit-btn danger', type: 'button' }, 'Discard…'),
      ], [80, 96, 96]),
    }),
    empty: 'No reviews.',
    band: top,
    // tick boxes, and the actions for the ticked rows at the end of the band's
    // title line, each counting the ticked rows showing
    pick: {
      selection: createSelection(),
      id: r => r.name,
      noun: 'review',
      actions: [
        // counts only the ticked reviews that aren't done yet
        { label: 'Approve picked', action: 'approve-picked', fill: true, applies: r => !r.done, run() {} },
        { label: 'Discard picked', action: 'discard-picked', danger: true, confirm: ids => `${ids.join(', ')}. Their drafts go too.`, run() {} },
      ],
    },
    groups: {
      name: 'status',
      key: r => (r.you ? { key: 'needs', label: 'Needs you' } : r.done ? { key: 'done', label: 'Completed' } : { key: 'open', label: 'Open' }),
      order: ['needs', 'open', 'done'],
      uncounted: ['done'],
      folded: ['done'],
    },
  });
  const toggled = (on, v) => (!v ? [] : on.includes(v) ? on.filter(x => x !== v) : [...on, v]);
  const line = text => h('li', { class: 'kit-row' }, h('span', { class: 'kit-title' }, text));
  const draw = () => {
    left.replaceChildren(filterRow({
      label: 'Projects',
      items: [
        { value: 'diazo', label: 'diazo', count: 3, subs: [{ value: 'diazo/docs', label: 'docs', count: 2 }, { value: 'diazo/plans', label: 'plans', count: 1 }] },
        { value: 'sift', label: 'sift', count: 1 },
      ],
      chosen: projects,
      onToggle: v => { projects = toggled(projects, v); draw(); },
    }));
    const pills = statusPills({
      pills: [{ value: '', label: 'All', count: 4 }, { value: 'needs', label: 'Needs you', count: 1 }, { value: 'built', label: 'Built', count: 3 }, { value: 'parked', label: 'Parked', count: 0 }],
      chosen: statuses,
      onToggle: v => { statuses = toggled(statuses, v); draw(); },
    });
    // with a band the pills are its second line, as a front page has them
    if (top) top.setUnder([pills]);
    slot.replaceChildren(
      ...(top ? [] : [pills]),
      groupList({
        groups: [
          { key: 'needs', title: 'Needs you', edge: 'signal', rows: [line('Cache misses on every build')], empty: 'Nothing is waiting on you.' },
          { key: 'waiting', title: 'Waiting', rows: [], empty: 'Nothing is waiting on anyone.' },
          { key: 'built', title: 'Built', rows: [line('The server standard'), line('The shared store'), line('The page parts')], empty: 'Nothing is built yet.' },
        ],
        folded,
        onFold(key, on) {
          folded.splice(0, folded.length, ...folded.filter(k => k !== key), ...(on ? [key] : []));
        },
      }));
  };
  draw();
  f.leftBody.append(left);
  f.centre.append(h('div', { class: 'kit-label' }, 'the front page: filter rows and groups that fold (its status pills, search and sort are in the band)'), slot,
    h('div', { class: 'kit-label' }, 'or one sorted list: the sort switch over one card, each row naming its place'), sorted.el,
    h('div', { class: 'kit-label' }, 'or groups that fold and move, the rows sorted inside each'), groupedReviews.el);
}

// ?view=sendshort|sendlong: a short and a long page of drafts, the send bar
// locked to the centre's foot by frame's foot, to look at 1280 and 390 wide.
// The cards are in a centred wrapper, as muda's and cull's centres are.
function sendPage(long) {
  const f = frame({
    name: 'kitdemo',
    left: { panel: 'index', label: 'The index' },
    centre: { label: 'Cards' },
    right: { panel: 'thread', label: 'Thread' },
  });
  const drafts = createDrafts();
  f.leftBody.append(indexSection({ name: 'Findings', open() {}, empty: 'Nothing yet.', rows: [] }));
  f.rightBody.append(h('p', { class: 'kit-meta', style: 'padding:16px' }, 'The thread.'));
  const wrap = h('div', { style: 'max-width:880px; margin:0 auto' });
  f.centre.append(wrap);
  for (let i = 1; i <= (long ? 12 : 1); i++) {
    wrap.append(card({
      head: `F${i} · Cache misses on build ${i}`,
      body: [
        h('p', null, 'Each build fetches the whole module cache again. A note goes with your choice on Send.'),
        buttons([{ label: 'A: cache it', run() {} }, { label: 'B: not yet', run() {} }]),
        drafts.box(`note:F${i}`, `A note on F${i}`, 2).el,
      ],
    }));
  }
  f.foot(sendBar({ count: `1 of ${long ? 12 : 1} answered`, sends: 1, hint: 'Unanswered ones stay open.', discard() {}, send() {} }));
  return f;
}

// addWorkspaceForm's three states: a new name with places, a name that is a
// workspace's (the place not asked), and no places, flush with an error.
function addWorkspaceDemo() {
  const workspaces = [{ name: 'shop', folders: ['~/code/shop-api'] }, { name: 'subaud-start', folders: ['~/subaud-start'] }];
  const places = [{ value: 'acme/shop-api', label: 'acme/shop-api' }];
  const opener = () => pickField({ label: 'Workspace', value: 'add', choices: [{ value: 'shop', label: 'shop' }, { value: 'add', label: 'Add workspace…' }] }).el;
  const under = (state, form) => {
    const el = opener();
    el.append(form.el);
    return card({ head: 'Add workspace: ' + state, body: [h('div', { dataset: { addWorkspace: state } }, el)] });
  };
  return [
    under('new', addWorkspaceForm({ folder: '~/code/shop-api', name: 'shop-api', workspaces, places, placesHint: 'Or a repo in this folder: acme/shop-api.' })),
    under('joins', addWorkspaceForm({ folder: '~/code/shop-web', name: 'shop', workspaces, places })),
    card({ head: 'Add workspace: no places', body: [h('div', { dataset: { addWorkspace: 'plain' } },
      addWorkspaceForm({ folder: '~/code/shop-docs', name: 'shop', inset: false, error: 'That folder is already in workspace shop.',
        workspaces: [{ name: 'shop', folders: ['~/code/shop-api', '~/code/shop-web'] }] }).el,
      buttons([{ label: 'Add workspace', fill: true, run() {} }]))] }),
  ];
}

// The dropdown with a more line and the chip groups (pickField's more and
// labelHidden, chipPick one-of, many-of and with a remove press), each redrawn
// from the state its press changes, as a tool's page does.
function chipsDemo() {
  const body = h('div');
  let sidebar = 'on';
  let short = ['fable', 'opus', 'sonnet', 'claude-opus-4-8'];
  let pins = ['claude-opus-4-8', 'claude-sonnet-4-6'];
  const flip = (l, v) => (l.includes(v) ? l.filter(x => x !== v) : [...l, v]);
  const models = n => n.map(v => ({ value: v, label: v }));
  const model = pickField({
    label: 'Model', value: 'opus',
    choices: [{ value: '', label: "The agent's own default", detail: 'names no model', blank: true }, ...models(['fable', 'opus', 'sonnet'])],
    more: { label: 'All models…', choices: models(['haiku', 'claude-fable-5-1', 'claude-opus-5', 'claude-opus-4-8', 'claude-sonnet-5', 'claude-sonnet-4-6', 'claude-haiku-4-5']) },
  });
  const cell = pickField({ label: 'Model for bettor-help', labelHidden: true, value: 'sonnet', choices: [{ value: '', label: 'Default', blank: true }, ...models(['opus', 'sonnet'])] });
  // A compact dropdown for a band (size), reading other words than its
  // choice's label (reads), and hearing a press on the current choice
  // (onCurrent): a session's model, with a switch held until the turn ends.
  const ids = { fable: 'anthropic/claude-fable-5-2', opus: 'anthropic/claude-opus-5-5', sonnet: 'anthropic/claude-sonnet-5-5' };
  const bare = v => ids[v].split('/')[1];
  let on = 'sonnet', held = '';
  const said = h('span', { class: 'kit-meta', role: 'status' }, 'Pick a model; pick the current one to send it again.');
  const bandPick = pickField({
    label: 'Model of this session', labelHidden: true, size: 'compact', value: on,
    choices: Object.keys(ids).map(v => ({ value: v, label: ids[v], detail: v === 'fable' ? 'the most capable' : undefined })),
    reads: c => (held ? `${bare(on)} → ${bare(held)}` : bare(c.value)),
    onPick: v => { held = v; bandPick.set(on); said.textContent = `Held: switches to ${bare(v)} when this turn ends.`; },
    onCurrent: v => { held = ''; bandPick.set(on); said.textContent = `On ${bare(v)} now: sent again.`; },
  });
  bandPick.el.style.cssText = 'margin:0;width:190px;flex:none';
  const draw = () => body.replaceChildren(
    model.el,
    h('div', { class: 'kit-field' }, h('div', { class: 'kit-field-hint', style: 'margin:0 0 4px' }, 'A compact dropdown in a band, reading the model without its provider (size, reads, onCurrent):'),
      h('div', { style: 'display:flex;align-items:center;gap:10px;flex-wrap:wrap' }, bandPick.el, said)),
    h('div', { class: 'kit-field' }, h('div', { class: 'kit-field-hint', style: 'margin:0 0 4px' }, 'A dropdown whose label is not drawn (a table cell names it):'), cell.el),
    chipPick({ label: 'Sidebar', chips: [{ value: 'on', label: 'on' }, { value: 'off', label: 'off' }], chosen: [sidebar], onToggle: v => { sidebar = v; draw(); } }),
    chipPick({
      label: 'Short list', many: true, chosen: short,
      chips: [...models(['fable', 'opus', 'sonnet', 'haiku']), ...pins.map(v => ({ value: v, label: `${v} · pinned`, remove: `Unpin ${v}` }))],
      onToggle: v => { short = flip(short, v); draw(); },
      onRemove: v => { pins = pins.filter(x => x !== v); short = short.filter(x => x !== v); draw(); },
    }));
  draw();
  return card({ head: 'New sessions', body: [body] });
}

// The Tags field and a row's tags (tagField and tags), each redrawn from its
// own state, as a tool's page does: ✕ removes a tag, Add or Enter adds the
// typed words, a pick adds with one press, and a row's tag says what it shows.
function tagsDemo() {
  const body = h('div');
  let mine = ['diazo', 'tools-common'];
  const seen = ['billet', 'tackle', 'muda', 'galley'];
  let shown = 'Press a tag to filter by it.';
  const values = l => l.map(value => ({ value }));
  const draw = () => body.replaceChildren(
    tagField({
      label: 'Tags', tags: values(mine), picks: values(seen.filter(v => !mine.includes(v))),
      onAdd: v => { mine = [...mine, v]; draw(); },
      onRemove: v => { mine = mine.filter(x => x !== v); draw(); },
    }),
    h('div', { class: 'kit-field' }, h('div', { class: 'kit-field-hint', style: 'margin:0 0 4px' }, 'A row\'s tags (tags):'),
      h('div', { style: 'display:flex;align-items:center;gap:10px;flex-wrap:wrap' },
        tags({ tags: values(mine), onPick: v => { shown = `Showing plans tagged ${v}.`; draw(); } }),
        h('span', { class: 'kit-meta', role: 'status' }, shown))));
  draw();
  return card({ head: 'Tags', body: [body] });
}

// A made-up list for the repo picker: thirty repos over three owners, each
// updated some hours before the last.
const DEMO_REPOS = [
  'subaud-tools/billet', 'schuettc/research-archive-in-a-box', 'subaud-tools/diazo', 'subaud-tools/tools-common',
  'schuettc/research-in-a-box', 'workshop-institute/handbook', 'subaud-tools/galley', 'schuettc/dotfiles',
  'subaud-tools/muster', 'workshop-institute/site', 'schuettc/amazon-chime-sdk-call-analytics-reader', 'subaud-tools/kempt',
  'subaud-tools/cdk-github-microvm-runners', 'schuettc/notes', 'subaud-tools/tools-actions', 'workshop-institute/curriculum',
  'subaud-tools/starter', 'schuettc/cdk-create-ami', 'subaud-tools/tools-workspace', 'schuettc/codex-reviewer',
  'workshop-institute/workshops-2026', 'subaud-tools/hail', 'schuettc/bettor-help-platform', 'subaud-tools/casebook',
  'schuettc/aws-samples-mirror', 'workshop-institute/brand', 'subaud-tools/cull', 'schuettc/old-blog',
  'subaud-tools/sift', 'workshop-institute/infra',
].map((name, i) => ({ name, private: i % 3 !== 2, updated: new Date(Date.now() - (i * i + 1) * 3600e3).toISOString() }));

// The repo picker twice, as its tools use it: inline in a card with the mark
// (the setup page's Choose the repos) and in a wide sheet with repos already
// on the workspace and the typed field (billet's Add repos). ?open=repos
// opens the sheet as the page loads.
function repoPickDemo() {
  const use = h('button', { class: 'kit-btn fill', type: 'button' });
  const inline = repoPick({
    repos: DEMO_REPOS,
    mark: { on: '★ plans saved here', off: '☆', title: n => `Save the workspace's plans to ${n}` },
    onChange: s => { use.textContent = words(s.chosen.length); },
  });
  const words = n => (n === 0 ? 'Continue with no repos' : `Use ${n} repo${n === 1 ? '' : 's'}`);
  use.textContent = words(0);
  const said = h('span', { class: 'kit-meta', role: 'status' });
  const added = [];
  function openAdd() {
    let add = null;
    const picker = repoPick({
      repos: DEMO_REPOS,
      have: { names: ['subaud-tools/tools-workspace', ...added], label: 'already on the workspace' },
      typed: true,
      onChange: st => {
        add.textContent = st.chosen.length ? `Add ${st.chosen.length} repo${st.chosen.length === 1 ? '' : 's'}` : 'Add';
        add.disabled = !st.chosen.length;
      },
    });
    picker.scroll.classList.add('kit-sheet-scroll');
    const s = sheet({
      wide: true,
      title: 'Add repos to alpha',
      body: h('div', null, picker.el, h('p', { class: 'kit-field-hint' }, "Each repo is cloned into everyone's home within a minute, with each person's own GitHub login.")),
      actions: [{ label: 'Add', fill: true, disabled: true, run() {
        added.push(...picker.chosen());
        said.textContent = `Added ${picker.chosen().join(', ')}.`;
        s.close();
      } }, { label: 'Cancel', run: () => s.close() }],
    });
    add = s.el.querySelector('.kit-btns .kit-btn');
  }
  const cards = [
    card({ head: 'Choose the repos (repoPick with a mark)', stack: true, body: [
      h('p', null, "Everyone you add to this workspace gets these repos. Star the one diazo saves the workspace's plans to."),
      inline.el, h('div', { class: 'kit-btns' }, use),
    ] }),
    card({ head: 'Add repos (repoPick in a wide sheet)', body: [
      h('div', { class: 'kit-btns' }, h('button', { class: 'kit-btn', type: 'button', dataset: { demo: 'add-repos' }, onclick: openAdd }, 'Add repos'), said),
    ] }),
  ];
  if (new URLSearchParams(location.search).get('open') === 'repos') queueMicrotask(openAdd);
  return cards;
}

// ?view=page: a page in the family's shape (billet's), the band under the bar,
// then the step list down the left and the cards.
function shapePage() {
  const f = frame({ name: 'kitdemo', left: { panel: 'index', label: 'Steps' }, centre: { label: 'The step' } });
  const pill = h('span', { class: 'kit-pill ok' }, 'running');
  const top = band({
    title: 'alpha',
    beside: [pill, h('span', { class: 'kit-meta' }, 'm7i.large · 200 GB'), h('span', { class: 'kit-progress', role: 'img', 'aria-label': '28% done' }, h('i', { style: 'width:28%' }))],
    under: [stageTrack({
      label: 'Where setting up stands',
      open() {},
      stages: [
        { key: 'sign', label: 'Sign in', state: 'done' },
        { key: 'repos', label: 'Repos', state: 'now', live: true },
        { key: 'machine', label: 'Machine', state: '' },
      ],
    })],
  });
  const step = (id, title, meta, mark, markState, on) => indexRow({ id, title, meta, mark, markState, on, select() {} });
  f.leftBody.append(indexSection({ name: 'Steps', empty: '', rows: [
    step('sign', 'Sign in to GitHub', '2 min', '✓', 'done'),
    step('repos', 'Pick the repos', 'started 14:02', '●', 'now', true),
    step('machine', 'Start the machine', '', '○', 'later'),
    step('dotfiles', 'Your dotfiles', 'failed', '✕', 'fail'),
  ] }));
  const wrap = h('div', { style: 'max-width:720px' });
  f.centre.append(wrap);
  wrap.append(
    card({ head: 'How you sign in', body: [
      cardLine({ main: 'iCloud Keychain', meta: 'added 4 Nov', actions: [{ label: 'Rename', run() {} }, { label: 'Remove', danger: true, run() {} }] }),
      cardLine({ main: '1Password', meta: 'added 6 Nov', actions: [{ label: 'Rename', run() {} }, { label: 'Remove', danger: true, run() {} }] }),
      confirmBox({ tone: 'danger', body: [h('p', null, 'Remove 1Password? You can no longer sign in with it.')], buttons: [{ label: 'Remove', danger: true, run() {} }, { label: 'Cancel', run() {} }] }),
      cardLine({ main: 'Code by email', meta: 'always on' }),
    ] }),
    card({ head: 'Machine', body: [
      cardLine({ main: 'Replace the machine. Your files are kept.' }),
      confirmBox({ body: 'Replace alpha’s machine? It is down for a few minutes.', buttons: [{ label: 'Replace', fill: true, run() {} }, { label: 'Cancel', run() {} }] }),
    ] }),
    card({ head: 'Repos', body: [
      textField({ label: 'Add a repo', placeholder: 'owner/name', mono: true, hint: 'Everyone in the workspace gets it.' }).el,
    ] }),
    ...addWorkspaceDemo(),
    ...repoPickDemo(),
    chipsDemo(),
    tagsDemo(),
    emptyCard({ text: 'No workspaces yet. A workspace is a machine of your own.', action: { label: 'New workspace', run() {} } }));
  // A settings card on settingLine: a line's height is the same with its
  // "changed here · Reset" and without, at any width.
  const older = h('div', { style: 'display:flex; gap:8px; align-items:center' },
    h('input', { class: 'kit-input mono', type: 'text', placeholder: 'e.g. claude-opus-4-8', style: 'flex:1 1 0; min-width:0' }),
    h('button', { class: 'kit-btn', type: 'button' }, 'Add'));
  const reset = { label: 'Reset', title: 'Reset the agent to your settings file', data: { action: 'clear-setting' }, run() {} };
  f.centre.append(h('div', { style: 'max-width:1100px' }, card({ head: 'Settings', body: h('div', null,
    settingLine({ name: 'Agent', meta: 'changed here', actions: [reset],
      control: pickField({ label: 'Agent', labelHidden: true, value: 'cc', choices: [{ value: 'cc', label: 'Claude Code' }, { value: 'pi', label: 'pi' }] }).el }),
    settingLine({ name: 'Model for Claude Code', meta: 'claude-gone-2 is saved but no longer available', actions: [reset],
      control: pickField({ label: 'Model for Claude Code', labelHidden: true, value: 'opus', choices: [{ value: 'opus', label: 'opus' }, { value: 'sonnet', label: 'sonnet' }] }).el }),
    settingLine({ name: 'Sidebar',
      control: chipPick({ label: 'Sidebar', labelHidden: true, chips: [{ value: 'on', label: 'on' }, { value: 'off', label: 'off' }], chosen: ['off'], onToggle() {} }) }),
    settingLine({ name: 'An older version', control: older }),
    settingLine({ name: 'Sidebar panes', hint: '· top to bottom', meta: 'changed here', actions: [reset] }),
    settingLine({ name: 'scratch', hint: '· 12 rows', actions: ['Move up', 'Move down', 'Height', 'Turn off'].map(label => ({ label, run() {} })) })) })));
  return [top, f];
}

// The small page of its own that the live card holds: its button counts, so a
// reload would show.
const DESIGN = `<!doctype html><html><head><style>
  * { box-sizing: border-box } body { margin: 0; background: #1a2a20; color: #f4ead7; font: 18px/1.5 system-ui }
  main { max-width: 1100px; margin: 0 auto; padding: 5vw; display: grid; gap: 24px; justify-items: start }
  h1 { font: 64px/1.05 Georgia, serif; margin: 0 } [data-option="bake"] h1 { color: #e5a55d; font-size: 88px }
  p { margin: 0; max-width: 34em } .cookie { width: min(100%, 560px); height: 300px; border-radius: 16px; background: #f0d9b0 }
  button { font: 600 18px system-ui; padding: 14px 28px; border: 0; border-radius: 8px; background: #e5a55d; color: #1a2a20 }
  input { font: 18px system-ui; padding: 12px; width: min(100%, 320px) }
</style></head><body><main>
  <h1>Dot the cow</h1><p>A standing cow with one big spot and a friendly muzzle.</p>
  <div class="cookie" role="img" aria-label="The cookie"></div><p id="how">Cut the outline, then press the stamp.</p>
  <button type="button" onclick="this.textContent = 'In the cart: ' + (window.n = (window.n || 0) + 1)">Add to cart</button>
  <input placeholder="Your name on the box" aria-label="Your name on the box">
</main></body></html>`;

// ?view=live: a live card holding that page, with its switches, the screen
// menu, pins and a note box working together, as galley's design review will
// have them. ?open=note opens the note box as the page loads, ?leave=<words>
// leaves them as a note, and ?full=1 shows it full.
function livePage() {
  const f = frame({
    name: 'kitdemo-live',
    left: { panel: 'index', label: 'Designs', folded: true },
    centre: { label: 'The design' },
    right: { panel: 'thread', label: 'Notes' },
  });
  f.leftBody.append(indexSection({ name: 'Designs', empty: '', rows: [indexRow({ id: 'dot', title: 'dot.html', meta: 'round 1', on: true, select() {} })] }));

  const page = h('iframe', { title: 'dot.html', srcdoc: DESIGN, style: 'border:0; display:block; transform-origin:0 0' });
  const cover = h('div', { style: 'position:absolute; inset:0; cursor:crosshair' });
  const layer = pinLayer();
  const holder = h('div', { style: 'position:relative; margin:0 auto; overflow:hidden' }, page, cover, layer.el);
  const screens = screenPick({ value: innerWidth <= 640 ? 'phone' : 'laptop', onPick: () => fit() });
  const c = liveCard({
    title: 'Dot the cow',
    start: [joinedSwitch({ label: 'Options', choices: [{ value: 'today', label: 'Today' }, { value: 'bake', label: 'Bake sale' }],
      onPick: v => { page.contentDocument.body.dataset.option = v; draw(); } }).el],
    end: [
      joinedSwitch({ label: 'Use or change', value: 'change', choices: [{ value: 'use', label: 'Use' }, { value: 'change', label: 'Change' }],
        onPick: v => { cover.hidden = v === 'use'; note?.close(); } }).el,
      screens.el,
    ],
    stage: holder,
  });
  const stage = holder.parentElement;
  // The scale follows the stage's width, which a scrollbar coming and going would change.
  Object.assign(stage.style, { overflow: 'hidden auto', scrollbarGutter: 'stable' });
  f.centre.append(c.el);

  // A note is on an element of the page, at a place in it, so its pin follows
  // the element at every screen size.
  let notes = [];
  let picked = null;
  let pending = null; // the spot the note box is open on
  let note = null;
  let scale = 1;
  const KIND = { H1: 'heading', P: 'text', BUTTON: 'button', INPUT: 'field' };
  const label = el => `${KIND[el.tagName] || 'part'} · ${el.getAttribute('aria-label') || el.textContent.trim().slice(0, 60)}`;
  const inWindow = el => {
    const r = el.getBoundingClientRect(), p = page.getBoundingClientRect();
    return new DOMRect(p.left + r.left * scale, p.top + r.top * scale, r.width * scale, r.height * scale);
  };
  const rows = draftList({
    drafts: [], empty: 'No notes yet. Press a part of the page to leave one.',
    onEdit(id, text) { notes.find(x => x.id === id).text = text; },
    onDelete(id) { notes = notes.filter(x => x.id !== id); draw(); },
    onSelect(id) { picked = id; draw(); },
  });
  f.rightBody.append(h('div', { style: 'padding:12px 16px' }, h('div', { class: 'kit-label', style: 'margin-bottom:16px' }, 'Notes on the page'), rows.el));

  function draw() {
    const pin = (x, n) => {
      const r = x.el.getBoundingClientRect();
      return { n, x: (r.left + r.width * x.fx) * scale, y: (r.top + r.height * x.fy) * scale, label: label(x.el), on: x === pending || x.id === picked,
        onPress: () => { picked = x.id; draw(); } };
    };
    layer.set([...notes, ...(pending ? [pending] : [])].map((x, i) => pin(x, i + 1)));
    rows.redraw({ drafts: notes.map((x, i) => ({ id: x.id, quote: `${i + 1} · ${label(x.el)}`, text: x.text, meta: x.screen })), selected: picked });
    if (pending) note?.move(inWindow(pending.el));
  }
  function fit() {
    const { w, h: tall } = screens.value;
    scale = Math.min(1, stage.clientWidth / w);
    Object.assign(page.style, { width: `${w}px`, height: `${tall}px`, transform: `scale(${scale})` });
    Object.assign(holder.style, { width: `${w * scale}px`, height: `${tall * scale}px` });
    screens.setScale(scale * 100);
    draw();
  }
  function ask(el, fx, fy) {
    note?.close();
    picked = null;
    pending = { id: `n${Date.now()}`, el, fx, fy, screen: screens.value.label };
    note = noteAt({
      on: label(el), at: inWindow(el),
      onSend(text) { notes.push({ ...pending, text }); },
      onClose() { pending = note = null; draw(); },
    });
    draw();
  }
  cover.addEventListener('click', e => {
    const p = page.getBoundingClientRect();
    const x = (e.clientX - p.left) / scale, y = (e.clientY - p.top) / scale;
    const el = page.contentDocument.elementFromPoint(x, y);
    const r = el.getBoundingClientRect();
    ask(el, (x - r.left) / r.width, (y - r.top) / r.height);
  });
  stage.addEventListener('scroll', draw);
  page.addEventListener('load', () => {
    const doc = page.contentDocument;
    notes = [{ id: 'n1', el: doc.querySelector('.cookie'), fx: .9, fy: .2, text: 'Tuck the cutter into the corner.', screen: 'Laptop' }];
    new ResizeObserver(fit).observe(stage);
    fit();
    const q = new URLSearchParams(location.search);
    if (q.get('full')) c.setFull(true);
    if (q.get('open') === 'note' || q.get('leave')) ask(doc.querySelector('#how'), .5, .5);
    if (q.get('leave')) {
      note.el.querySelector('textarea').value = q.get('leave');
      note.el.querySelector('.kit-btn.fill').click();
      document.body.dataset.left = notes.at(-1).text; // the list's words are a box's value, which a dump of the page doesn't show
    }
  }, { once: true });
  return [band({ title: 'dot.html', beside: [h('span', { class: 'kit-meta' }, 'a live card (liveCard)')] }), f];
}

// ------------------------------------------------------------------- the page
const b = bar({
  brand: { name: view === 'label' ? 'cull' : 'casebook', mark: mark() },
  sections: view === 'label'
    ? [{ id: 'label', label: 'label', count: '' }, { id: 'eval', label: 'eval' }]
    : [{ id: 'attention', label: 'attention', count: 46 }, { id: 'rules', label: 'rules', count: 6 }, { id: 'apply', label: 'to apply', count: '1,166' }],
  active: view === 'label' ? 'label' : 'attention',
  onSection: id => { if (id === 'attention' || id === 'label') return; location.search = `?view=${view === 'label' ? 'attention' : 'label'}`; },
  status: view === 'label' ? 'blind · jev hidden' : 'synced 4m ago · courts-macbook-pro-2',
  primary: view === 'label' ? { label: 'Next unlabeled', run() {} } : null,
});
const forced = new URLSearchParams(location.search).get('theme');
if (forced === 'light' || forced === 'dark') document.documentElement.dataset.theme = forced; // screenshots: ?theme=light|dark
initTheme('kitdemo', b.themeControl);
b.setLive('live');
// The "also open" button: other work a click away, listed when pressed.
// keepElsewhere calls this whenever the list may have changed.
keepElsewhere(b, () => [
  { label: 'muster: unanswered requests', detail: 'needs you · Decisions', tone: 'you', onClick() {} },
  { label: 'Claude Code mods for channels', detail: 'working · Spec', tone: 'working', onClick() {} },
  { label: 'casebook triage', detail: 'idle · Plan', onClick() {} },
])();
if (view === 'parts' || view === 'tabs') {
  // The three columns: ?view=parts, or ?view=tabs with tabs in the right one.
  app.className = 'kit-app';
  const f = parts(view === 'tabs');
  app.append(b.el, f.band.el, f.left, f.centre, f.right);
} else if (view === 'sendshort' || view === 'sendlong') {
  app.className = 'kit-app';
  const f = sendPage(view === 'sendlong');
  app.append(b.el, f.left, f.centre, f.right);
  narrowMode({ root: app, left: f.left, right: f.right });
} else if (view === 'page') {
  app.className = 'kit-app';
  const [top, f] = shapePage();
  app.append(b.el, top.el, f.left, f.centre);
  narrowMode({ root: app, left: f.left });
} else if (view === 'live') {
  app.className = 'kit-app';
  const [top, f] = livePage();
  app.append(b.el, top.el, f.left, f.centre, f.right);
  narrowMode({ root: app, left: f.left, right: f.right });
} else if (view === 'record') {
  // ?view=record: a Record of the demo's cards (record.js), as a tool serves it.
  app.className = 'kit-app';
  app.append(b.el);
  demoRecord(app, DEMO);
} else if (view === 'decision') {
  // ?view=decision: a decided card alone, to look at 1280 and 390 wide.
  app.append(b.el, h('main', { class: 'kit-read', style: 'padding:16px 24px; max-width:1100px' }, h('div', { class: 'kit-label' }, 'a decision card, decided (decisionCard)'), decisionDemo()));
} else if (view === 'label') {
  app.append(b.el, h('div', { class: 'kit-main' }, ...labelView(b)));
} else {
  // The app grid with a rail: the tool's own dock goes here (casebook's agent).
  app.className = 'kit-app';
  const rail = h('aside', { class: 'kit-rail' },
    h('div', { class: 'kit-lh' }, h('div', { class: 'kit-eyebrow' }, 'the tool’s rail')),
    h('div', { style: 'padding:0 16px' }, card({ edge: 'agent', head: 'pi · 3m', body: "Done: 38 close, 2 keep. They're in proposed." })));
  app.append(b.el, ...attention(b), rail);
  b.setStatus('offline · 3 queued', { tone: 'danger' });
}
document.body.dataset.ok = '1';
