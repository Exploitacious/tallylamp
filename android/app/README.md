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
| `cards` | what every page of films, games and channels shares: `Catalogue` (what the house was asked, and what was said here since), `Acts` (what OK and holding OK do with a card), the tiles, and `Stack` |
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

## A page of rows

Home, Movies, Shows, a title's page and My list are a `Stack`: at the top a stage (something large, such as the lead) or the head, which says what has focus and has the small picture, and under it rows. The row with
focus always stands at the same height; the page moves by whole rows, and only by a key.

```kotlin
@Composable
fun NewestPage() = Browsing {                                       // what was said here about cards, the words for times, and Acts
    val acts = LocalActs.current
    val rows = acts.catalogue.shelves(Kind.FILMS).now().orEmpty()   // what was there last in the first frame, and asked again when it is old
    val head = remember { Head() }
    Stack(Page.Movies, stackOf(rows, head, begins = true)) { CardHead(head, "Movies") }
}
```

- **Holding OK** is `acts.menu(card)`: what it offers is `Menus` in core, with a test for each kind of card. A mark is shown in the frame of the press (`Marks`), told to the house, and taken back with its words when it says no.
  What takes something away waits for Undo; the first Down after it goes there.
- **What changes while somebody looks** goes through `Settle` (core): words and progress change, what is gone goes, what is new waits at the end of its row.
- **A long list** is a `WallList` over `LongList` (core): it asks for the pages around what is in sight and forgets the rest, so 91,000 titles are a few hundred cards.
- **A page that can be opened as something else** while it is on the way back (a wall with other filters, another search) keeps what belongs to it with `rememberFor`.
- **Search by voice** uses the speech service of the box (`Ear`). The microphone key of Google's remotes never reaches an app: the system takes it. The button on the page works with any remote, and so does a search key that
  is sent as `KEYCODE_SEARCH`.

## The picture

There is one surface. `PictureSlot` says where it is and how large; without a slot the picture lies under the page's glass, and on `Page.Watching` it is all of the screen. It is never made anew, and never covered by a second
one. A slot goes with its page.

## Try it

```sh
./gradlew :app:testDebugUnitTest                                       # the rules that need no device
./gradlew :app:assembleDebug :app:assembleDebugAndroidTest             # then, with an emulator or a box:
app/evening.sh -s emulator-5554 -o /tmp/shots                          # a first evening against the real server and cmd/fakepanel, with pictures
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.BrowseTest  # home, movies, shows, games, search and my list
app/evening.sh -s emulator-5554 -c full tallylamp.tv.LongWallTest      # a wall as long as a real provider's, with frame times and memory in the log (tag LongWall)
adb shell am instrument -w -e class tallylamp.tv.KitOnTvTest io.github.exploitacious.tallylamp.test/androidx.test.runner.AndroidJUnitRunner
```

"Tallylamp gallery" in debug builds shows everything in the kit. The device tests press keys as a remote does and read the screen as somebody does who cannot see it (`Hands`); they use no test clock, because holds, zaps and
timeouts are about real time. `House` lets the TV in without the first evening and does on a phone what somebody did before.
Frame times of a debug build say nothing: `-b probe`, built with `-Ptests=probe`, runs the same tests on the small, fast build.

The typeface is Archivo (SIL Open Font License, `assets/licenses`); `font.sh` makes the TTF from the web app's file.

## Give it out

```sh
./gradlew :app:assembleRelease -PversionCode=7
```

It is signed when a key is configured outside of the repo, and unsigned otherwise. `TALLYLAMP_KEYSTORE_PROPERTIES`, or `tallylampKeystore` in `~/.gradle/gradle.properties`, names a file with `storeFile`, `storePassword`,
`keyAlias` and `keyPassword`; or the environment has `TALLYLAMP_KEY_STORE_FILE`, `TALLYLAMP_KEY_STORE_PASSWORD`, `TALLYLAMP_KEY_KEY_ALIAS` and `TALLYLAMP_KEY_KEY_PASSWORD`. A box takes an update only when it is signed with the
same key as what it has. Copied into the server's app folder ([docs/API.md](../../docs/API.md), "The TV app") it is offered to every TV; the version code has to rise.
