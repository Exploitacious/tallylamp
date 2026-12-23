import {
  isOn,
  openCard,
  play,
  playCard,
  recordEvent,
  recordProgram,
  remindEvent,
  remindProgram,
  reminderKey,
  startOver,
} from './actions';
import { marks, type Card } from './api';
import { left } from './format/time';
import { episodeCode } from './format/words';
import type { IconName } from './ui/icons';

/** The one or two buttons beside something prominent: the lead of Home, the best answer of a search. */
export interface Do {
  label: string;
  icon: IconName;
  run: () => void;
  /** It starts a picture. */
  plays?: boolean;
  /** It goes to the page about the card, and `run` is `openCard`. */
  opens?: boolean;
}

/** What Enter does with a card: plays it when there is a picture to be had, else the most useful thing. */
export function firstDo(c: Card, now: number): Do {
  if (c.kind === 'person')
    return { label: 'See what they are in', icon: 'search', opens: true, run: () => openCard(c) };
  if (!isOn(c, now) && (c.kind === 'event' || c.kind === 'program')) {
    const key = c.kind === 'event' ? c.key : reminderKey(c.key, c.starts ?? 0);
    const reminded = marks.reminded(key);
    return {
      label: reminded ? "You'll get a reminder" : 'Remind me',
      icon: reminded ? 'bellOn' : 'bell',
      run: () =>
        c.kind === 'event'
          ? remindEvent({ key: c.key, title: c.title, begins: c.starts ?? 0 }, !reminded)
          : remindProgram(c, !reminded),
    };
  }
  if (c.kind === 'show' && !c.play) return { label: 'Open', icon: 'shows', opens: true, run: () => openCard(c) };
  const p = c.progress;
  const rest = p && p.dur > p.pos ? left(p.dur - p.pos) : '';
  const episode = c.kind === 'show' || c.kind === 'episode' ? episodeCode(c.play?.key ?? c.key) : '';
  const verb = c.kind === 'channel' || c.kind === 'event' || c.kind === 'program' ? 'Watch' : rest ? 'Resume' : 'Play';
  const label = [`${verb}${episode && ` ${episode}`}`, rest].filter(Boolean).join(', ');
  return { label, icon: 'play', plays: true, run: () => playCard(c) };
}

export function secondDo(c: Card, now: number): Do | undefined {
  switch (c.kind) {
    case 'event':
      return { label: 'Record', icon: 'record', run: () => recordEvent(c) };
    case 'program':
      return isOn(c, now)
        ? { label: "What's on later", icon: 'calendar', opens: true, run: () => openCard(c) }
        : { label: 'Record', icon: 'record', run: () => void recordProgram(c) };
    case 'channel':
      return { label: "What's on later", icon: 'calendar', opens: true, run: () => openCard(c) };
    case 'episode':
      return { label: 'All episodes', icon: 'shows', opens: true, run: () => openCard(c) };
    case 'show':
      return c.play ? { label: 'All episodes', icon: 'shows', opens: true, run: () => openCard(c) } : undefined;
    case 'recording':
      return c.progress?.pos
        ? { label: 'Start over', icon: 'restart', plays: true, run: () => startOver(c) }
        : { label: 'All recordings', icon: 'record', opens: true, run: () => openCard(c) };
    case 'person':
      return undefined;
    default:
      return c.progress?.pos && c.kind === 'film'
        ? {
            label: 'Start over',
            icon: 'restart',
            plays: true,
            run: () => play({ ...(c.play ?? { key: c.key }), at: 0 }, c),
          }
        : { label: 'More about it', icon: 'info', opens: true, run: () => openCard(c) };
  }
}
