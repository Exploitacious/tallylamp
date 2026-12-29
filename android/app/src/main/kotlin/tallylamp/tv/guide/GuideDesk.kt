package tallylamp.tv.guide

import android.os.SystemClock
import android.view.KeyEvent
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.guide.CellKind
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.DAY
import tallylamp.core.guide.GuideGrid
import tallylamp.core.guide.Hand
import tallylamp.core.guide.GuidePage
import tallylamp.core.guide.GuideStore
import tallylamp.core.guide.Leftward
import tallylamp.core.guide.ListRoll
import tallylamp.core.guide.Marks
import tallylamp.core.guide.Move
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.Ok
import tallylamp.core.guide.Program
import tallylamp.core.guide.RECENT
import tallylamp.core.guide.WholeList
import tallylamp.core.guide.copyFrom
import tallylamp.core.guide.leftOf
import tallylamp.core.guide.okOn
import tallylamp.core.guide.reordered
import tallylamp.core.guide.strideOf
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.NoGuide
import tallylamp.core.house.pageOf
import tallylamp.core.keys.Action
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Place
import tallylamp.core.pages.Page
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.settings.FirstOk
import tallylamp.core.settings.FromNow
import tallylamp.core.settings.Order
import tallylamp.core.wire.Card
import tallylamp.core.wire.ProgramDetail
import tallylamp.core.wire.Scope
import tallylamp.core.wire.ScopeChoice
import tallylamp.tv.box.Tv
import tallylamp.tv.cards.Acts
import tallylamp.tv.change.ManySheet
import tallylamp.tv.kit.Notices

/** What the keys work on in the guide. */
/** [BARE]: every group is switched off, so there is no row and no group for the ring, and it is on the button that brings them back. */
enum class On { GRID, GROUPS, PROGRAMS, MENU, NOTICE, BARE }

/** How the guide is there: as a page with the picture in its window, over the whole picture, or as a list of channels with what is on, over the picture. */
enum class Form { PAGE, OVER, LIST }

/**
 * Who is in the guide and what a key does there. The page only says how large everything is; a key comes in with [take], moves a cursor and has the drawing done again ([Drawn]), and nothing is composed for
 * it. What waits until the cursor rests, such as the description, is asked for here.
 */
@Stable
class GuideDesk(tv: Tv, room: GuideRoom, val form: Form, private val leave: () -> Unit) : Where(tv, room), GridFacts {
    private val hub = room.hub

    /** It lies over the picture and is closed; the page is one that Back leads away from. */
    val over = form != Form.PAGE
    val grid = GuideGrid(room.wall, room.clock)

    // One handle for each thing that is drawn: a scroll of the grid does not draw the details again.
    val cells = Drawn()
    val head = Drawn()
    val column = Drawn()

    var on by mutableStateOf(On.GRID)
        private set
    override var group by mutableStateOf(room.named(room.home()))
        private set
    var editing by mutableStateOf<Editing?>(null)
        private set

    /** Why there is nothing to walk through, in a sentence; null while there is, and for the moment in which that is not known yet. */
    var empty by mutableStateOf<String?>(null)
        private set

    /** What the house says about the program somebody rests on. */
    var detail by mutableStateOf<ProgramDetail?>(null)
        private set

    /** The groups, and where somebody is among them. */
    val roll = ListRoll()
    var groups by mutableStateOf(emptyList<Scope>())
        private set

    /** The group that is being moved to another place. */
    var carries by mutableStateOf<String?>(null)
        private set

    /** One channel's programs, beside the channels or over the grid. */
    val programs = ProgramsDesk(this)

    private var lastKey = SystemClock.uptimeMillis()
    private var movedAt = lastKey
    private var repeat = 0
    private var resting: Job? = null
    private var preview: Job? = null
    private var finding: Job? = null
    private var sliding: Job? = null
    private var hint: Job? = null
    private val spots = HashMap<String, String>()

    // ---- what the drawing reads ----

    override val marks get() = room.marks
    override val glass get() = room.glass
    override val ticks get() = editing as? Ticks
    override val carried get() = if ((editing as? Ordering)?.carries == true) grid.cursor.channel else -1
    override val away get() = on != On.GRID
    override fun now() = room.clock.now()

    /** A key is held and rows run past: only what can be read then is asked for. */
    val fast: Boolean get() = repeat > 8 && SystemClock.uptimeMillis() - lastKey < 150
    val idle: Long get() = SystemClock.uptimeMillis() - lastKey
    override val rested: Long get() = SystemClock.uptimeMillis() - movedAt

    override fun touched() = touched(0)

    private fun touched(times: Int) {
        lastKey = SystemClock.uptimeMillis()
        repeat = times
    }

    private val s get() = tv.settings.now
    private val channel: ChannelRow? get() = grid.channel
    private val program: Program? get() = grid.here.program

    // ---- coming and going ----

    /** On the channel that is on, in the group it was picked from, now; or where they were, for whoever comes back within a minute and has not changed the channel. */
    fun enter() {
        now = this
        touched()
        // While a game or a movie is on, and where nothing is, it is the last channel: that is where they are in the lists.
        val state = hub.tuner.state.value
        val playing = (state.card?.takeIf { it.kind == "channel" } ?: state.last)?.key
        val was = room.was?.takeIf { form != Form.LIST }?.takeIf { SystemClock.elapsedRealtime() - it.at < BACK_WITHIN && it.playing == playing }
        room.was = null
        val goal = room.goal?.also { room.goal = null }
        when {
            goal != null -> {
                open(room.home(), null)
                goTo(goal.first, goal.second)
            }
            was != null -> {
                open(was.group, was.channel)
                was.moment?.let { grid.cursor.jump(it) }
                grid.moved(sideways = true, pressed = false)
            }
            else -> open(room.home(), playing, elsewhere = true)
        }
        tv.keys.first += digits
        // Over the picture a number is the channel it always is; in the guide it is a row to go to.
        if (form != Form.LIST) hub.tuner.toNumber = { card -> toCard(card) }
        room.drawnAgain = ::again
        room.next?.let {
            room.next = null
            it()
        }
        // What a held OK does is nowhere to be seen, so it is said the first three times.
        if (form == Form.PAGE) hint = room.scope.launch {
            delay(1500)
            if (!tv.sheets.any && tv.notices.now == null && tv.hints("hold-ok")) tv.notices.say("Long press OK for more options")
        }
    }

    fun exit() {
        if (now === this) now = null
        tv.keys.first -= digits
        done()
        if (form != Form.LIST) hub.tuner.toNumber = null
        room.drawnAgain = {}
        val c = channel
        if (c != null && form != Form.LIST) room.was = WasIn(group.id, c.key, grid.cursor.moment.takeUnless { grid.cursor.onNow }, hub.tuner.state.value.let { s -> (s.card?.takeIf { it.kind == "channel" } ?: s.last)?.key }, SystemClock.elapsedRealtime())
        room.keep(group.id)
        listOf(resting, preview, finding, sliding, hint).forEach { it?.cancel() }
        (grid.listings as? GuideStore)?.let {
            it.onChange = null
            it.close()
        }
    }

    fun again() {
        cells.again()
        head.again()
        programs.drawn.again()
    }

    /** The groups stand beside the grid and take a third of it. Then there are fewer hours in it, and what stands in a cell can be read as before. */
    private var narrow = false
    private val hours get() = s[All.Guide.hours].let { if (narrow) maxOf(2, Math.round(it * 2 / 3f)) else it }

    internal fun narrows(is_: Boolean) {
        if (is_ == narrow) return
        narrow = is_
        grid.hours(hours)
        cells.again()
    }

    /** A setting was changed that the lists go by. */
    fun adjust() {
        grid.hours(hours)
        val store = grid.listings as? GuideStore
        store?.around = s[All.Guide.wrap]
        if (store != null && store !== room.store(group.id)) open(group.id, channel?.key)
        again()
    }

    /** [elsewhere]: when the channel is not in that group it is looked for in the everyday lineup, and then in everything. */
    private fun open(id: String, key: String?, elsewhere: Boolean = false) {
        (grid.listings as? GuideStore)?.let {
            it.onChange = null
            if (it.scope != id) it.close()
        }
        group = room.named(id)
        val store = room.store(id)
        store.around = s[All.Guide.wrap]
        store.onChange = {
            grid.arrived()
            grid.cursor.focus(grid.here)
            empty = emptied()
            ringLeaves()
            again()
            rest(0)
        }
        grid.hours(hours)
        grid.show(store, key = key)
        empty = emptied()
        ringLeaves()
        moved(sideways = false, key = false)
        finding?.cancel()
        if (key != null && grid.waits) finding = room.scope.launch {
            val at = room.indexOf(id, key)
            if (at != null) grid.found(key, at)
            else if (elsewhere && grid.waits) for (other in listOf("mine", "all")) if (other != id) {
                val there = room.indexOf(other, key) ?: continue
                if (!grid.waits) return@launch // somebody has gone on meanwhile
                open(other, key)
                grid.found(key, there)
                break
            }
            again()
        }
    }

    /** A group with nothing in it has no row for the ring: it goes to the groups, from which another one is a press away. */
    private fun ringLeaves() {
        if (empty != null && on == On.GRID && editing == null && groups.isNotEmpty()) toGroups()
    }

    private fun emptied(): String? {
        val store = grid.listings as? GuideStore ?: return null
        if (store.total > 0) return null
        // A house that was set up a minute ago, or whose provider sent nothing: then no list is to blame.
        if (hub.boot.value?.catalog?.channels == 0) return "No channels yet. They come from your provider."
        store.problem?.let { return (it as? NoGuide)?.why?.say ?: "The guide isn't responding. Trying again." }
        return if (!store.ready) null else when {
            group.id == "fav" -> "Long press OK on a channel and choose Add to favorites to see it here."
            group.id == RECENT -> "Channels you watched recently appear here."
            group.id.startsWith(OWN_LIST) -> "Long press OK on a channel and choose Add to list to see it here."
            room.favsOf(group.id) == "only" -> "No favorites in this group. Long press OK and choose Sort channels to show all of them."
            else -> "No channels in this group."
        }
    }

    // ---- keys ----

    val place: Place? get() = when (on) {
        On.GRID, On.NOTICE -> if (form == Form.LIST) Place.CHANNELS else Place.GUIDE
        On.PROGRAMS -> Place.CHANNELS
        On.GROUPS -> Place.GROUPS
        On.MENU, On.BARE -> null
    }

    /** There are groups, and none of them is shown: said by the page, which offers them back. */
    internal val bare get() = groups.isEmpty() && room.every.isNotEmpty()

    fun take(run: KeyOutcome.Run): Boolean {
        touched(run.repeat)
        return when {
            on == On.NOTICE -> {
                fromNotice()
                if (run.action == Action.SELECT) tv.notices.act() else take(run)
                true
            }
            on == On.GROUPS -> inGroups(run)
            on == On.PROGRAMS -> programs.take(run)
            on != On.GRID -> false
            editing != null -> inEditing(run, editing!!)
            else -> inGrid(run)
        }
    }

    private fun inGrid(run: KeyOutcome.Run): Boolean {
        val c = channel
        when (run.action) {
            // What was just taken away can be had back with the first press down (docs/DESIGN.md, Library).
            Action.MOVE_DOWN -> if (run.repeat == 0 && undo()) Unit else up(grid.cursor.down(run.repeat, s[All.Guide.wrap]), 1)
            Action.MOVE_UP -> up(grid.cursor.up(run.repeat, s[All.Guide.wrap]), -1)
            Action.PAGE_DOWN -> up(grid.cursor.rows(grid.viewport.fullRows, s[All.Guide.wrap] && run.repeat == 0), 1)
            Action.PAGE_UP -> up(grid.cursor.rows(-grid.viewport.fullRows, s[All.Guide.wrap] && run.repeat == 0), -1)
            Action.EARLIER, Action.MOVE_LEFT ->
                if (leftOf(grid.cursor.onNow, c, s[All.Guide.left] == FromNow.PAST) == Leftward.GROUPS) toGroups() else aside(grid.cursor.left(run.repeat), -1)
            Action.LATER, Action.MOVE_RIGHT -> aside(grid.cursor.right(run.repeat), 1)
            Action.DAY_BACK -> aside(grid.cursor.days(-1), -1)
            Action.DAY_AHEAD -> aside(grid.cursor.days(1), 1)
            Action.NOW -> toNow()
            Action.GROUP_NEXT -> beside(1)
            Action.GROUP_BEFORE -> beside(-1)
            Action.SELECT -> ok()
            Action.OPTIONS, Action.MENU -> menu()
            Action.BACK -> back()
            Action.RETURN -> if (over) leave() else if (tv.running != Running.NOTHING) tv.open(Page.Watching)
            Action.DETAILS, Action.BANNER -> about()
            Action.FAVORITE -> c?.let { hub.star(it.card()) }
            Action.RECORD -> record()
            Action.REMIND -> remind()
            Action.ELSEWHERE -> c?.let { outside(it, program) }
            Action.VERSIONS -> c?.let { sheet("versions") { VersionsSheet(this, it) } }
            Action.GROUPS_OVER, Action.GROUPS_BESIDE, Action.GUIDE_GROUPS_OVER, Action.GUIDE_GROUPS_BESIDE, Action.CHANNELS_OVER, Action.CHANNELS_BESIDE -> toGroups()
            Action.SCHEDULE_OVER, Action.SCHEDULE_BESIDE -> c?.let(::programs)
            Action.SECTIONS -> menuAside()
            Action.GUIDE_BESIDE, Action.GUIDE_OVER -> Unit // here it is
            else -> return false
        }
        return true
    }

    private fun up(it: Move, dy: Int) {
        if (it == Move.MOVED) moved(sideways = false, dy = dy)
    }

    private fun aside(it: Move, dx: Int) {
        if (it != Move.GUIDE_END || dx > 0) when (it) {
            Move.NO_CATCHUP -> tv.notices.say("${channel?.name ?: "This channel"} has no catch-up")
            Move.ARCHIVE_START -> tv.notices.say("No earlier catch-up for ${channel?.name ?: "this channel"}")
            Move.GUIDE_START -> tv.notices.say("The guide doesn't go back further")
            Move.GUIDE_END -> tv.notices.say("No later listings yet")
            else -> Unit
        }
        moved(sideways = true, dx = dx)
    }

    /** The cursor is somewhere else: that is drawn now, and what is asked of the house about it waits until it rests. */
    private fun moved(sideways: Boolean, dx: Int = 0, dy: Int = 0, key: Boolean = true) {
        if (key) grid.moved(sideways, dx, dy)
        movedAt = SystemClock.uptimeMillis()
        grid.cursor.focus(grid.here)
        again()
        rest(DETAIL_AFTER)
        beside(channel)
        sliding?.cancel()
        sliding = room.scope.launch {
            delay(GridPainter.SLIDES_AFTER + 20)
            cells.again() // a long name goes along now
        }
    }

    fun goToRow(at: Int) {
        grid.cursor.toChannel(at)
        moved(sideways = false)
    }

    fun toNow() {
        grid.cursor.toNow()
        moved(sideways = true)
    }

    private fun rest(after: Long) {
        val c = channel
        val p = program
        if (c != null && p != null) room.known(c.key, p.start)?.let {
            detail = it
            head.again()
            return
        }
        resting?.cancel()
        if (c == null || p == null) return
        resting = room.scope.launch {
            delay(after)
            val answer = room.askDetail(c.key, p.start)
            if (channel?.key == c.key && program?.start == p.start) {
                detail = (answer as? Good)?.value
                // Said where the description would stand; it is asked again when the cursor rests here again, and "About" has Try again.
                unread = (answer as? Failed)?.let { Unread(c.key, p.start, it.say) }
                head.again()
            }
        }
    }

    /** What the list over the picture shows beside a channel without being asked. */
    private fun beside(c: ChannelRow?) {
        if (form == Form.LIST && c != null && s[All.Banner.listPrograms]) programs.show(c, after = PREVIEW_AFTER)
    }

    // ---- ok ----

    /** The guide has no small picture, so what is chosen can't be looked at beside it: it has the whole screen at once, whatever the first OK does otherwise. */
    internal val blind: Boolean get() = !over && !s[All.Guide.window]

    private fun ok() {
        val c = channel ?: return
        val p = program
        val kept = detailHere()?.actions?.any { it.id == "catchup" } == true
        val whole = blind || s[All.Guide.ok] == FirstOk.FULL && !over
        when (okOn(grid.here, c, now(), room.glass, kept)) {
            Ok.WATCH -> {
                deeds.watch(c, group.id, whole, p)
                chosen()
            }
            Ok.FULL -> full()
            Ok.REPLAY -> {
                deeds.replay(c, p!!, whole)
                chosen()
            }
            Ok.COMING -> sheet("coming") { ComingSheet(this, c, p!!) }
            Ok.ABOUT -> about()
            Ok.NOTHING -> if (grid.here.kind == CellKind.GAP) tv.notices.say("No listings for this time")
        }
    }

    /** Something was chosen over the picture: the list goes, unless somebody wants it to stay. */
    internal fun chosen() {
        if (over && !s[if (form == Form.LIST) All.Banner.listStays else All.Guide.stayOver]) leave()
    }

    private class Unread(val channel: String, val start: Long, val why: String)

    private var unread: Unread? = null

    /** Why what the house says about the program somebody is on did not come. */
    fun unreadHere(): String = unread?.takeIf { it.channel == channel?.key && it.start == program?.start }?.why.orEmpty()

    /** What the house says about the program somebody is on, when it has said it already. */
    fun detailHere(): ProgramDetail? = detail?.takeIf { it.channel.key == channel?.key && it.program.s == program?.start }

    private fun menu() {
        val g = group // the one the menu is opened on, also when the guide reads it anew while the menu stands
        val c = channel ?: return sheet("menu") { GroupMenu(this, g) }
        sheet("menu") { GuideMenu(this, c, program) }
    }

    private fun about() {
        val c = channel ?: return
        val p = program ?: return tv.notices.say(if (c.shut && room.glass?.channel != c.key) "${c.name} is locked. Press OK to enter the PIN." else "No program information available")
        sheet("about") { ProgramSheet(this, c, p) }
    }

    /** What is on, or whatever program somebody is on: as the record key does everywhere. */
    private fun record() {
        val c = channel ?: return
        val p = program
        // What is over is fetched from the archive of its channel, as long as that has it.
        if (p != null && p.stop <= now() && room.grownUp && keeps(c, p, detailHere())) tv.keeping.record(c.key, p.start, p.stop, p.title) else tv.keeping.press(c.card(), p?.wire())
    }

    private fun remind() {
        val c = channel ?: return
        val p = program ?: return
        val id = Marks.key(c.key, p.start)
        val told = tv.keeping.isTold(id)
        if (!told && p.start <= now()) tv.notices.say("${p.title} has already started.") else Acts(tv, room.hub).remind(id, c.key, p.title, p.start, !told)
    }

    // ---- back ----

    /** One thing at a time: a tick mode, the groups, another time, and then the picture. */
    fun back() {
        when {
            on == On.BARE -> if (over) leave() else tv.back()
            carries != null -> carries = null.also { column.again() }
            on == On.PROGRAMS -> fromPrograms()
            // With nothing in the group there is no grid to go back to from the groups, and Back leads on from the guide.
            on != On.GRID && !(on == On.GROUPS && empty != null && ahead == null) -> toGrid()
            editing != null -> {
                val carried = (editing as? Ordering)?.takeIf { it.carries } ?: return done()
                grid.cursor.toChannel(carried.putsBack(grid.cursor.channel))
                moved(sideways = false)
            }
            !grid.cursor.onNow && s[All.Guide.backToNow] -> toNow()
            over -> leave()
            else -> tv.back()
        }
    }

    // ---- groups ----

    /** The groups as they are now. One that somebody is on keeps its place under them when others come or go. */
    fun groups(now: List<Scope>) {
        if (now == groups) return standsBare()
        val at = groups.getOrNull(roll.index)?.id
        val had = groups.any { it.id == group.id }
        groups = now
        roll.size(now.size, roll.full)
        val there = now.indexOfFirst { it.id == at }
        if (there >= 0 && there != roll.index) roll.shift(there - roll.index)
        now.firstOrNull { it.id == group.id }?.let { if (it != group) group = it }
        column.again()
        head.again()
        // The group that is shown was hidden or deleted: its name over no rows, with the ring on another, says two things.
        if (had && now.none { it.id == group.id }) now.getOrNull(roll.index)?.let(::choose)
        standsBare()
    }

    /** Into the bare state when the last group goes, and out of it, onto the first of them, when one comes back. */
    private fun standsBare() {
        if (bare) {
            if (on == On.BARE || on == On.MENU || editing != null) return
            preview?.cancel()
            carries = null
            on = On.BARE
        } else if (on == On.BARE) {
            val to = groups.firstOrNull() ?: return
            on = On.GRID
            if (groups.none { it.id == group.id }) choose(to)
            ringLeaves()
        } else return
        again()
    }

    /** The ring is on another group than the one that is shown, which follows in a moment. */
    private val ahead: Scope? get() = groups.getOrNull(roll.index)?.takeIf { on == On.GROUPS && it.id != group.id }

    private fun toGroups() {
        if (editing != null) return
        on = On.GROUPS
        roll.open(groups.indexOfFirst { it.id == group.id })
        again()
        column.again()
    }

    /** Opens the channel's programs beside it. */
    override fun programs(c: ChannelRow) {
        toGrid()
        programs.show(c, after = 0)
        on = On.PROGRAMS
        again()
    }

    /** From the programs back to the channel they are of. */
    internal fun fromPrograms() {
        if (!(form == Form.LIST && s[All.Banner.listPrograms])) programs.gone()
        toGrid()
    }

    /** What is on is on already: the picture alone. */
    internal fun full() = if (over) leave() else tv.open(Page.Watching)

    internal fun toGrid() {
        if (empty != null) ahead?.let(::choose) // what is shown has no row to go to
        preview?.cancel()
        carries = null
        on = if (bare) On.BARE else On.GRID
        ringLeaves()
        again()
    }

    internal fun menuAside() {
        on = On.MENU
        again()
    }

    /** What the list opens with, where a key has been given that. */
    fun begin(with: On) {
        when (with) {
            On.GROUPS -> toGroups()
            On.PROGRAMS -> grid.channel?.let(::programs) ?: room.glass?.let { programs(ChannelRow(it.channel, hub.tuner.state.value.card?.title.orEmpty())) }
            else -> Unit
        }
    }

    /** From the menu at the side back to the groups beside it. */
    fun fromMenu() {
        if (on != On.MENU) return
        touched()
        on = if (bare) On.BARE else On.GROUPS
        column.again()
    }

    private fun inGroups(run: KeyOutcome.Run): Boolean {
        // In a column that says why it is empty, OK is its "Try again".
        if (run.action == Action.SELECT && room.noGroups != null) return true.also { room.asksGroups() }
        val around = s[All.Guide.wrap] && run.repeat == 0
        val here = groups.getOrNull(roll.index)
        if (carries != null && carry(run)) return true
        when (run.action) {
            Action.MOVE_DOWN -> if (run.repeat == 0 && undo()) Unit else rolled(roll.move(strideOf(run.repeat), around))
            Action.MOVE_UP -> rolled(roll.move(-strideOf(run.repeat), around))
            Action.PAGE_DOWN -> rolled(roll.move(roll.full, around))
            Action.PAGE_UP -> rolled(roll.move(-roll.full, around))
            Action.FIRST -> rolled(roll.move(-roll.count))
            Action.SELECT, Action.MOVE_RIGHT, Action.LATER -> {
                here?.let(::choose)
                toGrid()
            }
            Action.SECTIONS, Action.MOVE_LEFT, Action.EARLIER -> menuAside()
            Action.OPTIONS, Action.MENU -> here?.let { sheet("menu") { GroupMenu(this, it) } }
            Action.BACK -> back()
            Action.GROUPS_OVER, Action.GROUPS_BESIDE -> toGrid()
            Action.GUIDE_BESIDE -> toGrid()
            else -> return false
        }
        return true
    }

    private fun rolled(moved: Boolean) {
        if (!moved) return
        column.again()
        preview?.cancel()
        preview = room.scope.launch {
            delay(PREVIEW_AFTER)
            groups.getOrNull(roll.index)?.let(::choose)
        }
    }

    /** The grid shows this group from now on, at the channel somebody was on in it, or at the one that is on. */
    fun choose(to: Scope) {
        preview?.cancel()
        if (to.id == group.id) return
        channel?.let { spots[group.id] = it.key }
        room.keep(group.id)
        open(to.id, spots[to.id] ?: hub.tuner.state.value.let { s -> s.card?.takeIf { it.kind == "channel" } ?: s.last }?.key)
    }

    private fun beside(by: Int) {
        if (groups.isEmpty()) return
        val at = groups.indexOfFirst { it.id == group.id }
        choose(groups[Math.floorMod(at + by, groups.size)])
    }

    fun carry(id: String) {
        carries = id
        on = On.GROUPS
        roll.to(groups.indexOfFirst { it.id == id })
        column.again()
    }

    /** While a group is carried the arrows take it with them. Every step is kept at once. */
    private fun carry(run: KeyOutcome.Run): Boolean {
        val to = when (run.action) {
            Action.MOVE_UP -> roll.index - 1
            Action.MOVE_DOWN -> roll.index + 1
            Action.PAGE_UP -> roll.index - roll.full
            Action.PAGE_DOWN -> roll.index + roll.full
            Action.SECTIONS, Action.MOVE_LEFT, Action.FIRST -> 0
            Action.MOVE_RIGHT -> groups.lastIndex
            Action.SELECT -> {
                carries = null
                column.again()
                return true
            }
            else -> return false
        }.coerceIn(0, groups.lastIndex)
        val id = carries ?: return false
        val order = room.every.map { it.id }.toMutableList()
        // Its new neighbor is one that can be seen; those that are left out here keep their places between the others.
        val beyond = groups[to].id
        if (beyond == id) return true
        val down = to > roll.index
        order.remove(id)
        order.add(order.indexOf(beyond) + if (down) 1 else 0, id)
        tv.settings.choose(All.Channels.groups, order)
        groups(room.groups)
        roll.to(groups.indexOfFirst { it.id == id })
        column.again()
        return true
    }

    // ---- undo ----

    /** The first press down after something was taken away goes to Undo; the next one goes on. */
    private fun undo(): Boolean = tv.notices.offers().also { if (it) on = On.NOTICE }

    fun fromNotice() {
        if (on != On.NOTICE) return
        tv.notices.lets()
        toGrid()
    }

    // ---- going somewhere ----

    /** A number was typed: to its row in this group, or in the first of the others that has it. */
    private fun toCard(card: Card) = goTo(card.key, null)

    override fun goTo(key: String, at: Long?) {
        if (form == Form.LIST && at != null) { // an hour is in the guide
            room.goal = key to at
            return tv.open(Page.Guide)
        }
        toGrid()
        finding?.cancel()
        finding = room.scope.launch {
            for (id in listOf(group.id, "mine", "all").distinct()) {
                val row = (if (id == group.id) grid.listings.indexOfKey(key, grid.cursor.channel).takeIf { it >= 0 } else null) ?: room.indexOf(id, key) ?: continue
                open(id, key)
                grid.found(key, row)
                if (at != null) {
                    grid.cursor.jump(at)
                    grid.moved(sideways = true, pressed = false)
                }
                moved(sideways = at != null, key = false)
                return@launch
            }
            tv.notices.say("That channel isn't in your guide", Notices.Kind.WARN)
        }
    }

    // ---- going through many ----

    /** Begins a mode over the whole of a list, all of which has to be here for that, in the order it is shown in. */
    private fun through(id: String, all: Boolean = false, favs: Boolean = true, make: (GuidePage, WholeList) -> Editing?) {
        room.scope.launch {
            val from = copyFrom(now())
            when (val it = hub.client.guideSync(id, from, 8, room.sortOf(id), all = all, favs = if (favs) room.favsOf(id) else "")) {
                is Good -> {
                    val sync = it.value ?: return@launch
                    val page = pageOf(sync)
                    val list = WholeList(page, sync.from, sync.to)
                    val mode = make(page, list) ?: return@launch
                    // A mode over no channels has no row for the ring, and nothing in it to do.
                    if (mode.list.total == 0) return@launch tv.notices.say("There are no channels here to edit.")
                    val key = channel?.key
                    (grid.listings as? GuideStore)?.onChange = null
                    grid.show(list, key = key?.takeIf { list.indexOfKey(it, 0) >= 0 })
                    editing = mode
                    if (mode is Ordering && mode.begins) mode.turn(grid.cursor.channel, grid.viewport.fullRows)
                    on = On.GRID
                    moved(sideways = false, key = false)
                }
                is Failed -> tv.notices.say(if (it.code == "too_large") "${group.name} has too many channels to edit at once. Choose a smaller group." else it.say, Notices.Kind.WARN)
            }
        }
    }

    fun tickFavorites() = through(group.id) { _, list ->
        Ticking("Favorites", list, { it.favorite }, room.scope, { all, on -> all.all { told(hub.client.favorite(it.key, on)) } }, {
            val order = (hub.client.library() as? Good)?.value?.favorites?.map { it.key }
            if (order == null) ::orderUnknown else suspend { told(hub.client.orderFavorites(order)).let { } }
        }) { hub.did("favorites") }
    }

    /** All of them at once, from the menu. It is told to the house as every tick is, and can be taken back. */
    internal fun ticksMany(mode: Ticking, how: Ticks.() -> Unit) {
        val before = mode.many(how)
        again()
        val n = mode.count
        tv.notices.undo(if (n == 0) "Nothing is selected." else "$n of ${mode.list.total} selected.", back = {
            mode.back(before)
            again()
        }, gone = {}, about = listOf("favorites", "hidden", "lists"))
    }

    /** With what is hidden already, so that it can be brought back; but not with what is left out because nobody here speaks its language. */
    fun tickShown() {
        room.scope.launch {
            val hidden = when (val it = hub.client.hiddenThings()) {
                is Good -> it.value.channels.map { c -> c.key }.toSet()
                is Failed -> return@launch tv.notices.say(it.say, Notices.Kind.WARN)
            }
            // Without it only what is hidden would stand there, as if the group had nothing else.
            val seen = when (val it = hub.client.guideSync(group.id, copyFrom(now()), 1)) {
                is Good -> it.value?.channels?.map { c -> c.key }?.toSet().orEmpty()
                is Failed -> return@launch tv.notices.say(it.say, Notices.Kind.WARN)
            }
            through(group.id, all = true) { page, _ ->
                val rows = page.channels.indices.filter { i -> page.channels[i].key.let { it in hidden || it in seen } }
                val part = page.copy(channels = rows.map { page.channels[it] }, rows = rows.map { page.rows[it] }, total = rows.size)
                val from = copyFrom(now())
                Ticking("Visible channels", WholeList(part, from, from + DAY / 3), { it.key !in hidden }, room.scope, { all, on -> told(hub.client.hidden(all.map { it.key }, !on)) }) { hub.did("hidden") }
            }
        }
    }

    /** Which channels of this group are in a list of one's own. */
    fun tickList(list: Scope) {
        through(group.id) { _, all ->
            Ticking(list.name, all, { it.key in list.keys }, room.scope, { some, on ->
                val these = some.map { it.key }
                told(hub.client.editList(list.id) { it - these.toSet() + if (on) these else emptyList() })
            }, {
                val had = (room.askLists() as? Good)?.value?.firstOrNull { it.id.removePrefix(OWN_LIST) == list.id.removePrefix(OWN_LIST) }?.keys
                if (had == null) ::orderUnknown else suspend { told(hub.client.editList(list.id) { reordered(it, had) }).let { } }
            }) { hub.did("lists") }
        }
    }

    /** Ticks for whatever is to be done with many: lock, hide, put into a group, move their programs. */
    fun mark() = through(group.id) { _, list -> Marking("Edit channels in ${group.name}", list) }

    /** What was to be done with those that were ticked is done. */
    internal fun marked() {
        if (editing is Marking) done()
    }

    /**
     * Any list in an order made by hand. Favorites and lists of one's own have no other; the rest is sorted like that from the first channel on that was put down, on every screen of whoever did it.
     * [carry]: with the channel somebody is on picked up already.
     */
    fun order(carry: Boolean) {
        val g = group
        through(g.id, favs = false) { _, list ->
            Ordering(if (g.id == "fav") "Order of favorites" else "Order of ${g.name}", list, carry) { keys ->
                room.scope.launch {
                    when {
                        g.id == "fav" -> told(hub.client.orderFavorites(keys))
                        g.id.startsWith(OWN_LIST) -> told(hub.client.editList(g.id) { reordered(it, keys) })
                        else -> if (told(hub.client.sortScope(g.id, ScopeChoice(sort = "hand", keys = keys)))) tv.settings.choose(All.Channels.order, Order.HAND, g.id)
                    }
                    hub.did(if (g.id == "fav") "favorites" else "lists")
                }
            }
        }
    }

    /** While a row is carried the digits are a place in the list, and no channel to go to. */
    private val digits: (KeyEvent) -> Boolean = digits@{ e ->
        val mode = (editing as? Ordering)?.takeIf { it.carries && on == On.GRID && !tv.sheets.any } ?: return@digits false
        val d = when (val code = e.keyCode) { in KeyEvent.KEYCODE_0..KeyEvent.KEYCODE_9 -> code - KeyEvent.KEYCODE_0; in KeyEvent.KEYCODE_NUMPAD_0..KeyEvent.KEYCODE_NUMPAD_9 -> code - KeyEvent.KEYCODE_NUMPAD_0; else -> return@digits false }
        if (e.action == KeyEvent.ACTION_DOWN && e.repeatCount == 0) {
            touched()
            carryTo(mode, mode.hand!!.digit(d))
            again()
        }
        true
    }

    private fun carryTo(mode: Ordering, at: Int) {
        grid.cursor.toChannel(mode.list.move(grid.cursor.channel, at))
        moved(sideways = false)
    }

    private var heldSince = 0L

    /** What Undo says where the order could not be read before the change: ticks alone put them back at the end, which is not where they were. */
    private suspend fun orderUnknown() = tv.notices.say("Your server didn't say what order they were in, so the order was not put back.", Notices.Kind.WARN)

    private fun told(it: tallylamp.core.house.Answer<*>): Boolean = when (it) {
        is Good -> true
        is Failed -> false.also { _ -> tv.notices.say(it.say, Notices.Kind.WARN) }
    }

    private fun inEditing(run: KeyOutcome.Run, mode: Editing): Boolean {
        val c = channel
        val hand = (mode as? Ordering)?.hand
        val at = SystemClock.uptimeMillis()
        if (run.repeat == 0) heldSince = at
        fun carry(to: (Hand) -> Int) = carryTo(mode as Ordering, to(hand!!))
        val ticks = mode as? Ticks
        when (run.action) {
            Action.MOVE_DOWN -> if (hand != null) carry { it.move(1, at - heldSince) } else if (run.repeat == 0 && undo()) Unit else up(grid.cursor.down(run.repeat, true), 1)
            Action.MOVE_UP -> if (hand != null) carry { it.move(-1, at - heldSince) } else up(grid.cursor.up(run.repeat, true), -1)
            Action.PAGE_DOWN -> if (hand != null) carry { it.pages(1) } else up(grid.cursor.rows(grid.viewport.fullRows), 1)
            Action.PAGE_UP -> if (hand != null) carry { it.pages(-1) } else up(grid.cursor.rows(-grid.viewport.fullRows), -1)
            // They go through the hours as they always do. From now there is nothing further back here: the groups are not to be had while somebody goes through one of them.
            Action.EARLIER, Action.MOVE_LEFT, Action.DAY_BACK -> if (hand != null) carry { it.to(0) } else if (!grid.cursor.onNow) aside(grid.cursor.left(run.repeat), -1)
            Action.LATER, Action.MOVE_RIGHT, Action.DAY_AHEAD -> if (hand != null) carry { it.to(mode.list.total - 1) } else aside(grid.cursor.right(run.repeat), 1)
            Action.SELECT, Action.FAVORITE -> if (mode is Ordering) mode.turn(grid.cursor.channel, grid.viewport.fullRows) else c?.let { ticks?.turn(it) }
            Action.BACK -> back()
            Action.OPTIONS, Action.MENU -> when (mode) {
                is Marking -> sheet("many") { ManySheet(this, mode) }
                is Ticking -> sheet("ticks") { TicksSheet(this, mode) }
                is Ordering -> Unit
            }
            else -> return false
        }
        again()
        return true
    }

    /** The mode is over, and the guide is as the house has it now. */
    private fun done() {
        val mode = editing ?: return
        when (mode) {
            is Ticking -> mode.done()
            is Marking -> Unit
            is Ordering -> mode.done()
        }
        val key = channel?.key
        editing = null
        open(group.id, key)
    }

    override fun inGuide(does: GuideDesk.() -> Unit) {
        if (form != Form.LIST) return does()
        room.next = does
        tv.open(Page.Guide)
    }

    internal companion object {
        /** The one that is on the screen, for the tests. */
        var now: GuideDesk? = null
            private set

        /** Whoever is back within this has not left. */
        const val BACK_WITHIN = 60_000L
        const val DETAIL_AFTER = 150L
        const val PREVIEW_AFTER = 250L
    }
}
