package tallylamp.tv.change

import tallylamp.tv.settings.Unavailable
import tallylamp.tv.kit.rememberSending
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.kit.Sent
import androidx.compose.runtime.mutableIntStateOf
import tallylamp.core.house.map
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
import tallylamp.core.browse.Menus
import tallylamp.core.guide.ChannelRow
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.map
import tallylamp.core.house.programOf
import tallylamp.core.house.rowOf
import tallylamp.core.settings.All
import tallylamp.core.settings.GroupsBy
import tallylamp.core.wire.ChannelChange
import tallylamp.core.wire.Scope
import tallylamp.core.words.Say
import tallylamp.tv.guide.GuideDesk
import tallylamp.tv.guide.ListingsSheet
import tallylamp.tv.guide.Marking
import tallylamp.tv.guide.Where
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.NotYet
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.draft
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.look.look
import tallylamp.tv.settings.OnPhone
import tallylamp.tv.settings.Pending
import tallylamp.tv.settings.Unavailable

@Composable
internal fun RenameGroupSheet(at: Where, g: Scope) {
    val sending = rememberSending(at.tv)
    val done = { at.tv.sheets.clear() }
    NameEntry(if (g.takesChannels) "Rename" else "Rename this group", g.name, g.was, sending) { name ->
        if (g.id.startsWith(tallylamp.core.guide.OWN_LIST)) at.deeds.renameList(g.id, name, sending, done) else Changes(at).renameGroup(g, name, sending, done)
    }
}

/** A new group, of one's own or for everybody in the house. [keys]: what is in it from the start. */
@Composable
internal fun NewGroupSheet(at: Where, keys: List<String>) {
    var name by draft("name") { "" }
    val sending = rememberSending(at.tv)
    fun make(all: Boolean) {
        if (name.isBlank()) sending.no = "Enter a name first." else Changes(at).newGroup(name.trim(), keys, all, sending) { at.tv.sheets.clear() }
    }
    SideSheet("New group", if (keys.isEmpty()) "Long press OK on a channel to add it" else Say.many(keys.size, "channel")) {
        Entry(name, { name = it; sending.typed() }, { name = it }, Modifier.focusName("name", begins = true).padding(top = look.space.s4, bottom = look.space.s8), hint = "Group name", icon = Icon.EDIT, opens = true)
        ListRow("Only for me", { make(false) }, Modifier.focusName("mine"), "On all your devices", icon = Icon.PERSON)
        if (at.room.grownUp) ListRow("For the household", { make(true) }, Modifier.focusName("all"), "Children see only the channels meant for them", icon = Icon.PEOPLE, subLines = 2)
        if (name.isBlank() && sending.no.isEmpty()) Words("Enter a name first.", Modifier.padding(look.space.s12), look.type.small, look.tones.ink3)
        Sent(sending)
    }
}

/** How the column of groups is put in order. What was moved by hand holds until one of the others is chosen, and Undo brings it back. */
@Composable
internal fun GroupsBySheet(at: Where, g: Scope?) {
    val s by at.tv.settings.state.collectAsState()
    val hand = s[All.Channels.groups].isNotEmpty()
    fun choose(by: GroupsBy) {
        val had = at.tv.settings.now
        if (!at.tv.settings.change { it.with(All.Channels.groupsBy, by).without(All.Channels.groups) }) return
        val after = at.tv.settings.now
        if (hand) at.tv.undoChoice("Your custom group order was replaced.", had)
    }
    SideSheet("Group order", "On this TV") {
        for (by in GroupsBy.entries) ListRow(
            by.label, { choose(by) }, Modifier.focusName("by/${by.id}", begins = by == s[All.Channels.groupsBy]),
            when (by) { GroupsBy.OURS -> "News, sports, movies, countries"; GroupsBy.PROVIDER -> "Provider order, after Favorites, Recent and My channels"; GroupsBy.NAME -> "" }, chosen = !hand && by == s[All.Channels.groupsBy], subLines = 2,
        )
        val desk = at as? GuideDesk
        if (desk != null && g != null) ListRow("Custom order", { at.closing { desk.carry(g.id) } }, Modifier.focusName("by/hand"), "Move ${g.name} with Up and Down, then press OK", icon = Icon.GRIP, chosen = hand, subLines = 2)
    }
}

/** All programs of a group moved by the same: tried on the channel somebody is on, or on the first of the group. */
@Composable
internal fun ShiftGroupSheet(at: Where, g: Scope) {
    val here = remember { (at as? GuideDesk)?.takeIf { it.group.id == g.id }?.grid?.channel?.key }
    val first = rememberRead(g.id) { if (here != null) Good(here) else at.room.hub.client.guide(g.id, 0, 1, hours = 1.0).map { it.channels.firstOrNull()?.key.orEmpty() } }
    val key = first.value ?: return SideSheet(Menus.SHIFT_TIMES, g.name) { NotYet(first) }
    if (key.isEmpty()) return SideSheet(Menus.SHIFT_TIMES, g.name) { NothingHere("There are no channels in this group.") { at.tv.sheets.close() } }
    val read = rememberDetail(at, key, A_DAY_BACK)
    val d = read.value ?: return SideSheet(Menus.SHIFT_TIMES, g.name) { NotYet(read) }
    ShiftDial(g.name, d.card.title, d.edit?.shift ?: 0, d.schedule.map(::programOf), at.room.words, at.room.clock.now(), many = true) { to -> at.closing { Changes(at).shiftGroup(g, to) } }
}

/** What can be done with everything that was ticked. The house counts first, and nothing happens before somebody has read how many that is. */
@Composable
internal fun ManySheet(desk: GuideDesk, mode: Marking) {
    val keys = remember { mode.keys }
    val changes = Changes(desk)
    val n = Say.many(keys.size, "channel")
    val g = desk.group
    fun sure(title: String, body: String, yes: String, does: () -> Unit) = desk.sheet("sure") {
        var again by remember { mutableIntStateOf(0) }
        val said by produceState<Any?>(null, again) {
            value = null
            value = changes.counts(keys)
        }
        when (val it = said) {
            null -> QuestionSheet("Checking", "Your server is counting them.", listOf(Answer("Cancel", primary = true) { desk.tv.sheets.close("sure") }))
            // Whoever left the PIN pad asked for nothing after all.
            is Failed -> if (it.code == Failed.LEFT) LaunchedEffect(Unit) { desk.tv.sheets.close("sure") }
            else QuestionSheet("That didn't work", it.say, listOf(Answer("Try again", primary = true, icon = Icon.REFRESH) { again++ }, Answer("Cancel") { desk.tv.sheets.close("sure") }))
            is Good<*> -> (it.value as tallylamp.core.wire.ChannelsChanged).count.let { count ->
                QuestionSheet(title.replace("#", Say.many(count, "channel")), body, listOf(Answer(yes, primary = true) { desk.closing(does) }, Answer("Cancel") { desk.tv.sheets.close("sure") }))
            }
        }
    }
    fun set(change: ChannelChange, words: (Int) -> String) = changes.many(keys, change, desk::marked) { words(it) }
    fun count(n: Int) = Say.many(n, "channel")
    SideSheet(if (keys.isEmpty()) "Edit channels" else "$n selected", if (keys.isEmpty()) "Nothing selected yet" else "In ${g.name}") {
        if (keys.isEmpty()) {
            Ticks(desk, mode, begins = true)
            Words("Press OK to select channels, then long press OK to come back here.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
            return@SideSheet
        }
        run {
            ListRow("Lock", { tallylamp.tv.settings.needsPin(desk.tv) { sure("Lock #?", "A PIN is needed on every device except an adult's own.", "Lock") { set(ChannelChange(locked = true)) { "${count(it)} locked." } } } }, Modifier.focusName("lock", begins = true), icon = Icon.LOCK)
            ListRow("Remove locks for everyone", { sure("Unlock # for everyone?", "Anyone can watch them, on every device.", "Remove locks") { set(ChannelChange(locked = false)) { "${count(it)} unlocked for everyone." } } }, Modifier.focusName("unlock"), icon = Icon.UNLOCK)
        }
        ListRow("Hide", { sure("Hide #?", "They are removed from your lists on all devices. Search still finds them.", "Hide") { set(ChannelChange(hidden = true)) { "${count(it)} hidden." } } }, Modifier.focusName("hide"), icon = Icon.CLOSE)
        ListRow("Unhide", { sure("Unhide #?", "The hidden channels among them come back.", "Unhide") { set(ChannelChange(hidden = false)) { "${count(it)} unhidden." } } }, Modifier.focusName("show"), icon = Icon.CHECK)
        ListRow("Add to a group", { desk.sheet("many-into") { IntoGroupSheet(desk, keys) } }, Modifier.focusName("into"), icon = Icon.PLUS)
        if (g.takesChannels) ListRow("Remove from ${g.name}", { sure("Remove # from ${g.name}?", "They stay in your other lists.", "Remove") { changes.manyOutOf(keys, g, desk::marked) } }, Modifier.focusName("out"), icon = Icon.TRASH)
        run {
            ListRow(Menus.SHIFT_TIMES, { desk.sheet("many-shift") {
                val read = rememberDetail(desk, keys.first(), A_DAY_BACK)
                val d = read.value ?: return@sheet SideSheet(Menus.SHIFT_TIMES, n) { NotYet(read) }
                ShiftDial(n, d.card.title, d.edit?.shift ?: 0, d.schedule.map(::programOf), desk.room.words, desk.room.clock.now(), many = true) { to ->
                    desk.closing { set(ChannelChange(shift = to)) { moved(count(it), to) } }
                }
            } }, Modifier.focusName("shift"), "The same change for all of them", icon = Icon.CLOCK)
            ListRow("Reset to original", { sure("Reset # to original?", "Removes custom names, numbers, logos, listing times, and locks. This can't be undone.", "Reset") { changes.asTheyCame(keys, desk::marked) } }, Modifier.focusName("reset"), icon = Icon.RESTART)
        }
        MenuPart("Selection")
        Ticks(desk, mode)
    }
}

/** What a remote has no key of its own for. */
@Composable
private fun Ticks(desk: GuideDesk, mode: Marking, begins: Boolean = false) {
    ListRow("Select all", { desk.closing { mode.all(true); desk.again() } }, Modifier.focusName("all", begins), Say.many(mode.list.total, "channel"), icon = Icon.CHECK)
    ListRow("Clear selection", { desk.closing { mode.all(false); desk.again() } }, Modifier.focusName("none"), icon = Icon.CLOSE)
    ListRow("Invert selection", { desk.closing { mode.invert(); desk.again() } }, Modifier.focusName("invert"), icon = Icon.REFRESH)
}

/** Which group many channels go into. */
@Composable
private fun IntoGroupSheet(desk: GuideDesk, keys: List<String>) = SideSheet("Add to a group", Say.many(keys.size, "channel")) {
    ListRow("New group", { desk.sheet("new-group") { NewGroupSheet(desk, keys) } }, Modifier.focusName("new", begins = true), icon = Icon.PLUS)
    for (g in desk.room.every.filter { it.takesChannels && (it.kind != "house" || desk.room.grownUp) }) ListRow(g.name, { desk.closing { Changes(desk).manyInto(keys, g, desk::marked) } }, Modifier.focusName(g.id), ofWhom(g))
}

internal fun ofWhom(g: Scope) = Say.many(g.count, "channel") + if (g.kind == "house") ", for the household" else ""

/** Channels nobody has any listings of, in the everyday lineup and among all of them: OK looks for a guide that knows one. */
@Composable
internal fun BareSheet(at: Where) {
    var all by remember { mutableStateOf<List<ChannelRow>?>(null) }
    var total by remember { mutableStateOf(0) }
    var every by remember { mutableStateOf(false) }
    var why by remember { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(every, again) {
        all = null
        why = ""
        val out = ArrayList<ChannelRow>()
        while (out.size < MOST) when (val it = at.room.hub.client.guide(if (every) "all" else "mine", out.size, 100, hours = 1.0, bare = true, all = every)) {
            is Good -> {
                total = it.value.total
                out += it.value.channels.map(::rowOf)
                if (it.value.channels.isEmpty() || out.size >= total) break
            }
            is Failed -> {
                why = it.say
                break
            }
        }
        all = out
    }
    SideSheet("Channels without a guide", if (all == null || why.isNotEmpty() && total == 0) "" else if (total == 0) "None" else "${Say.many(total, "channel")}. Press OK on one to find a guide.") {
        SwitchRow("Include all channels", every, { every = it }, Modifier.focusName("every", begins = true))
        val it = all ?: return@SideSheet Waiting()
        if (why.isNotEmpty()) Unavailable(why) {
            why = ""
            again++
        }
        else if (it.isEmpty()) Words("Every channel ${if (every) "" else "of My channels "}has listings.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 2)
        for (c in it) ListRow(c.name, { at.sheet("listings") { ListingsSheet(at, c) } }, Modifier.focusName("bare/${c.key}"), if (c.number > 0) "Channel ${c.number}" else "")
        // A line and not words under the list: what is under the last line that can be reached is never seen.
        if (it.size in 1 until total) ListRow("${Say.count(total - it.size)} more", { at.sheet("phone") { OnPhone("Edit channels on your phone", "settings/channels?at=many") } }, Modifier.focusName("bare/more"), "Use a phone to see all of them.", icon = Icon.PHONE)
    }
}

/** More than anybody goes through with a remote. */
private const val MOST = 200
