// mockup.js: the kit's script for mockups. A classic script with no imports
// and nothing else of the kit loaded but kit.css: diazo inlines it into every
// mockup, which runs sandboxed with no network. It does two things.
//
// Columns: it lays each .kit-app out by the window's width as frame.js's
// narrowMode does on a real page: kit-narrow at oneAtATime wide or less,
// kit-two (with the right side open, or the left with no right) up to
// twoColumns, and neither wider, following the window as it changes.
//
// Walkthrough: on a page with section[data-step] elements it shows one at a
// time under a fixed bar: a label, Back, a picker of "n of N · title", the
// step's data-where, Next, and its data-say. A press on [data-go="<id>"] shows
// that step. The page opens on #step=<id> in its address, else the first, and
// keeps the address on the shown step. Each shown step is posted to the parent
// page as {type: 'kit:walk-step', id, title, n, of} when the page is framed.
//
//   <section data-step="open" data-title="Open the plan" data-where="Your device"
//            data-say="Or say: open the plan"> ...the screen... </section>
(function () {
  // frame.js's KIT_WIDTHS; page_test.go fails when the two differ.
  var WIDTHS = { oneAtATime: 999, twoColumns: 1319 };

  function columns() {
    var narrow = matchMedia('(width <= ' + WIDTHS.oneAtATime + 'px)');
    var two = matchMedia('(width <= ' + WIDTHS.twoColumns + 'px)');
    function follow() {
      var inTwo = two.matches && !narrow.matches;
      document.querySelectorAll('.kit-app').forEach(function (a) {
        var right = !!a.querySelector(':scope > .kit-right-col');
        a.classList.toggle('kit-narrow', narrow.matches);
        a.classList.toggle('kit-two', inTwo);
        a.classList.toggle('kit-two-right', inTwo && right);
        a.classList.toggle('kit-two-left', inTwo && !right);
      });
    }
    narrow.addEventListener('change', follow);
    two.addEventListener('change', follow);
    // A frame can parse before it has its size: look again once it has.
    addEventListener('resize', follow);
    addEventListener('load', follow);
    follow();
  }

  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text) e.textContent = text;
    return e;
  }

  function walkthrough() {
    var steps = Array.prototype.slice.call(document.querySelectorAll('section[data-step]'));
    if (!steps.length) return;
    document.documentElement.classList.add('kit-walk-page');

    var bar = el('div', 'kit-walk');
    bar.setAttribute('role', 'group');
    bar.setAttribute('aria-label', 'Mockup walkthrough');
    var tag = el('span', 'kit-walk-tag', 'Mockup walkthrough:');
    var back = el('button', 'kit-walk-back', '‹ Back');
    back.type = 'button';
    var pick = el('select', 'kit-walk-pick');
    pick.setAttribute('aria-label', 'Go to step');
    var where = el('span', 'kit-walk-where');
    var next = el('button', 'kit-walk-next', 'Next ›');
    next.type = 'button';
    var say = el('span', 'kit-walk-say');
    steps.forEach(function (s, n) {
      pick.add(new Option((n + 1) + ' of ' + steps.length + ' · ' + (s.dataset.title || s.dataset.step), String(n)));
    });
    bar.append(tag, back, pick, where, next, say);
    document.body.append(bar);

    // Each step's foot clears the bar, however many lines it wraps to.
    function clear() {
      document.documentElement.style.setProperty('--kit-walk-h', bar.offsetHeight + 'px');
    }
    if (typeof ResizeObserver === 'function') new ResizeObserver(clear).observe(bar);
    addEventListener('resize', clear);
    addEventListener('load', clear);
    clear();

    var at = -1;
    function show(n) {
      n = Math.max(0, Math.min(steps.length - 1, n));
      if (n === at) return;
      at = n;
      var s = steps[n];
      steps.forEach(function (x, k) { x.classList.toggle('kit-walk-on', k === n); });
      pick.value = String(n);
      where.textContent = s.dataset.where || '';
      where.hidden = !s.dataset.where;
      say.textContent = s.dataset.say || '';
      say.hidden = !s.dataset.say;
      back.disabled = n === 0;
      next.disabled = n === steps.length - 1;
      clear();
      try {
        // the whole address: a bare #… resolves against a srcdoc frame's base
        history.replaceState(history.state, '', location.href.split('#')[0] + '#step=' + encodeURIComponent(s.dataset.step));
      } catch (e) {
        // an address that can't change (a sandboxed frame): the step still shows
      }
      if (window.parent !== window) {
        window.parent.postMessage({ type: 'kit:walk-step', id: s.dataset.step, title: s.dataset.title || '', n: n + 1, of: steps.length }, '*');
      }
    }
    function find(id) {
      for (var k = 0; k < steps.length; k++) if (steps[k].dataset.step === id) return k;
      return -1;
    }

    back.addEventListener('click', function () { show(at - 1); });
    next.addEventListener('click', function () { show(at + 1); });
    pick.addEventListener('change', function () { show(Number(pick.value)); });
    document.addEventListener('click', function (e) {
      var go = e.target.closest && e.target.closest('[data-go]');
      if (!go) return;
      var k = find(go.dataset.go);
      if (k < 0) return;
      e.preventDefault();
      show(k);
    });
    var m = /^#step=(.*)$/.exec(location.hash);
    var start = -1;
    if (m) {
      try { start = find(decodeURIComponent(m[1])); } catch (err) { start = -1; } // a malformed address opens the first step
    }
    show(start < 0 ? 0 : start);
  }

  function start() {
    columns();
    walkthrough();
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start);
  else start();
})();
