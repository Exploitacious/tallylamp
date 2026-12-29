/**
 * Loading a page anew, as signing out does. A step in the history that comes after that would call it off, and a menu or a sheet
 * that was closed a moment ago still owes one (`Router.pushLayer`): so the router asks here first.
 */
let left = false;
export const leaving = (): boolean => left;
export function leaveFor(href: string): void {
  left = true;
  location.assign(href);
}
/** Back on this page from the browser's memory: it goes on as it was. */
if (typeof addEventListener === 'function') addEventListener('pageshow', () => (left = false));
