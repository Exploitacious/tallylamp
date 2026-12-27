import { mount, unmount } from 'svelte';
import type { Card, Series } from '../lib/api/types';
import SeriesSheet from './SeriesSheet.svelte';

/** What the form begins with: nothing, a program, a name that was typed, or a series to change. */
export interface Seed {
  title?: string | undefined;
  channel?: Pick<Card, 'key' | 'title' | 'logo' | 'plate' | 'hue'> | undefined;
  /** When it was seen in the guide. */
  start?: number | undefined;
  series?: Series | undefined;
  /** An hour of the clock and not a show. */
  clock?: boolean | undefined;
}

let on: (() => void) | undefined;
/** Opens the form over whatever is on screen. It is made when it is wanted, so nothing has to have room for it. */
export function openSeries(seed: Seed = {}): void {
  on?.();
  const host = document.createElement('div');
  document.body.append(host);
  const it = mount(SeriesSheet, { target: host, props: { seed, onclose: () => setTimeout(close, 400) } });
  function close() {
    if (on === close) on = undefined;
    void unmount(it);
    host.remove();
  }
  on = close;
}
