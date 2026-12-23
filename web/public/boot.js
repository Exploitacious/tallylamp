// Runs before the first paint: the theme, density and TV mode this screen used last, so nothing flashes.
// Kept outside the page so a strict content security policy needs no exception. See src/lib/look.svelte.ts.
(function () {
  var root = document.documentElement;
  var look = {};
  try {
    look = JSON.parse(localStorage.getItem('tl-look') || '{}');
  } catch (e) {
    look = {};
  }
  var tv = look.tv;
  var ua = navigator.userAgent;
  var tvBrowser = /\b(?:smart-?tv|tizen|web0s|webos|netcast|bravia|vidaa|hbbtv|googletv|google tv|android tv|crkey|roku)/i.test(ua);
  if (/[?&]tv=1/.test(location.search)) tv = true;
  if (/[?&]tv=0/.test(location.search)) tv = false;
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
  if (tv) root.setAttribute('data-tv', '');
  if (look.lean || tvBrowser || (navigator.hardwareConcurrency || 8) <= 2) root.setAttribute('data-lean', '');
})();
