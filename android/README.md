# Tallylamp for Android TV

> The TV app: how it is put together, how to build and test it, and what is generated. What it plays from is the server in this
> repo ([ARCHITECTURE.md](../ARCHITECTURE.md)); the routes are in [docs/API.md](../docs/API.md).

## Modules

| Module | Holds | Needs |
|---|---|---|
| `core` | everything that is not Android: the contract, the client, tuning. Pure Kotlin, tested on the JVM in seconds | OkHttp, kotlinx.serialization, coroutines |
| `player` | the one player and its surface ([player/README.md](player/README.md)) | Media3 |
| `app` | the application: the frame, the screens, what is kept on the box ([app/README.md](app/README.md) says how to add a page) | `core`, `player`, Compose |

`core` never imports `android.*`. What it needs of the box comes in through small interfaces.

| Package in `core` | What it is |
|---|---|
| `tallylamp.core.wire` | the types of the contract, **generated**: nothing in that directory is written by hand |
| `tallylamp.core.house` | the server at one address: `HouseClient` (routes, answers, sign-in), `EventLink` (what the house tells without being asked), `pairing` (letting a screen in with a code) |
| `tallylamp.core.settings` | everything that can be chosen on a screen, once, with its words (`All`), and how that is kept in step with the house (`SettingsKeeper`) |
| `tallylamp.core.pages` | where somebody can be, the rules of Back (`Pages`), and how the app comes up (`Start`) |
| `tallylamp.core.watch` | what lies over the full picture, without its drawing: the rows of the bar and which of their things has the focus, the line of time, a key that is held on it, facts in words, the sleep timer, what comes after a film |
| `tallylamp.core.browse` | what the pages of films, games and search go by, as rules without a screen: what the menu of every kind of thing offers (`Menus`, also for the guide), what keeps still, the next episode, a wall's filters, sentence and dial, a night of games as a board, and search from letter to letter |
| `tallylamp.core.words` | times, days, lengths and amounts in words (`Say`), as the web app writes them |
| `tallylamp.core.keep` | recordings: how they are shelved, what can be done with each, and times of one's own |
| `tallylamp.core.pictures` | several pictures without their players: where they stand and what an arrow leads to (`Tiles`), what each menu offers, what can stand beside what is on, when this box cannot keep up (`Strain`), and the last set |
| `tallylamp.core.launcher` | what stands on the box's own home screen, for whom and in which order (`Choosing`), what a word in the launcher means (`Kept`), and what has to be written so that it says so (`changes`, `weights`) |
| `tallylamp.core.remind`, `locks` | when a reminder's card is due and whether the channel may change by itself; what stands before the settings, by what the house says of its locks |
| `tallylamp.core.logs` | what of a failure may be written down, and whether a house is in this network |
| `tallylamp.core.guide` | the guide without its drawing: the cursor, what is in sight, the pages that are here and those that are asked for (`GuideGrid` puts them together), groups, marks, what OK and Left come to, the copy on the box |
| `tallylamp.core.keys`, `display` | what a key means, which mode a television should be in |
| `tallylamp.core.tune` | `Tuner`: from a key on the remote to the last word to the server. Beside it: `Seat` (what the screen is at), `Telling` (beats), `LastWords` (what nobody has heard yet), `Been` (channels to go back to), `Numbers`, `Prompts` |

## Build and test

JDK 21 and the Android SDK (platform 37.1). `ANDROID_HOME` says where that is, or `sdk.dir` in `local.properties`.

```sh
cd android
./gradlew :core:test                # the rules, in virtual time
./gradlew :player:testDebugUnitTest :app:testDebugUnitTest
./gradlew :app:assembleDebug        # app/build/outputs/apk/debug/app-debug.apk
app/evening.sh                      # an evening on an emulator or a box ([app/README.md](app/README.md))
app/evening.sh -t                   # the tiles on the box's home screen, each pressed with the app closed
./gradlew :core:houseTest           # an evening against the real server and cmd/fakepanel; needs Go and ffmpeg, takes a minute or two
```

CI runs the first three. `houseTest` is not part of `check`: run it after changing how the app and the server talk to each other.

## The contract

`internal/api/types.go` and `internal/model` are the only place where a field is named. From them come the TypeScript types (tygo) and the
Kotlin ones (`cmd/genwire`), both by `make types`; `make types-check`, part of `make quick`, fails when somebody forgot that.

- A field that may be absent has a default. Absent means unknown.
- Words of an enumeration are text, with constants beside them (`HueNews`). A word from a newer server is no error, and neither is a field or
  an event: an app that was installed long ago keeps working.
- Times are unix seconds, except in types of `internal/model`, where they are RFC 3339 text as they come.
- In requests, what has its default is left out, unless Go would read "missing" as something else than "empty".

`core/src/test/resources/golden` holds what the server really answers, written by its own tests and read by `GoldenTest`:

```sh
go test ./internal/app -run Golden            # compares
go test ./internal/app -run Golden -update    # writes them anew; then run ./gradlew :core:test
```

When one of them changes, an app that is installed meets that change. Look at the difference before you commit it.

## Talking to the house

```kotlin
val house = HouseClient(address, cookies)          // cookies: a CookieStore over the app's private storage
house.pairing("Living room TV").collect { step -> … }   // Code (show it, and a QR code of `at`), Trouble, In
when (val home = house.home()) {
    is Good -> show(home.value)                    // home.same: nothing has changed since it was last asked
    is Failed -> say(home.say)                     // Refused, Unreachable or Garbled; the words are for people
}
```

- Nothing throws but cancellation. Somebody else having the line is a value too: `PlayAnswer.Asked`.
- `house.http` has the sign-in and the connections. Pictures (`house.image(id, pixels)`) and media go through it; give media a read timeout of
  50 s or more, because the server holds a first playlist until there is a picture.
- `EventLink(house)`: collect `events`, then keep `run()` going for as long as the app is on the screen. Tell it `networkBack()`.

## Tuning

`Tuner` is a state machine on one thread, in the app the main one. Keys come in as calls, the player reports what became of them, the house tells its
part, and `state` is the one thing a screen draws from.

```kotlin
val tuner = Tuner(scope, house, player, link.events, memory, clock, who = boot.profile!!.id) { probedCaps }
tuner.ring = Ring { key, by -> guide.neighbour(key, by) }   // the group a channel was picked from
```

| It needs | From |
|---|---|
| `TunePlayer` | the one player of the app. It speaks the server's time: seconds of a film, unix seconds of a channel. It says too when somebody else paused it: `Stood` and `WentOn`, by a person (a media key that went through the system) or not (another app took the sound) |
| `TuneMemory` | a small file on the box for each person: the last channel, the one before, recent ones, what was on, and what the house has not heard about a place. A write is whole or not at all |
| `TuneClock` | `elapsedRealtime`, which goes on in sleep, and the wall clock, which is believed only until the house has said what time it is |

What it takes care of, each with a test of that name in `core/src/test/kotlin/tallylamp/core/tune`:

- **Zapping.** The first press tunes at once. Presses within 350 ms of the one before, and a key that is held down, only name the channel, and it is
  asked for when they stop. A newer press takes back an older one that has no answer yet. What was on plays on until the server has the new one.
- **No place is lost.** What the house has not heard is written down before it is said, and said again until it was answered (`LastWords`), before the same title is asked for. A program from the past has
  its place on the box alone, which is written every 5 s. `PlacesTest` plays random evenings with crashes, cuts of the power, wrong clocks, lost answers and two people, and holds every place against
  what was really seen; `EVENINGS=5000 ./gradlew :core:test --tests '*PlacesTest*'` looks further than CI does.
- **Several people.** `tuner.change { … }` goes around the call that chooses a profile, because the house takes a word for that of whoever is on the screen when it comes. What the box remembers is each
  person's own, and so is what was not heard: it waits until they are back.
- **Whose place it is.** Beats every 5 s and at once on a pause, a seek and the end, numbered, one at a time. What somebody did (`act`) is told until it was
  heard, with how long ago it was. What the screen does by itself says `again`.
- **Live, and an archive.** A program that is still on can come from the provider's archive (`LiveInfo.now`). That has a moment a minute or two after it was on air, so it is never live: how late somebody is counts
  from now, `toLive` opens the channel itself, and where the archive ends the tuner goes on live before the picture stands, and says so. Back from a channel that has just come on ends where the reel begins, while no archive has
  what was before; whoever goes on pressing comes into the archive.
- **A channel that does not come.** The arrows go on from it as from any other. It is asked for again after 6 s and then ever more rarely, by itself and only on a free line, and the words on the screen stay as they are until there is a
  picture (`Trouble.again`). A channel that has stopped sending says so and goes on where it stands; opened anew it would play its last seconds twice.
- **What is locked.** Somebody who picks a locked channel, or types its number, is asked for a PIN (`TunerState.shut`), while what was on goes on: `unlocked` goes there with the same request, `dismiss` leaves everything as it was. For the arrows it is a stop like any
  other, `trouble` with the code `locked`: the last channel does not play on behind it, and nothing is tried again by itself.
- **Numbers.** `toNumber` sends a typed number somewhere else than to its channel, as the guide does. All of number entry is `digit`, `take`, `eraseDigit` and `state.typed`, which shows what the digits can become. Whoever reads the keys only says which digit was pressed.
- **The channel before, and recent ones.** A channel counts after half a minute. One that was picked, and not passed, is worth going back to at once. The way back never
  leads to where they are: after a look at the next channel it is the one before both.
- **On through the archive.** What follows a stretch of the past (`LiveInfo.after`) is opened beside it 20 s before its end and taken over just before, so nobody waits at the border (`onward`). Whoever pauses or goes back there does not want it, and
  it is let go of.
- **Privately.** While `TuneSettings.private` is on, or what plays is private, the box's memory stays as it was before; afterwards the previous channel, the recent ones and the last are those again. A reconnect stays private.
- **Beside others.** With `beside` a tuner is one of several of a screen: it says whose neighbor it is, and which one the screen is on (`PlayRequest.front`). `lifts` and `puts` move a running session from one to another, with its place, its count of beats and
  what somebody did; the house hears nothing of it.
- **Another app.** `handOut` ends what is on with its last word and gives the session with the address for the other one; no beat is sent for that.
- **Being stopped, and other people.** What somebody stopped stays stopped. A question lies over what is on, which goes on. Ending the picture of somebody
  who cannot be asked takes two presses.
- **A network that goes.** It is said, tried again by itself, and a channel comes back live. No picture stands still without a pause or a word. What somebody does meanwhile (pause, go somewhere) holds when it is back.
- **Coming to the front.** `inFront` says that the app is there, whatever comes on in it or not. Only then is a phone listened to, and the line given back when it is left.
- **Leaving and sleeping.** `appHidden` and `screenAsleep` give the line back at once. A box that wakes by itself never takes a line that somebody has, and
  runs no film for an empty room: it opens it anew where they were, and there it stands until somebody presses Play. A channel that was watched from more than a minute before comes back at that moment for three hours, and then at now.

## Rules

Those of the repo ([AGENTS.md](../AGENTS.md)) hold here too: no real providers, channels or addresses, also in tests; comments say why; words on the screen
follow [docs/DESIGN.md](../docs/DESIGN.md).
