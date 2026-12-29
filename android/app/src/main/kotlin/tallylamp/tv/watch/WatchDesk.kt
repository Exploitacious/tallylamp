package tallylamp.tv.watch

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlin.math.roundToInt
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import tallylamp.core.browse.Marked
import tallylamp.core.keep.Cover
import tallylamp.core.keep.Span
import tallylamp.core.keep.cancelOf
import tallylamp.core.keep.covers
import tallylamp.core.locks.shut
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseEvent
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.keys.bent
import tallylamp.core.keys.fullScreenOwn
import tallylamp.core.pages.Page
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.settings.MenuButton
import tallylamp.core.tune.Phase
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.After
import tallylamp.core.watch.BarRow
import tallylamp.core.watch.COUNTS
import tallylamp.core.watch.Over
import tallylamp.core.watch.Run
import tallylamp.core.watch.STRAY
import tallylamp.core.watch.Shows
import tallylamp.core.watch.SleepAt
import tallylamp.core.watch.Sleeping
import tallylamp.core.watch.Things
import tallylamp.core.watch.TimeLine
import tallylamp.core.watch.Way
import tallylamp.core.watch.afterOf
import tallylamp.core.watch.buttonsOf
import tallylamp.core.watch.carried
import tallylamp.core.watch.recentsOf
import tallylamp.core.watch.sleeping
import tallylamp.core.wire.Card
import tallylamp.core.wire.Command
import tallylamp.core.wire.CopyLine
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say
import tallylamp.tv.box.SHUT
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.guide.ListAt
import tallylamp.tv.kit.Icon

/** What can be pressed beside Play. For a channel, and then for a film. */
enum class PlayKey(val icon: Icon) {
    LIVE(Icon.TV), PLAY(Icon.PLAY), BACK(Icon.BACK_10), AHEAD(Icon.AHEAD_30), RESTART(Icon.RESTART), RECORD(Icon.RECORD),
    EPISODES(Icon.SHOWS), PREVIOUS(Icon.PREV), NEXT(Icon.NEXT), SUBTITLES(Icon.CAPTIONS), SOUND(Icon.AUDIO), SPEED(Icon.SPEED), PICTURE(Icon.SHAPE), VERSION(Icon.QUALITY), ABOUT(Icon.INFO), TV(Icon.TV),
}

/** One tile of the row of recent channels. */
sealed interface RecentTile {
    data object Guide : RecentTile
    data object History : RecentTile
    data class Of(val card: Card) : RecentTile
}

/**
 * Everything somebody does over the full picture: what lies over it, what each key means there, and what goes on by itself (the sleep timer, the next episode). There is one for as long as the
 * process lives, because a timer runs on while somebody is in the guide. Main thread.
 *
 * The page draws what stands here and has no state of its own.
 */
@Stable
class WatchDesk(private val tv: Tv) {
    /** What lies over the picture. */
    var over by mutableStateOf(Over())
        private set

    /** A channel somebody looks at in the banner while the present one plays on. */
    var looks by mutableStateOf<Card?>(null)
        private set

    /** Where a key that is held has taken the place, while the picture still is where it was. */
    var runs by mutableStateOf<Double?>(null)
        private set

    /** Why it goes no further in that direction, in a sentence. */
    var limit by mutableStateOf("")
        private set

    /** The channel list over the picture, and at what it is open. */
    var list by mutableStateOf<ListAt?>(null)
        private set

    /** What comes after what is on. */
    var after by mutableStateOf<After>(After.Nothing)
        private set

    /** From 0 to 1, how much of the time is over after which the next episode begins. */
    var counted by mutableFloatStateOf(0f)
        private set

    var sleep by mutableStateOf<SleepAt>(SleepAt.Never)
        private set

    /** What the timer is about to do, in its last minute. */
    var dozes by mutableStateOf<Sleeping?>(null)
        private set

    /** What the timer has stopped, for as long as nothing else is on. */
    var slept by mutableStateOf<Card?>(null)
        private set

    /** What programs are about, by channel and beginning; empty where nobody has written anything. */
    private val plots = mutableStateMapOf<String, String>()

    /** What is on now on channels that are not in the list the arrows go through. */
    private val fresh = mutableStateMapOf<String, Card>()

    private val feeds = mutableStateMapOf<String, List<CopyLine>>()

    private val scope get() = tv.scope
    private val settings get() = tv.settings.now
    private val hub: Hub? get() = tv.hub.value
    private val tuner get() = hub?.tuner
    private val state: TunerState get() = tuner?.state?.value ?: TunerState()

    /**
     * Something of its own fills the screen, with its own buttons: nothing is on, it does not come, or somebody is asked. No bar and no banner is drawn over that, so none is open either: one that nobody sees would have the arrows.
     */
    private val bare: Boolean get() = state.let { it.card == null || it.trouble != null || it.question != null }

    /** The house's own clock is what its deadlines go by. In seconds, ahead of the box's. */
    private var ahead = 0L
    val houseNow: Double get() = System.currentTimeMillis() / 1000.0 + ahead

    private var leaving: Job? = null
    private var committing: Job? = null
    private var counting: Job? = null
    private var dozing: Job? = null
    private var held: Run? = null

    /** Left and Right skip as the keys that opened the line do, and by the steps of the line when somebody went up to it. */
    private var byLine = false
    private var refused: String? = null

    private var shownKey: String? = null
    private var shownProgram = 0L
    private var promptId: String? = null
    private var crowded = ""
    private var aheadOf = ""

    /** Since when something is on the screen that OK would answer. */
    private var offeredAt = 0L
    private var dozesAt = 0L

    init {
        scope.launch {
            tv.hub.collectLatest { hub ->
                over = Over()
                plots.clear()
                fresh.clear()
                feeds.clear()
                if (hub == null) return@collectLatest
                launch { hub.tuner.state.collect(::sees) }
                // A tile or a button that is turned off while the bar is up takes its place with it, and the ring goes to what stays.
                launch {
                    tv.settings.state.collect {
                        if (over.shows != Shows.BAR) return@collect
                        over = over.settled(rows(state))
                        rings(state)
                    }
                }
                launch { hub.catalogue.marks.all.collect { said = it } }
                launch {
                    hub.changed.collect {
                        if (it != "all" && it != SHUT) return@collect
                        fresh.clear() // what was on a channel that is locked by now is nobody's business
                        plots.clear()
                        looks = looks?.shut()
                        slept = slept?.shut()
                    }
                }
                launch {
                    hub.link.events.collect {
                        if (it is HouseEvent.Greeting) ahead = it.hello.now - System.currentTimeMillis() / 1000
                        if (it is HouseEvent.Told) told(it.command)
                    }
                }
                launch { hub.boot.first { it?.profile != null }?.let { ahead = it.now - System.currentTimeMillis() / 1000 } }
            }
        }
    }

    /** The copies or feeds there are of what is on. A session for one that somebody has picked names that one alone, so what was known before is kept. */
    fun versions(s: TunerState): List<CopyLine> {
        val now = s.session?.variants.orEmpty()
        return if (now.size > 1) now else feeds[s.session?.key]?.takeIf { it.size > 1 } ?: now
    }

    /** The app may have come back on a feed that was picked yesterday, with nothing known of the others. */
    private fun askFeeds(s: TunerState) {
        val it = s.session ?: return
        if (it.variants.size > 1) feeds[it.key] = it.variants
        else if (it.key !in feeds && it.kind == "channel" && !s.target?.source.isNullOrEmpty()) {
            feeds[it.key] = it.variants
            scope.launch {
                // Not heard of: it is asked again in a moment, and not taken for a channel with one feed.
                val d = (hub?.client?.channel(it.key) as? Good)?.value ?: return@launch delay(5000).also { _ -> feeds.remove(it.key) }
                feeds[it.key] = d.channel.variants.map { v -> CopyLine(v.source, v.label, d.measured[v.source].orEmpty(), v.rawName) }
            }
        }
    }

    // ---- what is on has changed ----

    private fun sees(s: TunerState) {
        val card = s.passing ?: s.card
        if (card?.key != shownKey) {
            shownKey = card?.key
            looks = null
            shownProgram = 0
            limit = ""
            stopRun()
            if (card == null) {
                over = Over()
                closesAboutWhatWasOn()
            } else {
                slept = null
                if (settings[All.Banner.onChange]) banner()
            }
        }
        val program = s.program?.takeIf { s.passing == null }?.s ?: 0
        if (program != 0L && program != shownProgram) {
            // The first one belongs to the channel that has just come on.
            if (shownProgram != 0L && settings[All.Banner.onProgram]) banner()
            shownProgram = program
        }
        askFeeds(s)
        // The disk is nearly full, so less of a channel stays than somebody has chosen. The house says it once.
        s.place.live?.room?.takeIf { it.isNotEmpty() && it != crowded }?.let {
            crowded = it
            tv.notices.say(it)
        }
        // Once the picture is there the line is free for what the next presses will want to know.
        if (s.phase == Phase.PLAYING && s.passing == null && program != 0L && "${card?.key}@$program" != aheadOf) {
            aheadOf = "${card?.key}@$program"
            neighbours(s)
        }
        val stands = s.question != null || s.trouble != null
        if (stands && over.shows != Shows.NOTHING) over = Over()
        if (s.prompt?.id != promptId) {
            promptId = s.prompt?.id
            tv.corner.comes()
        }
        comes(afterOf(s, hub?.prefs?.autoNext == true && sleep !is SleepAt.End, refused))
        if (over.shows == Shows.BAR) over = over.settled(rows(s)).let { now ->
            // The row changes when a channel comes or counts. What is under the ring stays under it: somebody is about to press it.
            val to = if (now.row == BarRow.RECENTS) recents(s).indexOfFirst { nameOf(it) == ringed } else -1
            if (to >= 0 && to != now.at()) now.bar(BarRow.RECENTS, to) else now
        }
        rings(s)
    }

    /** The recent channel that has the ring. */
    private var ringed: String? = null
    private fun nameOf(it: RecentTile?) = (it as? RecentTile.Of)?.card?.key ?: it?.toString()
    private fun rings(s: TunerState) {
        ringed = if (over.shows == Shows.BAR && over.row == BarRow.RECENTS) nameOf(recents(s).getOrNull(over.at())) else null
    }

    /** What the banner says about a program that is only a line in the list is fetched ahead for the channels one press away. */
    private fun neighbours(s: TunerState) {
        val key = s.card?.key ?: return
        s.program?.let { askPlot(key, it.s) }
        for (by in listOf(1, -1)) hub?.lineup?.value?.beside(key, by)?.let { c -> c.on?.let { askPlot(c.key, it.start) } }
    }

    /** Null: nobody has asked yet, or the answer is on its way. */
    fun plot(channel: String, start: Long): String? = plots["$channel@$start"]

    fun askPlot(channel: String, start: Long) {
        val name = "$channel@$start"
        val hub = hub ?: return
        if (start == 0L || name in plots) return
        scope.launch {
            when (val it = hub.client.program(channel, start)) {
                is Good -> plots[name] = it.value.desc
                is Failed.Refused -> plots[name] = "" // there is none; asking again would bring nothing else
                is Failed -> Unit // it is asked for again with the next banner
            }
        }
    }

    /** A channel as it is now, with what is on it. What an old tile says about that may be hours old, so it is left out until the house has said it anew. */
    fun now(card: Card, now: Long): Card {
        hub?.lineup?.value?.get(card.key)?.let { return it }
        fresh[card.key]?.let { if ((it.on?.stop ?: Long.MAX_VALUE) > now) return it }
        return if ((card.on?.stop ?: 0) > now) card else card.copy(on = null)
    }

    private fun refresh() {
        val hub = hub ?: return
        val now = System.currentTimeMillis() / 1000
        for (c in recentsOf(state).take(settings[All.Banner.recents])) {
            if (now(c, now).on != null) continue
            scope.launch { (hub.client.channel(c.key) as? Good)?.let { fresh[c.key] = it.value.card } }
        }
    }

    // ---- what lies over the picture comes and goes ----

    private fun banner(asked: Boolean = false) {
        if (bare) return
        over = over.banner(asked)
        stays()
    }

    fun bar(row: BarRow, at: Int? = null) {
        if (bare) return
        val rows = rows(state)
        if (row == BarRow.RECENTS || over.shows != Shows.BAR) refresh()
        over = over.bar(row, at ?: rows[row]?.first ?: 0).settled(rows)
        rings(state)
        stays()
    }

    fun gone() {
        leaving?.cancel()
        over = Over()
        looks = null
        limit = ""
        byLine = false
    }

    /** Whoever leaves the page finds the picture alone when they come back. */
    internal fun leaves() {
        gone()
        list = null
    }

    /** From the last key on it stays for as long as was chosen. The banner of a channel that is on its way waits for it. */
    private fun stays(seconds: Int? = null) {
        leaving?.cancel()
        if (over.shows == Shows.NOTHING) return
        leaving = scope.launch {
            val tuner = tuner ?: return@launch
            val bar = over.shows == Shows.BAR
            if (!bar) tuner.state.first { it.tuning == null && it.passing == null }
            val s = seconds ?: settings[if (bar) All.Banner.panel else All.Banner.seconds]
            if (s == 0) return@launch
            // A sheet that was opened from the bar leads back to it, and what it gave way to gets its time anew when that is closed: it does not leave under the finger that closed it.
            fun held() = tv.sheets.any || tv.corner.entered || over.carries != null
            while (true) {
                delay(s * 1000L)
                if (!held()) break
                while (held()) delay(500)
            }
            gone()
        }
    }

    /** A sheet of ours over the picture. The bar is not drawn meanwhile, and is there again, where it was, when the sheet is closed. */
    internal fun sheet(of: WatchSheet) {
        if (state.card == null && of !in OF_THE_SCREEN) return // there would be a sheet about nothing, with nothing in it to press
        tv.sheets.show("watch/${of.name}", closed = { stays() }) { WatchSheetOf(of) }
    }

    fun closeList() {
        list = null
    }

    /** Nothing is on: a sheet about what was has nothing left to be about, and one that draws nothing for that reason would still hold the keys. */
    private fun closesAboutWhatWasOn() {
        val open = tv.sheets.all.map { it.id }
        val about = WatchSheet.entries.filter { it !in OF_THE_SCREEN }.map { "watch/${it.name}" }.toMutableSet()
        // What was opened from the sheet of its subtitles goes with that. The same ones can be opened from a title's page, and stay there.
        if ("watch/${WatchSheet.SUBTITLES.name}" in open) about += listOf("words/one", "words/find", "words/lang", tallylamp.tv.words.WordsDesk.FROM_FILE)
        for (id in open) if (id in about) tv.sheets.close(id)
    }

    // ---- keys ----

    /** Where the keys are. A film, a recording and a program from the past are led by the keys of the bar also while it is not there: their arrows skip, and are held to run. */
    fun place(s: TunerState): Place = if (over.shows == Shows.BAR || skips(s)) Place.PANEL else Place.WATCHING

    private fun past(s: TunerState) = s.place.live?.let { it.ends > 0 } == true
    private fun skips(s: TunerState) = tv.running == Running.TITLE || past(s)
    private fun stray(since: Long) = BoxClock.now - since < STRAY

    /** What a key means here. False: nothing of its own, so it does what it does everywhere. */
    fun takes(key: KeyOutcome.Run): Boolean {
        val s = state
        // The bar may have left in the moment between a press and what is made of it. Then the key means what it means over the picture alone.
        val run = if (place(s) == Place.PANEL) key else key.copy(action = settings.keys.action(Place.WATCHING, key.key, key.press) ?: key.action)
        val press = run.press == Press.SHORT && run.repeat == 0
        val alone = over.shows != Shows.BAR
        if (press && alone && run.key == Key.OK) {
            if (dozes != null && !stray(dozesAt)) return true.also { sleepsIn(30) }
            if (after is After.Offer && !stray(offeredAt)) return true.also { tuner?.next(taken = true) }
        }
        val own = if (place(s) == Place.PANEL && alone) fullScreenOwn(settings.keys, run.key, run.press) else null
        // What the picture itself does not do with it is done as everywhere.
        if (own != null) return watching(own, run.copy(action = own), s) || tv.keys.does(own, run.repeat)
        return if (place(s) == Place.PANEL) panel(run, s) else watching(bent(run.action, run.key, run.press, tv.running, past(s), settings), run, s)
    }

    private fun panel(run: KeyOutcome.Run, s: TunerState): Boolean {
        val hidden = over.shows != Shows.BAR
        val title = tv.running == Running.TITLE
        when (run.action) {
            Action.MOVE_LEFT, Action.MOVE_RIGHT -> {
                val by = if (run.action == Action.MOVE_RIGHT) 1 else -1
                when {
                    hidden && settings[All.Remote.sides] || !hidden && over.row == BarRow.TIME -> seek(by, run.repeat, s)
                    hidden -> if (by < 0) list = ListAt() else tuner?.previousChannel()
                    over.carries != null -> carry(by)
                    else -> move(if (by > 0) Way.RIGHT else Way.LEFT, s)
                }
            }
            Action.MOVE_UP, Action.MOVE_DOWN -> {
                val up = run.action == Action.MOVE_UP
                when {
                    !hidden -> if (up || over.row != BarRow.entries.last { it in rows(s) } || run.repeat > 0 || !(tv.corner.enters() || tv.pictures.enters())) move(if (up) Way.UP else Way.DOWN, s)
                    settings[All.Remote.upDown] -> seek(if (up) 1 else -1, run.repeat, s)
                    title -> bar(BarRow.PLAY)
                    else -> return watching(if (up) Action.CHANNEL_UP else Action.CHANNEL_DOWN, run, s)
                }
            }
            Action.SELECT -> if (hidden) bar(BarRow.PLAY) else press(s)
            Action.OPTIONS -> if (hidden) bar(BarRow.BUTTONS) else hold(s)
            Action.BACK -> when {
                over.carries != null -> over = over.copy(carries = null)
                !hidden -> gone()
                else -> back(s)
            }
            Action.MENU -> if (!hidden && over.row == BarRow.BUTTONS) gone() else bar(BarRow.BUTTONS)
            // The keys that say so go from episode to episode; those of channels mean nothing here.
            Action.CHANNEL_UP, Action.CHANNEL_DOWN -> if (title) when {
                run.key == Key.NEXT && s.session?.next != null -> tuner?.next(taken = true)
                run.key == Key.PREVIOUS && s.session?.prev != null -> tuner?.before()
                else -> bar(BarRow.PLAY)
            } else {
                over = Over()
                return watching(run.action, run, s)
            }
            else -> return watching(run.action, run, s)
        }
        return true
    }

    /** What an action does over the picture where it does something else than on every page. */
    private fun watching(does: Action, run: KeyOutcome.Run, s: TunerState): Boolean {
        val up = if (settings[All.Remote.upIsNext]) 1 else -1
        when (does) {
            Action.CHANNEL_UP, Action.CHANNEL_DOWN -> {
                if (over.asked) look(if (does == Action.CHANNEL_UP) up else -up) else {
                    if (settings[All.Banner.onChange]) banner()
                    tuner?.zap(if (does == Action.CHANNEL_UP) up else -up, run.repeat > 0)
                }
            }
            Action.LOOK_UP -> look(up)
            Action.LOOK_DOWN -> look(-up)
            Action.TUNE -> looks?.let(::tune)
            Action.CHANNEL_LAST -> {
                looks = null
                tuner?.previousChannel()
            }
            Action.RECENT, Action.SELECT -> looks?.takeIf { it.key != s.card?.key }?.let(::tune) ?: if (bare) tv.open(Page.History()) else bar(if (tv.running == Running.TITLE) BarRow.PLAY else BarRow.RECENTS)
            Action.BANNER -> if (over.asked) gone() else banner(asked = tv.running != Running.TITLE)
            Action.CONTROLS, Action.BANNER_CONTROLS -> bar(BarRow.PLAY)
            Action.MENU -> if (bare) tv.open(Page.Guide) else bar(BarRow.BUTTONS)
            Action.DETAILS, Action.REMIND -> sheet(WatchSheet.ABOUT)
            Action.CHANNELS_OVER, Action.CHANNELS_BESIDE, Action.GROUPS_OVER, Action.GROUPS_BESIDE, Action.SCHEDULE_OVER, Action.SCHEDULE_BESIDE, Action.GUIDE_OVER -> {
                gone()
                list = ListAt.of(does)
            }
            Action.SEEK_BACK -> seek(-1, run.repeat, s)
            Action.SEEK_AHEAD -> seek(1, run.repeat, s)
            Action.PLAY_PAUSE -> toggle()
            Action.RESTART -> {
                tuner?.startOver()
                bar(BarRow.TIME)
            }
            Action.LIVE -> {
                tuner?.toLive()
                banner()
            }
            Action.FAVORITE -> {
                star()
                banner()
            }
            Action.RECORD -> tv.keeping.press()
            Action.CAPTIONS -> captions()
            Action.AUDIO -> sheet(WatchSheet.SOUND)
            Action.AUDIO_DELAY -> sheet(WatchSheet.DELAY)
            Action.PICTURE -> sheet(WatchSheet.PICTURE)
            Action.VERSIONS -> sheet(WatchSheet.VERSIONS)
            Action.SPEED -> sheet(WatchSheet.SPEED)
            Action.SLEEP -> sheet(WatchSheet.SLEEP)
            Action.CORNER -> tv.pictures.corner()
            Action.MULTIVIEW -> tv.pictures.beside()
            Action.OVER_APPS -> overApps()
            Action.ELSEWHERE -> tv.outside.asksHere()
            // Back is Back, whatever the table opens with it.
            Action.GUIDE_BESIDE, Action.BACK -> if (run.key == Key.BACK) back(s) else return false
            else -> return false
        }
        return true
    }

    /** What is on top goes first; from the past it goes to now; and then to where they came from. */
    private fun back(s: TunerState) {
        when {
            after is After.Offer -> refuse()
            over.asked || looks != null -> gone()
            past(s) -> tuner?.toLive()
            else -> tv.back()
        }
    }

    private fun move(way: Way, s: TunerState) {
        val was = over.row
        over = over.moved(way, rows(s))
        rings(s)
        if (over.row != was) {
            limit = ""
            byLine = over.row == BarRow.TIME
        }
        stays()
    }

    private fun toggle() {
        val stood = state.paused
        if (state.card == null && state.left == null) return again()
        tuner?.toggle()
        if (over.shows != Shows.BAR) bar(BarRow.PLAY)
        stays(if (stood) 2 else null) // it goes on: nobody has to look at the bar any more
    }

    /** What Play puts on where nothing is: what the sleep timer has stopped, or else the channel that was on last. */
    fun lastOn(): Card? = slept ?: state.last ?: hub?.boot?.value?.recent?.firstOrNull()

    /** Play, where nothing is on: a remote that has that key says with it "go on". */
    fun again() {
        lastOn()?.let { tuner?.play(now(it, System.currentTimeMillis() / 1000)) } ?: tv.open(Page.Guide)
    }

    // ---- other channels in the banner ----

    private fun look(by: Int) {
        // There is no picture that somebody would want to keep while they look at others, and no banner over it: these keys go there at once.
        if (bare) return tuner?.zap(by) ?: Unit
        val from = looks ?: state.let { it.passing ?: it.card } ?: return
        val next = hub?.lineup?.value?.beside(from.key, by) ?: return
        looks = next
        next.on?.let { askPlot(next.key, it.start) }
        over = Over().banner(asked = true)
        stays()
    }

    private fun tune(card: Card) {
        gone()
        tuner?.play(card)
    }

    // ---- the line of time ----

    fun line(s: TunerState): TimeLine? {
        val live = s.place.live
        return if (live != null) TimeLine.of(live, s.place.edge, runs ?: s.place.at) else s.place.duration.takeIf { it > 0 }?.let { TimeLine.of(it, s.session?.chapters.orEmpty()) }
    }

    private fun seek(by: Int, repeat: Int, s: TunerState) {
        if (bare) return // there is nothing to go through
        if (over.shows != Shows.BAR || over.row != BarRow.TIME) {
            byLine = false
            over = over.bar(BarRow.TIME)
        }
        stays()
        val prefs = hub?.prefs
        val step = by * when {
            byLine -> settings[if (by > 0) All.Remote.barAhead else All.Remote.barBack]
            by > 0 -> prefs?.skipAhead ?: 30
            else -> prefs?.skipBack ?: 10
        }.toDouble()
        val line = line(s) ?: return
        if (repeat == 0) {
            stopRun()
            held = Run(s.place.at, step, BoxClock.now)
            limit = if (by > 0 && s.place.newest) "This is live" else limitOf(line, s.place.at + step)
            if (by < 0 || !s.place.newest) tuner?.skip(step)
            if (state.place.short) limit = TOO_YOUNG
            return
        }
        if (by > 0 && s.place.newest) return
        val to = held?.at(BoxClock.now) ?: return
        limit = limitOf(line, to)
        runs = to.coerceIn(line.reach.takeIf { it.isFinite() }, line.until)
        // Nobody tells when a key is let go: when it has not come for a moment, it was.
        committing?.cancel()
        committing = scope.launch {
            delay(LET_GO)
            runs?.let { tuner?.seek(it) }
            stopRun()
            if (state.place.short) limit = TOO_YOUNG
        }
    }

    private fun Double.coerceIn(from: Double?, to: Double) = minOf(to, if (from == null) this else maxOf(this, from))

    private fun limitOf(line: TimeLine, to: Double): String = when {
        to < line.reach && state.isLive -> "You can rewind to ${times.clock(line.reach.toLong())}"
        to >= line.until && state.isLive && !past(state) -> "This is live"
        else -> ""
    }

    private fun stopRun() {
        committing?.cancel()
        held = null
        runs = null
    }

    val times: Say get() = Say(hub?.prefs?.clock24 == true)

    // ---- what is in the bar ----

    fun playKeys(s: TunerState): List<Pair<PlayKey, Boolean>> {
        if (tv.running != Running.TITLE) return listOfNotNull(
            PlayKey.LIVE to !s.place.newest, PlayKey.PLAY to true, PlayKey.BACK to true, PlayKey.AHEAD to !s.place.newest, PlayKey.RESTART to (s.program != null), (PlayKey.RECORD to true).takeIf { tv.keeping.grown },
        )
        val session = s.session
        return listOfNotNull(
            PlayKey.RESTART to true, PlayKey.PLAY to true,
            (PlayKey.EPISODES to true).takeIf { session?.kind == "episode" },
            (PlayKey.PREVIOUS to true).takeIf { session?.prev != null },
            (PlayKey.NEXT to true).takeIf { session?.next != null },
            PlayKey.SUBTITLES to true, PlayKey.SOUND to true, PlayKey.SPEED to true, PlayKey.PICTURE to true,
            (PlayKey.VERSION to true).takeIf { versions(s).size > 1 },
            PlayKey.ABOUT to true, PlayKey.TV to true,
        )
    }

    fun recents(s: TunerState): List<RecentTile> = listOfNotNull(RecentTile.Guide.takeIf { settings[All.Banner.guideButton] }) +
        recentsOf(s).take(settings[All.Banner.recents]).map { RecentTile.Of(it) } + listOfNotNull(RecentTile.History.takeIf { settings[All.Banner.historyButton] })

    fun buttons(s: TunerState): List<MenuButton> {
        val title = tv.running == Running.TITLE
        return buttonsOf(settings[All.Banner.buttons], settings[All.Banner.buttonsOff]) {
            when (it) {
                MenuButton.PRIVATE -> tv.keeping.grown
                MenuButton.ELSEWHERE -> tv.outside.any
                MenuButton.CHANNELS, MenuButton.FAVORITE -> !title
                MenuButton.RECORD -> !title && tv.keeping.grown
                MenuButton.VERSIONS -> versions(s).size > 1
                MenuButton.MOVIES, MenuButton.SHOWS -> settings[All.Titles.shown]
                MenuButton.OVER_APPS -> tv.player.glass?.canCorner == true
                else -> true
            }
        }
    }

    private fun rows(s: TunerState): Map<BarRow, Things> = buildMap {
        put(BarRow.TIME, Things(emptyList()))
        put(BarRow.PLAY, Things(playKeys(s).map { it.second }, first = 1))
        if (tv.running != Running.TITLE) put(BarRow.RECENTS, recents(s).let { all -> Things(all.map { true }, first = all.indexOfFirst { it is RecentTile.Of }.coerceAtLeast(0)) })
        // With every button left out, one stands there that leads to the list of them: the way back is where they were. A child cannot change that list, so for a child there is no such row.
        val round = buttons(s).map { true }.ifEmpty { listOfNotNull(true.takeIf { tv.keeping.grown }) }
        if (round.isNotEmpty()) put(BarRow.BUTTONS, Things(round))
    }

    /** OK on what has the focus. */
    private fun press(s: TunerState) {
        stays()
        when (over.row) {
            BarRow.TIME -> toggle()
            BarRow.PLAY -> playKeys(s).getOrNull(over.at())?.first?.let { does(it) }
            BarRow.RECENTS -> when (val tile = recents(s).getOrNull(over.at())) {
                RecentTile.Guide -> tv.open(Page.Guide)
                RecentTile.History -> tv.open(Page.History())
                is RecentTile.Of -> tune(now(tile.card, System.currentTimeMillis() / 1000))
                null -> Unit
            }
            BarRow.BUTTONS -> if (over.carries != null) over = over.copy(carries = null) else buttons(s).getOrNull(over.at())?.let(::does) ?: sheet(WatchSheet.BUTTONS)
        }
    }

    /** OK held: a recent channel leaves the row, and a button says what can be done with it. */
    private fun hold(s: TunerState) {
        when (over.row) {
            BarRow.TIME -> sheet(WatchSheet.ABOUT)
            BarRow.PLAY -> if (playKeys(s).getOrNull(over.at())?.first == PlayKey.RECORD) s.card?.let { tv.keeping.asksWhat(it, s.program) } else sheet(WatchSheet.ABOUT)
            BarRow.RECENTS -> (recents(s).getOrNull(over.at()) as? RecentTile.Of)?.let {
                tuner?.forgetRecent(it.card.key)
                tv.notices.say("Removed ${it.card.title} from recent channels")
                over = over.settled(rows(state))
                rings(state)
            }
            // What a held OK offers here changes this TV, which is not for a child: they get what holding OK gets above.
            BarRow.BUTTONS -> sheet(if (!tv.keeping.grown) WatchSheet.ABOUT else if (buttons(s).isEmpty()) WatchSheet.BUTTONS else WatchSheet.BUTTON)
        }
        stays()
    }

    private fun does(key: PlayKey) {
        when (key) {
            PlayKey.LIVE -> tuner?.toLive()
            PlayKey.PLAY -> toggle()
            PlayKey.BACK -> tuner?.skip(-(hub?.prefs?.skipBack ?: 10).toDouble())
            PlayKey.AHEAD -> tuner?.skip((hub?.prefs?.skipAhead ?: 30).toDouble())
            PlayKey.RESTART -> tuner?.startOver()
            PlayKey.RECORD -> tv.keeping.press()
            PlayKey.EPISODES -> sheet(WatchSheet.EPISODES)
            PlayKey.PREVIOUS -> tuner?.before()
            PlayKey.NEXT -> tuner?.next(taken = true)
            PlayKey.SUBTITLES -> sheet(WatchSheet.SUBTITLES)
            PlayKey.SOUND -> sheet(WatchSheet.SOUND)
            PlayKey.SPEED -> sheet(WatchSheet.SPEED)
            PlayKey.PICTURE -> sheet(WatchSheet.PICTURE)
            PlayKey.VERSION -> sheet(WatchSheet.VERSIONS)
            PlayKey.ABOUT -> sheet(WatchSheet.ABOUT)
            PlayKey.TV -> toTv()
        }
    }

    private fun does(button: MenuButton) {
        when (button) {
            MenuButton.SEARCH -> tv.open(Page.Search())
            MenuButton.CHANNELS -> {
                gone()
                list = ListAt()
            }
            MenuButton.FAVORITE -> star()
            MenuButton.RECORD -> tv.keeping.press()
            MenuButton.SUBTITLES -> sheet(WatchSheet.SUBTITLES)
            MenuButton.SOUND -> sheet(WatchSheet.SOUND)
            MenuButton.PICTURE -> sheet(WatchSheet.PICTURE)
            MenuButton.VERSIONS -> sheet(WatchSheet.VERSIONS)
            MenuButton.SLEEP -> sheet(WatchSheet.SLEEP)
            MenuButton.MULTIVIEW -> tv.pictures.beside()
            MenuButton.CORNER -> tv.pictures.corner()
            MenuButton.OVER_APPS -> overApps()
            MenuButton.ELSEWHERE -> tv.outside.asksHere()
            MenuButton.PRIVATE -> hub?.togglePrivate()
            MenuButton.SCREENS -> sheet(WatchSheet.SCREENS)
            // They hide while the bar is up, so turning them on takes the bar away: what was asked for is seen at once.
            MenuButton.FACTS -> {
                val on = !settings[All.About.facts]
                tv.settings.choose(All.About.facts, on)
                if (on) gone()
            }
            MenuButton.RECORDINGS -> tv.open(Page.Recordings)
            MenuButton.MOVIES -> tv.open(Page.Movies)
            MenuButton.SHOWS -> tv.open(Page.Shows)
            MenuButton.SETTINGS -> tv.open(Page.Settings())
            MenuButton.LEAVE -> tv.leave()
        }
    }

    // ---- what the buttons do ----

    /** From a film to the channel that was on before it. */
    fun toTv() {
        val channel = state.previous ?: state.recents.firstOrNull() ?: hub?.boot?.value?.recent?.firstOrNull() ?: hub?.lineup?.value?.first()
        if (channel != null) tune(channel) else tv.open(Page.Guide)
    }

    fun star() {
        val card = looks ?: state.card ?: return
        hub?.star(card, says = !shows(MenuButton.FAVORITE))
    }

    /** The bar is up with the ring on this button, so what the button says of how things stand is on the screen. */
    internal fun shows(b: MenuButton) = over.shows == Shows.BAR && over.row == BarRow.BUTTONS && buttons(state).getOrNull(over.at()) == b

    /** What was said on this screen a moment ago is true before the lists say it too. */
    private var said by mutableStateOf(Marked())
    fun isFavorite(card: Card): Boolean = said.star(hub?.lineup?.value?.get(card.key) ?: fresh[card.key] ?: card)

    /** What a press of the record button would stop or cancel: what keeps all of what is on here. */
    fun records(s: TunerState): Recording? = s.card?.let { tv.keeping.target(it, s.program) }

    /** What the record button says: what a press does, and of a stretch being recorded that it is one. */
    fun recordSays(s: TunerState): String {
        val r = records(s) ?: return if (s.card?.let { tv.keeping.partRuns(it, s.program) } == true) "Record. Part is being recorded" else "Record"
        val p = s.program ?: return "Stop recording"
        val span = Span(p.s, p.e, p.t)
        return when {
            r.state != "recording" -> if (covers(r, span) == Cover.OWN) "Cancel recording" else cancelOf(r, span, tv.keeping.says).label
            covers(r, span) == Cover.OWN -> "Stop recording"
            else -> "Stop recording \u201c${tv.keeping.says.called(r.card)}\u201d"
        }
    }

    /** The box's own picture in a corner, over whatever app is opened next. */
    private fun overApps() {
        if (tv.player.glass?.corner() != true) tv.notices.say("This device can't show picture in picture")
    }

    /** Off when there are any, and the first that can be read when there are none. */
    private fun captions() {
        val all = wordsOf(tv.player.state.value)
        val on = all.firstOrNull { it.chosen }
        val next = if (on != null) null else all.firstOrNull { !it.silent && it.playable } ?: all.firstOrNull { it.playable }
        when {
            on != null -> tv.notices.say("Subtitles are off")
            next == null -> return tv.notices.say("No subtitles available")
            else -> tv.notices.say("Subtitles: ${wordsName(next, all.indexOf(next) + 1)}")
        }
        read(next)
    }

    internal fun read(track: tallylamp.player.Track?) {
        tv.player.read(track)
        tuner?.chose(text = if (track == null) "off" else track.lang)
    }

    // ---- the order of the buttons ----

    fun carries(id: String) {
        val all = buttons(state)
        over = over.bar(BarRow.BUTTONS, all.indexOfFirst { it.id == id }.coerceAtLeast(0)).copy(carries = id)
    }

    private fun carry(by: Int) {
        val id = over.carries ?: return
        val next = carried(settings[All.Banner.buttons], buttons(state), id, by)
        tv.settings.choose(All.Banner.buttons, next)
        over = over.bar(BarRow.BUTTONS, buttons(state).indexOfFirst { it.id == id }.coerceAtLeast(0)).copy(carries = id)
    }

    // ---- what comes next ----

    private fun comes(next: After) {
        val had = after
        if (next == had) return
        after = next
        if (next is After.Offer && had !is After.Offer) offeredAt = BoxClock.now
        // Whoever wanted to sleep when this is over does not want the one after it. The next one would be on before the timer had looked again.
        if (next is After.RollsOn && sleep is SleepAt.End) return over()
        if (next is After.RollsOn) return tuner?.onward() ?: Unit
        val counts = next is After.Offer && next.counts || next is After.Over && next.counts
        val goesOn = counts && counting?.isActive == true && next is After.Over // the credits ran out under the card
        if (goesOn) return
        counting?.cancel()
        counted = 0f
        if (counts) counting = scope.launch {
            while (counted < 1f) {
                delay(COUNT_TICK)
                // Nothing begins while somebody has stopped the picture or is doing something else over it.
                if (!state.paused && over.shows != Shows.BAR && !tv.sheets.any && state.prompt == null) counted += COUNT_TICK / (COUNTS * 1000f)
            }
            tuner?.next(taken = false)
        }
    }

    /** The card is closed: it goes on to the end, and nothing begins by itself after it. */
    private fun refuse() {
        refused = state.session?.key
        counting?.cancel()
        after = After.Nothing
        counted = 0f
    }

    // ---- the sleep timer ----

    fun sleepsIn(minutes: Int) = sleeps(SleepAt.Time(BoxClock.now + minutes * 60_000L, minutes))

    /** With what is on: a film as a whole, on a channel the program. */
    fun sleepsWithThis() {
        val s = state
        val program = s.program
        sleeps(
            when {
                s.place.live != null && !past(s) -> program?.let { p -> ((p.e - s.place.at) / 60).roundToInt().coerceAtLeast(1).let { SleepAt.Time(BoxClock.now + ((p.e - s.place.at) * 1000).toLong(), it) } } ?: return
                else -> SleepAt.End(s.session?.key ?: return)
            },
        )
    }

    fun sleeps(at: SleepAt) {
        dozing?.cancel()
        sleep = at
        dozes = null
        tuner?.goesOn = at !is SleepAt.End // nothing follows for somebody who wants to be asleep by then
        tv.player.hush(1f)
        if (at == SleepAt.Never) return
        dozing = scope.launch {
            while (true) {
                val s = state
                val end = if (s.phase == Phase.ENDED) 0.0 else (s.place.live?.ends?.toDouble() ?: s.place.duration).takeIf { it > 0 }?.let { it - s.place.at }
                val now = sleeping(at, BoxClock.now, s.session?.key, end)
                if (now == null && at is SleepAt.End && s.session != null && s.session!!.key != at.key) return@launch sleeps(SleepAt.Never)
                if (now?.over == true) return@launch over()
                if (now?.warns == true && dozes == null) dozesAt = BoxClock.now
                dozes = now?.takeIf { it.warns }
                now?.let { tv.player.hush(it.loud) }
                delay(if (now?.warns == true) 200L else 1000L)
            }
        }
    }

    private fun over() {
        val card = state.card
        sleep = SleepAt.Never
        dozes = null
        gone()
        tuner?.stop()
        tv.player.hush(1f)
        slept = card
    }

    // ---- questions ----

    fun answers(option: String) {
        tv.corner.leaves()
        state.prompt?.let { tuner?.answer(it.id, option) }
    }

    // ---- a phone that is used as a remote ----

    /** The tuner has done it already. Here it is said on the screen, because whoever sits in front of it has pressed nothing. */
    private fun told(c: Command) {
        val by = c.from.ifEmpty { "A phone" }
        when (c.`do`) {
            "pause", "toggle", "seek" -> {
                if (tv.pages.top == Page.Watching && state.card != null && over.shows != Shows.BAR) bar(if (c.`do` == "seek") BarRow.TIME else BarRow.PLAY)
                if (c.`do` != "seek") tv.notices.say(if (state.paused) "$by paused playback" else "$by resumed playback")
            }
            "stop" -> tv.notices.say("$by stopped playback")
            "volume" -> c.value?.let { tv.notices.say("$by set the volume to ${(it.coerceIn(0.0, 1.0) * 100).roundToInt()}%") }
        }
    }

    private companion object {
        /** Sheets that are about this TV, and not about what is on. */
        val OF_THE_SCREEN = setOf(WatchSheet.BUTTONS, WatchSheet.SLEEP, WatchSheet.SCREENS)

        /** A held key comes every 50 ms. */
        const val LET_GO = 250L

        /** They pressed back on a channel that has just come on. */
        const val TOO_YOUNG = "You can't rewind any further yet"
        const val COUNT_TICK = 100L
    }
}
