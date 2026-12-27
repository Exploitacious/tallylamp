package tallylamp.tv.settings

import android.os.Build
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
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
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.UpdateSheet
import tallylamp.tv.change.GroupsBySheet
import tallylamp.tv.guide.GuideRoom
import tallylamp.tv.guide.OnPage
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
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
    Group.PICTURE -> linesOf(group, s).let { all ->
        // What somebody understands comes before how it is sent to the television: it is what most come here for.
        listOf(Line.Head("What you understand")) + mineOf(group, LocalHub.current.boot.collectAsState().value?.prefs) + all
    }
    Group.REMOTE -> listOf(
        Line.Does("keys", "What each key does", icon = Icon.KEYBOARD, about = "Pressed and held, while watching, in the guide and in the lists. Press a key, and choose. Nobody can lock themselves out: one key always leads back.", onPress = onKeys),
    ) + presets(LocalTv.current, s.keys) + linesOf(group, s) + mineOf(group)
    Group.RECORDINGS -> recordings(s)
    Group.PEOPLE -> people(s, desk)
    Group.HOUSE -> house(desk)
    Group.CHANNELS -> channels(s, desk)
    Group.BANNER -> banner(s, desk)
    Group.TITLES -> linesOf(group, s) + listOf("films" to "Kinds of movies that are shown", "shows" to "Kinds of shows that are shown").map { (shelf, name) ->
        Line.Does("title/$shelf", name, about = "What is off is in none of your lists, on any screen. Search still finds it.", icon = if (shelf == "films") Icon.MOVIES else Icon.SHOWS) { desk.tv.sheets.show("kinds") { KindsSheet(shelf) } }
    } + mineOf(group)
    Group.ABOUT -> about(s)
    else -> linesOf(group, s) + mineOf(group)
}.ifEmpty { listOf(Line.Says("nothing", "There is nothing to choose here yet.")) }

/** What only grown-ups can ask. Null until it is here, and for a child. */
@Composable
internal fun rememberHouse(): Pair<House?, (House) -> Unit> {
    val tv = LocalTv.current
    val hub = LocalHub.current
    var now by remember { mutableStateOf<House?>(null) }
    LaunchedEffect(hub) { (hub.client.houseSettings() as? Good)?.let { now = it.value } }
    return now to { next ->
        val was = now
        now = next // it is seen at once, and put back when the house does not take it
        tv.scope.launch {
            when (val a = hub.client.saveHouse(next)) {
                is Good -> now = a.value
                is Failed -> {
                    now = was
                    tv.notices.say(a.say, Notices.Kind.WARN)
                }
            }
        }
    }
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
        if (screen != null) add(Line.Does("tv/name", "Name", screen.name, about = "What other screens call this TV: \"${screen.name} is watching\".", icon = Icon.TV) {
            if (grown) typeName(tv, "What is this TV called?", screen.name, "Living room TV") { edit(ScreenEdit(name = it), "This TV is called $it.") } else asksGrownUp(tv)
        })
        if (screen != null && grown) add(
            Line.Does(
                "tv/first", "Always comes first", on = screen.first,
                about = "What somebody turns on here starts at once and without a question. Whoever has the line then keeps their place, is told, and can watch along or, as a grown-up, take it back.",
            ) { edit(ScreenEdit(first = !screen.first), if (screen.first) "This TV asks for the line like every other screen." else "This TV always comes first.") },
        )
        for (l in all) {
            add(l)
            if (l is Line.Screen && l.of == All.ThisTv.wake && (s[All.ThisTv.wake] || s[All.ThisTv.boot]) && !may) {
                add(Line.Does("tv/allow", "This TV does not allow it yet", sub = "OK shows how", icon = Icon.WARN) { allowed(tv, null) {} })
            }
        }
        add(Line.Head("Screen"))
        add(Line.Does("tv/margins", "Margins", "${s[All.ThisTv.sides]} % and ${s[All.ThisTv.ends]} %", about = "For a television that cuts off the edges. Four corners show where the app ends.", icon = Icon.EXPAND) { tv.sheets.show("margins") { Margins() } })
        add(Line.Head("More"))
        val news = when (val u = updates) {
            is Updates.State.Offered -> "Version ${u.app.versionName} is here"
            Updates.State.None -> BuildConfig.VERSION_NAME
            else -> "On its way"
        }
        add(Line.Does("tv/version", "Version", news, about = "New versions come from your house, and are put in with one press.", icon = Icon.REFRESH) {
            hub.greet()
            tv.sheets.show("update") { UpdateSheet() }
        })
        if (grown) add(Line.Does("tv/copy", "Make it like another TV", about = "Takes over everything that was chosen on another screen with this app: keys, picture, lists and looks. What was chosen here goes.", icon = Icon.COPY) { tv.sheets.show("copy") { CopyFrom() } })
        if (grown) add(Line.Does("tv/out", "Sign this TV out", about = "Takes everything about your house off this box. To watch again it has to be let in anew with a phone.", icon = Icon.SIGN_OUT) { tv.sheets.show("out") { SignOut() } })
    }
}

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
 * Something that needs the box's leave to lie over other apps: it is chosen at once where that is there, and otherwise once somebody has given it. [of]: what it is for; null when they only want to know
 * how.
 */
internal fun allowed(tv: Tv, of: Setting<Boolean>?, choose: () -> Unit) {
    if (of != null && InFront.may(tv.app)) return choose()
    choose() // it holds as soon as the box allows it, and until then the page says that it does not
    tv.sheets.show("allow") { Allow() }
}

/** The one thing this app cannot do for itself, step by step. */
@Composable
private fun Allow() {
    val tv = LocalTv.current
    val may = rememberMay(tv)
    var noPage by remember { mutableStateOf(false) }
    if (may) return QuestionSheet("This TV allows it", "Tallylamp can come to the front by itself now.", listOf(Answer("Good", primary = true) { tv.sheets.close("allow") }))
    if (noPage) return QuestionSheet(
        "This TV has no page for it", "A computer in the same network can allow it once, with adb and this line. It holds until the app is taken off.",
        listOf(Answer("Close", primary = true) { tv.sheets.close("allow") }),
    ) { Words(InFront.COMMAND, style = look.type.cell, lines = 3) }
    QuestionSheet(
        "This TV has to allow it first",
        "Android lets an app come to the front by itself only when it may draw over other apps.\n1. Open that list.\n2. Turn Tallylamp on in it.\n3. Come back with Back.",
        listOf(
            Answer("Open that list", primary = true) { noPage = !InFront.ask(tv.app) },
            Answer("Not now") { tv.sheets.close("allow") },
        ),
    )
}

@Composable
private fun CopyFrom() {
    val tv = LocalTv.current
    val hub = LocalTv.current.hub.value ?: return
    val says = tv.keeping.says
    val found by produceState<tallylamp.core.house.Answer<List<ScreenSetup>>?>(null) { value = hub.client.configs() }
    SideSheet("Make it like another TV", "What was chosen here gives way.") {
        when (val f = found) {
            null -> Waiting("Asking which there are")
            is Failed -> Words(f.say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
            is Good -> {
                val others = f.value.filter { !it.`this` }
                if (others.isEmpty()) Words("No other screen with this app has chosen anything yet.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
                others.forEachIndexed { i, o ->
                    ListRow(o.name, {
                        tv.scope.launch {
                            val had = tv.settings.now
                            when (val a = tv.settings.copyFrom(o.id)) {
                                is Good -> {
                                    tv.sheets.close("copy")
                                    tv.notices.undo("This TV is like ${o.name} now.", back = { tv.settings.change { had } }, gone = {})
                                }
                                is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
                            }
                        }
                    }, Modifier.focusName("copy/$i", begins = i == 0), "Changed ${Say.midway(says.ago(o.updated, System.currentTimeMillis() / 1000))}" + if (o.gone) ", signed out" else "", icon = Icon.TV)
                }
            }
        }
    }
}

@Composable
private fun SignOut() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    QuestionSheet(
        "Sign this TV out?", "It forgets your house. Recordings, favorites and what was chosen for this TV stay there.",
        listOf(Answer("Stay", primary = true) { tv.sheets.close("out") }, Answer("Sign out", icon = Icon.SIGN_OUT) {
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

internal fun asksGrownUp(tv: Tv) = tv.notices.say("A grown-up can change that.")

// ---- recordings, channels, about ----

@Composable
private fun recordings(s: Settings): List<Line> {
    val tv = LocalTv.current
    val (house, save) = rememberHouse()
    fun minutes(title: String, now: Int, of: List<Int>, how: (Int) -> House) = {
        tv.sheets.show("pad") {
            SideSheet(title) { of.forEach { n -> ListRow(if (n == 0) "Not a minute" else Say.many(n, "minute"), { tv.sheets.close("pad"); save(how(n)) }, Modifier.focusName("pad/$n", begins = n == now), chosen = n == now) } }
        }
    }
    val own = linesOf(Group.RECORDINGS, s)
    val at = own.indexOfFirst { it is Line.Head && it.name == "Reminders" }.let { if (it < 0) own.size else it }
    val pads = if (house == null) emptyList() else listOf(
        Line.Does("house/before", "Begin early", if (house.padStart == 0) "Not a minute" else Say.many(house.padStart, "minute"), about = "For everything that is recorded in the house from now on. One recording or one show can have its own.", onPress = minutes("Begin early", house.padStart, listOf(0, 1, 2, 5, 10, 15, 30)) { house.copy(padStart = it) }),
        Line.Does("house/after", "Run over", if (house.padStop == 0) "Not a minute" else Say.many(house.padStop, "minute"), about = "After the end the guide gives, for the whole house. Late in the evening it is at least ten minutes, because programs run late then.", onPress = minutes("Run over", house.padStop, listOf(0, 1, 5, 10, 15, 30, 60)) { house.copy(padStop = it) }),
    )
    val goes = if (house == null) emptyList() else listOf(
        Line.Does(
            "house/goes", "Delete single recordings", if (house.recordDays == 0) "Never by itself" else "After ${Say.many(house.recordDays, "day")}", icon = null,
            about = "Of the whole house. A show has a rule of its own, and one recording can have another number of days: hold OK on it. What somebody is in the middle of stays.",
        ) {
            tv.sheets.show("goes") {
                SideSheet("Delete single recordings", "Counted from today on, so nothing goes at once.") {
                    for (n in listOf(0, 7, 14, 30, 60, 90, 180)) ListRow(if (n == 0) "Never by itself" else "After ${Say.many(n, "day")}", { tv.sheets.close("goes"); save(house.copy(recordDays = n)) }, Modifier.focusName("goes/$n", begins = n == house.recordDays), chosen = n == house.recordDays)
                }
            }
        },
    )
    val at2 = Line.Does("remind/at", "Remind me at a time", about = "Of any channel, at any hour.", icon = Icon.BELL) { tv.keeping.remindAt() }
    return own.take(at) + pads + goes + own.drop(at) + at2
}

@Composable
private fun channels(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    var hidden by remember { mutableStateOf<Hidden?>(null) }
    LaunchedEffect(hub) {
        suspend fun asks() = (hub.client.hiddenThings() as? Good)?.let { hidden = it.value }
        asks()
        hub.changed.collect { if (it == "hidden" || it == "all") asks() }
    }
    val n = hidden?.let { it.channels.size + it.groups.size }
    val room = remember(hub) { GuideRoom.of(tv, hub) }
    val groups = room.every
    val out = s[All.Channels.groupsOff].toSet()
    val (house, saveHouse) = rememberHouse()
    val phone = "settings/channels"
    return linesOf(Group.CHANNELS, s, leaveOut = setOf(All.Channels.groups.id, All.Channels.groupsOff.id, All.Channels.groupsBy.id, All.Channels.favoritesOnly.id)) + listOfNotNull(house?.let { h ->
        Line.Does("channel/numbers", "Numbers as the provider has them", on = h.numbers == "provider", about = "Otherwise channels are numbered as this house lists them. For everybody here. A number somebody gave a channel by hand stays. Two channels of the provider can have the same one.") {
            saveHouse(h.copy(numbers = if (h.numbers == "provider") "" else "provider"))
            hub.stale()
        }
    }) + Line.Does(
        "group/by", All.Channels.groupsBy.label, if (s[All.Channels.groups].isNotEmpty()) "By hand" else s[All.Channels.groupsBy].label, about = "Whoever finds channels by the provider's groups has them right behind Favorites, Recent and All. Hold OK on a group in the guide to move it by hand.", icon = Icon.SORT,
    ) { tv.sheets.show("by") { GroupsBySheet(OnPage(tv, hub), null) } } + Line.Does(
        GROUPS, "Groups", "${groups.count { it.id !in out }} of ${groups.size}", about = "Which groups the guide and the channel list have on this TV, and in which order.", icon = Icon.CHANNELS,
    ) {
        desk.inside(GROUPS) {
            val now by tv.settings.state.collectAsState()
            Ordered("Groups", room.every.map { it.id to it.name }, { it !in now[All.Channels.groupsOff] }, { id -> tv.settings.choose(All.Channels.groupsOff, now[All.Channels.groupsOff].let { if (id in it) it - id else it + id }) }) { tv.settings.choose(All.Channels.groups, it) }
        }
    } + Line.Does(
        "channel/hidden", "Hidden channels and groups", n?.let { if (it == 0) "None" else "$it" }.orEmpty(), about = "What you have hidden from the guide and the lists. OK brings one back.", icon = Icon.CLOSE,
    ) { tv.sheets.show("hidden") { HiddenThings() } } + Line.Does(
        "channel/phone", "Many at once", about = "Names, numbers, logos, own groups and what is hidden: all of that goes faster with a finger. Scan this with a phone.", icon = Icon.PHONE, phone = phone,
    ) { tv.sheets.show("phone") { OnPhone("Channels on your phone", phone) } } + Line.Does(
        "channel/bring", "Bring favorites from another app", about = "Send its backup, a playlist or a list of names from a phone. The house finds each channel, and shows what it is not sure of before anything is saved.", icon = Icon.FETCH, phone = "$phone?at=bring",
    ) { tv.sheets.show("phone") { OnPhone("Bring favorites from another app", "$phone?at=bring") } }
}

/** The bar, the banner and the lists over the picture. Its buttons stand in one list, with what is left out among them: two lines of names would be a riddle. */
@Composable
private fun banner(s: Settings, desk: Desk): List<Line> {
    val tv = desk.tv
    val all = ordered(s[All.Banner.buttons])
    val own = linesOf(Group.BANNER, s, leaveOut = setOf(All.Banner.buttons.id, All.Banner.buttonsOff.id))
    val at = own.indexOfFirst { it.id == All.Banner.listForm.id }.let { if (it < 0) own.size else it }
    val buttons = Line.Does(BUTTONS, "Buttons in the bar", "${all.count { it.id !in s[All.Banner.buttonsOff] }} of ${all.size}", about = "Hold OK over the picture, or press Down in the bar, to get to them. Here they are taken in and out and put in order.", icon = Icon.MORE) {
        desk.inside(BUTTONS) {
            val now by tv.settings.state.collectAsState()
            Ordered("Buttons in the bar", ordered(now[All.Banner.buttons]).map { it.id to it.label }, { it !in now[All.Banner.buttonsOff] }, { id -> tv.settings.choose(All.Banner.buttonsOff, now[All.Banner.buttonsOff].let { if (id in it) it - id else it + id }) }) {
                tv.settings.choose(All.Banner.buttons, it)
            }
        }
    }
    return own.take(at) + buttons + own.drop(at)
}

private const val BUTTONS = "banner/buttons"
private const val GROUPS = "channel/groups"

@Composable
private fun HiddenThings() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var back by remember { mutableStateOf(emptySet<String>()) }
    val found = rememberRead { hub.client.hiddenThings() }
    SideSheet("Hidden channels and groups", "OK brings one back.") {
        val f = found.value ?: return@SideSheet NotYet(found)
        if (f.groups.isEmpty() && f.channels.isEmpty()) Words("Nothing is hidden. Hold OK on a channel to hide it.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
        fun turn(key: String, name: String) {
            val on = key in back
            back = if (on) back - key else back + key
            tv.scope.launch {
                (hub.client.hidden(key, on) as? Failed)?.let { tv.notices.say(it.say, Notices.Kind.WARN) } ?: tv.notices.say(if (on) "$name is hidden." else "$name is back.", Notices.Kind.GOOD)
                hub.did("hidden")
            }
        }
        val rows = f.groups.map { Triple(it.key, it.name, Say.many(it.count, "channel")) } + f.channels.map { Triple(it.key, it.title, "") }
        val rest = rows.map { it.first } - back
        // One at a time is a long way for whoever has hidden a whole list. It can be had back as it was, too.
        if (rest.size > 1) ListRow("Show all of them", {
            fun all(on: Boolean, then: () -> Unit) = tv.scope.launch {
                (hub.client.hidden(rest, !on) as? Failed)?.let { tv.notices.say(it.say, Notices.Kind.WARN) } ?: then()
                hub.did("hidden")
            }
            all(true) {
                back = back + rest
                tv.notices.undo("${Say.many(rest.size, "of them", "of them")} ${if (rest.size == 1) "is" else "are"} back.", back = { all(false) { back = back - rest.toSet() } }, gone = {})
            }
        }, Modifier.focusName("hidden/all"), icon = Icon.CHECK)
        rows.forEachIndexed { i, (key, name, sub) -> ListRow(name, { turn(key, name) }, Modifier.focusName("hidden/$key", begins = i == 0), sub, end = if (key in back) "Back" else "Hidden") }
    }
}

@Composable
private fun about(s: Settings): List<Line> {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val health by produceState<String?>(null) { value = (hub.client.health() as? Good)?.value?.version }
    val c = boot?.catalog
    return listOf(
        Line.Does("about/app", "This app", BuildConfig.VERSION_NAME, about = "Version ${BuildConfig.VERSION_NAME}, build ${BuildConfig.VERSION_CODE}, on ${Build.MODEL} with Android ${Build.VERSION.RELEASE}.", icon = Icon.TV) { tv.sheets.show("update") { UpdateSheet() } },
        Line.Does("about/house", "The house", health.orEmpty(), about = "At ${hub.address.host}." + if (c != null) " ${Say.many(c.channels, "channel")}, ${Say.many(c.films, "movie")}, ${Say.many(c.shows, "show")}." else "", icon = Icon.HOUSE) { tv.sheets.show("phone") { OnPhone("The house on your phone", "settings/about") } },
    ) + linesOf(Group.ABOUT, s) + listOf(
        Line.Does("about/hints", "Show the hints again", about = "The small ones that say what holding a key does.", icon = Icon.HELP) {
            tv.knows(tv.known.copy(hints = emptyMap()))
            tv.notices.say("Each hint is shown three times more.", Notices.Kind.GOOD)
        },
        tallylamp.tv.logs.leaveLogLine(tv),
        Line.Does("about/licenses", "Licenses", about = "What Tallylamp is made with, and under which terms, in full.", icon = Icon.INFO) { tv.sheets.show("licenses") { tallylamp.tv.licenses.LicensesSheet() } },
    )
}

// ---- a phone ----

/** A page of the web app as a code for a phone's camera. */
@Composable
internal fun PhoneCode(page: String) {
    val hub = LocalTv.current.hub.value ?: return
    QrCode(hub.client.page(page).toString(), 132.dp, "Code for a phone: ${hub.client.page(page)}")
}

@Composable
internal fun OnPhone(title: String, page: String) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    QuestionSheet(title, "Scan this with a phone that watches here too.", listOf(Answer("Close", primary = true) { tv.sheets.close("phone") })) {
        Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
            QrCode(hub.client.page(page).toString(), 196.dp, "Code for a phone: ${hub.client.page(page)}")
            Words(hub.client.page(page).toString(), style = look.type.small, color = look.tones.ink2, lines = 2)
        }
    }
}
