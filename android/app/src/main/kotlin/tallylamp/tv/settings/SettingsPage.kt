package tallylamp.tv.settings

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.tv.kit.each
import tallylamp.core.guide.logosRequired
import tallylamp.core.pages.Page
import tallylamp.core.settings.Accent
import tallylamp.core.settings.All
import tallylamp.core.settings.Glass
import tallylamp.core.settings.Group
import tallylamp.core.settings.Holds
import tallylamp.core.settings.Kind
import tallylamp.core.settings.PersonSetting
import tallylamp.core.settings.Setting
import tallylamp.core.settings.Settings
import tallylamp.core.settings.startOrder
import tallylamp.core.wire.Prefs
import tallylamp.core.words.Say
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.FocusMemory
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.NameAndValue
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchMark
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.restsOnLines
import tallylamp.tv.look.Tones
import tallylamp.tv.look.look

/** Colors are shown as such, beside their names. */
private fun colorOf(of: Setting<*>, s: Settings): ((Any) -> Color)? = when (of.id) {
    All.Look.accent.id -> { a -> Tones.of(s[All.Look.theme], s[All.Look.glass], a as Accent).focus }
    All.Look.glass.id -> { g -> Tones.of(s[All.Look.theme], g as Glass).glass4 }
    else -> null
}

private fun Group.icon() = when (this) {
    Group.THIS_TV -> Icon.TV
    Group.PICTURE -> Icon.SHAPE
    Group.AUDIO -> Icon.AUDIO
    Group.REMOTE -> Icon.KEYBOARD
    Group.GUIDE -> Icon.GUIDE
    Group.BANNER -> Icon.DOCK
    Group.CHANNELS -> Icon.CHANNELS
    Group.RECORDINGS -> Icon.RECORD
    Group.TITLES -> Icon.MOVIES
    Group.PEOPLE -> Icon.PEOPLE
    Group.LOOK -> Icon.SUN
    Group.HOUSE -> Icon.HOUSE
    Group.ABOUT -> Icon.INFO
}

/** What the middle of the page shows instead of the list, until Back: the choices of one setting, or a dial. The picture stays beside it, so that whatever is tried is seen. */
internal class Inside(val from: String, val content: @Composable () -> Unit)

/** What the parts of the page share. */
internal class Desk(val tv: Tv, private val open: (Inside?) -> Unit) {
    fun inside(from: String, content: @Composable () -> Unit) = open(Inside(from, content))
    fun close() = open(null)
}

/** Every key of a remote has a page of its own, as large as the screen; [Page.Settings] opens at it with this. */
const val KEYS = "KEYS"

/**
 * Settings: groups at the left, the choices of the one in focus beside them, the running picture at the right with what there is to say about the line in focus. Left leads from the choices to the groups,
 * and so does Back; no arrow ever changes anything here.
 */
@Composable
fun SettingsPage(group: String) = Guarded { own ->
    var keys by rememberSaveable(group) { mutableStateOf(group == KEYS) }
    BackHandler(keys && !LocalTv.current.sheets.any) { keys = false }
    var were by remember { mutableStateOf(false) }
    // Back from the remote's buttons leads to the line that opened them, in its section, whichever section Settings was opened at.
    if (keys && !own) KeysPage().also { were = true } else Groups(if (were) Group.REMOTE.name else group, if (were) "keys" else null, own) { keys = true }
}

@Composable
private fun Groups(group: String, from: String?, own: Boolean, onKeys: () -> Unit) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val s by tv.settings.state.collectAsState()
    val boot by hub.boot.collectAsState()
    val grown = boot?.profile?.kind != "kid"
    // A part in which nothing can be chosen yet is not there: some hold only what the model has.
    // A child has what goes with them, who is watching, and what this app is. How this TV is for everybody is not theirs to change.
    val groups = if (own) Group.entries.filter { it == Group.PEOPLE || it == Group.ABOUT || mineOf(it).isNotEmpty() } else Group.entries.filter { g -> (g != Group.HOUSE || grown) && (g !in setOf(Group.GUIDE, Group.BANNER, Group.TITLES) || linesOf(g, s).isNotEmpty() || mineOf(g).isNotEmpty()) }
    val begins = groups.firstOrNull { it.name == group } ?: groups.first()
    var at by rememberSaveable(group) { mutableStateOf(begins) }
    var focus by remember(group) { mutableStateOf(at) }
    var inside by remember { mutableStateOf<Inside?>(null) }
    var said by remember { mutableStateOf<Line?>(null) }
    val lasts = remember { mutableStateMapOf<Group, String>() }
    val memory = LocalFocusMemory.current
    val scope = rememberCoroutineScope()
    val desk = remember(tv) { Desk(tv) { now ->
        val from = inside?.from
        inside = now
        if (now == null && from != null) scope.launch { memory?.goSoon(from) } // the list is drawn anew, and focus is where it was
    } }
    // Asked for at another part while it was still there from before.
    var shown by rememberSaveable { mutableStateOf(group) }
    LaunchedEffect(group) {
        if (shown == group) return@LaunchedEffect
        shown = group
        inside = null
        if (group.isNotEmpty()) memory?.goSoon("group/$begins")
    }
    if (from != null) Begins(from)
    // Whoever runs down the groups sees them go by; the choices come when the finger rests.
    LaunchedEffect(focus) {
        if (focus == at) return@LaunchedEffect
        delay(90)
        at = focus
        said = null
    }
    val lines = Panel(at, s, desk, onKeys).let { all -> if (own) all.filter { it is Line.Mine || at == Group.PEOPLE || it is Line.Does && it.id.startsWith("about/") } + asksForGrownUp(at, tv) else all }
    val presses by rememberUpdatedState(lines.filter { it is Line.Screen || it is Line.Mine || it is Line.Does })
    TakesItsPlace(lines)
    fun toGroups() = memory?.go("group/$at")
    var inChoices by remember { mutableStateOf(false) }
    BackHandler((inChoices || inside != null) && !tv.sheets.any) { if (inside != null) desk.close() else toGroups() }
    Box(Modifier.fillMaxSize()) {
        val space = look.space
        Row(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32 + space.s12, end = space.gutterX), Arrangement.spacedBy(space.s16)) {
            Column(Modifier.width(CATEGORIES).padding(top = space.gutterY)) {
                Words("Settings", Modifier.padding(start = space.s12, bottom = space.s8), look.type.title)
                val scroll = rememberScrollState()
                Column(
                    Modifier.restsOnLines(scroll) { memory?.placed().orEmpty().filter { it.first.startsWith("group/") }.map { it.second } }
                        .verticalScroll(scroll).padding(bottom = space.gutterY).focusGroup().onPreviewKeyEvent { e ->
                        if (e.key != Key.DirectionRight) return@onPreviewKeyEvent false
                        if (e.type == KeyEventType.KeyDown) {
                            fun enter() = lasts[at]?.let { memory?.go(it) } == true || presses.firstOrNull()?.let { memory?.go(it.id) } == true
                            if (focus != at || !enter()) {
                                at = focus // somebody is faster than the list: it goes there as soon as it is drawn
                                scope.launch { for (n in 0 until 20) { withFrameNanos { }; if (enter()) break } }
                            }
                        }
                        true
                    },
                ) {
                    for (g in groups) GroupRow(g, g == at && (inChoices || inside != null), g == begins) { if (!inChoices && inside == null || it) focus = g }
                }
            }
            Column(Modifier.weight(1f).padding(top = space.gutterY).fillMaxHeight()) {
                val now = inside
                key(at) {
                    // How far the list was gone down is kept while a choice or a dial stands in its place: Back has to find the line it was opened from, however far down that was.
                    val state = rememberLazyListState()
                    if (now != null) key(now) { now.content() } else LazyColumn(
                        Modifier.fillMaxSize().onFocusChanged { inChoices = it.hasFocus }.onPreviewKeyEvent { e ->
                            if (e.key != Key.DirectionLeft) return@onPreviewKeyEvent false
                            if (e.type == KeyEventType.KeyDown) toGroups()
                            true
                        }.focusGroup(),
                        state, contentPadding = PaddingValues(top = space.s4, bottom = space.gutterY + space.s24),
                    ) {
                        each(lines, { it.id }) { i, l ->
                            Box(Modifier.onFocusChanged {
                                if (it.hasFocus) {
                                    lasts[at] = l.id
                                    said = l
                                }
                            }) { LineOf(l, i == 0, s, boot?.prefs, desk) }
                        }
                    }
                }
            }
            // It ends where the page does, also below: with margins set, what runs on past them is what this TV cuts off.
            Column(Modifier.width(SIDE).fillMaxHeight().padding(top = space.gutterY, bottom = space.gutterY), Arrangement.spacedBy(space.s16)) {
                // A line that is drawn anew says what it says now, such as how many are hidden.
                val of = said?.takeIf { l -> inChoices || inside != null && l.id == inside?.from }?.let { l -> lines.firstOrNull { it.id == l.id } ?: l }
                // A code for a phone, and the order in which the app decides what it opens with, take the room of the picture: with large words and margins not all of it would fit.
                if ((of as? Line.Does)?.phone == null && (of as? Line.Screen)?.of?.id !in OF_THE_START) SmallPicture(Modifier.size(SIDE, SIDE * 9 / 16))
                if (of != null) About(of, s) else Words(aboutOf(at), Modifier.padding(horizontal = space.s4), look.type.body, look.tones.ink2, lines = 8)
            }
        }
        MainRail(Page.Settings())
    }
}

/**
 * A line that could not be had gives way to what was asked for, as after a PIN: the ring goes to that. The nearest line that stays can be one that does something at once.
 */
@Composable
private fun TakesItsPlace(lines: List<Line>) {
    val memory = LocalFocusMemory.current ?: return
    val had = remember { mutableListOf<Line>() }
    val ids = lines.map { it.id }
    // Seen while the list is drawn anew, before Compose gives the focus to whatever comes first.
    val next = remember(ids) { cameFor(had, lines, memory.last) }
    LaunchedEffect(ids) {
        had.clear()
        had += lines
        if (next == null) return@LaunchedEffect
        // Twice: what had the focus may only now be taken off, and then Android gives it to whatever stands first.
        for (n in 0 until 24) {
            if (n % 8 == 0 && n > 0 && memory.last == next) break
            memory.go(next)
            withFrameNanos { }
        }
    }
}

/** The line that now stands where the [ring]'s was, when that one stood for what could not be had: the first new one after the last that stayed. Else null. */
internal fun cameFor(had: List<Line>, now: List<Line>, ring: String?): String? {
    val at = had.indexOfFirst { it.id == ring }
    if (at < 0 || (had[at] as? Line.Does)?.lacks != true || now.any { it.id == ring }) return null
    val stayed = had.take(at).lastOrNull { was -> was !is Line.Head && now.any { it.id == was.id } }
    val from = now.indexOfFirst { it.id == stayed?.id } + 1
    return now.drop(from).firstOrNull { n -> n !is Line.Head && had.none { it.id == n.id } }?.id
}

/** The rest is for grown-ups, and they get to it as themselves. */
private fun asksForGrownUp(at: Group, tv: Tv): List<Line> = if (at == Group.ABOUT || at == Group.PEOPLE) emptyList() else listOf(
    Line.Does("own/more", "Switch to an adult profile", about = "Only an adult profile can change settings for this TV and for everyone.") { tv.open(Page.People) },
)

/** Something that is just being drawn has focus as soon as it is there, which mostly is the next frame: a key that comes after the one that opened it finds it already. */
internal suspend fun FocusMemory.goSoon(name: String) {
    for (n in 0 until 40) {
        withFrameNanos { }
        if (go(name)) return
    }
}

/** What stands inside begins there. */
@Composable
internal fun Begins(name: String) {
    val memory = LocalFocusMemory.current
    LaunchedEffect(Unit) { memory?.goSoon(name) }
}

/** The page is categories, their lines and, at the right, what there is to say about the line in focus. */
private val CATEGORIES = 208.dp
internal val SIDE = 248.dp

private fun aboutOf(g: Group) = when (g) {
    Group.THIS_TV -> "How Tallylamp starts and closes on this TV, the TV's name, screen margins and updates."
    Group.PICTURE -> "How video fits the screen, frame rate matching, buffering and picture in picture."
    Group.AUDIO -> "Languages, audio output and subtitles."
    Group.REMOTE -> "What the remote buttons do, changing channels and skipping."
    Group.GUIDE -> "How the guide looks and what its buttons do."
    Group.BANNER -> "What appears over the video, and for how long."
    Group.CHANNELS -> "Channel order, groups and hidden channels."
    Group.RECORDINGS -> "Recording options, extra time and reminders."
    Group.TITLES -> "Movies, shows and search."
    Group.PEOPLE -> "Profiles, private watching and PIN protection."
    Group.LOOK -> "Colors, text size and motion."
    Group.HOUSE -> "Your provider connection, server storage, program guides, devices and backups."
    Group.ABOUT -> "Versions, help with a remote or playback, and licenses."
}

@Composable
private fun GroupRow(g: Group, here: Boolean, begins: Boolean, onFocus: (press: Boolean) -> Unit) {
    val tones = look.tones
    Pressable({ onFocus(true) }, Modifier.fillMaxWidth().focusName("group/$g", begins).onFocusChanged { if (it.isFocused) onFocus(false) }, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else if (here) tones.glass2 else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control))
                // A shade lower than a button, so that all thirteen stand whole on the screen at the usual text size.
                .heightIn(min = look.space.controlHeight - look.space.s2).padding(horizontal = look.space.s12, vertical = look.space.s2),
            Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
        ) {
            Drawing(g.icon(), size = 17.dp, color = if (focused) tones.onFocus else tones.ink2)
            Words(g.label, style = look.type.label, color = if (focused) tones.onFocus else tones.ink1, lines = 2)
        }
    }
}

// ---- one line ----

@Composable
private fun LineOf(l: Line, first: Boolean, s: Settings, prefs: Prefs?, desk: Desk) = when (l) {
    is Line.Head -> Heading(l.name, first)
    is Line.Says -> Words(l.words, Modifier.padding(horizontal = look.space.s12, vertical = look.space.s8), look.type.body, look.tones.ink2, lines = 8)
    is Line.Does -> Row2(
        l.label, l.onPress, Modifier.focusName(l.id), l.sub, l.onHold, end = l.end,
        before = l.before?.let { face -> { _: Boolean -> face() } } ?: l.icon?.takeIf { l.thing }?.let { icon -> { inFocus: Boolean -> Sign(icon, inFocus) } },
        trail = l.trail, on = l.on, opens = l.opens,
    )
    is Line.Screen -> ScreenLine(l.of, s, desk)
    is Line.Mine -> if (prefs != null) MineLine(l.of, prefs, desk) else Unit
}

/** A section begins: larger than its lines, and after the first one set off by a hairline. */
@Composable
private fun Heading(name: String, first: Boolean) = Column(Modifier.fillMaxWidth().padding(top = if (first) 0.dp else look.space.s12)) {
    if (!first) Box(Modifier.fillMaxWidth().padding(horizontal = look.space.s12).height(1.dp).background(look.tones.line))
    Words(name, Modifier.padding(start = look.space.s12, top = look.space.s12, bottom = look.space.s4), look.type.head, look.tones.ink2, lines = 2)
}

/** The sign of one thing of a list, as wide as a face, so that the names of all of them begin in one column. */
@Composable
private fun Sign(icon: Icon, inFocus: Boolean) = Box(Modifier.size(FACE), Alignment.Center) { Drawing(icon, size = 18.dp, color = if (inFocus) look.tones.onFocus else look.tones.ink1) }

internal val FACE = 28.dp

@Composable
private fun <T : Any> ScreenLine(of: Setting<T>, s: Settings, desk: Desk) {
    val tv = desk.tv
    val hold = { tv.sheets.show("setting") { SettingMenu(of) } }
    val switch = of.kind as? Kind.Switch
    if (switch != null) {
        @Suppress("UNCHECKED_CAST") val it = of as Setting<Boolean>
        // One that is required stands on, whatever was chosen, and says why when it is pressed.
        val required = it == All.Guide.logos && logosRequired(s)
        val on = required || s[it]
        Row2(it.label, { if (required) tv.notices.say(it.about) else if (on) tv.settings.choose(it, false) else turnsOn(tv, it) }, Modifier.focusName(it.id), onHold = hold, on = on)
    } else {
        val end = if (of.id == All.ThisTv.channel.id) nameOf(tv, s[All.ThisTv.channel]) else of.valueIn(s)
        Row2(of.label, { opens(of, desk) }, Modifier.focusName(of.id), onHold = hold, end = end)
    }
}

/** Some need the box to allow something first; without that they would be switches that do nothing. */
private fun turnsOn(tv: Tv, it: Setting<Boolean>) = when (it) {
    All.ThisTv.boot, All.ThisTv.wake, All.Recordings.wake -> allowed(tv, it) { tv.settings.choose(it, true) }
    else -> tv.settings.choose(it, true)
}

private fun <T : Any> opens(of: Setting<T>, desk: Desk) {
    val tv = desk.tv
    val stays = of.group in setOf(Group.PICTURE, Group.AUDIO, Group.LOOK) // somebody tries one after the other and looks at the picture
    when (val k = of.kind) {
        is Kind.One<*> -> {
            @Suppress("UNCHECKED_CAST") val all = (k.options as List<T>).filter { it != tallylamp.core.settings.Order.HAND } // that is made in a list, and not chosen for all of them
            desk.inside(of.id) { Choose(of.label, all, { s -> s[of] }, { of.kind.say(it) }, desk, stays, colorOf(of, tv.settings.now)) { tv.settings.choose(of, it) } }
        }
        is Kind.Number -> {
            @Suppress("UNCHECKED_CAST") val it = of as Setting<Int>
            if (k.offered.size <= 8 || !k.isScale) desk.inside(of.id) { Choose(it.label, k.choices(tv.settings.now[it]), { s -> s[it] }, k::say, desk, stays) { n -> tv.settings.choose(it, n) } }
            else desk.inside(of.id) { Dial(it.label, k, { s -> s[it] }, it.default, desk) { n -> tv.settings.choose(it, n) } }
        }
        else -> if (of.id == All.ThisTv.channel.id) startChannel(tv)
    }
}

@Composable
private fun <T : Any> MineLine(of: PersonSetting<T>, prefs: Prefs, desk: Desk) {
    val hub = LocalHub.current
    fun choose(v: T) = hub.prefer { of.set(it, v) }
    val now = of.get(prefs)
    when (val k = of.kind) {
        Kind.Switch -> {
            @Suppress("UNCHECKED_CAST") Row2(of.label, { choose(!(now as Boolean) as T) }, Modifier.focusName(of.id), on = now as Boolean)
        }
        Kind.Keys -> {
            @Suppress("UNCHECKED_CAST") val langs = now as List<String>
            @Suppress("UNCHECKED_CAST") Row2(of.label, { desk.inside(of.id) { Languages(desk) { choose(it as T) } } }, Modifier.focusName(of.id), end = langs.take(2).joinToString(", ", transform = ::languageOf) + if (langs.size > 2) " and ${langs.size - 2} more" else "")
        }
        Kind.Text -> {
            @Suppress("UNCHECKED_CAST") Row2(of.label, {
                desk.inside(of.id) {
                    val p = hub.boot.collectAsState().value?.prefs ?: prefs
                    val all = listOf("off", "auto") + (p.languages + LANGUAGES).distinct()
                    Choose(of.label, all, { of.get(p) as String }, ::subtitlesSay, desk, true) { choose(it as T) }
                }
            }, Modifier.focusName(of.id), end = subtitlesSay(now as String))
        }
        is Kind.One<*> -> {
            @Suppress("UNCHECKED_CAST") val all = k.options as List<T>
            Row2(of.label, { desk.inside(of.id) { Choose(of.label, all, { of.get(hub.boot.collectAsState().value?.prefs ?: prefs) }, { of.kind.say(it) }, desk, true) { v -> choose(v) } } }, Modifier.focusName(of.id), end = of.kind.say(now))
        }
        is Kind.Number -> {
            @Suppress("UNCHECKED_CAST") val all = k.choices(now as Int) as List<T>
            Row2(of.label, { desk.inside(of.id) { Choose(of.label, all, { of.get(hub.boot.collectAsState().value?.prefs ?: prefs) }, { of.kind.say(it) }, desk, true) { v -> choose(v) } } }, Modifier.focusName(of.id), end = of.kind.say(now))
        }
    }
}

/**
 * A line of the page: its name, and at the right what is chosen ([NameAndValue]), a switch where it is one, or a small arrow where OK leads to more. [before] is for a list of things alone, such as
 * faces and devices; all other names begin in one column.
 */
@Composable
private fun Row2(
    title: String, onPress: () -> Unit, modifier: Modifier = Modifier, sub: String = "", onHold: (() -> Unit)? = null, end: String = "", before: (@Composable (inFocus: Boolean) -> Unit)? = null,
    trail: (@Composable () -> Unit)? = null, on: Boolean? = null, opens: Boolean = true,
) {
    val tones = look.tones
    Pressable(onPress, modifier.fillMaxWidth(), onHold, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control))
                .heightIn(min = look.space.row).padding(horizontal = look.space.s12, vertical = look.space.s8),
            Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
        ) {
            val ink = if (focused) tones.onFocus else tones.ink1
            val quiet = if (focused) tones.onFocus else tones.ink2
            before?.invoke(focused)
            NameAndValue(title, end, ink, quiet, Modifier.weight(1f), sub)
            trail?.invoke()
            if (on != null) SwitchMark(on, inFocus = focused)
            else if (opens) Drawing(Icon.RIGHT, size = 12.dp, color = if (focused) tones.onFocus else tones.ink3)
        }
    }
}

// ---- what there is to say about it ----

@Composable
private fun About(l: Line, s: Settings) = Column(Modifier.padding(horizontal = look.space.s4), Arrangement.spacedBy(look.space.s8)) {
    val quiet = look.tones.ink2
    @Composable
    fun Name(it: String) = Words(it, style = look.type.head, lines = 3)
    @Composable
    fun Says(it: String) {
        if (it.isNotEmpty()) Words(it, style = look.type.body, color = quiet, lines = 9)
    }
    @Composable
    fun Note(it: String) = Words(it, style = look.type.small, color = look.tones.ink3, lines = 3)
    when (l) {
        is Line.Screen -> {
            Name(l.of.label)
            Says(aboutOf(l.of, s, LocalTv.current.outside.any))
            if (l.of.id in OF_THE_START) Steps(s)
            val apart = s.entries.keys.count { it.startsWith(l.of.id + "@") }
            if (apart > 0) Words("Changed for ${Say.many(apart, "channel or title", "channels and titles")}.", style = look.type.small, color = quiet, lines = 2)
            Note(Holds.TV.says)
            Note("Long press OK to reset it.")
        }
        is Line.Mine -> {
            Name(l.of.label)
            Says(l.of.about)
            Note(Holds.PROFILE.says)
        }
        is Line.Does -> {
            Name(l.label)
            Says(l.about)
            l.phone?.let { PhoneCode(it) }
            l.holds?.let { Note(it.says) }
        }
        else -> Unit
    }
}

/** The settings that go into what the app opens with: the help of each says the whole order under it ([Steps]). */
private val OF_THE_START = setOf(All.ThisTv.opens.id, All.ThisTv.asLeft.id, All.ThisTv.resume.id, All.ThisTv.channel.id)

/** The order in which the app decides what it opens with, since "Start screen" alone is not all of it. */
@Composable
private fun Steps(s: Settings) {
    val tv = LocalTv.current
    val boot by LocalHub.current.boot.collectAsState()
    val channel = s[All.ThisTv.channel].takeIf { it.isNotEmpty() }?.let { nameOf(tv, it) }
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s4)) {
        Words("When Tallylamp comes up:", style = look.type.small, color = look.tones.ink2)
        startOrder(s, channel, boot?.locks?.start == true).forEachIndexed { i, step -> Words("${i + 1}. $step", style = look.type.small, lines = 4) }
    }
}

/** Held: a setting goes back to its default, or all of its section does, and either can be undone. */
@Composable
private fun <T : Any> SettingMenu(of: Setting<T>) {
    val tv = LocalTv.current
    val s by tv.settings.state.collectAsState()
    val apart = s.entries.keys.count { it.startsWith(of.id + "@") }
    fun resets(said: String, how: (Settings) -> Settings) = {
        tv.sheets.close("setting")
        val had = tv.settings.now
        val took = tv.settings.change(how)
        val after = tv.settings.now
        // Undo gives back what this reset took and nothing else: a choice made since stays.
        if (took && after != had) tv.undoChoice(said, had)
    }
    SideSheet(of.label) {
        ListRow(
            "Reset this setting", resets("${of.label} reset to its default.") { it.without(of) }, Modifier.focusName("back/one", begins = true),
            "Default: ${of.kind.say(of.default).ifEmpty { "none" }}." + if (apart > 0) " Also clears ${Say.many(apart, "change", "changes")} made for single channels and titles." else "",
            icon = Icon.RESTART, subLines = 4,
        )
        ListRow(
            "Reset ${of.group.label} on this TV", resets("${of.group.label} reset to its defaults.") { it.without(of.group) }, Modifier.focusName("back/all"),
            "Every setting of this section for this TV" + (if (of.group == Group.REMOTE) ", button assignments" else "") + ", and changes for single channels and titles. Profile and household settings stay.",
            icon = Icon.RESTART, subLines = 5,
        )
    }
}
