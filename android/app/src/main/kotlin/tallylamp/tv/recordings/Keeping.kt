package tallylamp.tv.recordings

import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlin.math.abs
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import tallylamp.core.guide.Marks
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keep.Does
import tallylamp.core.keep.Kept
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.RecordWrite
import tallylamp.core.keep.isAhead
import tallylamp.core.keep.recordHere
import tallylamp.core.keep.runningOn
import tallylamp.core.keep.shelve
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Program
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.Series
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.Target
import tallylamp.core.words.Say
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Notices
import tallylamp.tv.locks.LockDesk

/**
 * Everything somebody does about recordings and reminders, from wherever they do it, and what is known of them: the guide's marks, the red dot over the picture, the bells on tiles and the page of
 * recordings all read it here. The house records and reminds; here it is asked for, said in one sentence, and taken back for six seconds where something goes away.
 */
class Keeping(private val tv: Tv) {
    private val hub: Hub? get() = tv.hub.value

    /** Null until the house has said it once. What was there last stands until something newer is here. */
    var all by mutableStateOf<List<Recording>?>(null)
        private set

    /** What the person who is here is reminded of. */
    var told by mutableStateOf<List<Reminder>>(emptyList())
        private set
    var series by mutableStateOf<List<Series>>(emptyList())
        private set
    var free by mutableStateOf<Long?>(null)
        private set
    var trouble by mutableStateOf<Failed?>(null)
        private set

    /** Taken away, and the house is told in a moment. */
    private val gone = mutableStateListOf<Long>()
    private val ended = mutableStateListOf<Long>()

    /** By program, for whoever draws a guide: what is taken away is not marked any more, though the house does not know yet. */
    val marks: Marks by derivedStateOf { Marks(all.orEmpty().filter { it.id !in gone }, told) }

    /** What is being recorded on a channel now. */
    fun runningOn(channel: String?): Recording? = channel?.let { all?.runningOn(it) }?.takeIf { it.id !in gone }

    /** What is made or will be of a game, on whichever of its feeds. */
    fun of(e: EventCard): Recording? =
        all?.firstOrNull { r -> r.id !in gone && (r.isAhead || r.state == "recording") && abs(r.start - e.begins) < 3600 && (r.card.title == e.title || e.feeds.any { it.channel == r.channel }) }

    /** By the key of the reminder: "<channel>@<start>" of a program (Menus.reminder), or that of a game. */
    fun isTold(id: String): Boolean = told.any { it.key == id }

    init {
        tv.scope.launch {
            tv.hub.collectLatest { hub ->
                forgets()
                if (hub != null) coroutineScope {
                    launch {
                        hub.boot.map { it?.profile?.id }.distinctUntilChanged().collect { who ->
                            forgets() // the next one is reminded of other things
                            if (who != null) knows(hub)
                        }
                    }
                    launch { hub.changed.collect { if (it in setOf("recordings", "series", "reminders", "seen", "progress", "all")) knows(hub) } }
                }
            }
        }
    }

    private fun forgets() {
        all = null
        told = emptyList()
        series = emptyList()
        gone.clear()
        ended.clear()
    }

    private suspend fun knows(hub: Hub) {
        when (val a = hub.client.recordings()) {
            is Good -> {
                all = a.value
                trouble = null
            }
            is Failed -> trouble = a // what was known stands; a child is told nothing about them, and then there is nothing to draw
        }
        (hub.client.reminders() as? Good)?.let { told = it.value }
    }

    val says get() = Say(hub?.prefs?.clock24 == true)
    val grown get() = hub?.boot?.value?.profile?.kind != "kid"

    /** Read this in a page: it is drawn anew when any of it changes. */
    fun kept(): Kept? = all?.let { shelve(it, series, tv.settings.now[All.Recordings.order], gone.toSet(), ended.toSet()) }

    /** The rules and the room there is, for as long as a page shows them. */
    suspend fun follow(hub: Hub): Unit = coroutineScope {
        launch { asks(hub) }
        if (all == null) launch { knows(hub) }
        hub.changed.collect { if (it in setOf("recordings", "series", "all")) asks(hub) }
    }

    private suspend fun asks(hub: Hub) = coroutineScope {
        launch { (hub.client.series() as? Good)?.let { series = it.value } }
        if (grown) launch { (hub.client.houseSettings() as? Good)?.let { free = it.value.disk.freeBytes } }
    }

    /** Not the page's to cancel: once it is asked, the house may have done it. */
    private fun does(what: suspend CoroutineScope.(Hub) -> Unit) {
        val hub = hub ?: return
        tv.scope.launch {
            what(hub)
            hub.did("recordings") // for the pages here; the house tells the other screens
        }
    }

    private fun good(words: String) = tv.notices.say(words, Notices.Kind.GOOD)
    private fun <T> Answer<T>.or(good: (T) -> Unit) = when (this) {
        is Good -> good(value)
        is Failed -> tv.notices.say(say, Notices.Kind.WARN)
    }

    // ---- making them ----

    /** The record key and the red button: what is on is recorded, and what is being recorded is asked about. */
    fun press() {
        val s = hub?.tuner?.state?.value ?: return
        val c = s.card?.takeIf { it.kind in setOf("channel", "event") } ?: return
        press(c, s.program, watched = true)
    }

    /** The same for any program of any channel, such as the one somebody is on in the guide. */
    fun press(channel: Card, p: Program?, watched: Boolean = false) {
        val now = System.currentTimeMillis() / 1000
        val r = if (p == null) runningOn(channel.key) else marks.recording(channel.key, p.s, p.e) ?: runningOn(channel.key)?.takeIf { p.s <= now && p.e > now }
        when {
            !grown -> tv.notices.say("Only adults can record.")
            r != null -> unrecord(r)
            // The picture is some seconds behind the clock, or a day: what somebody watches can be kept, also when it is over by now.
            p != null && p.e <= now && !watched -> tv.notices.say("${p.t} has ended.")
            p == null || tv.settings.now[All.Recordings.ask] -> asksWhat(channel, p)
            else -> record(channel.key, p.s, p.e, p.t)
        }
    }

    fun asksWhat(channel: Card, p: Program?) = tv.sheets.show("record") { WhatToRecord(channel, p) }

    /** Two hours of whatever is on, or until somebody stops it. */
    fun twoHours(channel: Card, title: String = channel.on?.title ?: channel.title) = does { hub -> hub.client.record(recordHere(channel.key, title, 0)).or { knows(it) } }

    /**
     * A program: what is on, with what is here of it already; what is to come; or something that is over and still in the archive of its channel. [game]: the key of a game, which runs long, so it
     * goes on for half an hour after the end that is expected.
     */
    fun record(channel: String, start: Long, stop: Long, title: String, everyEpisode: Boolean = false, game: String = "") = does { hub ->
        val now = System.currentTimeMillis() / 1000
        // Of what is on, the house takes what it has. By its beginning it would find the part that somebody has recorded and stopped before, and nothing would go on.
        val it = if (start <= now && stop > now && game.isEmpty()) recordHere(channel, title, stop, everyEpisode)
        else RecordRequest(channel = channel, start = start, stop = stop, title = title, fromReel = start <= now, series = everyEpisode)
        hub.client.record(if (game.isEmpty()) it else it.copy(padStart = 2, padStop = 30, event = game)).or { r -> knows(r, everyEpisode) }
    }

    /** It is marked before the list has come again. */
    private fun knows(r: Recording, everyEpisode: Boolean = false) {
        all = all.orEmpty().filter { it.id != r.id } + r
        val words = sayOf(r, everyEpisode)
        if (r.clash.isEmpty()) good(words) else tv.notices.say(words, Notices.Kind.WARN)
    }

    /** What the house says in advance stands in the same sentence: that something is in the way is no news for later. */
    private fun sayOf(r: Recording, everyEpisode: Boolean = false): String {
        val now = System.currentTimeMillis() / 1000
        val what = when {
            everyEpisode -> "Every new episode of ${r.card.title} will be recorded."
            r.state == "done" || r.state == "partial" -> "${r.card.title} is saved."
            r.stop <= now -> "${r.card.title} will be saved."
            r.state == "recording" || r.start <= now -> "Recording ${r.card.title} until ${says.clock(r.stop)}."
            else -> "${r.card.title} will be recorded ${says.at(r.start, now)}."
        }
        return if (r.clash.isEmpty()) what else "$what ${r.clash}."
    }

    /** From the form for a time of one's own, new or changed. */
    fun save(form: OwnTime, done: () -> Unit) = does { hub ->
        val answer: Answer<String> = when {
            form.nights != null && form.rule > 0 -> hub.client.saveSeries(form.rule, form.rule(says)).said { it.say }
            form.nights != null -> hub.client.addSeries(form.rule(says)).said { it.say }
            form.recording > 0 -> hub.client.saveRecording(form.recording, form.write(says)).said(::sayOf)
            else -> hub.client.record(form.write(says)).said(::sayOf)
        }
        answer.or {
            good(it)
            done()
        }
    }

    private fun <T> Answer<T>.said(how: (T) -> String): Answer<String> = when (this) {
        is Good -> Good(how(value))
        is Failed -> this
    }

    fun save(id: Long, rule: SeriesRule, done: (Series) -> Unit) = does { hub ->
        (if (id > 0) hub.client.saveSeries(id, rule) else hub.client.addSeries(rule)).or {
            good(it.say)
            done(it)
        }
    }

    /** One that a rule leaves out, all the same. */
    fun anyway(series: Long, start: Long, title: String) = does { hub -> hub.client.recordShowing(series, start).or { good("$title will be recorded.") } }

    /** [id]: of a game its key; of a program it is made of the channel and the hour. */
    fun remind(channel: String, start: Long, title: String, before: Int = tv.settings.now[All.Recordings.before], id: String = Marks.key(channel, start)) {
        val hub = hub ?: return
        val was = told
        told = told.filter { it.key != id } + Reminder(id, channel, start, title, before)
        good(if (before == 0) "You'll be reminded when $title starts." else "You'll be reminded ${Say.span(before * 60L)} before $title.")
        tells(hub, { told = was }) { hub.client.remind(id, ReminderRequest(channel, start, title, before)) }
    }

    fun forgetReminder(id: String) {
        val hub = hub ?: return
        val it = told.firstOrNull { it.key == id } ?: return
        told = told - it
        tv.notices.say("Reminder for ${it.title} canceled.")
        tells(hub, { told = told + it }) { hub.client.forgetReminder(id) }
    }

    /** Several at once leave the screen now, and the house when nobody took it back. The sentence, with its Undo, is whoever's who took them away. */
    internal fun hides(ids: Collection<String>): () -> Unit {
        val was = told.filter { it.key in ids }
        told = told - was.toSet()
        return { told = told + was }
    }

    internal fun drops(ids: Collection<String>) {
        val hub = hub ?: return
        for (id in ids) tells(hub, {}) { hub.client.forgetReminder(id) }
    }

    private fun tells(hub: Hub, no: () -> Unit, what: suspend () -> Answer<*>) {
        tv.scope.launch {
            (what() as? Failed)?.let {
                no()
                tv.notices.say(it.say, Notices.Kind.WARN)
            }
            hub.did("reminders")
        }
    }

    // ---- changing them ----

    /** Ends it now and keeps what there is. */
    fun stop(r: Recording) = does { hub ->
        hub.client.stopRecording(r.id).or {
            if (it.state == "waiting") good("Recording stopped. The part of ${r.card.title} that already aired is saved from catch-up.")
            else if (it.secs > 0) good("Saved ${Say.span(it.secs)} of ${r.card.title}.") else tv.notices.say("Nothing was recorded yet, so ${r.card.title} wasn't saved.")
        }
    }

    /** One that runs is asked about, and what there is of it stays; one that is still to come leaves the list, and Undo brings it back. */
    fun unrecord(r: Recording) = if (r.state == "recording") stops(r) else remove(listOf(r))

    /** It asks first, because what comes after a stop is not recorded any more. */
    fun stops(r: Recording) = tv.sheets.show("stops") { StopQuestion(r, { stop(r) }) { tv.sheets.close("stops") } }

    private fun RecordWrite.must(yes: Boolean) = copy(must = yes)
    private fun change(r: Recording, how: (RecordWrite) -> RecordWrite, words: String) = does { hub ->
        hub.client.saveRecording(r.id, how(RecordWrite(r.channel, r.start, r.stop, r.card.title, must = r.must))).or { good(words) }
    }

    /** What is told to the house only when nobody has taken it back asks for a PIN at the press, and not six seconds later over something else. The channel's opens all of its recordings. */
    private fun opened(channels: List<Recording>, then: () -> Unit) {
        val shut = channels.filter { it.card.lock == LockShut }.map { it.channel }.distinct()
        if (shut.isEmpty()) return then()
        tv.scope.launch { if (shut.all { tv.locks.opens(LockDesk.CHANNELS, it, "This recording") }) then() }
    }

    /** Leaves the screen at once, and the house six seconds later unless somebody takes it back. */
    fun remove(which: List<Recording>, words: String? = null) = opened(which) { removes(which, words) }

    private fun removes(which: List<Recording>, words: String?) {
        val ids = which.map { it.id }
        gone += ids
        val r = which.singleOrNull()
        val say = words ?: when {
            r == null -> "${Say.many(ids.size, "recording")} deleted."
            r.isAhead -> "${r.card.title} won't be recorded."
            r.state == "missed" -> "Removed ${r.card.title} from the list."
            else -> "Deleted the recording of ${r.card.title}."
        }
        tv.notices.undo(say, back = { gone -= ids.toSet() }, gone = {
            does { hub ->
                val no = ids.mapNotNull { hub.client.removeRecording(it) as? Failed }.filter { (it as? Failed.Refused)?.status != 404 }
                all = all?.filter { it.id !in ids || no.isNotEmpty() }
                gone -= ids.toSet()
                no.firstOrNull()?.let { tv.notices.say(it.say, Notices.Kind.WARN) }
            }
        })
    }

    fun end(s: Series) {
        ended += s.id
        tv.notices.undo("${s.title} won't be recorded anymore. What was recorded stays.", back = { ended -= s.id }, gone = {
            does { hub ->
                val no = hub.client.endSeries(s.id) as? Failed
                if (no == null) series = series.filter { it.id != s.id }
                ended -= s.id
                no?.let { tv.notices.say(it.say, Notices.Kind.WARN) }
            }
        })
    }

    fun seen(r: Recording, yes: Boolean) = does { hub ->
        hub.client.seen(r.card.key, yes).or { all = all?.map { if (it.id == r.id) it.copy(card = it.card.copy(seen = yes)) else it } }
    }

    /** After so many days it goes by itself: 0 as the house has it, -1 never. */
    fun goes(r: Recording, days: Int) = does { hub ->
        hub.client.recordingGoes(r.id, days).or { now ->
            all = all?.map { if (it.id == r.id) now else it }
            good(now.goes.ifEmpty { "${r.card.title} is kept until someone deletes it." })
        }
    }

    // ---- watching them ----

    fun play(r: Recording, fromStart: Boolean = false) {
        val target = r.card.play ?: Target(r.card.key)
        if (fromStart) tv.watch(target.copy(at = 0.0)) else tv.watch(r.card)
    }

    /** What a line of a menu does. The sheet it stood in is closed already. */
    fun run(what: Does, r: Recording) {
        val s = series.firstOrNull { it.id == r.series }
        when (what) {
            Does.LIVE -> tv.watch(Card(r.channel, "channel", r.channelName, logo = r.card.logo, hue = r.card.hue))
            Does.FROM_START -> play(r, fromStart = true)
            Does.RESUME, Does.PLAY -> play(r)
            Does.SEEN -> seen(r, true)
            Does.UNSEEN -> seen(r, false)
            Does.HOLD, Does.LET_GO -> does { hub ->
                hub.client.keepRecording(r.id, what == Does.HOLD).or { good(if (what == Does.HOLD) "Kept until someone deletes it." else "It will be deleted automatically.") }
            }
            Does.BESIDE -> tv.pictures.add(r.card)
            Does.ELSEWHERE -> tv.outside.asks(r.card.play ?: Target(r.card.key), r.card)
            Does.GOES -> tv.sheets.show("goes") { GoesAfter(r) }
            Does.COMES_FIRST -> change(r, { it.must(true) }, "Other streams stop when it starts. Viewers keep their place.")
            Does.GIVES_WAY -> change(r, { it.must(false) }, "Anyone watching then keeps their stream.")
            Does.TIMES -> ownTime(OwnTime.of(r, says))
            Does.STOP -> stops(r)
            Does.SHOW -> tv.open(Page.Recorded("${r.series}"))
            Does.AGAIN -> tv.sheets.show("again") { OtherShowings(r) }
            Does.END_SERIES -> s?.let(::end)
            Does.CANCEL, Does.OFF_LIST, Does.DELETE, Does.DROP -> remove(listOf(r))
        }
    }

    // ---- the forms ----

    /** A time of one's own. Without anything it begins with what is on, and with the next five minutes. */
    fun ownTime(form: OwnTime? = null) {
        val now = System.currentTimeMillis() / 1000
        val on = hub?.tuner?.state?.value?.card?.takeIf { it.kind == "channel" }
        tv.sheets.show("own-time") { OwnTimeSheet(form ?: OwnTime.empty(now, says, on)) }
    }

    /** The same for being told, at any hour. */
    fun remindAt(channel: Card? = null) {
        val now = System.currentTimeMillis() / 1000
        tv.sheets.show("own-time") { OwnTimeSheet(OwnTime.empty(now, says, channel ?: hub?.tuner?.state?.value?.card?.takeIf { it.kind == "channel" }), reminds = true) }
    }

    /** A show by its rule. [of]: change that one; otherwise it begins with a name to look for. */
    fun show(of: Series? = null, rule: SeriesRule? = null) = tv.sheets.show("rule") { if (of != null || rule != null) RuleSheet(of?.id ?: 0, rule ?: of!!.rule, of?.card) else FindShow() }
}
