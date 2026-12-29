// @vitest-environment happy-dom
/** What can be done when something does not play: nothing is offered that brings nothing. */
import { flushSync, mount, unmount } from 'svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';

const playing = vi.hoisted(() => ({
  player: { failure: undefined as { code: string; say: string } | undefined, retry: () => undefined },
}));
vi.mock('../lib/player', () => playing);
const { default: Ways } = await import('./Ways.svelte');

let made: object | undefined;
afterEach(async () => {
  if (made) await unmount(made);
  document.body.innerHTML = '';
});
const offered = (code: string, small = false) => {
  playing.player.failure = { code, say: '' };
  made = mount(Ways, { target: document.body, props: { small, onfree: () => undefined } });
  flushSync();
  return [...document.querySelectorAll('button')].map((b) => b.textContent!.trim());
};

describe('a movie that only an adult can play', () => {
  it('offers no "Try again"', () => {
    expect(offered('may_be_another')).toEqual(['Close']);
  });
  it('can still be left in the small picture', () => {
    expect(offered('may_be_another', true)).toEqual(['Close']);
  });
  it('is not every failure', () => {
    expect(offered('provider')).toEqual(['Try again', 'Close']);
  });
});
