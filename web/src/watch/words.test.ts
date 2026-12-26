import { describe, expect, it } from 'vitest';
import type { model } from '../lib/api';
import { oneSound } from './words';

const track = (id: number, lang: string, main = false): model.Track => ({
  id,
  kind: 'audio',
  codec: 'aac',
  lang,
  default: main,
});
const three = [track(257, 'en', true), track(258, 'es'), track(259, 'fr'), track(260, 'es')];

describe('what is said where there is no sound to choose', () => {
  it('names the other languages of a channel, and of a recording of one', () => {
    for (const kind of ['channel', 'event', 'catchup', 'recording'])
      expect(oneSound({ kind, audio: three })).toBe(
        'It also comes with Spanish, French. In a browser you hear the main sound.',
      );
    expect(oneSound({ kind: 'recording', audio: three.slice(0, 1) })).toBe('There is one sound track.');
  });
  it('says of a film that this copy has one', () => {
    expect(oneSound({ kind: 'film', audio: three.slice(0, 1) })).toBe('This copy has one language.');
    expect(oneSound({ kind: 'episode', audio: [] })).toBe('There is one sound track.');
    expect(oneSound(undefined)).toBe('There is one sound track.');
  });
});
