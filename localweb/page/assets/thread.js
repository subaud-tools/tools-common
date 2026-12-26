// thread.js: the right column, the messages of what is in front of the reader
// and a box for one more. What a message says and links to, and what the note
// box holds, are the caller's.
import { button, buttons, h, linkButton, messagePill } from './dom.js';
import { submitOnEnter } from './enter.js';
import { badge } from './marks.js';
import { timeText } from './time.js';
import { workingLine } from './track.js';

// fullTime is the whole moment, for a title over timeText's short words.
function fullTime(at) {
  const d = new Date(at);
  return Number.isNaN(d.getTime()) ? null : d.toLocaleString([], { dateStyle: 'full', timeStyle: 'short' });
}

function linkTo(l) {
  return h('a', {
    class: 'kit-thread-ref',
    href: l.href,
    onclick: e => {
      e.preventDefault();
      l.open();
    },
  }, l.text);
}

// AGENT_STATES are where a thread's agent stands: each one's words and tone.
const AGENT_STATES = {
  opening: ['opening', 'wait'],
  asked: ['asked', 'wait'],
  working: ['working', 'agent'],
  answered: ['answered', 'ok'],
  needs_you: ['needs you', 'you'],
};
const stateBadge = state => badge(...(AGENT_STATES[state] || [state]));

// message draws m. agent, on the one message that has it, is where the thread's
// agent stands: its state after the name, its button at the line's right end,
// and what it is doing at the message's foot.
function message(m, { attachments, render, agent = {} }) {
  const user = m.from === 'user';
  return h('li', { class: `kit-thread-msg ${user ? 'user' : 'agent'}`, 'data-msg': m.id === undefined ? null : String(m.id), 'data-agent': agent.state || null },
    h('div', { class: 'kit-thread-msg-head' },
      h('b', null, user ? 'You' : m.name || 'Agent'),
      agent.state ? stateBadge(agent.state) : null,
      m.words || m.link
        ? h('span', null, m.words, m.link ? [m.words ? ' · ' : '', linkTo(m.link)] : null)
        : null,
      m.at ? h('span', { class: 'kit-meta', title: fullTime(m.at) }, timeText(m.at)) : null,
      user && m.state ? messagePill(m.state, m.stateLine, m.stateLabel) : null,
      agent.button ? button(agent.button) : null),
    m.text
      ? render
        ? h('div', { class: 'kit-thread-msg-text kit-thread-msg-md' }, render(m))
        : h('p', { class: 'kit-thread-msg-text' }, m.text)
      : null,
    attachments && m.id !== undefined ? attachments(m) : null,
    agent.working ? workingLine({ text: agent.working }) : null);
}

// threadMessage is one message: who (an agent's own name, Agent with none), its
// words and link, when (nothing with no at), the state of one of yours, its
// text, then whatever attachments(m) draws. render(m), when given, draws the
// text (markdown, say) in place of a plain paragraph.
export function threadMessage(m, attachments, render) {
  return message(m, { attachments, render });
}

// messagesOf are a thread's messages. With its agent, the agent's line is its
// newest message's, or one of its own at the end while the newest is yours or
// there is none.
function messagesOf({ agent, attachments, render, ...o }) {
  const messages = o.messages || [];
  const all = agent && messages.at(-1)?.from !== 'agent' ? [...messages, { from: 'agent' }] : messages;
  return all.map((m, i) => message(agent && !m.name ? { ...m, name: agent.name } : m,
    { attachments, render, agent: agent && i === all.length - 1 ? agent : undefined }));
}

// The key as a button that copies this page's address with #<target>.
function copyLink(key, target) {
  const b = h('button', { type: 'button', class: 'kit-label-link', title: 'Copy link' }, key);
  b.onclick = () =>
    void navigator.clipboard
      .writeText(`${location.origin}${location.pathname}${location.search}#${target}`)
      .then(() => {
        b.textContent = 'Copied';
        setTimeout(() => (b.textContent = key), 1500);
      });
  return b;
}

// thread is the column's content. With no id it holds only the empty words.
// key, when given, copies a link to #<link> (default the id); readOnly leaves it
// plain text and draws no note box. note is { el, box, send, label }: el goes in
// the column, and Enter in box or the note's button (labelled label, default
// Send note) calls send. attachments and
// render reach each message, as threadMessage takes them. actions are
// link-buttons at the name's right end (Close), and status, a node or several (a
// workingLine, an error's line), sits between the messages and the note box.
// agent is who the thread is with and where it stands, { name, state, working,
// button }, drawn on one line whether it has said anything or not.
export function thread(o) {
  if (!o.id) return h('div', { class: 'kit-thread' }, h('p', { class: 'kit-empty' }, o.empty));
  const note = o.readOnly ? null : o.note;
  if (note?.send) submitOnEnter(note.box, note.send);
  const messages = messagesOf(o);
  return h('div', { class: 'kit-thread', 'data-thread': o.id },
    h('div', { class: 'kit-label' }, 'Thread'),
    o.actions?.length
      ? h('div', { class: 'kit-thread-top' }, h('p', { class: 'kit-thread-name' }, o.name), o.actions.map(linkButton))
      : h('p', { class: 'kit-thread-name' }, o.name),
    o.key
      ? h('p', { class: 'kit-key kit-thread-key' }, o.readOnly ? o.key : copyLink(o.key, o.link ?? o.id))
      : null,
    messages.length
      ? h('ul', { class: 'kit-thread-msgs' }, messages)
      : h('p', { class: 'kit-empty' }, 'No messages yet.'),
    o.status ?? null,
    note
      ? h('div', { class: 'kit-note-line' }, note.el, buttons([{ label: note.label || 'Send note', run: note.send }]))
      : null);
}
