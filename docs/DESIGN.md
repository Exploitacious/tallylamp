# Design

> The look, the screens and the words. A builder should be able to lay out any screen from this page.
> Structure and data: [ARCHITECTURE.md](../ARCHITECTURE.md). Speed budgets: [PERFORMANCE.md](PERFORMANCE.md).

## The idea: a test card, not a poster wall

The subject is a television in a house. Its own visual language is the test card and the lamp above the camera: a grey-green
sheet of glass, seven bars of color that each mean something, one wide family of type, and a red lamp that is lit only when something
is on. We use that language and nothing else.

- **Glass, not black.** The room is the color of a tube that is switched off: a cool grey-green, clearly lighter than black. Black is only ever video. (A true-black theme exists for OLED phones.)
- **Bars carry meaning.** Color says what kind of thing you are looking at (news, sport, film, kids, documentary, music). It never decorates. Artwork brings the rest.
- **Red is the lamp.** Red means on the air or recording, nowhere else. Not errors, not delete buttons, not brand.
- **The primary action is light.** Buttons that matter are the ink color with dark text. Focus is a light ring with a gap. There is no accent hue.
- **One typeface, used wide and narrow.** Archivo's width axis does the work a second family would: wide for titles, normal for everything that is read, narrow only where a grid or a table is tight ([Type](#type)).
- **If it plays, it has tube corners.** Video, posters, stills, channel tiles and the mini player have the soft squared corner of a picture tube. Data (guide cells, tables, menus) has nearly square corners. The shape tells you what you can press play on.
- **One loud moment: the tuning card.** Opening a channel takes two to three seconds. That wait is a proper test card with the channel's name in it, and its parts fill in as real steps finish. Everything else stays quiet.

Avoid: pill-shaped tags on artwork, gradients as filler, glass blur, glow, monospace labels, all-caps labels over headings, trailing arrows, middle-dot chains longer than two items, carousels that move by themselves, autoplaying previews.

## Color

Defined once in `web/src/styles/tokens.css` as OKLCH custom properties. Components use the role names, never values.

| Role        | Dark (default)                | Light                         | For                                   |
| ----------- | ----------------------------- | ----------------------------- | ------------------------------------- |
| `--glass-0` | `oklch(0.225 0.014 195)`      | `oklch(0.955 0.006 195)`      | page                                  |
| `--glass-1` | `oklch(0.262 0.015 195)`      | `oklch(0.985 0.004 195)`      | bars, sheets, menus                   |
| `--glass-2` | `oklch(0.305 0.016 195)`      | `oklch(0.915 0.008 195)`      | inputs, guide cells, resting controls |
| `--glass-3` | `oklch(0.36 0.017 195)`       | `oklch(0.87 0.010 195)`       | hover, selected                       |
| `--line-1`  | `oklch(0.96 0.01 195 / 0.10)` | `oklch(0.25 0.02 195 / 0.12)` | hairlines                             |
| `--ink-1`   | `oklch(0.965 0.008 195)`      | `oklch(0.23 0.02 195)`        | text, primary buttons, focus ring     |
| `--ink-2`   | `oklch(0.80 0.012 195)`       | `oklch(0.43 0.02 195)`        | secondary text (7:1 on glass-0)       |
| `--ink-3`   | `oklch(0.68 0.012 195)`       | `oklch(0.505 0.02 195)`       | tertiary text (4.5:1 minimum)         |
| `--lamp`    | `oklch(0.66 0.21 27)`         | `oklch(0.57 0.21 27)`         | on the air, recording, the now line   |
| `--warn`    | `oklch(0.80 0.13 75)`         | `oklch(0.58 0.12 65)`         | needs a decision                      |

A person chooses the theme by these names: **Dark**, **Light**, **Black** ("For OLED screens": `--glass-0` is black and 1 to 3 are about 0.06 L lower), or the device's own. The TV app also has **Background color**: Slate, Midnight, Plum, Warm wood, Stone.

**Bars.** Seven families: `general` (neutral), `kids` 95°, `docs` 205°, `sport` 150°, `film` 335°, `news` 255°, `music` 295°. Each has a `mark`
(`oklch(0.80 0.12 h)`; light theme `oklch(0.505 0.125 h)`), for icons, small blocks and labels, and a `wash` (`oklch(0.335 0.045 h)`; light `oklch(0.90 0.04 h)`), for guide
cells and tiles without artwork. General's wash is glass-2. Text on a wash is ink-1 and must keep 7:1.

The lamp is never color alone: free is a hollow ring, on is a filled disc, asking is a half disc. The words sit beside it.

## Type

Archivo variable (`wght` 100 to 900, `wdth` 62 to 125), self-hosted, Latin and Latin Extended subset, tabular figures wherever a number can change or align. Text takes one of these roles: no size, width or weight outside them, in either app. No multipliers, no one-off copies of a style.

Size / line height, width, weight. TV app in sp, web in CSS px.

| Role                 | For                                                                   | TV app                       | Web, computer | Web, phone     |
| -------------------- | --------------------------------------------------------------------- | ---------------------------- | ------------- | -------------- |
| display              | the lead title, title pages                                           | 32/37 112 640                | 40/45 112 640 | 30/35 108 640  |
| title                | a page, a full dialog                                                 | 25/30 108 620                | 27/33 108 620 | 23/29 106 620  |
| head                 | a section, a shelf, a sheet                                           | 18/23 103 620                | 19/25 103 610 | 18/24 102 610  |
| label                | a setting's name, menu items, navigation, tiles, buttons (weight 590) | 16/21 100 560                | 15/21 100 550 | 16/22 100 550  |
| value                | the current choice                                                    | 15/20 100 500                | 15/21 100 500 | 16/22 100 500  |
| body                 | descriptions on the TV, prose, errors                                 | 15/21 100 440                | 15/22 100 435 | 16/23 100 435  |
| small                | secondary lines; a setting's description on the web                   | 14/19 100 470                | 14/20 100 445 | 14/20 100 445  |
| cell                 | guide cells, statistics, channel numbers                              | 14.5/18 90 520               | 14/18 92 520  | 13.5/17 92 520 |
| digits, digits small | a channel being typed, a pairing code, a time wheel                   | 42/46 112 640, 32/36 110 620 | as display    | as display     |

Width 100 for everything that is read: names, values, descriptions, buttons, menus. Wide only for display, title and digits, slightly wide for headings, condensed only in the guide's cells, the statistics table and channel numbers. Nothing under 13 px on the web or 13.5 sp on the TV, except letters drawn inside a logo or an avatar. The TV app's "Text size" scales every role (small 0.94, large 1.12), and rows grow with it. Tracking: -0.015em on display and title, 0 elsewhere. Sentence case everywhere.

**Web in TV mode** is read from the same sofa as the TV app, so its text has the TV app's sizes: 2 px for each sp on a screen 1920 wide, scaling with the window. Spacing grows by itself; fewer things fit, and layouts adapt.

On the web a role is a class (`.t-display`, `.t-title`, `.t-head`, `.t-label`, `.t-value`, `.t-body`, `.t-small`, `.t-cell`, `.t-digits`, `.t-digits-s`) made of the tokens of the same name in `web/src/styles/tokens.css`. `web/src/styles/type.test.ts` fails when a component sets a size, width or weight of its own. Text keeps 4.5 to 1 and controls 3 to 1 against what is really behind them, focus colors included.

## Space, shape, motion

- Spacing steps 4, 8, 12, 16, 24, 32, 48, 72. Page gutter 32 desktop, 16 phone, 64 by 44 TV (inside the overscan area).
- `--tube`: `border-radius: 14px` (10 px under 120 px wide, 20 px over 480 px). Where `corner-shape: squircle` is supported the radius is 20, 14 and 30 px, because a squircle hugs its corner and needs more to look as round. `--cell`: 3 px. Controls: 9 px. Sheets: 18 px on the free corners.
- Separation is by glass step or a hairline, not by shadow. Only things that float over video or content (menus, sheets, mini player) cast one soft shadow.
- Only `transform` and `opacity` animate. 120 ms for a press or focus, 200 ms for a sheet or overlay, `cubic-bezier(0.2, 0.8, 0.2, 1)`. Nothing loops except the tuning card's sweep. Reduced motion: opacity only.
- Weak screens (TV browsers, two cores or fewer, or three long frames in a row) get `data-lean`: no shadows, no slides, no image fades.

## Artwork from a messy provider

- **Logos** sit on a plate, `aspect-ratio 16/10`, contained with 12% padding. The server reports each logo's lightness and transparency; the plate is light glass for dark logos and dark glass for light ones, in both themes. A bright logo with its name in black letters counts as dark: the letters are what is read. No logo: the channel's short name set wide on its bar wash.
- **Posters** are 2:3, tube corners, the title's tone color before the image arrives, and a hairline inside the edge. Nothing is stamped on them except a progress line at the bottom and a small "Saved on server" mark. Title, year, rating and what is known to be in the file ("4K HDR", never from a label) are text below. When what is spoken is not one of the person's languages, its name ("Korean") stands after the year, in place of what is in the file. A pick on Home has one line instead: why it is there ("Like Survivor"). The line is one line: what does not fit whole is left out.
- **Missing posters** are drawn: the title set wide on its genre's wash. They should look deliberate, like a paper sleeve.
- **Wide art** (backdrops) sits behind text only with a solid-to-clear shade on the text side.

## The frame

**Desktop** (from 1000 px): one bar, 60 px, glass-0, no border until content scrolls under it. Left: the name _Tallylamp_ set wide, with the lamp in place of a dot. Then Home, Guide, Events, Movies, Shows, Library. Right: a search field that looks like a field ("Search channels, games, movies", `/`), the lamp button, the profile's initial on its color.

**Phone**: top bar 52 px (name, lamp, search, profile), bottom tabs 58 px plus the safe area: Home, Guide, Events, Browse, Library. Browse opens on a Movies or Shows switch at the top. The mini player docks above the tabs.

**TV mode** (TV browsers, or chosen): same places in a top bar with large type. Everything works with arrows, OK and Back. Focus is the ring plus a 1.04 scale on tiles. Moving up from content reaches the bar; coming back restores the last focused item.

**The lamp button** says what the line is doing in five words or fewer: nothing when free ("Nothing is streaming" on hover), "Living room: ESPN", "Saving Dune to server, 4 minutes", "Recording Jeopardy". Pressing it opens the _Activity sheet_: what is on and where, join or stop, what is coming into the house, the next recording, and other screens (with "Play here" and "Control").
A half disc means that somebody is asked for the line, or that a TV waits for one that was taken from it: "Living room TV is waiting", with "Give it back" in the Activity sheet, on Home and among the
controls of the player. A phone's bar has room for the lamp alone; its words stand over Home, unless the lead says the same. A TV app that has no name yet is asked about once, on
Home and in the Activity sheet: "What is this TV?", with three usual answers, one's own, and "Don't ask".

## Home

1. **The lead**, one, never a carousel. Desktop: a 21:9 stage, at most 420 px tall, wide art on the right two thirds, text on glass at the left: reason ("On in the living room"), title in `display`, one line of facts, two lines of plot, a primary button that says what will happen ("Join", "Resume, 41 min left", "Play S2 E5", "Watch KXYZ"), and one secondary. The primary button has focus on open; its ring shows from the first key on (on a TV at once), so a mouse sees none.
2. **Channels you watch**: tiles 236 by 132. Logo plate, what is on, time left as a thin bar in the channel's bar color. A star on each: always there for a finger, under the pointer for a mouse. This row is first when the lead is not a channel.
3. **Continue watching** (movies, episodes, recordings, a game left in the live TV buffer). Wide stills, progress, "S2 E4, 18 minutes left", a menu with Remove and Mark watched.
4. **On for you tonight** (from five in the morning to four in the afternoon "today"): what is on TV for this person now and in the next hours, films, shows and games in one row of event tiles. Top left is the channel or the league, top right the hour, and under the title why it is there ("You watch this", "Like Survivor"). Pressing plays what is on; what is still to come opens its menu.
   **Games tonight**: event tiles for followed teams and big leagues with start times, live ones first. A game is in one of the two rows, never in both.
5. **Saved on server**: everything that plays without the provider connection. Hidden when empty.
6. **New movies**, **New episodes of your shows**, **From your watchlist**, then genre rows in the person's language.

**Picks.** The server adds "Picked for Sam" (films and shows together, each saying why) and rows "because" of something watched. With little to go by, a slim card under Continue watching asks "What do you like?": its sheet has well-known posters to tap, several at once, each kept at once, and a second tap takes it back. It is never shown to a child, never above what they were watching, and "Not now" is remembered for that person on that screen. It does not come into a page somebody is already using.

**More like this, Not for me.** In the menu of every film and show, and of an episode for its show; on a title page two small buttons beside Watchlist, pressed when said. Choosing what was said takes it back. "Not for me" takes the card off its shelf at once, the ring goes to the one that moves up, and Undo waits six seconds before the server is told.

Rows have a title, no "see all" arrow; the title itself is the link. Rows scroll by a page with the mouse, snap on touch, and never rearrange themselves while visible.

**The lead without wide art.** The stage takes the wash of its bar with one large ring in it, and in the ring what the thing has: the
channel's plate, the poster, or the two sides of a game as scoreboard letters. A game that has not started says "Remind me". On a phone
the picture runs from edge to edge under the bar and fades into the glass, the words stand where it has faded, and there is one wide
button; what the second one does is in the menu beside it.

**Opening again.** Home is drawn from what was here last time before anybody has been asked, and refreshed behind that. Who has the line is never shown
from an old answer for longer than a second, and not at all when it is older than a minute. The top of the page is drawn first, on a weak screen the lead alone; the rows below follow in the next frame.

**Keeping still.** The page opens on the last answer. The first new one may change it; from the moment somebody touches the page only words,
progress and removals change, and anything new waits at the end of its row. The lead gives way only when it is no longer true, such as a
channel to join that has stopped. "On for you" is dealt anew by every answer, so a card that a new deal leaves out stays until it is over,
unless it was hidden or refused; one that was offered from the start goes with that offer. When what has the focus goes, the nearest thing
takes it.

**In the TV app** the lead is 300 of 540 high, and gives way to a head of one title, its facts and two lines of plot as soon as focus goes to the rows: the head always tells about what has focus, and has the small picture at its right end.
The row with focus stands at the same height on every page, and a wall moves by one row with every press. The picture that is on takes the place of the lead's art while it plays.

## Search

Over whatever page is open: `/`, Ctrl or Cmd K, the field in the bar, the icon on a phone, the search key of a remote. `/search?q=` is the same
thing as a page; opening a title from a search leaves its answers behind it, so Back returns to them and to the same line.

- **The best answer** has the whole width, its bar's wash and its buttons. Enter does what its first button says: plays, or opens a show
  nobody has started, or reminds of what is still to come. Shift and Enter opens the page. Enter waits for the answer to what was typed.
- **All of a kind.** "All 48 channels" under a shelf of channels, movies or shows lists every one in place, a page at a time.
- **Earlier**: programs that have been on and can still be played, recordings first, beside On now and Coming up.
- **The rest** in columns that keep their kind while a person types: on TV (channels, on now, events, coming up), movies, shows and people.
  One column on a phone, best group first. A row plays or opens; its star, plus, bell and record buttons show under a pointer, and the menu has
  everything.
- **One kind of it**: chips above the answers (channels, movies, shows and whatever else was found, each with its count). The choice stays while a person goes on typing.
- **Still while typing.** One height for the sheet, the last answers until newer ones are here, no spinner under 0.4 s, then "Still looking".
- **Down** leaves the field for the best answer, then the columns; typing from anywhere goes on in the field.
- **Digits** are a channel number: that channel leads. **A wrong letter** is corrected and said ("This is what there is for _severance_").
  **What was held back** (other languages, other countries, empty event channels) is counted at the bottom with "Show everything".
- **Before a word is typed**: channels you watch, what was looked for lately, four things to try taken from this house, and what is half watched.
- **Commands** start with `>`: stop, sleep 45, guide 8pm, black, stats, refresh the lists, another person. Enter runs the first.
- **TV**: letters in alphabetical order on the left, answers on the right. The first letter from a real keyboard puts them away for good. In the TV app the letters stay, a microphone stands before the field where the box can listen, and Right
  from the end of a line or Down from the last one leads to the best answer.
- **What is over** and can still be played is a kind of its own, "From the archive", after what is to come.

## Library

What a person keeps. A rail on a wide screen and on a TV, doors on a phone; every part is one press from Library.

- **Everything**: a shelf of each part.
- **Continue watching**: with where and when it was stopped.
- **Favorites**: channels in the person's order, which is also the order of zapping, and their own lists beside them. Dragged by the
  handle; or Enter on the handle, arrows, Enter; or Alt and an arrow; or "Move to the top" in the menu. "Choose several" puts a bar with what
  can be done in reach of any scroll position. Channels that are hidden or gone for now keep their places.
- **Shows in progress**: the next episode and one button that plays it.
- **Recordings**: space used and free, recording now (watch from the start, watch live, stop and keep), the next recordings with what stands in
  their way, a card for each show, single recordings, and missed ones with the reason. A show has a page: its rule in one sentence, what comes next, what is left out
  and why ("Record it anyway"), and its episodes, the newest unwatched first.
- **Record a series** is a form that needs no guide: the name, the channel (where the guide has it, or searched), nights, about when. It opens from here, from "Record
  series" and from a search that finds nothing on. What the rule would do stands under it in one sentence while somebody is still choosing, with the next dates or why
  there are none. A host, longer endings and the rest are one press further.
- **Teams**: each with its next game. **History**: by day, with the hours of the last seven days, and a switch, "Only what can still be played". A line whose program can still be had offers "Watch it again".
- **Watchlist**: programs saved for later above the movies and shows, each saying "On now", when it comes, "Recorded", "There until Monday", or that it is not to be had and when it goes. **Empty** takes off a kind, or everything, at once and offers Undo.
  "Add to watchlist" is on a program's sheet, in the guide's menus and beside a program in the search.
- **Set a weekly schedule** (beside "Record a series"): the same form "By day and time": name, channel, days, from, for how long. It repeats, and says so before anything is entered; one date and time is "Schedule a recording" under More on a channel's page. A single recording's menu has "Delete by itself"; the house's choice is under Storage and recording.

Nothing is deleted at once: it leaves the screen, says what is about to happen ("Deleting the recording of …") with Undo for six seconds, and only then goes. Clearing the whole history asks first.
A change is shown the moment it is pressed, and said to be done, with its Undo, only when the server has taken it: a refused one goes back and only why is said. Changes to the same thing are sent one after another, so the last press is the one that stays; one that was replaced before it left is not sent. Undo gives back exactly what was there ([API.md](API.md), "Undo").
On a TV the first Down after such a notice goes to Undo.

## Guide

The everyday lineup is a few hundred channels, not nine thousand: events live on Events, loops ("24/7") in their own scope, other cities' affiliates behind Local, dividers nowhere. Everything is one search away.

**Desktop.** A left rail (208 px) of scopes: Favorites, My channels, Local, All channels, Other languages (what is not spoken in theirs, when there is any), then the bars (News, Sports, Movies, Kids, Documentaries, Music, Entertainment), 24/7, countries, my lists, "All provider groups". A strip above the grid: the day ("Tue Dec 23"), Now, Tonight, a filter field, density.

The grid: a sticky channel column (232 px: number, plate, name, a star on hover) and a sticky time ruler. 48 px rows (compact) or 60. 6 px per minute at the default zoom, 15-minute snapping when paging. Resting cells are quiet: glass-2, 2 px gaps, near-square corners, and a 6 px square of the bar's mark before the title when the kind is known. Only the program on now is filled with its bar wash, with the elapsed part slightly brighter, so the column of now is the one band of color in the grid and the now line is felt before it is seen; the line itself is 2 px of lamp with the time on the ruler. The focused cell takes the wash too. Past programs fade unless the channel has catch-up. Titles stick to the left edge of the visible part of a long cell. A channel without a guide shows one flat cell with its name and "No listings", never invented programs.

Hover or focus fills the _reader_ at the bottom (72 px): title, time, minutes left, one line of description, and the actions. No modal to read a description. Click a program on now to watch it, a past one with catch-up to replay it, a future one to open its sheet (Record, Record series, Remind me, other airings, "In your library"). Click the channel to watch it. Right click or hold for the menu.

Playing while browsing keeps the picture in the mini player, or in the reader's right end when the window is tall enough. There it has the mini player's buttons, and a press on it brings it back to full size.

Typing filters: just the first letters of a name, or F first. `/` is Search here as everywhere. B, R, N, T and I do what they say when pressed alone. On its way down to the
reader's buttons the mouse does not change what the reader shows. A tablet held upright has the same grid with the scopes as chips.

A better guide brings its colors: the wash and the square follow the program, not the channel, so a film on a news channel is magenta. The second line
of a wide cell says "New" or "Live" and the episode; the reader and the sheet add "S4 E66". The sheet also has the rating, the year or the day it was first
shown, and the program's picture when there is one.

A list in the rail has a menu: its order (its own, by number, by name, newest, most watched), Hide this list, and for adults its lock and "Choose several channels", which opens the page for many at once with
that list. Groups the house made stand with a person's own lists. A locked channel keeps its place, number and logo, and its row says "Locked": pressing it asks for an adult's PIN on a pad over
whatever is open, and then does what was pressed.

**Phone.** A list, not a squeezed grid. Scope chips across the top, then rows of 72 px: plate, channel name, what is on in `label`, minutes left as a bar, what is next in `small`. Tap plays. The button at the end of a row opens the day's schedule of that channel (past with catch-up above now, future below). A swipe moves the list half an hour, holding a row opens its menu. A time control at the top moves the whole list ("Now", "8 PM", "Tomorrow").

**TV.** The picture keeps playing top right, details of the focused program top left, six large rows below. Left from the first column opens scopes. OK watches, hold OK for the menu, channel keys page.

## Events

Games and shows found in the provider's slot names. Tabs: On now, Today, This week, No time given. Sport chips with counts. An event tile (row on phone): league, both sides stacked, state ("On now, started 7:00", "7:30 PM", "in 42 min"), and its feeds as small buttons when there is more than one. Followed teams come first. As in the guide, only what is on carries its wash, with the lamp; what is to come is quiet.

The page is a board, read from left to right: _On now_, then a column for every hour ("9 PM, in 42 min"), and in each the games league by
league, the big leagues first. _On now_ has a column for every sport, _This week_ one for every day. All columns are in sight; what does not
fit shares the last one. A long team name takes a second line, and across a room long names mean wider columns and fewer of them. On a phone they stand below each other. A tournament with a slot for every mat is one tile that opens to its mats.
Leftovers of earlier days are folded away under _No time given_. The star follows a team, not a slot. Pressing an upcoming event offers Remind me, Record, and Tune anyway. No scores, ever.

## Movies and Shows

Landing: a row of ways in (Everything with its count, Unwatched, Saved on server, 4K, the genres), then shelves (New in English, a little larger, then Top rated, 4K, by genre, by
collection). "Everything" is the wall, with a filter bar that stays in reach: genre, decade, rating, language, 4K, HDR, 5.1 sound, subtitles, not watched, in the house, and sort (New, Rating, Year, A to Z; default New).
Never open on A to Z. The heading is the count and the filters in one sentence, and it is honest: "42 crime movies from the 1970s in English, rated 8 and up". The wall names a language only when it keeps to it; under the heading one quiet line says what the person's way of following leaves out ("214 left out: no English sound or subtitles", "Show them"), and after that the way back. Filters live in the address. What is in the files is learned over days, so with 4K, HDR, 5.1 or subtitles a line says for how many it is known.
A phone has one Filters button with a sheet, and the ones that are on as chips to take off. Sorted by year or by letter, a scale stands beside the wall like the dial of a radio: press it, drag along
it, or walk it with the arrows. Movies and Shows share a tab on a phone, so there the two names at the top are the switch.

Poster grid: 7 across at 1440, 3 on a phone, virtualized, stable scroll position on return. Hover lifts nothing; it shows a play button and a watchlist button inside the poster's bottom edge.

**Title page.** Wide art across the top (max 480 px) fading into glass; on a phone the poster stands in its lower edge. Many titles have no wide art, so there are two more ways to draw the top, and neither may look like
something is missing: with a poster only, it stands on a field in its own color with the ring of a test card behind it; with nothing at all, the name is the art, on its bar's wash with a strip of tape.
Title in `display`, facts (year, runtime, rating, genres), the primary button ("Play", "Resume, 1:14:22", "Play S1 E1", "Watch again from S1 E1"), Watchlist, More like this and Not for me (drawings; with words on a phone), Mark watched, a quiet line about the language when it was not made in one of theirs ("Korean with English subtitles"; where only listening told, "Korean, by the sound of it, with English subtitles in the picture"), and one plain line about the copy
that will play ("4K HDR, 5.1, English subtitles") that opens _Copies_. An adult corrects the curator there ("Not the same movie", "Same as another movie"). Beside it, where the bytes
are: "Save to server", how far it has come, or "Saved on server. Plays without using your provider connection." When somebody else has the connection, a sentence says that a question will come first.
_Copies_ compares them all, grouped by language in the order they would play: picture, sound, subtitles and size in words, and at the right edge what this screen makes of each ("Plays as it is here",
"This screen gets 1080p without HDR"). The one that plays is filled and says why. Pressing another plays it and keeps it for this title; "Choose for me again" goes back. What nobody has looked at says so, and a
label that is wrong is named: "Labelled 4K, really 1080p". When this screen cannot show a better copy as it is, a sentence under the buttons offers it. A show says it once for a season whose episodes are alike;
an episode that differs says so itself.
Plot, cast (each name searches), "On TV" when the guide will air it, more like it. Shows: season tabs with the specials last, episode rows with still, number and name, runtime, plot, progress, and a watched toggle. The page opens on the season
of the next episode, which is marked, and three or more watched episodes before it fold into one line, so the next one is at the top without the page moving. Marks work on an episode, a season, a show and everything up to here, and always offer Undo.
Details that arrive late find their room kept: nothing jumps.

## Player

The video is alone until the pointer moves, a key is pressed or the screen is tapped. Controls fade after 3 s, never while the pointer is on them or a menu is open.

- **Top left**: Back, then the plate, channel name and program (or title and episode). **Top right**: who else is watching, cast or AirPlay, picture in picture, the nerd panel.
- **Bottom**: the scrubber, full width, 6 px track in a 32 px target. Movies: elapsed and remaining, what is saved on the server drawn as a lighter track and what is loaded on this screen lighter still, the preview time on hover. Live: the track is the reel, from the earliest moment to now, with program boundaries as gaps and names on hover; "Back to 7:12" stands over its beginning, the right end is Live. When behind, a button reads "Live, 4:18 ahead". A skip that runs into an end says so ("This goes back to 7:12").
- **On the way**: somewhere that has not arrived yet is kept until it can be reached. The knob stands there at once, the picture holds under "Getting to 1:12:30", and the lighter track grows toward it. More presses add up from there; a press back after a moment goes to the nearest place that is here.
- **Below it**: play or pause, back 10, ahead 30 (from preferences), previous and next (channel or episode), volume; right: Channels, Subtitles and audio (live captions included), Quality and copy (what plays, and what was changed for this screen, comes first there), Record or Keep, Full screen.
- **Channel strip** (key G or Left on a remote): slides over the left third while video continues. Scope switcher, filter, rows with what is on and time left. Up and down only move the highlight; OK tunes. This is the way to surf without using the line.
- **Zapping**: up and down (or PageUp and PageDown) change channel within the current scope. The name and program show at once; the tune starts 350 ms after the last press. While zapping there is no tuning card: the last picture stays, dimmed, with the seven bars filling in a small strip beside the channel name, and the card appears only when a tune takes longer than 3 s.
- **Numbers**: typing digits shows them large at the top right with the matching channel; Enter or 1.4 s tunes.
- **Last channel**: Backspace or Z. A small "Back to CNN" stays for 6 s after a change.
- **Next episode**: from the credits (or 40 s before the end, an eighth of it for something short) a small card at the bottom right: still, name, Play now, a 10 s fill. Keys N and Esc. Off when the person turned it off. When numbers are missing in between it says so ("Episode 2 is not in the library. Episode 3 is next.") and does not count. The chosen audio and subtitle languages are remembered per show and carried to the next episode.
- **The end**: the last picture dims, and Replay, Episodes (More like this for a movie) and Back stay in the middle of it without anybody moving, the first one in focus. Back closes; an ended picture does not go to the corner.
- **A way back**: after going far away in a movie, "Back to 1:21:04" for nine seconds. When the place was moved a long way before, here or elsewhere, "Back to 1:21:04, where Living room was at 9:40 PM" while the picture settles, then under More, and on the title page as a quiet button.
- **Tuning card**: see below. **Trouble**: the last picture stays, dimmed, with one sentence and at most two buttons. A player in trouble has already saved the place and given the line back.
- **Mini player**: leaving the player keeps playing. Desktop: 360 by 203 bottom right, draggable to corners. Phone: docked bar with a small picture, title, play and close. Closing stops, saves the place, and gives the line back.
- **Second picture** (More): a sheet lists what can stand beside what plays, under "Playing on other devices", "Earlier on these channels", "Recordings" and "Movies and episodes"; nothing in it would be refused. The picture sits in the top right corner, a little over a quarter of the width (over half on a phone held upright), with sound off and five small buttons: sound, larger or smaller, next corner (not on a phone), Full screen, take away. It is there while the player page is.
- **Private viewing** (More, and Settings, This device): while it is on, "Private" stands at the top right of the player. Others read "Desk: something".
- **Open in another app** (More): the player here lets go, and a sheet shows the address with "Copy the address", and "Open in VLC" on a phone.
- **On through the archive**: when a stretch from the past is over, the next one begins by itself, up to live.
- **Nerd panel** (key I): real resolution, frame rate, codecs, bitrate, buffer, dropped frames, how it is delivered, time from press to picture, what the provider claimed. Hidden until asked for.

**Captions** stand clear of every control over the picture: whatever can be pressed there says so (`data-over-picture`), and the captions measure it, moving or shrinking to fit (`web/src/watch/clear.ts`).

Touch: tap for controls, double tap left or right third to skip (every further tap skips again), double tap the middle to pause, drag down to the mini player,
pinch to fill. Hold for 2x speed on movies. Pulling a finger away from the bar while dragging makes the same movement count for less, down to seconds.

**A phone or tablet held upright** does not lay controls over the picture at all: the picture sits at the top, and under it the name, the bar, large controls with
words, and the channel list or the episodes, so the phone is a remote with a screen in it. They never fade. Playback statistics, when asked for, take the room of the list, so that the name and the buttons stay in reach. On its side the picture has the whole screen and sheets
come in from the right. Where a browser has no full screen (iPhone) there is no button for it; the player fills the window either way.

**On a TV** the picture is first: OK brings the controls with the focus on Pause, Left the channel list, Up and Down change the channel, and Back takes away
what lies over the picture before it leaves it. The name of the button in focus stands under it, because nothing there has a tooltip.

**Subtitles of the house**: a film or an episode takes subtitles of its own, from its page ("Subtitles", or an episode's menu) and from "Add or find subtitles" among
the player's controls. One sheet has all of it: those that are kept, each with Sooner, Later and Remove (which asks with a second press); a file (`.srt`, `.vtt`, `.ass`, `.ssa`) with its
language; and a search at OpenSubtitles in the person's languages or any, with what is left of the day and the credit under the list. A TV has no files to choose from, so it names
the page to open on a phone. A child sees what is there and changes nothing; on a child's screen an `.srt` or `.vtt` file can still be opened for this once, read here and sent nowhere.

**Keep** (from the record button): two edges in the live TV buffer with the programs named between them; the picture shows the moment of the edge being moved.

Keys: Space or K play, J and L skip, Left and Right 5 s, Up and Down channel or volume (movies), M mute, F full screen, P picture in picture, C subtitles, A audio, Q quality, G channels, B favorite, R record, S skip or watchlist, N next, Z last, I nerd panel, ? help, Esc back.

### The tuning card

A 4:3 test card centered on black: the grid, the circle, corner marks, the seven bars. The channel's name is set wide in the circle, the program under it. Four parts fill as the server reports real stages: _Opening_ (the grid draws), _Waiting for the provider_ (the bars fill one by one, all seven when it takes half as long again as it usually does here, 4 s at least), _First bytes_ (the circle closes), _Picture_ (the card opens like an iris to the video). A channel with no bytes after twice the usual time moves to its next variant on the same card ("Trying the backup feed"). When the bars are full it says what is slow. Past 25 s it fails with a sentence and choices; how the time is shared out is in [LINE.md](LINE.md). It is for opening something from a page. Zapping uses the strip, joining something already in the house uses neither. Lean screens skip the iris. Movies use the same card with the title.

## When the line is in use

A sheet, not an error. It shows what is on (art, who, since when), a sentence, and choices written by the server. Joining is always first when possible. Anything that stops someone else says so under the button. What would end the picture of an app, whose
person cannot be asked, takes a second press ("Stop the living room TV now"); the buttons keep their places in between, with "Leave it on" under the finger. Below it: what plays without interrupting anyone. The full set of cases and their words is in [LINE.md](LINE.md).

## First run

Four steps on one page, each with a check that runs live: connect to the engine (the setup token, address, login; the test shows what it found, then a name and a house password), choose languages and countries, choose your city (we list the markets found in the channel names), pick up to ten favorites from a wall of channel plates. A TV app that shares the provider can be named in step one, with one sentence about why. While they choose, the catalog loads, and the page says how far it is. A closed step says what was chosen and can be changed; a reload carries on where it was. It ends on Home with the lead filled.

**Coming in.** A new screen asks for the house password. A television shows a code and a QR code instead, and somebody who is already in lets it through from a phone. Then "Who's watching?": faces, and a pad for a PIN only when the server says one is needed.

## Settings

**What a setting says.** Its name says what it is; a switch reads as what is true when it is on ("Show channel logos"). A description says what changes for the person, in one or two sentences, and is left out where the name says it all. The same setting has the same words in both apps and in the server's sentences.

**What holds everywhere.** A setting that depends on another stands under it, indented or hidden, and a hidden one is not found by search. The search offers a setting only where its row is, and the pages and summaries go by the same conditions (`web/src/routes/settings/facts.svelte.ts`). Which settings are for this device, your profile or everyone is said once in each section. Saved, saving and failed look different, and what was typed stays after a failure. Done, Escape and Back wait for the last save of a sheet, and a refused one keeps the sheet, what was typed and the cursor. Changes apply at once and go back, with a sentence, when the server refuses them; only the provider connection is tested first and then saved. Nothing destroys, revokes or replaces without saying what, and Undo is offered wherever the server can give it back. Themes are drawn in themselves, subtitles in their size, the disk as it is. What belongs to the engine's own admin is linked, not repeated.

**Web, computer.** The page is centered, about 1080 px: the sections at the left, about 248 px, with a visible scroll bar and the current one always in sight; the content up to 704 px. One row for a setting: name and description at the left (the description 4 px under the name), control at the right (a switch, a 240 px select, a stepper), with hairlines between rows. A picker with many parts gets the full width under its name.

**Web, phone.** The list of sections alone, each with two lines of summary, then a page. A switch stays on the line of its name; a select, a stepper or a field goes below at full width. Anything pressed is 44 px or more.

**TV app.** Three columns: categories about 208 dp, the rows, and help about 248 dp. A row is at least 48 dp: the name at the left (two lines if needed), the value at the right (up to two lines, then under the name), a switch, or a value with a small chevron for what opens. Plain settings have no icons, so that all names start on one line; icons and avatars only in lists of things (profiles, devices, guides). Section headings are in head, clearly larger than the rows. The help column shows for the focused row its name, the whole description, whether it is for this TV, your profile or everyone, and what a long press does; with no picture playing, the small picture takes no room. A warning about stopping, deleting or replacing stands in the decision itself, not only in the help.

**Sections of the TV app, in order:** This TV; Picture; Audio and subtitles; Remote; Guide; Channel info and lists; Channels; Recordings and reminders; Browsing and search (movies, shows and search together); Profiles and locks; Appearance; Household; About.

**Sections of the web app,** in three groups. Under the profile's name: Appearance and playback (theme, languages and what lists show in them, subtitles, playing, the lists of the guide), Recommendations (the genres watched most, genres to leave out, what was said "more" and "less" about, and Start over), This device, Trakt. Under Household, for adults: Profiles, Devices, Channels, Languages and regions, Program guides, Provider connection, Storage and recording, Online services, Integrations, Activity log. Under More: Data and history, About. One field finds any single setting by the words people use, older words of the app among them, and lands on it.

**Changing a channel** is one sheet, from its page, from its menu in the guide and from Settings: name, number, logo, when its programs start, Locked, the groups it is in, and "Back to the original". Under the name stands what is different ("was CNN, number 4, locked"). A number another channel had is said at once ("ESPN was number 5. It is now 12.").

**Channels** is for what is a chore on a TV, and works on a phone: a list with a tick for each channel, "Choose all 412", and a bar that stays in reach with Copy to and More (hide, lock, move the listings, back to the original); the groups with their order, names and locks, those the provider no longer has with what their lock still holds, and the rule for the provider's names with what it would do shown before it counts; every channel that was changed; and favorites from another app, where a name that could be several channels waits for a choice and is left out until it has one, and one that is taken for a channel stands beside its number and country.

**Online services** holds the two keys, OpenSubtitles and Trakt, both off until one is entered. Each says in plain words what leaves your server and to whom. **Trakt** (under the profile) is that person's own account: a code to type at Trakt, then what to send and bring in, Sync now, and Disconnect with a second press.

**An adult's PIN** (This device): how long one is remembered, whether the app asks before it opens, and whether the shared settings do. Where they do, a page under Household shows nothing until the PIN is typed: the pad comes by itself, and behind it stands a button. A device that asks at its start shows "Hello" and the pad, and nothing else.

**Devices** also has the logs that the app on a device left (Read, Download, Delete with Undo), with a line that says what was taken out of them and that they are sent nowhere.

**Program guides** has three parts: the guides in use (a switch, how many of your channels follow it and until when, trouble in a sentence), community guides for the household's countries with one press each, and an address of one's own. It says plainly whose files they are: "Volunteers collect these listings from <source>. Listings may be inaccurate or stop updating." First run offers them with one switch that is off. A channel's page says under its feeds where its listings come from and why, with "Not right?" for adults.

## Words

Plain US English that a person on a sofa understands without help. Sentence case, no exclamation marks, no em dashes, no invented terms, no jargon ("timeout", "offset", "gain", "debugger", "transition" are out). Units are written the same everywhere: "30 seconds", "5 minutes", "2 hours", "100%". A time of day follows the person's clock, also inside a sentence or a list of choices: "5 AM" or "05:00", never "05". A setting's description ends like a sentence, and a status that follows a name in a list goes on in small letters ("Ada, on for 1 minute").

| Out                                                                                                  | In                                                                                                                                                                   |
| ---------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| the line                                                                                             | "provider connection" in settings and explanations, "stream" for what is playing. In a conflict, the device and the program: "Kitchen iPad is watching Harbor News." |
| the line is free, comes first, gives way                                                             | "Nothing is streaming", "Give this device priority", name what stops                                                                                                 |
| the house (people)                                                                                   | "household": the group of settings "Household", "Household password"                                                                                                 |
| the house (software, disk)                                                                           | "your server"                                                                                                                                                        |
| in the house, bring it into the house, coming in (a file)                                            | state "Saved on server", action "Save to server", progress "Saving to server"                                                                                        |
| "In the house" (the live sheet), house log                                                           | "Activity", "Activity log"                                                                                                                                           |
| the reel, winding back                                                                               | "live TV buffer", "rewind"                                                                                                                                           |
| screen (a device)                                                                                    | "device": "This device", "Devices", "Pair a new device"; on the TV "This TV". "Screen" is the display                                                                |
| the box                                                                                              | "this TV" or "this device"                                                                                                                                           |
| people, somebody, grown-up, kid                                                                      | "profiles", "adult", "child"; the question stays "Who's watching?"                                                                                                   |
| in sight                                                                                             | "shown" ("Hours shown")                                                                                                                                              |
| as it was, out of the box, take back                                                                 | "Reset to default", "Default", "Undo"                                                                                                                                |
| copies                                                                                               | movies and shows have "versions", channels and events "feeds"                                                                                                        |
| facts                                                                                                | "playback statistics"; "frames", never "pictures"                                                                                                                    |
| sound, picture (of a file)                                                                           | "audio", "video"; "picture" stays for shape, zoom and size                                                                                                           |
| Look, Look and playing                                                                               | "Appearance", "Appearance and playback"                                                                                                                              |
| Evening, Daylight, Black                                                                             | "Dark", "Light", "Black" with "For OLED screens"                                                                                                                     |
| Glass: Tube and the others                                                                           | "Background color": Slate, Midnight, Plum, Warm wood, Stone                                                                                                          |
| And then, it goes away                                                                               | "When the program starts": "Dismiss the reminder" or "Switch to the channel"                                                                                         |
| Begin early, Start recording early, Run over, Stop recording late, Go on after the end; Not a minute | "Start early", "End late"; "None"                                                                                                                                    |
| Whoever is watching gives way                                                                        | "Record even if someone is watching", with who and what stops                                                                                                        |
| a time of my own, record a show                                                                      | "Set a weekly schedule" (it repeats) or "Schedule a recording" (one date), "Record a series"                                                                         |
| My list                                                                                              | "Watchlist" for titles; a person's own channel lists are "channel lists", the provider's are "groups"                                                                |
| TV (in the TV app's menu)                                                                            | "Guide"                                                                                                                                                              |
| key, held, pressed                                                                                   | "button", "long press", "short press"; on a computer "keyboard shortcut"                                                                                             |
| read again, read the lists                                                                           | "Refresh", "Refresh channels and movies"                                                                                                                             |
| Go on                                                                                                | "Resume" (a place) or "Continue" (a step)                                                                                                                            |
| Come in, Let this TV in                                                                              | "Sign in", "Pair this TV"                                                                                                                                            |
| labelled, Grey, any more, 100 %, User name                                                           | labeled, Gray, anymore, 100%, Username                                                                                                                               |
| cinema                                                                                               | "movie theater"                                                                                                                                                      |
| s, min, h after a number                                                                             | "seconds", "minutes", "hours"                                                                                                                                        |
| Match device; Sign out this device                                                                   | "Use device theme"; "Sign out of this device"                                                                                                                        |
| TV app's username, TV app's password (the name of a field)                                           | "TV app username", "TV app password"                                                                                                                                 |
| Languages and countries, Languages you watch, Channel countries                                      | "Languages and regions", "Default languages", "Channel regions"                                                                                                      |

These stay: Favorites, Watchlist, Sleep timer, and "Catch-up" for watching what was already on (people who come from other IPTV apps know it), always explained once where it is set: "Watch programs that already aired". The old words stay as search aliases in the web app's settings search, and nowhere else. A test in each app fails when one comes back in a visible text (`web/src/words.test.ts`).

Where the server knows something only from its own listening or looking, it says how: "by the sound of it", "in the picture". Say what happened and what to do: "The provider isn't answering. Trying again in 5 seconds." Buttons say what they do. Name people and rooms: "Kitchen iPad", not "client 2". Inside a sentence a device of another app takes its article ("the living room TV", "the Samsung TV", "Mila's phone"), our devices go by their name, and the reader is "you", except on a device that always comes first: nobody knows who sits there, so it is called by its name too; the rules are `internal/text/device.go`, the finished sentences `internal/play/words_test.go`. Never: tuner, slot, stream error, invalid, oops, buffering (say "Catching up").

Empty states teach one action: "Press the star on a channel to keep it here." A page says that there is nothing only of an answer the server has just given (not of one the device kept, nor of a list on its way), and gives a cause only when it knows one: a child's short list, one sport or one language filtered to nothing is not the provider having none.

A button's words are never cut off: where there is no room for one line they take a second (`web/e2e/specs/narrow.spec.ts`).

## Accessibility

WCAG 2.2 AA. Everything reachable by keyboard with the focus ring visible. The guide is a real grid to a screen reader ("CNN, The Source, 9 to 10 PM, on now"). Targets 44 px on touch. Subtitles follow the person's size and background. Text follows the browser's own text size. Decisions never time out against the person without saying what will happen.
