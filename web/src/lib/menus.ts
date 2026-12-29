import {
  eventOf,
  isOn,
  openCard,
  play,
  playCard,
  recording,
  recordProgram,
  remindEvent,
  remindProgram,
  reminderKey,
  showOf,
  startOver,
  titleHref,
  type EventLike,
} from './actions';
import { marks, notices, session, type Card } from './api';
import { removeProgress, setFollow, setHidden, setSeen } from './api/acts';
import { clock } from './clock.svelte';
import { calledOf } from './format/words';
import { lists } from './lists.svelte';
import { router } from '../router';
import type { MenuItems } from './ui/menu.svelte';

/**
 * What the menu of a card, a program and a game offers, the same on every screen. Screens add to one by passing their own; they do
 * not repeat these.
 *
 * Apart from actions.ts because a menu opens only when somebody asks for one: the first screen reaches these through `laterMenu`
 * there, and nothing of them is in the first script.
 */
/** `watch`: what its first line is called where something else in the menu is watched too. */
export function cardMenu(c: Card, watch = 'Watch'): MenuItems {
  const fav = marks.fav(c);
  const listed = marks.listed(c);
  const seen = marks.seen(c);
  if (c.kind === 'channel') {
    return [
      { label: watch, icon: 'play', run: () => playCard(c) },
      { label: 'Channel schedule', icon: 'calendar', run: () => router.go(router.href('channel', { key: c.key })) },
      null,
      {
        label: fav ? 'Remove from favorites' : 'Add to favorites',
        icon: fav ? 'starOn' : 'star',
        run: () => marks.setFavorite(c.key, !fav, c.title),
      },
      { label: 'Add to list', icon: 'channels', run: () => lists.add([c.key], c.title) },
      c.on &&
        c.on.stop > clock.now() && {
          label: `Record ${c.on.title}`,
          icon: 'record',
          run: () => recordProgram({ ...c, title: c.on!.title, starts: c.on!.start }),
        },
      { label: 'Hide this channel', icon: 'close', run: () => setHidden(c.key, c.title) },
    ];
  }
  if (c.kind === 'event') return eventMenu(eventOf(c), isOn(c));
  if (c.kind === 'program') return programMenu(c);
  if (c.kind === 'person') return [{ label: 'Movies and shows with them', icon: 'search', run: () => openCard(c) }];
  const page = c.kind === 'episode' ? showOf(c.key) : c.key;
  const resuming = c.progress;
  const next = c.kind === 'show' ? 'Play the next episode' : 'Play';
  return [
    { label: resuming ? 'Resume' : next, icon: 'play', run: () => playCard(c) },
    resuming && { label: 'Start over', icon: 'restart', run: () => startOver(c) },
    c.kind !== 'recording' && {
      label: c.kind === 'episode' ? 'All episodes' : 'View details',
      icon: 'info',
      run: () => router.go(titleHref(page)),
    },
    null,
    c.kind !== 'recording' &&
      c.kind !== 'episode' && {
        label: listed ? 'Remove from watchlist' : 'Add to watchlist',
        icon: listed ? 'check' : 'plus',
        run: () => marks.setListed(c.key, !listed, c.title),
      },
    {
      label: seen ? 'Mark as unwatched' : 'Mark as watched',
      icon: 'check',
      run: () => setSeen(c.key, !seen, calledOf(c, session.prefs.clock24)),
    },
    c.progress && {
      label: 'Remove from Continue watching',
      icon: 'close',
      // A show in progress stands for the episode it would play.
      run: () => removeProgress(c.kind === 'show' ? (c.play?.key ?? c.key) : c.key, calledOf(c, session.prefs.clock24)),
    },
    ...(c.kind === 'recording' ? [] : tasteItems(c)),
  ];
}
const saying = () => import('./taste/say');
/** What is said about a film, or about the show of an episode. Choosing what was said already takes it back. */
function tasteItems(c: Card): MenuItems {
  const is = marks.taste(c);
  void saying().catch(() => undefined); // here by the time something is chosen
  const item = (verdict: string, label: string, icon: 'thumb' | 'thumbDown') => ({
    label: is === verdict ? `Undo “${label}”` : label,
    icon: is === verdict ? ('check' as const) : icon,
    run: () => void saying().then((m) => m.setTaste(c, is === verdict ? '' : verdict), notices.fail.bind(notices)),
  });
  return [null, item('more', 'More like this', 'thumb'), item('less', 'Not for me', 'thumbDown')];
}
export function programMenu(c: Card): MenuItems {
  const begins = c.starts ?? 0;
  const coming = begins > clock.now();
  const id = reminderKey(c.key, begins);
  const reminded = marks.reminded(id);
  return [
    isOn(c) && { label: 'Watch', icon: 'play', run: () => playCard(c) },
    coming && {
      label: reminded ? 'Cancel reminder' : 'Remind me',
      icon: reminded ? 'bellOn' : 'bell',
      run: () => remindProgram(c, !reminded),
    },
    { label: 'Record', icon: 'record', run: () => recordProgram(c) },
    { label: 'Record series', icon: 'loop', run: () => void recording().then((m) => m.recordShow(c)) },
    null,
    {
      label: c.sub ? `Schedule for ${c.sub}` : 'Channel schedule',
      icon: 'calendar',
      run: () => openCard(c),
    },
  ];
}
export function eventMenu(e: EventLike, live: boolean): MenuItems {
  const reminded = marks.reminded(e.key);
  const follow = e.team ? marks.followed(e.team, e.follow) : false;
  return [
    live && { label: 'Watch', icon: 'play', run: () => play({ key: e.key }) },
    !live &&
      e.begins > 0 && {
        label: reminded ? 'Cancel reminder' : 'Remind me',
        icon: reminded ? 'bellOn' : 'bell',
        run: () => remindEvent(e, !reminded),
      },
    { label: 'Record', icon: 'record', run: () => void recording().then((m) => m.recordEvent(e)) },
    !live && {
      label: 'Try channel',
      icon: 'tv',
      note: 'The channel may show nothing until it starts',
      run: () => play({ key: e.key }),
    },
    ...e.feeds.map((f) => ({
      label: `Watch ${f.label}`,
      icon: 'channels' as const,
      run: () => play({ key: e.key, ...(f.source ? { source: f.source } : {}) }),
    })),
    e.team ? null : undefined,
    e.team
      ? {
          label: follow ? 'Stop following' : 'Follow this team',
          icon: follow ? 'starOn' : 'star',
          run: () => setFollow(e.team!, !follow, e.title),
        }
      : undefined,
  ];
}
