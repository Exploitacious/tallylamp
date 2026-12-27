package tallylamp.tv.launcher

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.os.Process
import android.util.Log
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import tallylamp.core.browse.titleKey
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.house.map
import tallylamp.core.house.orNull
import tallylamp.core.launcher.Choosing
import tallylamp.core.launcher.Fact
import tallylamp.core.launcher.Facts
import tallylamp.core.launcher.Kept
import tallylamp.core.launcher.Line
import tallylamp.core.launcher.Names
import tallylamp.core.launcher.Place
import tallylamp.core.launcher.Said
import tallylamp.core.launcher.Tile
import tallylamp.core.launcher.Tiles
import tallylamp.core.launcher.Whose
import tallylamp.core.launcher.timed
import tallylamp.core.launcher.untimed
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.settings.All
import tallylamp.core.wire.Boot
import tallylamp.core.words.Say
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Standing
import tallylamp.tv.box.TAG
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

/**
 * What this app has on the box's own home screen: its entries in Watch Next, and a row of its own. What stands there and in which order is decided in tallylamp.core.launcher; here is when it is made,
 * what is asked for it, and what a press on it does.
 *
 * It is made while another app is in front, so it does little: a few questions to the house, a picture for what is new, and only what is different is written. It never asks for the line, does not
 * listen to the house and never touches the player.
 */
class LauncherDesk(private val tv: Tv) {
    private val app = tv.app
    private val listing = Listing(app)
    private val pictures = Pictures(app)

    /** What stands in the launcher as far as this app knows, and what is to be there while that is being written. Without a file nobody knows: when somebody has emptied the app, the box's list still has its lines. */
    internal var kept: Kept = tv.files.launcher.read() ?: Kept(there = true)
        private set

    private var facts: Facts? = null

    /**
     * For the pictures: one thread, which stands behind everything else that wants to be done on this box. Something may be playing, here or in another app, and twenty tiles are a second of work. It goes
     * when there is nothing to do for it.
     */
    private val quietly = ThreadPoolExecutor(1, 1, 10, TimeUnit.SECONDS, LinkedBlockingQueue()) { does ->
        Thread({
            Process.setThreadPriority(Process.THREAD_PRIORITY_BACKGROUND)
            does.run()
        }, "launcher")
    }.apply { allowCoreThreadTimeOut(true) }.asCoroutineDispatcher()

    /** One at a time makes it. Two that draw at once would each take what the other has just drawn for pictures that nobody needs. */
    private val making = Mutex()

    /** One at a time writes. */
    private val one = Mutex()
    private var work: Job? = null

    /** How often what stands there was given up, for somebody else or for nobody. Whatever was begun before that comes to nothing. */
    @Volatile private var given = 0

    /** What was given up, for as long as nobody has looked at what somebody had taken off of it in the launcher. */
    private var last: Kept? = null

    /** By [BoxClock], and null when it never was or the house did not answer. The tests say that it was long ago. */
    internal var madeAt: Long? = null

    /** When the box is to call, while it has not. */
    private var due: Long? = null

    /** How often it was made, for the tests. */
    internal var times = 0
        private set

    /** For the tests: what the last one has taken off in the launcher is no concern of the next. */
    internal fun forgetsWhatWasTakenOff() {
        kept = kept.copy(off = emptyMap())
        last = null
    }

    /** Whose tiles there are to be. Nobody's while the house wants to know first who is there. */
    private fun whose(): Whose? = tv.known.let { k ->
        val gate = tv.hub.value?.standing?.value.let { it == Standing.NoPerson || it == Standing.SignedOut || it == Standing.NotSetUp || it == Standing.Closed }
        Whose.of(k.address, k.person, tv.files.signedIn && !gate, tv.settings.now, k.closed)
    }

    // ---- when ----

    /**
     * The person, the sign-in or a switch may be another one. What is not theirs is gone at once, tokens first, and what is theirs comes in a moment. [begins]: the app has just started, and nothing has
     * changed. Then it is made when the app is left, and nothing is taken from what somebody has come to see.
     */
    fun adjust(begins: Boolean = false) {
        val now = whose()
        val was = kept.whose
        // Something of ours may stand there and we know of nothing: that is what a cut of the power leaves between our file and the box's list.
        val half = kept.there && kept.all.isEmpty()
        if (now == was && !(half && (begins || now == null))) return
        work?.cancel()
        val left = was != null && was.address != tv.known.address
        gives(if (now != null && now.address == was?.address && now.person == was.person) kept.only(now) else kept.empty(left), left)
        val mine = given
        if (now == null && was != null) soon(1.minutes) // in case this process ends before the last of it is gone: nobody else would look
        tv.scope.launch {
            val done = put(now, mine) { at -> if (now == null) kept else seconds().let { t -> kept.with(now, kept.tiles.without { kept.isOff(it, t) }, at.byHand(), token = ::token) } }
            if (now != null || !done || given != mine) return@launch
            scheduler.cancel(JOB)
            due = null
        }
        if (now != null && !(begins && tv.isInFront)) makes(after = 2.seconds)
    }

    /** What stood there is not wanted any more, and [next] is what is known from now on. In a house that was [left] nobody has taken anything off. */
    private fun gives(next: Kept, left: Boolean) {
        given++
        last = if (left) null else last ?: kept
        kept = next
    }

    /** The app is left, or its picture has gone into a corner. The house hears first where somebody stopped, because that is what Watch Next is about. */
    fun left() {
        if (whose() == null) return
        soon(1.minutes) // in case the box ends this process before that
        val tuner = tv.hub.value?.tuner
        makes { withTimeoutOrNull(4.seconds) { while (tuner?.owes == true) delay(100.milliseconds) } }
    }

    /** Somebody is back in the app, and the launcher behind it. */
    fun shown() {
        work?.cancel()
    }

    /** The television is on again, and its home screen may be what somebody looks at. */
    fun awake() {
        if (whose() != null && madeAt.let { it == null || BoxClock.now - it > OLD.inWholeMilliseconds }) makes()
    }

    /** The box has started, this is a new version of the app, or the launcher asks: it is made as soon as there is a network, by the box's own clock, which outlives this process. */
    fun asked() {
        if (whose() == null) return adjust()
        // Any app on the box can say that the launcher asks, as often as it likes. So there is a minute between two of them, and what is due anyway is not asked for again.
        if (due.let { it != null && it <= BoxClock.now + 1.minutes.inWholeMilliseconds }) return
        soon(madeAt?.let { 1.minutes - (BoxClock.now - it).milliseconds }?.coerceAtLeast(Duration.ZERO) ?: Duration.ZERO)
    }

    private fun makes(after: Duration = 700.milliseconds, first: suspend () -> Unit = {}) {
        work?.cancel()
        work = tv.scope.launch {
            first()
            delay(after)
            make()?.let(::soon)
        }
    }

    private val scheduler get() = app.getSystemService(JobScheduler::class.java)

    /** The box calls when that much time has passed and it has a network. It is not woken up for it, and there is no latest time, which would do that. */
    private fun soon(after: Duration) {
        due = BoxClock.now + after.inWholeMilliseconds
        scheduler.schedule(JobInfo.Builder(JOB, ComponentName(app, MakesAgain::class.java)).setMinimumLatency(after.inWholeMilliseconds).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true).build())
    }

    /** The box has called. [done] is said before the next time is set, because setting it ends this one. */
    internal fun called(done: () -> Unit): Job = tv.scope.launch {
        due = null
        val next = if (tv.isInFront) Tiles.LATEST.seconds else make()
        done()
        next?.let(::soon)
    }

    // ---- making it ----

    /** Asks the house, and puts what it says in the launcher. In how long that is worth another look, or null when there is nobody to do it for. Of two that want it at once the second has little left to do. */
    internal suspend fun make(): Duration? = making.withLock {
        try {
            asksAndPuts()
        } finally {
            val names = kept.names
            withContext(NonCancellable + Dispatchers.IO) { pictures.settles(names) }
        }
    }

    private suspend fun asksAndPuts(): Duration? {
        val whose = whose() ?: return null.also { adjust() }
        val mine = given
        val by = network()
        val there = one.withLock { looks() } ?: return null // a box without such a list
        val house = (tv.hub.value ?: whose.address.toHttpUrlOrNull()?.let(tv::belongsTo) ?: return null).client
        val answer = house.boot(home = true)
        if (given != mine || whose() != whose) return null // whoever is there now has asked for theirs
        // Somebody has set the app to ask for a PIN before it opens, while it was closed and could not hear of it: what it knows says so from now on, and that empties the launcher.
        val locks = (answer as? Good)?.value?.locks
        if (locks != null && locks.start && locks.pin) return null.also { tv.knows(tv.known.copy(closed = true)) }
        val signedOut = answer is Good && answer.value.state == "signed-out" || answer is Failed.Refused && answer.signedOut
        if (signedOut || answer is Good && (answer.value.state != "ready" || answer.value.profile?.id != whose.person)) {
            gives(kept.empty(left = signedOut), left = signedOut)
            put(whose, given) { kept }
            return null
        }
        val boot = answer.orNull()
        val now = boot?.now ?: seconds()
        val off = there.off()
        val had = (if (kept.whose?.person == whose.person && kept.whose?.address == whose.address) kept else kept.empty()).copy(whose = whose).took(off.values, now)
        val held = ArrayList<Tile>()
        val hand = there.byHand().toSet()
        val copied = (had.tiles.row + had.added).distinctBy { it.key }.filter { it.key in hand }
        val choice = boot?.let { said(house, it) }?.let { s -> chosen(house, s, had, copied) { t -> had.isOff(t, s.now).also { if (it) held += t } } }
        val tiles = choice?.first?.only(whose.places)
        // When the house does not answer, what is there stays, and what is over goes.
        val next = if (tiles == null) had.with(whose, had.tiles.at(now).without { had.isOff(it, now) }, there.byHand(), now, token = ::token)
        else had.with(whose, tiles, there.byHand(), now, choice?.second.orEmpty(), ::token).tidied(now, held).let { k -> k.copy(pictures = withContext(quietly) { pictures.make(k.all, had.pictures, house) { given == mine } }) }
        // Somebody may have taken one off while the pictures were drawn.
        val done = put(whose, mine) { at -> next.took((at.off() - off.keys).values, now).let { k -> k.with(whose, k.tiles.without { k.isOff(it, now) }, at.byHand(), now, token = ::token) } }
        if (!done) return if (given == mine && whose() == whose) Tiles.LATEST.seconds else null
        times++
        if (tiles != null) madeAt = BoxClock.now
        Log.i(TAG, "launcher: ${kept.tiles.next.size} in Watch Next, ${kept.tiles.row.size} in the row${if (tiles == null) ", and the house does not answer" else ""}")
        // The screen comes on a moment before the network does. Who had none to ask by, or has another one by now, asks again as soon as there is one, which the box waits for.
        if (tiles == null && (by == null || network() != by)) return Duration.ZERO
        return (if (tiles == null) Tiles.SOONEST else kept.tiles.nextLook(now)).seconds + 5.seconds
    }

    private fun network() = app.getSystemService(ConnectivityManager::class.java).activeNetwork
    private fun seconds() = System.currentTimeMillis() / 1000
    private val Kept.names get() = pictures.values.map { it.name }.toSet()

    /** What stands there now. What somebody has taken off of something that was given up since is noted for them first: this is the last time that anybody can see it. */
    private suspend fun looks(): Map<Place, List<Line>>? = withContext(Dispatchers.IO) { listing.read() }?.also { there ->
        last?.let { kept = kept.copy(off = it.took(there.off().values, seconds()).off) }
        last = null
    }

    /** What somebody has taken off in the launcher. A copy that they had put into Watch Next themselves is only gone from there. */
    private fun Map<Place, List<Line>>.off(): Map<Long, String> = flatMap { (place, lines) -> lines.filter { !it.shown && it.key.startsWith(place.name.lowercase()) } }.associate { it.row to it.key }
    private fun Map<Place, List<Line>>.byHand(): List<String> = getValue(Place.NEXT).filter { it.shown && !it.key.startsWith(Place.NEXT.name.lowercase()) }.map { it.key }
    private fun token() = Names.token(random())

    /**
     * What is to be there is written down here first, and then the box is told. In this order nothing in the launcher ever has a word that means nothing, and whatever a crash leaves half done is made good
     * the next time. The pictures that nobody needs any more go last. On a full disk nothing can be written down: then nothing new is told, but what is not wanted any more goes all the same.
     *
     * [of]: what [given] was as this was begun. False when somebody else is there by now, or not all of it could be done.
     */
    private suspend fun put(whose: Whose?, of: Int, what: (Map<Place, List<Line>>) -> Kept): Boolean = withContext(NonCancellable) {
        one.withLock {
            val there = looks() ?: return@withLock false
            fun over() = given != of || whose() != whose
            if (over()) return@withLock false
            val next = what(there).let { it.copy(there = it.there || it.all.isNotEmpty() || there.values.any { l -> l.isNotEmpty() }) }
            kept = next
            val file = tv.files.launcher
            val done = withContext(Dispatchers.IO) {
                val written = file.writeNow(next)
                val told = listing.write(next, there, less = !written, stop = ::over)
                // What was not told still has the pictures it had.
                if (told && (written || next.all.isEmpty())) pictures.only(next.names)
                written && told
            }
            if (done && kept === next && next.there && next.all.isEmpty()) kept = next.copy(there = false).also { withContext(Dispatchers.IO) { file.writeNow(it) } }
            done
        }
    }

    // ---- what is asked ----

    private suspend fun said(house: HouseClient, boot: Boot): Said? = coroutineScope {
        val library = async { house.library().orNull() }
        val hidden = async { house.hiddenThings().orNull() }
        // A game says nothing of its channels, and one of them may be locked. When nobody answers, no game stands there.
        val feeds = async { if (boot.locks?.any != true) emptyMap() else house.games(on = "now").orNull()?.events.orEmpty().associate { e -> e.key to e.feeds.map { it.channel } } }
        val been = tv.hub.value?.tuner?.openRecents.orEmpty().map { it.key }
        Said(boot, library.await() ?: return@coroutineScope null, hidden.await() ?: return@coroutineScope null, been, feeds.await())
    }

    /** What stands there, with what had to be asked for it: about each thing once, and then it is known here for weeks. And which of the tiles that were [copied] to Watch Next by hand are not to stay. */
    private suspend fun chosen(house: HouseClient, said: Said, had: Kept, copied: List<Tile>, off: (Tile) -> Boolean): Pair<Tiles, Set<String>>? {
        val file = tv.files.launcherFacts
        val before = facts ?: withContext(Dispatchers.IO) { file.read() } ?: Facts()
        var known = before.of(checkNotNull(had.whose)).let { if (said.boot.locks?.any == true) it.withoutChannels() else it }
        fun choose(asking: Boolean) = Choosing(said, known, Say(said.boot.prefs?.clock24 == true), tv.settings.now[All.Titles.stills], off, asking, copied)
        /** A few at a time: a house has other things to do than to paint a launcher. */
        suspend fun ask(keys: Collection<String>): Boolean {
            for (some in keys.chunked(4)) for ((key, fact) in coroutineScope { some.map { async { it to fact(house, it, said.now) } }.awaitAll() }) known = known.with(key, fact ?: return false)
            facts = known // also when the house goes in the middle of it
            return true
        }
        var chosen = choose(asking = true)
        val new = HashSet<String>()
        for (round in 0 until ROUNDS) {
            if (chosen.asks.isEmpty()) break
            new += chosen.asks
            if (!ask(chosen.asks)) return null
            chosen = choose(asking = true)
        }
        // What the house has only now begun to look up is worth a moment, or the tile would be painted twice.
        val half = new.filter { known.all[it]?.half == true }
        if (half.isNotEmpty()) {
            delay(LOOKS_UP)
            if (!ask(half)) return null
        }
        chosen = choose(asking = false)
        known = known.trimmed(chosen.looked)
        facts = known
        if (known != before) withContext(Dispatchers.IO) { file.writeNow(known) }
        val was = had.tiles.next.associateBy { it.key }
        val seen = if (untimed(chosen.tiles.next, was)) house.history().orNull()?.items.orEmpty().groupBy { it.card.titleKey }.mapValues { (_, all) -> all.maxOf { it.at } } else emptyMap()
        // The box puts what is in the future wherever it likes, and its own clock says what that is.
        return chosen.tiles.copy(next = timed(chosen.tiles.next, minOf(said.now, System.currentTimeMillis() / 1000), was, seen)) to chosen.refused
    }

    /** Null when the house does not answer. */
    private suspend fun fact(house: HouseClient, key: String, now: Long): Fact? {
        val it: Answer<Fact> = if (key.startsWith("c:")) house.channel(key).map { Fact.of(it, now) } else house.title(key.substringBefore('/')).map { Fact.of(key, it, now) }
        return when (it) {
            is Good -> it.value
            is Failed.Refused -> if (it.status == 403 || it.status == 404) Fact.none(now) else null
            is Failed -> null
        }
    }

    // ---- a press on a tile ----

    /** The app comes to the front in a moment, for the tile with this [token]. With any other it is as if somebody had opened the app. */
    internal fun opens(token: String?) {
        val it = kept.means(token, whose()) ?: return
        tv.comes(attended = true, it.card, if (it.page) Pages(Page.Home, Page.Title(it.card.titleKey)) else Pages(listOf(Page.Home, Page.Watching), outside = true))
    }

    private companion object {
        const val JOB = 2
        const val ROUNDS = 5
        val OLD = 10.minutes
        val LOOKS_UP = 1500.milliseconds
    }
}

/** The box's launcher has nothing of ours yet and asks for it, or somebody has taken something off there. What that was stands in the box's own list, and nothing that comes with the message is believed. */
class LauncherAsks : BroadcastReceiver() {
    override fun onReceive(context: Context, i: Intent) = context.tv.launcher.asked()
}

/** The app is closed, and what is on changes all the same. */
class MakesAgain : JobService() {
    private var job: Job? = null

    override fun onStartJob(p: JobParameters): Boolean {
        job = tv.launcher.called { jobFinished(p, false) }
        return true
    }

    /** The network is gone, or the box has had enough: it may be tried again. */
    override fun onStopJob(p: JobParameters): Boolean {
        job?.cancel()
        return true
    }
}
