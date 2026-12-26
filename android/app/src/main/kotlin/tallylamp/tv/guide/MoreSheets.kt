package tallylamp.tv.guide

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Program
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.All
import tallylamp.core.settings.Kind
import tallylamp.core.wire.ChannelDetail
import tallylamp.core.wire.GuideChoice
import tallylamp.core.wire.GuideOption
import tallylamp.core.wire.Quality
import tallylamp.core.wire.Scope
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.NumberRow
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** The record key on a program: what of it. */
@Composable
fun RecordSheet(at: Where, c: ChannelRow, p: Program) {
    val now = at.room.clock.now()
    SideSheet("Record", "${p.title}, ${at.room.words.whenOf(p.start, p.stop, now)}") {
        ListRow("This program", { at.closing { at.deeds.record(c.key, p.title, p.start, p.stop) } }, Modifier.focusName("one", begins = true), if (p.start < now) "With what the house still has of its beginning" else "", icon = Icon.RECORD)
        ListRow("Every new episode", { at.closing { at.deeds.record(c.key, p.title, p.start, p.stop, series = true) } }, Modifier.focusName("series"), "On this channel, about this hour", icon = Icon.LOOP)
        if (p.start <= now) ListRow("Two hours from now", { at.closing { at.deeds.record(c.key, c.name, now, now + TWO_HOURS) } }, Modifier.focusName("hours"), "Whatever is on", icon = Icon.CLOCK)
        ListRow("Other times", { at.sheet("times") { TimesSheet(at, c, p) } }, Modifier.focusName("times"), icon = Icon.EDIT)
    }
}

private const val TWO_HOURS = 7_200L

/** Begin and end by the clock. Left and Right move them by five minutes, and what that comes to stands beside it. */
@Composable
fun TimesSheet(at: Where, c: ChannelRow, p: Program) {
    val words = at.room.words
    val length = ((p.stop - p.start) / 60).toInt()
    var from by remember { mutableIntStateOf(0) }
    var to by remember { mutableIntStateOf(0) }
    var must by remember { mutableStateOf(false) }
    val begins = remember { Kind.Number((-120..maxOf(0, length - 5) step 5).toList()) { words.time(p.start + it * 60) } }
    val ends = remember { Kind.Number((-(length - 5).coerceAtLeast(0)..240).filter { it % 5 == 0 }.ifEmpty { listOf(0) }) { words.time(p.stop + it * 60) } }
    SideSheet("Record with other times", "${p.title} on ${c.name}") {
        NumberRow("Begins", from, begins, { from = it }, Modifier.focusName("from", begins = true), if (from < 0) "${-from} min early" else if (from > 0) "$from min late" else "As the guide has it")
        NumberRow("Ends", to, ends, { to = it }, Modifier.focusName("to"), if (to > 0) "$to min after the end" else if (to < 0) "${-to} min before the end" else "As the guide has it")
        SwitchRow("It must not be missed", must, { must = it }, Modifier.focusName("must"), "It takes the line from whoever watches here then.")
        ListRow("Record", { at.closing { at.deeds.record(c.key, p.title, p.start + from * 60, p.stop + to * 60, must = must) } }, Modifier.focusName("record"), icon = Icon.RECORD)
    }
}

private fun sizeOf(q: Quality): String = if (q.height > 0) "${q.height}p" else ""

/** The versions a channel comes in. OK plays one; held, a grown-up says that it is to be tried first. */
@Composable
fun VersionsSheet(at: Where, c: ChannelRow) {
    var said by remember { mutableStateOf<ChannelDetail?>(null) }
    var why by remember { mutableStateOf("") }
    LaunchedEffect(c.key, at.room.marks) {
        when (val it = at.room.hub.client.channel(c.key)) {
            is Good -> said = it.value
            is Failed -> why = it.say
        }
    }
    val d = said
    val all = d?.channel?.variants?.sortedBy { it.rank }.orEmpty()
    SideSheet("Other versions", if (at.room.grownUp && all.size > 1) "${c.name}. Hold OK on one to have it tried first." else c.name) {
        if (why.isNotEmpty()) Words(why, Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 3)
        all.forEachIndexed { i, v ->
            val measured = d?.measured?.get(v.source).orEmpty()
            ListRow(
                v.label.ifEmpty { "Version ${i + 1}" }, { at.closing { at.deeds.useVersion(c, v.source) } }, Modifier.focusName("v/${v.source}", begins = i == 0),
                listOf(measured.ifEmpty { sizeOf(v.claimed).let { if (it.isEmpty()) "" else "$it by its label" } }, v.rawName).filter { it.isNotEmpty() }.joinToString(", "),
                onHold = { if (at.room.grownUp) at.closing { at.deeds.tryFirst(c, v.source) } }, chosen = v.source == d?.first,
            )
        }
        if (at.room.grownUp && !d?.first.isNullOrEmpty()) ListRow("Let the house choose again", { at.closing { at.deeds.tryFirst(c, null) } }, Modifier.focusName("v/auto"), icon = Icon.REFRESH)
    }
}

/** Whose program guide a channel follows, for grown-ups: what fits is at the top, everything else is found by its name. */
@Composable
fun ListingsSheet(at: Where, c: ChannelRow) {
    var text by remember { mutableStateOf("") }
    var words by remember { mutableStateOf("") }
    var why by remember { mutableStateOf("") }
    val options by produceState<List<GuideOption>?>(null, words) {
        when (val it = at.room.hub.client.listingsFor(c.key, words)) {
            is Good -> value = it.value
            is Failed -> why = it.say
        }
    }
    val now by produceState<ChannelDetail?>(null) { value = (at.room.hub.client.channel(c.key) as? Good)?.value }
    fun follow(choice: GuideChoice?, say: String) = at.closing {
        at.room.scope.launch {
            when (val it = at.room.hub.client.follow(c.key, choice)) {
                is Good -> {
                    at.tv.notices.say(say, Notices.Kind.GOOD)
                    delay(800) // the house reads the listings anew
                    at.room.expire()
                }
                is Failed -> at.tv.notices.say(it.say, Notices.Kind.WARN)
            }
        }
    }
    val g = now?.guide
    SideSheet("Where its programs come from", if (g == null) "${c.name} follows the provider's own guide" else "${c.name} follows ${g.channel}" + if (g.why == "chosen") ", as somebody chose" else ", found by itself") {
        ListRow("Find one by itself", { follow(null, "The house looks for the guide of ${c.name} by itself") }, Modifier.focusName("auto", begins = true), icon = Icon.REFRESH, chosen = g != null && g.why != "chosen")
        ListRow("Only the provider's own", { follow(GuideChoice("", ""), "${c.name} follows the provider's guide now") }, Modifier.focusName("own"), icon = Icon.CLOSE)
        Entry(text, { text = it }, { text = it; words = it }, Modifier.focusName("words").padding(vertical = look.space.s8), hint = "Look for a channel", icon = Icon.SEARCH)
        if (why.isNotEmpty()) Words(why, Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 3)
        val all = options
        if (all != null && all.isEmpty()) Words(if (words.isEmpty()) "No other guide has a channel like this one." else "Nothing found for $words.", Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 3)
        all?.take(MOST)?.forEach { o ->
            ListRow(
                o.channel, { follow(GuideChoice(o.guide, o.id), "${c.name} follows ${o.channel} now") }, Modifier.focusName("o/${o.guide}/${o.id}"),
                if (o.likely) "${o.from}, fits by its name" else o.from, chosen = g?.guide == o.guide && g.id == o.id,
            )
        }
    }
}

private const val MOST = 60

@Composable
private fun ownLists(at: Where): List<Scope>? {
    val groups = at.room.every
    return produceState<List<Scope>?>(null, groups) { value = at.room.lists() }.value
}

/** Somebody's own lists, with a tick where this channel is in. */
@Composable
fun ListsSheet(at: Where, c: ChannelRow) {
    val lists = ownLists(at)
    SideSheet("Put it in a list", c.name) {
        ListRow("New list", { at.sheet("name") { NameSheet("Name of the new list", "") { name -> at.closing { at.deeds.newList(name, listOf(c.key)) } } } }, Modifier.focusName("new", begins = true), icon = Icon.PLUS)
        lists?.forEach { l ->
            val on = c.key in l.keys
            ListRow(l.name, { at.deeds.inList(l, c, !on) {} }, Modifier.focusName(l.id), if (l.keys.size == 1) "1 channel" else "${l.keys.size} channels", chosen = on)
        }
    }
}

/** Which list many channels of a group are to go into: then they are ticked in the guide. */
@Composable
fun IntoListSheet(at: Where) {
    val lists = ownLists(at)
    SideSheet("Put many in a list", at.group.name) {
        ListRow(
            "New list", { at.sheet("name") { NameSheet("Name of the new list", "") { name -> at.closing { at.deeds.newList(name, emptyList()) { l -> at.inGuide { tickList(l) } } } } } },
            Modifier.focusName("new", begins = true), icon = Icon.PLUS,
        )
        lists?.forEach { l -> ListRow(l.name, { at.closing { at.inGuide { tickList(l) } } }, Modifier.focusName(l.id), if (l.keys.size == 1) "1 channel" else "${l.keys.size} channels") }
    }
}

/** One line to type a name into, with the box's keyboard or by voice. */
@Composable
fun NameSheet(title: String, before: String, onDone: (String) -> Unit) {
    var name by remember { mutableStateOf(before) }
    SideSheet(title) {
        Entry(name, { name = it }, { name = it; if (it.isNotBlank()) onDone(it.trim()) }, Modifier.focusName("name", begins = true), hint = "OK opens the keyboard", icon = Icon.EDIT)
        Button("Done", { if (name.isNotBlank()) onDone(name.trim()) }, Modifier.focusName("done").padding(top = look.space.s12), Weight.PRIMARY)
    }
}
