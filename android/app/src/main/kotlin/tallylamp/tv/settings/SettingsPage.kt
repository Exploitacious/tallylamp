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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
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
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.tv.kit.each
import tallylamp.core.pages.Page
import tallylamp.core.settings.Accent
import tallylamp.core.settings.All
import tallylamp.core.settings.Glass
import tallylamp.core.settings.Group
import tallylamp.core.settings.Kind
import tallylamp.core.settings.PersonSetting
import tallylamp.core.settings.Setting
import tallylamp.core.settings.Settings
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
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchMark
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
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
    Group.REMOTE -> Icon.KEYBOARD
    Group.GUIDE -> Icon.GUIDE
    Group.BANNER -> Icon.DOCK
    Group.CHANNELS -> Icon.CHANNELS
    Group.RECORDINGS -> Icon.RECORD
    Group.TITLES -> Icon.MOVIES
    Group.SEARCH -> Icon.SEARCH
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
    if (keys && !own) KeysPage { keys = false }.also { were = true } else Groups(group, if (were) "keys" else null, own) { keys = true }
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
    val groups = if (own) Group.entries.filter { it == Group.PEOPLE || it == Group.ABOUT || mineOf(it).isNotEmpty() } else Group.entries.filter { g -> (g != Group.HOUSE || grown) && (g !in setOf(Group.GUIDE, Group.BANNER, Group.TITLES, Group.SEARCH) || linesOf(g, s).isNotEmpty() || mineOf(g).isNotEmpty()) }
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
    fun toGroups() = memory?.go("group/$at")
    var inChoices by remember { mutableStateOf(false) }
    BackHandler((inChoices || inside != null) && !tv.sheets.any) { if (inside != null) desk.close() else toGroups() }
    Box(Modifier.fillMaxSize()) {
        val space = look.space
        Row(Modifier.fillMaxSize().padding(start = space.rail + space.gutterX - space.s32 + space.s12, end = space.gutterX), Arrangement.spacedBy(space.s16)) {
            Column(Modifier.width(210.dp).padding(top = space.gutterY)) {
                Words("Settings", Modifier.padding(start = space.s12, bottom = space.s12), look.type.title)
                Column(
                    Modifier.verticalScroll(rememberScrollState()).padding(bottom = space.gutterY).focusGroup().onPreviewKeyEvent { e ->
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
                    Arrangement.spacedBy(1.dp),
                ) {
                    for (g in groups) GroupRow(g, g == at && (inChoices || inside != null), g == begins) { if (!inChoices && inside == null || it) focus = g }
                }
            }
            Column(Modifier.weight(1f).padding(top = space.gutterY).fillMaxHeight()) {
                val now = inside
                if (now != null) key(now) { now.content() } else key(at) {
                    val state = rememberLazyListState()
                    LazyColumn(
                        Modifier.fillMaxSize().onFocusChanged { inChoices = it.hasFocus }.onPreviewKeyEvent { e ->
                            if (e.key != Key.DirectionLeft) return@onPreviewKeyEvent false
                            if (e.type == KeyEventType.KeyDown) toGroups()
                            true
                        }.focusGroup(),
                        state, contentPadding = PaddingValues(top = space.s4, bottom = space.gutterY + space.s24),
                    ) {
                        each(lines, { it.id }) { _, l ->
                            Box(Modifier.onFocusChanged {
                                if (it.hasFocus) {
                                    lasts[at] = l.id
                                    said = l
                                }
                            }) { LineOf(l, s, boot?.prefs, desk) }
                        }
                    }
                }
            }
            Column(Modifier.width(SIDE).fillMaxHeight().padding(top = space.gutterY), Arrangement.spacedBy(space.s16)) {
                SmallPicture(Modifier.size(SIDE, SIDE * 9 / 16))
                val of = said?.takeIf { l -> inChoices || inside != null && l.id == inside?.from }
                if (of != null) About(of, s) else Words(aboutOf(at), Modifier.padding(horizontal = space.s4), look.type.small, look.tones.ink2, lines = 5)
            }
        }
        MainRail(Page.Settings())
    }
}

/** The rest is for grown-ups, and they get to it as themselves. */
private fun asksForGrownUp(at: Group, tv: Tv): List<Line> = if (at == Group.ABOUT || at == Group.PEOPLE) emptyList() else listOf(
    Line.Does("own/more", "The rest is for grown-ups", about = "How this TV works for everybody is a grown-up's to change. They say that it is them who is watching, and find it here.", icon = Icon.LOCK) { tv.open(Page.People) },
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

internal val SIDE = 240.dp

private fun aboutOf(g: Group) = when (g) {
    Group.THIS_TV -> "How the app opens and is left on this TV, and what this TV is called."
    Group.PICTURE -> "What reaches the television and the receiver, and what you understand."
    Group.REMOTE -> "What each key does, and how far it skips."
    Group.GUIDE -> "How the guide looks and what OK does in it."
    Group.BANNER -> "What lies over the picture, and for how long."
    Group.CHANNELS -> "Which groups there are, and in which order."
    Group.RECORDINGS -> "How recordings begin and end, and how you are reminded."
    Group.TITLES -> "Movies and shows in the lists."
    Group.SEARCH -> "How searching begins."
    Group.PEOPLE -> "Who watches here, and what asks for a PIN."
    Group.LOOK -> "Colors, letters and movement on this TV."
    Group.HOUSE -> "The line, the room on the disk, the guides and the screens. What is long is easier on a phone: scan the code beside it."
    Group.ABOUT -> "Versions, and help with a remote or a channel that does not do what it should."
}

@Composable
private fun GroupRow(g: Group, here: Boolean, begins: Boolean, onFocus: (press: Boolean) -> Unit) {
    val tones = look.tones
    Pressable({ onFocus(true) }, Modifier.fillMaxWidth().focusName("group/$g", begins).onFocusChanged { if (it.isFocused) onFocus(false) }, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else if (here) tones.glass2 else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control)).heightIn(min = 32.dp).padding(horizontal = look.space.s12),
            Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
        ) {
            Drawing(g.icon(), size = 17.dp, color = if (focused) tones.onFocus else tones.ink2)
            Words(g.label, style = look.type.cell.copy(fontSize = look.type.label.fontSize, lineHeight = look.type.label.lineHeight), color = if (focused) tones.onFocus else tones.ink1, lines = 2)
        }
    }
}

// ---- one line ----

@Composable
private fun LineOf(l: Line, s: Settings, prefs: Prefs?, desk: Desk) = when (l) {
    is Line.Head -> Words(l.name, Modifier.padding(start = look.space.s12, top = look.space.s12, bottom = look.space.s4), look.type.small, look.tones.ink3)
    is Line.Says -> Words(l.words, Modifier.padding(horizontal = look.space.s12, vertical = look.space.s8), look.type.small, look.tones.ink2, lines = 6)
    is Line.Does -> Row2(
        l.label, l.onPress, Modifier.focusName(l.id), l.sub, l.onHold, l.icon, end = l.end, before = l.before, after = l.on?.let { on -> { SwitchMark(on, inFocus = it) } },
    )
    is Line.Screen -> ScreenLine(l.of, s, desk)
    is Line.Mine -> if (prefs != null) MineLine(l.of, prefs, desk) else Unit
}

@Composable
private fun <T : Any> ScreenLine(of: Setting<T>, s: Settings, desk: Desk) {
    val tv = desk.tv
    val hold = { tv.sheets.show("setting") { SettingMenu(of) } }
    val switch = of.kind as? Kind.Switch
    if (switch != null) {
        @Suppress("UNCHECKED_CAST") val it = of as Setting<Boolean>
        val on = s[it]
        Row2(it.label, { if (on) tv.settings.choose(it, false) else turnsOn(tv, it) }, Modifier.focusName(it.id), onHold = hold, after = { SwitchMark(on, inFocus = it) })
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
    val stays = of.group in setOf(Group.PICTURE, Group.LOOK) // somebody tries one after the other and looks at the picture
    when (val k = of.kind) {
        is Kind.One<*> -> {
            @Suppress("UNCHECKED_CAST") val all = (k.options as List<T>).filter { it != tallylamp.core.settings.Order.HAND } // that is made in a list, and not chosen for all of them
            desk.inside(of.id) { Choose(of.label, all, { s -> s[of] }, { of.kind.say(it) }, desk, stays, colorOf(of, tv.settings.now)) { tv.settings.choose(of, it) } }
        }
        is Kind.Number -> {
            @Suppress("UNCHECKED_CAST") val it = of as Setting<Int>
            if (k.offered.size <= 8 || !k.isScale) desk.inside(of.id) { Choose(it.label, k.offered, { s -> s[it] }, k::say, desk, stays) { n -> tv.settings.choose(it, n) } }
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
            @Suppress("UNCHECKED_CAST") Row2(of.label, { choose(!(now as Boolean) as T) }, Modifier.focusName(of.id), after = { SwitchMark(now as Boolean, inFocus = it) })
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
            @Suppress("UNCHECKED_CAST") val all = k.offered as List<T>
            Row2(of.label, { desk.inside(of.id) { Choose(of.label, all, { of.get(hub.boot.collectAsState().value?.prefs ?: prefs) }, { of.kind.say(it) }, desk, true) { v -> choose(v) } } }, Modifier.focusName(of.id), end = of.kind.say(now))
        }
    }
}

/** A line of the page. What it is called may take two lines, and so may what is chosen: nothing here ends in dots. */
@Composable
private fun Row2(
    title: String, onPress: () -> Unit, modifier: Modifier = Modifier, sub: String = "", onHold: (() -> Unit)? = null, icon: Icon? = null, end: String = "", before: (@Composable () -> Unit)? = null, after: (@Composable (inFocus: Boolean) -> Unit)? = null,
) {
    val tones = look.tones
    Pressable(onPress, modifier.fillMaxWidth(), onHold, ring = false) { focused ->
        Row(
            Modifier.fillMaxWidth().background(if (focused) tones.focus else tones.glass0.copy(alpha = 0f), RoundedCornerShape(look.space.control)).heightIn(min = 40.dp).padding(horizontal = look.space.s12, vertical = look.space.s8),
            Arrangement.spacedBy(look.space.s12), Alignment.CenterVertically,
        ) {
            val ink = if (focused) tones.onFocus else tones.ink1
            val quiet = if (focused) tones.onFocus else tones.ink2
            before?.invoke()
            if (icon != null) Drawing(icon, size = 18.dp, color = ink)
            Column(Modifier.weight(1f)) {
                Words(title, style = look.type.label, color = ink, lines = 2)
                if (sub.isNotEmpty()) Words(sub, style = look.type.small, color = quiet, lines = 2)
            }
            if (end.isNotEmpty()) Words(end, Modifier.widthIn(max = 168.dp), look.type.small, quiet, lines = 2, align = TextAlign.End)
            after?.invoke(focused)
        }
    }
}

// ---- what there is to say about it ----

@Composable
private fun About(l: Line, s: Settings) = Column(Modifier.padding(horizontal = look.space.s4), Arrangement.spacedBy(look.space.s8)) {
    val quiet = look.tones.ink2
    when (l) {
        is Line.Screen -> {
            Words(l.of.label, style = look.type.label, lines = 2)
            val about = aboutOf(l.of, s)
            if (about.isNotEmpty()) Words(about, style = look.type.small, color = quiet, lines = 6)
            val apart = s.entries.keys.count { it.startsWith(l.of.id + "@") }
            if (apart > 0) Words("Chosen apart for ${Say.many(apart, "channel or title", "channels and titles")}.", style = look.type.small, color = quiet, lines = 2)
            if (l.of.id in s.entries || apart > 0) Words("Hold OK to put it back" + firstOf(l.of), style = look.type.small, color = look.tones.ink3, lines = 3)
        }
        is Line.Mine -> {
            Words(l.of.label, style = look.type.label, lines = 2)
            if (l.of.about.isNotEmpty()) Words(l.of.about, style = look.type.small, color = quiet, lines = 6)
            Words("This goes with you to every screen.", style = look.type.small, color = look.tones.ink3, lines = 2)
        }
        is Line.Does -> {
            Words(l.label, style = look.type.label, lines = 2)
            if (l.about.isNotEmpty()) Words(l.about, style = look.type.small, color = quiet, lines = 7)
            l.phone?.let { PhoneCode(it) }
        }
        else -> Unit
    }
}

private fun <T : Any> firstOf(of: Setting<T>): String = of.kind.say(of.default).let { if (it.isEmpty() || of.kind == Kind.Keys) "." else ": $it." }

/** Held: one that was changed can be as it was, and so can all of its part. */
@Composable
private fun <T : Any> SettingMenu(of: Setting<T>) {
    val tv = LocalTv.current
    fun act(what: () -> Unit) = {
        tv.sheets.close("setting")
        what()
    }
    SideSheet(of.label) {
        ListRow("As it was", act { tv.settings.change { it.without(of) } }, Modifier.focusName("back/one", begins = true), of.kind.say(of.default), icon = Icon.RESTART)
        ListRow("All of ${of.group.label} as it was", act {
            val had = tv.settings.now
            tv.settings.change { it.without(of.group) }
            tv.notices.undo("${of.group.label} is as it was out of the box.", back = { tv.settings.change { had } }, gone = {})
        }, Modifier.focusName("back/all"), icon = Icon.RESTART, subLines = 2)
    }
}
