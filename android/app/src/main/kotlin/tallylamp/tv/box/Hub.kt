package tallylamp.tv.box

import kotlinx.coroutines.withTimeoutOrNull
import coil3.ImageLoader
import coil3.memory.MemoryCache
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import android.util.Log
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.distinctUntilChangedBy
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import okhttp3.HttpUrl
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Of
import tallylamp.core.guide.favsOf
import tallylamp.core.guide.sortOf
import tallylamp.core.house.EventLink
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.Lineup
import tallylamp.core.house.around
import tallylamp.core.locks.Door
import tallylamp.core.locks.at
import tallylamp.core.locks.ends
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.PrefsSaves
import tallylamp.core.settings.with
import tallylamp.core.tune.Ring
import tallylamp.core.tune.TuneSettings
import tallylamp.core.tune.Tuner
import tallylamp.core.wire.Boot
import tallylamp.core.wire.Card
import tallylamp.core.wire.Line
import tallylamp.core.wire.LockOpen
import tallylamp.core.wire.LockRules
import tallylamp.core.wire.Locks
import tallylamp.core.wire.Prefs
import tallylamp.core.wire.Undoable
import tallylamp.tv.kit.Gallery
import tallylamp.tv.kit.Notices
import tallylamp.tv.locks.LockDesk
import tallylamp.tv.cards.Catalogue
import tallylamp.tv.play.soundOut

/** How this screen stands with its house. */
sealed interface Standing {
    /** Nobody has answered yet. What is on the box is shown, and a channel comes on all the same. */
    data object Asking : Standing

    /** The server is new, and nobody has set it up. */
    data object NotSetUp : Standing

    /** This screen has to be let in. */
    data object SignedOut : Standing

    /** It is in, and wants a grown-up's PIN before anything of the house is seen. */
    data object Closed : Standing

    /** It is in, and somebody has to say who is watching. */
    data object NoPerson : Standing
    data object In : Standing

    /** This app is too old for the house, and there is a newer one or not. */
    data object TooOld : Standing
}

/**
 * The house at one address, for as long as this app belongs to it: everything that talks to it, and what it said last. Pages read from here and ask [client] for what is theirs; what plays is
 * [tuner]'s. It outlives the activity, because the last word about a place is said when that is gone already.
 */
class Hub(private val tv: Tv, val address: HttpUrl) {
    private val scope = CoroutineScope(tv.scope.coroutineContext + SupervisorJob(tv.scope.coroutineContext.job))
    val client = HouseClient(address, tv.files.cookies, tv.http)
    val link = EventLink(client)
    val tuner = Tuner(scope, client, tv.player, link.events, tv.files.memory, BoxClock, who = tv.known.person) { tv.probe.caps(soundOut(tv.settings.now)) }

    private val booted = MutableStateFlow<Boot?>(null)

    /** What the house said as the app came up: who is here, what this screen is called, what can be done. */
    val boot: StateFlow<Boot?> = booted.asStateFlow()
    val prefs: Prefs? get() = booted.value?.prefs

    private val stands = MutableStateFlow<Standing>(Standing.Asking)
    val standing: StateFlow<Standing> = stands.asStateFlow()

    /** Why nobody answers, when that is so for longer than a moment. */
    private val silent = MutableStateFlow<Failed?>(null)
    val away: StateFlow<Failed?> = silent.asStateFlow()

    private val lineIs = MutableStateFlow<Line?>(null)
    val line: StateFlow<Line?> = lineIs.asStateFlow()

    private val news = MutableSharedFlow<String>(extraBufferCapacity = 32)

    /** How often the house has told of a change, or this screen made one. */
    private var told = 0

    /**
     * What somebody keeps was changed, here or on another screen: "favorites", "recordings" and so on (Changed.what), "catalog" when the lists are new, "all" when something may have
     * been missed. A page asks again for what it shows.
     */
    val changed: SharedFlow<String> = news.asSharedFlow()

    private val asks = Channel<Unit>(Channel.CONFLATED)
    private val saves = PrefsSaves(scope, System::currentTimeMillis, { client.savePrefs(it) }) { no, back ->
        booted.value = booted.value?.let { b -> b.copy(prefs = b.prefs?.with(back)) }
        tv.player.adjust()
        tv.notices.say(no.say, Notices.Kind.WARN)
    }
    private var unkeptSaid = false
    private var listening: Job? = null
    private var awake = false

    val gallery = Gallery(
        // A wall shows eighteen posters, and these are eight walls. A box has little memory, and the disk has the rest.
        ImageLoader.Builder(tv.app).components { add(OkHttpNetworkFetcherFactory(callFactory = { client.http })) }.memoryCache { MemoryCache.Builder().maxSizeBytes(48L shl 20).build() }.build(),
    ) { id, pixels -> client.image(id, pixels).toString() }

    private val lists = MutableStateFlow<Lineup?>(null)

    /** The channels Up and Down go through, with what is on them. Null until the house has given it; then the tuner goes by the neighbours the server names. */
    val lineup: StateFlow<Lineup?> = lists.asStateFlow()

    /** What the pages about films, games and what somebody keeps have asked, and what was said on them. */
    val catalogue by lazy { Catalogue(tv, this, scope) }

    /** The app has begun, and the house has not been told yet: what a PIN had opened until then is over with it. */
    private var begins = false

    /** Watching privately is over with this start, and the house has not been told yet. It is over here already: nothing on the screen says otherwise, and nothing plays before the house has heard it. */
    private var unhides = false

    /** One conversation at a time about who is here, so that whatever waits for it to be heard waits for the right one. */
    private val says = Mutex()

    /** How often somebody was chosen here: an answer that was asked for before that is about whoever was there then. */
    private var chosen = 0
    private var openUntil: Job? = null

    /** Seconds by which the clock of the house is ahead of the one on this box. */
    private var ahead = 0L

    init {
        client.door = tv.locks.at(this)
        client.first = ::beforeItPlays
        client.refused = { code -> if (code == Failed.APP_LOCKED) scope.launch { if (stands.value != Standing.Closed) greet() } }
        tune()
        scope.launch { link.events.collect(::heard) }
        scope.launch { link.link.collect { if ((it.refused as? Failed.Refused)?.signedOut == true) greet() } }
        scope.launch { for (it in asks) askUntilAnswered() }
        scope.launch {
            tuner.state.collect { s ->
                tv.player.sees(s)
                s.session?.let(tv.player::comes)
            }
        }
        scope.launch { tuner.state.map { at() }.distinctUntilChanged().collectLatest { it?.let { key -> goesAlong(key) } } }
        // Where a PIN is asked every time, a channel names what is on for as long as it plays here. With something else on it says nothing from that moment, also before the house has been asked.
        scope.launch {
            var had: Card? = null
            tuner.state.map { it.session?.card }.distinctUntilChanged { a, b -> a?.key == b?.key }.collect { card ->
                if (card == null) return@collect // nothing else plays: the house keeps the one channel open until then
                val left = had?.takeIf { it.key != card.key && (it.lock == LockOpen || lists.value?.get(it.key)?.lock == LockOpen) }
                had = card
                if (left != null && booted.value?.locks?.let { it.asks && !it.open } == true) {
                    forgetsOpened()
                    delay(1.seconds) // until the house has heard that it is over
                    stale()
                }
            }
        }
        scope.launch { tuner.state.map { it.said }.distinctUntilChangedBy { it?.id }.drop(1).collect { s -> s?.let { say(it.say, it.kind) } } }
        scope.launch {
            while (true) { // the listings of the copy run out, and what is on changes on the hour
                delay(20.minutes)
                if (listening != null) list(tv.known.list, anew = false)
            }
        }
    }

    /** The app is on the screen: the house is asked who is here, and listened to. [begins]: it was opened, and has not only come back from a moment away. [unhides]: whoever watched privately does not any more. */
    fun wakes(begins: Boolean, unhides: Boolean = false) {
        awake = true
        shuts() // no clock of this app ran while the box slept
        if (begins) this.begins = true
        if (unhides) {
            this.unhides = true
            booted.value = booted.value?.let { b -> b.copy(screen = b.screen?.copy(private = false)) }
            tune()
        }
        listen()
        greet()
    }

    fun rests() {
        awake = false
        listen()
    }

    /** Only a screen that is let in is told anything: another one would ask in vain, again and again. Until the house has answered, the sign-in on the box counts. */
    private fun listen() {
        val may = awake && tv.files.signedIn && stands.value !in setOf(Standing.SignedOut, Standing.NotSetUp, Standing.Closed)
        if (may && listening == null) listening = scope.launch { link.run() }
        if (!may) {
            listening?.cancel()
            listening = null
        }
    }

    fun networkBack() {
        link.networkBack()
        tuner.networkBack()
        if (silent.value != null || booted.value == null) greet()
    }

    /** Another address, or none any more. */
    fun close() {
        tuner.stop()
        rests()
        tv.settings.leaves()
        scope.launch {
            delay(3.seconds) // the last word is on its way
            scope.cancel()
        }
    }

    /** What this screen has chosen that the tuner has to know. */
    fun tune() {
        val s = tv.settings.now
        tuner.settings = TuneSettings(
            quality = s[All.Picture.quality].id,
            countsAfter = s[All.Banner.recentAfter].seconds,
            recents = s[All.Banner.recents] + 1, // the one that is on is among them, and not in the row
            still = s[All.ThisTv.still].takeIf { it in 0..12 },
            stillMinutes = s[All.ThisTv.still].takeIf { it >= 15 },
            private = isPrivate,
        )
        tv.pictures.adjust()
        val order = lists.value?.scope?.let { sortOf(it) + favsOf(it) } ?: return
        if (order != sorted) scope.launch { list(tv.known.list, anew = true) }
    }

    /** Somebody watches privately here: nothing of it is written down, in the house or on this box, until they turn it off or the app is opened again. */
    val isPrivate: Boolean get() = booted.value?.screen?.private == true

    /**
     * The house has the switch, because it is what writes things down. So it is on when the house says so and not before: nobody believes they are unseen while they are not. [quietly]: nobody has pressed anything.
     */
    suspend fun privately(on: Boolean, quietly: Boolean = false): Boolean = when (val a = client.private(on)) {
        is Good -> {
            unhides = false // this is the newer word
            booted.value = booted.value?.let { b -> b.copy(screen = b.screen?.copy(private = on)) }
            tv.knows(tv.known.copy(private = on))
            tune()
            if (!quietly) tv.notices.say(if (on) "Watching privately: nothing is saved to history, and others only see that something is playing" else if (tuner.hides) "Private watching is off, but what is playing stays private. What you play next is saved to history" else "Private watching is off. What you watch is saved to history again", Notices.Kind.GOOD)
            true
        }
        is Failed -> false.also { if (!quietly) tv.notices.say(a.say, Notices.Kind.WARN) }
    }

    fun togglePrivate() {
        scope.launch { privately(!isPrivate) }
    }

    /** Asks the house how this screen stands with it. */
    fun greet() {
        asks.trySend(Unit)
    }

    /** Tells it what is over with this start, and hears who is here. Null when it has answered. */
    private suspend fun asks(): Failed? {
        while (true) {
            if (unhides) when (val answer = client.private(false)) {
                is Good, is Failed.Refused -> { // a house that lets nobody in has nobody who watches privately
                    unhides = false
                    tv.knows(tv.known.copy(private = false))
                }
                is Failed -> return answer
            }
            val first = begins
            val before = chosen
            val with = tv.files.cookies.read()
            val toldThen = told
            when (val answer = client.boot(home = true, start = first)) {
                is Good -> {
                    if (first) begins = false
                    if (chosen != before) continue // somebody was let in or chosen meanwhile, and this may still be about the last one
                    // It was asked for before a phone has let this screen in. Taken for the truth it would throw away the new sign-in.
                    if (answer.value.state == "signed-out" && tv.files.signedIn && tv.files.cookies.read() != with) continue
                    // A change told of while it was on its way may not be in its Home, which would then stand over a newer one.
                    return null.also { takes(if (told == toldThen) answer.value else answer.value.copy(home = null)) }
                }
                is Failed -> return answer
            }
        }
    }

    /**
     * A locked channel that a PIN had opened "until the app starts again" is closed only when the house has heard of the start, and a private evening is over only then. What is played waits for that, and where neither was so it waits
     * for nothing.
     */
    private suspend fun beforeItPlays(): Failed? {
        fun waits() = begins && tv.known.opened || unhides
        return if (!waits()) null else says.withLock { if (waits()) asks() else null }
    }

    /**
     * The server hears that the app has started before it is given a PIN. It shuts what a PIN had opened when it hears of a start, so a TV that started without it and said so only afterwards took
     * back the PIN that had just been typed. Null when it has heard.
     */
    suspend fun toldOfTheStart(): Failed? = says.withLock { if (begins) asks() else null }

    private suspend fun askUntilAnswered() {
        var wait = 1.seconds
        while (true) {
            silent.value = says.withLock { asks() } ?: return
            if (!awake) return // it is asked again when the app is back
            // Whoever presses "Try again" does not sit out the pause.
            wait = if (withTimeoutOrNull(wait) { asks.receive() } != null) 1.seconds else minOf(wait * 2, 15.seconds)
        }
    }

    /** The answer to that, also when it came another way: somebody was let in, or chosen. */
    fun came(said: Boot) {
        chosen++ // whatever was asked for before this is older
        takes(said)
    }

    private fun takes(said: Boot) {
        // A child never watches privately, whatever a grown-up has left on: the house would refuse everything they press for.
        val kid = said.profile?.kind == "kid"
        val boot = if (kid || unhides) said.copy(screen = said.screen?.copy(private = false)) else said
        silent.value = null
        // Another person's preferences are another matter; what is still on its way stands over the house's answer.
        if (booted.value?.profile?.id != boot.profile?.id) saves.forget()
        booted.value = boot.copy(prefs = boot.prefs?.let(saves::over))
        lineIs.value = boot.line ?: lineIs.value
        tv.updates.hears(boot, client)
        stands.value = when {
            tv.updates.tooOld -> Standing.TooOld
            boot.state == "setup" -> Standing.NotSetUp
            boot.state == "signed-out" -> Standing.SignedOut
            boot.state == "closed" -> Standing.Closed
            boot.state == "ready" && boot.profile != null -> Standing.In
            else -> Standing.NoPerson
        }
        ahead = boot.now - seconds()
        val wasOpen = tv.known.opened
        boot.locks?.let(::locksAre)
        when (stands.value) {
            Standing.In -> {
                val who = boot.profile!!.id
                tuner.person(who) // nothing when it is who it was
                tv.knows(tv.known.copy(person = who, kid = boot.profile!!.kind == "kid"))
                if (client.unkept != null && !unkeptSaid) {
                    unkeptSaid = true
                    tv.notices.say("This TV couldn't save the sign-in, probably because its storage is full. It will ask for a code again next time.", Notices.Kind.WARN)
                }
                boot.screen?.let { tv.settings.meets(client, it.id) }
                bringsLocks(boot)
                if (!kid) tv.knows(tv.known.copy(private = isPrivate || unhides)) // what a child finds here is not theirs to end, and with the next start it is over
                tune()
                tv.player.adjust()
                if (lists.value == null) scope.launch { list(tv.known.list, anew = true) }
            }
            Standing.SignedOut -> {
                client.forget()
                tv.settings.leaves()
                tv.knows(tv.known.copy(person = "", locked = false, closed = false))
            }
            else -> Unit
        }
        listen()
        tv.stands(stands.value)
        // What a PIN had opened is closed, and what is on the screen or in the lists was read while it was not.
        if (wasOpen && !tv.known.opened && stands.value == Standing.In) stale()
    }

    /**
     * Somebody says who they are. Null when they are in, else the house's words for why not: a wrong PIN, for one. When the answer is lost the house is asked who is here, because it may
     * have done it all the same.
     */
    suspend fun choose(profile: String, pin: String = ""): Failed? {
        var no: Failed? = null
        var there: Boot? = null
        // What was taken away a moment ago waits for its Undo and is told to the house afterwards: now, in the name of who took it, and not in that of the next one.
        tv.notices.finish()
        client.settles()
        chosen++ // from here on nobody knows about whom an answer is, until this one is there
        tuner.change {
            val boot = when (val answer = client.choose(profile, pin)) {
                is Good -> answer.value
                is Failed.Refused -> null.also { no = answer }
                is Failed -> stillThere().also { if (it.profile?.id != profile) no = answer }
            }
            there = boot?.takeIf { it.state == "ready" }
            there?.profile?.id
        }
        chosen++
        there?.let {
            nothing() // what the last one zapped through may not be for this one
            came(it)
        }
        return no
    }

    private suspend fun stillThere(): Boot {
        while (true) {
            (client.boot() as? Good)?.let { return it.value }
            delay(2.seconds)
        }
    }

    // ---- locks ----

    /** What is remembered of it stands before the settings and before the app until the house answers the next time. */
    private fun locksAre(l: Locks) {
        holds(l)
        tv.knows(tv.known.copy(locked = l.settings && l.pin, closed = l.start && l.pin, opened = l.asks && l.open && l.until == 0L))
        openUntil?.cancel()
        // By the clock of the house: that of a box may be hours off.
        val ends = l.ends() ?: return
        openUntil = scope.launch {
            delay((ends - (seconds() + ahead)).coerceAtLeast(0).seconds)
            shuts()
            delay(1.seconds)
            stale() // what is on the screen was read with it, and is read again without
        }
    }

    /** The time of a PIN is over when it is over: what it opened shuts here, and the house is asked afterwards. Without this the settings stand open for as long as its answer takes, or for good while it cannot be reached. */
    private fun shuts() {
        booted.value = booted.value?.let { b -> b.copy(locks = b.locks?.at(seconds() + ahead)) }
        booted.value?.locks?.let(::holds)
    }

    /** A PIN holds channels open here, all of them or one. */
    private var held = false

    /** Shut by the house or by the clock: what was told while it was open goes. */
    private fun holds(l: Locks) {
        val now = l.open || l.keyUntil > 0
        if (held && l.asks && !now) forgetsOpened()
        held = now
    }

    /** What a PIN had opened has shut: whatever this TV was told of it is put away at once, and asked for again without it. */
    private fun forgetsOpened() {
        tuner.shuts()
        lists.value?.shut()?.let {
            lists.value = it
            tuner.ring = it
        }
        scope.launch { list(tv.known.list, anew = false) } // and an answer that was asked for before this is not taken
        news.tryEmit(SHUT)
    }

    /** A PIN was given here. For one thing at a time nothing else on the screen has changed; otherwise all that is locked is open now, and says what is on. */
    fun unlocked(l: Locks, what: String) {
        booted.value = booted.value?.copy(locks = l)
        openedAt = BoxClock.now
        if (what == LockDesk.SETTINGS) settingsOpened++
        locksAre(l)
        if (what != LockDesk.CHANNELS) return
        // The one channel it was for has a row with programs now, and the lists say so for as long as it plays (docs/API.md). Two minutes later that may be over.
        stale()
        closes?.cancel()
        if (!l.open) closes = scope.launch {
            delay(ONE_CHANNEL)
            stale()
        }
    }

    private var closes: Job? = null

    private var openedAt: Long? = null

    /** How often a PIN has opened the settings, for what a page could not read while they were shut: it asks again, whichever line the pad came for. */
    var settingsOpened by androidx.compose.runtime.mutableIntStateOf(0)
        private set

    /**
     * What the house answers now may name what is on a locked channel, because somebody gave a PIN: for as long as that is good, or for the one channel it was for, which the house keeps open for two minutes. None of it is
     * written down on this box, which comes up tomorrow before the house has said that it is locked.
     */
    val unveiled: Boolean get() = booted.value?.locks?.let { l -> l.asks && (l.open || openedAt?.let { BoxClock.now - it < ONE_CHANNEL } == true) } != false

    /** The settings are left, where a PIN is good only until then. */
    fun closesSettings() {
        val l = booted.value?.locks ?: return
        if (!Door.closesBehind(l, tv.settings.now[All.Locks.channelsOnly])) return
        booted.value = booted.value?.copy(locks = l.copy(door = false))
        scope.launch {
            (client.lockAgain(settings = true) as? Failed)?.let {
                Log.w(TAG, "the settings are not closed: ${it.code}")
                greet() // they are open until their time is over, and then the page may as well know it
            }
        }
    }

    /** Nothing that was read is sure to be true any more: names, numbers, logos and locks are in nearly every answer. */
    fun stale() {
        greet()
        scope.launch { list(tv.known.list, anew = false) }
        news.tryEmit("all")
    }

    /** What something is called that a PIN is asked for, as far as this box knows it. */
    fun nameOf(key: String): String = lists.value?.get(key)?.title ?: tuner.state.value.let { s -> listOfNotNull(s.card, s.shut?.card, s.trouble?.resume).firstOrNull { it.key == key }?.title }.orEmpty()

    /** An older version of this app kept the lock on the settings on the box itself, where whoever clears its storage takes it off. It is the house's from now on. */
    private fun bringsLocks(boot: Boot) {
        val had = tv.settings.now.entries["lock.settings"] ?: return
        val l = boot.locks ?: return
        if (boot.profile?.kind == "kid" || !l.pin) return
        val minutes = (tv.settings.now.entries["lock.open"] as? kotlinx.serialization.json.JsonPrimitive)?.content?.toIntOrNull()?.takeIf { it in setOf(-1, 10, 30, 60, 120) } ?: 0
        val screen = boot.screen?.id ?: return
        scope.launch {
            if (had.toString() == "true" && !l.settings && client.saveLocks(screen, LockRules(minutes, l.start, settings = true), LockRules(l.minutes, l.start, l.settings)) is Failed) return@launch
            tv.settings.change { tallylamp.core.settings.Settings(it.entries - setOf("lock.settings", "lock.open", "lock.things")) }
            greet()
        }
    }

    // ---- the list the arrows go through ----

    /** Up and Down go through this list of the guide from now on, also after the app was closed: the group a channel was picked from. */
    fun zapThrough(scope: String) {
        if (scope == tv.known.list && lists.value != null) return
        tv.knows(tv.known.copy(lists = tv.known.lists + (tv.known.person to scope)))
        if (lists.value?.scope != scope) nothing() // until the other one is here the arrows go by the neighbours the house names, and not through a group nobody is in any more
        this.scope.launch { list(scope, anew = true) }
    }

    private fun nothing() {
        lists.value = null
        tuner.ring = Ring { _, _ -> null }
    }

    /** As the guide shows that list (Settings, Channels): Up is the row above. */
    private fun sortOf(scope: String) = tv.settings.now.sortOf(scope)
    private fun favsOf(scope: String) = tv.settings.now.favsOf(scope)
    private var sorted = ""

    /** Only the answer to the last question counts: one that was asked earlier may come later, and would name what has shut since. */
    private var asking = 0

    private suspend fun list(name: String, anew: Boolean) {
        val round = ++asking
        val had = lists.value?.takeUnless { anew }
        // Whoever has favorites goes through those. A new person has none, and goes through the lineup of the house.
        for (it in if (name.isEmpty()) listOf("fav", "mine") else listOf(name)) {
            val sort = sortOf(it)
            val answer = client.guideSync(it, hours = 6, sort = sort, favs = favsOf(it), since = had?.tag.orEmpty())
            val made = when {
                answer is Good -> answer.value?.takeIf { copy -> copy.channels.isNotEmpty() }?.let { copy -> Lineup(copy, ::seconds) }
                (answer as? Failed.Refused)?.code == "too_large" -> part(it, sort, at() ?: "")
                else -> null
            } ?: continue
            if (name != tv.known.list || round != asking) return
            sorted = sort + favsOf(it)
            lists.value = made
            tuner.ring = made
            return
        }
        // Nobody answered, or there is nothing in it. Without a list the arrows go by what the house names beside a channel, one at a time, so it is asked for again.
        if (lists.value == null && awake && name == tv.known.list) {
            delay(4.seconds)
            if (lists.value == null && name == tv.known.list) list(name, anew)
        }
    }

    private fun seconds() = System.currentTimeMillis() / 1000

    /** The channel somebody is at, whether or not it has come. */
    private fun at(): String? = tuner.state.value.let { s -> (s.passing ?: s.card?.takeIf { it.kind == "channel" } ?: s.last)?.key }

    /** Of a list of thousands, which the house does not give as a whole: the channels around this one. */
    private suspend fun part(scope: String, sort: String, key: String): Lineup? {
        val place = if (key.isEmpty()) null else client.place(scope, channel = key, sort = sort, favs = favsOf(scope))
        if (place is Failed && (place as? Failed.Refused)?.status != 404) return null.also { Log.i(TAG, "where a channel is in $scope: ${place.code}") }
        // A channel that is not in this list has no neighbours in it. The list begins at its beginning then.
        val total = (place as? Good)?.value?.total ?: (client.guide(scope, 0, 1, hours = 1.0, sort = sort, favs = favsOf(scope)) as? Good)?.value?.total ?: return null
        val parts = around((place as? Good)?.value?.index ?: 0, AROUND, total).flatMap { (from, n) -> (from until from + n step AT_ONCE).map { it to minOf(AT_ONCE, from + n - it) } }.map { (from, n) -> (client.guide(scope, from, n, hours = 3.0, sort = sort, favs = favsOf(scope)) as? Good)?.value ?: return null.also { Log.i(TAG, "a part of $scope did not come") } }
        return if (parts.all { it.channels.isEmpty() }) null else Lineup.partOf(scope, parts, ::seconds)
    }

    /** Somebody runs toward the end of the part that is here: the next one is asked for before they are there. */
    private suspend fun goesAlong(key: String) {
        while (true) {
            val had = lists.value ?: return
            if (!had.ends(key, NEAR_THE_END)) return
            val made = part(had.scope, sortOf(had.scope), key)
            // Another answer has come meanwhile, which may be about where they were before: then it is looked at anew.
            if (lists.value !== had) continue
            if (made == null) { // nobody answered: asked again, until they are somewhere else
                delay(2.seconds)
                continue
            }
            if (key !in made) return // it is no channel of this list, and the arrows go on from the last one that was
            lists.value = made
            tuner.ring = made
            return
        }
    }

    private companion object {
        /** What the house may say has changed, and what each page listens for by itself (Changed.what). */
        val KNOWN = setOf(
            "favorites", "progress", "watchlist", "seen", "follows", "reminders", "hidden", "recordings", "series", "prefs", "lists", "history", "profiles", "screens", "guides", "channels", "locks", "config", "house",
            "taste", "all",
        )

        /** Milliseconds in which the house keeps the one channel open that a PIN was for, and a moment more. */
        const val ONE_CHANNEL = 122_000L

        /** Channels on each side of somebody, in a list of thousands. A key that is held passes twenty a second. */
        const val AROUND = 150
        const val NEAR_THE_END = 80

        /** The house gives no more rows of the guide in one answer. */
        const val AT_ONCE = 100
    }

    // ---- what the house tells ----

    private fun heard(e: HouseEvent) {
        if (e is HouseEvent.Changes || e is HouseEvent.CatalogIs || e is HouseEvent.Greeting && e.again) told++
        when (e) {
            is HouseEvent.Greeting -> if (e.again) {
                tv.settings.again()
                greet()
                news.tryEmit("all")
                tv.notices.heard("all")
            }
            is HouseEvent.LineIs -> lineIs.value = e.line
            is HouseEvent.Says -> {
                if (tv.reminders.tells(e.notice)) return // it has a card of its own here, which can do more
                val to = e.notice.action?.target
                tv.notices.show(e.notice.say, kindOf(e.notice.kind), if (to != null) e.notice.action?.label else null, { if (to != null) tv.watch(to) })
            }
            is HouseEvent.CatalogIs -> {
                booted.value = booted.value?.copy(catalog = e.catalog)
                scope.launch { list(tv.known.list, anew = false) }
                news.tryEmit("catalog")
            }
            is HouseEvent.Changes -> when (val what = e.changed.what.also { tv.notices.heard(it, e.changed.key) }) {
                "config" -> tv.settings.again()
                "prefs", "screens" -> {
                    greet()
                    news.tryEmit(what)
                }
                // Another name, number or lock, or another person: hardly an answer has none of that in it. So does a word this app does not know.
                "channels", "locks", "profiles", !in KNOWN -> stale()
                else -> {
                    if (what in setOf("favorites", "lists", "hidden", "all")) scope.launch { list(tv.known.list, anew = false) }
                    news.tryEmit(what)
                }
            }
            is HouseEvent.TitleCame -> news.tryEmit("title:${e.key}")
            is HouseEvent.Told -> tv.commanded(e.command)
            else -> Unit // the tuner's, or from a newer house
        }
    }

    /** Something somebody keeps was changed on this very screen. The house tells the others of it, and not the one it came from, so the pages hear it from here. */
    fun did(what: String) {
        told++
        if (what in setOf("favorites", "lists", "hidden")) scope.launch { list(tv.known.list, anew = false) }
        news.tryEmit(what)
    }

    private fun say(words: String, kind: String) = tv.notices.say(words, kindOf(kind))

    private fun kindOf(word: String) = when (word) {
        "warn" -> Notices.Kind.WARN
        "good" -> Notices.Kind.GOOD
        else -> Notices.Kind.INFO
    }

    /**
     * What goes with the person to every screen. It holds here at once; only what was chosen is told to the house, and what it does not take is put back, alone. [yes]: the house has it.
     */
    fun prefer(yes: () -> Unit = {}, how: (Prefs) -> Prefs) {
        val was = booted.value ?: return
        val before = was.prefs ?: return
        val now = how(before)
        if (now == before) return
        booted.value = was.copy(prefs = now)
        tv.player.adjust()
        saves.change(before, now, yes)
    }

    /** Whether a channel has a star: what was said here a moment ago, else what the list of the arrows knows, else the card. */
    fun isFavorite(card: Card): Boolean = catalogue.marks.all.value.star(lists.value?.get(card.key)?.let { card.copy(fav = it.fav) } ?: card)

    /**
     * The star of a channel, from wherever it is pressed: there in the frame of the press, said when the house has it unless what was pressed [says] it itself, and taken back when the house says no.
     * [on]: what was offered, where the words were those of a menu that has stood for a while.
     */
    fun star(card: Card, on: Boolean = !isFavorite(card), says: Boolean = true) {
        val said = if (on) "Added ${card.title} to favorites." else "Removed ${card.title} from favorites."
        // On the watchlist a star that is taken leaves the page, like everything else there, and can be put back where it stood. Anywhere else it is a switch that is in sight.
        val about = tallylamp.tv.cards.about(Of.STAR, card.key)
        if (on || tv.pages.top != Page.MyList) return catalogue.marks.set(Of.STAR, card.key, Marked.of(on), { if (says) tv.notices.say(said, Notices.Kind.GOOD, about) }) { client.favorite(card.key, on) }
        catalogue.marks.set<Undoable>(Of.STAR, card.key, Marked.NO, { press ->
            tv.notices.show(said, Notices.Kind.GOOD, if (press.undo.isNotEmpty()) Notices.UNDO else null, {
                scope.launch {
                    (client.undo(press.undo) as? Failed)?.let { return@launch tv.notices.say(it.say, Notices.Kind.WARN) }
                    catalogue.marks.show(Of.STAR, card.key, null)
                    did(Of.STAR.what)
                }
            }, about = about)
        }) { client.unfavoriteUndoable(card.key) }
    }
}

/** What [Hub.changed] says when something a PIN had opened has shut: whoever holds answers that named it lets go of them. */
internal const val SHUT = "shut"
