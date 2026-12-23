import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {} }));
const { Deck } = await import('./stage.svelte');

describe('the controls over the picture', () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it('go away three seconds after the last movement', () => {
    const d = new Deck();
    d.poke();
    vi.advanceTimersByTime(2000);
    d.poke();
    vi.advanceTimersByTime(2900);
    expect(d.shown).toBe(true);
    vi.advanceTimersByTime(200);
    expect(d.shown).toBe(false);
  });
  it('stay while something holds them, and count from when the last one lets go', () => {
    const d = new Deck();
    d.poke();
    d.hold('pointer', true);
    d.hold('menu', true);
    d.hold('pointer', false);
    vi.advanceTimersByTime(60_000);
    expect(d.shown).toBe(true);
    d.poke(); // moving while held does not start a countdown
    vi.advanceTimersByTime(60_000);
    expect(d.shown).toBe(true);
    d.hold('menu', false);
    vi.advanceTimersByTime(3100);
    expect(d.shown).toBe(false);
  });
  it('do not come back when a hold ends after they were put away', () => {
    const d = new Deck();
    d.poke();
    d.hold('pointer', true);
    d.hide();
    d.hold('pointer', false);
    vi.advanceTimersByTime(5000);
    expect(d.shown).toBe(false);
  });
});
