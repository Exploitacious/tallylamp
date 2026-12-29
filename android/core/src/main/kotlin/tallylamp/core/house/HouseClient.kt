package tallylamp.core.house

import java.io.IOException
import java.io.InterruptedIOException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import kotlin.random.Random
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CancellableContinuation
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonObject
import okhttp3.Call
import okhttp3.Callback
import okhttp3.Dispatcher
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import tallylamp.core.guide.OWN_LIST
import tallylamp.core.keep.RecordWrite
import tallylamp.core.settings.SettingsHouse
import tallylamp.core.tune.TuneHouse
import tallylamp.core.wire.*
import tallylamp.core.wire.Error

/**
 * The server at one address: the routes of docs/API.md that a TV asks, typed. Nothing else in the app speaks HTTP to it, except
 * for pictures and media, which go through [http] so that they have the same sign-in and connections.
 *
 * Every question has a deadline and ends when its coroutine is cancelled. All of it is safe to call from the main thread: answers
 * are read and parsed on the network's own threads.
 */
class HouseClient(
    /** With a path when the house is served under one. */
    address: HttpUrl,
    cookies: CookieStore,
    base: OkHttpClient = OkHttpClient(),
) : TuneHouse, PairHouse, EventWire, SettingsHouse {
    val address: HttpUrl = if (address.pathSegments.last().isEmpty()) address else address.newBuilder().addPathSegment("").build()
    private val jar = HouseCookies(this.address, cookies)

    /** For pictures and media. Give media a read timeout of its own: the server holds a first playlist for up to 43 s. */
    val http: OkHttpClient = base.newBuilder().cookieJar(jar).build()

    // Each question has a deadline of its own, and the server may think about one for 20 s before its first byte. They do not
    // queue with the pictures: a press on a channel must not wait for posters.
    private val questions = http.newBuilder().readTimeout(0, TimeUnit.SECONDS).connectTimeout(5, TimeUnit.SECONDS)
        .dispatcher(Dispatcher().apply { maxRequestsPerHost = 32 }).build()

    /** What a browser says in Origin: without it the server takes a change for another site's doing (docs/API.md). */
    private val origin = this.address.newBuilder().encodedPath("/").query(null).fragment(null).build().toString().removeSuffix("/")

    // ---- what this screen has changed itself (docs/API.md, "A deletion that says what it deletes") ----

    /** Writes of one thing take turns, and a deletion of it goes after those that are on their way. */
    private val turns = ConcurrentHashMap<String, Mutex>()
    /** By thing, the versions that writes of this screen found and left, in their order. */
    private val made = ConcurrentHashMap<String, List<Step>>()
    private val answered = AtomicLong()

    /** [at]: how many writes had been answered with this one. */
    private class Step(val from: String, val to: String, val at: Long)

    private fun nameOf(kind: Stamped, id: Any) = "$kind/${id.toString().removePrefix(OWN_LIST)}"

    private suspend fun <T> inTurn(names: List<String>, what: suspend () -> T): T =
        if (names.isEmpty()) what() else turns.getOrPut(names[0]) { Mutex() }.withLock { inTurn(names.drop(1), what) }

    private fun notes(kind: Stamped, id: Any, from: String, to: String) {
        if (from != to) made.merge(nameOf(kind, id), listOf(Step(from, to, answered.incrementAndGet()))) { had, more -> had + more }
    }

    /**
     * Every reading of versions comes through here. One that began after this screen's writes of a thing were answered shows what they left, unless somebody else has been there since: then a version that one
     * of them was made from can be somebody's own again, and what this screen did leads nowhere from it. Nothing is concluded while a write of the thing is on its way.
     */
    private suspend fun <T> reads(kind: Stamped, stamps: (T) -> List<Pair<Any, String>>, ask: suspend () -> Answer<T>): Answer<T> {
        val upTo = answered.get()
        val busy = turns.filterValues { it.isLocked }.keys
        return ask().also { read ->
            if (read is Good) for ((id, now) in stamps(read.value)) {
                val name = nameOf(kind, id)
                if (name !in busy && turns[name]?.isLocked != true) made.computeIfPresent(name) { _, had -> had.takeUnless { it.last().at <= upTo && it.last().to != now } }
            }
        }
    }

    /**
     * The version that writes of this screen have made of what was pressed on in [stamp], after those that are still on their way: [stamp] itself where there were none. One's own change is no reason to
     * leave a deletion. A change by somebody else is in none of these steps, so what it made is never this.
     */
    suspend fun ownStamp(kind: Stamped, id: Any, stamp: String): String = inTurn(listOf(nameOf(kind, id))) {
        made[nameOf(kind, id)].orEmpty().fold(stamp) { now, step -> if (now == step.from) step.to else now }
    }

    /** Goes by the version that writes of this screen made of what was pressed on; where somebody has since made it the pressed one again, by that. */
    private suspend fun deletes(kind: Stamped, id: Any, stamp: String, vararg path: String): Answer<Unit> = onItsWay {
        val mine = ownStamp(kind, id, stamp)
        suspend fun send(it: String) = past { tell("DELETE", null, *path, query = mapOf("stamp" to it)) }
        send(mine).let { a -> if (mine != stamp && (a as? Failed)?.code == CHANGED) send(stamp) else a }
    }

    /** A write of something that is deleted by its stamp. [ids]: what it names that is there already. [was]: the stamps by id as they are right before it; [left]: as it leaves them. */
    private suspend fun <T> writes(kind: Stamped, ids: List<Any>, was: suspend () -> Answer<Map<String, String>>, left: suspend (T) -> Map<String, String>, write: suspend () -> Answer<T>): Answer<T> = onItsWay {
        val names = ids.map { nameOf(kind, it) }.sorted()
        inTurn(names) {
            val before = was()
            if (before is Failed && before.code == Failed.LEFT) return@inTurn before
            write().also { done ->
                // Only of what this write names is the change its own: what else differs afterwards is another screen's.
                if (done is Good) for ((id, to) in left(done.value)) if (names.isEmpty() || nameOf(kind, id) in names) before.orNull()?.get(id)?.let { notes(kind, id, it, to) }
            }
        }
    }

    /** A change that is made from what is there, read right before in the same turn: [write] lays it over that. Where that cannot be read, nothing is written. */
    private suspend fun <W, T> edits(kind: Stamped, id: Any, read: suspend () -> Answer<W>, write: suspend (W) -> Answer<T>): Answer<T> = onItsWay {
        inTurn(listOf(nameOf(kind, id))) {
            when (val now = read()) {
                is Good -> write(now.value)
                is Failed -> now
            }
        }
    }

    /** [id]: of the one that is changed, none for one that the write makes. */
    private suspend fun writesRecording(id: Long?, write: suspend () -> Answer<Recording>) =
        writes(Stamped.RECORDING, listOfNotNull(id), { recordings().map { all -> all.associate { "${it.id}" to it.stamp } } }, { mapOf("${it.id}" to it.stamp) }, write)

    private suspend fun groupStamps() = past { groups() }.map { all -> all.groups.associate { it.id to it.stamp } }
    private suspend fun listStamps() = lists().map { all -> all.associate { it.id to it.stamp } }

    // ---- locks (docs/API.md, "Locks and the PIN") ----

    /**
     * What stands before something that is locked, and lets somebody past it with a PIN. Everything that is changed goes through here: when the house wants a PIN for it, this asks for one, and the very same
     * request goes out again. What is only read says that it is locked, because mostly nobody has pressed anything for it; for what somebody did press there is [past].
     */
    var door: Doorkeeper? = null

    suspend fun <T> past(ask: suspend () -> Answer<T>): Answer<T> {
        while (true) {
            val answer = ask()
            val no = answer as? Failed.Refused ?: return answer
            val door = door?.takeIf { no.code == Failed.LOCKED || no.code == Failed.SETTINGS_LOCKED } ?: return answer
            if (!door.opens(no)) return no.copy(code = Failed.LEFT, say = "")
        }
    }

    /**
     * What the house has to hear before anything is asked to play: that the app has just begun, for one, which closes what a PIN had opened until then. Asked for beside that word, a locked channel could still come in on the
     * old PIN. Null: it was heard, or there is nothing to say; else why it was not, and then nothing is asked to play.
     */
    var first: (suspend () -> Failed?)? = null

    /** The house refused something with this code: an answer to anything at all may say that this screen has to do something first ([Failed.APP_LOCKED]). It comes on a thread of the network. */
    var refused: (String) -> Unit = {}

    /** [what]: "channels", "settings" or "app". [key]: as the refusal has it. Refused with `wrong_pin` or `pin_locked`, whose words have the tries that are left, and with `no_pin`. */
    suspend fun unlock(pin: String, what: String, key: String = ""): Answer<Locks> = send(Locks.serializer(), "POST", body(Unlock.serializer(), Unlock(pin, what, key)), "unlock")

    /** Closes what a PIN has opened here: the settings alone, or everything. */
    suspend fun lockAgain(settings: Boolean = false): Answer<Unit> = tell("DELETE", null, "unlock", query = mapOf("what" to if (settings) "settings" else ""))

    /** Grown-ups: how a screen asks for a PIN. [was]: what [rules] were made from, and then only what differs from it is sent. */
    suspend fun saveLocks(screen: String, rules: LockRules, was: LockRules? = null): Answer<LockRules> = past { send(LockRules.serializer(), "PUT", body(LockRules.serializer(), rules, was), "screens", screen, "locks") }

    // ---- signing in ----

    suspend fun health(): Answer<Health> = get(Health.serializer(), "health", deadline = 5.seconds)

    /** [home]: with what the first screen shows, so that opening the app is one question. [start]: the app has just begun, which closes what a PIN had opened until then. */
    override suspend fun boot(home: Boolean, start: Boolean): Answer<Boot> =
        get(Boot.serializer(), "boot", query = mapOf("with" to if (home) "home" else "", "start" to start))

    suspend fun signIn(password: String, screen: String, kind: String = "tv"): Answer<Boot> =
        send(Boot.serializer(), "POST", body(SignInRequest.serializer(), SignInRequest(password, screen, kind)), "signin")

    suspend fun signOut(): Answer<Unit> = tell("POST", null, "signout").also { if (it is Good) forget() }

    /** Why this box could not write down that it is let in: it has to be let in again after the next start. Null when it could, or nobody has let it in yet. */
    val unkept: java.io.IOException? get() = jar.unkept

    /** Forgets the sign-in on this side: another person's evening starts from nothing. */
    fun forget() {
        jar.clear()
        synchronized(kept) { kept.clear() }
    }

    override suspend fun pair(screen: String, kind: String): Answer<PairStart> =
        send(PairStart.serializer(), "POST", body(SignInRequest.serializer(), SignInRequest("", screen, kind)), "pair")

    override suspend fun paired(secret: String): Answer<PairState> = get(PairState.serializer(), "pair", secret, deadline = 8.seconds)

    /** For a screen that is signed in already, such as a test's phone. [first]: what is let in always comes first (docs/LINE.md). */
    suspend fun approve(code: String, first: Boolean = false): Answer<Unit> =
        tell("POST", body(PairApprove.serializer(), PairApprove(code, first)), "pair", "approve")

    /** Codes that ask for more: `pin_needed`, `wrong_pin`, `pin_locked`. */
    suspend fun choose(profile: String, pin: String = ""): Answer<Boot> =
        send(Boot.serializer(), "POST", body(SelectProfile.serializer(), SelectProfile(profile, pin)), "profile")

    /** Grown-ups: a new person, or something about one. */
    suspend fun addPerson(who: ProfileRequest): Answer<Profile> = change(Profile.serializer(), "POST", body(ProfileRequest.serializer(), who), "profiles")
    suspend fun savePerson(id: String, who: ProfileRequest): Answer<Profile> = change(Profile.serializer(), "PUT", body(ProfileRequest.serializer(), who), "profiles", id)

    suspend fun prefs(): Answer<Prefs> = get(Prefs.serializer(), "prefs")
    /** Only what is in [fields] changes, with the press they came from (tallylamp.core.settings.PrefsSaves). */
    suspend fun savePrefs(fields: JsonObject): Answer<Prefs> = send(Prefs.serializer(), "PUT", fields.toString().encodeToByteArray(), "prefs")

    // ---- live ----

    suspend fun home(): Answer<Home> = get(Home.serializer(), "home")
    suspend fun scopes(): Answer<List<Scope>> = reads(Stamped.LIST, { all -> all.filter { it.id.startsWith(OWN_LIST) }.map { it.id to it.stamp } }) { get(ListSerializer(Scope.serializer()), "scopes") }

    /**
     * Rows of the guide: 100 channels and 48 hours at most. [sort]: number, numbers, hand, name, provider, added or watched; without one as this person wants that list.
     * [all] has also what this person hid and what is in no language of theirs. [favs]: first, only or mixed. [bare]: channels without any listings.
     */
    suspend fun guide(
        scope: String, offset: Int = 0, limit: Int = 0, from: Long = 0, hours: Double = 0.0, words: String = "", sort: String = "", all: Boolean = false, favs: String = "",
        bare: Boolean = false,
    ): Answer<GuideWindow> = get(
        GuideWindow.serializer(), "guide",
        query = mapOf("scope" to scope, "offset" to offset, "limit" to limit, "from" to from, "hours" to hours, "q" to words, "sort" to sort, "all" to all, "favs" to favs, "bare" to bare),
    )

    /** Which row of that list a channel is on, by its key or by its number. Refused with 404 when it is on none. */
    suspend fun place(scope: String, channel: String = "", number: Int = 0, sort: String = "", all: Boolean = false, favs: String = ""): Answer<GuidePlace> =
        get(GuidePlace.serializer(), "guide", "place", query = mapOf("scope" to scope, "channel" to channel, "number" to number, "sort" to sort, "all" to all, "favs" to favs))

    /**
     * A whole list with its listings, for a copy on the box: 48 hours and 1,000 channels at most (422 `too_large`). [since] is the [GuideSync.tag] of the
     * copy there is; null is the answer that it is still true. It is not kept here: whoever asks keeps it.
     */
    suspend fun guideSync(scope: String, from: Long = 0, hours: Int = 0, sort: String = "", all: Boolean = false, since: String = "", favs: String = ""): Answer<GuideSync?> {
        val url = url("guide", "sync", query = mapOf("scope" to scope, "from" to from, "hours" to hours, "sort" to sort, "all" to all, "since" to since, "favs" to favs))
        val request = Request.Builder().url(url).header("Accept", "application/json").build()
        return twice { ask<GuideSync?>(request, 30.seconds) { if (it.code == 304) Good(null, same = true) else understand(GuideSync.serializer(), it) } }
    }

    /** What this person hid, with names. [hidden] brings one back. */
    suspend fun hiddenThings(): Answer<Hidden> = get(Hidden.serializer(), "hidden")

    /** Its schedule begins where its archive does. [back]: so many hours before now in any case, for whoever moves it and has to see what was on. */
    suspend fun channel(key: String, back: Int = 0): Answer<ChannelDetail> = get(ChannelDetail.serializer(), "channels", key, query = mapOf("back" to back))
    suspend fun program(channel: String, start: Long): Answer<ProgramDetail> =
        get(ProgramDetail.serializer(), "channels", channel, "program", query = mapOf("start" to start))

    /** Grown-ups: which feed of a channel is tried first; null leaves it to the house again. */
    suspend fun firstFeed(channel: String, source: SourceID?): Answer<Unit> =
        past { if (source == null) tell("DELETE", null, "channels", channel, "first") else tell("PUT", body(FirstVariant.serializer(), FirstVariant(source)), "channels", channel, "first") }

    /** Grown-ups: guides this channel could follow, and which it does. */
    suspend fun listingsFor(channel: String, words: String = ""): Answer<List<GuideOption>> =
        get(ListSerializer(GuideOption.serializer()), "channels", channel, "guide", query = mapOf("q" to words))
    suspend fun follow(channel: String, listings: GuideChoice?): Answer<Unit> =
        past { if (listings == null) tell("DELETE", null, "channels", channel, "guide") else tell("PUT", body(GuideChoice.serializer(), listings), "channels", channel, "guide") }

    /** What a typed number means, best first. */
    override suspend fun numbers(digits: String): Answer<List<Card>> = get(cards, "tune", query = mapOf("n" to digits), deadline = 5.seconds)

    /** [on]: now, today, week or undated. */
    suspend fun games(on: String = "", sport: String = "", words: String = ""): Answer<Events> =
        get(Events.serializer(), "events", query = mapOf("when" to on, "sport" to sport, "q" to words))

    // ---- what the house changes about channels and groups, for grown-ups (docs/API.md, "What a household changes") ----

    /**
     * Any part of a channel: what is null stays as it is, and an empty name or logo and a 0 are the lists' own again. This and [changeChannels] name their change (ChannelsChanged.undo) for [undoChannels].
     */
    suspend fun changeChannel(key: String, set: ChannelChange): Answer<ChannelsChanged> = named("PUT", body(ChannelChange.serializer(), set), "channels", key)

    /** Everything about it as the lists have it. */
    suspend fun restoreChannel(key: String): Answer<ChannelsChanged> = change(ChannelsChanged.serializer(), "DELETE", null, "channels", key)

    /** Many at once, all of it or nothing. With [ChannelsChange.try] it only says how many that would be. */
    suspend fun changeChannels(what: ChannelsChange): Answer<ChannelsChanged> {
        val send: suspend () -> Answer<ChannelsChanged> = { named("POST", body(ChannelsChange.serializer(), what), "channels", "edit") }
        return if (what.`try`) send() else writesInto(what, send)
    }

    /**
     * Gives the channels of one change back what they had: the server leaves alone what was changed again since (409 `changed_since`), and forgets the id after a day (410 `gone`). [of]: the change, for the
     * groups and lists it moved channels in, which this writes as well.
     */
    suspend fun undoChannels(id: String, of: ChannelsChange? = null): Answer<ChannelsChanged> = writesInto(of) { change(ChannelsChanged.serializer(), "POST", null, "channels", "undo", id) }

    /** Asked once, like every press that is given an Undo: sent twice, the second would take the first one's doing for what was there. */
    private suspend fun named(method: String, body: ByteArray, vararg path: String): Answer<ChannelsChanged> =
        past { onItsWay { ask(change(method, body, url(*path, query = mapOf("undo" to true))), DEADLINE) { understand(ChannelsChanged.serializer(), it) } } }

    private suspend fun writesInto(what: ChannelsChange?, send: suspend () -> Answer<ChannelsChanged>): Answer<ChannelsChanged> {
        val (own, house) = (what?.into.orEmpty() + what?.outOf.orEmpty()).partition { it.startsWith(OWN_LIST) }
        val grouped: suspend () -> Answer<ChannelsChanged> = if (house.isEmpty()) send else ({ writes(Stamped.GROUP, house, ::groupStamps, { groupStamps().orNull().orEmpty() }, send) })
        return if (own.isEmpty()) grouped() else writes(Stamped.LIST, own, ::listStamps, { listStamps().orNull().orEmpty() }, grouped)
    }

    /** Every channel the house has changed, those among them that are in no list just now. */
    suspend fun changedChannels(): Answer<List<EditedChannel>> = get(ChannelEdits.serializer(), "channels", "edits").map { it.channels }

    /** Every list that is the house's and not one person's, also what whoever asks has hidden. */
    suspend fun groups(): Answer<Groups> = reads(Stamped.GROUP, { all -> all.groups.map { it.id to it.stamp } }) { get(Groups.serializer(), "groups") }
    suspend fun addGroup(name: String, keys: List<String>, locked: Boolean = false): Answer<Group> =
        change(Group.serializer(), "POST", body(GroupChange.serializer(), GroupChange(name, locked.takeIf { it }, keys)), "groups")
    suspend fun saveGroup(id: String, how: GroupChange): Answer<Group> =
        writes(Stamped.GROUP, listOf(id), ::groupStamps, { mapOf(it.id to it.stamp) }) { change(Group.serializer(), "PUT", body(GroupChange.serializer(), how), "groups", id) }

    /** A group of the house is gone after this; any other has its own name again, and no lock. */
    suspend fun removeGroup(id: String, stamp: String = ""): Answer<Unit> = deletes(Stamped.GROUP, id, stamp, "groups", id)

    /** How this person sorts a list, on every screen, and the order they made by hand. */
    suspend fun sortScope(id: String, how: ScopeChoice): Answer<Unit> = tell("PUT", body(ScopeChoice.serializer(), how), "scopes", id)

    /** Channels by their name, for a wall of logos. */
    suspend fun findChannels(words: String, limit: Int = 60): Answer<List<Card>> =
        get(Results.serializer(), "search", query = mapOf("q" to words, "kind" to "channels", "limit" to limit, "all" to true)).map { it.groups.firstOrNull()?.cards.orEmpty() }

    // ---- films and shows; `shelf` is "films" or "shows" ----

    /** The names in [filters] are those of docs/API.md: sort, genre, decade, rating, lang, uhd, hdr, surround, subs, unseen, house, collection, q. */
    suspend fun browse(shelf: String, filters: Map<String, Any> = emptyMap(), offset: Int = 0, limit: Int = 0): Answer<Browse> =
        get(Browse.serializer(), "browse", shelf, query = filters + mapOf("offset" to offset, "limit" to limit))

    suspend fun shelves(shelf: String): Answer<List<Row>> = get(ListSerializer(Row.serializer()), "shelves", shelf)

    /** [caps]: what this screen can do, so that the page says how each copy plays here. */
    suspend fun title(key: String, caps: Caps? = null): Answer<TitlePage> =
        get(TitlePage.serializer(), "titles", key, query = mapOf("on" to caps?.words().orEmpty()))

    suspend fun search(words: String, all: Boolean = false): Answer<Results> = get(Results.serializer(), "search", query = mapOf("q" to words, "all" to all))

    /** Every one of a kind that a search finds, a page at a time: [kind] is channels, films or shows, and the answer has one group. */
    suspend fun searchAll(kind: String, words: String, offset: Int = 0, limit: Int = 0, all: Boolean = false): Answer<Results> =
        get(Results.serializer(), "search", query = mapOf("q" to words, "kind" to kind, "offset" to offset, "limit" to limit, "all" to all))

    /** Without a source the choice is the server's again. */
    suspend fun pickCopy(title: String, source: SourceID?): Answer<Unit> =
        if (source == null) tell("DELETE", null, "titles", title, "copy") else tell("PUT", body(CopyChoice.serializer(), CopyChoice(source)), "titles", title, "copy")

    /** Brings a film or an episode into the house. */
    suspend fun bringIn(title: String): Answer<FilmStatus> = send(FilmStatus.serializer(), "POST", null, "titles", title, "fetch")
    suspend fun stopBringingIn(title: String): Answer<Unit> = tell("DELETE", null, "titles", title, "fetch")

    // ---- subtitles the house keeps beside a film or an episode ----

    suspend fun subtitles(title: String): Answer<Subtitles> = get(Subtitles.serializer(), "titles", title, "subtitles")

    /** Grown-ups, as all that changes them. It is larger than any other question, and a phone may be in the same network. */
    suspend fun addSubtitles(title: String, file: SubtitleUpload): Answer<Subtitle> = send(Subtitle.serializer(), "POST", body(SubtitleUpload.serializer(), file), "titles", title, "subtitles", deadline = 60.seconds)

    /** Asks the service on the internet. [lang]: two letters, "all", or "" for those of the person. [source]: the copy that plays, which an offer may be made for. */
    suspend fun findSubtitles(title: String, lang: String = "", source: SourceID = ""): Answer<SubtitleOffers> =
        get(SubtitleOffers.serializer(), "titles", title, "subtitles", "find", query = mapOf("lang" to lang, "source" to source), deadline = 30.seconds)
    suspend fun fetchSubtitles(title: String, offer: String): Answer<Subtitle> = send(Subtitle.serializer(), "POST", body(SubtitleFetch.serializer(), SubtitleFetch(offer)), "titles", title, "subtitles", "find", deadline = 30.seconds)
    suspend fun removeSubtitles(id: Long): Answer<Unit> = tell("DELETE", null, "subtitles", id.toString())

    // ---- what somebody keeps ----

    suspend fun library(): Answer<Library> = get(Library.serializer(), "library")

    /** [playable]: only what can still be played, or all of it; null is as the person has it (Prefs.historyPlayable). */
    suspend fun history(before: Long = 0, playable: Boolean? = null): Answer<History> =
        get(History.serializer(), "history", query = mapOf("before" to before, "playable" to playable?.let { if (it) "1" else "0" }))
    suspend fun taste(): Answer<Taste> = get(Taste.serializer(), "taste")
    suspend fun lists(): Answer<List<Scope>> = reads(Stamped.LIST, { all -> all.map { it.id to it.stamp } }) { get(ListSerializer(Scope.serializer()), "lists") }
    suspend fun reminders(): Answer<List<Reminder>> = get(ListSerializer(Reminder.serializer()), "reminders")

    suspend fun favorite(key: String, on: Boolean): Answer<Unit> = mark("favorites", key, on)
    suspend fun orderFavorites(keys: List<String>): Answer<Unit> = tell("PUT", body(KeyOrder.serializer(), KeyOrder(keys)), "favorites")

    /** A film, a show, or a program as "<channel>@<start>". */
    suspend fun watchlist(key: String, on: Boolean): Answer<Unit> = mark("watchlist", key, on)

    /** Everything of a kind at once: films, shows, programs or all. The house keeps for a day what that took. */
    /** Exactly these leave the page, each in its own list, and [undo] of the answer's id brings back what went and nothing else. Asked once. */
    suspend fun removeListed(what: WatchlistRemove): Answer<WatchlistRemoved> =
        past { onItsWay { ask(change("POST", body(WatchlistRemove.serializer(), what), url("watchlist", "remove")), DEADLINE) { understand(WatchlistRemoved.serializer(), it) } } }
    suspend fun emptyWatchlist(kind: String): Answer<WatchlistEmptied> = send(WatchlistEmptied.serializer(), "DELETE", null, "watchlist", query = mapOf("kind" to kind))
    suspend fun restoreWatchlist(kind: String): Answer<WatchlistEmptied> = send(WatchlistEmptied.serializer(), "POST", null, "watchlist", "restore", query = mapOf("kind" to kind))
    suspend fun seen(key: String, on: Boolean): Answer<Unit> = mark("seen", key, on)
    suspend fun seen(keys: List<String>, on: Boolean): Answer<Unit> = tell("PUT", body(SeenRequest.serializer(), SeenRequest(keys, on)), "seen")
    // The same with a way back (docs/API.md, "Undo"): the answer names the press, and [undo] gives back all that it wrote over, as the house had it.

    suspend fun seenUndoable(key: String, on: Boolean): Answer<Undoable> = past { undoable(if (on) "PUT" else "DELETE", null, "seen", key) }
    suspend fun seenUndoable(keys: List<String>, on: Boolean): Answer<Undoable> = past { undoable("PUT", body(SeenRequest.serializer(), SeenRequest(keys, on)), "seen") }
    suspend fun unwatchUndoable(key: String): Answer<Undoable> = past { undoable("DELETE", null, "watchlist", key) }
    suspend fun unfavoriteUndoable(key: String): Answer<Undoable> = past { undoable("DELETE", null, "favorites", key) }
    suspend fun undo(press: String): Answer<Unit> = tell("POST", null, "undo", press)

    /** Asked once: sent twice, the second would take the first one's doing for what was there. A house that knows no Undo says nothing, and then there is none to offer. */
    private suspend fun undoable(method: String, body: ByteArray?, vararg path: String): Answer<Undoable> =
        ask(change(method, body, url(*path, query = mapOf("undo" to true))), DEADLINE) { if (it.code == 204) Good(Undoable("")) else understand(Undoable.serializer(), it) }

    suspend fun hidden(key: String, on: Boolean): Answer<Unit> = mark("hidden", key, on)
    suspend fun hidden(keys: List<String>, on: Boolean): Answer<Unit> = tell("PUT", body(HideRequest.serializer(), HideRequest(keys, on)), "hidden")
    suspend fun follow(team: String, on: Boolean): Answer<Unit> = mark("follows", team, on)

    /** [verdict]: "more", "less", or null to take it back. */
    suspend fun judge(key: String, verdict: String?): Answer<Unit> =
        if (verdict == null) mark("taste", key, false) else tell("PUT", body(TasteChoice.serializer(), TasteChoice(verdict)), "taste", key)

    /** Takes it out of Continue watching. */
    suspend fun forgetPlace(key: String): Answer<Unit> = tell("DELETE", null, "progress", key)
    suspend fun forgetHistory(entry: Long): Answer<Unit> = tell("DELETE", null, "history", entry.toString())
    suspend fun forgetAllHistory(): Answer<Unit> = tell("DELETE", null, "history")
    suspend fun remind(key: String, reminder: ReminderRequest): Answer<Unit> = tell("PUT", body(ReminderRequest.serializer(), reminder), "reminders", key)
    suspend fun forgetReminder(key: String): Answer<Unit> = tell("DELETE", null, "reminders", key)

    suspend fun addList(name: String, keys: List<String>): Answer<Scope> = send(Scope.serializer(), "POST", body(ListRequest.serializer(), ListRequest(name, keys)), "lists")
    suspend fun saveList(id: String, name: String, keys: List<String>): Answer<Scope> = send(Scope.serializer(), "PUT", body(ListRequest.serializer(), ListRequest(name, keys)), "lists", id)

    /** The house takes a list as a whole, so it is read right before it is written: what another screen has put into it, or what it is called there since, stays. */
    suspend fun editList(id: String, name: String? = null, how: (List<String>) -> List<String>): Answer<Scope> = edits(Stamped.LIST, id, ::lists) { all ->
        all.firstOrNull { it.id.removePrefix(OWN_LIST) == id.removePrefix(OWN_LIST) }?.let { was ->
            saveList(id, name ?: was.name, how(was.keys)).also { if (it is Good) notes(Stamped.LIST, id, was.stamp, it.value.stamp) }
        } ?: Failed.Refused(404, "gone", "That list doesn't exist anymore.")
    }

    /** A deletion carries the [stamp] of what was pressed on: the house keeps what was changed since, and says so. */
    suspend fun removeList(id: String, stamp: String = ""): Answer<Unit> = deletes(Stamped.LIST, id, stamp, "lists", id)

    // ---- recordings ----

    suspend fun recordings(): Answer<List<Recording>> = reads(Stamped.RECORDING, { all -> all.map { it.id to it.stamp } }) { get(ListSerializer(Recording.serializer()), "recordings") }
    suspend fun record(request: RecordRequest): Answer<Recording> = writesRecording(null) { change(Recording.serializer(), "POST", body(RecordRequest.serializer(), request), "recordings") }
    /** The same with times of one's own, or a change of one that is planned (grown-ups). What is not said stays as it is, or is as the house has it. */
    suspend fun record(write: RecordWrite): Answer<Recording> = writesRecording(null) { change(Recording.serializer(), "POST", body(RecordWrite.serializer(), write), "recordings") }
    suspend fun saveRecording(id: Long, write: RecordWrite): Answer<Recording> = writesRecording(id) { change(Recording.serializer(), "PUT", body(RecordWrite.serializer(), write), "recordings", id.toString()) }
    /** A form's change of one that is there: [how] is given it as the house has it now, so that only what was changed in the form is laid over that. */
    suspend fun editRecording(id: Long, how: (Recording?) -> RecordWrite): Answer<Recording> = edits(Stamped.RECORDING, id, ::recordings) { all ->
        val was = all.firstOrNull { it.id == id }
        change(Recording.serializer(), "PUT", body(RecordWrite.serializer(), how(was)), "recordings", id.toString()).also { if (it is Good && was != null) notes(Stamped.RECORDING, id, was.stamp, it.value.stamp) }
    }
    suspend fun stopRecording(id: Long): Answer<Recording> = writesRecording(id) { change(Recording.serializer(), "POST", null, "recordings", id.toString(), "stop") }
    suspend fun keepRecording(id: Long, keep: Boolean): Answer<Recording> =
        writesRecording(id) { change(Recording.serializer(), "PUT", body(KeepRequest.serializer(), KeepRequest(keep)), "recordings", id.toString(), "keep") }

    /** After how many days a single one goes by itself: 0 as the house has it, -1 never. */
    suspend fun recordingGoes(id: Long, days: Int): Answer<Recording> =
        writesRecording(id) { change(Recording.serializer(), "PUT", body(GoesRequest.serializer(), GoesRequest(days)), "recordings", id.toString(), "goes") }
    suspend fun removeRecording(id: Long, stamp: String = ""): Answer<Unit> = deletes(Stamped.RECORDING, id, stamp, "recordings", id.toString())
    suspend fun series(): Answer<List<Series>> = reads(Stamped.SERIES, { all -> all.map { it.id to it.stamp } }) { get(ListSerializer(Series.serializer()), "series") }
    suspend fun trySeries(rule: SeriesRule): Answer<SeriesTry> = change(SeriesTry.serializer(), "POST", body(SeriesRule.serializer(), rule), "series", "try")
    suspend fun addSeries(rule: SeriesRule): Answer<Series> = change(Series.serializer(), "POST", body(SeriesRule.serializer(), rule), "series")
    suspend fun saveSeries(id: Long, rule: SeriesRule): Answer<Series> = writes(Stamped.SERIES, listOf(id), { series().map { all -> all.associate { "${it.id}" to it.stamp } } }, { mapOf("${it.id}" to it.stamp) }) {
        change(Series.serializer(), "PUT", body(SeriesRule.serializer(), rule), "series", id.toString())
    }
    /** The same for a rule, which the house takes whole. */
    suspend fun editSeries(id: Long, how: (SeriesRule?) -> SeriesRule): Answer<Series> = edits(Stamped.SERIES, id, ::series) { all ->
        val was = all.firstOrNull { it.id == id }
        change(Series.serializer(), "PUT", body(SeriesRule.serializer(), how(was?.rule)), "series", id.toString()).also { if (it is Good && was != null) notes(Stamped.SERIES, id, was.stamp, it.value.stamp) }
    }
    suspend fun endSeries(id: Long, stamp: String = ""): Answer<Unit> = deletes(Stamped.SERIES, id, stamp, "series", id.toString())
    suspend fun findSeries(words: String): Answer<SeriesFind> = get(SeriesFind.serializer(), "series", "find", query = mapOf("q" to words))

    /** One that the rule leaves out, all the same. */
    suspend fun recordShowing(series: Long, start: Long): Answer<Recording> =
        writesRecording(null) { change(Recording.serializer(), "POST", body(SeriesRecord.serializer(), SeriesRecord(start)), "series", series.toString(), "record") }

    // ---- playing and the line ----

    override suspend fun play(request: PlayRequest, deadline: Duration): PlayAnswer =
        first?.invoke()?.let { PlayAnswer.Not(it) } ?: aName().let { opens(it, body(PlayRequest.serializer(), request.copy(ask = it)), deadline, "play") }

    override suspend fun seek(session: String, request: SeekRequest, deadline: Duration): PlayAnswer =
        aName().let { opens(it, body(SeekRequest.serializer(), request.copy(ask = it)), deadline, "play", session, "seek") }

    override suspend fun beat(session: String, beat: Beat): Answer<BeatReply> =
        send(BeatReply.serializer(), "POST", body(Beat.serializer(), beat), "play", session, "beat", deadline = 8.seconds)

    /** Ends a session with its last beat, so that the place is saved with it. */
    override suspend fun end(session: String, last: Beat?): Answer<Unit> =
        tell("POST", last?.let { body(Beat.serializer(), it) }, "play", session, query = mapOf("end" to 1), deadline = 8.seconds)

    /** What can stand next to what plays on this screen under [session], or why nothing can. */
    suspend fun beside(session: String): Answer<Beside> = get(Beside.serializer(), "play", session, "beside")

    /** This screen watches privately from now on, or not any more. Refused for a child's (403 `kid_screen`). */
    suspend fun private(on: Boolean): Answer<Unit> = tell("PUT", body(PrivateRequest.serializer(), PrivateRequest(on)), "private")

    override suspend fun now(): Answer<Long> = get(Boot.serializer(), "boot", deadline = 6.seconds).map { it.now }

    override suspend fun line(): Answer<Line> = get(Line.serializer(), "line", deadline = 6.seconds)

    /** [holder] is Line.holder as it was shown: somebody else by now is not stopped. */
    suspend fun stopLine(holder: String): Answer<Unit> = tell("POST", body(LineStop.serializer(), LineStop(holder)), "line", "stop")
    suspend fun giveBack(holder: String): Answer<LineBack> = send(LineBack.serializer(), "POST", body(LineStop.serializer(), LineStop(holder)), "line", "back")
    override suspend fun reply(prompt: String, option: String): Answer<Unit> = tell("POST", body(PromptAnswer.serializer(), PromptAnswer(option)), "prompts", prompt)

    suspend fun screens(): Answer<List<Screen>> = get(ListSerializer(Screen.serializer()), "screens")
    /** What this app wrote down about itself, for whoever looks after the house. Only a screen's own log is taken. */
    suspend fun leaveLog(screen: String, about: String, text: String): Answer<ScreenLog> =
        send(ScreenLog.serializer(), "POST", body(ScreenLogRequest.serializer(), ScreenLogRequest(about, text)), "screens", screen, "logs", deadline = 30.seconds)
    suspend fun editScreen(screen: String, edit: ScreenEdit): Answer<Unit> = past { tell("PUT", body(ScreenEdit.serializer(), edit), "screens", screen) }
    suspend fun command(screen: String, command: Command): Answer<Unit> = tell("POST", body(Command.serializer(), command), "screens", screen, "command")

    // ---- what this app keeps for its screen (docs/API.md, "A screen's own settings") ----

    /** [ScreenConfig.rev] is 0 when nothing is kept yet. */
    override suspend fun config(screen: String): Answer<ScreenConfig> = get(ScreenConfig.serializer(), "screens", screen, "config")

    /** Refused with [CHANGED] when somebody else has written since [ScreenConfigWrite.rev]: read them again, and put the two together. */
    override suspend fun saveConfig(screen: String, write: ScreenConfigWrite): Answer<ScreenConfig> =
        send(ScreenConfig.serializer(), "PUT", body(ScreenConfigWrite.serializer(), write), "screens", screen, "config")

    /** Grown-ups: the screens whose settings can be copied. */
    suspend fun configs(): Answer<List<ScreenSetup>> = get(ListSerializer(ScreenSetup.serializer()), "screens", "configs")

    // ---- the house, for grown-ups ----

    suspend fun houseSettings(): Answer<House> = get(House.serializer(), "house")
    /** [was]: what [house] was made from, and then only what differs from it is sent. */
    suspend fun saveHouse(house: House, was: House? = null): Answer<House> = change(House.serializer(), "PUT", body(House.serializer(), house, was), "house")

    /** Reads the provider's lists and guide anew. */
    suspend fun refresh(): Answer<Unit> = past { tell("POST", null, "house", "refresh") }
    suspend fun guides(): Answer<Guides> = get(Guides.serializer(), "guides")

    /** [GuideRequest.on] and [GuideRequest.name]: what is left out stays as it is. A new one, by its address or from the offers, is for a phone. */
    suspend fun saveGuide(id: String, change: GuideRequest): Answer<Guides> = change(Guides.serializer(), "PUT", body(GuideRequest.serializer(), change), "guides", id)

    /** Its server is asked now, at most every ten minutes. */
    suspend fun checkGuide(id: String): Answer<Guides> = change(Guides.serializer(), "POST", null, "guides", id, "check")
    suspend fun removeGuide(id: String): Answer<Unit> = past { tell("DELETE", null, "guides", id) }
    suspend fun lineLog(before: Long = 0): Answer<LineLog> = get(LineLog.serializer(), "line", "log", query = mapOf("before" to before))

    // ---- services on the internet; a grown-up's own account, and the house's ----

    suspend fun services(): Answer<Services> = get(Services.serializer(), "services")

    /** The key itself is typed on a phone; here it is only turned on and off what the house does with it. */
    suspend fun saveSubtitleService(edit: SubtitleServiceEdit): Answer<Services> = change(Services.serializer(), "PUT", body(SubtitleServiceEdit.serializer(), edit), "services", "opensubtitles", deadline = 30.seconds)
    suspend fun removeSubtitleService(): Answer<Unit> = past { tell("DELETE", null, "services", "opensubtitles") }
    suspend fun trakt(): Answer<Trakt> = get(Trakt.serializer(), "trakt")
    suspend fun connectTrakt(): Answer<Trakt> = send(Trakt.serializer(), "POST", null, "trakt", "connect", deadline = 30.seconds)

    /** Nobody waits for the code any more. */
    suspend fun forgetTraktCode(): Answer<Unit> = tell("DELETE", null, "trakt", "connect")
    suspend fun saveTrakt(edit: TraktEdit): Answer<Trakt> = send(Trakt.serializer(), "PUT", body(TraktEdit.serializer(), edit), "trakt")
    suspend fun syncTrakt(): Answer<Unit> = tell("POST", null, "trakt", "sync")
    suspend fun leaveTrakt(): Answer<TraktGone> = send(TraktGone.serializer(), "DELETE", null, "trakt", deadline = 30.seconds)

    // ---- addresses ----

    /** The TV app this house has to give (Boot.app). It takes no sign-in, because one that is too old has to update before it can. */
    val app: HttpUrl get() = url("app", "tallylamp.apk")

    /** A page of the web app, for a QR code: what is a chore on a TV is done on a phone. */
    fun page(path: String): HttpUrl = requireNotNull(address.resolve(path.trimStart('/'))) { "no page of this house: $path" }

    /** Where an address in an answer leads, such as [Session.url]. Null for one that is none, or none for the web: whoever plays it says so in a sentence, as of any other that brings nothing. */
    fun media(url: String): HttpUrl? = address.resolve(url)

    /** A picture at the size it is shown at, one of the sizes the server makes. */
    fun image(id: String, pixels: Int): HttpUrl =
        address.newBuilder().addPathSegment("img").addPathSegment(id).addPathSegment((widths.firstOrNull { it >= pixels } ?: widths.last()).toString()).build()

    /** Where a phone lets this screen in: what the QR code beside the code says. */
    override fun approveAt(code: String): HttpUrl = address.newBuilder().addPathSegment("pair").addQueryParameter("code", code).build()

    // ---- the event stream ----

    private val listening = http.newBuilder().readTimeout(0, TimeUnit.SECONDS).connectTimeout(5, TimeUnit.SECONDS).build()

    override fun lines(last: String?): Flow<String> = callbackFlow {
        val request = Request.Builder().url(url("stream")).header("Accept", "text/event-stream")
        if (last != null) request.header("Last-Event-ID", last)
        val call = listening.newCall(request.build())
        launch(Dispatchers.IO) {
            try {
                call.execute().use { response ->
                    if (!response.isSuccessful) throw NotLetIn(refusal(response))
                    val source = response.body.source()
                    while (true) send(source.readUtf8Line() ?: break)
                }
                close()
            } catch (e: IOException) {
                close(e)
            }
        }
        awaitClose { call.cancel() }
    }

    // ---- how it is asked ----

    private val cards = ListSerializer(Card.serializer())

    /** Answers by address, with the tag the server gave them: asked again, it says "the same" instead of sending them. */
    private class Had(val tag: String, val value: Any?)
    private val kept = object : LinkedHashMap<String, Had>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, Had>) = size > KEPT
    }

    private fun url(vararg path: String, query: Map<String, Any?> = emptyMap()): HttpUrl {
        val to = address.newBuilder().addPathSegment("api")
        for (part in path) to.addPathSegment(part) // the slashes in an episode's key are not the path's
        for ((name, value) in query) when (value) {
            null, "", 0, 0L, 0.0, false -> Unit
            true -> to.addQueryParameter(name, "1")
            else -> to.addQueryParameter(name, value.toString())
        }
        return to.build()
    }

    private fun <T> body(type: KSerializer<T>, value: T): ByteArray = WireJson.encodeToString(type, value).encodeToByteArray()
    private fun <T> body(type: KSerializer<T>, value: T, was: T?): ByteArray = if (was == null) body(type, value) else changedFields(type, was, value).toString().encodeToByteArray()

    private suspend fun <T> get(type: DeserializationStrategy<T>, vararg path: String, query: Map<String, Any?> = emptyMap(), deadline: Duration = DEADLINE): Answer<T> {
        val url = url(*path, query = query)
        val name = url.toString()
        val had = synchronized(kept) { kept[name] }
        val request = Request.Builder().url(url).header("Accept", "application/json")
        if (had != null) request.header("If-None-Match", had.tag)
        return twice {
            ask(request.build(), deadline) { response ->
                if (had != null && response.code == 304) {
                    @Suppress("UNCHECKED_CAST") // it was read from this address, with this type
                    Good(had.value as T, same = true)
                } else {
                    val answer = understand(type, response)
                    val tag = response.header("ETag")
                    if (answer is Good && tag != null) synchronized(kept) { kept[name] = Had(tag, answer.value) }
                    answer
                }
            }
        }
    }

    private fun change(method: String, body: ByteArray?, url: HttpUrl): Request =
        // Changing requests carry JSON even when there is nothing to say: a form on another site cannot send that.
        Request.Builder().url(url).header("Accept", "application/json").header("Origin", origin).method(method, (body ?: EMPTY).toRequestBody(JSON)).build()

    private suspend fun <T> send(type: DeserializationStrategy<T>, method: String, body: ByteArray?, vararg path: String, query: Map<String, Any?> = emptyMap(), deadline: Duration = DEADLINE): Answer<T> {
        val request = change(method, body, url(*path, query = query))
        return onItsWay { if (method == "PUT") twice { ask(request, deadline) { understand(type, it) } } else ask(request, deadline) { understand(type, it) } }
    }

    private val writes = MutableStateFlow(0)

    /** A change that looks first, counted from its first question on: whoever comes next is not chosen between the look and the change. */
    suspend fun <T> inOneGo(looksThenTells: suspend () -> T): T = onItsWay(looksThenTells)

    private suspend fun <T> onItsWay(tells: suspend () -> T): T {
        writes.update { it + 1 }
        return try {
            tells()
        } finally {
            writes.update { it - 1 }
        }
    }

    /** Everything that somebody has changed is answered, or [atMost] has passed: whoever comes next is not taken for them. */
    suspend fun settles(atMost: Duration = 3.seconds) {
        withTimeoutOrNull(atMost) { writes.first { it == 0 } }
    }

    /** The same for what somebody changes, which may ask for a PIN first. */
    private suspend fun <T> change(type: DeserializationStrategy<T>, method: String, body: ByteArray?, vararg path: String, deadline: Duration = DEADLINE): Answer<T> = past { send(type, method, body, *path, deadline = deadline) }

    private suspend fun tell(method: String, body: ByteArray?, vararg path: String, query: Map<String, Any?> = emptyMap(), deadline: Duration = DEADLINE): Answer<Unit> {
        val request = change(method, body, url(*path, query = query))
        val read = { r: Response -> if (r.isSuccessful) Good(Unit) else refusal(r) }
        return onItsWay { if (method == "POST") ask(request, deadline, read = read) else twice { ask(request, deadline, read = read) } }
    }

    private suspend fun mark(shelf: String, key: String, on: Boolean) = past { tell(if (on) "PUT" else "DELETE", null, shelf, key) }

    /** A screen has one session, so asking twice opens one thing. */
    private suspend fun opens(ask: String, body: ByteArray, deadline: Duration, vararg path: String): PlayAnswer {
        val request = change("POST", body, url(*path))
        val answer = try {
            twice {
                ask<PlayAnswer>(request, deadline) { r ->
                    if (r.code == 409) understand(Conflict.serializer(), r, 409).map { PlayAnswer.Asked(it) }
                    else understand(Session.serializer(), r).map { PlayAnswer.Playing(it) }
                }
            }
        } catch (e: CancellationException) {
            endUnheard(ask)
            throw e
        }
        if (answer is Failed.Unreachable) endUnheard(ask)
        return when (answer) {
            is Good -> answer.value
            is Failed -> PlayAnswer.Not(answer)
        }
    }

    /** The answer may have crossed with the press that took the question back. Nobody will hear of that session, and it would hold the line: it is ended by the name it was asked for with. */
    private fun endUnheard(ask: String) {
        questions.newCall(change("POST", null, url("play", ask, query = mapOf("end" to 1)))).enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) = Unit // the server ends it by itself after 30 s
            override fun onResponse(call: Call, response: Response) = response.close()
        })
    }

    /** A box that has just woken up fails once and then works. What was only late is not asked again: it had its time. */
    private suspend fun <T> twice(ask: suspend () -> Answer<T>): Answer<T> {
        val first = ask()
        if (first !is Failed.Unreachable || first.late) return first
        delay(300.milliseconds)
        return ask()
    }

    private suspend fun <T> ask(request: Request, deadline: Duration, read: (Response) -> Answer<T>): Answer<T> =
        suspendCancellableCoroutine { waiting ->
            val call = questions.newCall(request)
            call.timeout().timeout(deadline.inWholeMilliseconds, TimeUnit.MILLISECONDS)
            waiting.invokeOnCancellation { call.cancel() }
            call.enqueue(Reading(waiting, read))
        }

    private class Reading<T>(
        private val waiting: CancellableContinuation<Answer<T>>,
        private val read: (Response) -> Answer<T>,
    ) : Callback {
        override fun onFailure(call: Call, e: IOException) = say(if (e is InterruptedIOException) TOO_LATE else NOBODY)
        override fun onResponse(call: Call, response: Response) = say(
            try {
                response.use(read)
            } catch (e: IOException) { // it broke off in the middle
                if (e is InterruptedIOException) TOO_LATE else NOBODY
            },
        )

        private fun say(answer: Answer<T>) = waiting.resume(answer) { _, _, _ -> }
    }

    /** What was answered, as text. Null when it goes on for longer than any answer of the house: something else answers at this address, and all the memory of a box would not hold it. */
    private fun textOf(response: Response): String? {
        val body = response.body
        val source = body.source()
        if (source.request(LONGEST + 1)) return null
        return source.readString(body.contentType()?.charset() ?: Charsets.UTF_8)
    }

    private fun <T> understand(type: DeserializationStrategy<T>, response: Response, good: Int = 0): Answer<T> {
        if (!response.isSuccessful && response.code != good) return refusal(response)
        val text = textOf(response) ?: return Failed.Garbled(response.code, "not_json", STRANGER)
        return try {
            Good(WireJson.decodeFromString(type, text))
        } catch (_: SerializationException) {
            // Which of the two it is, only the first letter tells: a page of somebody else's, or an answer from another time.
            if (text.trimStart().firstOrNull() in listOf('{', '[')) Failed.Garbled(response.code, "not_understood", "This app and your server don't understand each other. One of them needs an update.")
            else Failed.Garbled(response.code, "not_json", STRANGER)
        }
    }

    private fun refusal(response: Response): Failed {
        val text = textOf(response) ?: return Failed.Garbled(response.code, "not_json", STRANGER)
        val said = try {
            WireJson.decodeFromString(Error.serializer(), text).error
        } catch (_: SerializationException) {
            return Failed.Garbled(response.code, "not_json", STRANGER)
        }
        refused(said.code)
        return Failed.Refused(response.code, said.code, said.message, response.header("Retry-After")?.toLongOrNull()?.seconds, said.key)
    }

    companion object {
        /** The widths the server makes pictures in (docs/API.md). */
        val widths = listOf(96, 160, 240, 360, 500, 780, 1280)

        /** The code of a refusal: somebody else wrote these settings since they were read. */
        const val CHANGED = "changed"

        private const val KEPT = 64

        /** For a request that may have to be ended without its answer (PlayRequest.ask). */
        private fun aName() = Random.nextLong(Long.MAX_VALUE).toString(36)

        /** Bytes. The longest answer there is, a thousand channels with two days of listings, is a few million. */
        private const val LONGEST = 32L shl 20
        private val DEADLINE = 15.seconds
        private val JSON = "application/json".toMediaType()
        private val EMPTY = "{}".encodeToByteArray()
        private const val STRANGER = "Something between here and Tallylamp answered instead of it. Check the address."
        private val NOBODY = Failed.Unreachable(Failed.GONE, "Can't reach Tallylamp. Check that it's running and that this TV is on your home network.")
        private val TOO_LATE = Failed.Unreachable(Failed.LATE, "Tallylamp is taking too long to answer. Try again in a moment.")

        /**
         * What somebody typed as the address of the house: "192.168.1.5", "tallylamp.local:9292" or a whole URL. In the order in
         * which they are worth trying; empty when it is no address.
         */
        fun addresses(typed: String): List<HttpUrl> {
            val text = typed.trim().trimEnd('/')
            val scheme = text.substringBefore("://", "")
            val rest = text.substringAfter("://")
            fun at(scheme: String, port: Int? = null): HttpUrl? =
                "$scheme://$rest/".toHttpUrlOrNull()?.let { if (port == null) it else it.newBuilder().port(port).build() }
            val ported = Regex(""":\d+$""").containsMatchIn(rest.substringBefore('/'))
            return when {
                rest.isEmpty() -> emptyList()
                scheme.isNotEmpty() -> listOf(at(scheme))
                ported -> listOf(at("http"), at("https"))
                else -> listOf(at("http", PORT), at("http"), at("https"))
            }.filterNotNull()
        }

        /** Where the server listens when nobody said otherwise. */
        const val PORT = 9292
    }
}

/** What is deleted by the stamp of what was pressed on. */
enum class Stamped { RECORDING, SERIES, LIST, GROUP }

/** Asks for a PIN where the house wants one, and says whether it was given: then the same request goes out once more. */
fun interface Doorkeeper {
    suspend fun opens(no: Failed.Refused): Boolean
}

/** The same as words, for [HouseClient.title] (docs/API.md, `on`). */
internal fun Caps.words(): String = buildList {
    if (mse) add("mse")
    if (nativeHls) add("hls")
    if (hevc) add("hevc")
    if (hevc10) add("hevc10")
    if (av1) add("av1")
    if (ac3) add("ac3")
    if (eac3) add("eac3")
    if (hdr) add("hdr")
    if (mapsHdr) add("maps")
    if (dv) add("dv")
    if (mkv) add("mkv")
    if (ts) add("ts")
    if (dts) add("dts")
    if (truehd) add("truehd")
    if (mp2) add("mp2")
    if (pictures) add("pictures")
    if (interlaced) add("interlaced")
    if (avc10) add("avc10")
    addAll(codecs)
    if (channels > 0) add("c$channels")
    if (maxHeight > 0) add("h$maxHeight")
    if (tallest > 0) add("t$tallest")
}.joinToString(".")
