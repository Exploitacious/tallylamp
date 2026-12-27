import { house, marks, notices, onAction, type Action, type Card, type Target } from './api';
import { clock } from './clock.svelte';
import { router } from '../router';
import type { MenuItems } from './ui/menu.svelte';
import { menu } from './ui/menu.svelte';
import type { EventView } from './ui/EventTile.svelte';

/**
 * What pressing things does, in one place, so a poster behaves the same on every screen. What the menus offer is in menus.ts.
 */
export const showOf = (episodeKey: string) => episodeKey.split('/')[0] ?? episodeKey;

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
/** again: nobody pressed anything, so it takes the line from nobody. sent: the house or another screen asked for it here. */
export function play(target: Target, card?: Card, from?: Card[], how: { again?: boolean; sent?: boolean } = {}): void {
  marks.resumed(target.key);
  const since = performance.now();
  const start = ({ player }: NonNullable<typeof loaded>) => {
    starting.key = '';
    if (from) player.lineup = from;
    void player.play(target, { card, since, ...how });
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
  if (c.kind === 'program' && c.ends && c.ends <= now) return !!c.play?.start; // its channel shows something else now
  if (c.kind === 'event' || c.kind === 'program') return !!c.on || (!!c.starts && c.starts <= now);
  return c.kind === 'channel' || !!c.play;
}
export function pressPlay(c: Card, e: MouseEvent): void {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
  e.preventDefault();
  playCard(c);
}

export const startOver = (c: Card): void => play({ ...(c.play ?? { key: c.key }), at: 0 }, c);

// ---- menus ----

/** Comes with the first menu somebody asks for, and on a strong screen in a quiet moment before (Frame.svelte). */
export const menusLater = () => import('./menus');
/**
 * The menus of menus.ts, for what is on the first screen: no menu opens before a press, so what they offer is not in the first
 * script. `menu.open` and `contextMenu` take what is on its way. Pages that load later take menus.ts as it is.
 */
export const laterMenu = {
  card: (c: Card): Promise<MenuItems> => menusLater().then((m) => m.cardMenu(c)),
  program: (c: Card): Promise<MenuItems> => menusLater().then((m) => m.programMenu(c)),
  event: (e: EventLike, live: boolean): Promise<MenuItems> => menusLater().then((m) => m.eventMenu(e, live)),
};

// ---- programs in the guide ----

/** A program is not a thing of its own in the catalog: a reminder for it is named by its channel and its start. */
export const reminderKey = (channel: string, start: number) => `${channel}@${start}`;

/** One that has not started says what can be done with it. */
export function programPress(c: Card, click: MouseEvent): void {
  if (click.metaKey || click.ctrlKey || click.shiftKey || click.button !== 0) return;
  click.preventDefault();
  menu.open(laterMenu.program(c), { at: click.currentTarget as Element, title: c.title });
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
export const recording = () => import('./record');
export const recordProgram = (c: Card): Promise<void> => recording().then((m) => m.recordProgram(c));

// ---- events ----

export type EventLike = Pick<EventView, 'key' | 'title' | 'begins' | 'feeds' | 'team' | 'follow'>;
export const eventOf = (c: Card): EventLike & { ends: number } => ({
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
  else menu.open(laterMenu.event(e, false), { at: click.currentTarget as Element, title: e.title });
}
export function remindEvent(e: Pick<EventLike, 'key' | 'title' | 'begins'>, on: boolean): void {
  marks.setReminder(e.key, on ? { channel: e.key, start: e.begins, title: e.title, before: 5 } : null, e.title);
}
export const recordEvent = (c: Card): void => void recording().then((m) => m.recordEvent(eventOf(c)));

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
