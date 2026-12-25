import { beforeEach, describe, expect, it, vi } from 'vitest';
import { session } from '../../lib/api';
import type { Boot, Card, Taste } from '../../lib/api/types';
import { invalidate } from '../../lib/api/cache.svelte';
import { notNow, wanted } from './ask';

const h = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('../../lib/api/client', async (real) => {
  const mod = await real<typeof import('../../lib/api/client')>();
  return { ...mod, get: h.get };
});
const as = (id: string, kind = 'adult') =>
  (session.boot = { profile: { id, name: id, kind, color: 'news' } } as unknown as Boot);
const to = (from: number, offer = 1) => {
  invalidate('taste');
  h.get.mockResolvedValue({
    from,
    offer: Array.from({ length: offer }, (_, i) => ({ key: `m:${i}` }) as Card),
  } as Taste);
};

beforeEach(() => {
  localStorage.clear();
  h.get.mockClear();
});

describe('asking what they like', () => {
  it('asks only with little to go by and something to offer', async () => {
    as('p1');
    to(4);
    expect(await wanted()).toBe(true);
    to(5);
    expect(await wanted()).toBe(false);
    to(0, 0);
    expect(await wanted()).toBe(false);
  });
  it('never asks a child, and does not even look', async () => {
    as('p3', 'kid');
    to(0);
    expect(await wanted()).toBe(false);
    expect(h.get).not.toHaveBeenCalled();
  });
  it('stays quiet for the person who said not now, and for them alone', async () => {
    as('p1');
    to(0);
    notNow();
    expect(await wanted()).toBe(false);
    as('p2');
    expect(await wanted()).toBe(true);
  });
});
