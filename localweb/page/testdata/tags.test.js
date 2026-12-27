import { test, eq, assert, fixture } from './harness.js';
import { tagField, tagAdd, tags } from '/_kit/tags.js';

const vals = (...v) => v.map(value => ({ value }));
const parts = el => {
  const own = el.querySelector(':scope > .kit-chip-pick');
  const picks = el.querySelector('.kit-tag-adder > .kit-chip-pick');
  return {
    xs: own ? [...own.querySelectorAll('button.kit-chip-x')] : [],
    input: el.querySelector('.kit-tag-add input'),
    add: el.querySelector('.kit-tag-add button.kit-btn'),
    picks: picks ? [...picks.querySelectorAll('button.kit-chip')] : [],
    picksGroup: picks,
  };
};
const type = (input, text) => {
  input.value = text;
  input.dispatchEvent(new Event('input', { bubbles: true }));
};
const enter = input => input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
const shown = picks => picks.filter(p => !p.hidden && p.offsetParent !== null).map(p => p.textContent);

test('tags: tagField draws each tag with its ✕ and the picks', () => {
  const el = tagField({ label: 'Tags', tags: vals('diazo', 'tools-common'), picks: vals('billet', 'tackle', 'muda'), onAdd() {}, onRemove() {} });
  fixture().append(el);
  assert(el.classList.contains('kit-tag-field'), 'div.kit-tag-field');
  eq(el.querySelectorAll('.kit-chip-rm').length, 2);
  const p = parts(el);
  eq(p.xs[0].getAttribute('aria-label'), 'Remove the tag diazo');
  eq(p.picks.map(b => b.textContent), ['billet', 'tackle', 'muda']);
  eq(p.picksGroup.querySelector('.kit-field-label').textContent, 'In this workspace');
  eq([p.input.placeholder, p.add.textContent], ['e.g. billet', 'Add']);
  const label = el.querySelector(`label[for="${p.input.id}"]`);
  eq([label.textContent, label.classList.contains('kit-label-hidden'), p.input.classList.contains('mono')], ['A tag to add', true, true]);
  const none = tagField({ label: 'Tags', tags: [], picks: [], onAdd() {}, onRemove() {} });
  eq(none.querySelectorAll('.kit-chip-pick').length, 1, 'no picks, no picks group');
  const named = tagField({ label: 'Claude Code models', id: 'set-pin', inputLabel: 'A Claude Code version to add', tags: [], picks: [], onAdd() {}, onRemove() {} });
  fixture().append(named);
  eq(named.querySelector('label[for="set-pin"]').textContent, 'A Claude Code version to add');
  assert(named.querySelector('input').id === 'set-pin', 'id names the input');
});

test('tags: Add and Enter add the trimmed text once', () => {
  const got = [];
  const el = tagField({ label: 'Tags', tags: vals('diazo'), picks: [], onAdd: v => got.push(v), onRemove() {} });
  fixture().append(el);
  const { input, add } = parts(el);
  type(input, '  billet ');
  add.click();
  eq(got, ['billet']);
  eq(input.value, '');
  type(input, 'tackle');
  enter(input);
  eq(got, ['billet', 'tackle']);
  eq(input.value, '');
  type(input, 'DIAZO');
  add.click();
  type(input, '   ');
  enter(input);
  eq(got, ['billet', 'tackle'], 'an existing tag or blank adds nothing');
});

test('tags: a refused add keeps what was typed', async () => {
  const el = tagField({ label: 'Tags', tags: [], picks: [], onAdd: () => Promise.resolve(false), onRemove() {} });
  fixture().append(el);
  const { input, add } = parts(el);
  type(input, 'billet');
  add.click();
  await new Promise(r => setTimeout(r, 0));
  eq(input.value, 'billet');
  const sync = tagField({ label: 'Tags', tags: [], picks: [], onAdd: () => false, onRemove() {} });
  fixture().append(sync);
  type(parts(sync).input, 'muda');
  parts(sync).add.click();
  eq(parts(sync).input.value, 'muda');
  let done;
  const later = tagField({ label: 'Tags', tags: [], picks: [], onAdd: () => new Promise(r => { done = r; }), onRemove() {} });
  fixture().append(later);
  type(parts(later).input, 'galley');
  parts(later).add.click();
  eq(parts(later).input.value, 'galley', 'kept until the promise resolves');
  done(true);
  await new Promise(r => setTimeout(r, 0));
  eq(parts(later).input.value, '');
});

test('tags: what is typed while an add is pending stays', async () => {
  let done;
  const el = tagAdd({ id: 'typed-meanwhile', onAdd: () => new Promise(r => { done = r; }) });
  fixture().append(el);
  const { input, add } = parts(el);
  type(input, 'muda');
  add.click();
  type(input, 'galley');
  done(true);
  await new Promise(r => setTimeout(r, 0));
  eq(input.value, 'galley');
});

test('tags: a second add while one is pending does nothing', async () => {
  const got = [];
  let done;
  const el = tagAdd({ id: 'pending-add', picks: vals('billet'), onAdd: v => { got.push(v); return new Promise(r => { done = r; }); } });
  fixture().append(el);
  const { input, add, picks } = parts(el);
  type(input, 'muda');
  enter(input);
  enter(input);
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true }));
  add.click();
  picks[0].click();
  eq(got, ['muda'], 'one call while the first is pending');
  done(false);
  await new Promise(r => setTimeout(r, 0));
  add.click();
  eq(got, ['muda', 'muda'], 'once it settles, Add adds again');
});

test('tags: a pick leaves what was typed', async () => {
  const got = [];
  const el = tagAdd({ id: 'pick-leaves', picks: vals('billet', 'tackle'), onAdd: v => { got.push(v); } });
  fixture().append(el);
  const { input, picks } = parts(el);
  type(input, 'bil');
  eq(shown(picks), ['billet']);
  picks[0].click();
  eq(got, ['billet']);
  eq(input.value, 'bil');
  eq(shown(picks), ['billet']);
  const kept = tagAdd({ id: 'pick-refused', picks: vals('billet'), onAdd: () => Promise.resolve(false) });
  fixture().append(kept);
  type(parts(kept).input, 'bil');
  parts(kept).picks[0].click();
  await new Promise(r => setTimeout(r, 0));
  eq(parts(kept).input.value, 'bil', 'a refused pick keeps the text');
});

test('tags: typing narrows the picks', () => {
  const el = tagField({ label: 'Tags', tags: [], picks: vals('billet', 'tackle'), onAdd() {}, onRemove() {} });
  fixture().append(el);
  const { input, picks } = parts(el);
  type(input, 'BIL');
  eq(shown(picks), ['billet']);
  type(input, '');
  eq(shown(picks), ['billet', 'tackle']);
});

test('tags: a pick and ✕ call onAdd and onRemove', () => {
  const fx = fixture();
  const got = [];
  let tagsNow = vals('a', 'b', 'c');
  const draw = () => fx.replaceChildren(tagField({
    label: 'Tags', tags: tagsNow, picks: vals('billet'),
    onAdd: v => got.push(['add', v]),
    onRemove: v => { got.push(['remove', v]); tagsNow = tagsNow.filter(t => t.value !== v); draw(); },
  }));
  draw();
  parts(fx.firstChild).picks[0].click();
  eq(got, [['add', 'billet']]);
  type(parts(fx.firstChild).input, 'half typed');
  const x = parts(fx.firstChild).xs[1];
  x.focus();
  x.click();
  eq(got, [['add', 'billet'], ['remove', 'b']]);
  const now = parts(fx.firstChild);
  eq(now.xs.map(b => b.getAttribute('aria-label')), ['Remove the tag a', 'Remove the tag c']);
  assert(document.activeElement === now.xs[1], 'the ✕ that took its place has the focus');
  eq(now.input.value, 'half typed', 'the field keeps its text across the redraw');
});

test('tags: a redraw during Add keeps the focus in the field', () => {
  const fx = fixture();
  let tagsNow = [];
  const draw = () => fx.replaceChildren(tagField({
    label: 'Tags', tags: tagsNow, picks: vals('billet', 'tackle'),
    onAdd: v => { tagsNow = [...tagsNow, { value: v }]; draw(); },
    onRemove() {},
  }));
  draw();
  const { input } = parts(fx.firstChild);
  input.focus();
  type(input, 'muda');
  enter(input);
  const now = parts(fx.firstChild);
  assert(now.input !== input && document.activeElement === now.input, 'the redrawn field has the focus');
  eq(now.input.value, '');
  eq(now.xs.length, 1);
  const refused = tagField({ label: 'Refused', tags: [], picks: vals('billet', 'tackle'), onAdd: () => { fx.replaceChildren(again()); return false; }, onRemove() {} });
  const again = () => tagField({ label: 'Refused', tags: [], picks: vals('billet', 'tackle'), onAdd: () => false, onRemove() {} });
  fx.replaceChildren(refused);
  type(parts(refused).input, 'bil');
  parts(refused).add.click();
  const re = parts(fx.firstChild);
  eq(re.input.value, 'bil', 'a refused add redrawn keeps the text');
  eq(shown(re.picks), ['billet'], 'and the picks stay narrowed');
});

test('tags: tagAdd alone has no chips and adds on Enter', () => {
  const got = [];
  const el = tagAdd({ id: 'set-pin', inputLabel: 'A Claude Code version to add', placeholder: 'e.g. claude-opus-4-8', has: v => v === 'claude-opus-4-8', onAdd: v => got.push(v) });
  fixture().append(el);
  assert(el.matches('div.kit-tag-adder'), 'div.kit-tag-adder');
  eq(el.querySelectorAll('.kit-chip, .kit-chip-pick').length, 0, 'no chips and no picks group without picks');
  const { input } = parts(el);
  eq([input.id, input.placeholder, el.querySelector('label[for="set-pin"]').textContent], ['set-pin', 'e.g. claude-opus-4-8', 'A Claude Code version to add']);
  type(input, ' claude-sonnet-4-6 ');
  enter(input);
  eq(got, ['claude-sonnet-4-6']);
  eq(input.value, '');
  type(input, 'claude-opus-4-8');
  enter(input);
  eq(got, ['claude-sonnet-4-6'], 'has says it is there: nothing added');
  const withPicks = tagAdd({ picks: vals('billet'), picksLabel: 'Seen', onAdd: v => got.push(v) });
  fixture().append(withPicks);
  eq(withPicks.querySelector('.kit-chip-pick .kit-field-label').textContent, 'Seen');
  parts(withPicks).picks[0].click();
  eq(got, ['claude-sonnet-4-6', 'billet']);
});

test('tags: tags() presses through to onPick and not the link', () => {
  const got = [];
  let followed = 0;
  const el = tags({ tags: [{ value: 'diazo' }, { value: 'tc', label: 'tools-common' }], onPick: v => got.push(v) });
  const a = document.createElement('a');
  a.href = '#row';
  a.addEventListener('click', () => { followed++; });
  a.append(el);
  fixture().append(a);
  assert(el.matches('span.kit-tags') && !el.hidden, 'span.kit-tags');
  eq(el.getAttribute('aria-label'), 'Tags');
  const bs = [...el.querySelectorAll('button.kit-tag')];
  eq(bs.map(b => [b.textContent, b.title, b.type]), [['diazo', 'Show diazo', 'button'], ['tools-common', 'Show tools-common', 'button']]);
  bs[0].click();
  eq(got, ['diazo']);
  eq(followed, 0, "the link's click handler does not run");
  const none = tags({ tags: [] });
  assert(none.matches('span.kit-tags') && none.hidden && none.children.length === 0, 'no tags: an empty hidden span');
});
