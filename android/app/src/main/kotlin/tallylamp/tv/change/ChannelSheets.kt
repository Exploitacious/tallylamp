package tallylamp.tv.change

import tallylamp.tv.settings.Unavailable
import tallylamp.tv.kit.rememberSending
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.kit.Sent
import tallylamp.tv.kit.Sending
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
import tallylamp.core.house.programOf
import tallylamp.core.wire.Card
import tallylamp.core.wire.ChannelDetail
import tallylamp.core.wire.ChannelEdit
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.guide.Where
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.NotYet
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.Read
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.draft
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.look.look
import tallylamp.tv.search.earOf
import tallylamp.tv.settings.Pending
import tallylamp.tv.settings.Unavailable

// One small sheet for each thing about a channel, over whatever is there. What it is now stands under what it is to be, and how it came is always one press away.

/**
 * What the house has made of a channel, and how the lists have it. Nothing about it is changed before that is here: Undo would not know what to go back to, and would take away what somebody had chosen long ago. [back]: with the
 * programs of so many hours before now.
 */
@Composable
internal fun rememberDetail(at: Where, key: String?, back: Int = 0): Read<ChannelDetail> = rememberRead(key) { key?.let { at.room.hub.client.channel(it, back) } }

/** Hours: listings can be moved by a day, and whoever moves them sees what would be on now. */
internal const val A_DAY_BACK = 26

private val ChannelDetail.changed: ChannelEdit get() = this.edit ?: ChannelEdit()

/**
 * A name, typed with the box's keyboard or said. [came]: what it was called before anybody changed it, when that is something else. [sending]: the name stays here until the server has taken it, which
 * is when whoever got it in [onDone] closes the sheet.
 */
@Composable
internal fun NameEntry(
    title: String, before: String, came: String, sending: Sending, /** The keyboard is there at once, but where somebody may have come to have its own name back. */ opens: Boolean = came.isEmpty(), onDone: (String) -> Unit,
) {
    var name by draft("name") { before }
    val context = LocalContext.current
    val ear = remember { earOf(context) }
    var listens by remember { mutableStateOf(false) }
    var no by remember { mutableStateOf("") }
    fun done(it: String) {
        when {
            it.isBlank() -> sending.no = "Type a name first."
            it.trim() == before -> sending.no = "That is the current name."
            else -> onDone(it.trim())
        }
    }
    LaunchedEffect(listens) {
        if (!listens) ear?.stop() else ear?.listen({ no = "Say the name" }, {}, { words, last ->
            name = words.replaceFirstChar { it.uppercase() }
            sending.typed()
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
        Entry(name, { name = it; sending.typed() }, { name = it; done(it) }, Modifier.focusName("name", begins = true).padding(vertical = look.space.s4), hint = "Press OK to type", icon = Icon.EDIT, opens = opens)
        if (no.isNotEmpty()) Words(no, Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2, lines = 2)
        if (came.isNotEmpty()) ListRow(ORIGINAL, { onDone("") }, Modifier.focusName("came"), came, icon = Icon.RESTART)
        ListRow("Save", { done(name) }, Modifier.focusName("save"), if (name.isBlank() || name.trim() == before) "" else name.trim(), icon = Icon.CHECK)
        Sent(sending)
        if (ear != null) ListRow("Speak the name", { listens = !listens }, Modifier.focusName("say"), icon = Icon.MICROPHONE)
    }
}

@Composable
internal fun RenameSheet(at: Where, c: ChannelRow) {
    val read = rememberDetail(at, c.key)
    val d = read.value ?: return SideSheet("Rename", c.name) { NotYet(read) }
    val sending = rememberSending(at.tv)
    NameEntry("Rename", c.name, d.was?.name?.takeIf { it != c.name || d.changed.name.isNotEmpty() }.orEmpty(), sending) { name -> Changes(at).rename(c, d.changed, name, sending) { at.tv.sheets.clear() } }
}

/** Digits straight from the remote, or from the pad for one that has none. Whose a number is already is said before it is taken. */
@Composable
internal fun NumberSheet(at: Where, c: ChannelRow) {
    val has = if (c.number > 0) "${c.name} is channel ${c.number}" else "${c.name} has no number"
    val read = rememberDetail(at, c.key)
    val d = read.value ?: return SideSheet("Channel number", has) { NotYet(read) }
    val sending = rememberSending(at.tv)
    var typed by draft("number") { "" }
    val n = typed.toIntOrNull() ?: 0
    val asked = rememberRead(n) {
        if (n <= 0) return@rememberRead null
        delay(150) // more digits may come
        at.room.hub.client.numbers("$n")
    }
    fun rub() {
        sending.typed()
        typed = typed.dropLast(1)
    }
    fun digit(it: Char) {
        sending.typed()
        if (typed.length < 5) typed = (typed + it).trimStart('0')
    }
    // Whoever types with the remote has only OK left to press.
    val memory = LocalFocusMemory.current
    var byKeys by remember { mutableStateOf(false) }
    LaunchedEffect(byKeys) { if (byKeys) memory?.go("digit/>") }
    fun save(number: Int) = Changes(at).number(c, d.changed, number, sending) { at.tv.sheets.clear() }
    fun save() = when {
        n <= 0 -> sending.no = "Type a number first."
        n == c.number -> sending.no = "That is the current number."
        else -> save(n)
    }
    SideSheet("Channel number", has) {
        Column(Modifier.fillMaxWidth().padding(bottom = look.space.s8).onPreviewKeyEvent { e -> // the ring around the last row is not to be cut
            val it = when (val code = e.nativeKeyEvent.keyCode) {
                in 7..16 -> '0' + (code - 7)
                in 144..153 -> '0' + (code - 144)
                android.view.KeyEvent.KEYCODE_DEL -> '<'
                else -> return@onPreviewKeyEvent false
            }
            if (e.type == KeyEventType.KeyDown) if (it == '<') rub() else if (e.nativeKeyEvent.repeatCount == 0) {
                digit(it)
                byKeys = true
            }
            true
        }, Arrangement.spacedBy(look.space.s8), Alignment.CenterHorizontally) {
            Words(typed.ifEmpty { "${c.number}".takeIf { c.number > 0 } ?: "–" }, style = look.type.digits, color = if (typed.isEmpty()) look.tones.ink3 else look.tones.ink1)
            val it = asked.value?.firstOrNull { it.number == n && it.key != c.key }
            Words(
                if (it != null) "${it.title} has this number now. It will get another one." else if (n == 0) "Type it with the remote, or use the pad." else if (n == c.number) "That is the current number." else if (asked.value == null && asked.no == null) "Looking up who has it\u2026" else " ",
                Modifier.padding(horizontal = look.space.s12), look.type.small, if (it != null) look.tones.warn else look.tones.ink2, lines = 2, align = TextAlign.Center,
            )
            asked.no?.let { Unavailable(it.say, begins = false, again = asked.again) }
            for (line in listOf("123", "456", "789", "<0>")) Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8)) {
                for (k in line) Pressable(
                    { when (k) { '<' -> rub(); '>' -> save(); else -> digit(k) } }, Modifier.focusName("digit/$k", begins = k == '1'),
                    says = when (k) { '<' -> "Delete digit"; '>' -> "Save"; else -> "$k" }, align = Alignment.Center,
                ) { focused ->
                    // As on the PIN pad: the light is where OK leads, so the check mark is dark while the ring is on a digit.
                    val ink = if (focused) look.tones.onFocus else if (k == '>' && n == 0) look.tones.ink3 else look.tones.ink1
                    Box(Modifier.size(72.dp, 38.dp).background(if (focused) look.tones.focus else look.tones.glass2, RoundedCornerShape(look.space.control)), Alignment.Center) {
                        when (k) {
                            '<' -> Drawing(Icon.BACK, size = 18.dp, color = ink)
                            '>' -> Drawing(Icon.CHECK, size = 18.dp, color = ink)
                            else -> Words("$k", style = look.type.head, color = ink)
                        }
                    }
                }
            }
        }
        Sent(sending)
        val came = d.was?.number ?: 0
        if (d.changed.number > 0) ListRow(ORIGINAL, { save(0) }, Modifier.focusName("came"), if (came > 0) "$came" else "", icon = Icon.RESTART)
    }
}

/** A wall of what the house has under that name, and under any other that is looked for. The one in focus is named above, so that nobody chooses by a small picture alone. */
@Composable
internal fun LogoSheet(at: Where, c: ChannelRow) {
    val read = rememberDetail(at, c.key)
    val d = read.value ?: return SideSheet("Logo", c.name) { NotYet(read) }
    var words by remember { mutableStateOf(c.name) }
    var text by draft("search") { "" }
    var on by remember { mutableStateOf("") }
    val found = rememberRead(words) { at.room.hub.client.findChannels(words) }
    // The one it has already is not written again: the sheet just closes.
    fun take(logo: String) {
        if (logo == d.changed.logo) at.tv.sheets.close() else at.closing { Changes(at).logo(c, d.changed, logo) }
    }
    SideSheet("Logo", on.ifEmpty { c.name }) {
        Row(Modifier.fillMaxWidth().padding(horizontal = look.space.s12, vertical = look.space.s4), Arrangement.spacedBy(look.space.s12)) {
            Choice("now", ORIGINAL, begins = true, onFocus = { on = ORIGINAL }, onPress = { take("") }) { Plate(d.was?.name ?: c.name, d.was?.logo ?: c.logo, d.was?.plate ?: c.plate, c.hue, LOGO) }
            Choice("none", "No logo", onFocus = { on = "No logo, shows the name" }, onPress = { take("none") }) { Plate(c.name, "", "", c.hue, LOGO) }
        }
        Entry(text, { text = it }, { text = it; words = it.ifBlank { c.name } }, Modifier.focusName("words").padding(vertical = look.space.s8), hint = "Search other channels", icon = Icon.SEARCH)
        // One logo is many channels': a wall of the same picture helps nobody.
        val all = remember(found.value) { found.value?.filter { x -> x.logo.isNotEmpty() && x.key != c.key }?.distinctBy { x -> x.logo } } ?: return@SideSheet NotYet(found)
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
 * what is moved. [schedule]: of the channel that is looked at for that. [many]: they may each be moved by something else than [had], which is that channel's: going back is offered all the same, and what
 * the dial shows is given to all of them, unless it was left at "No change" untouched.
 */
@Composable
internal fun ShiftDial(name: String, looksAt: String, had: Int, schedule: List<Program>?, times: tallylamp.core.words.Say, now: Long, many: Boolean = false, onDone: (Int) -> Unit) {
    var turned by draft<Int?>("shift") { null }
    val to = turned ?: had
    val tv = LocalTv.current
    SideSheet(Menus.SHIFT_TIMES, if (had == 0) name else "$name, now ${Shift.say(had)}") {
        Pressable(
            { if (if (many) turned == null && had == 0 else to == had) tv.sheets.close() else onDone(to) }, Modifier.fillMaxWidth().padding(vertical = look.space.s4).focusName("dial", begins = true).onPreviewKeyEvent { e ->
                val by = when (e.nativeKeyEvent.keyCode) {
                    android.view.KeyEvent.KEYCODE_DPAD_LEFT -> -1
                    android.view.KeyEvent.KEYCODE_DPAD_RIGHT -> 1
                    else -> return@onPreviewKeyEvent false
                }
                if (e.type == KeyEventType.KeyDown) turned = Shift.step(turned ?: had, by)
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
        if (had != 0 || many) ListRow(ORIGINAL, { onDone(0) }, Modifier.focusName("came"), icon = Icon.RESTART)
    }
}

@Composable
internal fun ShiftSheet(at: Where, c: ChannelRow) {
    val read = rememberDetail(at, c.key, A_DAY_BACK)
    val d = read.value ?: return SideSheet(Menus.SHIFT_TIMES, c.name) { NotYet(read) }
    ShiftDial(c.name, c.name, d.changed.shift, d.schedule.map(::programOf), at.room.words, at.room.clock.now()) { to -> at.closing { Changes(at).shift(c, d.changed, to) } }
}

/** Its own lock is not what keeps it closed. */
@Composable
internal fun LockedBySheet(at: Where, c: ChannelRow, by: List<String>) {
    val groups = at.room.scopes.filter { it.name in by }
    QuestionSheet(
        "${c.name} is locked by a group", "${by.joinToString(" and ")} ${if (by.size == 1) "is" else "are"} locked, and so is every channel in ${if (by.size == 1) "it" else "them"}.",
        groups.take(2).map { g -> Answer("Unlock ${g.name} for everyone") { at.closing { Changes(at).lockGroup(g.id, g.name, on = false) } } } + Answer("Cancel") { at.tv.sheets.close("locked-by") },
    )
}
