import type { Boot } from './api/types';

/*
 * "Open on the last channel" (Prefs.resumeLive): as the app opens at home, the last channel of this screen starts. Only when
 * nobody loses anything by it: the line is free, or what is on it is that channel, which this screen can join.
 */
export function lastToOpen(boot: Boot | undefined): string | undefined {
  const last = boot?.recent?.[0];
  if (boot?.state !== 'ready' || !boot.prefs?.resumeLive || !last) return undefined;
  return boot.line?.state === 'free' || boot.line?.join?.key === last.key ? last.key : undefined;
}

/** Something was playing when this page was reloaded (player/memory.ts). That comes back by itself. */
export function wasPlaying(): boolean {
  try {
    return !!sessionStorage.getItem('tl-left');
  } catch {
    return false; // storage is blocked here: nothing was kept in it
  }
}

let own: string | undefined;

export function openLast(boot: Boot | undefined, open: (key: string) => void): void {
  const key = wasPlaying() ? undefined : lastToOpen(boot);
  if (!key) return;
  own = key;
  open(key);
}

/** Whether this channel is opening by itself, asked once by the page that plays it: nobody pressed anything. */
export function byItself(key: string): boolean {
  const was = own === key;
  own = undefined;
  return was;
}
