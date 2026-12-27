/**
 * Things the demo catalog holds, found the way a person would name them. The
 * catalog is the same for the same seed (cmd/fakepanel/catalog).
 */
import type { Panel } from './panel.ts';

export const news = { name: 'Meridian News', rows: /^US - MERIDIAN NEWS (UHD\+|UHD|HD)\b/ };
export const other = { name: 'Lumen', rows: /^US - LUMEN (UHD\+|UHD|HD)\b/ };

/** The provider keeps nothing of it: what is missed cannot be fetched afterwards, so a recording there has to ask. */
export const unkept = { name: 'Harbor World News', rows: /^US - HARBOR WORLD NEWS\b/ };

/** Has a nightly talk show and, on one of its rows, an archive. */
export const nightly = { name: 'Marigold', rows: /^US - MARIGOLD (UHD\+|UHD|HD)\b/ };

/** Channels whose sound goes from 5.1 to stereo and back every 12 s, in Dolby and in AAC, one in HDR, one in 1080i with three languages, and one in MPEG-2. */
export const studio = {
  dolby: 'Harvest Stage',
  aac: 'Tidewater Hall',
  hdr: 'Aurora Ultra',
  fields: 'Lantern Square',
  old: 'Copper Gate',
};

/** An English film: in an MP4 file, which plays as it is, or in an MKV, which is cut as it arrives. */
export async function film(panel: Panel, ext: 'mp4' | 'mkv' = 'mp4'): Promise<string> {
  for (const m of await panel.movies()) {
    const title = /^EN - ([^[\]:]+?) - \d{4}$/.exec(m.name)?.[1];
    if (title && m.container_extension === ext) return title;
  }
  throw new Error(`the demo catalog has no plain English ${ext} film`);
}

/** An English show, with the id of its row. */
export async function showRow(panel: Panel): Promise<{ title: string; id: number }> {
  for (const s of await panel.series()) {
    const title = /^EN - ([^[\]:(]+)$/.exec(s.name)?.[1];
    if (title) return { title: title.trim(), id: s.series_id };
  }
  throw new Error('the demo catalog has no plain English show');
}
export const show = async (panel: Panel): Promise<string> => (await showRow(panel)).title;

export function literal(text: string): RegExp {
  return new RegExp(text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'i');
}

/** The key of a channel of the demo catalog by its name, as the app's addresses use it. */
export const channelKey = (name: string) => `c:us:${name.toLowerCase().replaceAll(' ', '-')}`;
