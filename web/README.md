# The web app

> How to run it alone, and what a screen is built from. How it must look and speak: [docs/DESIGN.md](../docs/DESIGN.md).
> Speed: [docs/PERFORMANCE.md](../docs/PERFORMANCE.md). The wire: [docs/API.md](../docs/API.md).

## Run it

```sh
npm ci
npm run mock      # the app against a pretend house, nothing else needed. http://localhost:5173
npm run dev       # against a real server on :9292 (or TALLYLAMP=http://host:port)
npm run check     # the gate: format, lint, contrast, types, unit tests, build, size budgets
npm run smoke     # the built app in Chrome with real playback (npm run build first; CHROME=/path if it is not found)
npm run shots -- --base http://localhost:5173 --pages /,/guide --frames desktop,phone,tv --themes dark,light --out shots
```

`npm run frames -- --base http://localhost:5312` measures the guide while it scrolls; it needs `npm run preview` running.

`/kit` shows every component in every state (development only). `/kit/cards`, `/kit/tuning` and so on show one part.

### The mock

`mock/` answers every route of docs/API.md from memory: about 240 channels with four days of guide, 2,000 movies, 300 shows, games around
now, a household with history, and video that really plays. The names and pictures are generated and belong to nobody.

- `?mock=line:tv,tune:400` on any page sets the house up, and stays set. `line`: `free`, `tv`, `cartoon` (a kids' show on the TV), `kitchen`, `film`, `recording`, `unknown`. `media`: `ok`,
  `slow`, `fail`, `broken` (until the server converts it), `unplayable`, `cut` (nothing arrives anymore), `others` (no copy in their language, only others). `film`: `ok`, or why the rest of a film waits:
  `line`, `provider`. `asked`: what Mila answers, `no` or `yes`. `lead`: `channel`, `film`, `poster`, `plain`, `episode`, `event`, `soon`, `none`.
  `tune` and `lag`: milliseconds. `boot`: `ready`, `pick-profile`, `signed-out`, `setup`. `long:1` makes every name far too long. `moved:1`: places were moved a
  long way and can be gone back to. `gap:1`: the next episode is not in the library. `away:1`, `fresh:1`, `prompt:500`.
  `little:1`: little to go by for picks, so Home asks what they like. `big:1`: 100,000 movies. `details`, `fetch`, `load`, `pair`: milliseconds until a title's details arrive, a movie is in the house, the lists are read after setup, a
  pairing code is let in (0: never). The setup token is `LAMP-LAMP-LAMP`; an address with `nowhere` in it does not answer.
- `busy:1` in `?mock=` is a Saturday with a hundred games; `/guide/group:*` has nine thousand channels.
- `?room=name` gives the browser a house of its own, so tests running side by side do not share favorites.
- Some titles are from elsewhere (subtitled, dubbed or neither), and a few channels speak French or Spanish; `mock/languages.ts` says what a
  person can follow, `mock/taste.ts` what they like.
- Channels can be renamed, grouped, locked and unlocked (`mock/edits.ts`); a grown-up's PIN is 1234 there.
- `/__mock` is the same as buttons, plus every question of docs/LINE.md, a notice, another screen or the TV taking over, a press from another
  screen, and a dropped connection.
- Channels that keep the past have `catchup`; one of the three pictures (Terra, for one) carries real captions (`mock/media/captions.mjs`).
- `MOCK_NOW=2026-12-22T20:10:00` starts the clock there, for pictures that compare. The Guest PIN is 1234; the password `wrong` is wrong.

## Where things are

| Path                                        | What                                                                                           |
| ------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| `src/routes.ts`                             | every page, its path and what it asks for ahead. A page is `routes/Name.svelte`, its own chunk |
| `src/frame/`                                | bars, house sheet, person sheet, questions, the video element, the mini player                 |
| `src/lib/ui/`                               | the kit; import from `lib/ui`                                                                  |
| `src/lib/api/`                              | `api` (routes), `data` (cached answers), `session`, `house`, `notices`, `marks`, `events`      |
| `src/lib/api/later.ts`                      | the routes nothing on the first screen asks (settings, setup, one title), loaded with those    |
| `src/lib/api/acts.ts`                       | what a page, sheet or menu does to marks, lists, preferences, who is here: loaded with those   |
| `src/lib/player/`                           | `player`, the one controller, its engines, and the arithmetic of bars, subtitles and timers    |
| `src/watch/`                                | what lies over the picture, or under it on an upright phone; `stage` says what is shown        |
| `src/lib/focus/`                            | arrows, the key map, remotes and gamepads                                                      |
| `src/lib/guide/`                            | the guide's data, painter and time math; what can be done with a program or a game             |
| `src/guide/`, `src/channel/`, `src/events/` | the parts of those pages                                                                       |
| `src/lib/actions.ts`                        | what pressing a card does                                                                      |
| `src/lib/menus.ts`                          | what its menu offers, loaded with the first menu (`laterMenu` in actions.ts)                   |
| `src/lib/does.ts`                           | the first and second button of something prominent                                             |
| `src/lib/search/`                           | `finder` (what is looked for), recent searches, commands                                       |
| `src/lib/channels/`                         | what a house changes about its channels: choosing many, the menu of a list, bringing favorites |
| `src/lib/pin/`                              | the pad for a grown-up's PIN; `call` loads it when a route wants one, and asks the route again |
| `src/lib/taste/`                            | "More like this" and "Not for me", their routes, and the sheet of "What do you like?"          |
| `src/routes/*/`                             | the parts of a page, and its logic with tests beside it                                        |
| `src/lib/house/`                            | the household's settings (`houseSettings`), how the lists are doing, the city picker           |
| `src/lib/format/`                           | times and numbers in words                                                                     |
| `src/styles/tokens.css`                     | every color, size and duration                                                                 |

## Writing a page

```svelte
<script lang="ts">
  import { data } from '../lib/api';
  import { CardShelf } from '../lib/ui';
  const home = data.home();
</script>

{#each home.data?.rows ?? [] as row, i (row.id)}<CardShelf {row} eager={i < 2} />{/each}
```

- `data.x()` shows the last answer at once and refreshes behind. `.data`, `.error`, `.waiting`, `.refresh()`. `invalidate('home')` makes it old.
- Long lists: `new Pages(load)` or `wall('films', query)` from `lib/api/pages.svelte`, with `VirtualGrid` or `VirtualRows`.
- Marks (`marks.fav(card)`, `marks.setFavorite(...)`, `setListed`, `setSeen`, `setHidden`, `setFollow`, `setReminder`, `removeProgress`) change at
  once; what is said about them, and their Undo, comes when the server has taken them, and a refused one goes back with only the
  reason. Read them through `marks`, not from the card. For anything the server cannot
  bring back: `marks.remove({ id, say, send, stale })`, and leave out what `marks.gone(id)` says is gone.
- `finder.show()` opens search. `lists.add(keys, name)` asks which list channels go on.
- `router.go(href, { behind: { href, focus } })` leaves a page behind the new one for Back.
- Links are plain `<a href={router.href('title', { key })}>`. `router.go`, `router.back`, `router.query({ genre })` (no new history entry),
  `router.title = '...'`. `router.remember('name', () => state)` returns what this history entry kept last time; Back also restores the scroll and the focused
  element.
- Type is one of the classes `t-display`, `t-title`, `t-head`, `t-body`, `t-label`, `t-cell`, `t-small`; `num` for figures that line up; `cut`, `cut-2`, `cut-3`
  to shorten; `ink-2`, `ink-3` for quieter text. Sizes in rem from the tokens: TV mode scales the root. `data-hue="news"` sets `--mark`, `--wash` and `--lit`.
- `npm run lint` refuses raw colors and font sizes. A drawing that must scale itself says `tokens-ok` and why.

### Arrows

TV mode is two attributes on `<html>`: `data-tv` draws for across the room (`look.tv`, from 960 px of width), `data-remote` says it is moved around
with a remote (`look.remote`, at any width). Sizes and layouts ask the first, what is about the buttons asks the second.

With a remote arrows reach everything by geometry. Elsewhere they work inside `data-nav="row|list|grid"`, or `column` for one of several side by side. Other marks: `data-enter="last|first|current"` (where focus
lands coming in), `data-item` (reachable by arrows with tabindex -1), `data-fk="stable name"` (Back finds it again), `data-autofocus` (first on a page or sheet),
`data-reveal` (scroll the whole block into view), `data-offer` (a button that is soon gone: on a TV the next Down goes to it).
When the focused thing is taken away, `recover()` moves to the nearest one; menus do that by themselves. A component that draws a part of its items answers for the rest with `navHost({ move, enter })`.

Keys live in `lib/focus/keymap.ts`; the help sheet is drawn from it. Bind with `onMount(() => keys.bind('player', { toggle: () => ... }))`; returning `false`
passes the key on. Binding a scope is what makes it active.

### The player

`play(target, card)` from `lib/actions` starts something and opens the player page. `player` has the state: `status`, `card`, `session`, `position` (seconds, or unix
seconds when `isLive`), `duration`, `live`, `behind`, `buffered`, `audio`, `text`, `failure`, `conflict`, `facts`, `credits`, `zapping`; and the methods: `toggle`,
`seek`, `skip`, `toLive`, `zap`, `last`, `playNext`, `useSource`, `useQuality`, `setAudio`, `setText`, `setVolume`, `setRate`, `togglePip`, `toggleFull`, `stop`.
Pass the channels of the list something was started from as the third argument of `play` or `playCard`; without one, up and down go through the scope of
the channel list (`player.channels`). `{@attach player.asSlot}` on a box puts the picture there while the player page is closed; a page that keeps the picture
beside its content uses `{@attach player.asDock}` instead, and the small player then stays away.
The picture's last frame, its subtitles, the tuning card, trouble and the question about the line are drawn by the frame (`frame/VideoHost.svelte`), so they
go where the picture goes. `routes/Watch.svelte` is everything around it. `npm run smoke -- live` (or `film`, `trouble`, `around`, `touch`, `remote`,
`quiet`) uses it the way people do; `SHOT=file.png` keeps a picture of what failed.

### Programs, games and the guide

- `guideOf(scope, q)` is the guide of one scope in pieces of 30 channels by 4 hours: `look(view)` says what is on screen, `row(i)` and `cells(row)` answer.
  `GET /api/guide` is asked with `limit` 30 and `hours` 4 to 16, `from` on a multiple of 4 hours.
- `lib/guide/programs.svelte`: `actsOf(channel, program, now)` lists what can be done with a program, `programs()` records and reminds, `watch` and `replay` play.
  `guide/ProgramSheet.svelte` shows one program, `guide/Schedule.svelte` the days of one channel.
- `lib/guide/games.svelte` does the same for events.
- A page that keeps something at the lower edge of the window sets `--foot` on the root element to its height; messages stand on it.

## The kit

| Component                                                        | Props                                                                                                                                                                                                                            |
| ---------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Button`                                                         | `kind` primary, plain, quiet, over; `size` s, m, l; `icon`, `note`, `href`, `pressed`, `busy`, `wide`; children                                                                                                                  |
| `IconButton`                                                     | `icon`, `label`, `hint` (key), `kind` quiet, plain, over, bare; `size`, `n`, `pressed`                                                                                                                                           |
| `Icon`                                                           | `name`, `size` (rem), `n` (seconds in the skip icons)                                                                                                                                                                            |
| `Tabs`                                                           | `label`, `tabs` {value, label, count, href}, `value`, `onchange`                                                                                                                                                                 |
| `Chips`                                                          | `label`, `chips` {value, label, count, hue, icon}, `value` (one, or a list for many), `onchange`, `wrap`                                                                                                                         |
| `Field`                                                          | `bind:value`, `label`, `quiet`, `icon`, `hint`, `error`, `clear`, `bind:el`, and any input attribute                                                                                                                             |
| `Select`                                                         | `bind:value`, `label`, `options` {value, label, note}, `inline`, `onchange`, `save` (as of a switch)                                                                                                                             |
| `Switch`                                                         | `bind:checked`, `label`, `note`, `onchange`; `save` for a write that can be refused (false: it goes back)                                                                                                                        |
| `menu.open(items, { at, title, match })`                         | items {label, icon, note, checked, hint, disabled, run} or `null` for a line, or a promise of them                                                                                                                               |
| `{@attach contextMenu(() => items, () => title)}`                | right click, long press, Menu key, held OK                                                                                                                                                                                       |
| `Sheet`                                                          | `bind:open`, `title`, `size` s, m, l; `plain`, `over` (a picture goes on under it), `onclose`, `settle` (false keeps it open: `Pending` waits for the sheet's writes); children, `actions` snippet                               |
| `notices.say(text, { kind, action, stay })`, `notices.fail(err)` | one sentence, with an optional button                                                                                                                                                                                            |
| `{@attach tip(() => text, key)}`                                 | tooltip                                                                                                                                                                                                                          |
| `EmptyState`                                                     | `title`, `say`, `icon`, `small`; children are its buttons                                                                                                                                                                        |
| `Skeleton`                                                       | `kind` text, tube, cell; `w`, `h`, `ratio`                                                                                                                                                                                       |
| `Lamp`                                                           | `state` free, on, asking, unknown; `size`, `label`                                                                                                                                                                               |
| `Wordmark`                                                       | `lamp`, `size`                                                                                                                                                                                                                   |
| `KeyHint`                                                        | `keys` ("Mod+k")                                                                                                                                                                                                                 |
| `Progress`                                                       | `value`, `more` (0 to 1), `over`, `hue`, `label`                                                                                                                                                                                 |
| `TimeText`                                                       | `at`, `to`, `as` clock, range, when, around, ago, left, span                                                                                                                                                                     |
| `Art`                                                            | `id`, `width` (CSS px), `fit`, `tone`, `eager`, `instead` snippet                                                                                                                                                                |
| `Plate`                                                          | `name`, `logo`, `plate`, `hue`, `width` (rem)                                                                                                                                                                                    |
| `Poster`, `Wide`                                                 | `card`, `width` (CSS px), `eager`; a `Sleeve` is drawn when there is no picture                                                                                                                                                  |
| `PosterCard`, `WideCard`                                         | `card`, `width`, `eager`, `href`, `menu`, `tabindex`; `sub` on `WideCard`                                                                                                                                                        |
| `ChannelTile`                                                    | `card`, `href`, `menu`, `tabindex`, `on`                                                                                                                                                                                         |
| `EventTile`                                                      | `event` (EventCard or Card), `menu`, `onpress`, `onfeed`, `tabindex`                                                                                                                                                             |
| `RowCard`                                                        | `card`, `sub`, `href`, `menu`, `active`, `shape` plate, wide, poster; `star`, `tabindex`, `trailing` snippet: any card as a line                                                                                                 |
| `CardView`                                                       | `card`, `shape`, `width`, `eager`, `menu`, `tabindex`: picks one of the above by kind                                                                                                                                            |
| `CardShelf`                                                      | `row`, `eager`, `menu(card)`, `note`                                                                                                                                                                                             |
| `Shelf`                                                          | `title`, `href`, `items`, `width`, `gap` (rem), `key(item)`, `item` snippet, `note`, `name`, `height`, `eager`                                                                                                                   |
| `VirtualGrid`                                                    | `total`, `get(i)`, `item` snippet (item, {tabindex, width, index}), `onrange(first, last)`, `label`, `min`, `gap`, `rowGap`, `foot`, `ratio`, `name`, `under` (rem that sticks above it), `beside`, `bind:top`; method `jump(i)` |
| `VirtualRows`                                                    | `total`, `get(i)`, `row` snippet, `height` (rem), `onrange`, `bind:at`, `label`, `name`, `over`; methods `show(i, 'center')`, `go(i)`                                                                                            |
| `TuningCard`                                                     | `name`, `sub`, `number`, `tune` {since, stage, say}, `failure` {say}, `actions` snippet                                                                                                                                          |
| `JumpRail`                                                       | `label`, `jumps` {name, at}, `at` (first item in sight), `onjump(index)`: letters or years beside a long sorted wall                                                                                                             |
| `Picks`                                                          | `label`, `options` {id, name, count}, `value` list, `few`, `least`, `onchange`: some out of many, the common ones first                                                                                                          |
| `PinPad`                                                         | `label`, `onpin(pin)` returns what was wrong, `ok`                                                                                                                                                                               |
| `Qr`                                                             | `text`, `size` (rem), `label`                                                                                                                                                                                                    |
| `Stepper`                                                        | `value`, `label`, `note`, `min`, `max`, `step`, `words(v)`, `onchange`                                                                                                                                                           |
