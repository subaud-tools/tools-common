// A page's elements, as far as the kit's parts need them to be drawn, typed in
// and pressed in node, for the *.test.mjs beside this file. It knows nothing of
// layout: how a part looks is checked by hand.

// parseOne is one compound selector (button.kit-btn[type="x"]:not([disabled]))
// as a test on an element.
function parseOne(src) {
  const tests = [];
  let s = src;
  const eat = re => { const m = re.exec(s); if (m) s = s.slice(m[0].length); return m; };
  while (s) {
    let m;
    if ((m = eat(/^([a-z][\w-]*|\*)/i))) { const t = m[1]; tests.push(e => t === '*' || e.localName === t); }
    else if ((m = eat(/^\.([\w-]+)/))) { const c = m[1]; tests.push(e => e.classList.contains(c)); }
    else if ((m = eat(/^#([\w-]+)/))) { const i = m[1]; tests.push(e => e.getAttribute('id') === i); }
    else if ((m = eat(/^\[([\w-]+)(?:="([^"]*)")?\]/))) { const [, k, v] = m; tests.push(e => (v === undefined ? e.hasAttribute(k) : e.getAttribute(k) === v)); }
    else if ((m = eat(/^:(not|is)\(((?:[^()]|\([^()]*\))*)\)/))) { const [, how, inner] = m; tests.push((e, root) => matches(e, inner, root) === (how === 'is')); }
    else if (eat(/^:disabled/)) tests.push(e => e.disabled === true);
    else if (eat(/^:scope/)) tests.push((e, root) => e === root);
    else throw new Error(`fakedom: selector ${src}`);
  }
  return (e, root) => tests.every(t => t(e, root));
}

// split cuts src at sep outside brackets.
function split(src, sep) {
  const out = [''];
  let depth = 0;
  for (const c of src) {
    if (c === '(' || c === '[') depth++;
    if (c === ')' || c === ']') depth--;
    if (depth === 0 && c === sep) out.push('');
    else out[out.length - 1] += c;
  }
  return out.map(x => x.trim()).filter(Boolean);
}

function matches(el, selector, root) {
  return split(selector, ',').some(one => {
    const parts = split(one, ' ');
    const at = (e, i) => {
      if (!parseOne(parts[i])(e, root)) return false;
      if (i === 0) return true;
      if (parts[i - 1] === '>') return !!e.parentElement && at(e.parentElement, i - 2);
      for (let p = e.parentElement; p; p = p.parentElement) if (at(p, i - 1)) return true;
      return false;
    };
    return at(el, parts.length - 1);
  });
}

class FakeNode {
  parentElement = null;
  get parentNode() { return this.parentElement; }
  get isConnected() { let n = this; while (n.parentElement) n = n.parentElement; return n === document.documentElement; }
  get nextSibling() { const c = this.parentElement?.childNodes; return c ? c[c.indexOf(this) + 1] ?? null : null; }
  remove() {
    const c = this.parentElement?.childNodes;
    if (!c) return;
    const held = this.contains?.(document.activeElement);
    c.splice(c.indexOf(this), 1);
    this.parentElement = null;
    if (held) document.activeElement = document.body;
  }
}

class FakeText extends FakeNode {
  constructor(data) { super(); this.data = data; }
  get textContent() { return this.data; }
}

// The properties h() may set that are attributes too.
const REFLECTED = { type: 'type', id: 'id', title: 'title', href: 'href', src: 'src', alt: 'alt', placeholder: 'placeholder' };

class FakeElement extends FakeNode {
  childNodes = [];
  style = { setProperty() {}, removeProperty() {} };
  disabled = false;
  hidden = false;
  readOnly = false;
  checked = false;
  tabIndex = -1;
  offsetHeight = 0;
  offsetWidth = 0;
  #attrs = new Map();
  #heard = [];
  #value;

  constructor(tag) {
    super();
    this.localName = tag;
    if (['textarea', 'input', 'select'].includes(tag)) this.#value = '';
    const attrs = this.#attrs;
    const name = k => `data-${k.replace(/[A-Z]/g, c => `-${c.toLowerCase()}`)}`;
    this.dataset = new Proxy({}, {
      get: (_, k) => (typeof k === 'string' ? attrs.get(name(k)) : undefined),
      set: (_, k, v) => { attrs.set(name(k), String(v)); return true; },
      deleteProperty: (_, k) => attrs.delete(name(k)),
    });
    const own = () => (attrs.get('class') || '').split(' ').filter(Boolean);
    const put = xs => attrs.set('class', [...new Set(xs)].join(' '));
    this.classList = {
      contains: c => own().includes(c),
      add: (...cs) => put([...own(), ...cs]),
      remove: (...cs) => put(own().filter(c => !cs.includes(c))),
      toggle: (c, on = !own().includes(c)) => { if (on) put([...own(), c]); else put(own().filter(x => x !== c)); return on; },
    };
    for (const [prop, attr] of Object.entries(REFLECTED)) {
      Object.defineProperty(this, prop, { get: () => attrs.get(attr) ?? '', set: v => attrs.set(attr, String(v)), enumerable: true });
    }
  }
  get tagName() { return this.localName.toUpperCase(); }
  get ownerDocument() { return document; }
  get className() { return this.#attrs.get('class') || ''; }
  set className(v) { this.#attrs.set('class', v); }
  get value() { return this.#value; }
  set value(v) { this.#value = String(v); }
  getAttribute(k) { return k === 'disabled' ? (this.disabled ? '' : null) : k === 'hidden' ? (this.hidden ? '' : null) : this.#attrs.get(k) ?? null; }
  hasAttribute(k) { return this.getAttribute(k) !== null; }
  setAttribute(k, v) { this.#attrs.set(k, String(v)); }
  removeAttribute(k) { this.#attrs.delete(k); }
  toggleAttribute(k, on = !this.hasAttribute(k)) { if (on) this.#attrs.set(k, ''); else this.#attrs.delete(k); return on; }

  get children() { return this.childNodes.filter(c => c instanceof FakeElement); }
  get firstChild() { return this.childNodes[0] ?? null; }
  get firstElementChild() { return this.children[0] ?? null; }
  get nextElementSibling() { const c = this.parentElement?.children; return c ? c[c.indexOf(this) + 1] ?? null : null; }
  get lastElementChild() { return this.children.at(-1) ?? null; }
  get childElementCount() { return this.children.length; }
  get textContent() { return this.childNodes.map(c => c.textContent).join(''); }
  set textContent(v) { this.replaceChildren(...(v === '' ? [] : [String(v)])); }
  #take(nodes) {
    return nodes.map(n => {
      const c = n instanceof FakeNode ? n : new FakeText(String(n));
      c.remove();
      c.parentElement = this;
      return c;
    });
  }
  append(...nodes) { for (const n of nodes) this.childNodes.push(...this.#take([n])); }
  prepend(...nodes) { this.childNodes.unshift(...this.#take(nodes)); }
  insertBefore(node, ref) {
    if (node === ref) return node;
    const [c] = this.#take([node]);
    this.childNodes.splice(ref ? this.childNodes.indexOf(ref) : this.childNodes.length, 0, c);
    return node;
  }
  replaceChildren(...nodes) { for (const c of [...this.childNodes]) c.remove(); this.append(...nodes); }
  replaceWith(node) { const p = this.parentElement; p.insertBefore(node, this); this.remove(); }
  contains(n) { for (; n; n = n.parentElement) if (n === this) return true; return false; }

  matches(sel) { return matches(this, sel, this); }
  closest(sel) { for (let e = this; e; e = e.parentElement) if (matches(e, sel, e)) return e; return null; }
  querySelectorAll(sel) {
    const out = [];
    const walk = e => { for (const c of e.children) { if (matches(c, sel, this)) out.push(c); walk(c); } };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] ?? null; }

  addEventListener(type, fn, capture = false) { this.#heard.push({ type, fn, capture: !!(capture?.capture ?? capture) }); }
  removeEventListener(type, fn) { this.#heard = this.#heard.filter(x => x.type !== type || x.fn !== fn); }
  hear(e, capture) { for (const x of [...this.#heard]) if (x.type === e.type && x.capture === capture && !e.stoppedNow) x.fn.call(this, e); }
  // Capture from the document down, then bubble up, as a page does.
  dispatchEvent(e) {
    if (e instanceof Event) e = event(e.type, { bubbles: e.bubbles }); // node's own can't be given a target
    e.target = this;
    const path = [];
    for (let n = this; n; n = n.parentElement) path.push(n);
    path.push(document);
    for (const [nodes, capture] of [[[...path].reverse(), true], [e.bubbles === false ? [this] : path, false]]) {
      for (const n of nodes) {
        if (e.stopped) return !e.defaultPrevented;
        e.currentTarget = n;
        n.hear(e, capture);
      }
    }
    return !e.defaultPrevented;
  }
  focus() {
    if (!this.isConnected || this.disabled || document.activeElement === this) return;
    const had = document.activeElement;
    document.activeElement = this;
    had?.dispatchEvent?.(event('blur', { bubbles: false }));
    this.dispatchEvent(event('focus', { bubbles: false }));
    this.dispatchEvent(event('focusin'));
  }
  blur() {
    if (document.activeElement !== this) return;
    document.activeElement = document.body;
    this.dispatchEvent(event('blur', { bubbles: false }));
  }
  click() { if (!this.disabled) this.dispatchEvent(event('click', { detail: 1 })); }
  checkVisibility() { return !this.hidden; }
  setSelectionRange() {}
  getBoundingClientRect() { return { top: 0, left: 0, width: 0, height: 0 }; }
}

function event(type, o = {}) {
  return {
    type, bubbles: true, defaultPrevented: false, stopped: false, stoppedNow: false, ...o,
    preventDefault() { this.defaultPrevented = true; },
    stopPropagation() { this.stopped = true; },
    stopImmediatePropagation() { this.stopped = this.stoppedNow = true; },
  };
}

// The one page, in place before the kit's files load: import this file first.
const document = new FakeElement('#document');
document.documentElement = new FakeElement('html');
document.body = new FakeElement('body');
document.documentElement.append(document.body);
document.activeElement = document.body;
document.visibilityState = 'visible';
document.createElement = tag => new FakeElement(tag);
document.createElementNS = (_, tag) => new FakeElement(tag);
document.querySelectorAll = sel => document.documentElement.querySelectorAll(sel);
document.querySelector = sel => document.querySelectorAll(sel)[0] ?? null;
Object.assign(globalThis, { document, Node: FakeNode, Element: FakeElement, CSS: { escape: s => s } });
globalThis.window = globalThis;
globalThis.visualViewport = { offsetTop: 0, height: 800, addEventListener() {}, removeEventListener() {} };
globalThis.addEventListener ??= () => {};

// show puts el in the page, in place of what the test before left there.
export function show(...els) { document.body.replaceChildren(...els); return els[0]; }

// type is the reader's words in a box: it takes the focus and its text changes.
export function type(box, text) {
  box.focus();
  box.value = text;
  box.dispatchEvent(event('input'));
}

export function key(el, k, o = {}) { const e = event('keydown', { key: k, ...o }); el.dispatchEvent(e); return e; }

// button is the one in root that reads label.
export function button(root, label) {
  const found = root.querySelectorAll('button').find(b => b.textContent === label);
  if (!found) throw new Error(`no button ${label} in: ${root.textContent}`);
  return found;
}

export const sheets = () => document.querySelectorAll('.kit-sheet');
