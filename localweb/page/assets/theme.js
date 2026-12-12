// Theme: every page's one look, light or dark, kept in the file your kempt
// layer writes (~/.config/subaud/pages.json) and set in Layers under Pages.
// boot.js applies it before first paint as the root's data-theme; absent
// follows the system. Nothing is remembered in the browser.

// Where the Light / dark control opens: the settings, at Pages.
const LOOK_SETTINGS = '/api/kit/settings?of=pages';

function current() {
  const v = document.documentElement.dataset.theme;
  return v === 'light' || v === 'dark' ? v : 'system';
}

// initTheme returns the page's look. A control element, when given, shows the
// look in its title and opens the settings at Pages on click. tool names the
// page, for the caller's sake; the look is the same on every page.
export function initTheme(tool, control) {
  if (control) {
    const mode = current();
    control.title = `Light or dark: ${mode}, set in Layers under Pages`;
    control.dataset.mode = mode;
    control.addEventListener('click', () => location.assign(LOOK_SETTINGS));
  }
  return { get: current };
}
