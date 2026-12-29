import { describe, expect, it } from 'vitest';
import { isOn } from './actions';
import type { Card } from './api';
import { programMenu } from './menus';

/** A program as a card has it before its hour: nothing to play, until the server has said so. */
const program = (starts: number): Card => ({ key: 'c:us:beacon', kind: 'program', title: 'Quiz Night', starts });
const offers = (c: Card) => programMenu(c).flatMap((i) => (i ? [i.label] : []));

describe('a program whose hour has come', () => {
  const now = Math.floor(Date.now() / 1000);
  it('can be watched, although the new answer is not here yet', () => {
    expect(isOn(program(now - 60))).toBe(true);
    expect(offers(program(now - 60))).toContain('Watch');
  });
  it('and one still to come cannot', () => {
    expect(isOn(program(now + 600))).toBe(false);
    expect(offers(program(now + 600))).not.toContain('Watch');
  });
  it('nor one that is over', () => {
    expect(isOn({ ...program(now - 600), ends: now - 60 })).toBe(false);
    // Unless its channel still has it: a search offers that with the moment it began.
    expect(isOn({ ...program(now - 600), ends: now - 60, play: { key: 'c:x', start: now - 600 } })).toBe(true);
  });
});
