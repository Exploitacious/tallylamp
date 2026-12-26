# API routes

> Every route, in one table. Types are in [internal/api/types.go](../internal/api/types.go). All under the base path (default `/`).
> JSON unless noted. Everything except boot, setup, sign-in, pairing and the app's own download needs a signed-in screen; routes marked P need a chosen profile; A needs an adult; S needs an adult too, and
> a grown-up's PIN before where the screen asks for one at its settings (below, "Locks and the PIN"); T needs the key of another
> program as `Authorization: Bearer lamp_...` and takes nothing else ([INTEGRATIONS.md](INTEGRATIONS.md)).

| Method and path | Body or query | Answer |
|---|---|---|
| GET `/api/boot` | with=home; start=1 from an app that has just begun | Boot |
| GET `/api/app/tallylamp.apk` | Range | the TV app, no sign-in; 404 `no_app` when there is none |
| POST `/api/setup/test` | SourceSettings (token in header `X-Setup-Token` until setup is done, then A) | Catalog counts or Error |
| POST `/api/setup` | SetupRequest | Boot |
| POST `/api/signin` | SignInRequest | Boot: `ready` when one person lives here and has no PIN, else `pick-profile`, and until then every route marked P is refused |
| POST `/api/signout` | | 204; not while a kid is the one using the screen |
| POST `/api/pair` | SignInRequest without password | PairStart; 429 `too_many_codes` |
| GET `/api/pair/{secret}` | | PairState; sets the cookie when approved |
| POST `/api/pair/approve` A | PairApprove; `first` when the new screen is to come first always | 204 |
| POST `/api/profile` | SelectProfile | Boot; 403 `pin_needed` or `wrong_pin`; 429 `pin_locked` after five wrong ones on this screen, or ten on all the screens where that PIN was never right |
| POST, PUT, DELETE `/api/profiles[/{id}]` S | Profile plus optional pin | Profile |
| POST `/api/unlock` | Unlock | Locks; 403 `wrong_pin`, 429 `pin_locked`, counted like the tries at a profile; 409 `no_pin` when no grown-up has one |
| DELETE `/api/unlock` | | Locks; what a PIN had opened here is closed again |
| GET, PUT `/api/prefs` P | Prefs | Prefs |
| GET `/api/stream` | | server-sent events |
| GET `/api/home` P | | Home |
| GET `/api/scopes` P | | []Scope |
| GET `/api/guide` P | scope, offset, limit, from, hours, q, names, sort, favs, bare, all | GuideWindow |
| GET `/api/guide/place` P | channel or number; scope, from, hours, q, names, sort, favs, bare, all | GuidePlace: the row a channel is on in that list, for a jump; 404 when it is not in it |
| PUT `/api/scopes/{id}` P | ScopeChoice | 204; how this person sorts a list, the order they made by hand, and whether it is in their rail |
| GET, PUT `/api/groups` S | GroupRules; a field left out stays as it is | Groups: every list that is the house's, in its order |
| POST `/api/groups/preview` S | GroupRules | []GroupName: how the provider's groups would read |
| POST `/api/groups` S; PUT, DELETE `/api/groups/{id}` S | GroupChange | Group. DELETE takes a group of the house away, and gives any other its own name back and takes its lock off, also one the provider no longer has (`gone`) |
| GET `/api/guide/sync` P | scope, from, hours, sort, all, since | GuideSync: a whole list with its listings, gzipped; 304 when `since` still names it |
| GET `/api/channels/{key}` P | | ChannelDetail |
| PUT, DELETE `/api/channels/{key}` S | ChannelChange, any part of it | ChannelsChanged; DELETE gives back everything the house changed about it |
| POST `/api/channels/edit` S | ChannelsChange: many channels, by keys or by a list of the guide | ChannelsChanged |
| GET `/api/channels/edits` S | | ChannelEdits: every channel the house changed, those that are away too |
| GET `/api/channels/{key}/program` P | start | ProgramDetail |
| PUT, DELETE `/api/channels/{key}/first` S | FirstVariant | 204; the variant that is tried first |
| GET `/api/channels/{key}/guide` S | q | []GuideOption: what the channel could follow, or what the words find |
| PUT, DELETE `/api/channels/{key}/guide` S | GuideChoice | 204; both fields empty: no extra guide. DELETE finds one by itself again |
| GET `/api/tune` P | n (digits) | []Card, best first |
| GET `/api/events` P | when, sport, q | Events |
| GET `/api/browse/{films,shows}` P | see Browse | Browse |
| GET `/api/shelves/{films,shows}` P | | []Row |
| GET `/api/titles/{key}` P | on (what this screen can do) | TitlePage |
| PUT, DELETE `/api/titles/{key}/copy` P | CopyChoice | 204; the copy this person wants, or ours again |
| POST `/api/titles/{key}/fetch` P | {source?} | FilmStatus (bring it into the house; the key may be an episode) |
| DELETE `/api/titles/{key}/fetch` P | | 204 (stop bringing it in; what is here stays until the room is needed) |
| GET `/api/search` P | q, all | Results |
| GET `/api/library` P | | Library |
| GET `/api/history` P | before | History |
| DELETE `/api/history[/{id}]` P | | 204 |
| PUT, DELETE `/api/favorites/{key}` P | | 204 |
| PUT `/api/favorites` P | {keys} (order) | 204 |
| PUT, DELETE `/api/watchlist/{key}` P | | 204 |
| GET `/api/taste` P | | Taste: what the picks go by |
| PUT, DELETE `/api/taste/{key}` P | TasteChoice, for a film or a show | 204; "more" like it, or "less": it leaves the shelves, and so does some of what is like it |
| DELETE `/api/taste` P | | 204; forgets everything they said |
| PUT, DELETE `/api/seen/{key}` P | film, episode, season (`<show>/<n>`) or show | 204. DELETE on a season or a show starts it over: the places in it go too |
| PUT `/api/seen` P | {keys, seen} | 204 (many at once, such as every episode up to this one) |
| DELETE `/api/progress/{key}` P | | 204 (remove from Continue watching) |
| PUT, DELETE `/api/follows/{team}` P | | 204 |
| GET `/api/push` P | | PushState: whether this screen is told things while the app is closed, and the key to subscribe with |
| PUT `/api/push` A; DELETE `/api/push` A | PushRequest | 204 |
| GET, POST `/api/tokens` S; DELETE `/api/tokens/{id}` S | {name, scope} | []AccessToken; the new one with its secret, once |
| GET `/api/state` T | | HouseState, for other programs |
| POST `/api/do` T | Do | what the app's own route answers |
| GET `/api/reminders` P | | []Reminder |
| PUT, DELETE `/api/reminders/{key}` P | {channel, start, title, before} | 204 |
| GET, POST `/api/lists`; PUT, DELETE `/api/lists/{id}` P | {name, keys} | Scope |
| GET `/api/hidden` P | | Hidden: the channels and groups this person hid, with their names |
| PUT `/api/hidden` P | HideRequest | 204; many at once, 20,000 at most |
| PUT, DELETE `/api/hidden/{key}` P | channel, `group:<name>`, `scope:<id>` (a list that is there by itself), `films:<genre>`, `shows:<genre>` or `films:c-<collection>` | 204 |
| GET, POST `/api/recordings`; PUT, DELETE `/api/recordings/{id}` A to delete | RecordRequest | Recording |
| PUT `/api/recordings/{id}/keep` A | KeepRequest | Recording; one that is kept stays, however long its series keeps episodes |
| POST `/api/recordings/{id}/stop` A | | Recording: it ends now, by the server's clock, and `secs` says how much is kept; `missed` with none means nothing had come in and nothing is left |
| GET `/api/series` P | | []Series |
| POST `/api/series` A; PUT `/api/series/{id}` A | SeriesRule | Series; 409 `exists` when that show is recorded from that channel already |
| POST `/api/series/try` A | SeriesRule | SeriesTry: what that rule would record and leave out |
| GET `/api/series/find` P | q | SeriesFind: shows by that name in the guide |
| POST `/api/series/{id}/record` A | SeriesRecord | Recording: a showing the series left out |
| DELETE `/api/series/{id}` A | | 204 (ends a series; what was recorded stays) |
| POST `/api/play` P | PlayRequest | Session, or 409 Conflict |
| POST `/api/play/{id}/beat` P | Beat | BeatReply; `stopped` says who ended a session that is over, and then it is not to be opened again unasked |
| POST `/api/play/{id}/seek` P | {start} live moment outside the current window | Session; what a PIN opened goes on, also when its time is over |
| DELETE `/api/play/{id}` P | also accepts POST with `?end=1` for sendBeacon | 204 |
| GET `/api/line` P | | Line. With no screen open the engine is asked first, for up to 2 s, when the last look is older than 6 s |
| POST `/api/line/stop` A | {holder} the Line's holder id | 204, or 409 when it changed |
| POST `/api/line/back` P | {holder} | LineBack: what was taken from the TV goes back to it. Whoever is watching, and adults |
| GET `/api/line/log` S | before | LineLog, the last 30 days |
| DELETE `/api/line/log` S | | 204 |
| POST `/api/titles/regroup`, `/api/channels/regroup` S | Regroup | 204 |
| POST `/api/prompts/{id}` P | {option} | 204 |
| GET `/api/screens` P; PUT, DELETE `/api/screens/{id}` S | ScreenEdit; a field left out stays as it is | []Screen; 409 `kids_screen` for a kid's screen that is to come first |
| POST `/api/screens/{id}/command` P | Command | 204 |
| PUT `/api/screens/{id}/locks` S | LockRules; a field left out stays as it is | LockRules: how that screen asks for a grown-up's PIN |
| GET `/api/screens/configs` S | | []ScreenSetup: the screens whose settings can be copied, also ones that are signed out |
| GET `/api/screens/{id}/config` | | ScreenConfig: what the app on that screen keeps for it. A screen its own, a grown-up any (403 `other_screen`) |
| PUT `/api/screens/{id}/config` | ScreenConfigWrite | ScreenConfig; 409 `changed` when somebody else wrote since that `rev`, 413 `too_big` over 64 KB |
| DELETE `/api/screens/{id}/config` | | 204; forgets them, as for a screen that is gone for good |
| GET, PUT `/api/house` S | House; a field left out stays as it is | House |
| POST `/api/house/refresh` S | | 202 |
| POST `/api/house/password` S | PasswordChange | PasswordChanged; `signOut` ends every other screen's sign-in and takes all keys back; 401 `bad_password`, and a wait after five wrong ones |
| POST `/api/house/device` A | DeviceAnswer | 204; what another app's device is called, or that nobody wants to say |
| GET, POST `/api/guides` S; PUT, DELETE `/api/guides/{id}` S | GuideRequest | Guides: the program guides beside the provider's own, and the public ones on offer |
| POST `/api/guides/{id}/check` S | | Guides; its server is asked now, at most every 10 minutes |
| POST `/api/bring/match` S | BringRequest | BringMatch: what the favorites of another app are here; nothing is saved |
| PUT `/api/bring` S | Brought | 204; adds them to what somebody has |
| GET `/api/export` S | | what people decided, as a JSON file; no passwords, engine logins or keys. Of a screen it has the settings its app keeps there, and nothing that belongs to its sign-in: whose it is, whether it comes first, what it watched last |
| POST `/api/import` S | such a file | 204; replaces people and everything they saved, and leaves this house's logins, keys and screens alone, but for the settings their apps keep, when the file has any |
| GET `/api/health` | | {ok, version} for monitors; no sign-in |
| GET `/m/{token}/index.m3u8`, `/m/{token}/{name}` | | media; the token is the permission. The first playlist waits for the picture, at most as long as tuning may take; for Apple's player and an HDR channel it names a second one, `live.m3u8`. With `Caps.ts` a channel's segments are the transport stream as it came, and `index.m3u8?sound={id}` is the same with one sound track alone |
| GET `/m/{token}/file` | Range | media file as it is; a read of a part that is not here yet waits for it |
| GET `/m/{token}/text/{n}.vtt` | | subtitles |
| GET `/img/{id}/{width}` | widths 96, 160, 240, 360, 500, 780, 1280 | image, immutable; 204 when there is none to be had, good for as long as it is not tried again |
| GET everything else | | the web app |

Playing, in detail:

- POST `/api/play` answers once the line is granted, or 1.5 s later at most, with a session whose media URL waits for the first picture. When it fails after
  that, a `stage` event `failed` carries the sheet in `trouble`. With the choice `ask` the request stays open until the answer, 20 s at most. A film answers once its
  header is known, which can take a few seconds.
- A channel that was watched for more than 10 s is kept as the screen's last one (not event slots, not channels for adults). `Boot.recent` names the last 20 of this
  screen, last first, as the person on it may see them; the first is what `Prefs.resumeLive` ("open on the last channel") opens as the app starts, when
  the line is free or is showing it. They go when the screen signs out.
- A screen with `first` set gets the line at once and sees no sheet, except over a must-have recording, over an app on another box, and while a grown-up keeps the line from it ([LINE.md](LINE.md), "A screen that
  comes first"). Say `PlayRequest.again` for everything nobody pressed for: starting with the last channel, coming back from sleep, the next episode after the countdown. Then somebody else's picture is safe and the answer is 409
  with who has the line. Send what somebody chooses there as `choice`, without `again`. End the session (`DELETE /api/play/{id}`) when the app is left: another app on that TV may have to wait for the line for 12 s otherwise.
  `Beat.touch` counts as somebody being there from then on. Changing the flag counts from the next thing the screen plays.
- A screen has one session. Playing something else ends the last one when the new one is sure, and an earlier request that is still opening ends with `superseded`.
- `POST /api/play/{id}/seek` answers like `POST /api/play`: a new session, or 409 with the sheet when the past needs the line and somebody has it.
- `Session.source` names the variant or copy that is really playing, which after a failure is not the best one. `FilmStatus.parts` says which stretches
  of a file are here, as shares of its length; the bar draws them. `waiting` is "line", "provider" or "disk" when somebody has reached the end of what is
  here; "disk" stays when a film did not come in because there was no room, and is why `POST /api/play` answers with a sheet that says so. `short` says
  that the disk has no room for all of it, so that it comes in only as it is watched.
- `Beat.act` says what somebody did on purpose since the last answered beat, and `ago` how many seconds ago that was; the server decides by it whose place
  counts (ARCHITECTURE.md, "Whose place it is"). What the player does by itself (a reconnect, a pause by the browser, the next episode after the countdown) has no `act`, and
  opening something without a press says `PlayRequest.again`, with `ago` for the last time somebody did something on this screen. The last beat of the session that is replaced travels in `PlayRequest.last` and `SeekRequest.last`, so it cannot
  arrive too late.
- `Session.before` and `TitlePage.before` are where this person was before their place was moved a long way. `Session.nextNote` names episodes the library lacks.
- A beat with `ok: false` means the session is over. Asking for media keeps a session alive too, so a browser that throttles timers does not lose it.
- A prompt whose `deadline` has passed is to be taken away. When an option with `play` is chosen, or is the default at the deadline, the app plays it.
- Live and catch-up count in unix time: `Beat.pos`, `Session.credits` and `Target.start`. A catch-up session has a `duration`, ends with its program
  (the playlist is then complete, and the player gets an ordinary `ended`), and its `next` is the program that followed. Seeking to a moment that is in the playlist is
  the player's own business; for one that is not here yet, POST `seek`, which answers with a new session.
- `LiveInfo.ends` is set while something from the past is replayed: where it is over. A moment between `edge` and `ends` is still coming in; wait for it, or POST `seek`.
- `Beat.chose` says once which sound or subtitle language somebody picked. It comes back as `Session.choice` for every episode of that show, or for that
  film or channel.
- "Still watching?" is asked when nobody has touched the player for `Prefs.stillHours` (1 to 8, 0 never; 4 unless somebody chose), or for
  `PlayRequest.still` when the screen has a choice of its own, which the app keeps in its settings and sends with every play. What starts by itself
  (`PlayRequest.again`: the next episode, a reconnect) carries the count on from the session it replaces; a press starts it anew.
- `Beat.seq` begins at 1 with each session. A beat that was overtaken by a later one changes nothing.
- When another app, or a screen that always comes first, took the line, `stopped` has `options`: "join" (watch it too) and, for adults, "switch" (take it back, in two presses when it has `confirm`). Send the option's `id` as `choice` with
  its `target`. `title` never repeats that the place is saved; `saved` says it.
- `/m/{token}/` answers 410 once the session has ended. A playlist request that waits when it ends gets the end of the list. A part of a channel that has to be converted for this screen is waited for 9 s
  at most; then the answer is 503 `not_ready` with `Retry-After: 1`. The work goes on meanwhile, so ask for the same part again.
- `LiveInfo.comes`, in the answer to play and to every beat, says what a channel sends and what this screen gets ("1080p60 HDR, 5.1", "Stereo, made from 5.1"). It changes under way.
- `Caps.ts` asks for a channel (live, catch-up, recording) as it came: HLS whose segments are the provider's transport stream with every sound track, DVB subtitles, teletext and the ATSC caption service
  descriptor, never fragments of MP4. `interlaced`, `avc10`, `hevc`, `hevc10`, `hdr`, `ac3`, `eac3`, `dts`, `mp2` and "mpeg2" in `codecs` say what the screen can do with it, as they do for films (below). A picture it lacks is converted, and sound it
  lacks is replaced when it is the main track; everything else still comes along. With `quality` 720, 480 or audio it gets the main sound only, like everybody else. `PlayRequest.safe` has the
  picture and the main sound converted, whatever they are (plain AAC becomes stereo AAC), for this screen alone, and for this source until the server starts again.
- `index.m3u8?sound={id}`, with the `id` of a track in `comes.audio`, lists the same segments, at the same times, with that sound track alone beside the picture and the subtitles. It is for players that cannot choose
  among several in one stream: Media3's HLS source plays one sound track of a transport stream and picks it by its format, not by what is the main one. Asking for another language is loading the other playlist where the
  first one was; the picture is the same. A station may name a track it does not send, or not all the time. Where more than a second of it is missing in a segment, that segment has the main sound
  instead, and the next one that has the track has it again. A player notices nothing of either: the main sound comes under the PID of that track and in its format (codec, channels, sample rate), so the list has no
  discontinuity for it. That takes ffmpeg; without it, and for a track in DTS or Opus, there is silence instead. `BeatReply.sound` says which track is heard at `Beat.pos`.
- `comes.audio` and `comes.text` (and `Session.audio`, `Session.text`) name all tracks of a channel or recording. `id` is the PID of the stream a track is in, `role` whom it is for, `page` a teletext page or a
  caption service. The main sound is first and has `default`; a screen without `ts` gets that one alone. Text of kind "text" without a `url` is teletext or captions in the picture: names, for a player that reads
  them from the stream. The names come from the sender's tables, and `channels` from the sound itself.
- `comes.rate` (and `Session.rate`) is how many different pictures a second reach the screen, 59.94 for 1080i whoever weaves its fields: what a display is to be switched to. `quality.fps` stays what the sender counts, with
  `interlace` beside it.

A screen's own settings:

- `config` is a JSON object of 64 KB at most that only the app reads; the server keeps it as it came, apart from spaces.
- `rev` changes with every write and is never used twice. A write names the `rev` it was made from, 0 when there were none; when that is not the one there
  is, nothing is written (409 `changed`) and the app reads them again. A screen that is open hears of another's write by `changed` with `what: "config"`.
- They belong to the screen, not to a person: they stay when somebody else is picked there, and when the screen is signed out or removed. A box that is
  paired again is a new screen with an empty set; `PUT` with `{"rev": 0, "from": "<screen id>"}` makes it like another, also like the one it was before.
  Whether it comes first is not one of them: a grown-up says so when it is let in, or later. Export and import carry them.

The TV app:

- Every `Boot`, also before signing in, says `api` (the level of this contract), `oldestApp` (the version code of the oldest app build that is served) and,
  when there is one to give, `app`: its `versionCode`, `versionName`, `size` and `sha256`. A build older than `oldestApp` has to update before it goes on.
  Adding fields, routes, events and words does not raise the level (`internal/api/types.go` says when it is raised); an app leaves alone what it does not know.
- To offer a build, copy it to `tallylamp.apk` in the app folder (`TALLYLAMP_APP_DIR`, `app` in the data directory by default); deleting it takes the offer
  back. There is no upload route. Copy it beside under another name and rename it, so that nobody is given half a file. The version is read from the file's
  own manifest, and the file is read again when it changes.

A player that opens files (an app on a TV, never a browser) says so in `Caps`, or in the words of an address (`?on=`): `mkv`, `dts`,
`truehd`, `mp2`, `pictures`, `interlaced`, `avc10`, and in `codecs` (as words of their own in an address) what it decodes besides H.264, HEVC and AV1: `mpeg2`, `vc1`, `vp9`, `mpeg4`,
`divx` (a decoder of that name: what a DivX film in a Matroska file asks for, which one for MPEG-4 does not answer).

- With `mkv`, a film or episode comes as `Session.mode` "file": `Session.url` is the file as it is (MKV, MP4, AVI or MPEG-TS), read by byte ranges. It comes
  so when the screen decodes the picture and a sound of the first of the person's languages that the file has (else any; commentaries do not count), and
  nothing asks for a conversion: a chosen size or "audio", the connection from outside, "save data", HDR on a screen without it (unless the quality is
  "original"), an interlaced picture on a screen without `interlaced` (the same), `safe`. AAC, MP3, FLAC, Opus, Vorbis and PCM are taken as given; AC-3, E-AC-3,
  DTS, TrueHD and MP2 by their words.
- And only when the player's own reader gets them out of the file (Media3's, `internal/film/reads.go`). A file with a compressed or encrypted track, subtitles
  included, or one in packets of 192 bytes, is refused whole by it; a track under a name it does not know it leaves out without a word. Such a film comes
  repackaged where it can be and converted where it cannot. `Session.mode` and `path` say what was done. Before a file was opened nobody knows, so a title page may still say
  that it plays as it is.
- Dolby Vision profile 5 needs `dv`. Profile 7 without `dv` comes repackaged (`mode` "hls"), without the Dolby Vision box, so that the HDR10 picture plays.
- `Session.audio` and `Session.text` then name every sound and subtitle track that the player finds in the file, in its order: `id` is the file's own number (Matroska TrackNumber,
  MP4 track ID, AVI stream number, transport stream PID), with `codec`, `lang`, `channels`, `default`, `forced` and `role`, as for a channel ("commentary", "described", "hearing"). Subtitles stored as
  pictures are `kind` "image" (`pgs`, `vobsub`, `dvbsub`); they are listed whether or not the screen says `pictures`, which makes them count as subtitles
  when a copy is chosen and described. No `url`: they are in the file. `chapters`, `credits` and `quality` (size, frame rate, range) are as for any film.
- Reading the file: any byte range, a new request at every jump. A request for a part that has not come yet is held, not refused (up to 10 minutes; a
  player that gives up after 50 s of nothing asks again). Keep sending beats while it waits: a film stops coming in 12 s after the last sign of the screen.
- Recordings and live are not files: they play from their playlists as everywhere.

Getting to a picture, in detail:

- `Stage.say` is what to show; it may change while a step lasts ("The provider is slower than usual"). `Stage.usual` is how long the provider usually takes here, in
  milliseconds: a wait is worth a word when it is half as long again. How the time is shared out between feeds is in [LINE.md](LINE.md). Going back from "bytes" to "opening"
  means that something else is tried.

Browsing, in detail:

- `/api/guide`: `scope` defaults to `mine`; `from` to the last half hour, `hours` to 4 (48 at most), `limit` to 30 (100 at most). `q` keeps channels whose name,
  call sign, network, city or number matches, then those showing a matching program inside the window; `names=1` leaves the second out. The scope `hidden` lists what this person hid, so it can be
  brought back; `/api/scopes` names it when there is something in it. An event slot's row is made from its name.
- The scope `all` is every channel of the house in number order, but for event slots and channels for adults. Like every list of the house's own (the lineup,
  genres, countries, the provider's groups), it leaves out what the person hid and, but for the groups, channels in languages they do not follow; `all=1`
  has them too, and `held` says how many are left out without it. Favorites, their lists, `hidden` and `other-languages` are as they are.
- `/api/guide/place` answers where a channel is in such a list: give it the same `scope`, `sort`, `favs`, `bare`, `all`, `q`, `names`, `from` and `hours`, and either `channel` (a
  key) or `number` (the first row with that number), not both. `index` is the row, to be used as an `offset` of `/api/guide`.
- `version` names the list those offsets point into. It changes when the lists are read anew from the provider, and when the channels of this list change or
  move for this person: something hidden or saved, or `watched` in a new order. Pages with the same version fit together; on another one, read what is on
  screen again. With `q` it is that of the list before the words, so it does not change with the hours.
- `/api/guide/sync` is the same lists and listings without pages, for a copy on a box: `scope` defaults to `mine`, `from` to the last half hour, `hours`
  to 24. It holds 48 hours at most, 1,000 channels, and 500 of them for two days (channels times hours at most 24,000); more is 422 `too_large`. The answer's
  `tag` names what it says: `since=<tag>` (or `If-None-Match`) gets 304 with no body while nothing in it changed. Descriptions are not in it.
- `sort` is `number` (the order the list has as it is, which for `all` is by number and for the lineup its own; the default, unless this person chose another for that list), `numbers` (by the numbers of the channels), `hand`, `name`, `provider` (as the
  provider lists them), `added` (newest first, by when the provider added them) or `watched` (this person's watching in the last year, most first, the rest
  in the list's own order; up to ten minutes old). Favorites and their lists keep the order they were put in whatever `sort` says. Another word is 400.
- A channel's `guide` says which extra guide it follows and why: `call`, `name`, `shows` (found by what is on) or `chosen`. `compared` programs of the
  provider's own listings were held against it, `agree` percent had the same titles.
- `/api/guides` never sends an address back, only its host: an address can hold a password. An address inside the house is fetched only when an adult typed
  exactly that one. `busy` guides are being fetched or matched; a `changed` event with `guides` says when to ask again.
- To somebody who is too young for a program it is "For grown-ups", without a description, and it is in no search. `POST /api/play` then answers 403 with
  a sentence that says when there is something for them.
- `/api/tune`: the exact number first, then the household's own stations known by it ("7" is WSVN 7), then numbers that begin with the digits.
- `/api/events`: a day ends at five in the morning. Followed teams come first, then what is on, then by the half hour. Studio shows are the sport `shows`.
- `/api/browse/*`: `genre=adult` is the only way to titles for adults, and only for adults. `new` weighs arrival, release and renown; an import does not make
  everything new.
- `Prefs.follow` decides what the walls, the shelves, the picks and the search leave out: `read` (the default) what is neither spoken in the person's languages nor has subtitles in them, `spoken` also what
  only has subtitles, `all` nothing: walls then have every language, and only the shelves keep to copies labelled with theirs. What has no copy labelled with one of their languages is held back by its label. What nobody knows about stays, and so does what the person saved,
  watched or marked. A film that was made in another language and whose label promises nothing stays too, because every third of them has English after all, but it is on no shelf until its file was read. The page of a title is always there. `held` in `/api/browse/*` counts what the wall left out; `lang=any` has it, and so has a language by its name, which means copies labelled with it and what
  was made in it. The search counts it in `hidden`, and `all=1` has it.
- `Card.speech` is the language that is spoken in a film or show when it is not one of theirs ("Korean"); dubbed ones have none. `TitlePage.speech` is a sentence: "Korean with English subtitles", "Japanese, dubbed
  in English", "Turkish. No English sound or subtitles in it", "Thai. Nobody says whether it has English sound or subtitles".
- Channels in a language that is not theirs are in none of the scopes of the lineup, genres and countries, unless `follow` is `all`. Favorites, their own lists and the provider's groups keep them, and the scope
  `other-languages` lists them; `/api/scopes` names it when there is something in it. `Channel.lang` is empty when nobody can say, and such a channel stays where it is.
- `on` in `/api/titles/{key}` is what the screen can do, words joined by dots: `mse`, `hls`, `hevc`, `hevc10`, `av1`, `ac3`, `eac3`, `hdr`, `maps` (no HDR, but it fits HDR to itself), `dv`, `c6` (channels of sound),
  `h2160` (lines it shows), `t2160` (lines it decodes). Without it the answer is for a screen that plays H.264 and AAC in stereo. `copies` come in the order they would play, all of it in words the page shows as they
  are; `facts` are the numbers behind them. While `looking` is set, more of it is being asked for.
- `uhd`, `hdr`, `surround` and `subs` in `/api/browse/*` go by what is in the file, in a copy the person understands. 4K and subtitles count as labelled until it is known. `of` and `known` say how far that has come.
- `/api/search` takes "4k", "hdr" and "5.1" out of the question and leaves only films and shows that have it.
- A `Conflict` with options `copy-1`, `copy-2` and so on says that no copy meant for this person gave a picture, or that those that did are in another language than their labels say (then without `again`), and offers others, each with its own `target`. A `source` from before the lists were read again is still understood.
- `CopyLine.labelled` is set when the name of a copy promises another language than the one that is spoken in it; `lang` is what is spoken.
- `House.source.files` says where the details of files come from: `provider`, `refused`, `silent` or `unasked` (the provider's own login is set, and this is what the last answers to it were), `one` (one copy of a movie), `key` (the same, the engine's key is missing) or `engine`.
- `/api/titles/{key}` answers at once. With `pending` the engine has been asked, and the `title` event says when to ask again, also when it told nothing.
- `/api/search`: the group with the best answer comes first. `people` holds the titles of the best matching person, not people.
- A `Card.progress` is there only when there is a place to go on from; the app does not judge it again.
- `DELETE /api/progress/{key}` on an episode also stops offering the show's next one until more of it is watched.
- `Prefs.homeRows` orders the rows of Home by id; `-tonight` takes one away; rows not named follow in the usual order. Row ids: `favorites`, `continue`, `on-for-you`, `tonight`,
  `in-house`, `picked`, `new-films`, `new-episodes`, `watchlist`, `new-shows`, `because`, `because-2`, `genre-<slug>`.
- The row `on-for-you` has cards of kind `event` and `program`, in the shape `event`. All have `why`. The `key` of a program is that of its channel, and there may be two programs of one channel: tell them apart by `key` and `starts`.
  `play` is there when it is on. When `play` has `start` and `stop`, pressing it starts the program over, and `why` begins with "From the start." A game in this row is not in `tonight`.
  `ends` is when the card is over (events and programs): a screen keeps a card a newer answer leaves out until then. `about` on a program is the key of the film or show that is on, where the server knows it: what was said of
  that title is said of the card.
- `Catalog.details` in `/api/boot` is how the job that learns about titles while nobody watches is doing (`House.details` turns it off).
- `House.expires` (read only) is when the subscription ends, by the provider's own account: with `TALLYLAMP_PROVIDER_USERNAME` behind Dispatcharr,
  whose own logins say "90 days from now", or a panel's own login otherwise. Left out while nothing is said. Grown-ups get a `notice` two weeks and again
  three days before it, once on each of their screens, and once on closed ones that are told things (`/api/push`).
- `House.ear` (read only) says in a sentence why the server cannot listen at night to films whose files name no language; empty when it can. What it found is in a copy's `facts.ear`: `heard` (a language), `sure`
  (often enough to count: twice for a language of the household, at three of four places for another), `shown` (subtitles burned into the picture), `text` (other words there).
- Actions named `cancel-record` and `cancel-remind` carry the key to delete in `target.key`.

What a household changes, in detail. It is kept by the key of a channel and laid over what the lists say ([ARCHITECTURE.md](../ARCHITECTURE.md), "What the house changes").

| For the whole house | For one person |
|---|---|
| a channel's name, number, logo, guide offset, guide, lock (`/api/channels`) | favorites and own lists (`/api/favorites`, `/api/lists`) |
| groups of the house and their channels (`/api/groups`, scopes `house:<id>`) | hidden channels, groups, built-in lists and genres (`/api/hidden`) |
| names, order and locks of all groups (`/api/groups`) | the order of the groups they see (`Prefs.groupsBy`, `Prefs.groups`) |
| whose numbers channels have (`House.numbers`) | how each list is sorted, also by hand (`/api/scopes/{id}`), favorites first (`Prefs.favsFirst`) |

- **One route.** `PUT /api/channels/{key}` takes any part: `{"name": "News One", "shift": -30}`. What is left out stays, an empty name or logo and a 0 are the lists' own again. `POST /api/channels/edit` does the
  same for many: `keys`, or `where` for a list as the guide has it for whoever asks, with `into` and `outOf` for groups of the house, own lists and `fav`, and `reset`. `try` only counts. A `number` there is
  that of the first, and the others count on. It is all or nothing: an answer that is an error has changed nothing. `where.q` looks at names, call signs, networks, cities and numbers, never at what is on, or it would be other channels by the time
  somebody has read the list and pressed: show that list with `names=1`.
- **Numbers.** An own number wins. The channel that had it by itself gets the one that has become free, everybody else keeps theirs, and `say` and `moved` tell it. An own number that another channel is given is
  gone from the first. Where the provider has one number twice, the others that have it get the next one that is free. `/api/tune` and `sort=numbers` go by them at once.
- **Logos.** `logo` is `none`, the key of another channel (what that one has in the lists), or an address: the server fetches it once, makes it small, keeps it in its database,
  and never asks there again. The address is one a grown-up typed, so it may be inside the house, as that of a guide may: a picture on the own NAS works. Nothing else inside is reached by it, not after a redirect either. `ChannelEdit.logo` then says `own`.
- **`shift`** is in minutes and comes on top of the shift that was found out (`ChannelGuide.shift`). `bare=1` in `/api/guide` lists the channels without any listings.
- **Groups.** `GroupRules.clean` words the provider's names ("USA | SPORTS HD" is "Sports HD"), `strip` takes other beginnings away; two that would read alike keep what tells them apart. `/api/groups/preview` shows
  it before. A name given by hand wins. `Scope.was` and `Group.was` have the original. `Scope.adult` marks the provider's groups that are mostly for adults, for a client that shows them only when asked. The
  provider's groups keep their channels: copy them to a group of the house. When the provider words a group another way, its name here and its lock go along: it is known by its channels. When it cannot be told which group it is
  now, `Groups` still has it, with `gone`: its lock is on each of the `count` channels of it that are in other groups by then, and DELETE (or `locked: false`) takes it off.
- **`sort`** left out of `/api/guide` is what this person chose for that list. `hand` is the order they made: what is new stands behind it. `favs=first`, `only` or `mixed` says it for one question.
  The scope `recent` has the channels they watched last. `Prefs.watchedFrom` starts the count for `watched` over.
- **Events.** Every change of the house is `changed` with `what: "channels"`, to all screens: names, numbers, logos, locks and lists are to be read again, and with them recordings, series, reminders, history, games and searches: hardly an answer has no channel in it. What is one person's comes as before (`hidden`, `lists`,
  `favorites`), and as `channels` for the order of their groups and lists. `GuideWindow.version` changes with all of it. A search finds a channel by its new name a few seconds later, and always by the old one.
- **Bringing over.** `POST /api/bring/match` takes names or the provider's numbers one a line, an M3U playlist (every `group-title` is a list, one called favorites is that), or JSON: names, numbers, or objects with
  `name`, `stream_id`, `tvg_id`, in lists called `favorites`, `hidden`, `hidden_groups` or anything else. A row is `sure` when it is the name of a row in the lists, or when one channel alone goes by it in the household's
  countries, and its `stream_id` (or the number in its address) is not that of another one here; with several that are, they count for nothing, because then the other app is numbered some other way. A `stream_id` without a name is that row. A number with nothing
  beside it may be the number a channel has here, the one it has in the provider's list, or a row's: `sure` only when these are one channel. Everything else is `unsure`, with what it may be. `cards` have the number and the city or country: show them beside
  a sure one too, because several channels go by one name. The text is neither kept nor logged: a playlist holds the provider's login.

Locks and the PIN, in detail:

- A channel is locked by itself or with a group it is in. That holds for shared and kids' screens, for a kid anywhere, and for programs with a key; a grown-up on a screen of their own needs no PIN. What a kid may see at all is
  a rule of its own and the stronger one: a PIN does not widen it.
- **What a locked channel says.** `lock: "shut"` on cards, `GuideChannel` and `Scope`: name, number and logo are there, `on`, its row and its schedule are empty, it is in no answer that is about programs, and a game that is on
  locked channels alone is in none at all. Recordings and series of it are there as "Locked". The line, other screens and the house log say that something is on, and not what. `POST /api/play`, `/program`, recording and the like answer
  403 `locked`. With `lock: "open"` it is locked and open here now.
- **A lock outlives the lists.** A channel that is in no list for a day is as locked as before, and so are its recordings, its series and what of it was watched, yesterday's games among them. Two channels that the provider makes one keep what either
  had, and of one that becomes several each part is locked.
- **What else wants the hour of a recording** has no name for somebody who may not hear of it: `clash` is "Overlaps another recording". A question about a recording on a locked channel says "A recording starts at 8:00 PM" on every screen where that is
  shut, and in every message to a phone.
- **`POST /api/unlock`** with a grown-up's PIN opens it, for as long as the screen says (`LockRules.minutes`): 10 to 120 minutes, until the app starts again (-1), or for `key` alone for two minutes, long enough to begin (0,
  "always ask"). **What to give as `key`** is in the refusal: `{"error": {"code": "locked", "message": "...", "key": "r:12"}}`. With that the very same request is let through, whatever it was: playing, a program's page, recording, changing, keeping, stopping or
  deleting a recording, and everything about a series. It is the channel, game or recording that was pressed, and the channel for a series; the key of the channel is good for all of its recordings too. What plays goes on when the time is over: a jump
  (`/seek`), a reconnect (`replace` with `again`) and another quality of the same thing need no new PIN while the session is there, which it is for 30 seconds without a beat. Another person on the screen closes it. Read again what is on screen when `Locks.until` has passed.
- **`Boot.locks`** says it all for this screen. An app says `start=1` with the first boot after it began, and only then: that ends "until the app starts again", and where `LockRules.start` is set the answer is `state: "closed"`
  with nobody on the screen, and everything but `POST /api/unlock` with `what: "app"` is refused (403 `app_locked`).
- **The settings.** Where `LockRules.settings` is set, the routes marked S answer 403 `settings_locked` until `POST /api/unlock` with `what: "settings"`. The same answer comes on every screen where locked things are shut, for what
  would open them another way: taking a lock off, a new PIN, another trust for a screen, a grown-up more or a child made one, what a child sees, taking a person away, other countries, export and import. A lock can only be set while some grown-up has a PIN, and the last PIN cannot go while something is locked.
- Locking a channel that a shared screen is showing stops it there within a few seconds.

Series, in detail. A series is a wish for a show on a channel; the matching is `internal/keep/choose.go`, whose tests are the list of cases.

- **When.** `nights` are evenings, and an evening ends at five in the morning, by the household's clock and across its changes: 12:15 AM on Tuesday is
  Monday night. `at` counts from an hour before to an hour and a half after. With `names` as well, `either` makes the night or the name enough
  ("Mondays, or any night the guide names Jon Stewart"), which is the safe choice, because guides often leave the host out. Names may be a letter off.
- **What is new.** A mark in the guide decides, then the date it was first shown, then whether the same episode was on before, by its number, name, date or
  description. A number or a text that is there night after night tells nothing. Where the guide tells nothing at all, the first showing about the
  right hour is the new one. An episode that is here already is not recorded again. In doubt it is recorded.
- **`leftOut`** are the showings of the coming eight days that somebody might expect, each with its `why`: "A repeat from December 7", "The same episode
  again", "Recorded already, on December 7", "The guide doesn't mark it as new", "The guide doesn't name Jon Stewart", "Taken off the schedule".
  `POST /api/series/{id}/record` takes one in all the same, and the series leaves it alone from then on.
- **A guide that moves.** What is on the schedule follows its program, also while it is being recorded, where it can only become longer. It goes when the guide says that
  something else is on at that hour. What the guide is silent about stays, so one that reaches half a day after one that reached a week changes nothing.
  When there are no listings for the hour by three hours before it, a series with `at` goes by the clock and says so in `note`.
- **An episode that came to nothing** is recorded from its repeat, when there is one within a day and a half.
- **`wait`** says why nothing is coming. `coming` holds what runs and waits for the archive too.
- **`keep`.** Everybody who has begun an episode of a series follows it, and "watched" means by all of them. What somebody is watching, stopped in the middle of in the last two
  weeks, or marked with `PUT /api/recordings/{id}/keep` stays. `Recording.goes` says what will go and when. When it can't be told who has seen what,
  nothing is deleted.
- **`Recording.plan`** says in advance what happens when the line is in use at that hour, or when two recordings want it. A channel's archive makes `clash` go away.
- `POST /api/recordings` with `series` makes a series out of a program: every night, about that hour, new episodes.
- A recording begins where its program does: `Session.start` is there, the minutes before it are in front of it, and `Session.chapters` names the parts. `prev` and `next`
  are the other episodes; after the newest one comes the newest this person has not seen.

## Events

`GET /api/stream` sends named events; the names and their types are listed in [internal/api/types.go](../internal/api/types.go) above `Stage`.

- `hello` comes first on every connection. After a reconnect the web app takes it as the sign to ask again for whatever is on screen.
- A connection with `Last-Event-ID` gets what it missed, except what was sent to this screen while somebody else was on it.
- `ping` every 20 s. After 45 s of silence the app closes the connection and opens another.
- `line`, and every `prompt` that is still open, are sent again right after `hello`.
- `stage` belongs to a session id. The app keeps the ones for the session it is opening and drops the rest.

## App paths

`Row.more` and other links the server writes are paths inside the web app, without the base path. These are the ones that exist
([web/src/routes.ts](../web/src/routes.ts)):

| Path | Page |
|---|---|
| `/` | Home |
| `/guide/{scope}` | the guide; without a scope, My channels |
| `/events/{now,today,week,undated}` | Events |
| `/movies`, `/shows` | shelves |
| `/movies/all`, `/shows/all` | everything; the query is that of Browse (`?genre=crime&sort=rating`) |
| `/title/{key}` | a film or show |
| `/channel/{key}?at={start}` | one channel's days |
| `/search?q=` | Search |
| `/library/{tab}` | what a person keeps |
| `/settings/{section}` | Settings |
| `/pair?code=` | letting in a screen that shows a code |
| `/watch/{key}` | the player |

## Base path

`index.html` holds one `<base href="/" />`. The server rewrites that line to its base path; everything else in the web app is relative to it.
`/boot.js`, `/sw.js` and `/index.html` must not be cached by the browser (`Cache-Control: no-cache`); everything under `/assets/` is hashed and immutable.

## Beats

`Beat.played` and `Beat.drops` count since the last beat. The last beat of a page that goes away arrives as the body of `POST /api/play/{id}?end=1`, so the place
is saved with it.
