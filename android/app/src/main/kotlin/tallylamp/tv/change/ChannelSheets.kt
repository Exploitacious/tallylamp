package tallylamp.tv.change

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.browse.Menus
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Program
import tallylamp.core.guide.Shift
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.orNull
import tallylamp.core.house.programOf
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelDetail
import tallylamp.core.wire.ChannelEdit
import tallylamp.tv.guide.Where
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.Reply
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.search.earOf
import tallylamp.tv.settings.Pending
import tallylamp.tv.settings.Unavailable

// One small sheet for each thing about a channel, over whatever is there. What it is now stands under what it is to be, and how it came is always one press away.

/** What the house has made of a channel, and how the lists have it. A sheet that changes something of it waits for this, or says why it cannot: what was there before is what Undo brings back. */
@Composable
private fun rememberDetail(at: Where, c: ChannelRow): Reply<ChannelDetail> = asksFor(c.key) { at.room.hub.client.channel(c.key) }

private val Reply<ChannelDetail>.value: ChannelDetail? get() = (answer as? Good)?.value

private val ChannelDetail?.changed: ChannelEdit get() = this?.edit ?: ChannelEdit()

/** A name, typed with the box's keyboard or said. [came]: what it was called before anybody changed it, when that is something else. */
@Composable
internal fun NameEntry(title: String, before: String, came: String, /** The keyboard is there at once, but where somebody may have come to have its own name back. */ opens: Boolean = came.isEmpty(), onDone: (String) -> Unit) {
    var name by remember { mutableStateOf(before) }
    val context = LocalContext.current
    val ear = remember { earOf(context) }
    var listens by remember { mutableStateOf(false) }
    var no by remember { mutableStateOf("") }
    fun done(it: String) {
        if (it.isNotBlank() && it.trim() != before) onDone(it.trim())
    }
    LaunchedEffect(listens) {
        if (!listens) ear?.stop() else ear?.listen({ no = "Say the name" }, {}, { words, last ->
            name = words.replaceFirstChar { it.uppercase() }
            if (last) {
                listens = false
                no = ""
            }
        }, { why ->
            no = why
            listens = false
        })
    }
    SideSheet(title, if (before.isNotEmpty()) "Current name: $before" else "") {
        Entry(name, { name = it }, { name = it; done(it) }, Modifier.focusName("name", begins = true).padding(vertical = look.space.s4), hint = "Press OK to type", icon = Icon.EDIT, opens = opens)
        if (no.isNotEmpty()) Words(no, Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2, lines = 2)
        if (came.isNotEmpty()) ListRow(ORIGINAL, { onDone("") }, Modifier.focusName("came"), came, icon = Icon.RESTART)
        ListRow("Save", { done(name) }, Modifier.focusName("save"), if (name.isBlank() || name.trim() == before) "" else name.trim(), icon = Icon.CHECK)
        if (ear != null) ListRow("Speak the name", { listens = !listens }, Modifier.focusName("say"), icon = Icon.MICROPHONE)
    }
}

@Composable
internal fun RenameSheet(at: Where, c: ChannelRow) {
    val said = rememberDetail(at, c)
    val d = said.value ?: return SideSheet("Rename", c.name) { Pending(said) }
    NameEntry("Rename", c.name, d.was?.name?.takeIf { it != c.name || d.changed.name.isNotEmpty() }.orEmpty()) { name -> at.closing { Changes(at).rename(c, d.changed, name) } }
}

/** Digits straight from the remote, or from the pad for one that has none. Whose a number is already is said before it is taken. */
@Composable
internal fun NumberSheet(at: Where, c: ChannelRow) {
    val said = rememberDetail(at, c)
    val d = said.value
    var typed by remember { mutableStateOf("") }
    val n = typed.toIntOrNull() ?: 0
    val whose by produceState<Card?>(null, n) {
        value = null
        if (n <= 0) return@produceState
        delay(150) // more digits may come
        value = at.room.hub.client.numbers("$n").orNull()?.firstOrNull { it.number == n && it.key != c.key }
    }
    fun digit(it: Char) {
        if (typed.length < 5) typed = (typed + it).trimStart('0')
    }
    // Whoever types with the remote has only OK left to press.
    val memory = LocalFocusMemory.current
    var byKeys by remember { mutableStateOf(false) }
    LaunchedEffect(byKeys) { if (byKeys) memory?.go("digit/>") }
    fun save() {
        if (n > 0 && d != null) at.closing { Changes(at).number(c, d.changed, n) }
    }
    SideSheet("Channel number", if (c.number > 0) "${c.name} is channel ${c.number}" else "${c.name} has no number") {
        if (said.answer is Failed) return@SideSheet Pending(said)
        Column(Modifier.fillMaxWidth().onPreviewKeyEvent { e ->
            val it = when (val code = e.nativeKeyEvent.keyCode) {
                in 7..16 -> '0' + (code - 7)
                in 144..153 -> '0' + (code - 144)
                android.view.KeyEvent.KEYCODE_DEL -> '<'
                else -> return@onPreviewKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown) if (it == '<') typed = typed.dropLast(1) else if (e.nativeKeyEvent.repeatCount == 0) {
                digit(it)
                byKeys = true
            }
            true
        }, Arrangement.spacedBy(look.space.s8), Alignment.CenterHorizontally) {
            Words(typed.ifEmpty { "${c.number}".takeIf { c.number > 0 } ?: "–" }, style = look.type.digits, color = if (typed.isEmpty()) look.tones.ink3 else look.tones.ink1)
            val it = whose
            Words(
                if (it != null) "${it.title} has this number now. It will get another one." else if (n == 0) "Type it with the remote, or use the pad." else if (n == c.number) "That is the current number." else " ",
                Modifier.padding(horizontal = look.space.s12), look.type.small, if (it != null) look.tones.warn else look.tones.ink2, lines = 2, align = TextAlign.Center,
            )
            for (line in listOf("123", "456", "789", "<0>")) Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8)) {
                for (k in line) Pressable(
                    { when (k) { '<' -> typed = typed.dropLast(1); '>' -> save(); else -> digit(k) } }, Modifier.focusName("digit/$k", begins = k == '1'),
                    says = when (k) { '<' -> "Delete digit"; '>' -> "Save"; else -> "$k" }, align = Alignment.Center,
                ) { focused ->
                    Box(Modifier.size(72.dp, 38.dp).background(if (focused) look.tones.glass3 else look.tones.glass2, RoundedCornerShape(look.space.control)), Alignment.Center) {
                        when (k) {
                            '<' -> Drawing(Icon.BACK, size = 18.dp)
                            '>' -> Drawing(Icon.CHECK, size = 18.dp, color = if (n > 0) look.tones.ink1 else look.tones.ink3)
                            else -> Words("$k", style = look.type.head)
                        }
                    }
                }
            }
        }
        val came = d?.was?.number ?: 0
        if (d != null && d.changed.number > 0) ListRow(ORIGINAL, { at.closing { Changes(at).number(c, d.changed, 0) } }, Modifier.focusName("came"), if (came > 0) "$came" else "", icon = Icon.RESTART)
    }
}

/** A wall of what the house has under that name, and under any other that is looked for. The one in focus is named above, so that nobody chooses by a small picture alone. */
@Composable
internal fun LogoSheet(at: Where, c: ChannelRow) {
    val said = rememberDetail(at, c)
    val d = said.value
    var words by remember { mutableStateOf(c.name) }
    var text by remember { mutableStateOf("") }
    var on by remember { mutableStateOf("") }
    val search = asksFor(words) { at.room.hub.client.findChannels(words) }
    // One logo is many channels': a wall of the same picture helps nobody.
    val found = (search.answer as? Good)?.value?.filter { x -> x.logo.isNotEmpty() && x.key != c.key }?.distinctBy { x -> x.logo }
    fun take(logo: String) {
        if (d != null) at.closing { Changes(at).logo(c, d.changed, logo) }
    }
    SideSheet("Logo", on.ifEmpty { c.name }) {
        if (said.answer is Failed) return@SideSheet Pending(said)
        Row(Modifier.fillMaxWidth().padding(horizontal = look.space.s12, vertical = look.space.s4), Arrangement.spacedBy(look.space.s12)) {
            Choice("now", ORIGINAL, begins = true, onFocus = { on = ORIGINAL }, onPress = { take("") }) { Plate(d?.was?.name ?: c.name, d?.was?.logo ?: c.logo, d?.was?.plate ?: c.plate, c.hue, LOGO) }
            Choice("none", "No logo", onFocus = { on = "No logo, shows the name" }, onPress = { take("none") }) { Plate(c.name, "", "", c.hue, LOGO) }
        }
        Entry(text, { text = it }, { text = it; words = it.ifBlank { c.name } }, Modifier.focusName("words").padding(vertical = look.space.s8), hint = "Search other channels", icon = Icon.SEARCH)
        (search.answer as? Failed)?.let { return@SideSheet Unavailable(it.say, begins = false, again = search.again) }
        val all = found ?: return@SideSheet Waiting()
        if (all.isEmpty()) Words("No logos found for $words.", Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 2)
        for (line in all.chunked(4)) Row(Modifier.fillMaxWidth().padding(horizontal = look.space.s12, vertical = look.space.s4), Arrangement.spacedBy(look.space.s12)) {
            for (x in line) Choice("logo/${x.key}", x.title, onFocus = { on = x.title }, onPress = { take(x.key) }) { Plate(x.title, x.logo, x.plate, x.hue, LOGO) }
        }
    }
}

private val LOGO = 60.dp
private const val ORIGINAL = "Use original"

@Composable
private fun Choice(name: String, says: String, begins: Boolean = false, onFocus: () -> Unit, onPress: () -> Unit, content: @Composable () -> Unit) =
    Pressable(onPress, Modifier.focusName(name, begins).onFocusChanged { if (it.isFocused) onFocus() }, radius = 4.dp, says = says) { content() }

/**
 * Listings that come too early or too late. Left and Right move them by half hours, and what would be on now then stands there: whoever has the channel on beside it sees at once when it is right. [name]:
 * what is moved. [schedule]: of the channel that is looked at for that.
 */
@Composable
internal fun ShiftDial(name: String, looksAt: String, had: Int, schedule: List<Program>?, times: tallylamp.core.words.Say, now: Long, onDone: (Int) -> Unit) {
    var to by remember(had) { mutableIntStateOf(had) }
    SideSheet(Menus.SHIFT_TIMES, if (had == 0) name else "$name, now ${Shift.say(had)}") {
        Pressable(
            { onDone(to) }, Modifier.fillMaxWidth().padding(vertical = look.space.s4).focusName("dial", begins = true).onPreviewKeyEvent { e ->
                val by = when (e.nativeKeyEvent.keyCode) {
                    android.view.KeyEvent.KEYCODE_DPAD_LEFT -> -1
                    android.view.KeyEvent.KEYCODE_DPAD_RIGHT -> 1
                    else -> return@onPreviewKeyEvent false
                }
                if (e.type == KeyEventType.KeyDown) to = Shift.step(to, by)
                true
            }, says = "Listing times: ${Shift.say(to)}",
        ) {
            Column(Modifier.fillMaxWidth().background(look.tones.glass2, RoundedCornerShape(look.space.control)).padding(look.space.s16), Arrangement.spacedBy(look.space.s8), Alignment.CenterHorizontally) {
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12), verticalAlignment = Alignment.CenterVertically) {
                    Drawing(Icon.LEFT, size = 16.dp)
                    Words(Shift.say(to), Modifier.widthIn(min = 150.dp), look.type.head, align = TextAlign.Center)
                    Drawing(Icon.RIGHT, size = 16.dp)
                }
            }
        }
        Words("Left and Right change by 30 minutes. Press OK to save.", Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2, lines = 2)
        Column(Modifier.fillMaxWidth().padding(look.space.s12)) {
            Words(if (looksAt == name) "On now with this change" else "On $looksAt now with this change", style = look.type.small, color = look.tones.ink3)
            val p = schedule?.let { Shift.onNow(it, now, had, to) }
            Words(p?.title ?: if (schedule == null) " " else "No program information", style = look.type.label, lines = 2)
            Words(if (p != null) times.range(p.start, p.stop) else " ", style = look.type.small, color = look.tones.ink2)
        }
        if (had != 0) ListRow(ORIGINAL, { onDone(0) }, Modifier.focusName("came"), icon = Icon.RESTART)
    }
}

@Composable
internal fun ShiftSheet(at: Where, c: ChannelRow) {
    val said = rememberDetail(at, c)
    val d = said.value ?: return SideSheet(Menus.SHIFT_TIMES, c.name) { Pending(said) }
    ShiftDial(c.name, c.name, d.changed.shift, d.schedule.map(::programOf), at.room.words, at.room.clock.now()) { to -> if (to != d.changed.shift) at.closing { Changes(at).shift(c, d.changed, to) } else at.tv.sheets.close() }
}

/** Its own lock is not what keeps it closed. */
@Composable
internal fun LockedBySheet(at: Where, c: ChannelRow, by: List<String>) {
    val groups = at.room.scopes.filter { it.name in by }
    QuestionSheet(
        "${c.name} is locked by a group", "${by.joinToString(" and ")} ${if (by.size == 1) "is" else "are"} locked, and so is every channel in ${if (by.size == 1) "it" else "them"}.",
        groups.take(2).map { g -> Answer("Unlock ${g.name}") { at.closing { Changes(at).lockGroup(g.id, g.name, on = false) } } } + Answer("Cancel") { at.tv.sheets.close("locked-by") },
    )
}
