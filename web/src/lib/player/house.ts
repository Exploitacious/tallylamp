/** The subtitles the house keeps, when one is added, moved or removed while its film plays: read anew and drawn like the others. */
import { BASE } from '../api';
import { get } from '../api/client';
import type { Subtitles } from '../api/types';
import { trackName } from './engine';
import type { player as thePlayer } from './player.svelte';
import { parse } from './subfile';

/** Where the house's subtitle tracks are numbered from (internal/play, HouseIDs). */
export const HOUSE = 1_000_000;

/** `pick` is one somebody here just added: it is switched on. */
export async function readHouse(player: typeof thePlayer, pick?: number): Promise<void> {
  const session = player.session;
  if (!session || (session.kind !== 'film' && session.kind !== 'episode')) return;
  // Asked here and not through `later`, which the player would then name in the first script.
  const { items } = await get<Subtitles>(`titles/${encodeURIComponent(session.key)}/subtitles`);
  const list = await Promise.all(
    items.map(async (s, i) => {
      const res = await fetch(`${BASE}api/subtitles/${s.id}/text`);
      if (!res.ok) throw new Error(`subtitles ${s.id}: ${res.status}`);
      return {
        id: HOUSE + s.id,
        label: trackName({ name: s.name, lang: s.lang }, i),
        lang: s.lang ?? '',
        cues: parse(await res.text()).map((c) => new VTTCue(c.from, c.to, c.text)),
      };
    }),
  );
  if (player.session?.key === session.key) player.setHouse(list, pick === undefined ? undefined : HOUSE + pick);
}
