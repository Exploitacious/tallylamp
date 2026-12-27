package tallylamp.tv.box

import coil3.ImageLoader
import coil3.memory.MemoryCache
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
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
import okhttp3.HttpUrl
import tallylamp.core.browse.Marked
import tallylamp.core.browse.Of
import tallylamp.core.house.EventLink
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.house.HouseEvent
import tallylamp.core.house.Lineup
import tallylamp.core.house.around
import tallylamp.core.settings.All
import tallylamp.core.settings.Order
import tallylamp.core.tune.Ring
import tallylamp.core.tune.TuneSettings
import tallylamp.core.tune.Tuner
import tallylamp.core.wire.Boot
import tallylamp.core.wire.Card
import tallylamp.core.wire.Line
import tallylamp.core.wire.Prefs
import tallylamp.tv.kit.Gallery
import tallylamp.tv.kit.Notices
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

    /**
     * What somebody keeps was changed, here or on another screen: "favorites", "recordings" and so on (Changed.what), "catalog" when the lists are new, "all" when something may have
     * been missed. A page asks again for what it shows.
     */
    val changed: SharedFlow<String> = news.asSharedFlow()

    private val asks = Channel<Unit>(Channel.CONFLATED)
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

    init {
        tune()
        scope.launch { link.events.collect(::heard) }
        scope.launch { link.link.collect { if ((it.refused as? Failed.Refused)?.signedOut == true) greet() } }
        scope.launch { for (it in asks) askUntilAnswered() }
        scope.launch { tuner.state.collect { s -> s.session?.let(tv.player::comes) } }
        scope.launch { tuner.state.map { at() }.distinctUntilChanged().collectLatest { it?.let { key -> goesAlong(key) } } }
        scope.launch { tuner.state.map { it.said }.distinctUntilChangedBy { it?.id }.drop(1).collect { s -> s?.let { say(it.say, it.kind) } } }
        scope.launch {
            while (true) { // the listings of the copy run out, and what is on changes on the hour
                delay(20.minutes)
                if (listening != null) list(tv.known.list, anew = false)
            }
        }
    }

    /** The app is on the screen: the house is asked who is here, and listened to. */
    fun wakes() {
        awake = true
        listen()
        greet()
    }

    fun rests() {
        awake = false
        listen()
    }

    /** Only a screen that is let in is told anything: another one would ask in vain, again and again. Until the house has answered, the sign-in on the box counts. */
    private fun listen() {
        val may = awake && tv.files.signedIn && stands.value !in setOf(Standing.SignedOut, Standing.NotSetUp)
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
        val order = lists.value?.scope?.let(::sortOf) ?: return
        if (order != sorted) scope.launch { list(tv.known.list, anew = true) }
    }

    /** Somebody watches privately here: nothing of it is written down, in the house or on this box, until they turn it off or the app is opened again. */
    val isPrivate: Boolean get() = booted.value?.screen?.private == true

    /**
     * The house has the switch, because it is what writes things down. So it is on when the house says so and not before: nobody believes they are unseen while they are not. [quietly]: nobody has pressed anything.
     */
    suspend fun privately(on: Boolean, quietly: Boolean = false): Boolean = when (val a = client.private(on)) {
        is Good -> {
            booted.value = booted.value?.let { b -> b.copy(screen = b.screen?.copy(private = on)) }
            tv.knows(tv.known.copy(private = on))
            tune()
            if (!quietly) tv.notices.say(if (on) "You watch privately now. It goes into no history, and others read only that something is on" else "What you watch from here on is remembered again", Notices.Kind.GOOD)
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

    private suspend fun askUntilAnswered() {
        var wait = 1.seconds
        while (true) {
            when (val answer = client.boot(home = true)) {
                is Good -> return came(answer.value)
                is Failed -> silent.value = answer
            }
            if (!awake) return // it is asked again when the app is back
            delay(wait)
            wait = minOf(wait * 2, 15.seconds)
        }
    }

    /** The answer to that, also when it came another way: somebody was let in, or chosen. */
    fun came(boot: Boot) {
        silent.value = null
        booted.value = boot
        lineIs.value = boot.line ?: lineIs.value
        tv.updates.hears(boot, client)
        stands.value = when {
            tv.updates.tooOld -> Standing.TooOld
            boot.state == "setup" -> Standing.NotSetUp
            boot.state == "signed-out" -> Standing.SignedOut
            boot.state == "ready" && boot.profile != null -> Standing.In
            else -> Standing.NoPerson
        }
        when (stands.value) {
            Standing.In -> {
                val who = boot.profile!!.id
                tuner.person(who) // nothing when it is who it was
                if (tv.known.person != who) tv.opened = null // whoever gave their PIN has gone
                tv.knows(tv.known.copy(person = who, kid = boot.profile!!.kind == "kid", pins = boot.profiles.any { it.kind != "kid" && it.hasPin }))
                if (client.unkept != null && !unkeptSaid) {
                    unkeptSaid = true
                    tv.notices.say("This box has no room to remember that it was let in. It asks for a code again after the next start.", Notices.Kind.WARN)
                }
                boot.screen?.let { tv.settings.meets(client, it.id) }
                tv.knows(tv.known.copy(private = isPrivate))
                tune()
                tv.player.adjust()
                if (lists.value == null) scope.launch { list(tv.known.list, anew = true) }
            }
            Standing.SignedOut -> {
                client.forget()
                tv.settings.leaves()
                tv.knows(tv.known.copy(person = ""))
            }
            else -> Unit
        }
        listen()
        tv.stands(stands.value)
    }

    /**
     * Somebody says who they are. Null when they are in, else the house's words for why not: a wrong PIN, for one. When the answer is lost the house is asked who is here, because it may
     * have done it all the same.
     */
    suspend fun choose(profile: String, pin: String = ""): Failed? {
        var no: Failed? = null
        var there: Boot? = null
        tuner.change {
            val boot = when (val answer = client.choose(profile, pin)) {
                is Good -> answer.value
                is Failed.Refused -> null.also { no = answer }
                is Failed -> stillThere().also { if (it.profile?.id != profile) no = answer }
            }
            there = boot?.takeIf { it.state == "ready" }
            there?.profile?.id
        }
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
    private fun sortOf(scope: String) = tv.settings.now[All.Channels.order, scope].let { if (it == Order.NUMBER) "" else it.id }
    private var sorted = ""

    private suspend fun list(name: String, anew: Boolean) {
        val had = lists.value?.takeUnless { anew }
        // Whoever has favorites goes through those. A new person has none, and goes through the lineup of the house.
        for (it in if (name.isEmpty()) listOf("fav", "mine") else listOf(name)) {
            val sort = sortOf(it)
            val answer = client.guideSync(it, hours = 6, sort = sort, since = had?.tag.orEmpty())
            val made = when {
                answer is Good -> answer.value?.takeIf { copy -> copy.channels.isNotEmpty() }?.let { copy -> Lineup(copy, ::seconds) }
                (answer as? Failed.Refused)?.code == "too_large" -> part(it, sort, at() ?: "")
                else -> null
            } ?: continue
            if (name != tv.known.list) continue
            sorted = sort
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
        val place = if (key.isEmpty()) null else client.place(scope, channel = key, sort = sort)
        if (place is Failed && (place as? Failed.Refused)?.status != 404) return null.also { Log.i(TAG, "where a channel is in $scope: ${place.code}") }
        // A channel that is not in this list has no neighbours in it. The list begins at its beginning then.
        val total = (place as? Good)?.value?.total ?: (client.guide(scope, 0, 1, hours = 1.0, sort = sort) as? Good)?.value?.total ?: return null
        val parts = around((place as? Good)?.value?.index ?: 0, AROUND, total).flatMap { (from, n) -> (from until from + n step AT_ONCE).map { it to minOf(AT_ONCE, from + n - it) } }.map { (from, n) -> (client.guide(scope, from, n, hours = 3.0, sort = sort) as? Good)?.value ?: return null.also { Log.i(TAG, "a part of $scope did not come") } }
        return if (parts.all { it.channels.isEmpty() }) null else Lineup.partOf(scope, parts, ::seconds)
    }

    /** Somebody runs toward the end of the part that is here: the next one is asked for before they are there. */
    private suspend fun goesAlong(key: String) {
        while (true) {
            val had = lists.value ?: return
            if (!had.ends(key, NEAR_THE_END)) return
            val made = part(had.scope, sorted, key)
            if (lists.value !== had) return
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
        /** Channels on each side of somebody, in a list of thousands. A key that is held passes twenty a second. */
        const val AROUND = 150
        const val NEAR_THE_END = 80

        /** The house gives no more rows of the guide in one answer. */
        const val AT_ONCE = 100
    }

    // ---- what the house tells ----

    private fun heard(e: HouseEvent) {
        when (e) {
            is HouseEvent.Greeting -> if (e.again) {
                tv.settings.again()
                greet()
                news.tryEmit("all")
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
            is HouseEvent.Changes -> when (val what = e.changed.what) {
                "config" -> tv.settings.again()
                "prefs", "profiles", "screens" -> {
                    greet()
                    news.tryEmit(what)
                }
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
        if (what in setOf("favorites", "lists", "hidden")) scope.launch { list(tv.known.list, anew = false) }
        news.tryEmit(what)
    }

    private fun say(words: String, kind: String) = tv.notices.say(words, kindOf(kind))

    private fun kindOf(word: String) = when (word) {
        "warn" -> Notices.Kind.WARN
        "good" -> Notices.Kind.GOOD
        else -> Notices.Kind.INFO
    }

    /** What goes with the person to every screen. It holds here at once, and is put back when the house does not take it. */
    fun prefer(how: (Prefs) -> Prefs) {
        val was = booted.value ?: return
        val now = how(was.prefs ?: return)
        if (now == was.prefs) return
        booted.value = was.copy(prefs = now)
        tv.player.adjust()
        scope.launch {
            val no = client.savePrefs(now) as? Failed ?: return@launch
            if (booted.value?.prefs == now) booted.value = booted.value?.copy(prefs = was.prefs)
            tv.player.adjust()
            tv.notices.say(no.say, Notices.Kind.WARN)
        }
    }

    /** Whether a channel has a star: what was said here a moment ago, else what the list of the arrows knows, else the card. */
    fun isFavorite(card: Card): Boolean = catalogue.marks.all.value.star(lists.value?.get(card.key)?.let { card.copy(fav = it.fav) } ?: card)

    /** The star of a channel, from wherever it is pressed: there in the frame of the press, and taken back when the house says no. */
    fun star(card: Card) {
        val on = !isFavorite(card)
        catalogue.marks.set(Of.STAR, card.key, Marked.of(on)) { client.favorite(card.key, on) }
        tv.notices.say(if (on) "${card.title} is a favorite." else "${card.title} is no longer a favorite.", Notices.Kind.GOOD)
    }
}
