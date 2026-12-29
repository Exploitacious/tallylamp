package tallylamp.tv.guide

import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.io.File
import java.io.IOException
import java.util.TimeZone
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.builtins.ListSerializer
import tallylamp.core.guide.Clock
import tallylamp.core.guide.DAY
import tallylamp.core.guide.GuideFile
import tallylamp.core.guide.GuideSnapshot
import tallylamp.core.guide.GuideSource
import tallylamp.core.guide.GuideStore
import tallylamp.core.guide.Marks
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.guide.OnGlass
import tallylamp.core.guide.RECENT
import tallylamp.core.guide.WallClock
import tallylamp.core.guide.copyFrom
import tallylamp.core.guide.favsOf
import tallylamp.core.guide.groupsOf
import tallylamp.core.guide.snapshotOf
import tallylamp.core.guide.sortOf
import tallylamp.core.guide.veiled
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseGuide
import tallylamp.core.house.PickedGuide
import tallylamp.core.house.map
import tallylamp.core.house.orNull
import tallylamp.core.house.pageOf
import tallylamp.core.settings.All
import tallylamp.core.wire.ProgramDetail
import tallylamp.core.wire.Scope
import tallylamp.core.words.Say
import tallylamp.tv.box.Hub
import tallylamp.tv.box.SHUT
import tallylamp.tv.box.SmallFile
import tallylamp.tv.box.Standing
import tallylamp.tv.box.TAG
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.AGAIN

/** Where somebody was in the guide, for whoever comes back within a minute. */
class WasIn(val group: String, val channel: String, val moment: Long?, val playing: String?, val at: Long)

/**
 * What the guide knows, for as long as the app belongs to a house: the groups, the lists somebody has looked at, what is recorded and reminded of, and the copy on the box that is there before the network.
 * The page and the lists over the picture come and go and read from here; all of it is of one person, and is forgotten when another one is on the screen.
 */
class GuideRoom(private val tv: Tv, val hub: Hub) {
    val scope = CoroutineScope(tv.scope.coroutineContext + SupervisorJob(tv.scope.coroutineContext.job))
    val wall = WallClock(TimeZone.getDefault())
    val clock = Clock { System.currentTimeMillis() / 1000 }
    val words get() = Say(hub.prefs?.clock24 == true)
    private val dir = File(tv.app.noBackupFilesDir, "tallylamp/guide").apply { mkdirs() }

    private var person = tv.known.person
    private var groupsFile = fileOfGroups()
    private var all by mutableStateOf<List<Scope>>(emptyList())
    private var lately by mutableStateOf<List<Pair<String, String>>>(emptyList())

    /** What is marked in the grid, and what is on: read while drawing. */
    val marks: Marks get() = tv.keeping.marks
    var glass by mutableStateOf<OnGlass?>(null)
        private set

    var was: WasIn? = null

    /** A channel, and perhaps an hour, that the guide is to open at the next time, such as another airing that was picked from a sheet. */
    var goal: Pair<String, Long?>? = null

    /** What is to be done in the guide as soon as it is open, for a menu that was opened elsewhere. */
    var next: (GuideDesk.() -> Unit)? = null
    val grownUp get() = hub.boot.value?.profile?.kind != "kid"

    /** Every logo that was drawn, for the grid and the lists alike. [drawnAgain] is whoever draws them. */
    private var logos: Logos? = null
    var drawnAgain: () -> Unit = {}
    fun logos(): Logos = logos ?: Logos(tv.app, hub.gallery, LOGO_PIXELS) { drawnAgain() }.also { logos = it }

    fun close() = scope.cancel()

    private fun belongs(to: String) {
        if (to == person) return
        person = to
        stores.values.forEach { it.close() }
        stores.clear()
        details.clear()
        all = emptyList()
        noGroups = null
        was = null
        groupsFile = fileOfGroups()
        begin()
        refresh()
    }

    /** What is on the box, before anybody has answered. */
    private fun begin() {
        all = groupsFile.read().orEmpty()
        store(home())
    }

    private fun refresh() {
        readsGroups()
        copies()
    }

    // ---- the groups ----

    private fun clean(s: String) = s.map { if (it.isLetterOrDigit()) it else '-' }.joinToString("").take(40)
    private fun fileOfGroups() = SmallFile(File(dir, "groups-${clean(person)}.json"), ListSerializer(Scope.serializer()), tv.scope)

    private var reading: Job? = null

    /** Why there is no column of groups at all, where none were read now or before: said in its place. */
    var noGroups by mutableStateOf<Failed?>(null)
        private set

    fun asksGroups() {
        noGroups = null
        readsGroups()
    }

    /** The ones from last time stay while nobody answers, and it is asked again: with none from last time there would be no column of groups at all. */
    private fun readsGroups() {
        reading?.cancel()
        reading = scope.launch {
            while (true) {
                when (val it = hub.client.scopes()) {
                    is Good -> {
                        all = it.value
                        noGroups = null
                        groupsFile.write(it.value)
                        break
                    }
                    is Failed -> {
                        noGroups = it.takeIf { all.isEmpty() }
                        // Over those from last time the next word of the house asks again; with none it is asked until they are here.
                        if (all.isNotEmpty() && it !is Failed.Unreachable) break
                    }
                }
                delay(AGAIN)
            }
        }
    }

    /** Every list there is, also those that are left out here: for the page where they are brought back. */
    val every: List<Scope> get() = tv.settings.now.let { groupsOf(all, it[All.Channels.groups], emptySet(), lately.size, it[All.Channels.prefixes], it[All.Channels.groupsBy], it[All.Channels.adult]) }

    /** As the house names them, those for adults too. */
    internal val scopes: List<Scope> get() = all

    /** The groups as this screen has them. */
    val groups: List<Scope> get() = tv.settings.now.let { groupsOf(all, it[All.Channels.groups], it[All.Channels.groupsOff], lately.size, it[All.Channels.prefixes], it[All.Channels.groupsBy], it[All.Channels.adult]) }

    /** The list the arrows go through, which is the one the last channel was picked from. A new person has no favorites, and begins with the lineup of the house. */
    fun home(): String = tv.known.list.ifEmpty { hub.lineup.value?.scope ?: if ((all.firstOrNull { it.id == "fav" }?.count ?: 0) > 0) "fav" else "mine" }

    fun named(id: String): Scope = every.firstOrNull { it.id == id } ?: Scope(id, if (id == "fav") "Favorites" else if (id == "mine") "My channels" else id.substringAfter(':'), "", 0)

    // ---- the lists ----

    private val stores = object : LinkedHashMap<String, GuideStore>(8, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, GuideStore>): Boolean = (size > STORES).also { if (it) eldest.value.close() }
    }

    internal fun sortOf(id: String): String = tv.settings.now.sortOf(id)
    internal fun favsOf(id: String): String = tv.settings.now.favsOf(id)
    private fun nameOf(id: String) = "$id ${sortOf(id)}${favsOf(id)}"

    /** Where lists come from. A test puts one of its own here, with more channels than any house has. */
    internal var from: (String) -> GuideSource? = { null }

    private fun source(id: String): GuideSource = from(id) ?: if (id == RECENT && all.none { it.id == RECENT }) PickedGuide(hub.client, lately) else HouseGuide(hub.client, sortOf(id), favs = favsOf(id))

    /** A list of the guide, with what was here of it last time until the house has answered. */
    fun store(id: String): GuideStore {
        val name = nameOf(id)
        stores[name]?.let { return it }
        val made = GuideStore(id, source(id), scope, clock, wall)
        stores[name] = made
        scope.launch {
            val read = withContext(Dispatchers.IO) { GuideFile.read(fileOf(id)) }
            read.problem?.let { Log.w(TAG, "$id: $it") }
            read.snapshot?.let(made::restore)
        }
        return made
    }

    /** The row of a channel in a list; null when it is in there nowhere, or nobody can say. */
    suspend fun indexOf(id: String, channel: String): Int? = try {
        (source(id) as? HouseGuide)?.indexOf(id, channel) ?: lately.indexOfFirst { it.first == channel }.takeIf { id == RECENT && it >= 0 }
    } catch (e: IOException) {
        Log.i(TAG, "where a channel is in $id: ${e.message}")
        null
    }

    /** Nothing of any list is known any more. */
    internal fun forget() {
        stores.values.forEach { it.close() }
        stores.clear()
    }

    /** What is here is old: it stays in sight until its successor has come. A list that is made on the box is made anew. */
    fun expire() {
        stores.keys.filter { it.startsWith("$RECENT ") }.forEach { stores.remove(it)?.close() }
        stores.values.forEach { it.expire() }
    }

    // ---- the copy on the box ----

    private fun fileOf(id: String) = nameOf(id).let { File(dir, "guide-${clean(person)}-${clean(it)}-${Integer.toHexString(it.hashCode())}.json") }
    private var copying: Job? = null

    /** The lists that are opened most are kept whole for a day ahead. The house says in a word when nothing has changed. */
    private fun copies() {
        copying?.cancel()
        copying = scope.launch {
            delay(1500) // the picture first
            for (id in listOf(home(), "fav", "mine").distinct()) copy(id)
            withContext(Dispatchers.IO) { dir.listFiles { f -> f.name.startsWith("guide-") }?.sortedByDescending { it.lastModified() }?.drop(FILES)?.forEach { it.delete() } }
        }
    }

    private suspend fun copy(id: String) {
        val file = fileOf(id)
        val now = clock.now()
        val from = copyFrom(now)
        val had = withContext(Dispatchers.IO) { GuideFile.read(file).snapshot }
        val since = had?.tag.orEmpty().takeIf { had != null && copyFrom(had.savedAt) == from }.orEmpty()
        when (val it = hub.client.guideSync(id, from, (DAY / 3600).toInt(), sortOf(id), since = since, favs = favsOf(id))) {
            is Good -> it.value?.let { sync ->
                val page = pageOf(sync)
                if (page.channels.isEmpty()) return
                val near = glass?.let { g -> page.channels.indexOfFirst { it.key == g.channel } }?.coerceAtLeast(0) ?: 0
                val made = withContext(Dispatchers.Default) { snapshotOf(page, id, sync.from, sync.to, now, sync.tag, near) }
                write(file, made)
                stores[nameOf(id)]?.takeIf { s -> !s.ready }?.restore(made)
            }
            is Failed -> Unit // too long a list, or nobody there: what was seen of it is kept as it is left (keep)
        }
    }

    private suspend fun write(file: File, it: GuideSnapshot) = withContext(Dispatchers.IO) {
        try {
            // A grown-up's own screen has nothing closed. Everywhere else a lock may be open just now, and will not be when this is read.
            GuideFile.write(file, if (hub.boot.value?.locks?.asks == false) it else it.veiled())
        } catch (e: IOException) {
            Log.w(TAG, "the guide is not kept", e) // a full disk: it is there from the network all the same
        }
    }

    /** Somebody leaves a list: when the box has no whole copy of it, what they saw is kept. */
    fun keep(id: String) {
        val store = stores[nameOf(id)]?.takeIf { it.ready && it.pageCount > 0 } ?: return
        scope.launch {
            val file = fileOf(id)
            val seen = store.snapshot()
            val whole = withContext(Dispatchers.IO) { GuideFile.read(file).snapshot?.takeIf { it.tag.isNotEmpty() && it.savedAt > seen.savedAt - DAY / 4 } }
            if (whole == null) write(file, seen)
        }
    }

    /** Forgets the copy of the guide and the pictures on this box. What is on the screen comes anew from the house. */
    fun forgetBox() {
        scope.launch {
            withContext(Dispatchers.IO) { dir.listFiles()?.forEach { it.delete() } }
            hub.gallery.loader.diskCache?.let { withContext(Dispatchers.IO) { it.clear() } }
            hub.gallery.loader.memoryCache?.clear()
            logos = null
            expire()
            refresh()
        }
    }

    // ---- one program ----

    private val details = object : LinkedHashMap<String, ProgramDetail>(32, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, ProgramDetail>) = size > 200
    }

    fun known(channel: String, start: Long): ProgramDetail? = details[Marks.key(channel, start)]

    /** The same, with why where it could not be had. */
    suspend fun askDetail(channel: String, start: Long): Answer<ProgramDetail> = known(channel, start)?.let { Good(it) } ?: hub.client.program(channel, start).also { a -> a.orNull()?.let { details[Marks.key(channel, start)] = it } }

    /** What it is about and what can be done with it; kept, because somebody walks back over it. */
    suspend fun detail(channel: String, start: Long): ProgramDetail? = known(channel, start) ?: hub.client.program(channel, start).orNull()?.also { details[Marks.key(channel, start)] = it }

    /** Somebody's own lists, with what is in them. */
    suspend fun lists(): List<Scope> = askLists().orNull().orEmpty()

    /** The same as the server answered, for what has to say that it could not be had. */
    suspend fun askLists(): Answer<List<Scope>> = hub.client.lists().map { all -> all.map { if (it.id.startsWith(OWN_LIST)) it else it.copy(id = OWN_LIST + it.id) } }

    // Last, because it reads what stands above it.
    init {
        begin()
        scope.launch { hub.boot.map { it?.profile?.id }.distinctUntilChanged().collect { if (it != null) belongs(it) } }
        scope.launch { hub.standing.collect { if (it == Standing.In) refresh() } }
        scope.launch {
            hub.tuner.state.map { s -> s.card?.takeIf { s.session != null || s.tuning != null }?.let { OnGlass(it.key, s.target?.start ?: 0) } }.distinctUntilChanged().collect { glass = it }
        }
        scope.launch { hub.tuner.state.map { s -> s.recents.filter { it.kind == "channel" }.map { it.key to it.title } }.distinctUntilChanged().collect { lately = it } }
        scope.launch {
            hub.changed.collect { what ->
                when (what) {
                    "recordings", "series", "reminders" -> details.clear() // what can be done with a program has changed with it
                    SHUT -> {
                        stores.values.forEach { it.shut() }
                        details.clear()
                        refresh()
                    }
                    "favorites", "lists", "hidden", "catalog", "channels", "prefs", "all" -> {
                        if (what == "all") {
                            logos = null
                            details.clear() // one that was locked since says nothing of what is on
                        }
                        expire()
                        refresh()
                    }
                }
            }
        }
        scope.launch {
            while (true) {
                delay(30.minutes)
                if (tv.isShown) copies()
            }
        }
    }

    companion object {
        private const val STORES = 5

        /** Fine enough for a plate in a list on a television of 1080 lines. */
        private const val LOGO_PIXELS = 96
        private const val FILES = 6
        private var made: GuideRoom? = null

        /** The one of a house. It is there from the moment the app is let in, so that the guide opens on what is on the box. */
        fun of(tv: Tv, hub: Hub): GuideRoom = made?.takeIf { it.hub === hub } ?: GuideRoom(tv, hub).also {
            made?.close()
            made = it
        }
    }
}
