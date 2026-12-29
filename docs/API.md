# API routes

> Every route, in one table. Types are in [internal/api/types.go](../internal/api/types.go). All under the base path (default `/`).
> JSON unless noted. A list with nothing in it is `[]`, never `null`. Sentences for people are final: an app shows them as they are, and the times of day in
> them are by the clock of whoever reads them (`Prefs.clock24`), in the household's time zone. Everything except boot, setup, sign-in, pairing and the app's own download needs a signed-in screen; routes marked P need a chosen profile; A needs an adult; S needs an adult too, and
> a grown-up's PIN before where the screen asks for one at its settings (below, "Locks and the PIN"); T needs the key of another
> program as `Authorization: Bearer lamp_...` and takes nothing else ([INTEGRATIONS.md](INTEGRATIONS.md)).

**An app that is no browser** (the TV app, a script with the household password) has to do what a browser does by itself. Keep the cookie that sign-in sets and send it with every request. Call the server by a name it answers to: an address of the
house's own network, a name without a dot or ending in `.local`, `.lan`, `.home.arpa`, `.internal` or `.localhost`, or one of `TALLYLAMP_HOSTS` and `TALLYLAMP_PUBLIC_URL`, else 421 `unknown_host`. And on **every request that is not a GET**, sign-in
included, send `Origin` with the scheme, host and port being called (`Sec-Fetch-Site: same-origin` counts too), else 403 `cross_origin`, "That request came from another site, so it was refused."; with a body, `Content-Type: application/json`, else 415.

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
| POST `/api/profile` | SelectProfile | Boot; 403 `pin_needed` or `wrong_pin`; 429 `pin_locked` after five wrong ones on this screen, or ten on all the screens where that PIN was never right. A PIN that is sent is checked, also where none is needed and for who is there already: that is how an app asks for one by itself |
| POST, PUT, DELETE `/api/profiles[/{id}]` S | ProfileRequest; a PUT takes any part of it, what is left out stays | Profile |
| POST `/api/unlock` | Unlock | Locks; 403 `wrong_pin`, 429 `pin_locked`, counted like the tries at a profile; 409 `no_pin` when no grown-up has one |
| DELETE `/api/unlock` | what | Locks; what a PIN had opened here is closed again, with `what=settings` the settings alone |
| GET, PUT `/api/prefs` P | Prefs: on PUT any part of it, laid over what is kept; `press` if you like, a number that only grows on a device | Prefs; a field that a later `press` of the same screen set within the last minute is left as that one set it, whichever of the two arrived first |
| GET `/api/stream` | | server-sent events |
| GET `/api/home` P | | Home |
| GET `/api/scopes` P | | []Scope |
| GET `/api/guide` P | scope, offset, limit, from, hours, q, names, sort, favs, bare, all | GuideWindow |
| GET `/api/guide/place` P | channel or number; scope, from, hours, q, names, sort, favs, bare, all | GuidePlace: the row a channel is on in that list, for a jump; 404 when it is not in it |
| PUT `/api/scopes/{id}` P | ScopeChoice | 204; how this person sorts a list, the order they made by hand, and whether it is in their rail |
| GET, PUT `/api/groups` S | GroupRules; a field left out stays as it is | Groups: every list that is the house's, in its order |
| POST `/api/groups/preview` S | GroupRules | []GroupName: how the provider's groups would read |
| POST `/api/groups` S; PUT, DELETE `/api/groups/{id}` S | GroupChange; DELETE `?stamp=` | Group. DELETE takes a group of the house away, and gives any other its own name back and takes its lock off, also one the provider no longer has (`gone`) |
| GET `/api/guide/sync` P | scope, from, hours, sort, all, since | GuideSync: a whole list with its listings, gzipped; 304 when `since` still names it |
| GET `/api/channels/{key}` P | back (hours, 26 at most) | ChannelDetail; its schedule begins where the archive does, and with `back` that long before now, also where there is none |
| PUT, DELETE `/api/channels/{key}` S | ChannelChange, any part of it; `?undo=1` | ChannelsChanged; DELETE gives back everything the house changed about it |
| POST `/api/channels/edit` S | ChannelsChange: many channels, by keys or by a list of the guide, `except` some of it; `?undo=1` | ChannelsChanged |
| POST `/api/channels/undo/{id}` S | | ChannelsChanged: the channels that change wrote over have what they had; 410 `gone`, 409 `changed_since` ("Undo", below) |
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
| PUT, DELETE `/api/titles/{key}/copy` P | CopyChoice | 204; the copy this person wants, or ours again. A child who picks another movie gets 422 `may_be_another`, and nothing is kept |
| POST `/api/titles/{key}/fetch` P | {source?} | FilmStatus (bring it into the house; the key may be an episode) |
| DELETE `/api/titles/{key}/fetch` P | | 204 (stop bringing it in; what is here stays until the room is needed) |
| GET `/api/search` P | q, all; kind, offset, limit | Results; with `kind` one group of everything that matches, a page of it |
| GET `/api/titles/{key}/subtitles` P | (a film or an episode) | Subtitles: those the house keeps for it |
| POST `/api/titles/{key}/subtitles` A | SubtitleUpload, 7 MB at most | 201 Subtitle; 422 `no_subtitles`, 413 `too_big`, 409 `subtitles_full` |
| GET `/api/titles/{key}/subtitles/find` A | lang (two letters or `all`; the person's without), source (the copy that plays) | SubtitleOffers from OpenSubtitles; 409 `not_set_up`; see "Subtitles the house keeps" |
| POST `/api/titles/{key}/subtitles/find` A | SubtitleFetch | 201 Subtitle (200 when it is here already); 409 `search_again`, 429 `quota` |
| GET `/api/subtitles/{id}/text` P | | WebVTT, moved by its timing |
| PUT, DELETE `/api/subtitles/{id}` A | SubtitleEdit | Subtitle; 204 |
| GET `/api/services` S | | Services: OpenSubtitles and Trakt, without any secret |
| PUT, DELETE `/api/services/opensubtitles` S | SubtitleServiceEdit | Services; a new key or login is tried at once and `problem` says what the service said |
| PUT, DELETE `/api/services/trakt` S | TraktHouseEdit; a secret without a client ID is for the app there is | Services; another client ID, or DELETE, signs everybody out |
| GET `/api/trakt` A | | Trakt: the account of whoever is on the screen |
| PUT `/api/trakt` A; DELETE `/api/trakt` A | TraktEdit | Trakt; TraktGone: the token is taken back, both sides stay as they are |
| POST `/api/trakt/connect` A; DELETE `/api/trakt/connect` A | | Trakt with `code` to type at `code.url`; DELETE stops waiting |
| POST `/api/trakt/sync` A | | 202; tells and asks at once; 409 `not_connected` without an account |
| GET `/api/library` P | | Library |
| GET `/api/history` P | before, playable | History |
| DELETE `/api/history[/{id}]` P | | 204 |
| PUT, DELETE `/api/favorites/{key}` P | `?undo=1` | 204; with `?undo=1` Undoable ("Undo", below) |
| PUT `/api/favorites` P | {keys} (order) | 204 |
| PUT, DELETE `/api/watchlist/{key}` P | a film, a show, or a program as `{channel}@{start}`; `?undo=1` | 204; with `?undo=1` Undoable |
| DELETE `/api/watchlist` P | kind=films, shows, programs or all; `{keys}` for only those of them | WatchlistEmptied |
| POST `/api/watchlist/restore` P | kind | WatchlistEmptied: what was last emptied of that kind is back, for a day |
| POST `/api/watchlist/remove` P | WatchlistRemove: `titles`, `programs`, `reminders` | WatchlistRemoved: how many of each went, and `undo` |
| GET `/api/taste` P | | Taste: what the picks go by |
| PUT, DELETE `/api/taste/{key}` P | TasteChoice, for a film or a show; `?undo=1` | 204; "more" like it, or "less": it leaves the shelves, and so does some of what is like it. With `?undo=1`: Undoable |
| DELETE `/api/taste` P | | 204; forgets everything they said |
| PUT, DELETE `/api/seen/{key}` P | film, episode, season (`<show>/<n>`) or show; `?undo=1` | 204, or with `?undo=1` Undoable. It replaces the marks below the key; watched also clears the places there, as does DELETE on a season or a show, which starts it over |
| PUT `/api/seen` P | {keys, seen}; `?undo=1` | 204, or Undoable (many at once, such as every episode up to this one; with `?undo=1` all of them or none) |
| POST `/api/undo/{undo}` P | | 204: what that press wrote over is back; 410 `gone`, 409 `changed_since` ("Undo", below) |
| DELETE `/api/progress/{key}` P | | 204 (remove from Continue watching) |
| PUT, DELETE `/api/follows/{team}` P | DELETE with `?undo=1` | 204; with `?undo=1` Undoable |
| GET `/api/push` P | | PushState: whether this screen is told things while the app is closed, and the key to subscribe with |
| PUT `/api/push` A; DELETE `/api/push` A | PushRequest | 204 |
| GET, POST `/api/tokens` S; DELETE `/api/tokens/{id}` S | {name, scope} | []AccessToken; the new one with its secret, once. DELETE revokes at once and cannot be undone, so an app says before it what stops working |
| GET `/api/state` T | | HouseState, for other programs |
| POST `/api/do` T | Do | what the app's own route answers |
| GET `/api/reminders` P | | []Reminder |
| PUT, DELETE `/api/reminders/{key}` P | {channel, start, title, before, ifNone}; PUT with `?undo=1`. With `ifNone` only where there is none for the key | 204; PUT with `?undo=1` Undoable |
| GET, POST `/api/lists`; PUT, DELETE `/api/lists/{id}` P | {name, keys}; DELETE `?stamp=` | Scope |
| GET `/api/hidden` P | | Hidden: the channels and groups this person hid, with their names |
| PUT `/api/hidden` P | HideRequest | 204; many at once, 20,000 at most |
| PUT, DELETE `/api/hidden/{key}` P | channel, `group:<name>`, `scope:<id>` (a list that is there by itself), `films:<genre>`, `shows:<genre>` or `films:c-<collection>`; PUT with `?undo=1` | 204; PUT with `?undo=1` Undoable |
| GET, POST `/api/recordings`; PUT, DELETE `/api/recordings/{id}` A to delete | RecordRequest; in a PUT a `start` or `stop` of 0 and padding left out stay as they are; `padStart` and `padStop`: 0 is none, -1 the household's ("Extra minutes", below); DELETE `?stamp=` | Recording; the answer to POST and PUT has `say`, `warn` and `had` ("What a recording will do", below) |
| PUT `/api/recordings/{id}/goes` A | GoesRequest | Recording; 409 `series_governs` for days on an episode of a series |
| PUT `/api/recordings/{id}/keep` A | KeepRequest | Recording; one that is kept stays, however long its series keeps episodes |
| POST `/api/recordings/{id}/stop` A | | Recording: it ends now, by the server's clock, and `secs` says how much is kept; `missed` with none means nothing had come in and nothing is left |
| GET `/api/series` P | | []Series |
| POST `/api/series` A; PUT `/api/series/{id}` A | SeriesRule | Series, with `warn` when something of it has no room; 409 `exists` when that show is recorded from that channel already |
| POST `/api/series/try` A | SeriesRule | SeriesTry: what that rule would record and leave out |
| GET `/api/series/find` P | q | SeriesFind: shows by that name in the guide |
| POST `/api/series/{id}/record` A | SeriesRecord | Recording: a showing the series left out, with `say` and `warn` |
| DELETE `/api/series/{id}` A | `?stamp=` | 204 (ends a series; what was recorded stays) |
| POST `/api/play` P | PlayRequest | Session, or 409 Conflict |
| POST `/api/play/{id}/beat` P | Beat | BeatReply; `stopped` says who ended a session that is over, and then it is not to be opened again unasked |
| POST `/api/play/{id}/seek` P | {start} live moment outside the current window | Session; what a PIN opened goes on, also when its time is over |
| DELETE `/api/play/{id}` P | also accepts POST with `?end=1` for sendBeacon. The id can be the `ask` of the play or seek request, for a screen that never heard the answer | 204 |
| GET `/api/line` P | | Line. With no screen open the engine is asked first, for up to 2 s, when the last look is older than 6 s. While something is recorded, `recording` is its booking as this person may hear of it: screens call it by `card.title`, say it ends at `until` (on their own clock), and `part` names the program it keeps only a part of |
| GET `/api/play/{id}/beside` P | | Beside: what can stand next to what plays on this screen, in rows of cards, or `full` with why nothing more can |
| PUT `/api/private` P | {on} this screen watches privately until it is turned off | 204; 403 `kid_screen`. On is for adults (403 `adult_needed`), off for whoever is on the screen |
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
| POST `/api/screens/{id}/logs` | ScreenLogRequest | 201 ScreenLog; a screen its own only (403 `other_screen`), 413 `too_big` over 2 MB |
| GET `/api/logs` S | | []ScreenLog; also where locked things are shut it asks for the PIN |
| GET `/api/logs/{id}` S; DELETE `/api/logs/{id}` S | | the text, as a download; 204 |
| GET, PUT `/api/house` S | House; a field left out stays as it is | House |
| POST `/api/house/refresh` S | | 202 |
| POST `/api/house/password` S | PasswordChange | PasswordChanged; `signOut` ends every other screen's sign-in and takes all keys back; 401 `bad_password`, and a wait after five wrong ones |
| POST `/api/house/device` A | DeviceAnswer | 204; what another app's device is called, or that nobody wants to say |
| GET, POST `/api/guides` S; PUT, DELETE `/api/guides/{id}` S | GuideRequest | Guides: the program guides beside the provider's own, and the public ones on offer |
| POST `/api/guides/{id}/check` S | | Guides; its server is asked now, at most every 10 minutes |
| POST `/api/bring/match` S | BringRequest | BringMatch: what the favorites of another app are here; nothing is saved |
| PUT `/api/bring` S | Brought | 204; adds them to what somebody has |
| GET `/api/export` S | | what people decided, as a JSON file; no passwords, engine logins or keys. Of a screen it has the settings its app keeps there, and nothing that belongs to its sign-in: whose it is, whether it comes first, what it watched last |
| POST `/api/import` S | such a file | 204; replaces people and everything they saved, and leaves this server's logins, keys and devices alone (the API keys, push subscriptions and wrong PINs of a profile that the file still has stay, the wrong PINs only while its PIN is the same), but for the settings their apps keep, when the file has any. It counts at once: what plays ends without writing its place, a `/api/play` that is still being answered ends in 410 `superseded`, and every screen asks who is watching. 409 `recording` while something is being recorded, and nothing changed ([INSTALL.md](INSTALL.md), "Restoring a backup") |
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
- A film plays on from a screen's memory while the server cannot be reached, and by the time it can the session is over. A beat for such a session counts only for its `act`, unless it has
  `late`: how many seconds ago it was taken, more than 0. Then it also counts when nobody did anything, `ago` says when somebody last did something about the place on that screen, answered or not, and the
  server sorts it in by both: what was heard from that screen later, or done elsewhere since, stays. A screen that keeps such a beat until it was answered, also over a crash, loses no place. It has to say it before
  it asks for the same title again, and never after somebody else was chosen on that screen: a beat counts for whoever is there when it arrives.
- `Session.before` and `TitlePage.before` are where this person was before their place was moved a long way. `Session.nextNote` names episodes the library lacks.
- A beat with `ok: false` means the session is over. Asking for media keeps a session alive too, so a browser that throttles timers does not lose it.
- A prompt whose `deadline` has passed is to be taken away. When an option with `play` is chosen, or is the default at the deadline, the app plays it.
- Live and catch-up count in unix time: `Beat.pos`, `Session.credits` and `Target.start`. A catch-up session has a `duration`, ends with its program
  (the playlist is then complete, and the player gets an ordinary `ended`), and its `next` is the program that followed. Seeking to a moment that is in the playlist is
  the player's own business; for one that is not here yet, POST `seek`, which answers with a new session.
- `LiveInfo.ends` is set while something from the past is replayed: where it is over. A moment between `edge` and `ends` is still coming in; wait for it, or POST `seek`.
- `LiveInfo.now` is set while a program that is still on is played from the provider's archive ("Start over" on a channel somebody has just come to). `edge` is then how far the archive has been brought in, never the present: that is `now`,
  and how far behind somebody is counts from it. The archive has a moment a minute or two after it was on air, so the newest picture is not in this session. To be live, play the channel without a `start`. Whoever comes to the end of what
  the archive has, less than some three minutes behind, does the same.
- A replay can begin later than the `start` that was asked for: the disk may be short of up to a minute of the beginning, and what is offered plays all the same. `LiveInfo.windowStart`, and `Session.start` counted back from
  `edge`, say where it really begins; go by them and not by what was asked. Where the channel's archive has the moment and more than 10 s of it are missing on the disk, the archive is asked, and the disk stands in while the line is in use.
- `Beat.chose` says once which sound or subtitle language somebody picked. It comes back as `Session.choice` for every episode of that show, or for that
  film or channel.
- "Still watching?" is asked when nobody has touched the player for `Prefs.stillHours` (1 to 8, 0 never; 4 unless somebody chose), or for
  `PlayRequest.still` when the screen has a choice of its own, which the app keeps in its settings and sends with every play. What starts by itself
  (`PlayRequest.again`: the next episode, a reconnect) carries the count on from the session it replaces; a press starts it anew.
- A screen names the session it opens something in place of in `PlayRequest.replace`. A session of the same screen that a play ends without naming it was another tab's, and is told so in `stopped`.
- `Beat.seq` begins at 1 with each session. A beat that was overtaken by a later one changes nothing.
- When another app, or a screen that always comes first, took the line, `stopped` has `options`: "join" (watch it too) and, for adults, "switch" (take it back, in two presses when it has `confirm`). Send the option's `id` as `choice` with
  its `target`. `title` never repeats that the place is saved; `saved` says it.
- `Stopped.lost` is set when nobody ended it: the provider stopped sending. A screen may look by itself whether it is back, with `PlayRequest.again`, while somebody is there and `GET /api/line` says that the line is free. The TV app does so
  after 6 s and then ever more rarely, and also for a channel that did not come at all.
- `Stage.at` is the moment an archive is wound on to. `say` has it by the clock of the house; a screen that writes its times itself says it as it says all others.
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
  discontinuity for it. That takes ffmpeg; without it, and for a track in DTS or Opus, there is silence instead. `BeatReply.sound` says which track is heard at `Beat.pos`. No track ever has the
  number 1, so `sound=1` is the main sound alone, whichever that is and before anything is known about the channel.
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
- To somebody who is too young for a program it is "Adults only", without a description, and it is in no search. `POST /api/play` then answers 403 with
  a sentence that says when there is something for them.
- `/api/tune`: the exact number first, then the household's own stations known by it ("7" is WSVN 7), then numbers that begin with the digits.
- `/api/events`: a day ends at five in the morning. Followed teams come first, then what is on, then by the half hour. Studio shows are the sport `shows`.
- A game with `record` has `recordState` too: `scheduled`, `recording`, `waiting` (nothing of it is being recorded yet) or `conflict` (it lost its time to another recording). A screen, the TV app too, marks the game from
  `recordState` and not from `record` alone, in the words "Will be recorded", "Recording", "Waiting to record" and "Recording conflict". A `Recording` is read the same way: `state` `waiting`, or `recording` without `since`, is
  waiting; else one with `clash` is a conflict.
- A running `Recording` has `until`, when the recorder lets go of the channel: its extra minutes are in it, as far as another recording leaves them. A screen says that wherever a time stands beside the recording's name, never
  the end of the program on the channel. `part` is that program's title while the recording keeps only a part of it: it is then said to be a part.
- A place in a recording takes the recording's real length once it is over (also when it was stopped or broke off), and at every start of the server: what is past the end by then counts as watched.
- `/api/browse/*`: `genre=adult` is the only way to titles for adults, and only for adults. `new` weighs arrival, release and renown; an import does not make
  everything new.
- `Prefs.follow` decides what the walls, the shelves, the picks and the search leave out: `read` (the default) what is neither spoken in the person's languages nor has subtitles in them, `spoken` also what
  only has subtitles, `all` nothing: walls then have every language, and only the shelves keep to copies labelled with theirs. What has no copy labelled with one of their languages is held back by its label. What nobody knows about stays, and so does what the person saved,
  watched or marked. A film that was made in another language and whose label promises nothing stays too, because every third of them has English after all, but it is on no shelf until its file was read. The page of a title is always there. `held` in `/api/browse/*` counts what the wall left out; `lang=any` has it, and so has a language by its name, which means copies labelled with it and what
  was made in it. The search counts it in `hidden`, and `all=1` has it.
- `Card.speech` is the language that is spoken in a film or show when it is not one of theirs ("Korean"); dubbed ones have none. `TitlePage.speech` is a sentence: "Korean with English subtitles", "Japanese, dubbed
  in English", "Turkish. No English audio or subtitles", "Thai. It's not known whether it has English audio or subtitles".
- Channels in a language that is not theirs are in none of the scopes of the lineup, genres and countries, unless `follow` is `all`. Favorites, their own lists and the provider's groups keep them, and the scope
  `other-languages` lists them; `/api/scopes` names it when there is something in it. `Channel.lang` is empty when nobody can say, and such a channel stays where it is.
- `on` in `/api/titles/{key}` is what the screen can do, words joined by dots: `mse`, `hls`, `hevc`, `hevc10`, `av1`, `ac3`, `eac3`, `hdr`, `maps` (no HDR, but it fits HDR to itself), `dv`, `c6` (channels of sound),
  `h2160` (lines it shows), `t2160` (lines it decodes). Without it the answer is for a screen that plays H.264 and AAC in stereo. `copies` come in the order they would play, all of it in words the page shows as they
  are; `facts` are the numbers behind them. While `looking` is set, more of it is being asked for.
- `uhd`, `hdr`, `surround` and `subs` in `/api/browse/*` go by what is in the file, in a copy the person understands. 4K and subtitles count as labelled until it is known. `of` and `known` say how far that has come.
- `/api/search` takes "4k", "hdr" and "5.1" out of the question and leaves only films and shows that have it.
- A `Conflict` about a movie or the provider, and not about who has the connection, has no `id`, and its `holder` has a `state` and nothing else: it names nobody, and it stays as it is when somebody else starts, stops or changes channels.
- A `Conflict` with options `copy-1`, `copy-2` and so on says that no copy meant for this person gave a picture, or that those that did are in another language than their labels say (then without `again`), and offers others, each with its own `target`. A `source` from before the lists were read again is still understood.
- **The right movie.** A provider lists other movies under a movie's name, so the lengths are compared: the provider's for each version, the one in the file's header once it was opened (under 1 minute or over 5 hours counts as unknown), and the movie's own from the table that comes with Tallylamp. The movie runs what the table says, unless two or more versions agree, are more than any others and are not far from it: then what they run. A version that runs more than a little longer or shorter has `odd` set and `here` begins with the sentence about it; it plays after those that fit. One that is over 1.35 times or under 0.7 times the length is never `best`, is not tried, not after another one failed, and not fetched ahead (`POST /api/titles/{key}/fetch` answers 422 `may_be_another`) unless the person picked it. When nothing else is there in a language they understand, `POST /api/play` answers a `Conflict` "This may be another movie" with the option `anyway`: sending it back with its `target` plays that version and keeps it as the one they picked. A child never gets such a version: the answer has no `anyway`, and with its `source`, or where nothing else is left, it is 422 `may_be_another` ("This may be another movie. An adult can play it."), so asking again brings nothing. `PUT /api/titles/{key}/copy` answers the same when a child picks one, and one that was picked for them before does not count. `title.runtimeMin` of a movie's page is the length the movie should run. A play without a `source` asks the provider for the lengths that are missing (records, never a stream) and waits at most 2 seconds; an engine that joins the copies it is asked about is not asked, and the header is checked as the file is opened. A place that was kept in a version of a far different length is not gone on from: each length of a movie keeps its own place, and pages and the player use the one of the version that would play. In a session's `variants` a version with `odd` set has no `line` and no `size`, so that the sentence is what stands beside it. `line` of a movie's page is that sentence when its first version has `odd` set and plays as it is. Shows are not compared.
- `CopyLine.labelled` is set when the name of a copy promises another language than the one that is spoken in it; `lang` is what is spoken.
- `CopyLine.theater` is set for a copy that a camera in a movie theater made. A screen marks it by this field, never by the words of `label`.
- `House.source.files` says where the details of files come from: `provider`, `refused`, `silent` or `unasked` (the provider's own login is set, and this is what the last answers to it were), `one` (one copy of a movie), `key` (the same, the engine's key is missing) or `engine`.
- `/api/titles/{key}` answers at once. With `pending` the engine has been asked, and the `title` event says when to ask again, also when it told nothing.
- `/api/search?kind=channels`, `films` or `shows` with `offset` and `limit` (60 when left out, 200 at most) answers one group of that id with every hit, in the order the search has them; `total` counts them all. `q` and `all` as before.
- The group `past` ("Earlier") holds programs that have been on and can still be played: from a channel's archive or the disk (`card.play` has `start` and `stop`), and first of all recordings whose name fits (`kind` "recording"). It has no pages, 12 cards at most.
- `/api/search`: the group with the best answer comes first. `people` holds the titles of the best matching person, not people.
- A `Card.progress` is there only when there is a place to go on from; the app does not judge it again.
- `DELETE /api/progress/{key}` on an episode also stops offering the show's next one until more of it is watched.
- `Prefs.homeRows` orders the rows of Home by id; `-tonight` takes one away; rows not named follow in the usual order. Row ids: `favorites`, `continue`, `on-for-you`, `tonight`,
  `in-house`, `picked`, `new-films`, `new-episodes`, `watchlist`, `new-shows`, `because`, `because-2`, `genre-<slug>`.
- The row `on-for-you` has cards of kind `event` and `program`, in the shape `event`. All have `why`. The `key` of a program is that of its channel, and there may be two programs of one channel: tell them apart by `key` and `starts`.
  `play` is there when it is on. When `play` has `start` and `stop`, pressing it starts the program over, and `why` begins with "From the beginning." A game in this row is not in `tonight`.
  `ends` is when the card is over (events and programs): a screen keeps a card a newer answer leaves out until then. `about` on a program is the key of the film or show that is on, where the server knows it: what was said of
  that title is said of the card.
- `Catalog.details` in `/api/boot` is how the job that learns about titles while nobody watches is doing (`House.details` turns it off).
- `House.expires` (read only) is when the subscription ends, by the provider's own account: with `TALLYLAMP_PROVIDER_USERNAME` behind Dispatcharr,
  whose own logins say "90 days from now", or a panel's own login otherwise. Left out while nothing is said. Grown-ups get a `notice` two weeks and again
  three days before it, once on each of their screens, and once on closed ones that are told things (`/api/push`).
- `House.connections` (read only) is how many connections the provider's own login says the subscription allows, known where `expires` is. Dispatcharr's answer for its own logins is made up, so without the provider's login it is left out.
- `House.ear` (read only) says in a sentence why the server cannot listen at night to films whose files name no language; empty when it can. What it found is in a copy's `facts.ear`: `heard` (a language), `sure`
  (often enough to count: twice for a language of the household, at three of four places for another), `shown` (subtitles burned into the picture), `text` (other words there).
- Actions named `cancel-record` and `cancel-remind` carry the key to delete in `target.key`.
- A recording **covers** a program when it keeps all of it: at most five minutes are missing in all, and never more than a tenth of the program. One that was asked for as that very program (`ofProgram`, with its name and its end) covers it
  also when it began late, and one asked for a game always covers that game. Hours somebody chose are no program's, whatever the booking is called: `ofProgram` is set by the server, on what was asked for as what is on now or for the
  program's own hours, and on what a series books. Of the program's own hours, a booking under another name keeps all of it and is somebody's own: its `cancel-record` action names it like that of any other. A program that only a part of is booked keeps its `record` action, and each such booking is a `cancel-record` action of its own, whose `label` names it
  ("Cancel “Last fifteen minutes”") with its times as the `note`. A game is `record` only when it is covered. `POST /api/recordings` for a whole program of which a part is booked records the whole program too; both come from one connection. A game on several channels is recorded on the one that already has something booked at those hours, for the same reason, unless another of them is being watched just then.

What a household changes, in detail. It is kept by the key of a channel and laid over what the lists say ([ARCHITECTURE.md](../ARCHITECTURE.md), "What the house changes").

| For the whole house | For one person |
|---|---|
| a channel's name, number, logo, guide offset, guide, lock (`/api/channels`) | favorites and own lists (`/api/favorites`, `/api/lists`) |
| groups of the house and their channels (`/api/groups`, scopes `house:<id>`) | hidden channels, groups, built-in lists and genres (`/api/hidden`) |
| names, order and locks of all groups (`/api/groups`) | the order of the groups they see (`Prefs.groupsBy`, `Prefs.groups`) |
| whose numbers channels have (`House.numbers`) | how each list is sorted, also by hand (`/api/scopes/{id}`), favorites first (`Prefs.favsFirst`) |

- **One route.** `PUT /api/channels/{key}` takes any part: `{"name": "News One", "shift": -30}`. What is left out stays, an empty name or logo and a 0 are the lists' own again. `POST /api/channels/edit` does the
  same for many: `keys`, or `where` for a list as the guide has it for whoever asks, with `into` and `outOf` for groups of the house, own lists and `fav`, and `reset`. `except` leaves channels of `where` out: all of the list but these. `try` only counts, and says in `excepted` how many of `except` the list has. A `number` there is
  that of the first, and the others count on. It is all or nothing: an answer that is an error has changed nothing. `where.q` looks at names, call signs, networks, cities and numbers, never at what is on, or it would be other channels by the time
  somebody has read the list and pressed: show that list with `names=1`.
- **Numbers.** An own number wins. The channel that had it by itself gets the one that has become free, everybody else keeps theirs, and `say` and `moved` tell it. An own number that another channel is given is
  gone from the first. Where the provider has one number twice, the others that have it get the next one that is free. `/api/tune` and `sort=numbers` go by them at once.
- **Logos.** `logo` is `none`, the key of another channel (what that one has in the lists), or an address: the server fetches it once, makes it small, keeps it in its database,
  and never asks there again. The address is one a grown-up typed, so it may be inside the house, as that of a guide may: a picture on the own NAS works. Nothing else inside is reached by it, not after a redirect either. `ChannelEdit.logo` then says `own`.
- **`shift`** is in minutes and comes on top of the shift that was found out (`ChannelGuide.shift`). `bare=1` in `/api/guide` lists the channels without any listings.
- **Groups.** `GroupRules.clean` words the provider's names ("USA | SPORTS HD" is "Sports HD"), `strip` takes other beginnings away; two that would read alike keep what tells them apart. `/api/groups/preview` shows
  it before. A name given by hand wins. `Scope.was` and `Group.was` have the original, and `Scope.place` is where the provider has a group in its own list, for a screen that keeps an order of its own. `Scope.adult` marks the provider's groups that are mostly for adults, for a client that shows them only when asked. The
  provider's groups keep their channels: copy them to a group of the house. When the provider words a group another way, its name here and its lock go along: it is known by its channels. When it cannot be told which group it is
  now, `Groups` still has it, with `gone`: its lock is on each of the `count` channels of it that are in other groups by then, and DELETE (or `locked: false`) takes it off.
- **`sort`** left out of `/api/guide` is what this person chose for that list. `hand` is the order they made: what is new stands behind it. `favs=first`, `only` or `mixed` says it for one question.
  The scope `recent` has the channels they watched last. `Prefs.watchedFrom` starts the count for `watched` over. Nothing is deleted, so Undo is writing the former
  value back, 0 as `0`: what a PUT leaves out stays as it is.
- **Events.** Every change of the house is `changed` with `what: "channels"`, to all screens: names, numbers, logos, locks and lists are to be read again, and with them recordings, series, reminders, history, games and searches: hardly an answer has no channel in it. What is one person's comes as before (`hidden`, `lists`,
  `favorites`), and as `channels` for the order of their groups and lists. `GuideWindow.version` changes with all of it. A search finds a channel by its new name a few seconds later, and always by the old one.
- **Bringing over.** `POST /api/bring/match` takes names or the provider's numbers one a line, an M3U playlist (every `group-title` is a list, one called favorites is that), or JSON: names, numbers, or objects with
  `name`, `stream_id`, `tvg_id`, in lists called `favorites`, `hidden`, `hidden_groups` or anything else. A row is `sure` when it is the name of a row in the lists, or when one channel alone goes by it in the household's
  countries, and its `stream_id` (or the number in its address) is not that of another one here; with several that are, they count for nothing, because then the other app is numbered some other way. A `stream_id` without a name is that row. A number with nothing
  beside it may be the number a channel has here, the one it has in the provider's list, or a row's: `sure` only when these are one channel. Everything else is `unsure`, with what it may be. `cards` have the number and the city or country: show them beside
  a sure one too, because several channels go by one name. The text is neither kept nor logged: a playlist holds the provider's login.

A deletion that says what it deletes. An app that sends a deletion a while after the press (while it offers Undo) must not take away what somebody changed in that while. A recording, a series, a person's own list
(everywhere it is listed: `/api/lists`, `/api/scopes`, `/api/library`, also an empty one) and a group of the house carry a `stamp`: a short word for what a person can change of it. Send it back as `?stamp=` with
the DELETE. The server compares and deletes in one step, and when the stamps differ it deletes nothing and answers 409 `changed` with a sentence to show. Read the thing again: it has its new stamp. So has the answer to a write of the thing: an app that deletes right after it changed something uses that one.

An app's own change does not have to be answered first. Send each write of such a thing with a name of its own (`?press=`, up to 32 characters, never used twice) and the DELETE with the names of the writes that went before the press (`&after=a.b`):
what those made of the thing is not held against it, also when the DELETE is sent while they are still on their way, as from a page that is being left. The latest change of the thing has to be one of the named writes: somebody else's since keeps it, also one that undid yours and made it again. The server remembers the last few hundred named writes.

- A recording: its start and end, padding, priority, protection, time to go and the series it is part of. So "Stop and keep" changes it, so does "Record series" on a program that was booked by itself, and so does a guide that moves a program; that it begins, grows and ends does not.
- A series: its rule. A list or a group: its name, its channels and their order, and a group's lock.
- Without `stamp` the deletion is as it always was, for apps and scripts that send none.

Undo, in detail. A mark on a show clears the marks and places of every episode under it, which no app could list and write again, and a favorite that is put back would go to the end of the list. So the server keeps what a press wrote over:

- Ask with `?undo=1` and the answer is `{"undo": "<id>"}` in place of 204: `PUT` and `DELETE /api/seen/{key}`, `PUT /api/seen`, `PUT` and `DELETE` on a favorite, a watchlist entry (a film, a show or a program) or a verdict, `PUT` on something hidden or a reminder, and `DELETE` on a followed team.
  Without it nothing changes, so an app that knows nothing of this is answered as it always was.
- A `PUT` that changed nothing, because it was there already (or the verdict was that one), answers with an empty `undo`: an app says what it says, with no Undo, so that no Undo takes away what an earlier press or another device put there.
- `POST /api/undo/{id}` gives it all back in one step: every mark, place and former place under what was marked, or the entry with the position and date it had. What has been written again since stays as it is (somebody is further
  into an episode by now). When the very thing that was pressed has been marked again since, nothing is written: 409 `changed_since`.
- An id works once, for the profile that pressed, for 10 minutes; a restart of the server forgets them: 410 `gone`. The last 20 of a profile are kept.
- Send a press that asks for an id once, without retrying it by itself: sent twice, the second one's "what was there before" is the first one's doing.
- What an app offers to undo it offers after the answer, never before: a refused press has changed nothing.
- **A set off the Watchlist page.** `POST /api/watchlist/remove` takes exactly what is named, in one step: `titles` by `Card.key`, `programs` by `SavedProgram.key`, `reminders` by `Reminder.key`. A saved
  program and a reminder of one broadcast have the same key and are two things, so each goes in its own list. What is not there is not counted. `undo` is for `POST /api/undo/{id}`: it brings back what this removal
  took and nothing else, and leaves what has been saved or set again since. It is empty when nothing went.
- **Changes to channels.** `?undo=1` on `PUT` and `DELETE /api/channels/{key}` and on `POST /api/channels/edit` adds `undo` to ChannelsChanged, when the change left something to give back. No reading is needed
  before the change. `POST /api/channels/undo/{id}` gives each channel that this change really changed what it had: name, number, logo (an own picture too), listing times, lock, where its listings come from, and
  its places in household groups, the person's own lists, favorites and hidden channels. A channel that joined a group later, or was changed again since, stays as it is; a number that another channel was given since
  stays with that one. It asks what the change asked (settings, and the PIN where a lock is in it), answers `count` channels with `say` and `moved` as a change does, and 409 `changed_since` when nothing was left to give
  back. An id works once, for the profile that made the change, for a day; a restart of the server forgets it: 410 `gone`. The last 20 of a profile are kept.

Extra minutes. `padStart` and `padStop` of a RecordRequest and of a SeriesRule are minutes to start early and end late. 0 is none, and is sent as 0. -1 is "Default": the household's minutes as they are now
(`House.padStart`, `House.padStop`), for a new recording and in a PUT alike; in a series rule that includes the 10 minutes more at night. Left out they mean what they always did: a new recording or rule gets the
household's, a `PUT /api/recordings/{id}` leaves the recording's, and a `PUT /api/series/{id}` gives the household's.

A recording by hand that nobody names is called after its channel, without an hour: send the channel's name as `title`. Every screen says its hours beside it, and the sentences of the server add them ("Marigold at 6:15 PM will be recorded."). Its name says no show, so it is followed only by one of the same hour, and a series takes it for one of its own only when the hours are the very same.

What a recording will do. `POST /api/recordings`, `PUT /api/recordings/{id}` and `POST /api/series/{id}/record` answer with `say`, a sentence or three of what will really happen, as the recorder decides it: it will be recorded, or is being recorded until a time; something
else has that hour and which one has priority; it is saved from catch-up later; something is streaming now, so it isn't being recorded yet. An app shows it as it is, in place of a sentence of its own. `warn` is set when it is not simply
what was asked for. `had` says that it was there before this press, so there is nothing to undo. `POST` and `PUT /api/series` answer with the rule in `say`, `wait` when nothing is on the schedule, and `warn` when something of it has no room.

Times in sentences. A sentence of the server that names a time of day names it on the household's clock (`Boot.zone`), as this person writes times. A screen that stands in another time zone would then say two hours for one recording,
so such a sentence has a twin, named after it, that keeps the moment instead: the unix seconds between two U+001F marks, for the app to write on its own clock. `Recording.clashTimed`, `planTimed`, `noteTimed`, `sayTimed`; `Series.waitTimed`,
`warnTimed` (which names the day as a moment too) and `SeriesShowing.whyTimed`; `SeriesTry.waitTimed`; `Conflict.titleTimed`; `Prompt.titleTimed` and `PromptOption.labelTimed`; `Card.subTimed` (the hours of a stretch in `Beside`). A twin is there only when its sentence names a time; an app
that knows none shows the sentence itself, as it always did. The hours and days of a series rule are not moments: they are `SeriesRule.at` and `nights`, in `Boot.zone`, and an app in another zone converts them and writes the rule itself.

Locks and the PIN, in detail:

- A channel is locked by itself or with a group it is in. That holds for shared and kids' screens, for a kid anywhere, and for programs with a key; a grown-up on a screen of their own needs no PIN. What a kid may see at all is
  a rule of its own and the stronger one: a PIN does not widen it.
- **What a locked channel says.** `lock: "shut"` on cards, `GuideChannel` and `Scope`: name, number and logo are there, `on`, its row and its schedule are empty, it is in no answer that is about programs, and a game that is on
  locked channels alone is in none at all. Recordings and series of it are there as "Locked". The line, other screens and the house log say that something is on, and not what. `POST /api/play`, `/program`, recording and the like answer
  403 `locked`. With `lock: "open"` it is locked and open here now: cards, `EventCard` and `GuideChannel` carry it for whatever is of a
  locked channel, so that a screen knows what to take away when the PIN's time is over.
- **A lock outlives the lists.** A channel that is in no list for a day is as locked as before, and so are its recordings, its series and what of it was watched, yesterday's games among them. Two channels that the provider makes one keep what either
  had, and of one that becomes several each part is locked.
- **What else wants the hour of a recording** has no name for somebody who may not hear of it: `clash` is "Overlaps another recording". A question about a recording on a locked channel says "A recording starts at 8:00 PM" on every screen where that is
  shut, and in every message to a phone.
- **`POST /api/unlock`** with a grown-up's PIN opens it, for as long as the screen says (`LockRules.minutes`): 10 to 120 minutes, until the app starts again (-1), or for `key` alone for two minutes, long enough to begin (0,
  "always ask"), and no longer than until the screen plays something else that is not beside it: then `changed` says "locks" to it. **What to give as `key`** is in the refusal: `{"error": {"code": "locked", "message": "...", "key": "r:12"}}`. With that the very same request is let through, whatever it was: playing, a program's page, recording, changing, keeping, stopping or
  deleting a recording, and everything about a series. It is the channel, game or recording that was pressed, and the channel for a series; the key of the channel is good for all of its recordings too. What plays goes on when the time is over: a jump
  (`/seek`), a reconnect (`replace` with `again`) and another quality of the same thing need no new PIN while the session is there, which it is for 30 seconds without a beat; and for as long the lists on that screen name what is on there (`lock: "open"`). Another person on the screen closes it. Read again what is on screen when `Locks.until` has passed, and `Locks.keyUntil`, which says the same of the one thing that was opened where the screen asks every time. Shut it by the clock first: the server may be slow to answer.
- **`Boot.locks`** says it all for this screen. An app says `start=1` with the first boot after it began, and only then: that ends "until the app starts again", and where `LockRules.start` is set the answer is `state: "closed"`
  with nobody on the screen, and everything but `POST /api/unlock` with `what: "app"` is refused (403 `app_locked`).
- **The settings.** Where `LockRules.settings` is set, the routes marked S answer 403 `settings_locked` until `POST /api/unlock` with `what: "settings"`. `Boot.locks.until` says when the channels a PIN opened lock again and `doorUntil` when the settings do: each has its own time, and an app shows it beside Lock now. The same answer comes on every screen where locked things are shut, for what
  would open them another way: taking a lock off, a new PIN, another trust for a screen, a grown-up more or a child made one, what a child sees, taking a person away, other countries, export and import. A lock can only be set while some grown-up has a PIN, and the last PIN cannot go while something is locked.
- Locking a channel that a shared screen is showing stops it there within a few seconds.

My list, history and recordings, in detail:

- **A program on the list.** `PUT /api/watchlist/{channel}@{start}` with the channel's key and the program's start, as `Card.starts` and `ProgramDetail.program.s` have them; no body. 404 when the guide has no such program (or not for this
  person), 403 `locked` with the channel's key, 409 `over` when it was on and nothing can play it, 409 `list_full` at 500. `DELETE` takes it off. `ProgramDetail.saved` and `savable` say which of the two buttons to
  show, `Card.listed` marks a saved program in search and elsewhere, and `GET /api/library` has them all as `programs` (SavedProgram), beside `watchlist`, which stays films and shows. `state` is worked out at every
  reading; `card.play` is what to send to `POST /api/play`. One that nothing can play leaves the list after seven days (`goes` says when). A `changed` event with `what: "watchlist"` says to read again.
- **Emptying.** `DELETE /api/watchlist?kind=` is one press for a whole kind. For the Undo, `POST /api/watchlist/restore?kind=` with the same word puts back what that press took, for a day; a second emptying of the
  same kind replaces what can be put back, and an emptying that found nothing does not. An app that knows what its line counted sends exactly that to `POST /api/watchlist/remove` instead ("Undo", above).
- **History without what is gone.** `playable=1` (or `Prefs.historyPlayable`) leaves out entries with nothing to play: a channel's sitting stays when a recording holds the program that was on in its middle, or the
  channel's archive or what is on the disk still reaches it; a film or show stays while the lists have it or it is in the house; a game on its day, then as its channel; a recording while it is here. Pages stay
  full. Every entry that can be had again says so: `then` is the program a channel showed, `replay` plays it (without it, `card.play` is what it was before: the channel live).
- **A recording's age** is what keeps it from a child. What the guide says counts as soon as any of it can be played, and each new guide is held against everything that is recorded or being recorded, the minutes in front and behind included: a rating that comes later raises the age, and nothing lowers it.
- **Single recordings can go by themselves.** `House.recordDays` for all of them (0, the default: never), `PUT /api/recordings/{id}/goes` `{days}` for one (0 as the house, -1 never). The days count from the end of
  the recording, or from the choice when that was later, so nothing goes the moment somebody chooses. Never: an episode of a series (its `keep` rules), one marked to keep, one somebody is in the middle of (for as
  long as it is in Continue watching), one on a screen, and nothing within a day of being watched to its end. `Recording.goes` says when ("Deletes on January 9"), `goAfter` what was chosen for this one. When it
  cannot be told who has seen what, nothing is deleted.

A screen's log (`/api/screens/{id}/logs`): the app sends what it wrote down about itself, with its own screen id from `Boot.screen.id`. The server takes addresses, host names, mail and network addresses, logins,
`Authorization` and cookie lines, media and stream paths and long tokens out before storing it, and the engine's and provider's own logins by their value. It keeps the last 256 KB of each log, four logs a screen,
for 30 days; they are in no export and are sent nowhere. The server cannot know what a line of a log names, so an app writes nothing into its log about what it plays privately.

Series, in detail. A series is a wish for a show on a channel; the matching is `internal/keep/choose.go`, whose tests are the list of cases.

- **When.** `nights` are evenings, and an evening ends at five in the morning, by the household's clock and across its changes: 12:15 AM on Tuesday is
  Monday night. `at` counts from an hour before to an hour and a half after. With `names` as well, `either` makes the night or the name enough
  ("Mondays, or any night the guide names Jon Stewart"), which is the safe choice, because guides often leave the host out. Names may be a letter off.
- **What is new.** A mark in the guide decides, then the date it was first shown, then whether the same episode was on before, by its number, name, date or
  description. A number or a text that is there night after night tells nothing. Where the guide tells nothing at all, the first showing about the
  right hour is the new one. An episode that is here already is not recorded again. In doubt it is recorded.
- **`leftOut`** are the showings of the coming eight days that somebody might expect, each with its `why`: "A repeat from December 7", "The same episode
  again", "Already recorded on December 7", "The guide doesn't mark it as new", "The guide doesn't name Jon Stewart", "Removed from the schedule".
  `POST /api/series/{id}/record` takes one in all the same, and the series leaves it alone from then on.
- **A guide that moves.** What is on the schedule follows its program, also while it is being recorded, where it can only become longer. It goes when the guide says that
  something else is on at that hour. What the guide is silent about stays, so one that reaches half a day after one that reached a week changes nothing.
  When there are no listings for the hour by three hours before it, a series with `at` goes by the clock and says so in `note`.
- **By the clock.** With `minutes` a rule is about an hour and not about a show: from `at` on for that long, on its nights, a week ahead, whatever the guide has there. `title` is what the recordings are called; `every`,
  `names` and `either` say nothing then. 400 `bad_time` without `at`, 400 `bad_times` over twelve hours. A rule by the clock and a rule by a show never stand in each other's way; two by the clock on one channel
  are one when they have the same `at` and `nights`. A recording that was asked for by itself becomes the rule's only when it has those very hours. A recording by the clock takes the age of the strictest program the guide lists in its hour, padding included, so a child gets it only when all of it suits them. `PUT` without `minutes` keeps them as they were, so that an app that does not know them cannot turn the hour into a show's name.
- **An episode that came to nothing** is recorded from its repeat, when there is one within a day and a half.
- **`wait`** says why nothing is coming. `coming` holds what runs and waits for the archive too.
- **`keep`.** Everybody who has begun an episode of a series follows it, and "watched" means by all of them. What somebody is watching, stopped in the middle of in the last two
  weeks, or marked with `PUT /api/recordings/{id}/keep` stays. `Recording.goes` says what will go and when. When it can't be told who has seen what,
  nothing is deleted.
- **`Recording.plan`** says in advance what happens when the line is in use at that hour, or when two recordings want it. A channel's archive makes `clash` go away: `later` is then set,
  and `plan` says of an overlap that costs nothing. A screen goes by the field, not by how `plan` begins.
- `POST /api/recordings` with `series` makes a series out of a program: every night, about that hour, new episodes.
- A recording begins where its program does: `Session.start` is there, the minutes before it are in front of it, and `Session.chapters` names the parts. `prev` and `next`
  are the other episodes; after the newest one comes the newest this person has not seen.

## A second picture, privately, another app

A screen can have up to four sessions that stand beside each other ([LINE.md](LINE.md), "A second picture").

- `PlayRequest.beside` is the id of one of this screen's sessions. Then the new one ends none; `replace` still names the one whose place it takes. A picture that is one of several sends it with every play (change of channel, reconnect), and `replace` of a
  session that has others beside it keeps them too. A play with neither ends them all. Each session is beaten, sought and deleted on its own.
- Refusals are 422 with a sentence and never a sheet: `needs_line` (it would need the line), `pictures_full`, `cannot_convert_both`. Only `join`, `again` and the copy choices mean anything with `beside`; the others are ignored.
- `GET /api/play/{id}/beside` answers rows `on` (channels that are coming in), `reel` (hours of channels on the disk, their `play` has `start` and `stop`), `recordings` and `films` (copies that are all here; `play` may name a `source`). Play a card with its
  `play` target and `beside`. Nothing in it would be refused as things are. `free` says that nobody has the line and no picture of this screen brings anything in: then any channel can stand beside too.
- **Which one the screen is on.** Of several pictures one is the first: it gets the line and its sheets, and its channel is the screen's last one. When somebody makes the small one the large one, say `front` in its next beat (`Beat.front`), and with every
  play that is for the large one (`PlayRequest.front`, with `replace` or `beside`): the others stand beside it from then on. Without it, what takes the place of a second picture is a second one.
- `PlayRequest.private` watches privately; a session of a screen whose switch is on (`Boot.screen.private`, `PUT /api/private`) is private without it. `Session.private` says so. A kid is refused `private` (403 `not_allowed`), and while one is on the screen `Boot.screen.private` is false,
  whatever a grown-up has left on.
- **Another app plays it.** With `external: true` the answer's `url` (and the `url` of its `text` tracks) is complete, with scheme and host as this request reached the server, and needs no cookie: an HLS playlist for a channel, catch-up and recordings, the
  file itself (`mode` "file", with byte ranges) for a film or episode. `quality` and `safe` are ignored, and the codecs are those of a player that takes everything. Send no beats: it lives while bytes of it go out, also over one long request, 2 minutes without for a
  channel, 10 for the rest, and afterwards answers 410. Do not DELETE it when the app goes to the background for the other one. A child's address of a channel lists only what was on since the last program that is not for them.
- **"Still watching?" sooner than an hour.** `PlayRequest.stillMinutes` (15 or 30) counts before `still`, `Prefs.stillMinutes` before `stillHours`. Choosing hours in an app that knows no minutes sets `stillMinutes` back to 0. The question is asked once for a
  screen, whatever it has on.
- **On through the archive.** `Session.live` (and `BeatReply.live`) of catch-up and of a stretch of the reel have `before` and `after`, a live channel `before` only: `{target, at, live}`. `after.target` begins where this stretch ends (`at`), for up to 6
  hours and never past now; send it as it was offered, a moment old is fine. `Session.next` is only ever a program that has begun; a `start` more than a minute ahead is refused (422 `not_yet`, "This program hasn't aired yet."). `live` says that what follows is the channel as it is now. `before.target` ends where this one begins (`at`): go to that moment in it. It reaches back as far as the disk does, else ten minutes, because the archive is sent from the start of a
  stretch. For no gap, ask for it with `beside` set to the current session a little before the end, switch when it has a picture, and DELETE the old one; asked like that the new one may take over the old one's connection, and the old one plays out what it has.
- `Session.live.room` or `BeatReply.live.room` says once that the disk is so full that live TV can't be wound back as far as usual; grown-ups read the same with the storage (`House.disk.short`).

## Subtitles the house keeps

In these addresses `{key}` is one piece of the path: the slashes of an episode's key (`s:{show}/1/2`) are sent as `%2F`, else the answer is 404 `no_such_route`.

A film or an episode can have subtitles of the house's own, from a file or from OpenSubtitles. They are offered with every session of it, after the
file's own, in `Session.text` with `house` (their number), an `id` of a million and more, and a `url` under the session's media address
(`text/house-{n}.vtt`); a player loads it beside the picture, also for `mode` "file". The words are WebVTT with only `<b>`, `<i>` and `<u>`, moved by
`shift`. `POST` takes .srt, .vtt, .ass and .ssa (ass and ssa as plain words) in any common encoding; `lang` helps to tell old encodings apart, and
without one the file's name is read ("Film.de.srt"), else the person's first language is taken, and where they have named none it stays unknown; "none" says that nobody knows. A screen with no file picker shows the title page's address as a code for a phone.

The `title` event with a film's or a show's key says that its subtitles changed: read them again. That is also how one that was fetched by itself
arrives.

Searching asks OpenSubtitles only when somebody asks, by TMDB number where the title has one (else its name and year) and by the file's hash where
both ends of a copy are in the house. An offer has `match` (made for this very file), `fps` only when it differs from the file's, `machine`, `ai`,
`hearing`, `foreign` and `kept` (in the house already). Fetching costs one of the account's downloads of the day; `left`, `allowed` and `reset` say
what the service last told. An offer is good for 30 minutes; after that, fetching it answers `409 search_again`. `429 quota` says it is used up, `502` `service_key`, `service_login` or `service_away` what else went wrong, each with a
sentence to show.

Trakt: `GET /api/trakt` is polled while `code` is set. `problem` is a sentence; `waiting` counts what was watched and is not yet told. `unknown`
counts the films and episodes Trakt has answered that it does not know: each is told again once a day for seven days, then given up.
Connecting while connected keeps what waits, what was brought in and the two choices when Trakt names the same account. Another account, or one
that gives no name, is connected as after `DELETE /api/trakt`.

## Events

`GET /api/stream` sends named events; the names and their types are listed in [internal/api/types.go](../internal/api/types.go) above `Stage`.

- `hello` comes first on every connection. After a reconnect the web app takes it as the sign to ask again for whatever is on screen.
- A connection with `Last-Event-ID` gets what it missed, except what was sent to this screen while somebody else was on it.
- `ping` every 20 s. After 45 s of silence the app closes the connection and opens another.
- `line`, and every `prompt` that is still open, are sent again right after `hello`.
- `stage` belongs to a session id. The app keeps the ones for the session it is opening and drops the rest.
- `changed` with `what: "house"` goes to the adults' screens when the household's settings or a device name were saved, the screen that saved them too: a page that shows `GET /api/house` reads it again.
- `changed` with `what: "screens"` goes to every screen when the list of screens is another one: somebody joined what was on or left it, stopped or plays something else, or a screen was renamed or signed out. It names nobody;
  read `GET /api/screens` again. A screen that watches privately is in no list and nothing is said of it.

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
