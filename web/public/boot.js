// Runs before the first paint, so that nothing flashes or jumps: the theme and TV mode this screen used last, as
// src/lib/look.svelte.ts will have them. Apart from the page, so a strict content security policy needs no exception.
(function () {
  var root = document.documentElement;
  var look = {};
  try {
    look = JSON.parse(localStorage.getItem('tl-look') || '{}');
  } catch (e) {
    look = {};
  }
  var tv = look.tv;
  var tvBrowser = /\b(?:smart-?tv|tizen|web0s|webos|netcast|bravia|vidaa|hbbtv|googletv|google tv|android tv|crkey|aft[a-z]{1,2}\b|roku|philipstv)/i.test(navigator.userAgent);
  var asked = /[?&]tv=([01])/.exec(location.search);
  if (asked) tv = asked[1] === '1';
  if (tv !== look.tv) {
    look.tv = tv;
    try {
      localStorage.setItem('tl-look', JSON.stringify(look));
    } catch (e) {
      console.warn('TV mode was not kept', e);
    }
  }
  if (tv === undefined) tv = tvBrowser;
  var theme = look.theme || 'dark';
  if (theme === 'auto') theme = matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  root.dataset.theme = theme;
  if (tv) {
    root.setAttribute('data-remote', '');
    if (matchMedia('(min-width: 960px)').matches) root.setAttribute('data-tv', '');
  }
  if (look.lean ?? (tvBrowser || navigator.hardwareConcurrency <= 2)) root.setAttribute('data-lean', '');
})();
