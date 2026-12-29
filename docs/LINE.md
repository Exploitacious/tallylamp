# The line

> Every case where people want different things from the one provider connection: what happens, and the words.
> The state machine is `internal/line`; the sentences are written in `internal/play/words.go` and tested against this page. "The line" is this page's and the code's
> word for that connection. People never read it: to them it is the provider connection, and what plays on it a stream ([DESIGN.md](DESIGN.md), "Words").

## Rules

1. A person outranks a schedule. A schedule outranks background fetching. Background work yields at once and is never mentioned.
2. Anything already in the house plays without asking the line.
3. Adults can take the line after confirming a sentence that names who it stops. Kids can join or ask.
4. A stream from another app is stopped only by that confirmation, and only the exact stream it named; if the holder changed, ask again. The one app that is stopped without it runs on the
   very box somebody has just pressed play on (see "Two apps on one TV").
5. **The living room TV is never left hanging.** A TV app cannot be asked and cannot see us, so when it wants the line it gets it. Our streams are opened so the engine ends them when the TV app asks (with Dispatcharr: the TV's own user, stream limit 1; which settings, and how long the TV waits, is [DISPATCHARR.md](DISPATCHARR.md)). The browser keeps its place and is told. The one exception is a stream an adult has just taken from the TV on purpose, until its program is over, and what this house opens in the two minutes after (see "Taken from the TV").
6. Background fetching runs only when the engine says nobody else is on the line, and only where rule 5 is known to work; otherwise only in the hours the household sets.
7. Every refusal lists what plays right now.
8. If the engine cannot say who has the line, say that. Never claim it is free.
9. One person's own change (channel to channel, episode to episode) never asks anything.
10. Nobody loses their place. Whatever is stopped is saved first.
11. A confirmation is good for what its sentence said, once. If somebody else has the line by then, there is a new sheet.
12. A stream that stands still is not somebody watching. TV apps fetch a whole episode in minutes, show it from their own memory, and often keep the connection when
    nobody is left in front of them. What the engine only still lists has ended and is not shown. What has not moved for 20 minutes longer than the part that was sent
    can last was left on: the lamp says free, nobody is asked, and it ends when something else comes in. Background fetching still waits for it.
13. **A TV with our own app on it comes first too, when a grown-up has said so.** That is a flag on the screen, whatever it is, and not on whoever's profile it was left on. What somebody in front of it wants
    it gets, without a sheet; whoever had the line keeps their place and is told (see "A screen that comes first"). A kid's screen never has the flag.

## Cases

Names in *italics* are filled in.

| Case | What happens | Words |
|---|---|---|
| Free | Plays | none |
| Same channel already on (browser or another app) | Joins; no question | Notice: "Joined *the living room TV* on *ESPN*" |
| *Another app* has it, you want something else | Sheet | "*Living room TV* is watching *ESPN*" / "Tallylamp plays one stream from your provider at a time." **Watch ESPN too** · **Switch to CNN** ("Stops the living room TV"; the next press says **Stop the living room TV now**) · **Notify me when available** |
| *Another app* plays a movie or a show, you want something else | Sheet, with its poster | "*Otter Lane S1 E1* is on *the living room TV*" / "Tallylamp plays one stream from your provider at a time." **Switch to CNN** ("Stops the living room TV") · **Notify me when available**. When it is made for children, adults read first: "A child may be watching." and on the button "Stops the children's show on *the living room TV*" |
| Another screen here has it, someone is watching | Sheet, then a prompt there. Names are as the reader knows them: "You and *Mila* are watching", "Stops the TV and *Kitchen iPad*. *Kitchen iPad* keeps its place." A child reads "something else" for what is not for them | You: "*Mila* is watching *Bake Off* on *Kitchen iPad*" **Join stream** · **Ask to switch** · **Switch now** (adults, "Stops Kitchen iPad; their place is kept"). Her: "*Sam* wants to watch *CNN*" **Allow switch** · **Keep watching**, 20 s, default keep |
| Her answer is no, or none | Told plainly | "*Mila* is still watching." **Join stream** · **Switch now** (adults) · **Notify me when available**, over what plays right now. Closing it leads back to where they were |
| You want it again within five minutes of that | She is not asked again | The sheet as before, without **Ask to switch**: "*Mila* declined the switch." or "*Mila* didn't respond. Wait before asking again." |
| Your own other screen has it | Sheet; nobody is asked | "You're watching *ESPN* on *Kitchen iPad*" **Join stream** · **Switch now** ("Stops Kitchen iPad; your place is kept") |
| A second tab of the same browser plays something | The first tab stops; place kept. To the server both are one screen, which names what it replaces; what it does not name was another tab's | The first tab: "This device switched to *CNN* in another tab. Your place is saved." **Resume** |
| Another screen has it, but has paused a movie or a catch-up program for 3 minutes or more (live without catch-up asks, because the rest would be lost) | Switches; place kept; told | Them: "*Sam* switched to *CNN*. Your place is saved." **Resume** |
| *Living room TV* starts something while a browser has the line | The TV gets it | "*Living room TV* switched to *ESPN*. Your place is saved." **Watch ESPN too** · **Switch back** (adults, "Stops the living room TV") |
| A movie is coming in for someone, they have 5 minutes or more ahead | Fetch pauses, you start | You: none. Them: nothing unless they reach the end of what is here |
| A movie is coming in, little ahead | Sheet | "*Dune* is still saving to the server for *Mila*, about 3 minutes left" **Start after saving** · **Start now** ("Mila's movie may pause") |
| Someone reaches the end of what is here while the line is busy | Their picture holds | "The rest of *Dune* is waiting for *ESPN* to finish." **Ask to switch** · **Remind me** |
| A movie or an episode is saved on the server in one version, another one would play first (it has your subtitles, or the better picture), and the line is somebody else's | The saved one plays, also on a screen that comes first. Not past a version the person picked: that one is asked for | none |
| You start a movie while your own live channel is on | Plays; the reel keeps what you had | none |
| You start a movie while someone else watches live | Sheet with the honest cost | "*Dune* needs about 4 minutes to save to the server." **Save to server later** · **Start now** ("Pauses *ESPN* for *Mila*") |
| A recording is due in 10 minutes, the line is in use on something else, by a browser | Prompt to that screen | "*Jeopardy* records at 7:00 PM on *ABC*. You're watching *ESPN*." **Switch to ABC at 7:00 PM** · **Skip the recording**. No answer by the start: the person wins, unless the recording was marked *must have* |
| Same, but the channel has catch-up | Nobody is asked; it is fetched later | On the recording: "Will be saved from catch-up when nothing is streaming" |
| Same, and the line brings in a movie | Nobody is asked: it gives way within minutes | none |
| Same, by another app | Adults' screens are asked | "*Jeopardy* records at 7:00 PM, but *the living room TV* is streaming." **Start recording** ("Stops *the living room TV*") · **Skip**. A closed app gets the same as a notification |
| Either of these, for something on a channel the house locked | The same screens. Where nobody typed the PIN, and in every notification, it has no name | "A recording starts at 7:00 PM, but *the living room TV* is streaming." "A recording starts at 7:00 PM. You're watching *ESPN*." |
| A *must have* recording takes the line | They are told | "Recording *Jeopardy* on *ABC* until 7:32 PM. Your place is saved." The channel is said once where the recording is called after it |
| *Living room TV* takes the line from a recording, and the channel has catch-up | It goes on when the TV is done; what is missing is fetched later | On the recording: "*Living room TV* is streaming. The rest is saved from catch-up later." |
| Same, without catch-up | It goes on when the TV is done, and the hole stays | On the recording: "Misses 12 minutes after 10 minutes. *Living room TV* was streaming." |
| Two recordings want the line at once, and one channel has catch-up | The other one is recorded, that one is fetched later, whichever was asked for first | On the schedule: "Overlaps *Quiz Night* at 9:00 PM, so it is saved from catch-up later." |
| Same, and neither has | The must-have one, then the one that was asked for first | On the schedule: "Overlaps *Quiz Night* at 9:00 PM. Only one can be recorded, and *Quiz Night* has priority." |
| Recording on the channel being watched | Nothing changes | The lamp says "Recording *Jeopardy*", by the booking's name, and the app adds when it ends, its extra minutes included: "Recording *Jeopardy* until 7:32 PM". Of two bookings on the channel it goes by the one that goes on longest |
| The same, and the booking keeps only a part of what the channel shows | It says that it is a part | "Recording part: *Jeopardy*" |
| A recording is running, you want something else | Sheet | "Recording *Jeopardy* until 7:32 PM" / "*CNN* has to wait until then." **Watch from beginning** · **Watch live** · **Stop recording** (adults) · **Notify me when it ends** |
| One thing of ours follows another (the next episode, another channel, a seek that opens again, stop and play) | The provider goes on counting the last one for a moment; see "Our own tail" | Card, at most: "Switching streams" |
| The provider refuses although we thought it was free, and nothing of ours has just ended | One retry after 1 s, then a sheet | "The provider connection is busy. Tallylamp can't identify the other stream." **Try again** |
| One variant gives no picture | The next is tried, unless the person picked that one: at once when it says no, after a while when it says nothing (see below) | Card: "Trying the backup feed" ("Trying another version" for a movie); at the end: "*CNN* is temporarily unavailable." **Try again** |
| One variant cannot be given to this screen (4K HDR where nothing here can convert it in time) | The next is tried, unless the person picked that one. The variant is not held to be broken | At the end, or when it was picked, the reason: "This channel is 4K HDR HEVC, which this device can't play, and the server is too slow to convert it." **Try another feed**, **Try again** |
| No copy of a movie or an episode gives a picture that is in a language the person understands, in the sound they chose for it, or without a word about its language | The others do not play by themselves; they are offered, the best one of each language, three at most. The same when somebody picked a copy themselves. When there is nothing in a language they understand, the best copy plays, and only that language stands in for it, also at **Try again** and at the next presses of Play that evening: the copy they started with, not the one that comes first since it failed | "*12 Strong* is temporarily unavailable in *English*." / "Two other versions, in *French* and *Bulgarian*." **Try again** · **Play in French** · **Play in Bulgarian** |
| A copy is opened, and its header says that it is in a language the person doesn't understand, which its label did not say | It is put down before anybody hears it, and the next copy that may be in their language is tried. When none is left they are asked. The only copy of a movie plays, and so does one they picked themselves or whose language they chose for this title | Card: "Trying another version". At the end: "*Heat* is labeled *English*, but its audio is *French*." / "One other version, in *Bulgarian*." **Play in French** · **Play in Bulgarian** |
| The engine has no such movie or episode any more | It is looked for by its name while the card waits, and plays when the engine has it under another number. The lists are read again when nobody watches or records ([DISPATCHARR.md](DISPATCHARR.md), "Copies of a film") | none |
| The provider takes its time | One slow answer still becomes a picture | Card: "Waiting for the provider", then "The provider is slower than usual", then "Still waiting for the provider…" |
| It was just taken from *the living room TV* | The first try gets 6 s more | Card: "Taking over from *the living room TV*" |
| The server behind the TV was just started | The first try gets 8 s more; when nothing can be reached at all, everybody is asked once more after 2 s | Card: "Your server has only just started, so this may take longer", "Trying once more" |
| Something from the archive | Begins at the moment that was asked for. The archive begins on a whole minute; what comes before the moment is wound past, unless that takes more than 12 s | Card: "Skipping to 7:00 PM" |
| The disk no longer has the first moments of it | Up to a minute short, it is offered and plays from where the disk begins, and the screen is told where that is. Where the archive has it and more than 10 s are missing, the archive is asked; while the line is somebody else's, what is on the disk plays. A child is not moved on into what is for grown-ups | none |
| The provider is down | Stops at a deadline: 25 s when nothing has come, 43 s when something has begun to come in but there is no picture yet | "Can't reach the provider. Try again in a moment." **Try again** · "Plays right now" |
| Screen sleeps, tab closes | Session ends within 30 s; place kept. A movie stops coming in after 12 s without a word from the screen, unless somebody asked for it to be brought in, and goes on when the screen is back | none |
| An adult presses *Stop it* | What had the line ends and stays ended until somebody presses play: a movie does not ask for the line again, and one that came in for later leaves the list | Them: "*Sam* turned it off. Your place is saved." **Resume** |
| *Stop stream* in Activity during a recording, or while something is saving to the server | It ends that too. The button says so, with or without anybody watching | "Stops recording *Jeopardy*; what is recorded so far is kept" · "Stops Kitchen iPad; their place is kept. Also stops recording *Jeopardy*; what is recorded so far is kept" · "Stops saving *Dune* to the server; what has arrived stays" |
| The house has the picture and the screen is slow to fetch it | It gets twice the time, and nobody is blamed before the house was asked | Card: "This screen is slow to fetch the picture"; at the end: "The picture is here, but it did not reach this screen in time." |
| Paused live for 30 minutes with nobody else watching | Asks, then lets go | "Still watching? *ESPN* stops in 1 minute." **Keep watching** |
| Playing with no touch for the chosen time (4 hours unless somebody chose another or never) | Asks, then stops | "Still watching?" **Yes** |

## A screen that comes first

The TV in the living room, with our app on it. Nobody there wants to negotiate with a phone upstairs, and until now nobody had to: a TV app gets the line when it asks (rule 5). A grown-up sets it in
Settings under Screens, or as the TV is let in. Several screens may have it.

| Case | What happens | Words |
|---|---|---|
| It wants something, somebody here has the line | It gets it at once, without a question on either side. The other one's place is kept | There: none. Them, as with a TV app: "*Living room TV* switched to *CNN*. Your place is saved." **Watch CNN too** · **Switch back** (adults, "Stops *Living room TV*; their place is kept"; the next press says **Stop the living room TV now**) |
| The same channel is on already, in whatever feed | Joins | "Joined *Kitchen iPad* on *ESPN*" |
| Somebody's movie is coming in | It gets the line. The movie is not stopped: it plays on from what is here, and holds when that is over | Them: nothing until then, and then "The rest of *Dune* is waiting for *ESPN* to finish." **Ask to switch** · **Remind me** |
| Its own movie needs its rest, and somebody has started something in the meantime | It takes the line back, from everybody but another such screen, and keeps it until all of it is here. Not when they had let that person have it, or nobody has pressed anything there since it went on by itself: then it holds, and is asked | "The rest of *Dune* is waiting for *ESPN* to finish." **Switch now** ("Stops *Desk*; their place is kept") · **Remind me** |
| An ordinary recording is running | It gives way, goes on when the screen is done, and what is missing is fetched from the archive where there is one | On the recording, as with a TV app: "*Living room TV* is streaming. The rest is saved from catch-up later." |
| A must-have recording is running | The one thing the screen is asked about: the sheet for a recording | "Recording *Jeopardy* until 7:32 PM" and its buttons |
| An ordinary recording is due while it watches | The screen is not asked. The other grown-ups' screens are, as when a TV app has the line. **Start recording** holds like what a grown-up takes for themselves | "*Jeopardy* records at 7:00 PM, but *the living room TV* is streaming." |
| A must-have one is due | The screen is asked, also when the channel has an archive: there, skipping it means fetching it later | "*Jeopardy* records at 7:00 PM on *ABC*. You're watching *ESPN*." |
| Same, and a child is watching for whom that channel is not | They are asked without its name, and can only make room | "A recording starts at 7:00 PM. You're watching *ESPN*." **Start recording** · **Skip the recording** |
| Another such screen has the line | The newest press wins, and the other one is told | "*Bedroom TV* switched to *CNN*. Your place is saved." **Watch CNN too** · **Switch back**, with one press |
| An app on another box has it | The sheet, for grown-ups and children as anywhere, but one press on **Switch to CNN** does it (see below) | "*Guest room TV* is watching *ESPN*" |
| Nobody pressed anything: it woke up, was started, lost its session, or the next episode began after the countdown | It is like any other screen. A line in use is never taken; it is shown who has it, and a press there is a wish like any other | "*Mila* is watching *ESPN* on *Kitchen iPad*" **Join stream** · **Switch now**. Over an ordinary recording: **Switch to CNN** ("Recording will resume when you stop watching") |
| Somebody else wants the line while it watches | Join, ask, or a grown-up's two presses. Asking shows on that screen for 20 s, keeps by default, and is not repeated for five minutes. A child cannot stop it, also where their own profile is on it | "*Mila* is watching *Bake Off* on *Living room TV*", or, when it goes by the reader's own profile, "*Living room TV* is watching *ESPN*". **Join stream** · **Ask to switch** · **Switch now** (adults; the next press says **Stop the living room TV now**) |
| They let them | The line changes hands. It is no taking: the next press there has it back | "*Sam* switched to *CNN*. Your place is saved." |
| A grown-up took it with two presses | It is kept from that screen like from a TV app: see "Taken from the TV". A press there brings the sheet, with why | "Another device is using this connection until *News at Nine* ends." **Join stream** · **Ask to switch** · **Switch now** (adults) |

**Why an app on another box is still asked about, once.** Whoever sits there cannot be asked, reads nothing of ours, has no place that is kept, and cannot get the picture back. So somebody has to have read who it is. The second press
is for a phone, where a thumb may only be passing; on a TV nobody gets to that button by accident.

### Two apps on one TV

Our app does not replace the other one on the day it is installed, so both will be on the same box, and rule 5 holds for the other one as before: when it asks, the engine ends our stream for it, also that of a screen that
comes first. Between them the newest wish wins as well.

- **From the other app to ours.** An app often keeps its connection after somebody has left it. A box shows one app at a time, so an app at the address the press came from is one that nobody looks at any more:
  it is stopped without a question, and nothing is said to have been taken from anybody. It may try to come back by itself, so what this screen opens is out of its reach for two minutes.
- **From ours to the other.** Our app lets go of the line when it is left. When it could not, the line is let go for the other one 12 s after our app was last heard, and at once when only somebody else still watches what
  the TV had on.
- **An app of ours that is gone.** It closes its event stream as it ends and misses its next beat, so after 7 s it is known (12 s when nobody closed anything, as after a cut of the power). What it had on is no reason to ask whoever
  presses play in another app of ours at the same address: it ends, with its place kept, and somebody who presses sooner waits for that beat instead of reading "*Sam* is watching *ESPN* on *the old app*". Everywhere else a screen that is
  silent keeps the line for the usual 30 s.
- **Around a grown-up.** What was taken from the TV is kept from both of its apps, whichever it was taken from. Where nobody can say on which box the other app runs, it counts as this one.
- **An address that says nothing.** Behind a container's network or a proxy nobody named, a whole house can have one address. When two of our screens have come from one within a day, or a proxy says that it passed the request on, it
  tells no box from another, and the app gets the sheet like one elsewhere.

## A second picture

A screen can have up to four pictures at once. A play that says it stands beside another session of that screen (`PlayRequest.beside`) ends none of them, and neither does one that replaces one of them; any other press ends them all, as a press always has.
The house still has one connection, so **of all the pictures of a screen at most one causes anything to come in**, and the line decides that itself, at the moment of the claim (`internal/line/beside.go`): a second picture takes the line from nobody,
not from another screen, a recording, an app or the first picture of its own screen. It has the line only when nobody does, or for the picture whose place it takes, or for the next stretch of the archive. It never gets a sheet that offers to stop something, on a
screen that comes first either. What it can show is what is in the house: a recording (also one that still runs), a film or episode whose copy is here, the hours of a channel on the reel, a channel that somebody else has on the line (it joins).
`GET /api/play/{id}/beside` lists just those, for a picker.

| Case | What happens | Words |
|---|---|---|
| A second picture would need the line | It is not opened; the pictures that are on stay | "The provider connection is busy. Choose a video already saved on the server." |
| A fifth picture | Not opened | "This device can play up to four videos. Close one to add another." |
| A second picture whose picture would have to be converted while another is | Not opened: it could make the first one stutter. When the first one turns out to need converting, also after it has answered, the second one stops instead | "The server is already converting a video. Choose one that plays without conversion." |
| The first picture changes channel while a second one shows the same channel | The second one stays, with what is on the disk | "The live stream for *ESPN* ended. Playback stops when the live TV buffer runs out." |
| The small picture is made the large one (`front`) | From then on it is the first one, which gets the line like any press, and what was large is a second picture | none |
| It then changes to a channel while the small one had the line | The channel comes in for it; the small one plays what is on the disk | "The live stream for *ESPN* ended. Playback stops when the live TV buffer runs out." |
| The first picture ends while a second one shows the same channel | It goes on coming in for the second one, which now counts as the one that brings it in | none |
| Another screen takes the line | The pictures that needed it end, with the words that screen would read; recordings and films go on | as for any screen |
| A second picture of a film whose rest has yet to come in | Refused while another picture of the screen brings something in or somebody else has the line: only what is all here stands beside | the sentence for needing the line |
| A film beside others runs to the end of what is here | It holds and waits. It asks nobody and takes nothing | "The rest of *Dune* is waiting for *ESPN* to finish." **Remind me** |
| A locked channel, a child | The same rules as for a first picture | as there |
| Nobody has pressed anything for the chosen time | "Still watching?" is asked once for the screen, not for each picture; a press on any counts for all, and without an answer all stop | "Still watching?" **Yes** |
| The screen goes silent | All of its pictures end | none |
| The disk of the server is nearly full, so the reel is shorter than it is set to be | A screen that plays a channel or the reel is told once (`Session.live.room`, `BeatReply.live.room`); grown-ups read it with the storage | "Server storage is almost full. You can rewind less live TV than usual." |

A second picture counts like a first: its place, its line in the history and what Trakt is told. It is not what the screen is on, so it does not become the screen's last channel.

## Watching privately

`PlayRequest.private`, or a switch for one screen that holds until it is turned off (`PUT /api/private`). A kid's profile can't be private, and a kid's screen never has the switch. Nothing of such a session is written down: no place and no way back to
one, no history, no "Recently watched", no last channel of the screen, no chosen sound or subtitles, nothing the picks go by, and nothing to any outside service: Trakt is not told that it plays or that it was finished (turned on while something plays, what was said to be playing is taken back as paused), and subtitles are not looked for by themselves. A search for subtitles that somebody presses goes to OpenSubtitles all the same. Nothing comes in ahead of it (the next episode). A grown-up can still end it.

What is still there, and for whom:

- **The line.** Everybody else reads that something is on, and on which screen, not what: the lamp says "*Desk*: something", the sheet "*Sam* is watching something on *Desk*", and there is no card and no button to join. Grown-ups can stop it.
- **Beside somebody who watches the same openly**, the private screen is not named as one of the watchers. A sentence about stopping it says "another screen".
- **The house log** has that something private was on, with who and on which screen and when, never what. That holds after they have gone, for as long as the line still has the stream, and so does what the line and the list of what can stand beside say.
- **The sheet** about it names no kind either: no "movie" or "show", and nothing about children.
- **The disk.** What came in is in the house like anything else: a film stands under "Saved on server", a channel's hours are on the reel, and anybody who may watch them can. Nothing says who watched them. A recording a private viewer watches is not protected by
  that from being tidied away with its series, or by the days somebody gave it.
- **The provider, and the server's own logs** see what they always see: which stream was opened. Logs name no person.
- **The switch turned on while something plays** counts from that moment; what was written before stays.

## Another app on the box

`PlayRequest.external` asks for an address that another app, such as VLC, opens ([API.md](API.md), "Another app plays it"). A child's holds none of the earlier hours of a channel that were not for them, as on their own page. A channel that a PIN opened goes on when the time of the PIN is over. The session has the line, the locks and the kid rules of whoever asked for it at that moment, and ends what the screen played
before. It sends no beats: it lives while something is fetched, two minutes without for a channel and ten for the rest. A connection that only stands open is nothing fetched (rule 12). It ends when somebody else is picked on the screen, when the screen
signs out, when the channel is locked there or what is on stops being for that child, after the screen's "Still watching?" time (nobody can be asked), and at the next press on the screen. The address is good for nothing afterwards.

## Taken from the TV

Somebody in front of a TV whose channel was taken cannot be asked and cannot take it back: its app is turned away for as long as the browser watches. So this is the one case the
house looks after by itself. A TV with our own app on it, a screen that comes first, is kept out in the same way and for the same time. It can ask, and it is seen directly when somebody there wants the line.

- **It takes two presses.** The first shows what it costs, the second says **Stop the living room TV now**, and **Leave it on** stands where the finger has just been.
- **The house says who waits.** While something is kept from the TV, the lamp and every page of the house read "*Living room TV* is waiting" when its app has asked in the last 45 s and was
  turned away, with "It keeps trying to play *Tumble* while the connection is busy." Otherwise it is "Playback on *the living room TV* was interrupted.", with what is known: "Last request at 7:42 PM.",
  "No new requests from that device." or "Tallylamp can't tell whether the other device is still waiting." How that is known: [DISPATCHARR.md](DISPATCHARR.md). On a screen of ours it is a press, so it says "Someone on that device wants to watch *Tumble*." It is
  waiting for 45 s after that, and for as long as **Notify me when available** was chosen there and the screen is on.
- **Return connection** is one press away, for every grown-up and for whoever is watching. They are told once in the picture too, when it has been waiting for 45 s, or at once when it was a press. What played stops with its place kept:
  "*Sam* returned the connection to *the living room TV*." A movie plays on from what is here. A screen of ours that had asked is told, also when the line comes free by itself: "*Sam* released the connection. *ESPN* can start now."
- **It is not kept for ever.** When the program is over that it was taken for (the next one when that is within ten minutes; an hour without listings, four at most), whoever is watching is asked:
  "*News at Nine* is over. *Living room TV* is waiting to stream." **Return connection** · **Keep watching**, one minute. *Keep watching* is good until the next program is over. Without an answer
  the TV gets the line when it asks: our stream is opened again in its user's name. When it is known that nobody waits, nobody is asked, and the same happens. A screen of ours on which somebody waits has nothing that asks again by itself, so
  without an answer it is given the line.

## Recordings and the archive

A recording opens its stream like everybody else, in the TV user's name when that is set, so the TV can take it at any moment, a must-have one too. What it has missed when its time is over,
because of the TV, a provider that broke off or a server that was down, is fetched from the channel's archive: five minutes after the end, when nobody needs the line, as background
work that yields to everybody. The pieces are laid by the time they were on air. What the archive sends of a stretch that is here already is left out, so a join is off by a few
seconds at most. What comes after the end counts as missing too, because it is there for programs that run over.

It is told in advance: a series says whether its channel has an archive, and what happens without one. An archive that answers six times and has nothing more is believed; one that does not answer is
asked until the days it keeps are over. The hours set for movies hold for this as well, and a household that wants no movies in advance still gets its recordings.

## How long a source gets

A small server on a busy box takes 8 s to answer what another answers in one. If every variant got the same few seconds, each would be given up in turn, the next would start from
nothing, and nothing would ever play. So the house learns what its server usually takes to send the first bytes, for live, films and the archive apart, and keeps it (`internal/play/pace.go`).

- The first variant gets twice that, never under 6 s; 10 s while nothing is known yet. After a time when nothing came from anywhere, the next time gets half as much again.
- A variant that says no, or breaks off twice without a picture, is left at once.
- One that has begun to send is not given up: it has until 43 s after the press, the others never get their turn, and the card says "The picture is taking longer than usual". A variant that could not answer in the time that is left is not begun; the one before it gets the time.
- A variant that stayed silent while another one answered is tried last for 10 minutes. When all were silent, that says nothing about any of them.

## Our own tail

An engine learns that we have hung up when it next writes to us, and until then our last stream counts and everybody is turned away: a movie at once, a channel after 3 s.
That is a moment after a movie (Dispatcharr writes all the time), a second or more after a request we gave up before the provider had answered it (a jump, and then the next episode),
and up to 6 s after a channel (it writes a megabyte at a time). So for 8 s after a stream of ours has ended:

- A refusal is taken for our own tail. It is asked again after 0.2, 0.4, 0.7, 1.1, 1.7, 2.5 and then every 1.2 s, one request at a time, and nobody is told more than "Switching streams".
- The engine is told, where it can be: Tallylamp has Dispatcharr stop the client that has just hung up, which takes 0.2 s instead of 2 to 5 (docs/DISPATCHARR.md).
- What the engine still lists of ours is ours, in whoever's name it was opened, and also when it lists the channel with nobody on it any more.
- If another app is seen in the meantime, the asking ends and the sheet names it. If it still says no after the 8 s, it is somebody who cannot be seen.

The same holds for a stream of another app that was stopped by a confirmation. A channel the engine lists with nobody on it is somebody who is only just coming on, or one that
everybody has left: nothing is opened over it in the TV's name for 3 s, and after that it is treated like what was left on (rule 12).

## How it is enforced

`line.Gate` wraps the only opener of provider media. It opens nothing without the current grant for that source, closes the last connection
before the next one under the same grant, cancels an opening the moment its grant is revoked, and cuts the connection when a holder does not
let go. A holder that misbehaves can lose its own stream, never cause a second one. Another app's stream is stopped 0.3 s after our own request
went out, and not at all when it never does.

A grant owns its network connections: whatever opens media hands each one over as it is made. When the grant ends they are closed right there, and
one that is made a moment too late is closed before anything is sent on it. So the line is given to the next holder when the last connection is
known to be gone, never because some time has passed. With an opener that does not hand them over, the line stays taken until its closing has returned.

With the TV's login set, an ordinary stream is opened in the TV user's name. The engine would end the TV's stream for ours just as it ends ours for the
TV's, so the gate asks who is on right before each opening, and opens nothing there while another app is on something else. When the engine ends such a stream, it
looks again at once and for six seconds more, which is longer than a TV app needs to come back: whoever shows up has the line, the grant is over
(`LineEnd.To`), and nothing is opened again. If nobody shows up the stream comes back. If the engine does not answer, our own user is the one that cannot hurt
anybody.

Background work asks for the line like everybody else and is refused outside the hours of `House.fetchFrom` and `fetchTo`, unless the TV rule is known to work.

At night the house also opens films by itself: a glance reads the header of one, and a listen takes half a minute of sound and some pictures at two or four places of one whose sound has no
name. Both are background work of the lowest kind: they claim the line as a film brought in ahead does, are in no log, end at once when anybody wants the line or the film, and keep
nothing. Who presses play on that very film gets the line claimed anew in their own name, so that they are asked about like anybody who watches. A listen gives the line back before the
recognizer runs, and never holds it past seven.

The view of other apps is asked for before a claim is refused, around every change, every 5 s while a screen is open (15 s while we have the
line), and by a bare `GET /api/line` when nobody has looked for 6 s, which is how home automation asks. Never otherwise.

## Events the machine must survive

Two claims in the same instant; a claim during release; a grant revoked twice; a holder that never releases (forced after 3 s); the engine
reporting an error; the engine reporting our own stream as someone else's; another app grabbing the line between our release and our open;
a recording starting while a person is being asked; restart with a stale grant; two screens that come first, each trying one source after another (whoever pressed later has it); two movies on
them, each short of its rest (neither takes it from the other). Each has a test, and `TestNeverTwoConnections` drives thousands
of random households, most of them with such screens, through all of them: `go test ./internal/line -runs 20000`, or `-seed N` to repeat one.

## The house log

Every change of hands is kept for 30 days (who, what, when, how it ended) and shown in Settings, Activity log, to grown-ups, who can clear it. It settles arguments between them and is no
record of what a child does: every child goes by "Children", nothing is counted, and what somebody was refused is not written down.
