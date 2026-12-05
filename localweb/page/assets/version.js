// versionField: one entry's version, as kempt's right column edits a pin.
// Pinned or Rolling as a two-way switch; while pinned, the releases to pick
// from (newest first, each with its date and a mark on a major release) and
// Type a version… for one the list doesn't name; then what is installed and
// the newest release, the newest marked when the installed one is behind.
// The field shows each press at once and onChange hears { pinned, version };
// set redraws it from the page's state.
import { h } from './dom.js';

let ids = 0;

// compareVersions orders two versions by their numbers (0.10.0 after 0.9.9),
// a pre-release (1.0.0-rc.1) before its release; a leading v is ignored.
function compareVersions(a, b) {
  const split = v => {
    const s = String(v).trim().replace(/^v/, '');
    const i = s.search(/[-+]/);
    const core = (i < 0 ? s : s.slice(0, i)).split('.').map(n => parseInt(n, 10) || 0);
    const pre = i >= 0 && s[i] === '-' ? s.slice(i + 1).split('+')[0] : '';
    return { core, pre };
  };
  const x = split(a);
  const y = split(b);
  for (let i = 0; i < Math.max(x.core.length, y.core.length); i++) {
    const d = (x.core[i] || 0) - (y.core[i] || 0);
    if (d) return d < 0 ? -1 : 1;
  }
  if (x.pre === y.pre) return 0;
  if (!x.pre) return 1;
  if (!y.pre) return -1;
  return x.pre.localeCompare(y.pre, undefined, { numeric: true });
}

// versionField draws div.kit-ver-field and returns { el, set(state) }.
export function versionField(o) {
  const releases = o.releases || [];
  const newest = o.newest ?? releases[0]?.version ?? null;
  const installed = o.installed ?? null;
  let pinned = !!o.pinned;
  let version = o.version ?? null;
  // The version Pinned goes back to: the one it had, else installed, else newest.
  let last = version || installed || newest;
  let typing = false;

  const labelId = `kit-ver-label-${++ids}`;
  const label = h('span', { class: 'kit-ver-label', id: labelId }, o.label || 'version');
  const side = value => h('button', { type: 'button', 'data-value': value, onclick: () => setPinned(value === 'pinned') }, value === 'pinned' ? 'Pinned' : 'Rolling');
  const pinBtn = side('pinned');
  const rollBtn = side('rolling');
  const sw = h('div', { class: 'kit-ver-switch', role: 'group', 'aria-labelledby': labelId }, pinBtn, rollBtn);

  const sub = r => [r.version === newest ? 'newest' : null, r.date || null, r.version === installed ? 'installed' : null].filter(Boolean).join(' · ');
  const opts = releases.map(r => h('button', {
    class: 'kit-ver-opt', type: 'button', role: 'option', 'data-version': r.version,
    onclick: () => choose(r.version),
  }, h('span', { class: 'kit-ver-v' }, r.version), r.major ? h('span', { class: 'kit-pill kit-ver-major' }, 'major') : null, h('span', { class: 'kit-ver-sub' }, sub(r))));
  const typeSlot = h('div', { class: 'kit-ver-type-slot' });
  // The listbox is one Tab stop (the chosen release, else the first): ↑ ↓
  // Home End move the focus and the stop, Enter and Space pick.
  const list = h('div', { class: 'kit-ver-list', role: 'listbox', 'aria-label': 'Releases' }, opts);
  const stop = b => {
    for (const o2 of opts) o2.tabIndex = o2 === b ? 0 : -1;
  };
  list.addEventListener('keydown', e => {
    const i = opts.indexOf(e.target);
    if (i < 0 || e.altKey || e.ctrlKey || e.metaKey) return;
    const to = { ArrowUp: i - 1, ArrowDown: i + 1, Home: 0, End: opts.length - 1 }[e.key];
    if (to !== undefined) {
      e.preventDefault();
      const b = opts[Math.max(0, Math.min(opts.length - 1, to))];
      stop(b);
      b.focus();
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      choose(e.target.dataset.version);
    }
  });
  // Space would press the button again on its keyup: the keydown picked it.
  list.addEventListener('keyup', e => { if (e.key === ' ' && opts.includes(e.target)) e.preventDefault(); });
  const pickBox = h('div', { class: 'kit-ver-pick' }, list, typeSlot);

  let now = null;
  if (installed || newest) {
    const behind = !!(installed && newest && compareVersions(installed, newest) < 0);
    now = h('p', { class: 'kit-ver-now' },
      installed ? `installed ${installed}` : null,
      installed && newest ? ' · ' : null,
      newest ? ['newest ', h('span', { class: `kit-ver-newest${behind ? ' behind' : ''}` }, newest)] : null,
      behind ? h('span', { class: 'kit-label-hidden' }, ' (newer than installed)') : null);
  }

  const el = h('div', { class: 'kit-ver-field' }, h('div', { class: 'kit-ver-head' }, label, sw), pickBox, now);

  const known = v => releases.some(r => r.version === v);

  // typeRow is the line under the listbox: Type a version…, the version typed
  // (pressed) when the pin names none of the releases, or the field to type in.
  const typeRow = () => {
    if (typing) {
      const input = h('input', { class: 'kit-input mono', type: 'text', 'aria-label': 'Type a version', placeholder: newest ? `e.g. ${newest}` : 'e.g. 1.4.0', value: version && !known(version) ? version : '' });
      input.addEventListener('keydown', e => {
        if (e.key === 'Escape') {
          e.preventDefault();
          e.stopPropagation();
          typing = false;
          paint(true);
        } else if (e.key === 'Enter') {
          e.preventDefault();
          const v = input.value.trim();
          if (!v) return;
          typing = false;
          choose(v, true);
        }
      });
      return input;
    }
    const custom = pinned && version && !known(version);
    return h('button', {
      class: 'kit-ver-opt kit-ver-type', type: 'button', 'aria-pressed': String(!!custom),
      onclick: () => { typing = true; paint(); typeSlot.querySelector('input').focus(); },
    }, custom ? [h('span', { class: 'kit-ver-v' }, version), h('span', { class: 'kit-ver-sub' }, 'typed')] : 'Type a version…');
  };

  // paint shows the state; back puts the focus on the type row after Esc.
  function paint(back = false) {
    pinBtn.setAttribute('aria-pressed', String(pinned));
    rollBtn.setAttribute('aria-pressed', String(!pinned));
    pinBtn.classList.toggle('on', pinned);
    rollBtn.classList.toggle('on', !pinned);
    pickBox.hidden = !pinned;
    for (const b of opts) b.setAttribute('aria-selected', String(pinned && b.dataset.version === version));
    const had = opts.find(b => b.tabIndex === 0 && b === b.ownerDocument.activeElement);
    stop(had || opts.find(b => b.getAttribute('aria-selected') === 'true') || opts[0]);
    typeSlot.replaceChildren(typeRow());
    if (back) typeSlot.firstChild.focus();
  }

  function setPinned(on) {
    if (on === pinned) return;
    pinned = on;
    if (on) version = last;
    else {
      last = version || last;
      version = null;
    }
    typing = false;
    paint();
    o.onChange?.({ pinned, version });
  }

  function choose(v, focusType = false) {
    if (pinned && v === version) {
      paint(focusType);
      return;
    }
    pinned = true;
    version = last = v;
    paint(focusType);
    o.onChange?.({ pinned, version });
  }

  paint();
  return {
    el,
    set(state) {
      pinned = !!state.pinned;
      version = state.version ?? null;
      if (version) last = version;
      typing = false;
      paint();
    },
  };
}
