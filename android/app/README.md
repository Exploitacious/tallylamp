# The app

> The screens of the TV app and what holds them: how to add a page, what a page may use, and how to try it. What the app knows without
> Android is in [core](../README.md); the player is in [player](../player/README.md). The look is [docs/DESIGN.md](../../docs/DESIGN.md).

## Where things are

| Package | Holds |
|---|---|
| `box` | `Tv`, the one of everything for as long as the process lives: files, settings, the house (`Hub`), the player's owner, where somebody is, the life of the app. `Updates` |
| `play` | `BoxPlayer`, the player as the tuner knows it; what a person chose in the player's words; what the box says it can do (`Caps`) |
| `frame` | `Shell` (what lies over what), `KeyDesk` (every key), `PictureSlot` (where the one picture is), `PageFrame`, `MainRail` |
| `look` | colors, type, distances and movement, from the settings of this screen |
| `kit` | what pages are made of: buttons, tiles, shelves, rows, sheets, the PIN pad, notices, the tuning card, QR codes |
| `remind` | reminders: the box's alarms, the card, the same card over another app |
| `watch`, `guide`, `home`, `titles`, `search`, `library`, `recordings`, `settings`, `people` | the pages, each in a package of its own |

`MainActivity` has the window and the surface and nothing that has to outlive them.

## Add a page

1. Where it is, is a `Page` in `core/pages/Pages.kt`, with an `id` that names it. Its place in Back needs no code: the rules stand at `Pages`.
2. A composable in a package of its own, and one line in `PageOf` (`frame/Shell.kt`). A place in the menu is one line in `MainRail`.
3. Most pages begin with `PageFrame(page, title) { … }`: the menu, the title and the small picture. One that is laid out by itself puts a `SmallPicture` or a `PictureSlot` where
   it wants the picture. **A page draws no background**: the glass is the shell's, and the picture may lie in front of it.

```kotlin
@Composable
fun MoviesPage() {
    val tv = LocalTv.current                       // go somewhere: tv.open(Page.Title(key)); play and show it: tv.watch(card)
    val hub = LocalHub.current                     // ask the house: hub.client.browse(…); hub.changed says when to ask again
    PageFrame(Page.Movies, "Movies") {
        Shelf("new", "New movies", cards, { tv.open(Page.Title(it.key)) }, shape = Shape.POSTER, begins = true, onHold = ::menu)
    }
}
```

What holds on every page:

- **Focus.** Something always has it. Give what can be pressed a name (`Modifier.focusName("season/2")`) and it has focus again when somebody comes back, also after the page was away. `begins = true` is
  where a page starts; `Shelf` does all that by itself. Scroll state goes into `rememberSaveable`, as `rememberLazyListState` does.
- **Keys.** On a page they move focus. A place that is driven by keys says so with `TakesKeys(Place.GUIDE) { run -> … }` and is given actions from the table a person can change; return true for what you did, and
  everything else is done as everywhere (`Deeds`). A place of `null` gives the keys back to focus, for a list over the picture.
- **What lies over a page** is a sheet: `tv.sheets.show("menu") { SideSheet("Harbor News") { ListRow(…) } }`. Back closes it and focus goes back. Holding OK opens one, everywhere.
- **No colors and no sizes of letters** in a page: `look.tones`, `look.type`, `look.space`. What the kit lacks goes into the kit, with a place in the gallery.
- **Words** follow docs/DESIGN.md. A failure is `Failed.say`, as it came. Something done is `tv.notices.say(…)`; something taken away is `tv.notices.undo(…)` and really goes six seconds later.
- **Settings** are `tv.settings.state` and `All.Guide.hours`; choosing is `tv.settings.choose(All.Guide.hours, 4)`, for one channel alone with its key as the third argument. A new one is one line in
  `core/settings/All.kt`, and its page, its place in the house and the merge of two changes come with it. Its `id` never changes.
- **Time.** `LocalNow` is the time for bars and minutes; it moves every ten seconds. The tuner's times go by `BoxClock.now`.

## The picture

There is one surface. `PictureSlot` says where it is and how large; without a slot the picture lies under the page's glass, and on `Page.Watching` it is all of the screen. It is never made anew, and never covered by a second
one. A slot goes with its page.

## Recordings and reminders

What can be done about a recording, and in which words it is said, is `tv.keeping` (`recordings/Keeping.kt`), from any page: `record(channel, program)`, `record(key, start, stop, title)`, `stops(recording)`, `ownTime(OwnTime.of(card, program, says))`
for the form of a time of one's own, `show(rule = …)` for a show by its rule, `remind(card, start, title)` and `remindAt(card)`. How recordings are sorted, what a child is not offered and what the forms send is in
`tallylamp.core.keep`, tested without a TV.

A reminder is the house's; when it rings is the box's own alarm, set anew with every change (`reminders` on the event stream), at the start of the box and every half hour. `tallylamp.core.remind` decides which card is due and what
happens when nobody answers. With "And then: the channel changes" it changes as the program begins, never minutes before, and never when somebody else would lose the picture.

## Settings

The page draws `All` by its groups and `Kind`; `Panels.kt` adds what belongs to the house or the box. **A setting that nothing reads is not shown.** Those stand in `core/settings/Idle.kt`, and actions no page does yet in
`core/keys/Offers.kt`. `SettingsInUseTest` looks through the sources and says what to take out when somebody has built on: after a merge that is the first thing to run.

No arrow changes anything on that page: Left always leads back to the groups. One of several, or a number, opens in the middle of the page beside the picture; a long row of numbers is a dial. A lock on the settings asks
for the PIN of whoever is there, and the house checks it (`POST /api/profile`).

## Start by itself

| Wanted | How | What the box has to allow |
|---|---|---|
| when the box starts | `Starts` hears `BOOT_COMPLETED` | to draw over other apps |
| when the box wakes up | `WakeWatch`, a service in a small process of its own that is there only while this is on. Android tells of the screen only to who is running | the same |
| a reminder over another app, or out of sleep | the alarm, `OverOthers`, `WakesActivity` | the same |
| again after an update | `Starts` hears `MY_PACKAGE_REPLACED` | the same |

From Android 10 on that one leave is what an app needs to come to the front by itself. Settings, This TV leads to the box's own page for it. Where a box has none:

```sh
adb shell appops set io.github.exploitacious.tallylamp SYSTEM_ALERT_WINDOW allow
```

**No accessibility service is needed**, and there is none. If the app was in front as the box went to sleep it is in front as it wakes up, without any of this. Pressing Home on the remote to wake a box makes Android hold back every other
app for up to five seconds: then ours comes after that. From Android 15 on Google wants a window of the app to be on the screen for this; the Shield has 11.

## Try it

```sh
./gradlew :app:testDebugUnitTest                                       # the rules that need no device
./gradlew :app:assembleDebug :app:assembleDebugAndroidTest             # then, with an emulator or a box:
app/evening.sh -s emulator-5554 -o /tmp/shots                          # a first evening against the real server and cmd/fakepanel, with pictures
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.RecordingsOnTvTest,tallylamp.tv.SettingsOnTvTest,tallylamp.tv.RemindersOnTvTest,tallylamp.tv.LifeTest
app/evening.sh -r tallylamp.tv.BeforeARestartTest                      # the box is really started anew, and the app has to be in front
app/evening.sh -u newer.apk tallylamp.tv.UpdateTest                    # an update through the box's own Install, with one built with -PversionCode=2
adb shell am instrument -w -e class tallylamp.tv.KitOnTvTest io.github.exploitacious.tallylamp.test/androidx.test.runner.AndroidJUnitRunner
```

"Tallylamp gallery" in debug builds shows everything in the kit. The device tests press keys as a remote does and read the screen as somebody does who cannot see it (`Hands`); they use no test clock, because holds, zaps and
timeouts are about real time.

The typeface is Archivo (SIL Open Font License, `assets/licenses`); `font.sh` makes the TTF from the web app's file.

## Give it out

```sh
./gradlew :app:assembleRelease -PversionCode=7
```

It is signed when a key is configured outside of the repo, and unsigned otherwise. `TALLYLAMP_KEYSTORE_PROPERTIES`, or `tallylampKeystore` in `~/.gradle/gradle.properties`, names a file with `storeFile`, `storePassword`,
`keyAlias` and `keyPassword`; or the environment has `TALLYLAMP_KEY_STORE_FILE`, `TALLYLAMP_KEY_STORE_PASSWORD`, `TALLYLAMP_KEY_KEY_ALIAS` and `TALLYLAMP_KEY_KEY_PASSWORD`. A box takes an update only when it is signed with the
same key as what it has. Copied into the server's app folder ([docs/API.md](../../docs/API.md), "The TV app") it is offered to every TV; the version code has to rise.
