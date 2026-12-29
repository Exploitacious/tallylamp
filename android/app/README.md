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
| `locks` | whatever waits for a grown-up's PIN: the one pad (`LockDesk`, `tv.locks`), a locked channel in passing, and the page before a TV that asks for a PIN when the app opens |
| `change` | what a grown-up changes about channels and groups with the remote: one small sheet for each thing, many at once, and `Changes`, which tells the house and knows the way back |
| `remind` | reminders: the box's alarms, the card, the same card over another app |
| `pictures` | the pictures beside the large one: small in a corner, or up to four on a page |
| `outside` | other apps of the box that play |
| `words` | the subtitles sheet, and `WordsDesk`: the subtitles the house keeps for what is on, also as they come and go meanwhile |
| `services` | what the house has on the internet, for Settings, Household: Trakt and OpenSubtitles |
| `logs` | `Diary` (what the app notes about itself), `Ends` (how it ended the last time), `LogDesk` (what of that gets to the house, and when) |
| `licenses` | what the app is made with, and `Reader` for any long text |
| `launcher` | the box's own home screen: Watch Next, our row, their pictures, and what a press there opens |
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

- **Sheets that ask the server** use `rememberRead` with `NotYet` (`kit/Reads.kt`) or `asksFor` with `Pending` (`kit/Sheets.kt`): a word while it is on its way, after a failure the server's words with "Try again" and a way out, and `NothingHere` where the answer is empty. `orNull()` in a sheet
  hides a failure behind a spinner that never ends. What is under the last line that can have the ring is never seen on a TV: it is a line, or it stands in the sheet's `foot`.
- **Room for the ring.** It lies outside its thing, and a row or list that scrolls cuts what reaches over its ends: it keeps `look.space.ringRoom` free there.
- **Focus.** Something always has it: when what has it goes away, the ring goes back to what it came from, or to the nearest thing that stays (`FocusMemory`). A sheet that loads, or could not, has a row under the ring (`SheetWaiting`, `Unavailable`, `NothingHere`, `NotYet`, `Pending`), and a form that sends what was typed stays until the server has taken it (`Sending`). Give what can be pressed a name (`Modifier.focusName("season/2")`) and it has focus again when somebody comes back, also after the page was away. `begins = true` is
  where a page starts; `Shelf` does all that by itself. Scroll state goes into `rememberSaveable`, as `rememberLazyListState` does.
- **Keys.** On a page they move focus. A place that is driven by keys says so with `TakesKeys(Place.GUIDE) { run -> … }` and is given actions from the table a person can change; return true for what you did, and
  everything else is done as everywhere (`Deeds`). A place of `null` gives the keys back to focus, for a list over the picture; `leaves` are single keys that focus has all the same, as OK for a button over the picture.
- **The question who is watching.** While `pages.top.gate`, `Tv.open`, `Tv.watch` and `Deeds` do nothing: no key, phone, reminder or other app leads past it. What somebody wanted waits and comes after the answer.
- **What this app says to itself** as it comes to the front is `Tv.comes`, and never an extra of an intent: every app on the box can start `MainActivity`, and nothing is read from what it sends.
- **A child** changes what goes with them (`Person`) and how one channel looks (`Door.childMay`), and nothing that holds for this TV: `SettingsKeeper.may` asks for every change, wherever it is made, and `choose` says whether it holds.
- **What lies over a page** is a sheet: `tv.sheets.show("menu") { SideSheet("Harbor News") { ListRow(…) } }`. Back closes it and focus goes back. Holding OK opens one, everywhere.
  A sheet that has to ask the house first is `rememberRead { … }` and `NotYet(it)`: what stands there until the answer has come, the house's own sentence when it says no, and asking again. Up from the first line of a sheet leads to the last, and
  Left and Right go from one `MenuPart` to the next, by themselves.
- **A list that is asked for anew** while somebody stands in it may push their row out of sight: `LazyListState.keepsInSight` brings it back. A page that is drawn again and has a better place for the ring than the one it was left at says so with `FocusMemory.returnsTo`.
- **No colors and no sizes of letters** in a page: `look.tones`, `look.type`, `look.space`. A text takes one of the roles of `look.type` as it is (`TypeRolesTest` fails on a size, width or weight of its own). What the kit lacks goes into the kit, with a place in the gallery.
- **Over the picture** what has words lies on `tones.over` and sits in `SeeThroughGlass`, which gives them the dark they need on a white picture (a painter takes `tones.under()` itself), and what comes up there in passing takes `Modifier.offTheCaptions()`. The light fill of a button is the ring's alone: what is on or chosen has its mark.
- **Words** follow docs/DESIGN.md. A failure is `Failed.say`, as it came. Something done is `tv.notices.say(…)`, unless the screen shows it already (a switch that turned, a check on a line, a button that says how things stand); something taken away is `tv.notices.undo(…)` and really goes six seconds later. Both say what they are about, as the house names a change (`about = listOf("favorites/$key")`), so that news of it from another screen takes the sentence away. What the house announces to every screen (recordings, channels) and what waits to be deleted also give a `moved` that reads the thing again: the echo of one's own press reads the same and leaves it be, and nothing is deleted that somebody changed meanwhile.
- **Settings** are `tv.settings.state` and `All.Guide.hours`; choosing is `tv.settings.choose(All.Guide.hours, 4)`, for one channel alone with its key as the third argument. A new one is one line in
  `core/settings/All.kt`, and its page, its place in the house and the merge of two changes come with it. Its `id` never changes.
- **Time.** `LocalNow` is the time for bars and minutes; it moves every ten seconds. The tuner's times go by `BoxClock.now`.
- **A page that stands still draws nothing** (`StillOnTvTest`). What is on is read with `hub.onAir()`: `tuner.state` moves several times a second with where the picture is, so a page that reads it is composed and drawn all the while. Only
  what shows that place (the player's page and its sheets) reads `tuner.state`. Nothing is drawn anew by chance either: what goes by the clock reads `LocalNow`, and what goes by a setting reads it
  as state (`chosen`, never `tv.settings.now`).

## The guide

`tallylamp.tv.guide` draws by hand what a held key runs through: the grid, the details over it, the groups, the channels and the programs of one of them. Everything else in the package is made of the kit.

| | |
|---|---|
| `GuideRoom` | what the guide knows of one house and one person: groups, lists, marks, details, logos, and the copy on the box. It is there from the start (`KeepsGuide`) and outlives the pages |
| `GuideDesk` | where somebody is, and what a key does there (`take`). The same for the page, for the guide over the picture and for the channel list (`Form`) |
| `GridPainter`, `HeadPainter`, `GroupsPainter`, `ChannelsPainter`, `ProgramsPainter` | how it looks. Made anew when a setting or a color changes, and otherwise only told to draw |
| `GuideDeeds`, `Menus`, `MoreSheets`, `GuidesSheet` | what can be done with a program, a channel and a group, and the sheets that ask about it |
| `ChannelsOver` | the lists over the picture: the page that shows the picture draws `ChannelsOver(ListAt.of(action), close)` over it, and has no keys while it is there |

- **A key composes nothing.** It moves a cursor and says `Drawn.again()`; the next frame is drawn, and more of them only while something moves. `ScaleOnTvTest` holds that against 9,000 channels: no composition by a held key, nine
  objects and about 130 drawings a frame at rest, and at most 24 words laid out in one frame while a key is held.
- **State that is read while drawing** (marks, what is on, ticks) is Compose state and draws itself anew. State that is read by a page composes it, so a cursor is none.
- **A new setting of the guide** is read in the painter's constructor or in `GuideDesk.adjust`.
- **A new entry of a menu** about a program or a channel is one line in core (`browse/Menus.kt`) and one in `Where.does` (`guide/Menus.kt`); it is then in the guide, over the picture, on Home and in a search alike. What a household changes about a
  channel once in years stands behind one line (`Menus.changes`). One about a group is a `Doing` in `groupEntries`.
- **While channels are ticked the arrows are arrows.** Nothing that changes a whole list lies on a key somebody presses for something else: all, none and the others are in the menu of a held OK, with Undo (`GuideDesk.ticksMany`).
- **What was changed here** is said with `Hub.did("favorites")`: the house tells the other screens, and not the one it came from.
- **Undo.** The first press down after something was taken away goes to Undo (`Notices.offers`). The guide, which is not driven by focus, asks that itself and gives the keys back with `lets`.

## A page of rows

Home, Movies, Shows, a title's page and the watchlist are a `Stack`: at the top a stage (something large, such as the lead) or the head, which says what has focus and has the small picture, and under it rows. The row with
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

- **Holding OK** is `acts.menu(card)`: what it offers is `Menus` in core, with a test for each kind of thing. A card of a channel or a program has the menu it has in the guide (`GuideMenu` with an `OnPage`). A mark is shown in the frame of the press (`Marks`), told to the house, and taken back with its words when it says no.
  Nothing is said to be done, and no Undo is offered, before the house has said yes. Where the house can give back what a press wrote over (watched marks, what leaves the watchlist) Undo asks it for that (`POST /api/undo`), because a second mark is not the
  same as the marks that were there. What the house cannot give back waits for Undo to pass, and says what is about to happen ("Deleting …"); the first Down after it goes there.
- **What changes while somebody looks** goes through `Settle` (core): words and progress change, what is gone goes, what is new waits at the end of its row.
- **A long list** is a `WallList` over `LongList` (core): it asks for the pages around what is in sight and forgets the rest, so 91,000 titles are a few hundred cards.
- **A page that can be opened as something else** while it is on the way back (a wall with other filters, another search) keeps what belongs to it with `rememberFor`.
- **Search by voice** uses the speech service of the box (`Ear`). The microphone key of Google's remotes never reaches an app: the system takes it. The button on the page works with any remote, and so does a search key that
  is sent as `KEYCODE_SEARCH`.

## The picture

There is one surface. `PictureSlot` says where it is and how large; without a slot the picture lies under the page's glass, and on `Page.Watching` it is all of the screen. It is never made anew, and never covered by a second
one. A slot goes with its page.

## Over the full picture

`watch/WatchDesk` holds everything that lies over the picture and says what each key does there; there is one for as long as the process lives (`tv.watch`), and the page only draws it. Its rules without Android are
in `core/watch`. Where nothing is on, something does not come or a question stands, the page draws neither bar nor banner, and so the desk opens none (`bare`): one that nobody sees would have the arrows. The bar has a focus of its own and not Compose's: a press is a new value of `Over`, so it is answered before anything is drawn, and can be tried on the JVM.

## Several pictures

`tv.pictures` (`pictures/PicturesDesk`) has all pictures of the screen. The first is always the app's own: `hub.tuner` and `tv.player`, which the bar, the guide, a phone and the box's media keys are about. Each other one
(`SecondPicture`) has a `Tuner`, a `BoxPlayer` and a `TvPlayer(pane = true)` of its own, and a surface over the large one's.

- **One session is never two.** When a small one becomes the large one, the sessions change tuners (`Tuner.lifts`, `puts`) and nothing is asked of the house: the app's own player takes over first, while the other still plays, so nothing is dark. A
  test that swaps has to wait for both.
- **What nobody sees stands still** (`Tuner.rests`, `wakesUp`), holds its place, and goes after five minutes. `PicturesDesk.settles` says who is seen; it is asked with every change of page.
- **What can be added is what the house names** (`GET /api/play/{id}/beside`): `tv.pictures.can(card)` is null for everything else, and then no menu has the line for it. `tv.pictures.add(card)` puts it there.
- **A second one that does not keep up goes** (`core/pictures/Strain`), and so does one that makes the first one stutter. An emulator decodes without a chip: tests turn that off with `desk.strict = false`.
- **The last set is kept** for each person on this TV (`beside.json`, `core/pictures/LastSet`) unless something of it was private. It is written as it stood when it was left, with which one was heard and which was large, and by what somebody closes on purpose. Nothing of it is named before the house has
  said, thing by thing, what of it this person may see now (`PicturesDesk.looksBack`).

## Privately

`hub.isPrivate` is the house's word and never a guess: the mark is there when the house has said yes. `TunerState.private` says it of what is on, which stays private when the switch is turned off meanwhile, and `Tuner.hides` also of what failed or waits for an answer. **Whoever writes down
what somebody watches, on the box or in the box's own lists, asks first.** It is over with the next start of the app: until the house has heard that, nothing is asked to play (`Hub.beforeItPlays`), and the box remembers that it has to be said. The tuner keeps its memory as it was before (`Tuner.remember`), the box's media session has no title, and `left.json` is not written.

## Another app plays it

`tv.outside.asks(target, card)` lists the apps that take a video from the network and says what is left behind; `takes` is asked before anything is played, for whoever wants some things there always. The app of the device tests has a player for this
in its own package (`androidTest/java`), which fetches what it is given with nothing but the address.

## Words over the picture

`tv.words` holds what the house keeps for the film or the episode that is on. The player draws those beside the picture (`TvPlayer.lay`), so one that is added, moved or taken away is no reason to open the film anew. `BoxPlayer.lay` makes their
addresses, and gives one that has changed another mark, so that it is read again. A sheet at the right, the banner and the bar tell the frame how much of it they cover (`PictureFrame.aside`, `under`), and words stand clear of it. The banner counts as there until its fade is over (`wordsClearOf`), and `NeatOnTvTest` looks at every frame.

## The log

What goes into it is said with `tv.logs.diary.note(…)`: a kind, a number, a state. **Never a title, a channel, an address or a person**, and nothing at all of what is watched in private; words of a failure go through `Told.plain`, which leaves
out whatever might be a name. How the app ended is written down in its last moment (`Ends.watch`) or told by Android from version 11 on, and sent at the next start only to a house in this network (`Told.atHome`).

## Licenses

`assets/licenses/used.tsv` has a line for everything that is packed into the app. The build looks through its packages before the tests run and stops at one that no line stands for (`checkLicenses`). The project's own license and what the
house is made with come from the top of the repo with every build (`notices`).

## Keys, all at once

`core/keys/Presets.kt` has the ways to have all keys at once: ours, and those of the app many people come from, as the presses in which it differs. A press that a preset gives another meaning is one line there, and the sheet that says what
changes, the way back and the test of both come with it. Play is the one key with a second meaning when held (Live) that does not wait for the finger: it answers as it goes down, and going to live makes good for that (`KeyEngine`).

## One way to do one thing

What can be done with something is written once, so that it is called the same and does the same wherever it is met:

| | |
|---|---|
| what a menu offers, in which words | `Menus` in `core/browse`, for a program, a channel, a film or a show, a game, a recording |
| a program or a channel, from any page | `GuideMenu`, `ComingSheet`, `ProgramSheet`, `ProgramsSheet` with a `Where`: the guide and the lists over the picture are one (`GuideDesk`), every other page is `OnPage(tv, hub)` |
| what a recording can do | `RecordingMenu`, on its own page and wherever else a card of it is held (`Acts.menu`) |
| the lines for a second picture and another app, in a menu made by hand | `Acts.Others` |
| recordings and reminders | `tv.keeping`: what there is (`all`, `told`, `marks`), and `press`, `record`, `unrecord`, `remind`, `forgetReminder`. Nobody else asks the house for them |
| the star of a channel | `hub.star(card)`, `hub.isFavorite(card)` |
| what goes with a person to every screen | `hub.prefer { it.copy(…) }`: seen at once; only the changed fields are sent, with the number of the press (`PrefsSaves`), and a refused one is put back alone |
| something was changed here | `hub.did("favorites")`: the house tells the other screens, and not the one it came from |
| times and amounts in words | `Say` in `core/words` |
| a sentence in passing | `tv.notices.say(…)`: a whole sentence, which gets its full stop there |
| what asks something in the corner by itself | `CornerDesk` (`frame/Corner.kt`): another person who wants the line, a reminder. How somebody gets to it is the same for all of them |
| the line is in use | `LineQuestion` |

Whatever comes up by itself never takes a key that was meant for something else: for the first 0.8 s it hears none, and what stands first in it leaves everything as it is.

## Recordings and reminders

What can be done about a recording, and in which words it is said, is `tv.keeping` (`recordings/Keeping.kt`), from any page: `press(channel, program)` for the record key, `record(key, start, stop, title)`, `unrecord(recording)`,
`ownTime(OwnTime.of(card, program, says))` for the form of a time of one's own, `show(rule = …)` for a show by its rule, `remind(key, start, title)` and `remindAt(card)`.

**How much of a program a recording keeps is one rule** (`core/keep/Covers.kt`, the same as the server's and the web app's): all of it, or only a part, which is never shown as all of it. No mark, menu, button or key decides that by
itself. A line that takes a booking away holds that booking as it was drawn (`Menus.unrecord`, `takeOf`), and an open menu or sheet keeps the booking lines it was opened with (`Where.asOpened`), a button of a page while the ring is on it (`heldWhile`): "Record" never turns into a cancel under somebody's thumb, and nothing booked since is taken. How recordings are sorted, what a child is not offered and what the
forms send is in `tallylamp.core.keep`, tested without a TV.

**Every time of a recording is on this TV's clock**, also when the household is in another time zone. A server sentence that names a time comes with a twin that keeps the moment, which `Say.written` puts on this clock (docs/API.md, "Times in sentences").
The hours of a rule are the household's (`Boot.zone`); `RuleClock` in core converts what is shown and what is chosen, also over a change to daylight saving time. `tv.keeping` does both as things arrive, so a page reads plain fields.

A reminder is the house's; when it rings is the box's own alarm, set anew with every change (`reminders` on the event stream), at the start of the box and every half hour. `tallylamp.core.remind` decides which card is due and what
happens when nobody answers. With "When the program starts: Switch to the channel" it changes as the program begins, never minutes before, and never when somebody else would lose the picture.

## Locks and the PIN

What is locked, who may open it and for how long is the house's (`Boot.locks`, docs/API.md "Locks and the PIN"). Here is what a page has to know:

- **Nothing asks for a PIN by itself.** Every request that changes something goes through `HouseClient.past`: when the house answers `locked` or `settings_locked`, the pad comes, and after the PIN the very same request goes out again. Whoever leaves the pad gets a `Failed`
  with the code `left` and no words, which `Notices` does not show. What is only read says that it is locked and asks nobody; where somebody pressed for that, wrap it: `client.past { client.groups() }`.
- **A new start closes what was open "until the app starts again".** The house hears of the start before anything is asked to play (`HouseClient.first`), and only where a lock was open: every other start waits for nothing. When it answers that this TV waits for a PIN, what had come on is put away (`Tv.stands`).
- **Nothing that a PIN has opened is written on the box**: the copy of the guide has the rows of locked channels as locked (`GuideSnapshot.veiled`), Home is not kept meanwhile (`Hub.unveiled`), and what the tuner remembers of a locked channel has no program.
- **Playing** is the tuner's: `TunerState.shut` while somebody who picked a locked channel is asked (what was on goes on under it), and `trouble` with the code `locked` where the arrows came to one. A second picture (`PicturesDesk`) and another app (`Outside`) ask on the same pad.
- **What was read to be undone** (a group's channels before it is deleted) is read through `past` too, before the change: otherwise the pad comes only for the change, and Undo has nothing to bring back.
- **What could not be read** says "Locked" where the settings' PIN is why, and unavailable with the server's words otherwise (`lacking` in `settings/Panels.kt`).
- **What is told later**, such as deleting with Undo, asks at the press: `tv.locks.opens(LockDesk.CHANNELS, key, name) { … }`.
- **Drawing.** `ChannelRow.shut` and `Card.lock == LockShut`: the plate and the name stay, and where a program would be it says "Locked" with the small lock. Never "No listings".
- **Reading again.** A lock, a name or a number is in nearly every answer, so `Hub.stale()` has everything on the screen read again. It comes by itself with the house's word (`channels`, `locks`, `profiles`, and any word this app does not know) and when the time of a PIN is over.

## Changing channels and groups

`Changes(where)` has one call for each thing, says what came of it in the house's own words, and offers Undo with how it was: that is asked before the change, and where the house does not say it nothing is changed. The opposite of a change is no Undo, because some of it may have been so before. Names, numbers and locks are the house's; how a list is sorted (`Settings.sortOf`, `favsOf` in core, for the guide, the lists over the
picture and the arrows alike) is kept with this TV, but for an order made by hand, which the house keeps for the person. A mode that goes through many channels is an `Editing` of the guide: `Ticking` tells each tick as it is made, `Marking` only collects them for `ManySheet`,
which has the house count first, and `Ordering` carries one row (`Hand` in core: pages when it is held, digits to a place).
## The box's home screen

Android keeps one list of what apps have to show there (`TvContract`), and every launcher draws from it: "Watch Next" with the entries of all apps, and a row for each app. `tallylamp.tv.launcher` writes ours. What stands there is
decided in `tallylamp.core.launcher` out of three answers of the house (`/api/boot?with=home`, `/api/library`, `/api/hidden`), and where the house has locked something also the games that are on (`/api/events`), with a test on the JVM for each rule.

| | |
|---|---|
| `LauncherDesk` | when it is made and what is asked for it: a few seconds after the app is left or its picture has gone into a corner, when the person, the sign-in or a switch changes, at the start of the box, after an update, when the launcher asks, and while the app is closed every ten to thirty minutes, as the first of what is on now ends. Without a network it is made as soon as there is one. One at a time makes it, and what is begun for somebody who goes in the middle of it comes to nothing. It never asks for the line, does not listen to the house and does not touch the player |
| `Listing` | the box's list. It is read each time and only what is different is written, all in one step, so no launcher jumps or blinks |
| `Easel`, `Pictures` | the pictures, 640 by 360, drawn here with the title in them, because a launcher shows pictures alone. A picture that is made of the same is not drawn again (`Face`). After a change of how they look, `Easel.STYLE` rises |
| `TilePictures` | hands the pictures to the launcher, by names nobody can guess, to be read and nothing else |
| `OpensActivity` | what a press on a tile starts |

- **The permission** `com.android.providers.tv.permission.WRITE_EPG_DATA` is the right to write into that list. Android grants it without a question, and with it an app sees and changes only its own lines there. The app reads no listings of others.
- **Who else can read our lines**: an app that somebody has given Android's right to read TV listings (`READ_TV_LISTINGS`), as launchers ask for, and TV guides too. It sees the titles of what this person is watching, and the words that open them. That is
  how it has to be: with `searchable` at 0 only the system could read them, and a launcher somebody has put in themselves would have no row. The pictures it gets only when it can see this app at all, which since Android 11 it has to declare, and
  which a launcher does because it lists the apps.
- **An intent says nothing.** Any app on the box can start ours, with whatever in it. So a tile has only a random word, and what it means stands in a file of the app, for one person of one house. Any other word is an ordinary start.
  `OpensActivity` tells `Tv.comes` what the app is wanted for and starts it with an empty intent, so nothing is opened a second time by a rotation, a crash or the list of recent apps.
- **Whose it is.** The person who is chosen on this screen. Where the app asks at every start or for a PIN before it opens, where nobody is chosen and where it is signed out there is nothing: no tile, no word, no picture (`Whose`). A PIN
  rule set from a phone while the app is closed empties it at the next look; one lifted that way fills it again once the app has been opened.
  Without favorites the row has the channels they were on themselves, by what this box remembers of each person: `Boot.recent` is what the screen was on, whoever sat in front of it. What is watched privately is not among them, also while
  it lasts (`Tuner.openRecents`).
- **For adults, hidden.** Home's rows have none of that. Favorites, the watchlist, recordings and Continue watching may, because somebody asked for those by name, and a launcher asks nobody. So each channel and title from there is looked up
  once (`Fact`, kept for three weeks), and what cannot be told stays out.
- **Locked.** What the house locked stands there for nobody, also where a PIN holds it open just now or a grown-up on a screen of their own needs none. A channel card says that it is locked; a program, a game and a recording do not
  where nothing is shut, so where anything is locked (`Boot.locks.any`) their channels are asked about again every time, and a game whose channels nobody can tell is left out.
- **Taken off** in the launcher, an entry of Watch Next stays off until they watch more of it, here or on another screen, however long that is, and a tile of the row for a month. It is each person's own, and noted before another one's tiles take its place. What somebody adds to Watch Next by hand stays until they take it off or it is over, and goes when its channel is locked or hidden or its title turns out to be for adults (`Choosing.refused`): a copy of a tile is a tile like any other.
- **What is taken away waits for nothing.** Our file is written first and the box's list after it, so that no tile ever has a word that means nothing. When the file cannot be written (a full disk) nothing new is put there, but what is not
  wanted any more goes all the same. When the power goes between the two, the next start puts it right.
- A launcher that lists no rows, or a box without this list, has none of it, and nothing else changes.

To see what the box has: only the app may read its lines, so a test does (`HomeScreenTest`), or the log says how many there are (tag `Tallylamp`). `adb shell cmd jobscheduler run -f io.github.exploitacious.tallylamp 2` makes them anew.

## Settings

The page draws `All` by its groups and `Kind`; `Panels.kt` adds what belongs to the house or the box. Each line says in the help column what it does and whom it holds for (`Holds`); a setting that means nothing until another one is on stands only then (`NEEDS` in `Lines.kt`). **A setting that nothing reads is not shown.** Those stand in `core/settings/Idle.kt`, and actions no page does yet in
`core/keys/Offers.kt`. `SettingsInUseTest` looks through the sources and says what to take out when somebody has built on: after a merge that is the first thing to run.

No arrow changes anything on that page: Left always leads back to the groups. One of several, or a number, opens in the middle of the page beside the picture; a long row of numbers is a dial. A lock on the settings is the house's
(`LockRules.settings`): any grown-up's PIN opens them, and they are closed again as somebody leaves them where a PIN is good for one thing at a time (`Door.closesBehind`).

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
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.WatchZapTest   # one page alone: WatchZapTest, WatchBarTest, WatchCardsTest, WatchFilmTest
app/evening.sh -s emulator-5554 -o /tmp/shots                          # a first evening against the real server and cmd/fakepanel, with pictures
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.guide.GuideOnTvTest tallylamp.tv.guide.ListsOnTvTest tallylamp.tv.guide.ScaleOnTvTest   # the guide and the lists
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.BrowseTest  # home, movies, shows, games, search and my list
app/evening.sh -s emulator-5554 tallylamp.tv.StillOnTvTest             # pages that nobody touches draw no frames, and their minutes still move
app/evening.sh -s emulator-5554 -c full tallylamp.tv.LongWallTest      # a wall as long as a real provider's, with frame times and memory in the log (tag LongWall)
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.RecordingsOnTvTest,tallylamp.tv.SettingsOnTvTest,tallylamp.tv.RemindersOnTvTest,tallylamp.tv.LifeTest
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.SteadyTest  # what a real box had shown to be missing: the other app's keys, waking up, a slow sender, the box's screen saver
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.SeenTest    # radio, a picture that freezes, a channel that ends, a provider that says nothing, and what is chosen rarely; each is looked at
app/evening.sh -A -o /tmp/shots tallylamp.tv.AwkwardTest               # every page, menu and sheet in a house where nothing is as one expects it; run it after building a page, and with -c empty instead of -A too
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.NeatOnTvTest  # nothing cut, lost or said twice: rings, times, captions and the banner, failed sheets, the PIN, words
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.HabitsTest  # what somebody trips over who has used another app for years
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.ShownOnTvTest   # the ring whatever goes away, what was typed, and nothing laid over what is read
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.AsAskedTest   # walks through the app, a picture and a note at each step; about an hour, better a few methods at a time (#i05_restoreAProviderGroup)
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.ThumbTest   # one key too many, or one that was meant for something else
app/evening.sh -s emulator-5554 -w tallylamp.tv.LeftOpenNextTest tallylamp.tv.LeftOpenTest   # what a new start of the app closes; the others like it stand at the top of ProvedTest
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.pictures.PicturesOnTvTest,tallylamp.tv.outside.OutsideOnTvTest,tallylamp.tv.OnAndOnTest   # several pictures, another app, the archive across programs, over other apps
app/evening.sh -s emulator-5554 -w tallylamp.tv.AfterPrivateTest tallylamp.tv.WatchPrivatelyTest   # privately, and what a new start knows of it
app/evening.sh -s emulator-5554 tallylamp.tv.StillThereTest            # a quarter of an hour without a key, in real time
app/evening.sh -s emulator-5554 tallylamp.tv.HoldsTest                 # the gate, the windows, Undo and the line, whatever else happens on the box
app/evening.sh -s emulator-5554 tallylamp.tv.ChildTest                 # a child and a grown-up on one TV; alone, because it leaves a child in the house
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.WordsOnTvTest,tallylamp.tv.ListsThatStayTest   # captions, teletext, subtitles from elsewhere; what stays on lists
app/evening.sh -s emulator-5554 -o /tmp/shots -x 9 tallylamp.tv.ServicesOnTvTest   # the subscription that ends in nine days, Trakt, OpenSubtitles, licenses
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.TogetherTest   # where one of these meets another: a lock before a second picture and another app, one menu for one recording
app/evening.sh -s emulator-5554 -k                                     # the log: by hand, and after the box has ended the app
app/evening.sh -s emulator-5554 -c full tallylamp.tv.LargeGroupTest    # the arrows in a group of thousands
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.locks.LocksOnTvTest       # locks, the pad, and a PIN before the app opens
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.change.ChangesOnTvTest    # names, numbers, logos, times, orders by hand, many at once
app/evening.sh -a -s emulator-5554 -o /tmp/shots tallylamp.tv.change.GroupsOnTvTest  # the provider's groups, those for adults (-a), and a second guide
app/evening.sh -l                                                      # the lock on the settings, also without a network
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.launcher.HomeScreenTest   # the box's home screen, by its own list and in Google's launcher
app/evening.sh -s emulator-5554 -o /tmp/shots -t                       # its tiles, each pressed with the app closed
app/evening.sh -r tallylamp.tv.BeforeARestartTest                      # the box is really started anew, and the app has to be in front
app/evening.sh -u newer.apk tallylamp.tv.UpdateTest                    # an update through the box's own Install, with one built with -PversionCode=2
app/evening.sh -s emulator-5554 -o /tmp/shots tallylamp.tv.LongEveningTest   # what a household does on one evening, across all pages; the first thing to run after a merge
app/evening.sh -s emulator-5554 -b probe -m 60 tallylamp.tv.HourTest         # an hour of going around, with the memory of the app in the log (tag Hour)
adb shell am instrument -w -e class tallylamp.tv.launcher.SheetTest io.github.exploitacious.tallylamp.test/androidx.test.runner.AndroidJUnitRunner   # every kind of tile on one sheet: s-1-sheet.png
adb shell am instrument -w -e class tallylamp.tv.KitOnTvTest io.github.exploitacious.tallylamp.test/androidx.test.runner.AndroidJUnitRunner
```

"Tallylamp gallery" in debug builds shows everything in the kit. The device tests press keys as a remote does and read the screen as somebody does who cannot see it (`Hands`); they use no test clock, because holds, zaps and
timeouts are about real time. `Evening` and `House` let the TV in without the pairing, do on a phone what somebody did before, and make the provider slow.
Every class of them has the rule `Hands.WhenItFails` (`RingRulesTest`): nothing selected for more than a second while a page, a sheet or a row of the bar is up fails the test, whatever it was about.
Frame times of a debug build say nothing: `-b probe`, built with `-Ptests=probe`, runs the same tests on the small, fast build.

The typeface is Archivo (SIL Open Font License, `assets/licenses`); `font.sh` makes the TTF from the web app's file.

## Give it out

```sh
./gradlew :app:assembleRelease -PversionCode=7
```

It is signed when a key is configured outside of the repo, and unsigned otherwise. `TALLYLAMP_KEYSTORE_PROPERTIES`, or `tallylampKeystore` in `~/.gradle/gradle.properties`, names a file with `storeFile`, `storePassword`,
`keyAlias` and `keyPassword`; or the environment has `TALLYLAMP_KEY_STORE_FILE`, `TALLYLAMP_KEY_STORE_PASSWORD`, `TALLYLAMP_KEY_KEY_ALIAS` and `TALLYLAMP_KEY_KEY_PASSWORD`. A box takes an update only when it is signed with the
same key as what it has. Copied into the server's app folder ([docs/API.md](../../docs/API.md), "The TV app") it is offered to every TV; the version code has to rise.
