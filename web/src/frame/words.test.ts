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
    // A booking goes by its own name, not by what the channel has on.
    const on = { title: 'Harbor News', start: NOW - 60, stop: NOW + 60 };
    const until = new Date(2027, 0, 1, 21, 5).getTime() / 1000;
    const recording = { card: card('Marigold', 'recording'), until };
    const said = lineWords(
      line({
        use: 'recording',
        say: 'Recording Marigold',
        card: { ...card('Marigold', 'channel'), on },
        recording,
        until,
      } as never),
      NOW,
    );
    expect(said).toBe('Recording Marigold until 9:05 PM');
    expect(lineWords(line({ use: 'external', where: 'Living room TV', say: 'Living room TV: something' }), NOW)).toBe(
      'Living room TV: something',
    );
  });
});
