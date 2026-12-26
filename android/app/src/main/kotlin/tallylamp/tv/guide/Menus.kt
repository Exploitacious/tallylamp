package tallylamp.tv.guide

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.GuideWords
import tallylamp.core.guide.Marks
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.OnGlass
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.guide.Program
import tallylamp.core.guide.RECENT
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Order
import tallylamp.core.wire.ProgramDetail
import tallylamp.core.wire.Scope
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** One line of a menu. */
internal class Doing(val id: String, val label: String, val icon: Icon, val note: String = "", val does: () -> Unit)

@Composable
private fun Entries(all: List<Doing>, first: Boolean = false) = all.forEachIndexed { i, e -> ListRow(e.label, e.does, Modifier.focusName(e.id, begins = first && i == 0), e.note, icon = e.icon) }

/** What the house says about a program: from what is known already, and otherwise asked for while the menu is open. */
@Composable
internal fun detailOf(at: Where, c: ChannelRow, p: Program?): ProgramDetail? =
    produceState(p?.let { at.room.known(c.key, it.start) }, c.key, p?.start, at.room.marks) { if (p != null) value = at.room.detail(c.key, p.start) }.value

/**
 * What can be done with a program, best first. It is there at once from what the box knows; what only the house knows (a program that is still on the reel, a film that is in the library) comes with [d].
 * [asks]: for one that is still to come the reminder is first.
 */
internal fun programEntries(at: Where, c: ChannelRow, p: Program, d: ProgramDetail?, about: Boolean = true): List<Doing> {
    val now = at.room.clock.now()
    val past = p.stop <= now
    val on = p.start <= now && !past
    val said = d?.actions?.associateBy { it.id }.orEmpty()
    val back = said.containsKey("catchup") || said.containsKey("start-over") || c.catchupDays > 0 && p.start > now - c.catchupDays * 86_400L && p.start < now
    val recording = at.room.marks.recording(c.key, p.start, p.stop)
    val told = at.room.marks.reminder(c.key, p.start)
    val here = at.room.glass?.let { it.channel == c.key && it.start == 0L } == true
    return buildList {
        if (on) add(Doing("watch", if (here) "Full screen" else "Watch", Icon.PLAY) { at.closing { if (here) at.tv.open(Page.Watching) else at.deeds.watch(c, at.group.id, full = true, on = p) } })
        if (back && !past) add(Doing("start-over", "Start over", Icon.RESTART) { at.closing { at.deeds.replay(c, p, full = true) } })
        if (back && past) add(Doing("catchup", "Watch from the start", Icon.PLAY) { at.closing { at.deeds.replay(c, p, full = true) } })
        if (!past && !on) {
            if (told == null) add(Doing("remind", "Remind me", Icon.BELL, note = remindNote(at)) { at.closing { at.deeds.remind(c.key, p.start, p.title) } })
            else add(Doing("remind", "Don't remind me", Icon.BELL_ON) { at.closing { at.deeds.forgetReminder(c.key, p.start) } })
        }
        if (!past && at.room.grownUp) {
            if (recording != null) add(Doing("record", if (recording.state == "recording") "Stop recording" else "Don't record", Icon.STOP, recording.clash) { at.closing { at.deeds.unrecord(recording) } })
            else {
                add(Doing("record", "Record", Icon.RECORD, said["record"]?.note.orEmpty()) { at.closing { at.deeds.record(c.key, p.title, p.start, p.stop) } })
                add(Doing("record-series", "Record every episode", Icon.LOOP) { at.closing { at.deeds.record(c.key, p.title, p.start, p.stop, series = true) } })
                add(Doing("record-times", "Record with other times", Icon.CLOCK) { at.sheet("times") { TimesSheet(at, c, p) } })
            }
        }
        d?.title?.let { t ->
            add(Doing("listed", if (t.listed) "Take off my list" else "Add to my list", if (t.listed) Icon.CHECK else Icon.PLUS, if (t.title == p.title) "" else t.title) { at.closing { at.deeds.keepTitle(t, !t.listed) } })
            add(Doing("title", "In the library", if (t.kind == "show") Icon.SHOWS else Icon.MOVIES, listOf(t.title, if (t.year > 0) "${t.year}" else "").filter { it.isNotEmpty() }.joinToString(", ")) { at.closing { at.tv.open(Page.Title(t.key)) } })
        }
        if (about) add(Doing("about", "About this program", Icon.INFO) { at.sheet("about") { AboutSheet(at, c, p) } })
    }
}

private fun remindNote(at: Where) = at.tv.settings.now[All.Recordings.before].let { if (it == 0) "As it begins" else "${GuideWords.span(it * 60L)} before" }

private fun channelEntries(at: Where, c: ChannelRow): List<Doing> = buildList {
    add(Doing("favorite", if (c.favorite) "Not a favorite any more" else "Add to favorites", if (c.favorite) Icon.STAR_ON else Icon.STAR) { at.closing { at.deeds.star(c) } })
    add(Doing("programs", "All its programs", Icon.CALENDAR, if (c.catchupDays > 0) "Also what was on before" else "") { at.closing { at.programs(c) } })
    add(Doing("lists", "Put it in a list", Icon.PLUS) { at.sheet("lists") { ListsSheet(at, c) } })
    add(Doing("versions", "Other versions", Icon.QUALITY) { at.sheet("versions") { VersionsSheet(at, c) } })
    if (at.room.grownUp) add(Doing("listings", "Where its programs come from", Icon.GUIDE) { at.sheet("listings") { ListingsSheet(at, c) } })
    val starts = at.tv.settings.now.let { it[All.ThisTv.opens] == Opens.CHANNEL && it[All.ThisTv.channel] == c.key }
    add(Doing("start", if (starts) "Start with the last channel again" else "Start with this channel", Icon.TV) { at.closing { if (starts) at.deeds.startAsBefore() else at.deeds.startWith(c) } })
    if (at.group.id == "hidden") add(Doing("hide", "Show it again", Icon.CHECK) { at.closing { at.deeds.show(c.key, c.name) } })
    else add(Doing("hide", "Hide this channel", Icon.CLOSE) { at.closing { at.deeds.hide(c) {} } })
}

/** What can be changed about the list somebody is in. [here]: from the column of groups, where it can be moved among the others. */
private fun groupEntries(at: Where, g: Scope, here: Boolean): List<Doing> = buildList {
    val desk = at as? GuideDesk
    if (g.id != "fav" && !g.id.startsWith(OWN_LIST) && g.id != RECENT) {
        val by = at.tv.settings.now[All.Channels.order, g.id]
        add(Doing("sort", "Sort the channels", Icon.SORT, by.label) { at.sheet("sort") { SortSheet(at, g) } })
    }
    val open = desk == null || desk.group.id == g.id
    if (open && (g.id == "fav" || g.id.startsWith(OWN_LIST))) add(Doing("order", "Put them in order", Icon.GRIP) { at.closing { at.inGuide { order(carry = !here) } } })
    if (open && g.id != "fav" && g.id != "hidden") add(Doing("tick", "Choose favorites", Icon.STAR) { at.closing { at.inGuide { tickFavorites() } } })
    if (open && g.id != "fav" && g.id != "hidden" && g.id != RECENT && !g.id.startsWith(OWN_LIST)) add(Doing("shown", "Choose which channels are shown", Icon.CHECK) { at.closing { at.inGuide { tickShown() } } })
    if (open && g.id != "hidden") add(Doing("into", "Put many in a list", Icon.PLUS) { at.sheet("into") { IntoListSheet(at) } })
    if (here && desk != null) add(Doing("move", "Move this group", Icon.GRIP) { at.closing { desk.carry(g.id) } })
    if (g.id.startsWith(OWN_LIST)) {
        add(Doing("rename", "Rename this list", Icon.EDIT) { at.sheet("name") { NameSheet("Rename ${g.name}", g.name) { name -> at.closing { at.deeds.renameList(g.id, name) } } } })
        add(Doing("remove", "Delete this list", Icon.TRASH) { at.closing { at.deeds.removeList(g.id, g.name) } })
    } else if (g.id != "hidden") add(Doing("hide-group", "Hide this group", Icon.CLOSE, if (g.id.startsWith(PROVIDER_GROUP)) "" else "On this TV") { at.closing { at.deeds.hideGroup(g) } })
    if (at.room.grownUp && !here) add(Doing("guides", "Program guides of the house", Icon.GUIDE) { at.sheet("guides") { GuidesSheet(at) } })
    add(Doing("groups", "Choose which groups are shown", Icon.CHANNELS) { at.sheet("groups") { GroupsSheet(at) } })
    add(Doing("new-list", "New list", Icon.PLUS) { at.sheet("name") { NameSheet("Name of the new list", "") { name -> at.closing { at.deeds.newList(name, emptyList()) } } } })
}

/** Held OK on a program: what can be done with it, with its channel, and with the group. */
@Composable
fun GuideMenu(at: Where, c: ChannelRow, p: Program?) {
    val d = detailOf(at, c, p)
    val words = at.room.words
    Panel(p?.title ?: c.name, if (p != null) "${c.name}, ${words.whenOf(p.start, p.stop, at.room.clock.now())}" else "No listings") {
        if (p != null) Entries(programEntries(at, c, p, d), first = true)
        else Entries(listOf(Doing("watch", "Watch", Icon.PLAY) { at.closing { at.deeds.watch(c, at.group.id, full = true) } }), first = true)
        // The first part is what a press is mostly for. The others are further down, and there a frame later.
        var rest by remember { mutableStateOf(false) }
        LaunchedEffect(Unit) {
            withFrameNanos { }
            rest = true
        }
        if (rest) {
            MenuPart(c.name)
            Entries(channelEntries(at, c))
            MenuPart(at.group.name)
            Entries(groupEntries(at, at.group, here = false))
        }
    }
}

/** The same for a channel without a program in mind, as in the list over the picture. */
@Composable
fun GroupMenu(at: Where, g: Scope) = Panel(g.name, if (g.count == 1) "1 channel" else "${g.count} channels") { Entries(groupEntries(at, g, here = true), first = true) }

/** OK on what is still to come: a reminder first, because it costs nothing. */
@Composable
fun ComingSheet(at: Where, c: ChannelRow, p: Program) {
    val d = detailOf(at, c, p)
    Panel(p.title, "${c.name}, ${at.room.words.whenOf(p.start, p.stop, at.room.clock.now())}") { Entries(programEntries(at, c, p, d), first = true) }
}

/** All that is said about a program, what can be done with it, and when it is on again. */
@Composable
fun AboutSheet(at: Where, c: ChannelRow, p: Program) {
    val d = detailOf(at, c, p)
    val words = at.room.words
    val now = at.room.clock.now()
    Panel(p.title, "${c.name}, ${words.whenOf(p.start, p.stop, now)}") {
        val facts = listOf(GuideWords.facts(p), if ((d?.year ?: 0) > 0) "${d?.year}" else "", d?.rating.orEmpty()).filter { it.isNotEmpty() }.joinToString(", ")
        val side = Modifier.padding(horizontal = look.space.s12)
        if (facts.isNotEmpty()) Words(facts, side, look.type.small, look.tones.ink2, lines = 2)
        if (d != null) Words(d.desc.ifEmpty { "Nobody says more about it." }, side.padding(top = look.space.s4, bottom = look.space.s12), color = look.tones.ink1, lines = 14)
        Entries(programEntries(at, c, p, d, about = false), first = true)
        val also = d?.also.orEmpty()
        if (also.isNotEmpty()) {
            MenuPart("On again")
            for (a in also) ListRow(
                a.sub.ifEmpty { a.title }, { at.closing { at.goTo(a.key, a.starts) } }, Modifier.focusName("also/${a.key}/${a.starts}"),
                if (a.starts > 0) words.whenOf(a.starts, maxOf(a.ends, a.starts), now) else "",
            )
        }
    }
}

/** How a group is sorted: this one by itself, or as all the others are. */
@Composable
fun SortSheet(at: Where, g: Scope) {
    val settings by at.tv.settings.state.collectAsState()
    val own = settings.apart(All.Channels.order, g.id)
    val now = settings[All.Channels.order, g.id]
    Panel("Sort the channels", g.name) {
        for (o in Order.entries) ListRow(o.label, { at.tv.settings.choose(All.Channels.order, o, g.id) }, Modifier.focusName("order/${o.id}", begins = o == now), chosen = o == now)
        MenuPart("All groups")
        ListRow(
            "Sort all of them like this", { at.tv.settings.change { s -> s.without(All.Channels.order).with(All.Channels.order, now) } }, Modifier.focusName("order/all"),
            if (own == null) "This one goes with the rest: ${settings[All.Channels.order].label.lowercase()}" else "The rest: ${settings[All.Channels.order].label.lowercase()}", subLines = 2,
        )
    }
}

/** Every group there is, also those that are out of sight, with a switch each. */
@Composable
fun GroupsSheet(at: Where) {
    val settings by at.tv.settings.state.collectAsState()
    val hidden by produceState(emptyList<Pair<String, String>>(), at.room.every) {
        value = at.room.hub.client.hiddenThings().let { it as? tallylamp.core.house.Good }?.value?.groups?.map { it.key to it.name }.orEmpty()
    }
    val off = settings[All.Channels.groupsOff]
    val every = at.room.every
    Panel("Groups that are shown") {
        ListRow("Show all", { at.tv.settings.choose(All.Channels.groupsOff, emptyList()); hidden.forEach { (id, name) -> at.deeds.showGroup(id, name) } }, Modifier.focusName("all", begins = true), icon = Icon.CHECK)
        ListRow("Hide all but favorites", { at.tv.settings.choose(All.Channels.groupsOff, every.map { it.id } - "fav") }, Modifier.focusName("none"), icon = Icon.CLOSE)
        for (g in every) {
            val on = g.id !in off
            SwitchRow(g.name, on, { if (it) at.deeds.showGroup(g.id, g.name) else at.tv.settings.choose(All.Channels.groupsOff, off + g.id) }, Modifier.focusName("group/${g.id}"))
        }
        if (hidden.isNotEmpty()) MenuPart("Hidden groups of the provider")
        for ((id, name) in hidden) SwitchRow(name, false, { at.deeds.showGroup(id, name) }, Modifier.focusName("group/$id"))
    }
}

internal fun marksSaid(marks: Int): String = listOf(if (marks and Marks.RUNNING != 0) "Recording" else if (marks and Marks.RECORD != 0) "Will be recorded" else "", if (marks and Marks.REMIND != 0) "Reminder set" else "").filter { it.isNotEmpty() }.joinToString(", ")
internal fun isOn(glass: OnGlass?, c: ChannelRow) = glass?.channel == c.key
