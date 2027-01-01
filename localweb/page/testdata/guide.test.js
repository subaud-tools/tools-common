import { test, eq, assert, fixture } from './harness.js';
import { guideView, openGuide, guideAsks, badgeIfBeta } from '/_kit/guide.js';
import { tour } from '/_kit/tour.js';
import { bar, h } from '/_kit/dom.js';

const data = () => ({
  tool: 'diazo',
  family: 'https://subaud.tools',
  fit: '# How they fit together\n\n## You ask\n\nYou tell your agent.',
  words: '# Words on our pages\n\nA word means what this page says.\n\n| Word | Means |\n|---|---|\n| **Cancel** | Leave the question. |\n',
  tools: [
    { name: 'diazo', summary: 'The planning page.', core: true, asks: ['Plan this with diazo: ‹idea›.', 'What waits on me?'],
      when: '- A change with a choice.', skip: '- A one-line fix.', where: 'First.', pointers: '- **Decide on the page.**' },
    { name: 'galley', summary: 'Revise a document.', core: true, asks: ['Let\'s use galley.'], when: '- Prose.', skip: '- Code.',
      where: 'After the plan.', pointers: '- Revise.', guide: 'https://galley.subaud.tools/guide/' },
    { name: 'sift', summary: 'Audits instruction files.', core: false, asks: ['Run a sift round.'], when: '- Big files.' },
  ],
});
const text = el => el.textContent.replace(/\s+/g, ' ').trim();

test('guide: opens on the tool you are in, with when, skip and its asks', () => {
  const v = guideView(data());
  fixture().append(v);
  const main = v.querySelector('.kit-guide-main');
  eq(main.querySelector('h2').textContent, 'diazo');
  assert(text(main).includes('The planning page.'));
  assert(text(main).includes('A change with a choice.') && text(main).includes('A one-line fix.'));
  eq([...main.querySelectorAll('.kit-guide-ask-text')].map(e => e.textContent), ['Plan this with diazo: ‹idea›.', 'What waits on me?']);
});

test('guide: where it sits and pointers wait behind More', () => {
  const v = guideView(data());
  fixture().append(v);
  const more = v.querySelector('.kit-guide-more');
  assert(more && !more.open, 'More is closed');
  assert(text(more).includes('First.') && text(more).includes('Decide on the page.'));
  eq(more.querySelector('summary').textContent, 'More');
});

test('guide: each ask has Copy, which copies the ask', async () => {
  const copied = [];
  const v = guideView(data(), { copy: async s => copied.push(s) });
  fixture().append(v);
  const b = v.querySelector('.kit-guide-ask button');
  eq(b.textContent, 'Copy');
  b.click();
  await new Promise(r => setTimeout(r, 0));
  eq(copied, ['Plan this with diazo: ‹idea›.']);
  eq(b.textContent, 'Copied');
});

test('guide: the side lists core tools, the rest folded under Also installed, and How they fit together', () => {
  const v = guideView(data());
  fixture().append(v);
  const side = v.querySelector('.kit-guide-side');
  eq([...side.querySelectorAll('.kit-guide-core .kit-guide-pick')].map(e => e.textContent), ['diazo', 'galley']);
  const also = side.querySelector('details.kit-guide-also');
  assert(also && !also.open, 'Also installed is folded');
  eq(also.querySelector('summary').textContent, 'Also installed');
  eq([...also.querySelectorAll('.kit-guide-pick')].map(e => e.textContent), ['sift']);
  assert(side.querySelector('[data-pick="diazo"]').classList.contains('on'));
  const fit = side.querySelector('[data-pick="fit"]');
  eq(fit.textContent, 'How they fit together');
  fit.click();
  assert(text(v.querySelector('.kit-guide-main')).includes('You tell your agent.'));
  eq(v.querySelector('.kit-guide-main h2').textContent, 'How they fit together');
  const family = side.querySelector('a.kit-guide-family');
  eq(family.getAttribute('href'), 'https://subaud.tools');
});

test('guide: The words, under How they fit together, shows the definitions as a table', () => {
  const v = guideView(data());
  fixture().append(v);
  const pick = v.querySelector('[data-pick="words"]');
  eq(pick.textContent, 'The words');
  assert(v.querySelector('[data-pick="fit"]').compareDocumentPosition(pick) & Node.DOCUMENT_POSITION_FOLLOWING, 'under How they fit together');
  pick.click();
  const main = v.querySelector('.kit-guide-main');
  eq(main.querySelector('h2').textContent, 'The words');
  eq(main.querySelector('table td').textContent, 'Cancel');
  assert(!text(main).includes('Words on our pages'), 'one title');
});

test('guide: another tool opens in the main pane, with its public guide page', () => {
  const v = guideView(data());
  fixture().append(v);
  v.querySelector('[data-pick="galley"]').click();
  eq(v.querySelector('.kit-guide-main h2').textContent, 'galley');
  eq(v.querySelector('.kit-guide-main a.kit-guide-public').getAttribute('href'), 'https://galley.subaud.tools/guide/');
  v.querySelector('[data-pick="sift"]').click();
  const main = v.querySelector('.kit-guide-main');
  assert(text(main).includes('Big files.') && !main.querySelector('.kit-guide-more'), 'a light entry has no More');
});

test('guide: Show me around only when the page registered a tour, on its own tool', async () => {
  fixture().innerHTML = '<button id="x">x</button>';
  let started = 0;
  const t = tour([{ id: 'x', target: '#x', note: 'x' }], { seenKey: 'kit.tour.guide' });
  t.start = () => started++;
  let closed = 0;
  const v = guideView(data(), { tour: t, onTour: () => closed++ });
  fixture().append(v);
  const b = v.querySelector('.kit-guide-tour');
  eq(b.textContent, 'Show me around');
  b.click();
  eq([started, closed], [1, 1]);
  v.querySelector('[data-pick="galley"]').click();
  assert(!v.querySelector('.kit-guide-tour'), 'not on another tool');
  assert(!guideView(data()).querySelector('.kit-guide-tour'), 'not without a tour');
});

test('openGuide: on a tool folded under Also installed, the fold opens and the focus is on it', async () => {
  const real = window.fetch;
  window.fetch = async () => new Response(JSON.stringify({ ...data(), tool: 'sift' }), { headers: { 'Content-Type': 'application/json' } });
  try {
    const s = await openGuide();
    try {
      assert(s.el.querySelector('.kit-guide-also').open, 'the fold is open');
      eq(document.activeElement?.dataset.pick, 'sift');
    } finally { s.close(); }
  } finally { window.fetch = real; }
});

test('openGuide: loads /api/kit/guide into a dialog, and Esc closes it', async () => {
  const real = window.fetch;
  const asked = [];
  window.fetch = async url => { asked.push(String(url)); return new Response(JSON.stringify({ ...data(), tool: 'galley' }), { headers: { 'Content-Type': 'application/json' } }); };
  try {
    const s = await openGuide();
    eq(asked, ['/api/kit/guide']);
    const dlg = document.querySelector('.kit-guide-sheet[role="dialog"]');
    assert(dlg && dlg.querySelector('.kit-guide-main h2').textContent === 'galley');
    const focused = document.activeElement?.dataset.pick;
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    assert(!document.querySelector('.kit-guide-sheet'), 'closed');
    assert(s);
    eq(focused, 'galley', 'focus on the tool shown');
  } finally {
    window.fetch = real;
  }
});

test('openGuide: Close, at its top right, closes it, also when the guide failed to load', async () => {
  for (const answer of [() => new Response(JSON.stringify(data())), () => new Response('', { status: 500 })]) {
    const real = window.fetch;
    window.fetch = async () => answer();
    try {
      await openGuide();
      const dlg = document.querySelector('.kit-guide-sheet');
      const close = dlg.querySelector('.kit-guide-close');
      eq(close.textContent, 'Close');
      const r = close.getBoundingClientRect(), d = dlg.getBoundingClientRect();
      assert(r.top - d.top < 30 && d.right - r.right < 40, `top right (${r.top - d.top}, ${d.right - r.right})`);
      dlg.scrollTop = 400;
      assert(close.getBoundingClientRect().top - d.top < 30, 'in reach however far it is read');
      close.click();
      assert(!document.querySelector('.kit-guide-sheet'), 'closed');
    } finally {
      window.fetch = real;
    }
  }
});

test('bar: every page has Guide, and it opens the guide', async () => {
  const real = window.fetch;
  window.fetch = async () => new Response(JSON.stringify(data()));
  try {
    const b = bar({ brand: { name: 't' } });
    fixture().append(b.el);
    const g = b.el.querySelector('.kit-guide-btn');
    eq(g.textContent, 'Guide');
    g.click();
    await new Promise(r => setTimeout(r, 30));
    const dlg = document.querySelector('.kit-guide-sheet');
    assert(dlg, 'guide opened');
    dlg.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  } finally {
    window.fetch = real;
  }
});

const serve = body => async url => {
  serve.asked.push(String(url));
  return typeof body === 'number' ? new Response('no', { status: body }) : new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
};
async function withFetch(body, fn) {
  const real = window.fetch;
  serve.asked = [];
  window.fetch = serve(body);
  try { return await fn(); } finally { window.fetch = real; }
}

test('guideAsks: draws the page tool\'s asks, each with Copy', async () => {
  const el = fixture();
  const drawn = await withFetch(data(), () => guideAsks(el, { copy: async () => {} }));
  eq(drawn, true);
  eq(serve.asked, ['/api/kit/guide']);
  const box = el.querySelector('.kit-guide-asks-box');
  assert(!text(box).includes('The planning page.'), 'no line about the tool');
  eq([...box.querySelectorAll('.kit-guide-ask-text')].map(e => e.textContent), ['Plan this with diazo: ‹idea›.', 'What waits on me?']);
  eq([...box.querySelectorAll('.kit-guide-ask button')].map(e => e.textContent), ['Copy', 'Copy']);
  eq(box.querySelector('.kit-guide-asks-more').textContent, 'More in the Guide');
});

test('guideAsks: Copy copies the ask', async () => {
  const copied = [];
  const el = fixture();
  await withFetch(data(), () => guideAsks(el, { copy: async s => copied.push(s) }));
  const b = el.querySelectorAll('.kit-guide-ask button')[1];
  b.click();
  await new Promise(r => setTimeout(r, 0));
  eq(copied, ['What waits on me?']);
  eq(b.textContent, 'Copied');
});

test('guideAsks: More in the Guide opens the Guide', async () => {
  const el = fixture();
  await withFetch(data(), async () => {
    await guideAsks(el, { copy: async () => {} });
    el.querySelector('.kit-guide-asks-more').click();
    await new Promise(r => setTimeout(r, 30));
    const dlg = document.querySelector('.kit-guide-sheet[role="dialog"]');
    assert(dlg && dlg.querySelector('.kit-guide-main h2').textContent === 'diazo', 'guide opened on diazo');
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  });
});

test('guideAsks: draws nothing for a tool the guide has no section for, or when the fetch fails', async () => {
  const el = fixture();
  el.textContent = 'kept';
  eq(await withFetch({ ...data(), tool: 'nope' }, () => guideAsks(el)), false);
  eq(el.textContent, 'kept');
  eq(await withFetch(500, () => guideAsks(el)), false);
  eq(el.textContent, 'kept');
});

const betaData = () => {
  const d = data();
  d.tool = 'casebook';
  d.tools = [
    { name: 'casebook', summary: 'Tidies branches.', core: true, beta: true, asks: ['Run casebook.'], when: '- Piles.' },
    ...d.tools,
    { name: 'cull', summary: 'Judges tests.', core: false, beta: true, asks: ['Cull my tests.'], when: '- Slow suites.' },
  ];
  return d;
};

// q is the muted qualifier after a beta tool's name: the kit's .kit-meta,
// the name and " · beta" kept apart for a screen reader by the space and dot.
const q = el => el.querySelector(':scope > .kit-meta');

test('guide: a beta tool\'s heading carries the muted " · beta", and nothing more', () => {
  const v = guideView(betaData());
  fixture().append(v);
  const main = v.querySelector('.kit-guide-main');
  const h2 = main.querySelector('h2');
  eq([h2.firstChild.textContent, q(h2)?.textContent, h2.textContent], ['casebook', ' · beta', 'casebook · beta']);
  eq(h2.nextElementSibling.className, 'kit-guide-summary');
  assert(!text(main).includes('is beta'), 'no sentence explaining beta');
  v.show('diazo');
  eq(main.querySelector('h2').textContent, 'diazo');
  assert(!main.querySelector('h2 .kit-meta'), 'diazo is not beta');
});

test('guide: beta tools\' picks in the side list carry " · beta"', () => {
  const v = guideView(betaData());
  fixture().append(v);
  const picks = [...v.querySelectorAll('.kit-guide-side .kit-guide-pick')];
  eq(picks.map(b => [b.dataset.pick, q(b)?.textContent ?? null]),
    [['casebook', ' · beta'], ['diazo', null], ['galley', null], ['sift', null], ['cull', ' · beta'], ['fit', null], ['words', null]]);
});

const brandAfter = async (body, name = 'casebook') => withFetch(body, async () => {
  const b = bar({ brand: { name } });
  fixture().append(b.el);
  await b.beta;
  return b.el.querySelector('.kit-brand');
});

test('bar: the brand carries the muted " · beta" when the guide says the page\'s tool is beta', async () => {
  const brand = await brandAfter(betaData());
  eq(serve.asked, ['/api/kit/guide']);
  eq([brand.firstChild.textContent, q(brand)?.textContent, brand.textContent], ['casebook', ' · beta', 'casebook · beta']);
  const muted = brand.appendChild(h('span', { style: 'color: var(--kit-muted)' }));
  eq(getComputedStyle(q(brand)).color, getComputedStyle(muted).color);
});

test('bar: no " · beta" for a tool that is not beta, has no guide entry, or when the guide fails', async () => {
  eq((await brandAfter(data(), 'diazo')).textContent, 'diazo');
  eq((await brandAfter({ ...betaData(), tool: '' }, 'x')).textContent, 'x');
  eq((await brandAfter(500)).textContent, 'casebook');
});

test('badgeIfBeta: a page opened from disk (a downloaded Record) asks for nothing and draws no mark', async () => {
  const el = fixture();
  await withFetch(betaData(), () => badgeIfBeta(el, { protocol: 'file:' }));
  eq(serve.asked, []);
  eq(el.textContent, '');
  await withFetch(betaData(), () => badgeIfBeta(el, { protocol: 'http:' }));
  eq(serve.asked, ['/api/kit/guide']);
  eq(el.textContent, ' · beta');
});
