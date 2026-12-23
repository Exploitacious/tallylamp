import { isTvBrowser, look } from './look.svelte';

/** What this browser is, for its name in the house and for how it signs in. */
export function screenKind(): 'tv' | 'tablet' | 'phone' | 'desktop' {
  const ua = navigator.userAgent;
  if (look.tv || isTvBrowser()) return 'tv';
  // An iPad says it is a Mac, but Macs have no touch screens.
  if (/ipad|tablet/i.test(ua) || (/macintosh/i.test(ua) && navigator.maxTouchPoints > 1)) return 'tablet';
  return /mobi|iphone|android/i.test(ua) ? 'phone' : 'desktop';
}

/** A first guess at what people will call it. */
export function screenName(): string {
  const ua = navigator.userAgent;
  const kind = screenKind();
  if (kind === 'tv') return 'TV';
  if (kind === 'tablet') return /ipad|macintosh/i.test(ua) ? 'iPad' : 'Tablet';
  if (/iphone/i.test(ua)) return 'iPhone';
  if (/android/i.test(ua)) return 'Android phone';
  if (/mac/i.test(ua)) return 'Mac';
  if (/windows/i.test(ua)) return 'Windows PC';
  return 'Computer';
}
