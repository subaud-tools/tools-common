// approve.js: the one approve control (Approve, Confirm, Looks right, Sign off
// and the like). While the agent works on a note of the reader's on its thing
// (msgstate's holds), it is held: greyed, it can't be pressed, and the agent's
// working line shows under it. The note box beside it stays usable.
import { h } from './dom.js';

// approveButton draws button.kit-btn.fill reading label, whose press runs run,
// in div.kit-approve. box is the note box beside it ({ el, box }, what
// createDrafts().box() returns; the tool places it): run hears its trimmed
// text, and the caller empties it once the send succeeded. held is null (live)
// or { line } (the agent's working line, '' for none). It returns
// { el, set(held) }.
export function approveButton({ label, run, held = null, box = null }) {
  const press = () => (box ? run(box.box.value.trim()) : run());
  const btn = h('button', { class: 'kit-btn fill', type: 'button', onclick: () => { if (!btn.disabled) press(); } }, label);
  const el = h('div', { class: 'kit-approve' }, btn);
  let msg = null;

  function set(next) {
    msg?.remove();
    msg = null;
    btn.disabled = !!next;
    if (!next) {
      btn.removeAttribute('aria-disabled');
      return;
    }
    btn.setAttribute('aria-disabled', 'true');
    msg = h('p', { class: 'kit-msg-line' }, next.line ? `working: ${next.line}` : 'working');
    el.append(msg);
  }
  set(held);
  return { el, set };
}
