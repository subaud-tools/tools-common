// thread.js: the right column, the messages of what is in front of the reader
// and a box for one more. What a message says and links to, and what the note
// box holds, are the caller's.
import { buttons, h, linkButton, messagePill } from './dom.js';
import { submitOnEnter } from './enter.js';

// timeText is a moment as every page writes it: 4:05 PM today, Dec 3, 4:05 PM
// this year, Dec 3, 2025 before that. day leaves the clock out (Today, Dec 3).
// now is the moment it is read from. What isn't a date is given back as it is.
export function timeText(at, { day = false, now = new Date() } = {}) {
  const d = new Date(at);
  if (at === null || at === undefined || at === '' || Number.isNaN(d.getTime())) return at === null || at === undefined ? '' : String(at);
  const clock = { hour: 'numeric', minute: '2-digit' };
  const date = { month: 'short', day: 'numeric' };
  if (d.toDateString() === now.toDateString()) return day ? 'Today' : d.toLocaleTimeString([], clock);
  if (d.getFullYear() !== now.getFullYear()) return d.toLocaleDateString([], { ...date, year: 'numeric' });
  return day ? d.toLocaleDateString([], date) : d.toLocaleString([], { ...date, ...clock });
}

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

// threadMessage is one message: who, its words and link, when, the state of one
// of yours, its text, then whatever attachments(m) draws. render(m), when
// given, draws the text (markdown, say) in place of a plain paragraph.
export function threadMessage(m, attachments, render) {
  const user = m.from === 'user';
  return h('li', { class: `kit-thread-msg ${user ? 'user' : 'agent'}`, 'data-msg': String(m.id) },
    h('div', { class: 'kit-thread-msg-head' },
      h('b', null, user ? 'You' : 'Agent'),
      m.words || m.link
        ? h('span', null, m.words, m.link ? [m.words ? ' · ' : '', linkTo(m.link)] : null)
        : null,
      h('span', { class: 'kit-meta', title: fullTime(m.at) }, timeText(m.at)),
      user && m.state ? messagePill(m.state, m.stateLine) : null),
    m.text
      ? render
        ? h('div', { class: 'kit-thread-msg-text kit-thread-msg-md' }, render(m))
        : h('p', { class: 'kit-thread-msg-text' }, m.text)
      : null,
    attachments ? attachments(m) : null);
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
export function thread(o) {
  if (!o.id) return h('div', { class: 'kit-thread' }, h('p', { class: 'kit-empty' }, o.empty));
  const note = o.readOnly ? null : o.note;
  if (note?.send) submitOnEnter(note.box, note.send);
  return h('div', { class: 'kit-thread', 'data-thread': o.id },
    h('div', { class: 'kit-label' }, 'Thread'),
    o.actions?.length
      ? h('div', { class: 'kit-thread-top' }, h('p', { class: 'kit-thread-name' }, o.name), o.actions.map(linkButton))
      : h('p', { class: 'kit-thread-name' }, o.name),
    o.key
      ? h('p', { class: 'kit-key kit-thread-key' }, o.readOnly ? o.key : copyLink(o.key, o.link ?? o.id))
      : null,
    o.messages?.length
      ? h('ul', { class: 'kit-thread-msgs' }, o.messages.map(m => threadMessage(m, o.attachments, o.render)))
      : h('p', { class: 'kit-empty' }, 'No messages yet.'),
    o.status ?? null,
    note
      ? h('div', { class: 'kit-note-line' }, note.el, buttons([{ label: note.label || 'Send note', run: note.send }]))
      : null);
}
