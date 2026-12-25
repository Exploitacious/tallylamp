/**
 * A "not now" somebody said on this screen, such as to being asked what they like. It is no answer from the server, so unlike
 * the kept answers (persist.ts) a new version does not forget it, and neither does the next person taking the screen.
 */
const name = (what: string, profile: string) => `tl-no:${profile}:${what}`;

export function dismissed(what: string, profile = ''): boolean {
  try {
    return localStorage.getItem(name(what, profile)) !== null;
  } catch (err) {
    console.warn('what was dismissed here could not be read', err);
    return false;
  }
}

export function dismiss(what: string, profile = ''): void {
  try {
    localStorage.setItem(name(what, profile), '1');
  } catch (err) {
    console.warn('what was dismissed here could not be kept', err);
  }
}
