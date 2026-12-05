// approve.js: the one approve control (Approve, Confirm, Looks right, Sign off
// and the like). While the agent works on a note of the reader's on its thing
// (msgstate's holds), it is held: greyed, it can't be pressed, and the agent's
// working line shows under it. The note box beside it is the tool's and stays
// usable.
import { h } from './dom.js';

// approveButton draws button.kit-btn.fill reading label, whose press runs run,
// in div.kit-approve. held is null (live) or { line } (the agent's working
// line, '' for none). It returns { el, set(held) }.
export function approveButton({ label, run, held = null }) {
  const btn = h('button', { class: 'kit-btn fill', type: 'button', onclick: () => { if (!btn.disabled) run(); } }, label);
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
    const line = next.line ? `: ${next.line}` : '';
    msg = h('p', { class: 'kit-msg-line' }, `${label} waits while the agent works on your note${line}. You can still add a note.`);
    el.append(msg);
  }
  set(held);
  return { el, set };
}
