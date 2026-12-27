package tallylamp.tv.change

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
import tallylamp.tv.kit.NotYet
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.look.look

@Composable
internal fun RenameGroupSheet(at: Where, g: Scope) = NameEntry(if (g.takesChannels) "Rename" else "Rename this group", g.name, g.was) { name ->
    at.closing { if (g.id.startsWith(tallylamp.core.guide.OWN_LIST)) at.deeds.renameList(g.id, name) else Changes(at).renameGroup(g, name) }
}

/** A new group, of one's own or for everybody in the house. [keys]: what is in it from the start. */
@Composable
internal fun NewGroupSheet(at: Where, keys: List<String>) {
    var name by remember { mutableStateOf("") }
    fun make(all: Boolean) {
        if (name.isNotBlank()) at.closing { Changes(at).newGroup(name.trim(), keys, all) }
    }
    SideSheet("New group", if (keys.isEmpty()) "Hold OK on a channel to put it in" else Say.many(keys.size, "channel")) {
        Entry(name, { name = it }, { name = it }, Modifier.focusName("name", begins = true).padding(top = look.space.s4, bottom = look.space.s8), hint = "What is it called?", icon = Icon.EDIT, opens = true)
        ListRow("For me", { make(false) }, Modifier.focusName("mine"), "On every screen where you watch", icon = Icon.PERSON)
        if (at.room.grownUp) ListRow("For everybody here", { make(true) }, Modifier.focusName("all"), "A group of the house, for the children only what is for them", icon = Icon.PEOPLE, subLines = 2)
        if (name.isBlank()) Words("It needs a name first.", Modifier.padding(look.space.s12), look.type.small, look.tones.ink3)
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
        if (hand) at.tv.notices.undo("The groups are no longer in the order you gave them.", back = { at.tv.settings.change { had } }, gone = {})
    }
    SideSheet("Order of the groups", "On this TV") {
        for (by in GroupsBy.entries) ListRow(
            by.label, { choose(by) }, Modifier.focusName("by/${by.id}", begins = by == s[All.Channels.groupsBy]),
            when (by) { GroupsBy.OURS -> "News, sports, movies, countries"; GroupsBy.PROVIDER -> "After favorites, recent and all, in the order the provider has"; GroupsBy.NAME -> "" }, chosen = !hand && by == s[All.Channels.groupsBy], subLines = 2,
        )
        val desk = at as? GuideDesk
        if (desk != null && g != null) ListRow("By hand", { at.closing { desk.carry(g.id) } }, Modifier.focusName("by/hand"), "Picks up ${g.name}: Up and Down move it, OK puts it down", icon = Icon.GRIP, chosen = hand, subLines = 2)
    }
}

/** All programs of a group moved by the same: tried on the channel somebody is on, or on the first of the group. */
@Composable
internal fun ShiftGroupSheet(at: Where, g: Scope) {
    val here = remember { (at as? GuideDesk)?.takeIf { it.group.id == g.id }?.grid?.channel?.key }
    val first = rememberRead(g.id) { if (here != null) Good(here) else at.room.hub.client.guide(g.id, 0, 1, hours = 1.0).map { it.channels.firstOrNull()?.key.orEmpty() } }
    val key = first.value ?: return SideSheet("Time offset", g.name) { NotYet(first) }
    if (key.isEmpty()) return SideSheet("Time offset", g.name) { Words("There are no channels in this group now.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3) }
    val read = rememberDetail(at, key, A_DAY_BACK)
    val d = read.value ?: return SideSheet("Time offset", g.name) { NotYet(read) }
    ShiftDial(g.name, d.card.title, d.edit?.shift ?: 0, d.schedule.map(::programOf), at.room.words, at.room.clock.now()) { to -> at.closing { Changes(at).shiftGroup(g, to) } }
}

/** What can be done with everything that was ticked. The house counts first, and nothing happens before somebody has read how many that is. */
@Composable
internal fun ManySheet(desk: GuideDesk, mode: Marking) {
    val keys = remember { mode.keys }
    val changes = Changes(desk)
    val n = Say.many(keys.size, "channel")
    val g = desk.group
    fun sure(title: String, body: String, yes: String, does: () -> Unit) = desk.sheet("sure") {
        val said by produceState<Any?>(null) { value = changes.counts(keys) }
        when (val it = said) {
            null -> Unit
            is Failed -> QuestionSheet("That doesn't work now", it.say, listOf(Answer("OK", primary = true) { desk.tv.sheets.close("sure") }))
            is Good<*> -> (it.value as tallylamp.core.wire.ChannelsChanged).count.let { count ->
                QuestionSheet(title.replace("#", Say.many(count, "channel")), body, listOf(Answer(yes, primary = true) { desk.closing(does) }, Answer("Leave it") { desk.tv.sheets.close("sure") }))
            }
        }
    }
    fun set(change: ChannelChange, words: (Int) -> String) = changes.many(keys, change, desk::marked) { words(it) }
    fun count(n: Int) = Say.many(n, "channel")
    SideSheet(if (keys.isEmpty()) "Change many" else "With $n", if (keys.isEmpty()) "Nothing is ticked yet" else "Of ${g.name}") {
        if (keys.isEmpty()) {
            Ticks(desk, mode, begins = true)
            Words("OK ticks a channel, and hold OK comes back here.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
            return@SideSheet
        }
        run {
            ListRow("Lock", { tallylamp.tv.settings.needsPin(desk.tv) { sure("Lock #?", "They ask for a grown-up's PIN on every screen that is not a grown-up's own.", "Lock them") { set(ChannelChange(locked = true)) { "${count(it)} locked." } } } }, Modifier.focusName("lock", begins = true), icon = Icon.LOCK)
            ListRow("Take the lock off", { sure("Take the lock off #?", "Everybody can watch them then.", "Take it off") { set(ChannelChange(locked = false)) { "${count(it)} open for everybody." } } }, Modifier.focusName("unlock"), icon = Icon.LOCK)
        }
        ListRow("Hide", { sure("Hide #?", "They leave your lists on every screen. Search still finds them.", "Hide them") { set(ChannelChange(hidden = true)) { "${count(it)} hidden." } } }, Modifier.focusName("hide"), icon = Icon.CLOSE)
        ListRow("Show again", { sure("Show # again?", "What is hidden among them comes back.", "Show them") { set(ChannelChange(hidden = false)) { "${count(it)} shown." } } }, Modifier.focusName("show"), icon = Icon.CHECK)
        ListRow("Put them in a group", { desk.sheet("many-into") { IntoGroupSheet(desk, keys) } }, Modifier.focusName("into"), icon = Icon.PLUS)
        if (g.takesChannels) ListRow("Take them out of ${g.name}", { sure("Take # out of ${g.name}?", "They stay in every other list.", "Take them out") { changes.manyOutOf(keys, g, desk::marked) } }, Modifier.focusName("out"), icon = Icon.TRASH)
        run {
            ListRow("Time offset", { desk.sheet("many-shift") {
                val read = rememberDetail(desk, keys.first(), A_DAY_BACK)
                val d = read.value ?: return@sheet SideSheet("Time offset", n) { NotYet(read) }
                ShiftDial(n, d.card.title, d.edit?.shift ?: 0, d.schedule.map(::programOf), desk.room.words, desk.room.clock.now()) { to ->
                    desk.closing { set(ChannelChange(shift = to)) { "The programs of ${count(it)} are listed ${if (to == 0) "as they came" else tallylamp.core.guide.Shift.say(to)}." } }
                }
            } }, Modifier.focusName("shift"), "The same for all of them", icon = Icon.CLOCK)
            ListRow("As they came", { sure("Everything about # as it came?", "Names, numbers, logos, offsets and locks the house has given them go. That can't be taken back.", "As they came") { changes.asTheyCame(keys, desk::marked) } }, Modifier.focusName("reset"), icon = Icon.RESTART)
        }
        MenuPart("Ticks")
        Ticks(desk, mode)
    }
}

/** What a remote has no key of its own for. */
@Composable
private fun Ticks(desk: GuideDesk, mode: Marking, begins: Boolean = false) {
    ListRow("Tick all", { desk.closing { mode.all(true); desk.again() } }, Modifier.focusName("all", begins), "${mode.list.total} here", icon = Icon.CHECK)
    ListRow("Tick none", { desk.closing { mode.all(false); desk.again() } }, Modifier.focusName("none"), icon = Icon.CLOSE)
    ListRow("The others instead", { desk.closing { mode.invert(); desk.again() } }, Modifier.focusName("invert"), icon = Icon.REFRESH)
}

/** Which group many channels go into. */
@Composable
private fun IntoGroupSheet(desk: GuideDesk, keys: List<String>) = SideSheet("Put them in a group", Say.many(keys.size, "channel")) {
    ListRow("New group", { desk.sheet("new-group") { NewGroupSheet(desk, keys) } }, Modifier.focusName("new", begins = true), icon = Icon.PLUS)
    for (g in desk.room.every.filter { it.takesChannels && (it.kind != "house" || desk.room.grownUp) }) ListRow(g.name, { desk.closing { Changes(desk).manyInto(keys, g, desk::marked) } }, Modifier.focusName(g.id), ofWhom(g))
}

internal fun ofWhom(g: Scope) = Say.many(g.count, "channel") + if (g.kind == "house") ", for everybody here" else ""

/** Channels nobody has any listings of, in the everyday lineup and among all of them: OK looks for a guide that knows one. */
@Composable
internal fun BareSheet(at: Where) {
    var all by remember { mutableStateOf<List<ChannelRow>?>(null) }
    var total by remember { mutableStateOf(0) }
    var every by remember { mutableStateOf(false) }
    var why by remember { mutableStateOf("") }
    LaunchedEffect(every) {
        all = null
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
    SideSheet("Channels without a guide", if (all == null) "" else if (total == 0) "None" else "${Say.many(total, "channel")}. OK looks for a guide for one.") {
        SwitchRow("All channels of the house", every, { every = it }, Modifier.focusName("every", begins = true))
        val it = all ?: return@SideSheet Waiting()
        if (why.isNotEmpty()) Words(why, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
        else if (it.isEmpty()) Words("Every channel ${if (every) "" else "of My channels "}has listings.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 2)
        for (c in it) ListRow(c.name, { at.sheet("listings") { ListingsSheet(at, c) } }, Modifier.focusName("bare/${c.key}"), if (c.number > 0) "Channel ${c.number}" else "")
        if (it.size in 1 until total) Words("And ${total - it.size} more. On a phone all of them are at hand.", Modifier.padding(look.space.s12), look.type.small, look.tones.ink2, lines = 2)
    }
}

/** More than anybody goes through with a remote. */
private const val MOST = 200
