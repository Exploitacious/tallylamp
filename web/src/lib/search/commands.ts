import { house, notices, session } from '../api';
import { clock } from '../clock.svelte';
import { keys } from '../focus';
import { clockTime, duration, midway, span, when } from '../format/time';
import { look } from '../look.svelte';
import { player } from '../player';
import type { IconName } from '../ui';
import { router } from '../../router';
import { chooseProfile, setPrefs } from '../api/acts';
import { later } from '../api/later';

/** What can be typed after `>`. Everything here can also be reached with a pointer somewhere; this is the short way. */
export interface Command {
  id: string;
  label: string;
  note?: string | undefined;
  icon: IconName;
  /** Other words people try. */
  words?: string;
  run: () => void;
}

/** "8", "8pm", "20:30", "8:30 pm", "tomorrow 8pm", "tonight": the next moment it is that time. Undefined when it is no time. */
export function momentOf(text: string, now: number): number | undefined {
  const t = text.trim().toLowerCase();
  if (t === 'now') return now;
  if (t === 'tonight') return at(now, 0, 20, 0);
  const m = /^(?:(tomorrow|tonight|today)\s+)?(?:at\s+)?(\d{1,2})(?::?([0-5]\d))?\s*(am|pm|a|p)?$/.exec(t);
  if (!m) return t === 'tomorrow' ? at(now, 1, 20, 0) : undefined;
  const [, day, hh, mm, half] = m;
  let h = Number(hh);
  const min = Number(mm ?? 0);
  if (h > 23 || (half && (h > 12 || h === 0))) return undefined;
  if (half) h = (h % 12) + (half.startsWith('p') ? 12 : 0);
  const days = day === 'tomorrow' ? 1 : 0;
  // "8" in the afternoon means this evening; "tonight 8" and "tomorrow 8" mean the evening too.
  const guess = !half && h >= 1 && h <= 11 && (hh!.length === 1 || !mm);
  if (guess && (day === 'tonight' || day === 'tomorrow')) h += 12;
  let found = at(now, days, h, min);
  if (guess && !day && found <= now) found = at(now, 0, h + 12, min);
  return found <= now && !day ? at(now, days + 1, h, min) : found;
}
function at(now: number, days: number, h: number, min: number): number {
  const d = new Date(now * 1000);
  d.setDate(d.getDate() + days);
  d.setHours(h, min, 0, 0);
  return Math.floor(d.getTime() / 1000);
}

/** "45", "45 min", "1h", "1.5 hours", "90m": minutes, up to twelve hours. */
export function minutesOf(text: string): number | undefined {
  const m = /^(\d{1,3}(?:\.\d)?)\s*(m|min|mins|minutes?|h|hr|hrs|hours?)?$/.exec(text.trim().toLowerCase());
  if (!m) return undefined;
  const n = Math.round(Number(m[1]) * (m[2]?.startsWith('h') ? 60 : 1));
  return n > 0 && n <= 720 ? n : undefined;
}

const h24 = () => session.prefs.clock24;
const go = (href: string) => router.go(href);

function snooze(minutes: number | 'end', ends = 0): Command {
  const at = clockTime(minutes === 'end' ? ends : clock.now() + minutes * 60, h24());
  return {
    id: `sleep-${minutes}`,
    label: minutes === 'end' ? 'Stop when this ends' : `Stop in ${duration(minutes)}`,
    note: `At ${at}`,
    icon: 'moon',
    words: 'sleep timer good night',
    run: () => {
      const back = player.sleep.keep();
      player.sleep.set(minutes);
      const action = { label: 'Undo', run: back };
      notices.say(`Playback stops at ${at}.`, { kind: 'good', about: ['sleep'], action });
    },
  };
}
const guideWords = (at: string) => (/^\d/.test(at) ? `Guide at ${at}` : `Guide, ${midway(at)}`);
const guideAt = (t: number): Command => ({
  id: 'guide-at',
  label: guideWords(when(t, clock.now(), h24())),
  icon: 'guide',
  words: 'tonight time',
  run: () => go(router.href('guide', {}, { at: t })),
});

function every(): Command[] {
  const now = clock.now();
  const on = player.on;
  const ends = player.program?.e ?? (player.duration ? now + player.duration - player.position : 0);
  const themes = [
    ['dark', 'Dark theme', 'moon', 'dark night'],
    ['light', 'Light theme', 'sun', 'light day bright'],
    ['black', 'Black theme', 'moon', 'oled dark'],
    ['auto', 'Use device theme', 'desktop', 'auto system'],
  ] as const;
  const places = [
    ['Recordings', 'record', router.href('library', { tab: 'recordings' }), 'dvr'],
    ['History', 'clock', router.href('library', { tab: 'history' }), 'watched'],
    ['Favorites', 'star', router.href('library', { tab: 'favorites' }), 'channels lists'],
    ['Settings', 'settings', router.href('settings'), 'preferences'],
  ] as const;
  const list: (Command | false)[] = [
    on && { id: 'stop', label: 'Stop', note: player.card?.title, icon: 'stop', run: () => void player.stop() },
    on && {
      id: 'toggle',
      label: player.status === 'paused' ? 'Play' : 'Pause',
      note: player.card?.title,
      icon: player.status === 'paused' ? 'play' : 'pause',
      run: () => player.toggle(),
    },
    on && {
      id: 'mute',
      label: player.muted ? 'Unmute' : 'Mute',
      icon: player.muted ? 'volume' : 'mute',
      words: 'volume',
      run: () => player.toggleMute(),
    },
    on && {
      id: 'stats',
      label: 'Playback statistics',
      note: 'Resolution, bitrate, buffer',
      icon: 'info',
      words: 'stats nerd debug',
      run: () => {
        if (!player.atPlayer && player.target) go(router.href('watch', { key: player.target.key }));
        setTimeout(() => keys.run('info'), 300);
      },
    },
    player.sleep.choice !== 'off' && {
      id: 'sleep-off',
      label: 'Turn off sleep timer',
      note: player.sleep.left ? `${span(player.sleep.left)} left` : undefined,
      icon: 'moon',
      words: 'cancel good night',
      run: () => player.sleep.set('off'),
    },
    on && snooze(30),
    on && snooze(60),
    on && ends > now + 60 && snooze('end', ends),
    guideAt(at(now, new Date(now * 1000).getHours() >= 20 ? 1 : 0, 20, 0)),
    ...themes.map(([theme, label, icon, words]): Command => ({
      id: `theme-${theme}`,
      label,
      note: session.prefs.theme === theme ? 'Current' : undefined,
      icon,
      words: `theme look ${words}`,
      run: () => setPrefs({ theme }),
    })),
    {
      id: 'tv',
      label: look.remote ? 'Leave TV mode' : 'TV mode',
      note: 'Larger text and controls for a TV remote',
      icon: 'tv',
      words: 'big screen remote',
      run: () => look.setTv(!look.remote),
    },
    ...places.map(([label, icon, href, words]): Command => ({
      id: `go-${label}`,
      label,
      icon,
      words: `go open ${words}`,
      run: () => go(href),
    })),
    {
      id: 'house',
      label: 'Activity',
      note: house.line.say || undefined,
      icon: 'house',
      words: 'activity streaming devices who',
      run: () => void keys.run('house'),
    },
    !session.kid && {
      id: 'refresh',
      label: 'Refresh channels and movies',
      note: 'Gets the latest channels, guide and movies from your provider',
      icon: 'refresh',
      words: 'reload update catalog',
      run: () =>
        void later.refreshCatalog().then(
          () => notices.say('Refreshing channels and movies. This takes a minute or two.', { kind: 'good' }),
          (err: unknown) => notices.fail(err),
        ),
    },
    ...(session.boot?.profiles ?? [])
      .filter((p) => p.id !== session.profile?.id && !p.hasPin)
      .map((p): Command => ({
        id: `person-${p.id}`,
        label: `Switch to ${p.name}`,
        icon: 'person',
        words: 'profile people change',
        run: () =>
          void chooseProfile(p.id).then(
            () => go(router.href('home')),
            (err: unknown) => notices.fail(err),
          ),
      })),
    // A screen that is only touched has no keys to list, as About and the settings search say too.
    (!look.touch || look.remote) && {
      id: 'keys',
      label: 'Keyboard shortcuts',
      icon: 'keyboard',
      words: 'help shortcuts',
      run: () => void keys.run('help'),
    },
  ];
  return list.filter((c): c is Command => !!c);
}

/** The commands for what was typed after `>`, best first. */
export function commands(typed: string): Command[] {
  const text = typed.replace(/^>\s*/, '').trim().toLowerCase();
  const list = every();
  if (!text) return list;
  const out: Command[] = [];
  const [verb, rest = ''] = text.split(/\s+(.*)/s, 2) as [string, string?];
  if (player.on && 'sleep'.startsWith(verb) && verb.length > 1) {
    const n = minutesOf(rest);
    if (n) out.push(snooze(n));
  }
  const time = momentOf('guide'.startsWith(verb) && rest ? rest : text, clock.now());
  if (time !== undefined) out.push(guideAt(time));
  const wanted = text.split(/\s+/);
  const hits = list.filter((c) => {
    const have = `${c.label} ${c.words ?? ''}`.toLowerCase().split(/\s+/);
    return wanted.every((w) => have.some((h) => h.startsWith(w)));
  });
  for (const c of hits) if (!out.some((o) => o.id === c.id)) out.push(c);
  return out;
}
