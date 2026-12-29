import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { router } from '../../router';
import { leaveFor } from './leave';

beforeEach(() => void vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it('owes the history no step any more once the page is being left: that would call it off', () => {
  const go = vi.spyOn(history, 'go').mockImplementation(() => undefined);
  const assign = vi.fn();
  vi.stubGlobal('location', { assign });

  router.pushLayer(() => undefined)();
  vi.advanceTimersByTime(1000);
  expect(go, 'a closed layer takes its entry away').toHaveBeenCalledTimes(1);
  vi.advanceTimersByTime(5000);

  // A sheet is closed by the very press that leaves, such as choosing a child in it.
  router.pushLayer(() => undefined)();
  leaveFor('/');
  vi.advanceTimersByTime(1000);
  expect(assign).toHaveBeenCalledWith('/');
  expect(go).toHaveBeenCalledTimes(1);

  // Back on this page from the browser's memory, its layers go as before.
  dispatchEvent(new Event('pageshow'));
  router.pushLayer(() => undefined)();
  vi.advanceTimersByTime(1000);
  expect(go).toHaveBeenCalledTimes(2);
});
