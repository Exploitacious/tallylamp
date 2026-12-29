import { setRepeating } from './engine';

/** Gamepads: the pad and left stick are arrows, the rest are the keys a remote would have. Loaded with the first one (keys.ts). */
export function watchPads(press: (name: string, repeat: boolean) => void): () => void {
  const BUTTONS: Record<number, string> = {
    0: 'Enter',
    1: 'Back',
    2: 'MediaPlayPause',
    3: 'ContextMenu',
    4: 'ChannelDown',
    5: 'ChannelUp',
    6: 'MediaRewind',
    7: 'MediaFastForward',
    8: 'Info',
    9: 'Guide',
    12: 'ArrowUp',
    13: 'ArrowDown',
    14: 'ArrowLeft',
    15: 'ArrowRight',
  };
  const since = new Map<string, { at: number; next: number }>();
  let frame = 0;
  const fire = (name: string, repeat: boolean) => {
    if (name === 'Enter') {
      if (!repeat) (document.activeElement as HTMLElement | null)?.click();
    } else press(name, repeat);
  };
  const poll = () => {
    frame = 0;
    const pads = navigator.getGamepads().filter((p): p is Gamepad => !!p);
    if (pads.length === 0) return;
    const now = performance.now();
    const down = new Set<string>();
    for (const p of pads) {
      p.buttons.forEach((b, i) => b.pressed && BUTTONS[i] && down.add(BUTTONS[i]));
      const [x = 0, y = 0] = p.axes;
      if (x < -0.6) down.add('ArrowLeft');
      else if (x > 0.6) down.add('ArrowRight');
      if (y < -0.6) down.add('ArrowUp');
      else if (y > 0.6) down.add('ArrowDown');
    }
    for (const name of since.keys()) if (!down.has(name)) since.delete(name);
    if (!document.hasFocus()) down.clear();
    for (const name of down) {
      const s = since.get(name);
      if (!s) {
        since.set(name, { at: now, next: now + 420 });
        fire(name, false);
      } else if (now >= s.next) {
        s.next = now + 90;
        fire(name, true);
      }
    }
    if (down.size === 0) setRepeating(false);
    frame = requestAnimationFrame(poll);
  };
  const wake = () => {
    if (!frame) frame = requestAnimationFrame(poll);
  };
  if (!('getGamepads' in navigator)) return () => undefined;
  addEventListener('gamepadconnected', wake);
  wake(); // it is loaded because there is one
  return () => {
    removeEventListener('gamepadconnected', wake);
    cancelAnimationFrame(frame);
  };
}
