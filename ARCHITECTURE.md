# Tallylamp architecture

> How Tallylamp is put together and why. Authoritative for structure, names and rules.
> Screens, color, type and motion live in [docs/DESIGN.md](docs/DESIGN.md). The wire contract is
> [internal/api/types.go](internal/api/types.go); the shared domain types and the seams between packages are
> [internal/model](internal/model).

## What it is

Tallylamp is a house TV for people whose IPTV subscription allows **one stream at a time**. It is one small Go
server and one web app. It sits beside an engine that speaks the Xtream Codes API (Dispatcharr is the first one
supported) and gives every browser in the house live TV, a guide, films, shows, search, recordings and resume.

Two ideas carry the design:

1. **Everything plays from the house.** No browser ever plays from the provider. The server brings a stream in
   once, writes it to its own disk, and every screen plays from that disk. Live TV is a file that is still being
   written. A film is a file fetched ahead of the viewer. A recording is a file somebody decided to keep.
2. **The line is short, visible and polite.** The one provider connection is *the line*. It stops being a lock on
   watching and becomes a lock on bringing things in. A film that streams at 2 to 6 Mbps arrives at about 30, so it
   is in the house within minutes and the line is free again while it plays. When two people really do want the line,
   the app says who has it and what everyone can do about it.

## Words

| Word | Meaning | On screen |
|---|---|---|
| the line | the single provider connection | never called "tuner" or "slot"; name the person, screen and program instead |
| in the house | bytes on our disk; free to play for any number of screens | "In the house" |
| the reel | the disk recording of whatever live channel is on | "Back to 7:12" |
| the lamp | the indicator of what the line is doing | a lamp in the header |
| source | one row the engine lists (a live stream id, a movie id, an episode id) | "original name" in details |
| channel | one real channel; its sources are variants (quality, region copies) | the clean name |
| title | one film or show; its sources are copies (language, quality) | the clean title |
| event | a game or show parsed out of an event slot's name | "Devils at Rangers" |

## Shape

```
        browsers (PWA, one player: hls.js, or native HLS on Apple)
            │  JSON, server-sent events, HLS from disk
┌───────────▼──────────────────────────────────────────────────────────┐
│ tallylamp                                                            │
│  api ── auth ── store (SQLite: people, favorites, progress, keeps)  │
│   │                                                                  │
│   ├─ catalog snapshot (immutable, in memory, swapped atomically)     │
│   │    curate · guide · search                                       │
│   ├─ play (one session per screen) ── line (one state machine)       │
│   │    live (TS cut at keyframes → reel)                             │
│   │    film (sparse file, fetch ahead → the file, or fMP4)           │
│   │    keep (recordings: a pinned stretch of reel)                   │
│   └─ img (artwork by id, resized, cached)                            │
└───────────┬───────────────────────────────┬──────────────────────────┘
            │ Xtream contract (required)     │ engine extras (optional)
            ▼                                ▼
        any Xtream server             Dispatcharr admin API: who is on
        (Dispatcharr, a panel)        the line, stop a stream
```

## Rules that hold everywhere

1. **One line, one owner, one gate.** Only `internal/line` decides who may open an upstream media connection, and every open goes
   through its guarded opener, which knows the one body that is open. Revoking a grant closes that body; the next open waits until
   it is really closed, never on a timer alone. There is never a second upstream read for probing, subtitles, thumbnails or previews.
2. **Every wait has a sentence and a deadline.** No spinner without words; no request that can hang.
3. **The read model is memory.** Every browse, guide and search request is answered from the current
   `catalog.Snapshot`, never from the engine and never from a table scan. SQLite holds what people decided, and a copy
   of the last snapshot so a restart is instant.
4. **Three layers never mix.** *Derived* (the curator's guesses; rebuilt at any time), *decided* (what a person
   chose; never overwritten), *observed* (what playing a stream really showed; quality badges come only from here).
5. **The curator groups and never deletes.** The original row is always reachable from the details sheet and from
   search with "show everything".
6. **Browsers never play from the engine.** No password, key or token of the engine crosses the API, and no address or
   name of its account either, except to an adult on the connection settings and as the link to the engine's own admin
   page. Provider text is rendered as text. Images are asked for by id, never by URL.
7. **The core talks Xtream, nothing else.** Engine-specific calls live in `internal/engine/<name>` behind an optional
   interface. With no engine extras the app still works and says "can't see other apps on the line".
8. **ffmpeg is the exception.** The common paths (live H.264 with AAC, a film as its file, MKV remux) are plain Go. ffmpeg runs only
   for codecs a screen cannot play, for small copies for remote viewers, and at night to take out what the house listens
   to and looks at.

## Packages

| Package | Owns | Must not |
|---|---|---|
| `internal/model` | domain types and the interfaces between packages | import any other internal package |
| `internal/app` | the assembly: what each package gets from the others, the household's settings, starting and stopping in order | hold logic that belongs to a package |
| `internal/browse` | the catalog as one person sees it: cards, Home, the guide, walls, title pages, search, the library | ask the engine |
| `internal/apk` | the TV app the house gives: one file in a folder, the version in its manifest, its hash | install or run anything |
| `internal/api` | request and response types (the source of the TypeScript and Kotlin types), handlers, routes, server-sent events | hold business rules |
| `internal/upstream` | the Xtream client: lists, guide, title info, opening live, film ranges and catch-up | log a URL or credential |
| `internal/engine/dispatcharr` | who is on the line, stopping a stream | be required |
| `internal/curate` | pure functions from raw rows to channels, events and titles; rules are data with golden tests | do I/O |
| `internal/copies` | what a copy of a film holds, in words; how it reaches a screen; which of several to play. Pure functions that the title page, the player and the film side share | do I/O |
| `internal/taste` | what somebody likes, from what they watched, saved and said, and how well a title fits that. Arithmetic over the lists | send anything anywhere, or learn about one person from another |
| `internal/ear` | what a listen to a film and a look at its pictures say, and by which rules. Pure | do I/O |
| `internal/recognize` | running `hear` (`hear/`, C++ on whisper.cpp) and tesseract over sound and pictures, with limits | touch the line or the disk |
| `internal/child` | how a program the server runs is kept: its own group, ended with us, lowest priority | |
| `internal/origin` | in which language a film or show was made and how long a film runs: two tables from Wikidata, made by `cmd/origins`, by hashes of names | ask the network |
| `internal/text` | one comparable form of a name, shared by keys, grouping and search | know about channels or titles |
| `internal/catalog` | sync, the snapshot, its persistence, details on demand, how far each profile sees | block a reader |
| `internal/guide` | XMLTV stream parser, per-channel programs, window queries, comparing and merging two sets of listings | |
| `internal/listings` | program guides beside the provider's: fetching them, finding which of their channels is which of ours | take a name's word where the provider's listings say otherwise |
| `internal/netguard` | connecting to addresses strangers wrote or a provider redirects to: nothing private but what an adult typed, also after a redirect | follow a name into the house that was public when it was typed |
| `internal/search` | the in-memory index: prefix, typo and alias matches over everything | touch disk at query time |
| `internal/line` | the state machine for the one connection: grants, priorities, requests to switch, external users | open media itself |
| `internal/live` | live ingest, keyframe segments, the reel, live playlists | depend on ffmpeg for H.264 with AAC |
| `internal/film` | sparse files, fetch ahead, MP4 ranges, MKV to fMP4, subtitles, transcode sessions, glances and listens | fetch without a grant |
| `internal/play` | sessions: resolve a target, pick a source, conflict answers, progress, next episode | |
| `internal/keep` | recordings: schedule, record, keep from the reel; series: which showings of a show are recorded, and how long episodes stay | |
| `internal/store` | SQLite: households, profiles, devices, favorites, lists, progress, history, reminders, follows, keeps, settings | |
| `internal/push` | notifications to closed screens: the house's key, encryption, the push services it may write to | say more than a title and a line |
| `internal/img` | artwork: fetch by known id, check the address, decode, resize, cache | accept a URL from a client |
| `internal/subs` | reading subtitle files of any encoding as hostile input. Pure | do I/O |
| `internal/polite` | the one way to a service on the internet: netguard, time and size limits, patience | follow a redirect to another host, or name an address in an error |
| `internal/opensubtitles` | the OpenSubtitles API: sign-in, search, download, the day's number, the file hash | fetch anything nobody asked for |
| `internal/trakt` | the Trakt API and what is told and asked for each person | tell anything of a child's profile, a channel, or a title without a number |
| `internal/media/*` | formats: `ts`, `mkv`, `mp4`, `hls`, `vtt`; pure, no network, no line | |
| `cmd/fakepanel` | a synthetic Xtream server with one line, generated streams and a messy catalog: development, tests, demo | contain real names or art |
| `cmd/genwire` | the Kotlin types of the contract, from the same Go files as the TypeScript ones | need anything outside the standard library |
| `web` | the app: Svelte 5, TypeScript, Vite | call anything but `/api`, `/m`, `/img` |
| `android/core` | what the TV app knows without Android: the contract, the client, tuning ([android/README.md](android/README.md)) | import `android.*`, or draw |
| `android/player` | the TV app's one player and its surface, over Media3 ([android/player/README.md](android/player/README.md)) | know a channel, a session or the line; let Media3 show through |
| `android/app` | the TV app itself: the frame every screen stands on, the screens, the keys, what is kept on the box ([android/app/README.md](android/app/README.md)) | speak HTTP by itself, or decide what plays: the first is `core`'s client, the second its tuner |

## Identity

People's choices attach to keys that survive the provider renaming and renumbering rows.

| Thing | Key | Example |
|---|---|---|
| channel | `c:<country>:<slug>` | `c:us:cnn`, `c:us:kxyz` |
| event | `e:<date>:<slug>` | `e:20261222:devils-rangers` |
| film | `m:<slug>-<year>` | `m:the-godfather-1972` |
| show | `s:<slug>-<year>` (year omitted when unknown) | `s:severance-2022` |
| episode | `<show>/<season>/<episode>` | `s:severance-2022/2/4` |
| recording | `r:<id>` | `r:12` |
| source | `live:<id>`, `movie:<id>`, `series:<id>`, `episode:<id>` | `live:4446` |

What a copy was found to hold, which copy somebody picked, an adult's corrections, and the file on the disk are kept by the source id instead, because they belong to that one file. An engine can change it
(Dispatcharr does, [docs/DISPATCHARR.md](docs/DISPATCHARR.md), "Copies of a film"). Every reading of the film and show lists pairs the rows that are gone with the new ones by listed name, year and file type,
and `catalog.move` takes everything along (`internal/catalog/numbers.go`, `store.Renumber`, `film.Store.Move`). A row in no list is remembered for 60 days. When the engine says "not found" in the meantime,
the connection to the engine (`internal/app/playback_source.go`) asks for the number of today and opens that; everybody above it goes on with the number the lists have, until they are read again.
Dispatcharr can also hold several files under one id and hands out the oldest unless one is named. So every opening of a movie names its own by the provider's number, which the catalog finds by the row's
listed name and keeps with the row (`internal/catalog/files.go`, [docs/DISPATCHARR.md](docs/DISPATCHARR.md), "Which file plays"). A copy in the house keeps that number too, and one of another file
is thrown away before it is read (`film.Options.Which`).

A channel without a country is `c:int:...`; an event whose day the provider did not give is `e:undated:...`.
Keys are derived from cleaned text, never from engine ids. Every row a person decided on keeps its key **and** the source ids it stood for. When a
sync makes a key vanish and its sources now sit under one new key, an alias is recorded and every lookup follows it; when they split, the row
goes to a short "needs a look" list instead of guessing. Only a lock and a place in a group of the house go to every part. Two groups that would land on one key with different posters stay apart. An adult can
overrule the curator from the details sheet ("Not the same", "Same as"); those decisions are applied before the rules.

## Keeping the catalog

The snapshot has two halves and a guide, shared between versions: a refresh of the live rows (every 5 minutes, because slot names carry the
games) leaves 120,000 titles as they are. The guide is read every 4 hours, films and shows every 6, with jitter, one list at a time. A list that
breaks off, or comes back with less than half of what it had, changes nothing: the last good one stays, `Status` says so in a sentence, and it is
tried again soon. After four short readings in a row, or when an adult presses Refresh, it is believed.

**Extra guides.** A provider's guide often reaches half a day ahead and says no more than titles. An adult can add public XMLTV files, or an address of
their own (`internal/listings`). They are asked for once a day with what the server said last time, kept packed on the disk, and read past every
station that cannot be ours. A channel finds its guide by call sign (never another signal of the station by accident), by team, or by name with its
other spellings, country and coast. Then what is on decides: where the provider lists the same hours, equal titles confirm a match, other titles
reject it, and equal titles a few whole hours apart mean another coast's feed. Two things the providers taught us are built in. Their listings are
often filed under the wrong channel; listings that turn out to be another channel's say nothing against a guide with the right name. And a call sign
can be filed under the wrong network; a station is held against what the network's other stations show. With nothing to compare, only a call sign or
the exact name will do. A person's choice on the channel's page beats all of it and is kept with the channel. A matched guide replaces the
provider's listings over its whole span; the provider's fill the holes. The provider's own guide is read again when a third of what is left of it
has gone, so it is there long before the last listing ends.

Sports broadcasts in the guide become games like those in slot names, and one that is in both gets the ordinary channel as its first feed.

A provider lists programs from now on. What has been on is carried from one reading to the next (`guide.Carry`), over restarts too: as long as the archive of its
channel reaches, seven days at most, and a day where there is none. That is what catch-up is picked from.

A first run shows channels as soon as they are read, then the guide and the categories in the household's languages side by side, then
everything. Settings and corrections rebuild from the rows kept in the store; the engine is not asked. Saved keys are followed (`store.Reconcile`)
only after a complete reading.

What only the engine knows about one title (plot, people, episodes) is asked for when somebody opens it: two at a time, the newest question
first, about two a second after a short burst, kept for 20 hours (shows) or 21 days (films).

While nobody watches or records, the house asks about titles by itself (`internal/catalog/filler.go`): one question every 4 s, what people keep first, then what is new and well known in
their languages, what is labelled 4K before the rest, 1,500 a day at most, with longer and longer rests when the engine has trouble. It uses no media connection, but an engine may pass the question on to the provider. What was told is laid
over the lists at their next reading, so the walls and the search know it too; genres stay as the lists have them, because they decide what a child may see.

**What the house changes** (`internal/catalog/edits.go`, `store/edits.go`). A name, a number, a logo, a guide offset or a lock is a row beside the lists, by the key of the channel, and laid over the curator's channels every time a
snapshot is made: `Live.Channels` is what people see, `Live.Plain` the same without it. Nothing is written over, so the original is one press away, a better curator changes everything nobody touched, and a channel that was
in no list for a week finds its changes when it is back. Two changed channels that become one keep both changes, the one whose key it is first. A change is one step in the store (`Store.Together`): what is refused has changed nothing. What must not depend on a name somebody gave goes by `Plain`: how far a child sees, and which extra guide fits. A change is in the next answer: a new
snapshot shares the titles and the guide with the last one and takes the milliseconds the live half costs (`Catalog.Edited`); the search goes by the old index until a new one is made behind it.
Per house: names, numbers, logos, guide offset and guide source, locks, the shared groups with their channels, names and order of all groups. Per person: favorites, own lists, what is hidden, the order of the groups they see, and how
each list is sorted, also by hand. An own number wins; the channel that had it takes the one that has become free, and whoever asked for it is told.

**Locks** (`internal/auth/locks.go`). What the house locked needs a grown-up's PIN on every screen that is not one grown-up's own. `model.Viewer.Shut` says so for a request, `Snapshot.Shut` for a key, and every
answer that names a program asks both; a test walks through all routes (`internal/app/edits_test.go`). A refusal carries the key a PIN is to be typed for, and the test for that sends what a pad sends (`locks_test.go` there). What
plays has the right it was begun with, and hands it to a session that goes on with the same thing on the same screen (`play.goesOn`); sentences for somebody go by how their screen is now (`play.asNow`).
A lock is on more than what is in the lists today. `Snapshot.Shut` knows the locked channels that are away, and the provider's groups are known by their channels, which are kept with every group the house changed (`Live.follow`): the
same channels under another name are the same group, and where nobody can say which one it is now, each of its channels stays locked. A game of yesterday and a recording that was deleted go by the rows they were on. How long a PIN is good for, and whether the app and the settings ask for one, belongs to the screen.

**What only the file knows** (`internal/app/glances.go`). Of the foreign films and shows that a list calls English and says no more about, a third have English sound or subtitles and some have neither. From one to seven at night, after ten calm
minutes, the house opens them one by one, the best known first, reads the header (`film.Store.Glance`) and lets go. It claims the line with the lowest priority, so whoever wants to watch takes it at once. 25 s lie between two, 400 is the most for a night, and five
failures in a row end it for that night. `House.details` turns it off together with the job above.

**What can still be had of the past** (`internal/browse/replay.go`). A program that was saved, watched or searched for can be played when a recording holds most of it, when the channel's archive still reaches its start, or
when the channel's reel on the disk has it, or lacks only the first minute of it (`model.LateStart`, which the player goes by too). My list, the history and the search's "Already on" all ask this one place; a locked channel counts for none of them beyond that it keeps an archive. Once an hour what was saved and
can't be had is dated, and after a week of that it leaves the list; before the lists are read nothing is touched.

**What a screen writes down** (`internal/api/screenlog.go`, `scrub.go`). The app's own log, scrubbed on arrival and kept for a month, four a screen. It is in no export, never in the server's log, and goes nowhere.

**What the file does not say** (`internal/app/ears.go`). About half of those the house looks into have one sound track that names no language and no subtitles for them. The same job listens to these,
glances first where two are as well known, 80 a night and two minutes apart. `film.Store.Listen` takes 30 s of sound and 15 pictures of the lower two fifths at two places, 20% and 35% into the film,
by ffmpeg over loopback, fetching only what they need; it is as modest as a glance, ends at once when somebody wants the line or the film, and keeps nothing, not even when the server is cut off in the
middle. A viewer who comes meanwhile gets the line claimed anew in their own name. The line is given back before the recognizer runs (`internal/recognize`): `hear` names the language of the sound,
tesseract reads what is bright in the pictures, both at the lowest priority. `internal/ear` judges: a language is heard when a place gives it 0.8 and no other gives the other side (theirs or not) 0.5;
music and noise never decide; languages the model confuses count as one, and are theirs when any of them is; at least four very common English words in two pictures that do not say the same are
subtitles burned in. Two places are enough when they say that the household can follow it. Otherwise it takes two more, at 50% and 65%: a show that speaks two languages may have theirs only there. Another language counts
against a film when at least three of the four heard it and none heard theirs. What stays unknown after four is left for half a year. What it found is kept in the copy's facts beside what the header says (`Facts.Ear`), and goes when the file changes.
The recognizer failing three times in a row turns listening off until the next start, and so does a processor without AVX2 or a server without the programs; Settings says so.

**What somebody likes** (`internal/taste`). Every film and show they watched, saved, marked or judged is one seed with a weight: a film to its end 1, one saved 0.8, "more like this" 1.5, "not for me" -2.
A show counts 1.2 at most however long they sit in front of it, so a binge does not take over, and what was watched fades to a half every 90 days, down to a quarter. From the seeds come the genres they like and
the titles others are held against; a title's place is made of both, its quality and its renown. "Picked for" on Home deals from that by rules: four cards for one seed at most, films and shows both, every
fifth card something good of a kind they have not tried. The shelves that are about something else (new, a genre) keep their own order for the most part. Of titles made in a language they do not speak a shelf has a tenth,
behind the first cards, and up to six tenths for somebody who watches them. Nothing leaves the house, and with fewer than three seeds nothing is picked.

**What is on for somebody** (`internal/browse/onforyou.go`, the arithmetic in `evening.go`). "On for you" on Home reads the guide of their lineup, favorites and habits for the next five hours, but nothing that begins after one at night
unless it is within two hours. What they chose themselves (a reminder, a team, a show they watch or record, the watchlist) counts more than 1; a reminder set in the guide where a game is on counts for the game. What the taste guesses counts
its score, and only with a reason that can be named: a title it is like, when one of the first two genres of each is the same (drama, classic and TV movie not counting), or else the kind of story it is before any other, when that is among the
three they like best. A film that leads the page or waits in Continue watching is left out, and so is the airing of the very episode that does, where the guide numbers it. A show the guide dates from before the library's show began is another one. A film that began is offered from its start only from the catch-up or
from the reel that still runs, because a stretch that stopped plays to where it stopped. A program that is nothing of the library is there only on a channel they usually watch at this hour. The score is taken down by the hour (what begins soon is best, then what has just
begun) and, for a show that is on all evening, by how often it is on. Then the row is dealt: one showing of a thing, two from a channel, two of the news, three for one reason, films, shows and games by turns. The hour counts in
steps of 15 minutes, so the order holds still in between. Fewer than four cards are no row. What a title in the guide stands for is kept with the shelves, and how well each title fits with the person, so the row takes about 3 ms on a guide of 180,000 programs.

**Subtitles of the house** (`internal/app/subtitles.go`, `store.Subtitle`). A file somebody gave a film or an episode, or one fetched from OpenSubtitles,
is read once (`internal/subs`), kept as cues beside the title's key and given to every session of it as a WebVTT file of its own under the session's
media address, moved by the timing somebody set. The player draws it like any other; the file's own tracks stay as they are. They go into export and import.

**What goes to and comes from Trakt** (`internal/trakt/sync.go`). The player says when a film or episode is finished, by the rule that ticks it
(`play.Watcher`); for a connected grown-up that waits in the store and is sent when Trakt can be, held against what Trakt has already, because Trakt
takes every double. What Trakt answers that it does not know stays queued apart and is told again daily for a week. A sign-in that is not surely
the same account starts from nothing. What they watched elsewhere comes in as ticks that overwrite nothing, each applied once. A title is named only by its TMDB number
(`model.Title.TMDB`), which only rows that agree give.

**How far a profile sees** is one ordered value per channel, game and title: kids, family, everyone. Kids is a list of what is allowed (kids'
channels, titles filed under family or children, minus the genres and the cartoons that are not for them), so anything unknown stays out, and games
are never on it. A kids' channel is open to a kid only while what is on is rated TV-PG or PG at most and is no cartoon for grown-ups; "family" stops
at TV-MA, R and 18. When a program ends and the next one is not for them, their picture stops with a sentence. Programs beyond their limit show their
hour and "For grown-ups", nothing else. Family is everything not marked adult. Adult channels and titles are left out of Home, games, numbers, walls and search for
adults too; they are reached by their own group in the guide or `genre=adult`.

## Playing something

1. The web app posts `/api/play` with a target key and what this screen can decode.
2. `play` resolves the target to a source. For channels: what was measured, then the label. For films and episodes `copies.Order` decides, the same function that
   orders the copies on the title page, so what the page promises is what plays.
3. If the bytes are already in the house (the reel of the channel that is on, a fetched film, a recording) it plays at once
   and the line is not involved. A film whose first copy is elsewhere asks for the line; when that is taken, a copy that is in the house plays.
4. Otherwise it asks `line` for a grant. Granted: ingest starts. Not granted: the answer is `409` with a `Conflict`, whose
   words and options the server wrote.
5. The answer carries a media URL under `/m/<token>/`. The first playlist request waits on the server until the first
   segment exists, so there is no polling round trip. Stages ("Opening", "First bytes", "Picture") arrive as events for the tuning screen.
6. The player sends a beat every 5 s with its position. No beat for 30 s ends the session. A paused live session keeps the
   reel growing; a paused film gives the line back as soon as anyone else wants it.

**Whose place it is.** A person's place in a title belongs to the screen where somebody last did something about it on purpose: pressed play, paused,
went somewhere, started over, took the next episode, marked it or removed it. The server dates every such act on its own clock; an act that was held up on the way
says how many seconds ago it was, never at what time. Every session carries the date of its last act, every write carries it too, and the store refuses a write whose
date is older than that of the place it has. So a screen that wakes up, comes back to the network, reloads, plays on by itself or is closed moves
nothing that was decided elsewhere since, whatever sessions have ended or servers restarted in between, and two screens at once need no referee. What a screen does by
itself (coming back, a reload, the episode after a countdown) carries the date of the last act on that screen, so an episode somebody let run is theirs and one in an empty
room is not. A screen that played on while the server was away says later where it was and how long ago (`Beat.late`), and that is sorted in by the same two dates: when somebody
last did something there, and when it was at that place. Watching to the end counts as an act. Opening something and closing it within five seconds is a look, not an act. What a refused screen knew, and any place that was moved a minute or more, is kept as a former place (five per title),
and offered as a way back until ten minutes have been watched at the new one. The code is `internal/play/place.go` and `store.SaveProgress`.
A movie has a place for each length it comes in: versions of very different lengths share no moments, so a write from one of them keeps the place it replaces
apart (a row of `places` with `moved = 0`, `store/apart.go`), and it holds again when a version of its length plays.

**When something is over.** The server alone decides from where a title counts as watched and from where the next one is offered (`seenFrom` and `guessCredits` in
`internal/play/progress.go`), for any length, and the first is never after the second. The app shows the offer from `Session.credits` on and works nothing out itself. An episode
that the library lacks is named in the offer, which then waits to be told.

### Several pictures on a screen

A screen has one set of sessions that stand beside each other (`internal/play/beside.go`). `PlayRequest.beside` or a `replace` that names one of them keeps the others; every other press ends them all. The one-connection rule is not kept by a look before the
press: a second picture's claim says so (`model.Claim.Beside`), and the line decides inside its own state machine that it takes nothing from anybody but, at most, the grant of the picture it takes the place of (`model.Claim.Instead`,
`internal/line/beside.go`; the model test of T1 has second pictures among its actions). A picture whose feed went to another picture of its own screen plays on from the disk. A second conversion of a picture at the same time is refused, so a second
picture never makes the first one stutter.

**Watching privately** (`internal/play/private.go`) is a property of the session: it writes nothing, and the line's holder is `private` when every screen on it is, or when every one that was last on it was (the line keeps it while it still has the stream), which is what the sentences for others go by. **Another app** (`external.go`) is a session that
lives by what is fetched, with its rights looked at again every few seconds. **The archive's next and previous stretch** are offered by the session (`stretch.go`); the reel says when the disk, not the settings, shortens it (`internal/live/room.go`).

### Live

Transport stream in, transport stream segments out. The ingest finds PAT, PMT and keyframes, cuts at keyframes (every
GOP for the first few segments so the picture comes fast, then about 4 s) and writes numbered files plus an index. Each segment starts
with PAT and PMT and can be decoded alone; only the first GOP after a break is cut finer, so that a long one does not hold up the picture.
When a source starts over and repeats itself, the repeat is left out and the join does not show; a real timestamp jump becomes a
discontinuity. The playlist covers up to the last few hours of reel.

**One reel, as it came.** The segments hold what the provider sent: the picture whatever it is (1080i, MPEG-2, HEVC, HDR, 10 bits), every sound track, subtitles
as pictures, teletext, and the descriptors that name them. A screen that says `ts` gets these very files and picks among the tracks by itself; `interlaced`, `avc10`,
`hevc`, `ac3`, "mpeg2" in `codecs` and the like say what it can do with them, as they do for a film. A browser gets the picture and the main sound. What a screen lacks is made for it and for nobody else:
the sound of a segment into 5.1 or stereo AAC, or into the format of the track it stands in for while the station does not send that; its picture into progressive H.264 without HDR, one
segment at a time, on request, under the same playlist, and shared by every
screen that needs the same: two screens with different needs are still one connection. A small copy for a remote screen is made the same way. Only so many conversions
run at once; the others stand in line, first what somebody waits for, in the order in which screens run dry, and what nobody waits for or is near is given up. The choice is `copies.Decide`,
as for films. Only a stream without key pictures, or in a format we cannot take apart, passes through ffmpeg on its way to the segmenter. The index of a shelf says for every
segment what is in it; one that an earlier version wrote says less, and what it does not say did not apply then, so old reels and recordings play on. What "now" means, where a player starts and how long windows behave is written down in the comment of
`internal/live`.

### Films

One sparse file per source with a map of the parts that have arrived. The fetcher runs at full speed from the position the player
needs, then fills the rest. In a browser, MP4 plays as the file itself over range requests. MKV becomes fMP4 HLS where **every segment is a pure function
of a byte range**: the cue index gives keyframe times and offsets, so a segment plan (keyframes, audio boundaries, subtitle overlap)
is known before the first byte of video, any segment can be made on demand, seeking is exact, and embedded text subtitles fall out of the same bytes as WebVTT. No process, no state.

The cue index of most MKV files sits at their far end, one more trip to the provider away. A film that starts from the beginning does not wait
for it: the first segments are cut from the frames as they arrive, the playlist says it will grow, and it is whole a second or two later. The same
growing playlist serves files that have no index at all.

A player that opens files by itself (an app on a TV: `Caps.mkv`) gets the file as it is, over the same range requests: MKV, MP4, AVI and MPEG-TS, with
every sound and subtitle track in it, named in the session by the file's own numbers. That player has a reader of its own, which knows fewer names than the
server does: a track it does not know it drops without a word, and a compressed track stops it altogether. `internal/film/reads.go` holds what it takes, read
from its code, per container, by the names as the file writes them; it has to be looked at again when the app's player changes. `copies.Decide` sends the file
when the reader gets the picture and a sound out of it, and the screen decodes the picture and a sound in
the first of the person's languages that the file has, commentaries aside; a chosen size, a slow connection from outside, a screen without HDR and Dolby Vision
the screen lacks still count. Profile 7 goes the repackaged way to a screen without Dolby Vision, without the box that says so, so that the HDR10 picture
underneath shows. Such a player reads the head, jumps to the index at the far end, comes back and asks anew at every jump. The index is read before the film
is handed out, after the first moment of the head (nothing is cut from the frames for it), so that the whole start is three requests of the provider, and a read
for a part that is not here yet is held, not refused.

Sound a screen cannot play (AC-3, DTS) is converted without touching the picture, one segment at a time: the frames of a segment, with a little
before and after, pass through a short-lived ffmpeg, and the output frames sit on one grid for the whole film, so segments made apart join without a seam.

Pictures a screen cannot play (HEVC where unsupported, AVI, HDR on a plain screen, small copies for remote viewers) go through a transcode session: ffmpeg reads the house copy over
loopback and writes fixed-length segments, on the GPU when there is one. So does H.264 with open groups of pictures: Chrome stops with an error
when it starts decoding at such a keyframe, which every seek does. When a screen fails to decode something nobody foresaw, it asks again with `safe` and gets a conversion.

### Copies

A provider lists a film several times, and the labels lie: of forty copies labelled 4K, three were not. What a copy really holds (`model.Facts`) comes from two places. The provider's
own look at the file, ffprobe's words about its first picture and first sound, comes with the title's details and costs no line. The file's header, read by whoever plays it here or
when a film has come in, corrects that and adds subtitles and further sound tracks. Both are kept by source in the store (`facts`), and a header is never overruled by a later word of the
provider. A label is only shown as one, and only while nothing better is known.

Opening a page asks about its copies, the ones in the household's languages and labelled 4K first; the page is there at once and fills in through the `title` event. A show gets all its
episodes with one answer. How long the copies of a film run is asked for the same way (`catalog/lengths.go`): a page takes its turn in that queue, and only a press on Play asks at once and waits, 2 s at most. The walls, the marks on cards and the search know the same facts as sets of places (`catalog.Formats`), made anew at most every half minute.

`copies.Order` has the rules in its comment: a language the person understands, then what has not just failed, then a file known to have the subtitles they want, then what this screen shows as it is, then the picture, HDR and sound, then what is here
and what the provider is fast enough for. Subtitles come before conversion so that a film keeps them from one play to the next, once the house has looked into its other copies. Somebody's own choice for a title (`picked`) comes before all of them. When the first one gives no picture, only copies in a language the person understands, in the sound they chose for the title,
in the first one's language or without a language are tried after it; the others are offered on the sheet (`internal/play/others.go`). When nobody can say in advance what a copy speaks, its header does as it is opened: one that is
in a language the person doesn't understand is closed before the browser hears of it, which gives the line back, and the next one is opened. That costs the usual film nothing: the header has to be read anyway.

Sound that has to be converted keeps 5.1 where the screen has the loudspeakers and gets a stereo mix with clear voices elsewhere. HDR goes to a screen untouched, with its colors, its mastering
screen and its light level written into the segments (`colr`, `mdcv`, `clli`) and `VIDEO-RANGE` in the playlist. Dolby Atmos in E-AC-3 is said in `dec3`, so that a player can tell it from plain Dolby Digital Plus. A browser that fits HDR to an ordinary screen by itself gets it too, and the page
says that it shows no HDR there; only one that cannot gets a converted picture.

### Languages

"EN" in front of a name says that somebody who reads English may like it, not that English is spoken in it: a third of the shows worth a shelf were made in another language. Copies marked with several subtitles
do carry them; one without any mark has a single sound track, the original one. So the language a title was made in decides (`model.Title.Orig`), and it comes from a table in the binary (`internal/origin`): name, year and
kind to a language, from Wikidata, renewed with `make origins`. Works that share a name and a year and disagree have none.

`copies.Follow` puts together the label, that language and the facts, and says of a title whether somebody hears it in a language of theirs, can read it, is lost, or whether nobody knows. The header of a
file beats every label, and where it names no language what the house heard and saw counts too: heard in theirs is heard, subtitles seen in the picture are readable, and lost needs another language heard
clearly at three of four places with nothing written there, one sound track and a household that reads English, since only English can be read. The sentence says how it is known ("Korean, by the sound of it,
with English subtitles in the picture"). The best copy counts, and what was made in their language is never lost. Which copy plays goes by the same (`copies.Order`), and a later episode of a show by what
was heard in the first of its row. `catalog.Formats` keeps the answers for a wall as sets of places, and `Prefs.Follow` says which set the lists leave out. What is left out is counted and one press away,
and nothing that a person saved, watched or marked is ever left out.

How long a film runs comes from a second table beside it (`origin.Minutes`, `lengths.bin`): name and year to the shortest and longest cut in minutes, from
Wikidata's durations, for films only. Years count as they do for languages. Films that share a name and a year and differ by more than a cut does have none; a
film under 40 minutes does not count beside a longer one of its name, and nothing under 20 minutes is in it at all. A film that nobody has timed keeps the
one of its name from the year before or after from answering for its year. A damaged file says nothing.

What is spoken on a channel (`model.Channel.Lang`) is data too: `internal/curate/rules/spoken.txt`, by name, code, group and country. Music and channels that change their language have none.

### Who gets the line

A person pressing play outranks a schedule, a schedule outranks background fetching. Background work yields without asking.
A film being fetched yields to a live request when its viewer already has enough of it, and resumes later. A stream from another
app (the TV in the living room) is never stopped without an adult confirming a sentence that says so, in two presses, and the confirmation is good only
for the exact stream it named. While it is kept off the line the house says whether it waits, and gives it back at the end of the program (docs/LINE.md, "Taken from the TV";
`internal/line/taken.go`, `internal/play/taken.go`).

A screen of our own can have the TV's place: a grown-up says that it always comes first (`devices.comes_first`, `model.Viewer.First`). It gets the line for a press and asks nobody (`internal/line/first.go`). A claim says so itself
(`model.Claim.First`) and when somebody pressed (`Claim.Pressed`), because the flag alone is not enough: a screen that woke up by itself has no more right than any other, of two such screens the newer press wins, and a film that
only asks for the rest of itself never takes the line from another of them, or two would trade it every two seconds. The app outside keeps its own way through the engine, and both can run on one box: an app at the address
the press came from is stopped without a question. `internal/api/boxes.go` decides when an address tells one box from another.

## Starting and stopping

What the environment says about the engine, and the household password there, win at every start over what was saved, and Settings shows them as set there
(`app.overlaid`); what is left out stays as it was saved. The log says whether the TV rule is on, and what is missing for it.

A start opens the database, the saved catalog and what is on the disk, and answers from that before the engine has been asked for anything; the lists are read again
behind it. A stop closes the provider's connection first, saves every place, tells the screens, and then lets the last requests finish. The order is `internal/app`.

## Data

- `/data/tallylamp.db`: SQLite, WAL. People and their choices, what the house changed about its channels with the pictures it gave them, observed quality, settings, the last snapshot.
- `/data/img`: resized artwork, safe to delete.
- `/data/guides`: extra program guides as they came, safe to delete.
- `/data/app`: `tallylamp.apk`, the TV app somebody copied there for screens to install. Empty by default.
- `/media/reel`, `/media/film`: the house copies. A byte budget each, least recently watched goes first. Not worth backing up. The reel leaves 1 GB of the
  disk free and movies 1.5 GB, so that a movie gives way first; one that is larger than what is free comes in as it is watched (`film/pull.go`, `look`).
- `/media/keep`: recordings. Never deleted by the budget; episodes of a series go when their series says so, single recordings only when somebody chose a number of days for them (`internal/keep/age.go`). They go by the number
  of their recording, which is only good within one house: what no recording in the list is of (an imported file leaves it out, or gives its number to another one) is put in `keep/aside`, not deleted (`internal/app/playback_aside.go`).

## Security

The threat model is a home network: a guest, a child, a compromised device, a hostile provider, and a stranger reading this public
repo for mistakes. Sign-in is one household password per device, then profiles with optional PINs. Sessions are opaque, server-side, in an
HttpOnly cookie. Changing requests need the origin of the address they were sent to (or of the public URL), or the browser's
same-origin mark, and a JSON body; the server answers only to local and listed host names. A screen is personal, shared or a kid's; a shared screen asks for a PIN
before an adult profile once a kid profile exists, and a kid's screen cannot change profile without one. Media URLs carry a random capability that dies with
the playback, which ends when its screen signs out. Other programs use keys an adult made: random, kept as hashes, for two routes only, counted, taken back at once, and all of them when a new password signs the other screens out;
a browser session does not open those routes and a key opens no others. Notifications go only to the push services of the browsers, encrypted for one browser each.
Artwork fetches refuse private addresses unless the address is the engine's own. ffmpeg gets fixed argument
templates; live pictures and sound go to it on pipes, and a film it converts or inspects is read from a token-protected loopback address. It is not sandboxed
beyond the container. Details: [SECURITY.md](SECURITY.md).

## See also

- [docs/DESIGN.md](docs/DESIGN.md): the look, the screens and the words
- [docs/NOTIFICATIONS.md](docs/NOTIFICATIONS.md): what is sent when the app is closed, and through whom
- [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md): Home Assistant and scripts
- [docs/PERFORMANCE.md](docs/PERFORMANCE.md): the speed budgets and how they are measured
- [CONTRIBUTING.md](CONTRIBUTING.md): how to run, test and change it
