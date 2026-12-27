# The player of the TV app

> One Media3 player and one surface for as long as the app is on the screen, and the probe that measures a real box with it.
> What it plays comes from the server: [docs/API.md](../../docs/API.md), "Playing, in detail".

`TvPlayer` is told what to play and says in one immutable `PlayerState` what became of it. It knows no channels, sessions or
line; those are its owner's. Media3 does not show through: nothing outside this module imports it.

```kotlin
val player = TvPlayer(activity)                       // follows the activity: lets go of everything when it stops
AndroidView({ player.frame })                         // put it into the screen once; change its size and place, never make it anew
player.play(Play(url, Form.HLS, live = true, facts = Facts(1920, 1080, 29.97, interlaced = true), tag = session.id), pressed)
player.state.collect { s -> … }                       // s.tag says which play it is about
```

What its owner has to see to:

- **`Asked`.** Play, pause and a jump that come from outside (a voice, a headset, the box's own bar, a media key no screen took) are asked of the owner, and the
  player does nothing about them by itself. When another app takes the sound for good the player stands at once and says `pause()` too. Whoever keeps an
  idea of its own of what goes on, as `Tuner` does, does there what a press does. Without an owner (`asked = null`) the player does it itself.
- **`PlayerState.at` can be -1**, but only before a `Play` has shown what is in it. The server takes a negative place for the beginning: never tell it on. While the
  player opens the same thing again to help itself, and when it fails, `at`, `unit` and the tracks are the last ones known.
- **PAUSED with `wanted`** means that another app has the sound for a moment. It goes on by itself and nothing needs to be done.
- What somebody picked by hand and the speed stay when the player helps itself, and end with the next `play()`.

| File | Holds |
|---|---|
| `Play`, `PlayerState`, `Trouble` | the words between the player and its owner |
| `TvPlayer` | the player itself: handing over, following the screen's rate, helping itself, telling |
| `Warm` | the first playlist and piece of a channel, fetched while the last one still plays |
| `Reel` | which moment every piece of a playlist shows |
| `Pieces`, `Sources` | how pieces and files are opened; captions |
| `Teletext` | subtitles that are pages of teletext, which the library does not read: the pages the table names, each a track |
| `Laid` | subtitles beside the picture, each a file of its own: read and drawn here |
| `Asking`, and `Patience` in `Trouble` | how long a request is tried again, and what a failure is called |
| `Selector`, `Choice`, `Tongues` | which sound and words play |
| `Sounds` | passing on, two channels, louder, earlier and later |
| `ScreenRate`, `Rates` | the rate of the screen. `ModeChooser` says which mode; `PlainModes` is a simple one |
| `Stock`, `Buffering`, `Played` | how much is kept in memory, ahead and of what was just played |
| `Beginning` | when the first picture of a channel begins to move |
| `Frame` | the surface, its shape, and the words over it |
| `Abilities` | what this box, its screen and its receiver can do |

## What has to stay

- **No black between channels.** Nothing calls `stop()` or clears the surface on the way from one thing to the next. The old picture runs on
  from memory until the first piece of the new one is here (`Between.PLAY_ON`), stands still, or, for who wants it, gives way to black.
- **Media3 never sees a date.** It places its whole list by the first date it reads. A reel holds visits with hours between them, so the
  list would jump when an old one leaves it, or with a delta update after a break, and the channel would stand still for good. The dates
  are taken out of the text and kept in `Reel`.
- **One stop, never two.** A channel moves as soon as there is enough of it, which is at once where a sender gives ten seconds in the beginning. A few give less than plays in their first eight. There the first picture stands until what is here
  carries it through, five seconds at most, and the clock runs 3 % slower until something is in hand (`Beginning`; not where the receiver unpacks the sound, which knows one speed). Whoever jumps somewhere waits for nothing more than a picture.
- **What was played stays for half a minute**, and never takes more than a third of the memory (`Played`): the library itself can only keep so many seconds, whatever they weigh. A jump to a place that is not here ends at a whole picture up to
  ten seconds before it or four after it: in a large film the way from there to the very frame is a hundred megabytes.
- **An error can be late.** The server ends the old session when it opens the new one. What the player says of that may arrive when the new one is on.
- **Sound that is passed on** cannot be mixed, made louder or played faster. It can be shifted, because only its time changes.
- **Words beside the picture never open it anew.** The library merges a subtitle file into the film, and would have to open all of it again for one that is added, moved or taken away; one that does not
  come would stop the film. `Laid` reads them by themselves and draws them by the place the film is at. `TvPlayer.lay` changes which there are, and they are chosen with the tracks of the film (`Choice`).
- **Of several streams of one type in a channel the library reads one**, that with the lowest PID: it counts by type in HLS. So of several sound tracks the address says which (`?sound=`), and of
  subtitles as pictures in streams of their own only the first is offered. Several languages in one stream are all there.
- **The rate of the screen** is changed through the window's mode, and sound waits two seconds more. Media3's own way does nothing on Android 11. A rate that
  was asked for ends with what it was for: the next film or channel that is not followed, or that nothing suits, gets the box's own back; a channel after
  `liveAfterMs`, so that surfing never turns the screen dark. What the box's own is cannot be read while the television is on its way back.
- **A picture and its frame come together.** Media3 tells a new size after the picture has gone to the screen, and the frame followed 13 to 140 ms later. Now the
  first picture of another shape waits for the round of the screen in which the frame is laid out (`PictureFrame.await`), a sixtieth of a second at most when the main
  thread is free. Waiting until the frame is drawn is worse: the last picture is then squeezed for as long. `dumpsys SurfaceFlinger --latency` says when each was seen.
- **The activity handles changes of its size itself** (`configChanges` in the manifest). Without that the system makes it anew on the way into the corner
  of the screen, and the picture ends there.
- **A surface inside Compose** needs an `AndroidView` of its own. In an old layout that is filled later it never comes to be.

## Sound a box cannot unpack

`Abilities.unpacks` and `passes` say what is heard here; the owner puts it into the caps, and the server converts the rest. MPEG layer 2, which many
European channels send, has no decoder in plain Android TV. The codec list of the Shield, as LineageOS keeps it, names one
(`OMX.Nvidia.mp2.decoder`); the probe says whether a real one has it. Where it is missing the server makes AAC of it, as it does today for everybody. The next step, should that ever be too slow, is a
small decoder of our own: layer 2 is a filter bank and a table, and minimp3 (CC0) has it. Not the packaged FFmpeg ones, which are GPL.

## Tests

```sh
./gradlew :player:testDebugUnitTest             # the rules
ANDROID_SERIAL=emulator-5554 ./gradlew :player:connectedDebugAndroidTest     # a real player on a running emulator or box, against a server that misbehaves
```

`src/androidTest/make-media.py` makes the media for the second ones, with captions of both kinds and subtitles that are pictures.

## The probe

"Tallylamp probe" is in debug builds, and in the build type `probe`, which is shrunk and compiled like a release, lies beside the app, and is the
one whose frame times mean something. No release has it.

```sh
./gradlew :app:assembleProbe
adb install -r app/build/outputs/apk/probe/app-probe.apk
adb shell cmd package compile -m speed -f io.github.exploitacious.tallylamp.probe   # as if it had been in use for days
adb shell am start -n io.github.exploitacious.tallylamp.probe/tallylamp.tv.probe.ProbeActivity \
  -e server http://192.168.1.10:9292 -e channels "'Harbor News,River Arts'" -e interlaced "'Harbor Racing'" -e keySeconds 60
adb pull /sdcard/Android/media/io.github.exploitacious.tallylamp.probe/probe.json
```

It shows a code to approve on a phone the first time. Everything runs, one after the other, unless `runs` names some of: `facts`, `keys`, `zaps`, `film`,
`modes`, `interlaced`, `guide`, `shelf`, `decoders`. What makes no sense on a box says "skipped" and why. The numbers are on the screen in short, in
`probe.json` and in the log under `TallylampProbe`.

| Extra | Means |
|---|---|
| `server`, `cookie` | where the house is; the value of the `tallylamp` cookie instead of a code |
| `channels`, `interlaced`, `film` | names or keys. Left out: the first five channels, none, the first film |
| `urls` | `name=address,…`: play these addresses without a server, for a stream as the provider sends it |
| `rounds`, `keySeconds` | how often to go through the channels (2); how long to wait for presses (0: not at all) |

`black` in the numbers is how long the surface was black. What a television does while it changes its rate cannot be seen from inside: `changedMs` is
when the system said it was done. Hold a phone's camera at it for the rest.

`ProbeTest` in `app/src/androidTest` runs the same and takes pictures of the screen; `-Ptests=probe` builds it for the shrunk one.
