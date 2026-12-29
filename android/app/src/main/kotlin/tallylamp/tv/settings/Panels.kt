package tallylamp.tv.settings

import tallylamp.tv.kit.SheetWaiting
import android.os.Build
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.browse.readAnew
import tallylamp.core.keep.RuleClock
import tallylamp.core.keep.Wall
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.followHousehold
import tallylamp.core.settings.All
import tallylamp.core.settings.Edits
import tallylamp.core.settings.Group
import tallylamp.core.settings.Holds
import tallylamp.core.settings.Known
import tallylamp.core.settings.MenuButton
import tallylamp.core.settings.Setting
import tallylamp.core.settings.Settings
import tallylamp.core.watch.ordered
import tallylamp.core.wire.Hidden
import tallylamp.core.wire.House
import tallylamp.core.wire.ScreenEdit
import tallylamp.core.wire.ScreenSetup
import tallylamp.core.words.Say
import tallylamp.tv.BuildConfig
import tallylamp.tv.box.InFront
import tallylamp.tv.box.Tv
import tallylamp.tv.box.Updates
import tallylamp.tv.change.GroupsBySheet
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.UpdateSheet
import tallylamp.tv.guide.GuideRoom
import tallylamp.tv.guide.OnPage
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.Reply
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QrCode
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.NotYet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.look.look

/** The lines of one part. What belongs to this screen comes from the model; what the house or the box has to say stands beside it. */
@Composable
internal fun Panel(group: Group, s: Settings, desk: Desk, onKeys: () -> Unit): List<Line> = when (group) {
    Group.THIS_TV -> thisTv(s, desk)
    Group.AUDIO -> {
        // What somebody understands comes before how it is sent to the television: it is what most come here for.
        listOf(Line.Head("Your languages")) + mineOf(group, LocalHub.current.boot.collectAsState().value?.prefs) + linesOf(group, s)
    }
    Group.REMOTE -> listOf(
        Line.Does("keys", "Customize remote buttons", about = "Choose what a short or long press does while watching, in the guide and in lists. One button always leads back.", holds = Holds.TV, onPress = onKeys),
    ) + presets(LocalTv.current, s.keys) + linesOf(group, s) + mineOf(group)
    Group.RECORDINGS -> recordings(s)
    Group.PEOPLE -> people(s, desk)
    Group.HOUSE -> house(desk)
    Group.CHANNELS -> channels(s, desk)
    Group.BANNER -> banner(s, desk)
    Group.TITLES -> browsing(s, desk)
    Group.ABOUT -> about(s)
    else -> linesOf(group, s) + mineOf(group)
}.ifEmpty { listOf(Line.Says("nothing", "There are no settings for this profile here.")) }

internal const val MOVIE_GENRES = "Movie genres"
internal const val SHOW_GENRES = "TV show genres"

/** A line of This TV, which tests go by and the one that goes through every page keeps away from. */
internal const val SIGN_OUT_TV = "Sign out of this TV"

/** Movies and shows first, with what goes with the person, and search after them. */
@Composable
private fun browsing(s: Settings, desk: Desk): List<Line> {
    val kinds = listOf("films" to MOVIE_GENRES, "shows" to SHOW_GENRES).map { (shelf, name) ->
        Line.Does("title/$shelf", name, about = "Genres you turn off are hidden from your browse lists on every device. Search still finds them.", holds = Holds.PROFILE) { desk.tv.sheets.show("kinds") { KindsSheet(shelf) } }
    }
    val own = linesOf(Group.TITLES, s)
    val search = own.indexOfFirst { it is Line.Head && it.name == SEARCHING }.let { if (it < 0) own.size else it }
    return own.take(search) + kinds + mineOf(Group.TITLES) + own.drop(search)
}

/** What the house keeps about itself ([Edits]): for grown-ups. */
internal class HouseSettings(val known: Known<House>, private val tv: Tv, private val edits: Edits<House>, private val pressed: suspend () -> tallylamp.core.house.Answer<House>) {
    val house get() = known.value

    fun change(how: (House) -> House) {
        tv.scope.launch { edits.change(how)?.let { tv.notices.say(it.say, Notices.Kind.WARN) } }
    }

    /** Somebody pressed for it: where the PIN's time is over the pad comes first. */
    fun again() {
        tv.scope.launch { edits.asks { pressed() } }
    }

    /** One line that says that it could not be had, and asks again. */
    fun missing(id: String, what: String): Line.Does = lacking(id, what, known.why, known.locked, ::again)
}

/** The line that stands where something of the server's could not be had: locked, with the pad behind OK, or unavailable, with what the server said. */
internal fun lacking(id: String, what: String, why: String, locked: Boolean, press: () -> Unit): Line.Does =
    if (locked) Line.Does(id, what, "Locked", about = "OK asks for the PIN.", opens = false, onPress = press, lacks = true)
    else Line.Does(id, "$what unavailable", sub = why, about = "Press OK to try again.", opens = false, onPress = press, lacks = true)

@Composable
internal fun rememberHouse(): HouseSettings {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val edits = remember(hub) { Edits<House>({ hub.client.houseSettings() }, { was, next -> hub.client.saveHouse(next, was) }) }
    val known by edits.state.collectAsState()
    LaunchedEffect(edits, hub.settingsOpened) { followHousehold(hub.changed) { edits.asks() } }
    return HouseSettings(known, tv, edits) { hub.client.past { hub.client.houseSettings() } }
}

// ---- this TV ----

@Composable
private fun thisTv(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val updates by tv.updates.state.collectAsState()
    val may = rememberMay(tv)
    val screen = boot?.screen
    val grown = boot?.profile?.kind != "kid"
    fun edit(e: ScreenEdit, done: String) {
        tv.scope.launch {
            when (val a = hub.client.editScreen(screen?.id ?: return@launch, e)) {
                is Good -> tv.notices.say(done, Notices.Kind.GOOD)
                is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
            }
            hub.greet()
        }
    }
    val all = linesOf(Group.THIS_TV, s, leaveOut = setOf(All.ThisTv.sides.id, All.ThisTv.ends.id))
    return buildList {
        if (screen != null) add(Line.Does("tv/name", "Device name", screen.name, about = "Others see this name when this TV plays something: \"${screen.name} is watching\".", holds = Holds.TV) {
            if (grown) typeName(tv, "Name this TV", screen.name, "Living room TV") { name, sending ->
                sending.send({ hub.client.editScreen(screen.id, ScreenEdit(name = name)) }) {
                    tv.sheets.close("name")
                    tv.notices.say("This TV is now called $name.", Notices.Kind.GOOD)
                    hub.greet()
                }
            } else asksGrownUp(tv)
        })
        if (screen != null && grown) add(
            Line.Does(
                "tv/first", FIRST, sub = FIRST_WARNS, on = screen.first, about = FIRST_SAYS, holds = Holds.TV,
            ) { edit(ScreenEdit(first = !screen.first), if (screen.first) "Priority off. This TV asks before it stops another stream." else "Priority on. This TV can stop other streams and recordings.") },
        )
        for (l in all) {
            add(l)
            if (l is Line.Screen && l.of == All.ThisTv.wake && (s[All.ThisTv.wake] || s[All.ThisTv.boot]) && !may) add(permission(tv))
        }
        val news = appVersion(updates)
        add(Line.Does("tv/version", "TV app version", news, about = "Press OK to check your server for an update. Android may ask for permission before you install it.", holds = Holds.TV) {
            hub.greet()
            tv.sheets.show("update") { UpdateSheet() }
        })
        add(Line.Head("Screen"))
        add(
            Line.Does("tv/margins", "Screen margins", "Sides ${All.ThisTv.sides.kind.say(s[All.ThisTv.sides])}, top and bottom ${All.ThisTv.ends.kind.say(s[All.ThisTv.ends])}", about = "Move the edges inward if your TV cuts them off. Four corners show what is visible.", holds = Holds.TV) {
                tv.sheets.show("margins") { Margins() }
            },
        )
        if (grown) {
            add(Line.Head("Setup"))
            add(Line.Does("tv/copy", COPY, about = COPY_SAYS, holds = Holds.TV) { tv.sheets.show("copy") { CopyFrom() } })
            add(Line.Does("tv/out", SIGN_OUT_TV, about = "You pair this TV again to watch. Recordings, favorites and saved settings stay on your server.", holds = Holds.TV) { tv.sheets.show("out") { SignOut() } })
        }
    }
}

private const val COPY = "Copy settings from another TV"

/** What it does, said the same on the row and over the list of TVs. */
private const val COPY_SAYS = "Replaces all of this TV's settings, including remote buttons, start screen and playback, with another TV's."

internal const val FIRST = "Give this device priority"
// A recording gives way too (internal/line/gate.go), and without catch-up what it misses is gone; one that must be had is not touched.
private const val FIRST_WARNS = "Can stop streams and recordings"
internal const val FIRST_SAYS = "Starting a stream here can stop another device or a recording without asking. Viewers keep their place, but a recording may lose that part without catch-up. Recordings set to record even if someone is watching aren't stopped."

/** The line that says that a choice waits for Android's leave. */
private fun permission(tv: Tv) = Line.Does("tv/allow", PERMISSION, sub = "Tallylamp can't open by itself yet. Press OK to allow it.") { allowed(tv, null) {} }

internal const val PERMISSION = "Permission required"

/** Whether the box lets the app come to the front by itself, looked at again whenever somebody is back from the box's own page. */
@Composable
internal fun rememberMay(tv: Tv): Boolean {
    var may by remember { mutableStateOf(InFront.may(tv.app)) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1000)
            may = InFront.may(tv.app)
        }
    }
    return may
}

/**
 * Something that needs the box's leave to lie over other apps: it is chosen once that is there, and not before, because a switch that is on and does nothing is worse than none. [of]: what it is
 * for; null when they only want to know how.
 */
internal fun allowed(tv: Tv, of: Setting<Boolean>?, choose: () -> Unit) {
    if (of != null && InFront.may(tv.app)) return choose()
    tv.sheets.show("allow") { Allow(choose.takeIf { of != null }) }
}

/** The one thing this app cannot do for itself, step by step. [then]: what waits for it. */
@Composable
private fun Allow(then: (() -> Unit)?) {
    val tv = LocalTv.current
    val may = rememberMay(tv)
    var noPage by remember { mutableStateOf(false) }
    if (may) {
        LaunchedEffect(Unit) { then?.invoke() }
        return QuestionSheet("Permission granted", "Tallylamp can now appear over other apps.", listOf(Answer("Done", primary = true) { tv.sheets.close("allow") }))
    }
    if (noPage) return QuestionSheet(
        "Permission settings unavailable", "This TV has no page for it. From a computer on the same network, this command grants the permission:",
        listOf(Answer("Close", primary = true) { tv.sheets.close("allow") }),
    ) { Words(InFront.COMMAND, style = look.type.cell, lines = 3) }
    QuestionSheet(
        PERMISSION,
        "Android lets an app open by itself only with permission to appear over other apps.\n1. Open Android settings.\n2. Turn on Tallylamp.\n3. Press Back to return." +
            if (then != null) " The setting turns on once the permission is there." else "",
        listOf(
            Answer("Open Android settings", primary = true) { noPage = !InFront.ask(tv.app) },
            Answer("Cancel") { tv.sheets.close("allow") },
        ),
    )
}

@Composable
private fun CopyFrom() {
    val tv = LocalTv.current
    val hub = LocalTv.current.hub.value ?: return
    val says = tv.keeping.says
    val found = asksFor(left = { tv.sheets.close("copy") }) { hub.client.past { hub.client.configs() } }
    SideSheet(COPY, COPY_SAYS) {
        when (val f = found.answer) {
            null -> SheetWaiting("Loading TVs…") { tv.sheets.close("copy") }
            is Failed -> Unavailable(f.say, { tv.sheets.close("copy") }, again = found.again)
            is Good -> {
                val others = f.value.filter { !it.`this` }
                if (others.isEmpty()) NothingHere("No other TV has saved settings to copy.") { tv.sheets.close("copy") }
                others.forEachIndexed { i, o ->
                    ListRow(o.name, {
                        tv.scope.launch {
                            val had = tv.settings.now
                            when (val a = tv.settings.copyFrom(o.id)) {
                                is Good -> {
                                    tv.sheets.close("copy")
                                    val after = tv.settings.now
                                    tv.undoChoice("Copied the settings of ${o.name}.", had)
                                }
                                is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
                            }
                        }
                    }, Modifier.focusName("copy/$i", begins = i == 0), "Changed ${Say.midway(says.ago(o.updated, System.currentTimeMillis() / 1000))}" + if (o.gone) ", signed out" else "")
                }
            }
        }
    }
}

/** In a sheet: what the house said when it could not say, and a line that asks again. [close]: a line that leaves, for a sheet with nothing else in it. [begins]: false where the sheet has another line to begin with. */
@Composable
internal fun Unavailable(why: String, close: (() -> Unit)? = null, begins: Boolean = true, again: () -> Unit) {
    Words(why, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
    ListRow("Try again", again, Modifier.focusName("again", begins), icon = Icon.REFRESH)
    if (close != null) ListRow("Close", close, Modifier.focusName("close"))
}

/** All of a sheet while what it is about is not here: a word after a moment, or what the server said against it, with the line that asks again. A way out stands under the ring in both. */
@Composable
internal fun <T> Pending(reply: Reply<T>) {
    val tv = LocalTv.current
    val close: () -> Unit = { tv.sheets.close() }
    when (val it = reply.answer) {
        is Failed -> Unavailable(it.say, close, again = reply.again)
        else -> SheetWaiting(close = close)
    }
}

@Composable
private fun SignOut() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    QuestionSheet(
        "Sign out of this TV?", "Recordings, favorites and saved settings stay on your server. Pair this TV again to watch.",
        listOf(Answer("Cancel", primary = true) { tv.sheets.close("out") }, Answer("Sign out") {
            tv.sheets.close("out")
            tv.scope.launch {
                hub.tuner.stop()
                when (val a = hub.client.signOut()) {
                    is Good -> hub.greet()
                    is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
                }
            }
        }),
    )
}

internal fun asksGrownUp(tv: Tv) = tv.notices.say("Switch to an adult profile to change this.")

// ---- recordings, channels, about ----

private fun minutesSay(n: Int) = if (n == 0) "None" else Say.length(n) // "1 hour", as a length is said everywhere
private fun daysSay(n: Int) = if (n == 0) "Never" else "After ${Say.many(n, "day")}"

@Composable
private fun recordings(s: Settings): List<Line> {
    val tv = LocalTv.current
    val house = rememberHouse()
    val may = rememberMay(tv)
    /** What the house has chosen among what a TV offers: one that was chosen elsewhere is among them too. */
    fun picks(id: String, title: String, now: Int, of: List<Int>, say: (Int) -> String, sub: String = "", how: (House, Int) -> House) = {
        tv.sheets.show(id) {
            SideSheet(title, sub) { (of + now).distinct().sorted().forEach { n -> ListRow(say(n), { tv.sheets.close(id); house.change { how(it, n) } }, Modifier.focusName("$id/$n", begins = n == now), chosen = n == now) } }
        }
    }
    val h = house.house
    // The server's late evening is the household's: said here as this TV's clock has it.
    fun late(household: Int) = tv.keeping.let { k -> k.says.oclock(RuleClock.here(Wall(household, emptySet()), k.home, k.says.zone, System.currentTimeMillis() / 1000).at) }
    val shared = when {
        h != null -> listOf(
            Line.Does("house/before", START_EARLY, minutesSay(h.padStart), sub = FOR_EVERYONE, about = "Added before each new recording. One recording or series can have its own.", holds = Holds.EVERYONE, onPress = picks("pad", START_EARLY, h.padStart, listOf(0, 1, 2, 5, 10, 15, 30), ::minutesSay) { it, n -> it.copy(padStart = n) }),
            Line.Does("house/after", END_LATE, minutesSay(h.padStop), sub = FOR_EVERYONE, about = "Add time after the scheduled end. Series starting from ${late(22 * 60)} until just before ${late(5 * 60)} get at least 10 extra minutes unless you choose a different value for that series.", holds = Holds.EVERYONE, onPress = picks("pad", END_LATE, h.padStop, listOf(0, 1, 5, 10, 15, 30, 60), ::minutesSay) { it, n -> it.copy(padStop = n) }),
            Line.Does(
                "house/goes", GOES, daysSay(h.recordDays), sub = FOR_EVERYONE, about = "For single recordings; a series has its own rule, and one recording can have another number of days: long press OK on it. One you're partway through stays.", holds = Holds.EVERYONE,
                onPress = picks("goes", GOES, h.recordDays, listOf(0, 7, 14, 30, 60, 90, 180), ::daysSay, "Single recordings older than this are deleted. Nothing goes right away: the days count from today.") { it, n -> it.copy(recordDays = n) },
            ),
        )
        house.known.why.isNotEmpty() -> listOf(house.missing("house/missing", "Recording defaults"))
        else -> listOf(Line.Says("house/waiting", "Loading recording defaults…"))
    }
    val own = linesOf(Group.RECORDINGS, s)
    val at = own.indexOfFirst { it is Line.Head && it.name == REMINDERS }.let { if (it < 0) own.size else it }
    val needs = if (s[All.Recordings.wake] && !may) listOf(permission(tv)) else emptyList()
    val timed = Line.Does("remind/at", "Set a custom reminder", about = "Pick a channel and a time.", holds = Holds.PROFILE) { tv.keeping.remindAt() }
    return own.take(at) + shared + own.drop(at) + needs + timed
}

/** Under what holds for everybody, so that nobody takes it for their own. */
private const val FOR_EVERYONE = "For everyone"

internal const val START_EARLY = "Start early"
internal const val END_LATE = "End late"
internal const val GOES = "Delete single recordings"

@Composable
private fun channels(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    var hidden by remember { mutableStateOf<tallylamp.core.house.Answer<Hidden>?>(null) }
    LaunchedEffect(hub) {
        // What was read once stays through a later failure.
        suspend fun asks() = hub.client.hiddenThings().let { if (it is Good || hidden !is Good) hidden = it }
        asks()
        hub.changed.collect { if (it == "hidden" || it == "all") asks() }
    }
    // Why it did not come, and the way to ask again, are behind OK.
    val count = when (val it = hidden) {
        null -> "Loading\u2026"
        is Failed -> "Unavailable"
        is Good -> (it.value.channels.size + it.value.groups.size).let { n -> if (n == 0) "None" else "$n" }
    }
    val room = remember(hub) { GuideRoom.of(tv, hub) }
    val groups = room.every
    val out = s[All.Channels.groupsOff].toSet()
    val house = rememberHouse()
    val phone = "settings/channels?at=many"
    return buildList {
        addAll(linesOf(Group.CHANNELS, s, leaveOut = setOf(All.Channels.groups.id, All.Channels.groupsOff.id, All.Channels.groupsBy.id, All.Channels.favoritesOnly.id)))
        val h = house.house
        if (h != null) add(
            Line.Does("channel/numbers", "Use the provider's channel numbers", on = h.numbers == "provider", about = "When off, your server numbers channels in its own order. Numbers you set yourself stay. Two channels of a provider can share a number.", holds = Holds.EVERYONE) {
                house.change { it.copy(numbers = if (it.numbers == "provider") "" else "provider") }
                hub.stale()
            },
        ) else add(if (house.known.why.isNotEmpty()) house.missing("house/missing", "Channel numbering") else Line.Says("house/waiting", "Loading channel numbering\u2026"))
        add(
            Line.Does("group/by", All.Channels.groupsBy.label, if (s[All.Channels.groups].isNotEmpty()) "Custom order" else s[All.Channels.groupsBy].label, about = All.Channels.groupsBy.about, holds = Holds.TV) {
                tv.sheets.show("by") { GroupsBySheet(OnPage(tv, hub), null) }
            },
        )
        add(
            Line.Does(GROUPS, GROUPS_NAME, "${groups.count { it.id !in out }} of ${groups.size}", about = "Choose which groups the guide and the channel list show on this TV, and their order.", holds = Holds.TV) {
                desk.inside(GROUPS) {
                    val now by tv.settings.state.collectAsState()
                    Ordered(GROUPS_NAME, room.every.map { it.id to it.name }, { it !in now[All.Channels.groupsOff] }, { id -> tv.settings.choose(All.Channels.groupsOff, now[All.Channels.groupsOff].let { if (id in it) it - id else it + id }) }) { tv.settings.choose(All.Channels.groups, it) }
                }
            },
        )
        add(Line.Does("channel/hidden", HIDDEN, count, about = "What you hid from the guide and the lists. Press OK on one to show it again.", holds = Holds.PROFILE) { tv.sheets.show("hidden") { HiddenThings() } })
        add(
            // No note for whom it holds: names are the household's and hiding is the profile's, which the sentence says.
            Line.Does("channel/phone", "Edit multiple channels", about = "Scan to edit channels on a phone. Names, numbers and logos change for everyone. Hiding a channel affects your profile.", phone = phone) {
                tv.sheets.show("phone") { OnPhone("Edit channels on your phone", phone) }
            },
        )
        add(
            Line.Does("channel/bring", BRING, about = "Send that app's backup, a playlist or a list of names from a phone. You check what your server found before anything is saved.", phone = BRING_AT, holds = Holds.PROFILE) {
                tv.sheets.show("phone") { OnPhone(BRING, BRING_AT) }
            },
        )
    }
}

internal const val GROUPS_NAME = "Channel groups"
internal const val HIDDEN = "Hidden channels and groups"
private const val BRING = "Import favorites from another app"
private const val BRING_AT = "settings/channels?at=bring"

/** The bar, the banner and the lists over the picture. Its buttons stand in one list, with what is left out among them: two lines of names would be a riddle. */
@Composable
private fun banner(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val all = ordered(s[All.Banner.buttons])
    val own = linesOf(Group.BANNER, s, leaveOut = setOf(All.Banner.buttons.id, All.Banner.buttonsOff.id))
    val at = own.indexOfFirst { it is Line.Head && it.name == CHANNEL_LIST }.let { if (it < 0) own.size else it }
    val buttons = Line.Does(BUTTONS, BUTTONS_NAME, "${all.count { it.id !in s[All.Banner.buttonsOff] }} of ${all.size}", about = "Choose and reorder the player controls. Long press OK while watching, or press Down in the controls, to use them.", holds = Holds.TV) {
        desk.inside(BUTTONS) {
            val now by tv.settings.state.collectAsState()
            Ordered(BUTTONS_NAME, ordered(now[All.Banner.buttons]).map { it.id to it.label }, { it !in now[All.Banner.buttonsOff] }, { id -> tv.settings.choose(All.Banner.buttonsOff, now[All.Banner.buttonsOff].let { if (id in it) it - id else it + id }) }) {
                tv.settings.choose(All.Banner.buttons, it)
            }
        }
    }
    return own.take(at) + buttons + own.drop(at)
}

private const val BUTTONS = "banner/buttons"
internal const val BUTTONS_NAME = "Customize player controls"
private const val GROUPS = "channel/groups"

/** What somebody hid: being asked, not to be had, nothing, or each with what a press does. */
@Composable
private fun HiddenThings() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var shown by remember { mutableStateOf(emptySet<String>()) }
    /** Turned here, and not answered yet. */
    val writing = remember { mutableListOf<String>() }
    // Read anew when another device hides or shows something, as the line behind this sheet counts it. What was turned here keeps its line.
    var news by remember { mutableIntStateOf(0) }
    LaunchedEffect(hub) { hub.changed.collect { if (it == "hidden" || it == "all") news++ } }
    val found = rememberRead(anew = news) {
        // What was shown again here before the question went out, and is hidden in the answer, somebody has hidden again since.
        val turned = shown - writing
        hub.client.hiddenThings().also { a -> if (a is Good) shown = shown - (a.value.groups.map { it.key } + a.value.channels.map { it.key }).filter { it in turned }.toSet() }
    }
    val had = remember { mutableListOf<Triple<String, String, String>>() }
    val rows = remember(found.value) {
        val now = found.value?.let { f -> f.groups.map { Triple(it.key, it.name, Say.many(it.count, "channel")) } + f.channels.map { Triple(it.key, it.title, "") } }
        if (now == null) emptyList() else readAnew(had.toList(), now, shown) { it.first }.also { had.clear(); had += it }
    }
    SideSheet(HIDDEN, "Press OK to show one again.") {
        if (found.value == null) return@SideSheet NotYet(found)
        // What is here may be old where it could not be read anew, and that is said over it.
        found.no?.let { Unavailable(it.say, begins = false, again = found.again) }
        if (rows.isEmpty()) NothingHere("Nothing is hidden. Long press OK on a channel to hide it.") { tv.sheets.close() }
        fun turn(key: String, name: String) {
            val hide = key in shown
            shown = if (hide) shown - key else shown + key
            writing += key
            tv.scope.launch {
                val no = hub.client.hidden(key, hide) as? Failed
                writing -= key
                if (no != null) {
                    // This one alone: what was pressed since stays as it is.
                    shown = if (hide) shown + key else shown - key
                    tv.notices.say(no.say, Notices.Kind.WARN)
                } else tv.notices.say(if (hide) "$name is hidden." else "$name is shown again.", Notices.Kind.GOOD)
                hub.did("hidden")
            }
        }
        val rest = rows.map { it.first } - shown
        // One at a time is a long way for whoever has hidden a whole list. It can be had back as it was, too.
        if (rest.size > 1) ListRow("Show all", {
            fun all(on: Boolean, then: () -> Unit) = tv.scope.launch {
                (hub.client.hidden(rest, !on) as? Failed)?.let { tv.notices.say(it.say, Notices.Kind.WARN) } ?: then()
                hub.did("hidden")
            }
            all(true) {
                shown = shown + rest
                tv.notices.undo("Showing ${Say.many(rest.size, "item")} again.", back = { all(false) { shown = shown - rest.toSet() } }, gone = {}, about = rest.map { "hidden/$it" })
            }
        }, Modifier.focusName("hidden/all"), icon = Icon.CHECK)
        rows.forEachIndexed { i, (key, name, sub) -> ListRow(name, { turn(key, name) }, Modifier.focusName("hidden/$key", begins = i == 0), sub, end = if (key in shown) "Shown" else "Hidden") }
    }
}

/** This TV's app, as far as there is anything to say: the version that runs, the one the server has, or that it is on its way. */
internal fun appVersion(u: Updates.State) = when (u) {
    is Updates.State.Offered -> "Version ${u.app.versionName} available"
    Updates.State.None -> BuildConfig.VERSION_NAME
    is Updates.State.NotAllowed -> "Permission required" // the question was left: nothing is on its way
    is Updates.State.Failed -> "Update failed"
    is Updates.State.Fetching, is Updates.State.Installing -> "Updating"
}

@Composable
private fun about(s: Settings): List<Line> {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val updates by tv.updates.state.collectAsState()
    val boot by hub.boot.collectAsState()
    var healthNo by remember { mutableStateOf("") }
    var healthAsked by remember { mutableIntStateOf(0) }
    val health by produceState<String?>(null, healthAsked) {
        when (val a = hub.client.health()) {
            is Good -> {
                value = a.value.version
                healthNo = ""
            }
            is Failed -> healthNo = a.say
        }
    }
    val c = boot?.catalog
    return listOf(
        Line.Does("about/app", "TV app version", appVersion(updates), about = "Version ${BuildConfig.VERSION_NAME}, build ${BuildConfig.VERSION_CODE}, on ${Build.MODEL} with Android ${Build.VERSION.RELEASE}. Press OK to check for updates.") {
            hub.greet()
            tv.sheets.show("update") { UpdateSheet() }
        },
        if (health == null && healthNo.isNotEmpty()) lacking("about/house", "Server version", healthNo, locked = false) { healthAsked++ }
        else Line.Does("about/house", "Server version", health ?: "Loading\u2026", about = "Your server at ${hub.address.host}." + if (c != null) " ${Say.many(c.channels, "channel")}, ${Say.many(c.films, "movie")}, ${Say.many(c.shows, "show")}." else "") {
            tv.sheets.show("phone") { OnPhone("Your server on a phone", "settings/about") }
        },
    ) + linesOf(Group.ABOUT, s) + listOf(
        Line.Does("about/hints", "Reset remote tips", about = "Shows each tip up to three more times.", opens = false) {
            tv.knows(tv.known.copy(hints = emptyMap()))
            tv.notices.say("Remote tips reset.", Notices.Kind.GOOD)
        },
        tallylamp.tv.logs.leaveLogLine(tv),
        Line.Does("about/licenses", "Licenses", about = "What Tallylamp is built with, and each license in full.") { tv.sheets.show("licenses") { tallylamp.tv.licenses.LicensesSheet() } },
    )
}

// ---- a phone ----

/** A page of the web app as a code for a phone's camera, with the address in words under it. */
@Composable
internal fun PhoneCode(page: String) {
    val hub = LocalTv.current.hub.value ?: return
    val at = hub.client.page(page).toString()
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s8)) {
        QrCode(at, 128.dp, "Code for a phone: $at")
        Words(at.substringAfter("://"), style = look.type.small, color = look.tones.ink2, lines = 3)
    }
}

@Composable
internal fun OnPhone(title: String, page: String) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val at = hub.client.page(page).toString()
    QuestionSheet(title, "Scan with a phone that is signed in to Tallylamp, or open the address below.", listOf(Answer("Close", primary = true) { tv.sheets.close("phone") })) {
        Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
            QrCode(at, 196.dp, "Code for a phone: $at")
            Words(at, style = look.type.small, color = look.tones.ink2, lines = 2)
        }
    }
}
