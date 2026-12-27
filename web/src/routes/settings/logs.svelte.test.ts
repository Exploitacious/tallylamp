import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { notices } from '../../lib/api';
import Logs from './Logs.svelte';

vi.mock('../../lib/api/later', () => ({
  later: {},
  laterData: { logs: () => ({ data: [{ id: 1, name: 'Desk', about: '', at: 0, size: 10 }], error: undefined }) },
  logUrl: (id: number) => `/api/logs/${id}`,
}));

beforeEach(() => {
  vi.useFakeTimers();
  // A request nobody answers: it ends only when whoever asked calls it off.
  vi.stubGlobal(
    'fetch',
    vi.fn(
      (_url: unknown, init?: RequestInit) =>
        new Promise<Response>((_done, no) =>
          init?.signal?.addEventListener('abort', () => no(new DOMException('aborted', 'AbortError'))),
        ),
    ),
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it('says that a log did not open when it never comes, and closes what it was to be shown in', async () => {
  const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
  const target = document.body.appendChild(document.createElement('div'));
  const page = mount(Logs, { target });
  flushSync();
  target.querySelector<HTMLButtonElement>('li button')!.click(); // Read
  await vi.advanceTimersByTimeAsync(100);
  const sheet = () => document.querySelector<HTMLDialogElement>('dialog[open]');
  expect(sheet(), 'the log is asked for in a sheet').not.toBeNull();

  await vi.advanceTimersByTimeAsync(16_000);
  expect(notices.items.map((n) => n.kind)).toEqual(['warn']);
  expect(sheet()).toBeNull();
  await unmount(page);
  target.remove();
  warn.mockRestore();
});
