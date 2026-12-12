// Classic script for <head>: applies the look before first paint (modules are
// deferred and would flash). The look is the one your kempt layer writes to
// ~/.config/subaud/pages.json, placed by the page server: page.With serves
// this file with the line below filled in at each request. '' follows the
// system. theme.js reads it back from the root's data-theme.
//   <script src="/_kit/boot.js"></script>
(function () {
  var look = '';
  if (look === 'light' || look === 'dark') document.documentElement.dataset.theme = look;
})();
