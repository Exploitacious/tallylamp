package tallylamp.tv.guide

import tallylamp.core.guide.OWN_LIST
import tallylamp.core.house.map
import tallylamp.tv.settings.Unavailable
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.kit.rememberSending
import tallylamp.tv.kit.Sent
import tallylamp.tv.kit.Sending
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.guide.ChannelRow
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.Kind
import tallylamp.core.wire.GuideChoice
import tallylamp.core.wire.GuideOption
import tallylamp.core.wire.Quality
import tallylamp.core.wire.Scope
import tallylamp.tv.change.Changes
import tallylamp.tv.change.NewGroupSheet
import tallylamp.tv.change.ofWhom
import tallylamp.tv.change.takesChannels
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.Reply
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.draft
import tallylamp.tv.kit.NotYet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.change.rememberDetail
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.Pending
import tallylamp.tv.settings.Unavailable

private fun sizeOf(q: Quality): String = if (q.height > 0) "${q.height}p" else ""

/** The versions a channel comes in. OK plays one; held, a grown-up says that it is to be tried first. */
@Composable
fun VersionsSheet(at: Where, c: ChannelRow) {
    val said = asksFor(c.key, at.room.marks) { at.room.hub.client.channel(c.key) }
    val d = (said.answer as? Good)?.value
    val all = d?.channel?.variants?.sortedBy { it.rank }.orEmpty()
    SideSheet("Channel feeds", if (at.room.grownUp && all.size > 1) "${c.name}. Long press OK on a feed to try it first." else c.name) {
        if (d == null) return@SideSheet Pending(said)
        if (all.isEmpty()) NothingHere("No feeds to choose for this channel.") { at.tv.sheets.close() }
        all.forEachIndexed { i, v ->
            val measured = d?.measured?.get(v.source).orEmpty()
            ListRow(
                v.label.ifEmpty { "Feed ${i + 1}" }, { at.closing { at.deeds.useVersion(c, v.source) } }, Modifier.focusName("v/${v.source}", begins = i == 0),
                listOf(measured.ifEmpty { sizeOf(v.claimed).let { if (it.isEmpty()) "" else "$it according to the provider" } }, v.rawName).filter { it.isNotEmpty() }.joinToString(", "),
                onHold = { if (at.room.grownUp) at.closing { if (v.source != d.first) at.deeds.tryFirst(c, v.source) } }, chosen = v.source == d.first,
            )
        }
        if (at.room.grownUp && !d?.first.isNullOrEmpty()) ListRow("Choose automatically", { at.closing { at.deeds.tryFirst(c, null) } }, Modifier.focusName("v/auto"), icon = Icon.REFRESH)
    }
}

/** Whose program guide a channel follows, for grown-ups: what fits is at the top, everything else is found by its name. */
@Composable
fun ListingsSheet(at: Where, c: ChannelRow) {
    var text by draft("search") { "" }
    var words by remember { mutableStateOf(text) }
    val found = rememberRead(words) { at.room.hub.client.past { at.room.hub.client.listingsFor(c.key, words) } }
    val options = found.value
    val now = rememberDetail(at, c.key)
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
    // Nothing is claimed of what has not been read, and nothing chosen against it.
    val d = now.value ?: return SideSheet("Program guide source", c.name) { NotYet(now) }
    val g = d.guide
    SideSheet("Program guide source", if (g == null) "${c.name} uses the provider's guide" else "${c.name} uses ${g.channel}" + if (g.why == "chosen") ", chosen by hand" else ", matched automatically") {
        val auto = g != null && g.why != "chosen"
        ListRow("Match automatically", { if (auto) at.tv.sheets.close() else follow(null, "Matching a program guide for ${c.name}") }, Modifier.focusName("auto", begins = true), icon = Icon.REFRESH, chosen = auto)
        ListRow("Provider's guide only", { follow(GuideChoice("", ""), "${c.name} now uses the provider's guide") }, Modifier.focusName("own"), icon = Icon.CLOSE)
        Entry(text, { text = it }, { text = it; words = it }, Modifier.focusName("words").padding(vertical = look.space.s8), hint = "Search for a channel", icon = Icon.SEARCH)
        found.no?.let { Unavailable(it.say, { at.tv.sheets.close() }, begins = false, again = found.again) }
        val all = options
        if (all == null && found.no == null) Waiting("Searching")
        if (all != null && all.isEmpty()) Words(if (words.isEmpty()) "No other guide has a matching channel." else "Nothing found for $words.", Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 3)
        all?.take(MOST)?.forEach { o ->
            ListRow(
                // The one it has by hand already is not written again; the one that was matched by itself is, which holds it there.
                o.channel, { if (g?.why == "chosen" && g.guide == o.guide && g.id == o.id) at.tv.sheets.close() else follow(GuideChoice(o.guide, o.id), "${c.name} now uses ${o.channel}") }, Modifier.focusName("o/${o.guide}/${o.id}"),
                if (o.likely) "${o.from}, name matches" else o.from, chosen = g?.guide == o.guide && g.id == o.id,
            )
        }
    }
}

private const val MOST = 60

/** Somebody's own lists, or why they are not here. */
@Composable
private fun ownLists(at: Where): Reply<List<Scope>> = asksFor(at.room.every) { at.room.askLists() }

/** Somebody's own lists and the groups of the house, with a tick where this channel is in. From one of them it can move to another in one step. */
@Composable
fun ListsSheet(at: Where, c: ChannelRow) {
    val own = ownLists(at)
    val lists = (own.answer as? Good)?.value
    val anew = at.room.every
    // Which channels are in a group of the house is for grown-ups, and may want a PIN. It is asked only where there is such a group. Whoever leaves that pad has only their own lists.
    val house = asksFor(anew) {
        if (!at.room.grownUp || anew.none { it.kind == "house" }) Good(emptyList())
        else when (val a = at.room.hub.client.past { at.room.hub.client.groups() }) {
            is Good -> Good(a.value.groups.filter { g -> g.kind == "house" }.map { g -> Scope(g.id, g.name, g.kind, g.count, keys = g.keys) })
            is Failed -> if (a.code == Failed.LEFT) Good(emptyList()) else a
        }
    }
    val shared = (house.answer as? Good)?.value.orEmpty()
    val from = at.group?.takeIf { it.takesChannels }
    SideSheet("Add to list", c.name) {
        ListRow("New list", { at.sheet("new-group") { NewGroupSheet(at, listOf(c.key)) } }, Modifier.focusName("new", begins = true), icon = Icon.PLUS)
        (own.answer as? Failed)?.let { Unavailable(it.say, begins = false, again = own.again) }
        lists?.forEach { l ->
            val on = c.key in l.keys
            ListRow(l.name, { at.deeds.inList(l, c, !on) {} }, Modifier.focusName(l.id), if (l.keys.size == 1) "1 channel" else "${l.keys.size} channels", chosen = on)
        }
        if (own.answer == null) Waiting("Loading lists")
        for (g in shared) ListRow(g.name, { Changes(at).inGroup(g, listOf(c.key), c.key !in g.keys, c.name) }, Modifier.focusName(g.id), ofWhom(g), chosen = c.key in g.keys)
        (house.answer as? Failed)?.let {
            Words(it.say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
            ListRow("Try again", house.again, Modifier.focusName("house/again"), icon = Icon.REFRESH)
        }
        if (house.answer == null) Waiting("Loading groups")
        val others = (lists.orEmpty() + shared).filter { it.id != from?.id && c.key !in it.keys }
        if (from != null && others.isNotEmpty()) {
            MenuPart("Move from ${from.name}")
            for (g in others) ListRow("To ${g.name}", { at.closing { Changes(at).moves(from, g, listOf(c.key), c.name) } }, Modifier.focusName("move/${g.id}"), icon = Icon.RIGHT)
        }
    }
}

/** While ticks are set, hold OK has what a remote has no key of its own for. */
@Composable
internal fun TicksSheet(desk: GuideDesk, mode: Ticking) = SideSheet(mode.title, "${mode.count} of ${mode.list.total}") {
    ListRow("Select all", { desk.closing { desk.ticksMany(mode) { all(true) } } }, Modifier.focusName("all", begins = true), icon = Icon.CHECK)
    ListRow("Clear selection", { desk.closing { desk.ticksMany(mode) { all(false) } } }, Modifier.focusName("none"), icon = Icon.CLOSE)
    ListRow("Invert selection", { desk.closing { desk.ticksMany(mode) { invert() } } }, Modifier.focusName("invert"), icon = Icon.REFRESH)
}

/** Which list many channels of a group are to go into: then they are ticked in the guide. */
@Composable
fun IntoListSheet(at: Where) {
    val own = ownLists(at)
    val lists = (own.answer as? Good)?.value
    SideSheet("Add channels to a list", at.group?.name.orEmpty()) {
        ListRow(
            "New list", {
                at.sheet("name") {
                    val sending = rememberSending(at.tv)
                    NameSheet("List name", "", sending) { name -> at.deeds.newList(name, emptyList(), sending) { l -> at.closing { at.inGuide { tickList(l) } } } }
                }
            },
            Modifier.focusName("new", begins = true), icon = Icon.PLUS,
        )
        (own.answer as? Failed)?.let { Unavailable(it.say, begins = false, again = own.again) }
        if (own.answer == null) Waiting("Loading lists")
        lists?.forEach { l -> ListRow(l.name, { at.closing { at.inGuide { tickList(l) } } }, Modifier.focusName(l.id), if (l.keys.size == 1) "1 channel" else "${l.keys.size} channels") }
    }
}

/** One line to type a name into, with the box's keyboard or by voice. It stays until the server has it ([Sending]). */
@Composable
fun NameSheet(title: String, before: String, sending: Sending, onDone: (String) -> Unit) {
    var name by draft("name") { before }
    fun done(it: String) = if (it.isBlank()) sending.no = "Type a name first." else onDone(it.trim())
    SideSheet(title) {
        Entry(name, { name = it; sending.typed() }, { name = it; done(it) }, Modifier.focusName("name", begins = true), hint = "Press OK to type", icon = Icon.EDIT)
        Sent(sending)
        Button("Done", { done(name) }, Modifier.focusName("done").padding(top = look.space.s12), Weight.PRIMARY)
    }
}
