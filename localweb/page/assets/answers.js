// answers.js: a box and its answers. What the reader wrote goes with whichever
// answer they press, so no tool has to hand it over itself.
import { buttons, h } from './dom.js';

// answerBar draws box ({ el, box }, what createDrafts().box() returns), then
// one row of the answers under it: each a button (buttons(), so fill, danger,
// disabled, title and data hold) whose run hears the box's trimmed text, ''
// when there is none. A press leaves the words in the box: the caller empties
// it once the send succeeded (drafts.take(key)), so a refused one keeps them.
export function answerBar({ box, answers }) {
  return h('div', { class: 'kit-answers' }, box.el,
    buttons(answers.map(a => ({ ...a, run: () => a.run?.(box.box.value.trim()) }))));
}
