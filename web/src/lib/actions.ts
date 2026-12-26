import { house, marks, notices, onAction, type Action, type Card, type EventCard, type Target } from './api';
import { clock } from './clock.svelte';
import { lists } from './lists.svelte';
import { router } from '../router';
import type { MenuItems } from './ui/menu.svelte';
import { menu } from './ui/menu.svelte';
import type { EventView } from './ui/EventTile.svelte';

/**
 * What pressing things does, in one place, so a poster behaves the same on every screen. Screens add to a menu by passing
 * their own; they do not repeat these.
 */
const showOf = (episodeKey: string) => episodeKey.split('/')[0] ?? episodeKey;

export const watchHref = (key: string) => router.href('watch', { key });
export const titleHref = (key: string) => router.href('title', { key });

/** Where a card leads: things that play lead to the player, everything else to its page. */
export function cardHref(c: Card): string {
  switch (c.kind) {
    case 'film':
    case 'show':
      return titleHref(c.key);
    case 'event':
      return eventHref({ key: c.key });
    case 'program':
      return c.play ? watchHref(c.play.key) : router.href('channel', { key: c.key }, { at: c.starts });
    case 'person':
      return router.href('search', {}, { q: c.title });
    default:
      return watchHref(c.play?.key ?? c.key);
  }
}

/** What was pressed and is not with the player yet, so the page it opens does not start it a second time. */
export const starting = { key: '' };
let loaded: typeof import('./player') | undefined;
/** The player is here already: from now on a press reaches it in the same moment. */
export const playerLoaded = (m: typeof import('./player')): void => void (loaded = m);

/**
 * Starts playing. The player page opens over it. The player loads soon after the first screen; until then this waits for it.
 * `from` is the list it was pressed in, when up and down should go through that one.
 */
/** again: nobody pressed anything, so it takes the line from nobody. */
export function play(target: Target, card?: Card, from?: Card[], again = false): void {
  marks.resumed(target.key);
  const since = performance.now();
  const start = ({ player }: NonNullable<typeof loaded>) => {
    starting.key = '';
    if (from) player.lineup = from;
    void player.play(target, { card, since, again });
  };
  const here = router.match?.name === 'watch';
  if (loaded) {
    start(loaded);
    if (!here) {
      // The picture's box takes the window in the next frame, with the name in it. Swapping the page under it can wait for that.
      const { player } = loaded;
      player.entering = true;
      requestAnimationFrame(() =>
        setTimeout(() => {
          player.entering = false;
          if (player.target) router.go(watchHref(target.key));
        }),
      );
      return;
    }
  } else {
    starting.key = target.key;
    import('./player').then(
      (m) => start((loaded = m)),
      (err: unknown) => {
        starting.key = '';
        notices.fail(err);
      },
    );
  }
  if (!here) router.go(watchHref(target.key));
}
export function playCard(c: Card, from?: Card[]): void {
  play(c.play ?? { key: c.key }, c, from);
}

/** On a press: opens the line in the same moment as the page, not after it. Leaves other kinds of clicks to the browser. */
export function cardPress(c: Card, e: MouseEvent): void {
  if (c.kind === 'program' && !isOn(c)) return programPress(c, e);
  if (c.kind === 'event') return eventPress(eventOf(c), isOn(c), e, c);
  if (c.kind === 'film' || c.kind === 'show' || c.kind === 'person') return;
  pressPlay(c, e);
}
/** The page about a card, for when playing it is not what is wanted. */
export function openCard(c: Card): void {
  router.go(pageHref(c));
}
export function pageHref(c: Card): string {
  if (c.kind === 'episode') return titleHref(showOf(c.key));
  if (c.kind === 'channel' || c.kind === 'program')
    return router.href('channel', { key: c.key }, c.kind === 'program' ? { at: c.starts } : {});
  if (c.kind === 'event') return router.href('events', {}, { q: c.title });
  if (c.kind === 'recording') return router.href('library', { tab: 'recordings' });
  return cardHref(c);
}
/** Whether pressing play on it shows a picture now. A game and a program go by the hour: the answer that says so may be late. */
export function isOn(c: Card, now = clock.now()): boolean {
  if (c.kind === 'program' && c.play?.start) return true; // offered from its start, out of what its channel keeps
  if (c.kind === 'program' && c.ends && c.ends <= now) return false; // its channel shows something else now
  if (c.kind === 'event' || c.kind === 'program') return !!c.on || (!!c.starts && c.starts <= now);
  return c.kind === 'channel' || !!c.play;
}
export function pressPlay(c: Card, e: MouseEvent): void {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
  e.preventDefault();
  playCard(c);
}

export function cardMenu(c: Card): MenuItems {
  const fav = marks.fav(c);
  const listed = marks.listed(c);
  const seen = marks.seen(c);
  if (c.kind === 'channel') {
    return [
      { label: 'Watch', icon: 'play', run: () => playCard(c) },
      { label: "What's on later", icon: 'calendar', run: () => router.go(router.href('channel', { key: c.key })) },
      null,
      {
        label: fav ? 'Remove from favorites' : 'Add to favorites',
        icon: fav ? 'starOn' : 'star',
        run: () => marks.setFavorite(c.key, !fav, c.title),
      },
      { label: 'Put on a list', icon: 'channels', run: () => lists.add([c.key], c.title) },
      c.on &&
        c.on.stop > clock.now() && {
          label: `Record ${c.on.title}`,
          icon: 'record',
          run: () => recordProgram({ ...c, title: c.on!.title, starts: c.on!.start }),
        },
      { label: 'Hide this channel', icon: 'close', run: () => marks.setHidden(c.key, true, c.title) },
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
      label: c.kind === 'episode' ? 'All episodes' : 'Open',
      icon: 'info',
      run: () => router.go(titleHref(page)),
    },
    null,
    c.kind !== 'recording' &&
      c.kind !== 'episode' && {
        label: listed ? 'Take off the watchlist' : 'Add to watchlist',
        icon: listed ? 'check' : 'plus',
        run: () => marks.setListed(c.key, !listed, c.title),
      },
    {
      label: seen ? 'Mark as not watched' : 'Mark as watched',
      icon: 'check',
      run: () => marks.setSeen(c.key, !seen, c.title),
    },
    c.progress && {
      label: 'Remove from Continue watching',
      icon: 'close',
      // A show in progress stands for the episode it would play.
      run: () => marks.removeProgress(c.kind === 'show' ? (c.play?.key ?? c.key) : c.key, c.title),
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
    label: is === verdict ? `Take back “${label}”` : label,
    icon: is === verdict ? ('check' as const) : icon,
    run: () => void saying().then((m) => m.setTaste(c, is === verdict ? '' : verdict), notices.fail.bind(notices)),
  });
  return [null, item('more', 'More like this', 'thumb'), item('less', 'Not for me', 'thumbDown')];
}
export const startOver = (c: Card): void => play({ ...(c.play ?? { key: c.key }), at: 0 }, c);

// ---- programs in the guide ----

/** A program is not a thing of its own in the catalog: a reminder for it is named by its channel and its start. */
export const reminderKey = (channel: string, start: number) => `${channel}@${start}`;

export function programMenu(c: Card): MenuItems {
  const begins = c.starts ?? 0;
  const coming = begins > clock.now();
  const id = reminderKey(c.key, begins);
  const reminded = marks.reminded(id);
  return [
    isOn(c) && { label: 'Watch', icon: 'play', run: () => playCard(c) },
    coming && {
      label: reminded ? "Don't remind me" : 'Remind me',
      icon: reminded ? 'bellOn' : 'bell',
      run: () => remindProgram(c, !reminded),
    },
    { label: 'Record', icon: 'record', run: () => recordProgram(c) },
    { label: 'Record every episode', icon: 'loop', run: () => recordShow(c) },
    null,
    {
      label: c.sub ? `What's on ${c.sub}` : 'Open the channel',
      icon: 'calendar',
      run: () => openCard(c),
    },
  ];
}
/** One that has not started says what can be done with it. */
export function programPress(c: Card, click: MouseEvent): void {
  if (click.metaKey || click.ctrlKey || click.shiftKey || click.button !== 0) return;
  click.preventDefault();
  menu.open(programMenu(c), { at: click.currentTarget as Element, title: c.title });
}
export function remindProgram(c: Card, on: boolean): void {
  const start = c.starts ?? 0;
  marks.setReminder(
    reminderKey(c.key, start),
    on ? { channel: c.key, start, title: c.title, before: 5 } : null,
    c.title,
  );
}
/** Recording is asked for now and then, so what it takes loads then. */
const recording = () => import('./record');
export const recordShow = (c: Card): void => void recording().then((m) => m.recordShow(c));
export const recordProgram = (c: Card): Promise<void> => recording().then((m) => m.recordProgram(c));

// ---- events ----

type EventLike = Pick<EventView, 'key' | 'title' | 'begins' | 'feeds' | 'team' | 'follow'>;
const eventOf = (c: Card): EventLike & { ends: number } => ({
  key: c.key,
  title: c.title,
  begins: c.on?.start ?? c.starts ?? 0,
  ends: c.on?.stop ?? 0,
  feeds: [],
  team: undefined,
  follow: false,
});
export const eventHref = (e: { key: string }) => watchHref(e.key);

/** A live one plays. One that has not started says what can be done instead of opening a black channel. */
export function eventPress(e: EventLike, live: boolean, click: MouseEvent, card?: Card): void {
  if (click.metaKey || click.ctrlKey || click.shiftKey || click.button !== 0) return;
  click.preventDefault();
  if (live) play(card?.play ?? { key: e.key }, card);
  else menu.open(eventMenu(e, false), { at: click.currentTarget as Element, title: e.title });
}
export function eventMenu(e: EventLike, live: boolean): MenuItems {
  const reminded = marks.reminded(e.key);
  const follow = e.team ? marks.followed(e.team, e.follow) : false;
  return [
    live && { label: 'Watch', icon: 'play', run: () => play({ key: e.key }) },
    !live &&
      e.begins > 0 && {
        label: reminded ? "Don't remind me" : 'Remind me',
        icon: reminded ? 'bellOn' : 'bell',
        run: () => remindEvent(e, !reminded),
      },
    { label: 'Record', icon: 'record', run: () => record(e) },
    !live && {
      label: 'Tune anyway',
      icon: 'tv',
      note: 'The channel may be dark until it starts',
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
          run: () => marks.setFollow(e.team!, !follow, e.title),
        }
      : undefined,
  ];
}
export function remindEvent(e: Pick<EventLike, 'key' | 'title' | 'begins'>, on: boolean): void {
  marks.setReminder(e.key, on ? { channel: e.key, start: e.begins, title: e.title, before: 5 } : null, e.title);
}
export const recordEvent = (c: Card): void => record(eventOf(c));
const record = (e: EventLike & Partial<Pick<EventCard, 'ends'>>): void =>
  void recording().then((m) => m.recordEvent(e));

/** Buttons the server wrote: in notices, program sheets and the player. */
export function runAction(a: Action): void {
  if (a.id === 'give-back') void import('./house/taken').then((m) => m.giveBack());
  else if (a.target) play(a.target);
}
onAction(runAction);

/** Joins what the house is watching. */
export function joinLine(): void {
  const l = house.line;
  if (l.join) play(l.join, l.card);
}
