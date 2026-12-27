import { describe, expect, it } from 'vitest';
import type { Line } from '../lib/api';
import { lineWords } from './words';

const NOW = 1_800_000_000;
const line = (l: Partial<Line>): Line => ({ state: 'busy', say: 'Saving an episode to server, 1 minute', ...l });
const card = (title: string, kind = 'film') => ({ key: 'm:x', kind, title });

describe('what the lamp says', () => {
  it('has the time that is left', () => {
    expect(lineWords(line({ use: 'fetch', card: card('Dune'), until: NOW + 240 }), NOW)).toBe(
      'Saving Dune to server, 4 minutes',
    );
  });
  it('never has a hole where a name belongs', () => {
    // Seen as "Bringing in , 1 min": what came in had no card.
    for (const c of [undefined, card(''), card('Beacon', 'channel')])
      expect(lineWords(line({ use: 'fetch', ...(c ? { card: c } : {}), until: NOW + 60 }), NOW)).toBe(
        'Saving an episode to server, 1 minute',
      );
    expect(lineWords(line({ use: 'recording', say: 'Recording something' }), NOW)).toBe('Recording something');
    expect(lineWords(line({ use: 'external', where: 'Living room TV', say: 'Living room TV: something' }), NOW)).toBe(
      'Living room TV: something',
    );
  });
});
