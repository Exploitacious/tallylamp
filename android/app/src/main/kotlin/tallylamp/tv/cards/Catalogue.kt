package tallylamp.tv.cards

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlin.time.Duration.Companion.seconds
import tallylamp.core.browse.Filters
import tallylamp.core.browse.Kind
import tallylamp.core.browse.Looked
import tallylamp.core.browse.LongList
import tallylamp.core.browse.Marks
import tallylamp.core.browse.Of
import tallylamp.core.browse.titleKey
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.HouseClient
import tallylamp.core.house.map
import tallylamp.core.wire.Browse
import tallylamp.core.wire.Card
import tallylamp.core.wire.Events
import tallylamp.core.wire.Home
import tallylamp.core.wire.Row
import tallylamp.core.wire.TitlePage
import tallylamp.tv.box.SHUT
import tallylamp.tv.box.Hub
import tallylamp.tv.box.SmallFile
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Notices
import tallylamp.tv.library.HistoryList
import tallylamp.tv.play.soundOut

/** At most this many of something, the ones that were used last. */
private class Few<K, V>(private val most: Int) : LinkedHashMap<K, V>(16, 0.75f, true) {
    override fun removeEldestEntry(eldest: Map.Entry<K, V>) = size > most
}

/**
 * What the pages about films, games and what somebody keeps have asked the house, for as long as the app lives, and what was said on them. All of it is one person's: with the next one it
 * begins anew. When somebody changes something, here or on another screen, what says otherwise is asked for again as soon as somebody looks at it.
 */
class Catalogue(private val tv: Tv, private val hub: Hub, private val scope: CoroutineScope) {
    private val client get() = hub.client
    private fun <T : Any> asks(ask: suspend () -> Answer<T>) = Asked(scope, ask)

    var home = asks { client.home() }
        private set
    private var shelves = shelvesOf()
    var library = asks { client.library() }
        private set
    var taste = asks { client.taste() }
        private set
    private val titles = Few<String, Asked<TitlePage>>(24)
    private val events = Few<String, Asked<Events>>(6)
    private val walls = Few<Pair<Kind, Filters>, WallList>(3)
    private val cards = Few<String, Card>(200)
    private var history: HistoryList? = null

    val marks: Marks = Marks(scope, { tv.notices.say(it.say, Notices.Kind.WARN) }) { of ->
        hub.did(of.what)
    }

    /** What was looked for, and the last Home, are in a file of each person. */
    private var person = ""
    private var homeFile: SmallFile<Home>? = null
    private var lookedFile: SmallFile<Looked>? = null
    private val searched = MutableStateFlow(Looked())
    val looked: StateFlow<Looked> = searched.asStateFlow()

    private fun shelvesOf() = Kind.entries.associateWith { k -> asks<List<Row>> { client.shelves(k.id) } }

    init {
        scope.launch {
            hub.boot.map { it?.profile?.id }.distinctUntilChanged().collect { who -> who.orEmpty().ifEmpty { tv.known.person }.let { if (it.isNotEmpty()) begins(it) } }
        }
        // The Home of the house's first answer is news once: every later change to what is known of the house carries it along, and it is old by then.
        var taken: Home? = null
        scope.launch { hub.boot.collect { b -> b?.home?.let { if (it !== taken && b.profile?.id == person) home.came(it.also { h -> taken = h }) } } }
        scope.launch { hub.changed.collect(::changed) }
        // What was asked before the house could tell of changes may be old already: somebody pressed something on a phone while this app came up.
        scope.launch { hub.link.link.map { it.up }.distinctUntilChanged().collect { up -> if (up) changed("all") } }
        // Who has the line decides what leads on Home.
        scope.launch { hub.line.map { it?.state to it?.card?.key }.distinctUntilChanged().drop(1).collect { home.stale() } }
    }

    /** Somebody is here. Before the house has said who that is, it is whoever was here last. */
    private fun begins(who: String) {
        if (person == who) return
        if (person.isNotEmpty()) forget()
        person = who
        homeFile = tv.files.home(who).also { f -> f.read()?.let(home::remembers) }
        lookedFile = tv.files.looked(who).also { f -> searched.value = f.read() ?: Looked() }
        val file = homeFile
        val asked = home
        scope.launch { asked.value.collect { h -> if (h != null && homeFile === file && asked === home && !hub.unveiled) file?.write(h) } }
    }

    private fun forget() {
        home = asks { client.home() }
        shelves = shelvesOf()
        library = asks { client.library() }
        taste = asks { client.taste() }
        titles.clear()
        events.clear()
        walls.values.forEach { it.leave() }
        walls.clear()
        cards.clear()
        history = null
        marks.clear()
    }

    /** Which answers a change makes old. As the web app has it (web/src/lib/api/stores.svelte.ts, STALE). */
    private fun changed(what: String) {
        if (what == SHUT) {
            home.forgetsOpened()
            library.forgetsOpened()
            events.values.forEach { it.forgetsOpened(all = true) } // a game does not say that its channel is locked
            history?.forgetsOpened()
            return
        }
        Of.entries.firstOrNull { it.what == what }?.let(marks::yields)
        if (what.startsWith("title:")) {
            titles[what.removePrefix("title:")]?.stale()
            return
        }
        val all = what == "all" || what == "prefs"
        val lists = all || what == "catalog"
        if (lists || what in setOf("favorites", "progress", "seen", "watchlist", "follows", "hidden", "recordings", "taste", "history", "guides")) home.stale()
        if (lists || what in setOf("watchlist", "taste", "seen")) {
            shelves.values.forEach { it.stale() }
            walls.values.forEach { it.stale() }
        }
        if (lists || what in setOf("watchlist", "taste", "seen", "progress")) titles.values.forEach { it.stale() }
        if (lists || what != "taste" && what != "guides") library.stale()
        if (lists || what in setOf("follows", "reminders", "recordings")) events.values.forEach { it.stale() }
        if (all || what == "taste") taste.stale()
    }

    fun shelves(kind: Kind): Asked<List<Row>> = shelves.getValue(kind)
    fun title(key: String): Asked<TitlePage> = titles.getOrPut(key) { asks { client.title(key, tv.probe.caps(soundOut(tv.settings.now))) } }

    /** Nobody is asked: what a page of it said, when somebody has been there. */
    fun knownTitle(key: String): TitlePage? = titles[key]?.value?.value
    fun events(on: String): Asked<Events> = events.getOrPut(on) { asks { client.games(on) } }

    fun history(): HistoryList = history ?: HistoryList(client, scope).also { history = it }

    fun wall(kind: Kind, filters: Filters): WallList = walls.getOrPut(kind to filters) { WallList(client, scope, kind, filters) }

    /** The page of a film opens with what its tile has shown already. */
    fun saw(c: Card) {
        cards[c.titleKey] = c
    }

    fun card(key: String): Card? = cards[key]

    /** Not while somebody watches privately. */
    fun looksFor(words: String) = if (hub.isPrivate) Unit else keep(searched.value.with(words))
    fun forgets(words: String) = keep(searched.value.without(words))
    fun forgetsAll() = keep(Looked())
    private fun keep(it: Looked) {
        if (it == searched.value) return
        searched.value = it
        lookedFile?.write(it)
    }
}

/** One wall: what is in sight of it, and a little around that. */
class WallList(private val client: HouseClient, private val scope: CoroutineScope, val kind: Kind, val filters: Filters) {
    private val jobs = HashMap<Int, Job>()

    /** Read by whoever draws it: another number is another picture. */
    var version by mutableIntStateOf(0)
        private set
    private val list = LongList<Card, Browse>(PAGE, HELD) { version++ }
    private var seen = 0..0

    val total: Int get() = list.total
    val head: Browse? get() = list.head
    val no get() = list.no
    val held: Int get() = list.held
    operator fun get(i: Int): Card? = list[i]

    init {
        sees(0, 0)
    }

    fun sees(first: Int, last: Int) {
        seen = first..last
        val pages = list.sees(first, last)
        // What somebody only passed on the way to the letter W is not waited for.
        jobs.filterKeys { !list.wants(it) }.forEach { (page, job) ->
            job.cancel()
            jobs.remove(page)
            list.drops(page)
        }
        for (page in pages) if (list.asks(page)) jobs[page] = scope.launch {
            val answer = client.browse(kind.id, filters.on, page * PAGE, PAGE)
            jobs.remove(page)
            list.came(page, answer.map { Triple(it.total, it.cards, if (page == 0) it else null) })
            // The first answer says how many there are, and that there is a next page. After nobody has answered it is tried again in a moment; a no stays one.
            if (answer is Failed.Unreachable) delay(2.seconds)
            if (answer !is Failed || answer is Failed.Unreachable) sees(seen.first, seen.last)
        }
    }

    fun stale() {
        list.stale()
        sees(seen.first, seen.last)
    }

    fun again() = sees(seen.first, seen.last)

    fun leave() {
        jobs.values.forEach { it.cancel() }
    }

    private companion object {
        /** A screen of a wall has twelve to twenty-four. */
        const val PAGE = 60
        const val HELD = 8
    }
}
