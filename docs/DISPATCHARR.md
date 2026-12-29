# Dispatcharr

> What to set in Dispatcharr so that Tallylamp and a TV app can share one provider connection, and why. The rules it serves are in [LINE.md](LINE.md).
> Everything here was measured on Dispatcharr 0.34.1 and 0.35.0 with `deploy/dispatcharr-lab`.

## In short

1. **The provider account** (M3U & EPG Manager): Max Streams 1. Default stream profile: Proxy.
2. **A user for Tallylamp**: Standard User, with an XC Password, Stream Limit 0. Tallylamp signs in with it, nothing else does.
3. **A user for the TV app**: Standard User, with an XC Password, **Stream Limit 1**. TiviMate or whatever the TV runs signs in with it. If the TV uses your own
   login today, keep that user and set its limit to 1; a second TV needs a user of its own.
4. **Settings, User Limits**: Terminate on Limit Exceeded on, Terminate Oldest on, **Ignore Same-Channel Connections on** (it is off by default).
   These hold for every user who has a stream limit.
5. **An API key** of an admin user, so that Tallylamp can see who is on.

In Tallylamp's settings under Connection: address, Tallylamp's user, the admin key, and the TV's user name and password. In the server's environment, where they win over
Settings at every start, those are
`TALLYLAMP_SOURCE_*`, `TALLYLAMP_ENGINE_ADMIN_KEY`, `TALLYLAMP_TV_USERNAME` and `TALLYLAMP_TV_PASSWORD`. Tallylamp reads the settings above every hour and says
on that page which one is missing; until all are right it behaves as if the TV's login was not set.

## Why the TV's own user

Dispatcharr never takes the connection from one user for another. A TV app that wants a channel while a browser has the line is refused after 3 s, tries again,
and is refused again, for as long as the browser watches. The only thing Dispatcharr ends by itself is an older stream of the *same user*, when that user is over
their limit. So Tallylamp opens its ordinary streams in the TV user's name. The TV asks for something, Dispatcharr ends ours within 0.3 s, and the TV has its picture as
fast as if nobody had been there.

Two things make that safe. Opening in the TV's name would also end what the TV shows, so Tallylamp asks who is on before every opening and does not open while the TV
is. And when the TV has just been given the line, nothing of ours is opened again to take it back.

A stream an adult takes from the TV on purpose is opened in Tallylamp's own name. The TV app goes on trying, is refused, and gets its channel back when the
browser is done. For two minutes after such a switch, everything this house opens stays out of the TV's reach; what was opened then stays so until it is closed.

Ignore Same-Channel Connections is what lets a browser and the TV watch the same channel. Without it each one's request ends the other's, whose app comes back and
ends the first one's, and so on.

## Measured

A TV app that tries again 1 to 3 s after it is cut or refused, and waits for its first bytes. The provider takes 2.3 s to answer. Three runs each; the worst is in brackets.

| Who has the line, and what the TV asks for | 0.35.0 | 0.34.1 | The browser |
|---|---|---|---|
| We watch live, another channel | 4.0 s (4.8) | 3.2 s (3.2) | is told, can join or take it back |
| We watch live, the same channel | at once | at once | plays on, both share it |
| A film of ours comes in, a channel | 3.5 s (3.5) | 3.2 s (3.3) | plays on from what is here |
| We watch live, a film | 0.8 s (3.1), at the second try at the latest | 2.6 s (3.0), at the second try | is told |
| We watch catch-up, a channel | 4.4 s (4.5) | 3.2 s (3.3) | is told |
| A film is fetched for later, a channel | 3.6 s (3.7) | 3.3 s (3.3) | the film waits its turn |
| We joined the TV on its channel, it moves on | 3.6 s (3.7) | 3.3 s (3.5) | is told |

In none of the 42 runs did the TV lose its picture again within the next 8 to 10 s. When an adult took the line from the TV, our picture came after about 4 s and
stayed for the whole minute of the test while the TV's app tried to come back 14 or 15 times; when the browser stopped, the TV had its channel back within 17 s.

The same with Tallylamp's own user instead: the TV never gets a picture while a browser watches live or has joined its channel, and waits about 23 s for a film
to finish coming in. With the TV's user for a stream that was taken from it: the two end each other 11 to 19 times in 30 s.

Reproduce it:

```
deploy/dispatcharr-lab/lab.py check --keep --slow [--version 0.34.1]
deploy/dispatcharr-lab/tv.py                     # the engine alone, both arrangements
deploy/dispatcharr-lab/handover.py               # the engine alone, from one stream to the next
TALLYLAMP_LAB=$PWD/deploy/dispatcharr-lab/lab.json go test ./internal/app -run Dispatcharr -v -timeout 60m
deploy/dispatcharr-lab/lab.py down
```

## From one stream to the next

Dispatcharr gives the provider's connection back when it notices that a client is gone, which is when it next writes to it. How long the next request is turned away for,
from hanging up until the provider is asked for the next thing (`handover.py`, median and worst of three, a provider that sends films at 4 MB/s, a machine under load):

| From, to | Hung up, own user | Hung up, TV's user | Told, own user |
|---|---|---|---|
| Channel to channel | 2.4 s (4.7) | 0.2 s (0.7) | 0.2 to 0.4 s (0.4) |
| Channel to film | 1.7 to 2.2 s (2.9) | 0.2 to 0.4 s (0.4) | 0.2 to 0.4 s (0.7) |
| Channel to catch-up | 1.5 to 2.9 s (6.0) | 0.4 to 2.5 s (5.7) | 0.1 to 0.2 s (0.2) |
| Film to anything | 0.1 s (0.2) | 0.1 s (0.2) | 0.1 s (0.2) |
| Catch-up to a channel | 0.8 s (1.3) | 1.0 s (1.6) | 0.6 s (1.9) |

A film takes longer when we hang up on a request that the provider has not answered yet, as after a jump: Dispatcharr has nothing to write until it has. The same goes for a provider
that sends in bursts. A reset instead of an orderly goodbye
makes no difference. "Told" is what Tallylamp does after a channel: it calls `/proxy/ts/stop_client/` for its own client that has just hung up. The rest it waits out ([LINE.md](LINE.md), "Our own tail").
With the TV's user Dispatcharr ends our last stream for the next one by itself.

The whole server, before and after it did that, a provider that sends films at 1 MB/s and answers after 0.7 s (films) and 2.3 s (channels): from the press until the provider is asked for
the next thing, median and worst of three on 0.34.1 and 0.35.0.

| From, to | Own user, before | Own user, now | TV's user, before | TV's user, now |
|---|---|---|---|---|
| Next episode, right after a jump | 1.3 s (1.3) | 0.7 to 1.0 s (1.0) | 0.2 to 1.3 s (1.3) | 0.8 to 0.9 s (0.9) |
| Channel to movie | 2.4 to 2.5 s (4.7) | 0.2 s (0.2) | 1.3 s (1.4) | 0.2 s (0.5) |
| Channel to channel | 1.3 s (4.2) | 0.2 to 0.3 s (0.3) | 0.3 s (0.4) | 0.2 s (0.2) |
| Movie to channel | 0.1 to 0.3 s (0.8) | 0.8 s (1.0) | 0.1 to 0.2 s (0.9) | 0.2 to 0.8 s (0.8) |
| Channel to catch-up | not measured | 0.2 s (0.3) | not measured | 0.1 to 0.2 s (0.4) |
| Catch-up to channel | not measured | 0.8 to 1.6 s (5.1) | not measured | not measured |

## Without the TV's login

Everything works, except that the TV waits while a browser has the line. Tallylamp then opens in its own name, never touches the TV's stream without a confirmation, and
fetches films for later only in the hours set in the settings (2 to 6 at night unless changed). The same holds while Dispatcharr does not say who is on, because then
nobody can know whether opening in the TV's name would end what the TV shows.

## Copies of a film

Dispatcharr lists every copy of a film as a film of its own. Asked about one over Xtream (`get_vod_info`), it asks the provider, learns the film's number at TMDB, and when
another entry has that number already it moves the copies of both under one entry and deletes the other. The copies are back, under new numbers, after the next
refresh of the provider's library (12 h by default); until then nobody in the house can choose between them, the TV app included. A TV app does this one film at a time, when
somebody opens two copies of it. An app that asks about every copy of thousands of films would empty the library. Measured on 0.34.1.

So Tallylamp has two ways, and never a third:

- **With the provider's own login** (`TALLYLAMP_PROVIDER_URL`, `TALLYLAMP_PROVIDER_USERNAME`, `TALLYLAMP_PROVIDER_PASSWORD`) it asks the provider itself what is in its files. Which file is which it
  reads from Dispatcharr's own list with the admin key, which changes nothing there. These are questions, not streams: they don't use the connection, and no stream is ever opened with
  this login. This is what shows the picture, sound and size of every copy.
- **Without it** it asks Dispatcharr about one copy of a film, when somebody opens its page, and never in the background. The other copies show what their label says until they have been played.

Settings says which of the two it is, and whether the provider takes that login, under Connection, "What is in the files" ([INSTALL.md](INSTALL.md#what-is-in-the-files)).

The same thing makes a movie answer "not found": its copy was joined with another one, or is back under a new number, and the lists here are from before. Then Tallylamp

1. looks for its file where [Which file plays](#which-file-plays) says, also in Dispatcharr's own list by its listed name (`/api/vod/movies/?name=`, with the admin key; it changes nothing there), and plays it
   under the number it has now; an episode is found by asking for its show again;
2. reads the movie lists again as soon as nobody watches or records, half an hour after the last time at the earliest;
3. takes along everything that it keeps by the number: what is known about the file, the copy somebody chose, corrections, what is here of it on the disk. Places, favorites and history go by
   the movie's name and are not touched. A row that is in no list is remembered for 60 days, because it comes back only with Dispatcharr's next refresh.

A row is the same when its listed name, its year and its kind of file are, and when the lists here do not have it already under a number of its own. The name alone would do for movies: of 157,405 in a
real list no two had one name. It would not for shows: of 51,387 there, 446 share theirs with another show, and each of those has another year. Dispatcharr itself goes by name, year and language when it knows
no TMDB number. Two of one name and year are left alone, and so is whatever leaves a doubt: "not found" is better than another show under this one's name. Without the admin key the first step falls away, and
the second one brings the movie back.

An engine that isn't Dispatcharr is asked freely. Until it is known what it is, it is taken to be Dispatcharr.

## Which file plays

An entry that copies were joined into holds several files, and an Xtream address names only the entry: `/movie/…/ID.ext` hands out the oldest file (an account of a higher priority goes first).
So another movie, listed by the provider under the same TMDB number, could play in the place of the right one. Dispatcharr also takes the provider's own number of a file in the address (`?stream_id=`), and that number
stays over refreshes. So every opening of a movie names its file: to play it, to jump in it, to read its header, to bring it into the house.

- **Which file a row means** is told by its listed name, in Dispatcharr's own list of the files under an entry (`GET /api/vod/movies/ID/providers/`, with the admin key;
  it changes nothing there, and `get_vod_info` is never asked for this). Names are compared cleaned, as the lists are read. Of two files of one name the kind of file decides. The number is then kept with the row
  and counts over the name, for as long as the row is listed under that name.
- **Two files of one name and kind** under one entry are what a provider lists twice: Dispatcharr takes them for one movie by itself, and the row means the first of them. On a real list of 160,000 movies there were 1,600.
  Only where the lists have another row of the very same name and kind (there: 228 names) may the two have been two rows, and nothing Dispatcharr says tells whose the first is, unless the number was kept before they were
  joined. It plays then, as it would unnamed, until a refresh separates them, and nothing found in it is kept for the row.
- **It is asked** once for an opening, and not again for five minutes (ten seconds where the file is under another row's number, because the next refresh takes it from there). An opening waits about a second at the
  most: when Dispatcharr does not answer, the address is as it would be without all this (with the number, when one was kept), and that row is not asked about for a minute. A question about a file, which nobody waits
  to see, gets the five seconds that everything else asked of Dispatcharr gets. Without the admin key there is nobody to ask.
- **A row whose entry was joined away** is looked for under the other copies of its movie, and under whatever Dispatcharr lists by its name (of another year only for the very number), for about a
  second more. It plays where it is found. While it is among the other copies, it stays one of the choices until the lists are read again. A movie whose entry was joined into that of a movie of another name is found
  by neither, and is said to be not there until the next refresh.
- **An entry that holds only other files** than the one whose number was kept counts as not there: another movie in its place would be worse.
- **A copy in the house** keeps the number of the file it is of. Before it is played, one that is of another file than the row's, or of nobody knows which, is thrown away and fetched again. One of the very number that
  is kept for the row needs no asking, and whoever is watching a copy keeps it. A glance or a listen at night leaves such a copy as it is and keeps nothing about it.
- **What is known about a file** is asked about that file: the provider by the file's own number. Without the provider's login Dispatcharr answers for the file it would hand out, and what it says of another one than the
  row's is not kept. Neither is what a header says of a file that nobody can name.

**Episodes** are opened by their entry alone. Dispatcharr joins them by season and number within one show and with nothing else: of 47,000 on a real list, 170 held two files, nearly all of them the same episode listed
twice. And the only list of their files is that of a whole show with all there is about the account beside each: 0.75 s for 30 episodes, 5 s for 230.

What was kept before this could be about another file.

- **Movies already in the house** don't say which file they are of. Each is fetched once more when it is next played and Dispatcharr says which file its row means. Until then it is not there to watch
  without the provider's connection.
- **Lengths** decide what plays by itself, so the update forgot those of all movies once. They come again from the provider when somebody opens the movie's page or presses Play (with its login), or from the file's
  header when it plays.
- **Picture, sound and subtitles** that came from the header of a wrong file are replaced when that copy is next played (it can be picked in the movie's list of versions). A lookup does not replace them: what a header
  said counts over the provider's word.

## Whom it turned away

Once an adult has taken the line, the TV's app is refused every few seconds. Dispatcharr keeps no record of that: a refused request is in none of its stats and none of its system events. It
is in its own log, which an admin key may read (System, Logs in its pages; `GET /api/core/logs/dispatcharr.log/`, the same in 0.34.1 and 0.35.0):

```
2026-12-23 18:28:24,000 INFO uwsgi.requests Worker ID: 1 GET 503 /live/[username]/[password]/3.ts 2774ms
```

So Tallylamp knows that somebody asked, for what, and when. It does not know who: logins are masked there, and no address is written. What it asked for itself is left out, and the rest is
taken for the app the line was taken from. It reads the log only while something is kept from another app, every 5 s and only what is new since the last time, and keeps nothing of it but
the number of the channel or film. The first read is the whole file (5 MB unless changed), for the place where the news begins.

Measured on both versions: the TV was seen waiting after 0 to 6 s. It had its picture 5 to 7 s after **Give it back**, and 4 to 6 s after the program was over and it was let in again
(`TestTheTVWaitsOnDispatcharr`).

An older Dispatcharr, a log that is switched off, or a key that may not read it: Tallylamp then says that it can't be seen, and goes by the time and the program alone.

## Known limits

- A film a TV app starts while a browser has the line is refused once and starts at the app's second try: Dispatcharr looks for a free connection before the
  one it has just ended is free. A TV app that does not try again by itself shows an error and plays when the person presses again.
- Dispatcharr turns away whoever comes back to a channel in the second it is still being stopped. Tallylamp takes that for its own tail and tries again.
- A channel whose source is in your own network (a tuner, an encoder) and whose stream profile is Redirect doesn't play: Dispatcharr then sends Tallylamp to that device, and it
  follows nobody into the house ([SECURITY.md](../SECURITY.md#the-providers-data)). With the Proxy profile it plays.
- The TV user's stream limit counts every device that signs in with it. Two TVs on one user end each other's streams, with or without Tallylamp.
- Our own app on a TV needs no user in Dispatcharr. What it shows is opened in the TV user's name like everything else, so the TV's other app gets the line from it as from any browser. What happens when somebody goes from one to
  the other is in [LINE.md](LINE.md), "Two apps on one TV".
- Dispatcharr's stats name a film only by its listed name, so another app's film can be joined by nobody, only stopped. Tallylamp finds that name in its own lists and shows
  the title, the season and the episode, and the poster.
- **What an app that plays a film looks like.** TiviMate fetches an episode at full speed (500 MB in two minutes) and shows it from memory. Dispatcharr ends a session one second after
  its last stream has gone, but its stats can go on listing one for up to an hour (`vod_persistent_connection` lives that long), and an app that is paused with a full memory keeps its
  connection, and the provider's, for as long as it is left. Tallylamp tells them apart by the time of the last bytes, and by the number of open streams in Tallylamp's own account call,
  which leaves out the ones that ended. That number counts everybody only for a user without a stream limit, which is one reason why Tallylamp's own user must not have one.
