import { mount, unmount } from 'svelte';
import type { ErrorBody } from '../api/types';
import { player } from '../player';
import PinSheet from './PinSheet.svelte';

/**
 * What to do about an answer that says an adult's PIN is missing. Loaded by `call` when one comes. Asking is only for what somebody
 * has just pressed: a page that reads something locked shows that it is, and has a button.
 */
let open: Promise<boolean> | undefined;

/** The words over the pad, or nothing when nobody is to be asked. */
export function question(code: string, method: string): string | undefined {
  if (code === 'settings_locked') return 'Enter an adult PIN to continue.';
  if (code === 'locked' && method !== 'GET') return 'This channel is locked. Enter an adult PIN to watch it.';
  return undefined;
}

/**
 * What a PIN is typed for, which a screen that asks every time has to say: the server names it, also for what goes by a number alone
 * (a recording, a jump in what plays) and has no body. Else it is what was pressed: a play request has a target, a recording a channel.
 */
export function keyOf(body: unknown, said?: ErrorBody): string | undefined {
  const b = body as { target?: { key?: string }; channel?: string } | undefined;
  return said?.key ?? b?.target?.key ?? b?.channel;
}

/** Asks for the PIN. True when it was right, and what was refused can be asked for again. */
export async function asked(err: ErrorBody, method: string, body: unknown): Promise<boolean> {
  if (err.code === 'app_locked') {
    void (await import('../api')).session.refresh(); // to the door
    return false;
  }
  const label = question(err.code, method);
  if (!label) return false;
  const key = keyOf(body, err);
  if (err.code === 'locked') player.hush(key);
  return askPin(label, err.code === 'locked' ? 'channels' : 'settings', key);
}

/**
 * One pad at a time: whoever else needs the PIN meanwhile gets the same answer. `page`: it stands before a page and not before
 * something that was pressed, so it goes by itself once the page is open.
 */
export function askPin(label: string, what: 'channels' | 'settings', key?: string, page = false): Promise<boolean> {
  open ??= new Promise<boolean>((done) => {
    const host = document.body.appendChild(document.createElement('div'));
    const sheet = mount(PinSheet, {
      target: host,
      props: {
        label,
        what,
        key,
        page,
        ondone: (right: boolean) => {
          open = undefined;
          done(right);
          setTimeout(() => void unmount(sheet).then(() => host.remove()), 400); // it slides away first
        },
      },
    });
  });
  return open;
}
