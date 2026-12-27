// Theme: every page's one look, light or dark, kept in the file your kempt
// layer writes (~/.config/subaud/pages.json) and set in Layers under Pages.
// boot.js applies it before first paint as the root's data-theme; absent
// follows the system. Nothing is remembered in the browser.

function current() {
  const v = document.documentElement.dataset.theme;
  return v === 'light' || v === 'dark' ? v : 'system';
}

// initTheme returns the page's look. tool names the page, for the caller's
// sake; the look is the same on every page.
export function initTheme(_tool) {
  return {
    get: current,
    // set forces a look on this page alone, never stored: a tool's ?theme=
    // screenshots use it. The look you keep is set in Layers under Pages.
    set(m) {
      if (!['system', 'light', 'dark'].includes(m)) throw new Error(`unknown theme mode: ${m}`);
      const root = document.documentElement;
      if (m === 'system') root.removeAttribute('data-theme');
      else root.dataset.theme = m;
    },
  };
}
