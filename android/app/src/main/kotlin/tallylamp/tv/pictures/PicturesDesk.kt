package tallylamp.tv.pictures

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keys.Action
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.pictures.Arranged
import tallylamp.core.pictures.Drawn
import tallylamp.core.pictures.Kept
import tallylamp.core.pictures.LastSet
import tallylamp.core.pictures.PictureDo
import tallylamp.core.pictures.PictureNow
import tallylamp.core.pictures.Strain
import tallylamp.core.pictures.Tiles
import tallylamp.core.pictures.Verdict
import tallylamp.core.pictures.moved
import tallylamp.core.pictures.standsBeside
import tallylamp.core.pictures.written
import tallylamp.core.settings.All
import tallylamp.core.settings.SoundGoes
import tallylamp.core.tune.Lifted
import tallylamp.core.tune.Phase
import tallylamp.core.tune.Shut
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.Way
import tallylamp.core.wire.Beside
import tallylamp.core.wire.Card
import tallylamp.core.wire.Target
import tallylamp.tv.recordings.here
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Hub
import tallylamp.tv.box.SHUT
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Notices
import tallylamp.tv.locks.LockDesk

/** What the ring is around on the page of several pictures. */
sealed interface Ringed {
    data class On(val at: Int) : Ringed

    /** The empty place, or the button for one more. */
    data object More : Ringed
    data object LastTime : Ringed
}

/** What the sentence that sends somebody to Multiview speaks of. */
private const val SENDS_BACK = "multiview"

/**
 * Several pictures on one screen: a small one in a corner of the full picture, or up to four beside each other on a page. The app's own picture is always among them, and is what the bar, the guide and the phone are about; the others have
 * a tuner and a player each ([SecondPicture]). One of them is heard. What nobody sees stands still, and after a while goes.
 *
 * The house has one line for all of them (docs/LINE.md, "A second picture"), so what can be added is what it names ([offers]). There is one of these for as long as the process lives. Main thread.
 */
@Stable
class PicturesDesk(private val tv: Tv) {
    private val list = mutableStateListOf<Picture>()

    /** All of them, in the order in which they stand on the page. */
    val all: List<Picture> get() = list
    internal val seconds: List<SecondPicture> get() = list.filterIsInstance<SecondPicture>()
    val several: Boolean get() = list.size > 1

    /** The one in the corner of the full picture. */
    internal var small by mutableStateOf<SecondPicture?>(null)
        private set

    /** The ring is on the small one, and the keys are its own. */
    var entered by mutableStateOf(false)
        private set
    var ring by mutableStateOf<Ringed>(Ringed.On(0))
        private set

    /** On the page: the one that is large, or none. */
    var large by mutableStateOf<Picture?>(null)
        private set

    /** The one that is heard; null is the app's own. */
    var heard by mutableStateOf<Picture?>(null)
        private set

    /** It has the whole screen until the app's own picture shows the same. */
    internal var covers by mutableStateOf<SecondPicture?>(null)
        private set

    /** What the house says can stand beside what is on. Null: nothing is, or it has not answered. */
    var offers by mutableStateOf<Beside?>(null)
        private set

    /** What a picture is being chosen for: the one it takes the place of, or null for one more. */
    internal var changes: Picture? = null
        private set

    /** What does not keep up goes. A test turns that off: an emulator decodes without a chip, and drops pictures as it likes. */
    internal var strict = true

    private val scope get() = tv.scope
    private val settings get() = tv.settings.now
    private val hub: Hub? get() = tv.hub.value
    private val main: Picture? get() = list.firstOrNull { it.main }
    private var ids = 0
    private var changing: Job? = null

    /** What was on the large one, while the small one that is to have it still shows its own: no tuner has it, so whoever ends all of this ends it too. */
    private var lifted: Lifted? = null

    /** The last set of each person who uses this TV, as [LastSet] writes it. */
    internal val sets: MutableMap<String, List<String>> by lazy { HashMap(tv.files.beside.read().orEmpty()) }

    /** Of the set of whoever is here, what the house has just said may be named and played: nothing until it has been asked ([looksBack]). */
    private var last by mutableStateOf<List<Kept>>(emptyList())

    /** One of them has nothing for a moment, because it is being given to another. */
    private var handing = false
    private val turns get() = handing || changing?.isActive == true
    private var following: Job? = null
    private var leaving: Job? = null
    private var idling: Job? = null
    private var asking: Job? = null

    init {
        scope.launch {
            tv.hub.collectLatest { hub ->
                if (list.isNotEmpty()) closes() // the first word comes while Tv itself is still being made
                list.clear()
                offers = null
                if (hub == null) return@collectLatest
                val mine = MainPicture(tv, hub)
                list += mine
                hub.tuner.beside = { seconds.firstNotNullOfOrNull { it.state.session?.id }.orEmpty() }
                launch { hub.tuner.state.collect { sees(mine, it) } }
                // What may stand beside depends on what is on, and on who has the line.
                launch { hub.tuner.state.map { it.session?.id }.distinctUntilChanged().collect { asks(1500) } }
                launch { hub.line.map { it?.state to it?.say }.distinctUntilChanged().collect { asks(500) } }
                launch {
                    hub.boot.map { it?.profile?.id }.distinctUntilChanged().collect {
                        closes()
                        last = emptyList()
                    }
                }
                // What has been locked or taken away since it was asked is not named any longer.
                launch {
                    hub.changed.collect {
                        if (last.isEmpty() || it != "all" && it != SHUT) return@collect
                        last = stillThere() // not emptied first: the button would blink at every change
                        leftOnNothing()
                    }
                }
                var n = 0
                while (true) {
                    delay(1000)
                    looks()
                    // A stream that nobody watches any more ends some time after them, and what is on the disk grows: nobody tells of either.
                    if (++n % 15 == 0 && tv.isShown && asking?.isActive != true) asks(0)
                }
            }
        }
    }

    // ---- what can stand beside ----

    private fun asks(after: Long) {
        asking?.cancel()
        asking = scope.launch {
            delay(after)
            refresh()
        }
    }

    /** Asks the house what can stand beside what is on. Null when it did not answer, and then it is why. */
    internal suspend fun refresh(): Failed? {
        val hub = hub ?: return null
        val session = main?.state?.session?.id ?: return null.also { offers = null }
        return when (val a = hub.client.beside(session)) {
            is Good -> null.also { if (main?.state?.session?.id == session) offers = a.value.written(tv.keeping.says, System.currentTimeMillis() / 1000) }
            is Failed -> a
        }
    }

    private val on: Set<String> get() = list.mapNotNull { it.state.session?.key }.toSet()

    /** How a card would be played beside what is on; null when that is not possible as things are, so that no menu offers what would be refused. */
    fun can(c: Card): Target? = if (main?.state?.session == null || list.size >= Tiles.MOST || tv.pane == null) null else standsBeside(offers, c, on)

    // ---- they come and go ----

    /** One more picture: on the page where there are several, or else small, in the corner of the full picture. */
    fun add(c: Card, target: Target = can(c) ?: c.play ?: Target(c.key)) {
        val hub = hub ?: return
        if (main?.state?.session == null) return tv.watch(c.copy(play = target))
        if (list.size >= Tiles.MOST) return say("Multiview is full: four pictures is the most", Notices.Kind.WARN)
        // Several stand beside each other as soon as there are more than fit into a corner.
        val page = tv.pages.all.any { it == Page.Pictures } || several
        val one = SecondPicture.of(++ids, tv, hub) ?: return
        // Any of the others will do, and the large one is the first of them.
        one.tuner.beside = { list.filter { p -> p !== one }.sortedBy { p -> !p.main }.firstNotNullOfOrNull { p -> p.state.session?.id }.orEmpty() }
        one.card = c
        list += one
        one.watches()
        one.tuner.play(target, c)
        if (page) {
            ring = Ringed.On(list.lastIndex)
            if (tv.pages.top != Page.Pictures) tv.open(Page.Pictures)
            follows()
        } else {
            small = one
            heard = null
            if (tv.pages.top != Page.Watching) tv.open(Page.Watching)
        }
        settles()
    }

    /** It ends with the picture. */
    private fun SecondPicture.watches() {
        scope.launch { tuner.state.collect { sees(this@watches, it) } }
        scope.launch { tuner.state.collect { s -> s.session?.let(player::comes) } }
        scope.launch { tuner.state.map { it.said }.distinctUntilChanged().collect { s -> s?.let { say(it.say) } } }
    }

    /** What has become of one of them. */
    private fun sees(p: Picture, s: TunerState) {
        s.card?.let { p.card = it }
        if (p is SecondPicture) {
            if (p !in list || turns) return
            s.shut?.let { return asksFor(p, it) }
            val no = s.question?.conflict?.here(tv.keeping.says, System.currentTimeMillis() / 1000)?.let { c -> listOf(c.title.trimEnd('.'), c.body).filter { it.isNotEmpty() }.joinToString(". ") } ?: s.trouble?.say
            if (no != null) return close(p, if (p.came || s.card == null) "${p.card?.let(tv.keeping.says::called)}: $no".takeIf { p.card != null } ?: no else no)
            if (s.phase == Phase.ENDED && (s.place.live?.ends ?: 0) > 0) return p.tuner.onward()
            if (s.session != null && s.phase != Phase.TUNING && !p.came) {
                p.came = true
                keeps()
                asks(300)
                if (p !in seen()) p.tuner.rests()
            }
        } else if (s.phase == Phase.IDLE && several && !turns) {
            // Somebody stopped what is on, here or from a phone: that is meant for the screen.
            closes()
        }
    }

    /** It is locked: the one pad asks, and with the PIN it comes without another press. Whoever leaves that be has what was there before. */
    private fun asksFor(p: SecondPicture, it: Shut) {
        if (p.shut == it) return
        p.shut = it
        scope.launch {
            val open = tv.locks.opens(LockDesk.CHANNELS, it.key, it.card?.title.orEmpty())
            p.shut = null
            if (p !in list) return@launch
            if (open) p.tuner.unlocked() else if (p.state.session != null) p.tuner.dismiss() else close(p)
        }
    }

    /** [forgets]: the last set is written down anew without it, which is so when somebody has closed this one, and not when the app does it by itself. */
    fun close(p: Picture, why: String = "", forgets: Boolean = why.isEmpty()) {
        if (why.isNotEmpty()) say(why, Notices.Kind.WARN)
        val at = list.indexOf(p)
        if (at < 0) return
        if (p is SecondPicture) {
            if (small === p) small = null
            if (covers === p) covers = null
            if (heard === p) heard = null
            if (large === p) large = null
            list.remove(p)
            p.ends(scope)
            if (list.size < 3) large = null
            if (small == null) entered = false
            ring = Ringed.On((if (at < list.size) at else list.lastIndex).coerceAtLeast(0))
            asks(300)
            if (several) {
                if (forgets) keeps()
            } else if (why.isEmpty() || tv.pages.top != Page.Pictures) tv.without(Page.Pictures) // what did not come leaves whoever asked for it where they are, to choose another
            else scope.launch { looksBack() }
            settles()
        } else {
            // The app's own picture is always there: it goes on with what the next one has.
            val next = seconds.firstOrNull() ?: return
            swap(next, alone = true)
        }
    }

    /** All of them but the app's own. [stays]: whoever is on their page is there for others. */
    fun closes(stays: Boolean = false) {
        // As they stood when they were left, when all of them could be seen. Not for those that stand still out of sight, while the large one has gone on to other things.
        if (!stays && seen().containsAll(list)) keeps()
        changing?.cancel()
        changing = null
        lifted?.let { main?.tuner?.drops(it) }
        lifted = null
        val had = seconds
        list.removeAll(had)
        small = null
        covers = null
        heard = null
        large = null
        entered = false
        ring = Ringed.On(0)
        for (p in had) p.ends(scope)
        if (had.isNotEmpty()) {
            tv.player.sound(true)
            asks(300)
        }
        if (!stays) tv.without(Page.Pictures)
    }

    /** Something was chosen for this screen that they go by as the large one does. */
    internal fun adjust() {
        for (p in seconds) {
            hub?.tuner?.settings?.let { p.tuner.settings = it }
            p.player.adjust()
        }
    }

    /** What stands together comes back with one press another time, for whoever is here. Not what is watched privately. False when nothing was written down. */
    private fun keeps(): Boolean {
        val who = tv.known.person
        val set = list.mapNotNull { p ->
            val s = p.state
            val t = s.target?.takeUnless { s.private } ?: return@mapNotNull null
            // One that is still on its way is there all the same.
            Kept(Target(s.session?.key?.takeIf { s.tuning == null } ?: t.key, start = t.start, stop = t.stop, source = t.source), p.card?.let(tv.keeping.says::called).orEmpty(), p.card?.kind.orEmpty(), (heard ?: main) === p, large === p)
        }
        if (who.isEmpty() || set.size < 2 || set.size != list.size) return false
        sets[who] = LastSet.write(set)
        tv.files.beside.write(sets.toMap())
        last = emptyList() // what was asked about was the set before
        return true
    }

    /** Which one is heard and which is large changed. Only of a set that is all here: one that the app has closed by itself, or that is changing places, is not dropped from it by that. */
    private fun marks() {
        if (!turns && LastSet.read(sets[tv.known.person].orEmpty()).size == list.size) keeps()
    }

    /** What of the set of whoever is here the house lets be named now. */
    private suspend fun stillThere(): List<Kept> {
        val hub = hub ?: return emptyList()
        val who = tv.known.person
        val there = LastSet.there(LastSet.read(sets[who].orEmpty()), hub.client, System.currentTimeMillis() / 1000)
        return there.takeIf { tv.known.person == who }.orEmpty()
    }

    /** Asks the house about the last set, before it is offered. Until it has answered none of it is named. */
    internal suspend fun looksBack() {
        last = emptyList()
        last = stillThere()
        leftOnNothing()
    }

    /** The button for the last set can go while the ring is on it, and something has to stay chosen. */
    private fun leftOnNothing() {
        if (ring == Ringed.LastTime && !offersLast) ring = Ringed.More
    }

    /** The last set, when it is another one than what is on. */
    val lastTime: List<Kept> get() = last.takeIf { set -> set.map { it.target.key }.toSet() != on }.orEmpty()

    fun again() {
        val hub = hub ?: return
        val from = tv.pages.top
        scope.launch {
            // Asked once more at the press: something may have been locked since it was offered.
            last = stillThere()
            if (tv.pages.top != from) return@launch // they have gone elsewhere meanwhile
            val set = lastTime.ifEmpty {
                if (ring == Ringed.LastTime) ring = Ringed.More
                return@launch
            }
            closes(stays = true)
            changing = scope.launch {
                val first = set.first()
                if (main?.state?.session?.key != first.target.key) hub.tuner.play(first.target, Card(first.target.key, first.kind.ifEmpty { "channel" }, first.title))
                if (tv.pages.top != Page.Pictures) tv.open(Page.Pictures)
                if (withTimeoutOrNull(20_000) { hub.tuner.state.first { it.session?.key == first.target.key && it.tuning == null } } == null) return@launch
                changing = null
                for (k in set.drop(1)) add(Card(k.target.key, k.kind.ifEmpty { "channel" }, k.title, play = k.target), k.target)
                // As they were left: they stand in the order of the set. The ring begins on the one that is heard, which it would take along.
                val at = set.indexOfFirst { it.heard }.coerceAtLeast(0)
                ring = Ringed.On(at)
                heard = list.getOrNull(at)?.takeUnless { it.main }
                large = list.getOrNull(set.indexOfFirst { it.large })
                following?.cancel() // each picture that was added asked for the sound
                sounds()
            }
        }
    }

    // ---- they change places ----

    /**
     * What a second one shows goes on as the app's own picture, and the other way round. Neither is asked of the house anew. The app's own takes it over first, while the second one still plays it, so nothing is dark and nothing jumps;
     * then the second one gets what was there. [alone]: that ends instead, and so does the second picture. [done]: everything is in its place.
     */
    internal fun swap(p: SecondPicture, alone: Boolean = false, done: () -> Unit = {}) {
        val mine = main ?: return
        if (turns) return
        if (!p.tuner.canLift) return say("That picture is still loading")
        handing = true
        val old = if (mine.tuner.canLift) mine.tuner.lifts() else null
        lifted = old
        if (old == null) mine.tuner.stop()
        val name = mine.card
        val theirs = p.tuner.lifts()!!
        val rests = old?.takeIf { !it.paused }
        heard = p // until the other player has it
        sounds()
        mine.tuner.puts(theirs, old)
        changing = scope.launch {
            handing = false
            withTimeoutOrNull(LONGEST) { mine.tuner.state.first { it.phase != Phase.TUNING } }
            heard = null
            covers = null
            val a = list.indexOf(mine)
            val b = list.indexOf(p)
            if (a >= 0 && b >= 0) { // each stays where it stood, whoever shows it
                list[a] = p
                list[b] = mine
                if (large === p) large = mine else if (large === mine) large = p
            }
            if (old != null) if (p in list) p.tuner.puts(old) else mine.tuner.drops(old) // it was closed meanwhile
            lifted = null
            if (alone || old == null) {
                changing = null
                close(p)
            } else {
                p.card = name
                withTimeoutOrNull(LONGEST) { p.tuner.state.first { it.phase != Phase.TUNING } }
                changing = null
                if (rests != null && p !in seen()) p.tuner.rests()
            }
            settles()
            mine.tuner.touch()
            done()
        }
    }

    /** One of the page has the whole screen, in the frame of the press. Back leads to the others again. */
    private fun full(p: Picture) {
        if (p is SecondPicture) {
            if (!p.tuner.canLift || turns) return say("That picture is still loading")
            covers = p
            swap(p)
        }
        small = null
        tv.open(Page.Watching)
    }

    /** Back on the page: the one with the ring stays, full, and the others go. */
    private fun leaves() {
        val p = (ring as? Ringed.On)?.let { list.getOrNull(it.at) } ?: heard ?: main
        val had = several
        val others = seconds.filter { it !== p }
        val kept = keeps() // all of them, as they stand: closing them one by one would leave two
        if (p is SecondPicture && p.tuner.canLift && !turns) {
            covers = p
            swap(p, alone = true)
        }
        for (o in others) close(o, forgets = false)
        tv.stays(Pages(tv.pages.all.filter { it != Page.Pictures && it != Page.Watching } + Page.Watching))
        if (had) tv.notices.say("Closed the other pictures" + if (kept) ". Choose Multiview to bring them back" else "", about = listOf(SENDS_BACK))
    }

    // ---- what is seen, and heard ----

    private fun seen(): Set<Picture> = when (tv.pages.top) {
        Page.Pictures -> list.toSet()
        Page.Watching -> setOfNotNull(main, small, covers)
        else -> setOfNotNull(main)
    }

    /** Somebody is on another page, or something else about them has changed: what nobody sees stands still, and after a while it goes. */
    internal fun settles() {
        val now = seen()
        if (tv.pages.top == Page.Pictures) small = null
        if (tv.pages.top != Page.Watching) entered = false
        if (!turns) for (p in seconds) if (p in now) p.tuner.wakesUp() else p.tuner.rests()
        sounds()
        leaving?.cancel()
        if (seconds.any { it !in now }) leaving = scope.launch {
            delay(LINGERS)
            closes()
        }
    }

    private fun sounds() {
        val of = heard?.takeIf { it in list && it in seen() } ?: main
        for (p in list) p.player.sound(p === of)
    }

    /** The sound goes along with the ring, once that has come to rest. */
    private fun follows() {
        following?.cancel()
        if (settings[All.Picture.besideSound] != SoundGoes.WITH_RING) return
        val p = (ring as? Ringed.On)?.let { list.getOrNull(it.at) } ?: return
        following = scope.launch {
            delay(RESTS)
            heard = p.takeIf { !it.main }
            sounds()
            marks()
        }
    }

    /** Once a second: does this box keep up with one more? */
    private fun looks() {
        val first = main ?: return
        if (!turns) for (p in seconds) if (p !in seen()) p.tuner.rests() // one whose picture came only when it was out of sight again
        fun drawn(p: Picture) = p.player.state.value.picture.let { Drawn(it.shown, it.dropped) }
        for (p in seconds) {
            if (!strict || p !in seen() || turns || p.state.phase != Phase.PLAYING || first.state.phase != Phase.PLAYING) {
                p.strain = null
                continue
            }
            val s = p.strain ?: Strain(drawn(first)).also { p.strain = it }
            when (s.look(BoxClock.now, drawn(first), p.drawn)) {
                Verdict.FINE -> Unit
                Verdict.FIRST_SUFFERS -> return close(p, "This device can't play both smoothly, so the second picture was closed.")
                Verdict.SECOND_FAILS -> return close(p, "This device can't play a second picture like this one.")
            }
        }
    }

    // ---- keys on the page ----

    /** The room for the pictures, in dp, as the page has it. */
    internal var room = 896f to 496f
    val arranged: Arranged get() = Tiles.of(list.size.coerceAtLeast(1), large?.let { list.indexOf(it).takeIf { i -> i >= 0 } }, room.first, room.second)

    /** Below the pictures, where the page has room for it: a third one, and the last set. */
    val offersMore: Boolean get() = arranged.more == null && list.size < Tiles.MOST
    val offersLast: Boolean get() = list.size == 1 && lastTime.isNotEmpty()

    fun takes(run: KeyOutcome.Run): Boolean {
        val p = (ring as? Ringed.On)?.let { list.getOrNull(it.at) }
        when (run.action) {
            Action.MOVE_LEFT -> moves(Way.LEFT)
            Action.MOVE_RIGHT -> moves(Way.RIGHT)
            Action.MOVE_UP -> moves(Way.UP)
            Action.MOVE_DOWN -> if (!tv.corner.enters()) moves(Way.DOWN)
            Action.SELECT -> when (ring) {
                Ringed.More -> picks(null)
                Ringed.LastTime -> again()
                is Ringed.On -> p?.let(::full)
            }
            Action.OPTIONS, Action.MENU -> if (p != null) menu(p) else picks(null)
            Action.BACK -> leaves()
            Action.PLAY_PAUSE -> p?.tuner?.toggle()
            Action.SEEK_BACK -> p?.tuner?.skip(-(hub?.prefs?.skipBack ?: 10).toDouble())
            Action.SEEK_AHEAD -> p?.tuner?.skip((hub?.prefs?.skipAhead ?: 30).toDouble())
            Action.LIVE -> p?.tuner?.toLive()
            Action.MULTIVIEW -> Unit
            else -> return false
        }
        return true
    }

    private fun moves(way: Way) {
        val a = arranged
        val spots = a.spots + listOfNotNull(a.more)
        val here = when (val r = ring) {
            is Ringed.On -> r.at
            Ringed.More -> if (a.more != null) a.spots.size else null
            Ringed.LastTime -> null
        }
        val to = here?.let { Tiles.beside(spots, it, way) }
        ring = when {
            to != null -> if (to < a.spots.size) Ringed.On(to) else Ringed.More
            here == null && way == Way.UP -> Ringed.On(0)
            here != null && way == Way.DOWN && offersMore -> Ringed.More
            here != null && way == Way.DOWN && offersLast -> Ringed.LastTime
            else -> return
        }
        follows()
    }

    // ---- the small one ----

    /** Goes to it. False when there is none. */
    fun enters(): Boolean {
        if (small == null || tv.pages.top != Page.Watching) return false
        tv.watch.gone()
        entered = true
        idles()
        return true
    }

    private fun idles() {
        idling?.cancel()
        idling = scope.launch {
            delay(settings[All.Banner.panel].let { if (it == 0) 60 else it } * 1000L)
            while (tv.sheets.any) delay(500)
            entered = false
        }
    }

    internal fun lets() {
        entered = false
    }

    /** While the ring is on it the arrows move it from corner to corner. */
    internal fun takesSmall(run: KeyOutcome.Run): Boolean {
        val p = small ?: return false
        idles()
        when (run.action) {
            Action.MOVE_LEFT -> stands(Way.LEFT)
            Action.MOVE_RIGHT -> stands(Way.RIGHT)
            Action.MOVE_UP -> stands(Way.UP)
            Action.MOVE_DOWN -> stands(Way.DOWN)
            Action.SELECT -> swap(p)
            Action.OPTIONS, Action.MENU -> menu(p)
            Action.BACK -> entered = false
            Action.PLAY_PAUSE -> p.tuner.toggle()
            Action.SEEK_BACK -> p.tuner.skip(-(hub?.prefs?.skipBack ?: 10).toDouble())
            Action.SEEK_AHEAD -> p.tuner.skip((hub?.prefs?.skipAhead ?: 30).toDouble())
            else -> {
                entered = false // whatever else a key does, it does to the large one
                return false
            }
        }
        return true
    }

    private fun stands(way: Way) {
        tv.settings.choose(All.Picture.besideAt, settings[All.Picture.besideAt].moved(way))
    }

    // ---- its button, and what it offers ----

    /** The button for a small picture: to the one that is there, one that was beside this before, or to the list of what could be. */
    fun corner() {
        if (enters()) return
        val had = seconds.firstOrNull()
        if (had == null || tv.pages.top != Page.Watching) return picks(null)
        small = had
        settles()
    }

    /** The page of several pictures. With one alone it asks at once which is to stand beside it. */
    fun beside() {
        if (main?.state?.session == null) return say("Play something first, then add a picture")
        ring = Ringed.On(list.indexOfFirst { it === small }.coerceAtLeast(0))
        tv.open(Page.Pictures)
        tv.notices.heard(SENDS_BACK) // they are here: the page itself says now what the sentence said
        follows()
        if (!several) {
            ring = Ringed.More
            scope.launch {
                looksBack()
                if (!offersLast && !several && tv.pages.top == Page.Pictures && !tv.sheets.any) picks(null)
            }
        }
    }

    internal fun picks(instead: Picture?) {
        changes = instead
        tv.sheets.show("beside", closed = { changes = null }) { BesideSheet(this) }
    }

    /** Something was chosen for a place on the screen. */
    internal fun chosen(c: Card, target: Target) {
        val of = changes
        tv.sheets.close("beside")
        if (of == null) add(c, target) else of.tuner.play(target, c)
    }

    /** The ring is still on the small one when its menu is closed, and stays there as if somebody had just come to it. */
    fun menu(p: Picture) = tv.sheets.show("picture", closed = { if (entered) idles() }) { PictureSheet(this, p) }

    fun now(p: Picture): PictureNow {
        val s = p.state
        return PictureNow(
            list.size, (heard ?: main) === p, s.paused, behind = s.place.live != null && !s.place.newest,
            large = if (p === small) settings[All.Picture.besideLarge] else large === p, follows = settings[All.Picture.besideSound] == SoundGoes.WITH_RING,
        )
    }

    fun does(what: PictureDo, p: Picture) {
        val cornered = p === small
        when (what) {
            PictureDo.FULL -> if (cornered) swap(p as SecondPicture, alone = true) else full(p)
            PictureDo.SWAP -> (p as? SecondPicture)?.let { swap(it) }
            PictureDo.SOUND -> {
                following?.cancel()
                heard = if (p.main || heard === p) null else p
                // Given to one by hand it stays there, wherever the ring goes.
                if (!cornered) tv.settings.choose(All.Picture.besideSound, SoundGoes.STAYS)
                sounds()
                marks()
            }
            PictureDo.SOUND_GOES -> {
                val goes = settings[All.Picture.besideSound] != SoundGoes.WITH_RING
                tv.settings.choose(All.Picture.besideSound, if (goes) SoundGoes.WITH_RING else SoundGoes.STAYS)
                if (goes) follows()
            }
            PictureDo.PAUSE -> p.tuner.toggle()
            PictureDo.LIVE -> p.tuner.toLive()
            PictureDo.LARGER -> if (cornered) tv.settings.choose(All.Picture.besideLarge, true) else {
                large = p
                marks()
            }
            PictureDo.SMALLER -> if (cornered) tv.settings.choose(All.Picture.besideLarge, false) else {
                large = null
                marks()
            }
            PictureDo.MOVE -> tv.settings.choose(All.Picture.besideAt, tallylamp.core.pictures.CORNERS.let { all -> all[(all.indexOf(settings[All.Picture.besideAt]) + 1) % all.size] })
            PictureDo.CHANGE -> picks(p)
            PictureDo.SIDE_BY_SIDE -> beside()
            PictureDo.ADD -> picks(null)
            PictureDo.CLOSE -> close(p)
        }
    }

    private fun say(words: String, kind: Notices.Kind = Notices.Kind.INFO) = tv.notices.say(words, kind)

    private companion object {
        /** Milliseconds: the ring has come to rest on one. */
        const val RESTS = 250L

        /** So long the app's own player has to show what another one shows already. */
        const val LONGEST = 5000L

        /** What nobody sees holds a decoder, and maybe the line. */
        const val LINGERS = 5 * 60_000L
    }
}
