/**
 * Whether this screen has a keyboard. A browser does not say, so the first letter somebody types tells; a remote has digits at most.
 * Remembered, because a television keeps its keyboard, or keeps not having one.
 */
const STORE = 'tl-keyboard';

class Keyboard {
  seen = $state(read());
  note(): void {
    if (this.seen) return;
    this.seen = true;
    try {
      localStorage.setItem(STORE, '1');
    } catch (err) {
      console.warn('this screen will ask again whether it has a keyboard', err);
    }
  }
}
function read(): boolean {
  try {
    return localStorage.getItem(STORE) === '1';
  } catch {
    return false; // storage is blocked: found out again on the first letter
  }
}
export const keyboard = new Keyboard();
