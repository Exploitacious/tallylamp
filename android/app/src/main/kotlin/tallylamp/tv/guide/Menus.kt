package tallylamp.tv.guide

import tallylamp.tv.frame.LocalNow
import tallylamp.tv.kit.Notices
import tallylamp.tv.recordings.RecordMark
import tallylamp.tv.settings.Unavailable
import tallylamp.tv.kit.rememberRead
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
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
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import tallylamp.core.browse.ChannelNow
import tallylamp.core.browse.Do
import tallylamp.core.browse.Entry
import tallylamp.core.browse.Marked
import tallylamp.core.browse.May
import tallylamp.core.browse.Menus
import tallylamp.core.browse.Of
import tallylamp.core.browse.ProgramNow
import tallylamp.core.browse.titleKey
import tallylamp.core.browse.Saved
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.DAY
import tallylamp.core.guide.Marks
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.PROVIDER_GROUP
import tallylamp.core.guide.Program
import tallylamp.core.guide.RECENT
import tallylamp.core.guide.facts
import tallylamp.core.guide.ownOrder
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.orNull
import tallylamp.core.house.programOf
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.Span
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Order
import tallylamp.core.wire.Card
import tallylamp.core.wire.ProgramDetail
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Scope
import tallylamp.core.wire.ScopeChoice
import tallylamp.core.wire.Target
import tallylamp.core.words.Say
import tallylamp.tv.cards.Acts
import tallylamp.tv.cards.iconOf
import tallylamp.tv.cards.nameOf
import tallylamp.tv.change.Changes
import tallylamp.tv.change.GroupsBySheet
import tallylamp.tv.change.LogoSheet
import tallylamp.tv.change.NewGroupSheet
import tallylamp.tv.change.NumberSheet
import tallylamp.tv.change.RenameGroupSheet
import tallylamp.tv.change.RenameSheet
import tallylamp.tv.change.ShiftGroupSheet
import tallylamp.tv.change.ShiftSheet
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.each
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.Pending
import tallylamp.tv.settings.Unavailable

/** The lines of a menu, as core has them (Menus): the same words and the same signs wherever the thing is met. */
@Composable
internal fun Entries(all: List<Entry>, begins: Boolean = false, onPress: (Entry) -> Unit) = all.forEachIndexed { i, e ->
    ListRow(e.label, { onPress(e) }, Modifier.focusName("entry/${e.does}${e.arg}", begins = begins && i == 0), e.note, icon = iconOf(e))
}

@Composable
internal fun Where.marked(): Marked = room.hub.catalogue.marks.all.collectAsState().value

private val Where.may get() = May(record = room.grownUp && room.hub.boot.value?.features?.recording != false, grown = room.grownUp)

/** What the house says about a program: from what is known already, and otherwise asked for while the menu is open. */
@Composable
internal fun detailOf(at: Where, c: ChannelRow, p: Program?): ProgramDetail? =
    produceState(p?.let { at.room.known(c.key, it.start) }, c.key, p?.start, at.room.marks) { if (p != null) value = at.room.detail(c.key, p.start) }.value

/** Its channel can still play it from its start: by the days it keeps, or because the house says so, which has some of it on the reel. */
internal fun Where.keeps(c: ChannelRow, p: Program, d: ProgramDetail?): Boolean {
    val now = room.clock.now()
    return p.start < now && (d?.actions?.any { it.id == "catchup" || it.id == "start-over" } == true || c.catchupDays > 0 && p.start > now - c.catchupDays * DAY)
}

private fun Where.isOn(c: ChannelRow) = room.glass?.let { it.channel == c.key && it.start == 0L } == true

/** What other devices change about a program: what is booked of it, and whether somebody here is reminded. */
internal class Booked(val whole: Recording?, val parts: List<Recording>, val told: Boolean)

private fun Where.bookedNow(c: ChannelRow, p: Program) =
    Booked(room.marks.recording(c.key, p.start, p.stop, p.title), room.marks.parts(c.key, p.start, p.stop, p.title), tv.keeping.isTold(Marks.key(c.key, p.start)))

/**
 * The same as it was when a menu or a sheet was opened, which is what its lines go by for as long as it is open: a line that changes its words under a thumb is pressed for the wrong thing, and here
 * "Record" would turn into the cancel of what somebody else has booked a moment ago.
 */
@Composable
internal fun Where.asOpened(c: ChannelRow, p: Program?): Booked? {
    val read = tv.keeping.all != null // opened before the list has come, it is taken once that is here
    return remember(c.key, p?.start, read) { p?.let { bookedNow(c, it) } }
}

/**
 * What can be done with a program. It is there at once from what the box knows; what only the house knows (a program that is still on the reel, a film that is in the library) comes with [d].
 */
internal fun Where.entriesOf(c: ChannelRow, p: Program, d: ProgramDetail?, m: Marked, booked: Booked, about: Boolean = true): List<Entry> = Menus.program(
    ProgramNow(
        p.title, p.start, p.stop, keeps(c, p, d), isOn(c), booked.told, booked.whole, d?.title, tv.settings.now[All.Recordings.before],
        saved = Saved.key(c.key, p.start).let { key -> m.has(Of.LISTED, key, d?.saved == true || Saved.has(room.hub.catalogue.library.value.value, key)) }, savable = d?.savable == true || d?.saved == true,
        parts = booked.parts, says = tv.keeping.says,
    ),
    m, room.clock.now(), may.with(this, playOf(c, p)), inGuide, about,
)

/** How a program is played: the channel while it is on, and otherwise from its start. */
private fun Where.playOf(c: ChannelRow, p: Program?): Card = room.clock.now().let { now ->
    if (p == null || p.stop > now) c.card(p) else c.card(p).copy(kind = "program", play = Target(c.key, start = p.start, stop = p.stop))
}

/** In another app of the box: what [playOf] says. */
internal fun Where.outside(c: ChannelRow, p: Program?) = playOf(c, p).let { tv.outside.asks(it.play ?: Target(c.key), it) }

private fun May.with(at: Where, c: Card) = copy(beside = at.tv.pictures.can(c) != null, elsewhere = at.tv.outside.any)

private fun Where.entriesOf(c: ChannelRow, m: Marked): List<Entry> = Menus.channel(nowOf(c, m), may)

private fun Where.nowOf(c: ChannelRow, m: Marked): ChannelNow {
    val s = tv.settings.now
    return ChannelNow(m.star(c.card().copy(fav = c.favorite)), c.catchupDays > 0, s[All.ThisTv.opens] == Opens.CHANNEL && s[All.ThisTv.channel] == c.key, group?.id == "hidden",
        locked = c.lock.isNotEmpty(), moves = group?.let { ownOrder(it.id) && it.id != RECENT || s[All.Channels.order, it.id] == Order.HAND } == true, number = c.number)
}

/** Does it. What asks for more lies over the menu, and everything else closes it first. */
internal fun Where.does(e: Entry, c: ChannelRow, p: Program?, d: ProgramDetail? = null) {
    when (e.does) {
        Do.PLAY -> closing { if (isOn(c)) tv.open(Page.Watching) else deeds.watch(c, group?.id, full = true, on = p) }
        Do.RESTART -> closing { deeds.replay(c, p!!, full = true) }
        Do.REMIND -> closing { Acts(tv, room.hub).remind(Marks.key(c.key, p!!.start), c.key, p.title, p.start, !e.on) }
        Do.RECORD -> closing { if (p == null) tv.keeping.asksWhat(c.card(), null) else tv.keeping.record(c.key, p.start, p.stop, p.title) }
        Do.UNRECORD -> closing { tv.keeping.takes(e.of!!, Span(p!!.start, p.stop, p.title)) }
        Do.RECORD_ALL -> closing { tv.keeping.record(c.key, p!!.start, p.stop, p.title, everyEpisode = true) }
        Do.TIMES -> closing { tv.keeping.ownTime(OwnTime.of(c.card(), p!!.wire(), tv.keeping.says)) }
        Do.SAVE -> closing { Acts(tv, room.hub).save(Saved.key(c.key, p!!.start), p.title, !e.on) }
        Do.LIST -> d?.title?.let { t -> closing { Acts(tv, room.hub).save(t.titleKey, nameOf(t, tv.keeping.says), !e.on) } }
        Do.OPEN -> d?.title?.let { t -> closing { tv.open(Page.Title(t.key)) } }
        Do.IN_GUIDE -> closing { goTo(c.key, p!!.start) }
        Do.ABOUT -> sheet("about") { ProgramSheet(this, c, p) }
        Do.STAR -> closing { tv.hub.value?.star(c.card(), !e.on) }
        Do.CHANGE -> sheet("change") { ChangeSheet(this, c) }
        Do.NAME -> sheet("name") { RenameSheet(this, c) }
        Do.NUMBER -> sheet("number") { NumberSheet(this, c) }
        Do.LOGO -> sheet("logo") { LogoSheet(this, c) }
        Do.SHIFT -> sheet("shift") { ShiftSheet(this, c) }
        Do.LOCK -> closing { Changes(this).lock(c, !e.on) }
        Do.MOVE -> closing { inGuide { order(carry = true) } }
        Do.PROGRAMS -> closing { programs(c) }
        Do.LISTS -> sheet("lists") { ListsSheet(this, c) }
        Do.VERSIONS -> sheet("versions") { VersionsSheet(this, c) }
        Do.LISTINGS -> sheet("listings") { ListingsSheet(this, c) }
        Do.REMIND_AT -> closing { tv.keeping.remindAt(c.card()) }
        Do.RECORD_AT -> closing { tv.keeping.ownTime(OwnTime.empty(room.clock.now(), tv.keeping.says, c.card())) }
        Do.START -> closing { if (e.on) deeds.startAsBefore() else deeds.startWith(c) }
        Do.BESIDE -> closing { tv.pictures.add(playOf(c, p)) }
        Do.ELSEWHERE -> closing { outside(c, p) }
        Do.HIDE -> closing { if (e.on) deeds.show(c.key, c.name) else deeds.hide(c) }
        else -> Unit // of films and games: those have their own menu (Acts)
    }
}

/** OK on a program of a channel, wherever its programs are listed: what is on is watched, what is over is played from its start, and what is to come is asked about. */
internal fun Where.press(c: ChannelRow, p: Program, d: ProgramDetail? = null) {
    val now = room.clock.now()
    when {
        p.start > now -> sheet("coming") { ComingSheet(this, c, p) }
        p.stop > now -> closing { if (isOn(c)) tv.open(Page.Watching) else deeds.watch(c, group?.id, full = true, on = p) }
        keeps(c, p, d) -> closing { deeds.replay(c, p, full = true) }
        else -> sheet("about") { ProgramSheet(this, c, p) }
    }
}

/** One line about a group, which only the guide and the lists over the picture have. */
private const val SORT_CHANNELS = "Sort channels"
internal const val SHOW_GROUPS = "Show or hide groups"

private class Doing(val id: String, val label: String, val icon: Icon, val note: String = "", val does: () -> Unit)

@Composable
private fun Doings(all: List<Doing>, first: Boolean = false) = all.forEachIndexed { i, e -> ListRow(e.label, e.does, Modifier.focusName(e.id, begins = first && i == 0), e.note, icon = e.icon) }

/**
 * What can be changed about the list somebody is in. [here]: from the column of groups. First what it is called and how it is sorted, then what is locked and hidden, then the groups themselves, and last what goes
 * through many of its channels.
 */
private fun groupEntries(at: Where, g: Scope, here: Boolean, opened: Deferred<String?>): List<Doing> = buildList {
    val desk = at as? GuideDesk
    val grown = at.room.grownUp
    val own = g.id.startsWith(OWN_LIST)
    val personal = g.id in setOf("fav", RECENT, "hidden", "other-languages")
    val open = desk == null || desk.group.id == g.id
    if (own || grown && !personal) add(Doing("rename", if (own) "Rename this list" else "Rename this group", Icon.EDIT, if (g.was.isNotEmpty()) "Originally ${g.was}" else "") { at.sheet("name") { RenameGroupSheet(at, g) } })
    if (!ownOrder(g.id) && g.id != "hidden") {
        val by = at.tv.settings.now[All.Channels.order, g.id]
        add(Doing("sort", SORT_CHANNELS, Icon.SORT, by.label) { at.sheet("sort") { SortSheet(at, g) } })
    }
    // Nothing to put in order with fewer than two, and in an empty list the mode has no row for the ring.
    if (open && (g.id == "fav" || own) && g.count > 1) add(Doing("order", "Reorder channels", Icon.GRIP) { at.closing { at.inGuide { order(carry = !here) } } })
    if (grown && !personal) {
        add(Doing("shift", Menus.SHIFT_TIMES, Icon.CLOCK, Menus.SHIFT_WHY) { at.sheet("shift") { ShiftGroupSheet(at, g) } })
        val locked = g.lock.isNotEmpty()
        if (!own) add(Doing("lock", if (locked) "Remove group lock for everyone" else "Lock this group", if (locked) Icon.UNLOCK else Icon.LOCK, if (locked) "" else Menus.LOCK_HOLDS) { at.closing { Changes(at).lockGroup(g.id, g.name, !locked) } })
    }
    if (own) add(Doing("remove", "Delete this list", Icon.TRASH) { at.closing { at.deeds.removeList(g.id, g.name, g.stamp) } })
    else if (g.kind == "house" && grown) add(Doing("remove", "Delete this group", Icon.TRASH, "For the whole household") { at.closing { Changes(at).removeGroup(g, opened) } })
    if (!own && g.id != "hidden") add(Doing("hide-group", "Hide this group", Icon.CLOSE, if (g.id.startsWith(PROVIDER_GROUP)) "For your profile on all devices" else "On this TV") { at.closing { at.deeds.hideGroup(g) } })
    if (here && desk != null) add(Doing("move", "Move this group", Icon.GRIP) { at.closing { desk.carry(g.id) } })
    add(Doing("by", "Group order", Icon.CHANNELS) { at.sheet("by") { GroupsBySheet(at, g.takeIf { here }) } })
    add(Doing("new-list", "New group", Icon.PLUS) { at.sheet("new-group") { NewGroupSheet(at, emptyList()) } })
    add(Doing("groups", SHOW_GROUPS, Icon.CHECK) { at.sheet("groups") { GroupsSheet(at) } })
    if (open && g.id != "fav" && g.id != "hidden") add(Doing("tick", "Edit favorites", Icon.STAR) { at.closing { at.inGuide { tickFavorites() } } })
    if (open && g.id != "fav" && g.id != "hidden" && g.id != RECENT && !own) add(Doing("shown", "Show or hide channels", Icon.CHECK) { at.closing { at.inGuide { tickShown() } } })
    if (open && g.id != "hidden") add(Doing("into", "Add channels to a list", Icon.PLUS) { at.sheet("into") { IntoListSheet(at) } })
    if (open && grown && g.id != RECENT) add(Doing("many", "Edit multiple channels", Icon.EDIT, "Lock, hide, group, or adjust their listing times") { at.closing { at.inGuide { mark() } } })
    if (grown && !here) add(Doing("guides", "Program guides", Icon.GUIDE) { at.sheet("guides") { GuidesSheet(at) } })
}

/**
 * Held OK on a program or on its channel: what can be done with it, with the channel, and, where channels stand in groups, with the group. [taste]: a card that is there because the house thought somebody
 * may like it, so they can say what they think of that.
 */
@Composable
fun GuideMenu(at: Where, c: ChannelRow, p: Program?, taste: Card? = null) {
    val d = detailOf(at, c, p)
    val m = at.marked()
    val words = at.room.words
    val booked = at.asOpened(c, p)
    // The group as it was when the menu was opened: its lines name it, and delete or lock that one.
    val group = remember { at.group }
    val opened = stampOf(at, group)
    SideSheet(p?.title ?: c.name, if (p != null) "${c.name}, ${words.whenOf(p.start, p.stop, at.room.clock.now())}" else if (c.shut) "Locked" else "No program information") {
        // As it was when it was opened: a line that changes its words under a thumb is pressed for the wrong thing.
        val star = Menus.star(at.nowOf(c, m).favorite, if (p != null) c.name else "")
        val first = remember(d, booked) { if (p != null) at.entriesOf(c, p, d, m, booked!!) else listOf(Entry(Do.PLAY, "Watch"), Entry(Do.RECORD, "Record")).filter { it.does != Do.RECORD || at.room.grownUp } + Menus.other(at.may.with(at, c.card())) }
        // Right behind what OK does itself: whoever holds OK on a channel mostly wants its star.
        val plays = first.takeWhile { it.does == Do.PLAY || it.does == Do.RESTART }.ifEmpty { first.take(1) }
        Entries(remember(d, booked) { plays + star + first.drop(plays.size) }, begins = true) { at.does(it, c, p, d) }
        if (taste != null) Entries(remember { Menus.taste(taste, m) }) { e -> at.closing { Acts(at.tv, at.room.hub).does(e, taste) } }
        // The first part is what a press is mostly for. The others are further down, and there a frame later.
        var rest by remember { mutableStateOf(false) }
        LaunchedEffect(Unit) {
            withFrameNanos { }
            rest = true
        }
        if (rest) {
            MenuPart(c.name)
            Entries(remember { at.entriesOf(c, m).filter { it.does != Do.STAR } }) { at.does(it, c, p, d) }
            group?.let { g ->
                MenuPart(g.name)
                Doings(groupEntries(at, g, here = false, opened))
            }
        }
    }
}

/** What a household changes about a channel: each is a small sheet of its own, and holds on every screen. */
@Composable
private fun ChangeSheet(at: Where, c: ChannelRow) {
    val m = at.marked()
    SideSheet(Menus.EDIT_CHANNEL, "${c.name}, ${Menus.FOR_HOUSEHOLD}") { Entries(remember { Menus.changes(at.nowOf(c, m)) }, begins = true) { at.does(it, c, null) } }
}

/**
 * The stamp of a group of the house as the menu opens on it: the guide's own entry has none to delete it by. Null where it could not be read. "" where the settings are locked here: nobody is asked for a
 * PIN because a menu has opened.
 */
@Composable
private fun stampOf(at: Where, g: Scope?): Deferred<String?> = remember {
    at.room.scope.async {
        g?.takeIf { it.kind == "house" && at.room.grownUp }?.let {
            when (val a = at.room.hub.client.groups()) {
                is Good -> a.value.groups.firstOrNull { x -> x.id == it.id }?.stamp
                is Failed -> "".takeIf { _ -> a.code == Failed.SETTINGS_LOCKED }
            }
        }
    }
}

/** The same for a group, from the column of groups. */
@Composable
fun GroupMenu(at: Where, g: Scope) {
    val opened = stampOf(at, g)
    SideSheet(g.name, Say.many(g.count, "channel")) { Doings(groupEntries(at, g, here = true, opened), first = true) }
}

/** OK on what is still to come: a reminder first, because it costs nothing. */
@Composable
fun ComingSheet(at: Where, c: ChannelRow, p: Program) {
    val d = detailOf(at, c, p)
    val m = at.marked()
    val booked = at.asOpened(c, p)!!
    SideSheet(p.title, "${c.name}, ${at.room.words.whenOf(p.start, p.stop, at.room.clock.now())}") {
        BookedSays(at, c, p)
        Entries(remember(d, booked) { at.entriesOf(c, p, d, m, booked) }, begins = true) { at.does(it, c, p, d) }
    }
}

/** What a program's sheet says of a booking that its buttons do not: which part of it, and by which booking. */
@Composable
internal fun BookedSays(at: Where, c: ChannelRow, p: Program) {
    for (said in at.room.marks.said(c.key, p.start, p.stop, p.title, at.tv.keeping.says)) Words(Say.together(said), Modifier.padding(horizontal = look.space.s12, vertical = look.space.s4), look.type.small, look.tones.ink1, lines = 5)
}

/** All programs of a channel, from any page: the days it keeps, what is on, and what is to come. It opens on what is on. */
@Composable
fun ProgramsSheet(at: Where, c: ChannelRow) {
    val said = asksFor(c.key) { at.room.hub.client.channel(c.key) }
    val words = at.room.words
    val now = LocalNow.current // what is on has fewer minutes left as somebody reads
    SideSheet(c.name, Menus.SCHEDULE) {
        when (val it = said.answer) {
            null, is Failed -> Pending(said)
            is Good -> {
                val row = c.copy(catchupDays = it.value.channel.catchup)
                val all = remember(it) { it.value.schedule.filter { p -> p.e > now || row.catchupDays > 0 && p.s > now - row.catchupDays * DAY }.map(::programOf) }
                val here = all.indexOfFirst { p -> p.stop > now }.coerceAtLeast(0)
                if (all.isEmpty()) NothingHere("No program information for this channel.") { at.tv.sheets.close() }
                LazyColumn(Modifier.fillMaxWidth().height(430.dp), rememberLazyListState((here - 1).coerceAtLeast(0))) {
                    each(all, { "${it.start}" }) { i, p ->
                        val day = words.day(p.start, now)
                        if (i == 0 || words.day(all[i - 1].start, now) != day) MenuPart(day)
                        val on = p.start <= now && p.stop > now
                        ListRow(
                            p.title, { at.press(row, p) }, Modifier.focusName("p/${p.start}", begins = i == here),
                            listOf(if (on) "On now, ${Say.left(p.stop - now)}" else words.range(p.start, p.stop), p.facts).filter { w -> w.isNotEmpty() }.joinToString(", "),
                            { at.sheet("menu") { GuideMenu(at, row, p) } },
                            after = { ink ->
                                if (at.tv.keeping.isTold(Marks.key(c.key, p.start))) Drawing(Icon.BELL_ON, size = 14.dp, color = ink)
                                val whole = at.room.marks.recording(c.key, p.start, p.stop, p.title)
                                if (whole != null) RecordMark(whole, now, 14.dp, ink) else at.room.marks.parts(c.key, p.start, p.stop, p.title).firstOrNull()?.let { RecordMark(it, now, 14.dp, ink, part = true) }
                            },
                        )
                    }
                }
            }
        }
    }
}

/** How a group is sorted: this one by itself, or as all the others are. Favorites stand among the others, in front of them, or alone. */
@Composable
fun SortSheet(at: Where, g: Scope) {
    val settings by at.tv.settings.state.collectAsState()
    val prefs = at.room.hub.boot.collectAsState().value?.prefs
    val own = settings.apart(All.Channels.order, g.id)
    val now = settings[All.Channels.order, g.id]
    fun choose(o: Order) {
        if (o == Order.HAND) return at.closing { at.inGuide { order(carry = true) } }
        if (o == now) return // the one that holds is not written again
        at.tv.settings.choose(All.Channels.order, o, g.id)
        // The house has an order for this list too, for screens that ask without one. What is chosen here must not lose against that.
        if (g.sort.isNotEmpty() || now == Order.HAND) at.room.scope.launch {
            at.room.hub.client.sortScope(g.id, ScopeChoice(sort = ""))
            at.room.hub.did("lists")
        }
    }
    SideSheet(SORT_CHANNELS, g.name) {
        for (o in Order.entries) ListRow(
            o.label, { choose(o) }, Modifier.focusName("order/${o.id}", begins = o == now), if (o == Order.HAND) if (now == o) "Press OK to keep arranging" else "Picks up the current channel" else "", chosen = o == now,
        )
        if (now == Order.WATCHED && prefs != null) ListRow("Reset channel watch time", {
            val was = prefs.watchedFrom
            val from = at.room.clock.now()
            // Reset anew or set otherwise on another device, the time of before is not written over that.
            at.room.hub.prefer(yes = {
                at.tv.notices.undo(
                    "Channel watch time was reset.", back = { at.room.hub.prefer { it.copy(watchedFrom = was) } }, gone = {}, about = listOf("prefs"),
                    moved = { at.room.hub.client.prefs().orNull()?.let { if (it.watchedFrom == from) null else "" } },
                )
            }) { it.copy(watchedFrom = from) }
        }, Modifier.focusName("order/anew"), "Viewing history stays.", icon = Icon.RESTART)
        if (g.id != "all" || at.room.grownUp) {
            MenuPart("Favorites")
            SwitchRow(All.Channels.favoritesFirst.label, settings[All.Channels.favoritesFirst, g.id], { at.tv.settings.choose(All.Channels.favoritesFirst, it, g.id) }, Modifier.focusName("favs/first"))
            SwitchRow(All.Channels.favoritesOnly.label, settings[All.Channels.favoritesOnly, g.id], { at.tv.settings.choose(All.Channels.favoritesOnly, it, g.id) }, Modifier.focusName("favs/only"))
        }
        if (now != Order.HAND) {
            MenuPart("All groups")
            ListRow(
                "Use this order for all groups", { at.tv.settings.change { s -> s.without(All.Channels.order).with(All.Channels.order, now) } }, Modifier.focusName("order/all"),
                if (own == null) "Same as other groups: ${settings[All.Channels.order].label.lowercase()}" else "Other groups: ${settings[All.Channels.order].label.lowercase()}", subLines = 2,
            )
        }
    }
}

/**
 * Every group there is, also those that are out of sight, with a switch each. The switches are about this TV, and each turns the same thing off and on again. What is hidden for the profile is the server's and holds on every device, so
 * it stands apart, under its own name, and is restored there.
 */
@Composable
fun GroupsSheet(at: Where) {
    val settings by at.tv.settings.state.collectAsState()
    val hidden = rememberRead(Unit) { at.room.hub.client.hiddenThings() }
    var restored by remember { mutableStateOf(emptySet<String>()) }
    var waits by remember { mutableStateOf(emptySet<String>()) }
    val off = settings[All.Channels.groupsOff]
    val every = at.room.every
    fun turn(id: String, on: Boolean) = at.tv.settings.choose(All.Channels.groupsOff, if (on) at.tv.settings.now[All.Channels.groupsOff] - id else at.tv.settings.now[All.Channels.groupsOff] + id)
    /** [shown]: for the profile, on every device. It is this one that a refusal puts back, and no other. */
    fun restore(id: String, name: String, shown: Boolean) {
        if (id in waits) return
        waits = waits + id
        restored = if (shown) restored + id else restored - id
        at.room.scope.launch {
            val no = at.room.hub.client.hidden(id, !shown) as? Failed
            waits = waits - id
            if (no != null) {
                restored = if (shown) restored - id else restored + id
                at.tv.notices.say(no.say, Notices.Kind.WARN)
            } else {
                at.tv.notices.say(if (shown) "$name is shown again." else "$name is hidden.", Notices.Kind.GOOD)
                at.room.hub.did("hidden")
            }
        }
    }
    SideSheet("Visible groups on this TV", "Choose which groups appear in the guide and channel list on this TV.") {
        ListRow("Show all", { at.tv.settings.choose(All.Channels.groupsOff, emptyList()) }, Modifier.focusName("all", begins = true), icon = Icon.CHECK)
        ListRow("Show favorites only", { at.tv.settings.choose(All.Channels.groupsOff, every.map { it.id } - "fav") }, Modifier.focusName("none"), icon = Icon.CLOSE)
        if (at.room.grownUp && at.room.scopes.any { it.adult }) SwitchRow("Show adult groups", settings[All.Channels.adult], { at.tv.settings.choose(All.Channels.adult, it) }, Modifier.focusName("adult"))
        val groups = hidden.value?.groups?.map { it.key to it.name }?.filter { it.first.startsWith(PROVIDER_GROUP) }.orEmpty()
        if (hidden.no != null || groups.isNotEmpty()) {
            MenuPart("Hidden for your profile")
            Words("Showing a group here restores it on all your devices.", Modifier.padding(horizontal = look.space.s12, vertical = look.space.s4), look.type.small, look.tones.ink2, lines = 3)
        }
        hidden.no?.let { Unavailable(it.say, again = hidden.again) }
        if (hidden.value == null && hidden.no == null) Waiting("Loading hidden groups")
        for ((id, name) in groups) SwitchRow(name, id in restored, { restore(id, name, it) }, Modifier.focusName("hidden/$id"), if (id in waits) "Saving…" else "")
        // Above the long list of every group, where it is found; its own name says where the rest begins.
        if (hidden.no != null || groups.isNotEmpty()) MenuPart("On this TV")
        for (g in every) SwitchRow(g.name, g.id !in off, { turn(g.id, it) }, Modifier.focusName("group/${g.id}"))
    }
}
