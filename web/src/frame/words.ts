import { session, type Line, type Prompt } from '../lib/api';
import { clockTime, span } from '../lib/format/time';
import type { LampState } from '../lib/ui/Lamp.svelte';

/** The lamp: hollow when nothing is streaming, lit when something is, half when somebody is asked for the connection, here or at a TV that waits. */
export function lampOf(line: Line, prompts: Prompt[]): LampState {
  if (prompts.length || line.taken?.waiting) return 'asking';
  return line.state === 'free' ? 'free' : line.state === 'busy' ? 'on' : 'unknown';
}

/** What the line is doing in about five words; nothing when it is free. */
export function lineWords(line: Line, now: number): string {
  if (line.state === 'unknown') return line.say ? 'Status unavailable' : '';
  if (line.state !== 'busy') return '';
  if (line.taken?.waiting) return line.taken.say;
  const title = line.card?.title ?? '';
  const channel = line.card?.kind === 'channel' || line.card?.kind === 'event';
  // Not everything can be named here, and a piece of a recording is not its channel: the server has the words then.
  if (!title || (channel && line.use === 'fetch')) return line.say || 'Streaming';
  // The server names it by its booking, never by what is on; when it ends goes on this device's clock. Without a booking
  // this person is not to hear of it.
  if (line.use === 'recording')
    return line.recording ? `${line.say} until ${clockTime(line.until!, session.prefs.clock24)}` : line.say;
  if (line.use === 'film' || line.use === 'fetch') {
    const eta = line.fetch?.eta ?? line.until;
    return `Saving ${title} to server${eta && eta > now ? `, ${span(eta - now)}` : ''}`;
  }
  if (line.mine && channel) return `You: ${title}`;
  return line.where ? `${line.where}: ${title}` : title;
}
