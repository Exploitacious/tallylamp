package tallylamp.tv.recordings

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keep.Does
import tallylamp.core.keep.Kept
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.RecordWrite
import tallylamp.core.keep.Says
import tallylamp.core.keep.isAhead
import tallylamp.core.keep.recordHere
import tallylamp.core.keep.runningOn
import tallylamp.core.keep.shelve
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.Program
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.Series
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.Target
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Notices

/**
 * Everything somebody does about recordings, from wherever they do it, and what is known of them. The house records; here it is asked for, said in one sentence, and taken back for six seconds where
 * something goes away.
 */
class Keeping(private val tv: Tv) {
    private val hub: Hub? get() = tv.hub.value

    /** Null until the house has said it once. What was there last stands until something newer is here. */
    var all by mutableStateOf<List<Recording>?>(null)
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

    val says get() = Says(hub?.prefs?.clock24 == true)
    val grown get() = hub?.boot?.value?.profile?.kind != "kid"

    /** Read this in a page: it is drawn anew when any of it changes. */
    fun kept(): Kept? = all?.let { shelve(it, series, tv.settings.now[All.Recordings.order], gone.toSet(), ended.toSet()) }

    /** For as long as a page shows them. */
    suspend fun follow(hub: Hub): Unit = coroutineScope {
        launch { asks(hub) }
        hub.changed.collect { if (it in setOf("recordings", "series", "seen", "progress", "all")) asks(hub) }
    }

    private suspend fun asks(hub: Hub) = coroutineScope {
        launch { (hub.client.series() as? Good)?.let { series = it.value } }
        if (grown) launch { (hub.client.houseSettings() as? Good)?.let { free = it.value.disk.freeBytes } }
        when (val a = hub.client.recordings()) {
            is Good -> {
                all = a.value
                trouble = null
            }
            is Failed -> trouble = a
        }
    }

    /** Not the page's to cancel: once it is asked, the house may have done it. */
    private fun does(what: suspend CoroutineScope.(Hub) -> Unit) {
        val hub = hub ?: return
        tv.scope.launch {
            what(hub)
            hub.changes("recordings") // for the pages here; the house tells the other screens
        }
    }

    private fun good(words: String) = tv.notices.say(words, Notices.Kind.GOOD)
    private fun <T> Answer<T>.or(good: (T) -> Unit) = when (this) {
        is Good -> good(value)
        is Failed -> tv.notices.say(say, Notices.Kind.WARN)
    }

    // ---- making them ----

    /** The record key, wherever nothing else takes it: what is on is recorded, and what is being recorded is asked about. */
    fun press() {
        val hub = hub ?: return
        val s = hub.tuner.state.value
        val c = s.card?.takeIf { it.kind in setOf("channel", "event") } ?: return
        does {
            val on = (hub.client.recordings() as? Good)?.value?.also { all = it }?.runningOn(c.key)
            when {
                on != null -> stops(on)
                tv.settings.now[All.Recordings.ask] -> tv.sheets.show("record") { WhatToRecord(c, s.program) }
                else -> record(c, s.program)
            }
        }
    }

    /** What is on now, with what is here of it already. Without a program it is two hours. */
    fun record(channel: Card, p: Program?, everyEpisode: Boolean = false, twoHours: Boolean = false) = does { hub ->
        val title = p?.t ?: channel.on?.title ?: channel.title
        hub.client.record(recordHere(channel.key, title, if (twoHours) 0 else p?.e ?: channel.on?.stop ?: 0, everyEpisode)).or { r ->
            good(if (everyEpisode) "Every new episode of $title is recorded." else "Recording $title until ${says.clock(r.stop)}.")
        }
    }

    /** Something to come, or a part of the past that is still here. */
    fun record(channel: String, start: Long, stop: Long, title: String, everyEpisode: Boolean = false) = does { hub ->
        val past = stop <= System.currentTimeMillis() / 1000
        hub.client.record(RecordRequest(channel = channel, start = start, stop = stop, title = title, fromReel = past, series = everyEpisode)).or { r -> good(sayOf(r, everyEpisode)) }
    }

    /** What the house says in advance stands in the same sentence: that something is in the way is no news for later. */
    private fun sayOf(r: Recording, everyEpisode: Boolean = false): String {
        val now = System.currentTimeMillis() / 1000
        val what = when {
            everyEpisode -> "Every new episode of ${r.card.title} is recorded."
            r.state == "done" || r.state == "partial" -> "${r.card.title} is kept."
            r.state == "recording" -> "Recording ${r.card.title} until ${says.clock(r.stop)}."
            else -> "${r.card.title} will be recorded ${Says.midway(says.whenIs(r.start, now))}."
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

    fun remind(channel: Card, start: Long, title: String, before: Int = tv.settings.now[All.Recordings.before]) = does { hub ->
        hub.client.remind("${channel.key}@$start", ReminderRequest(channel.key, start, title, before)).or {
            good("You are reminded ${Says.midway(says.whenIs(start - before * 60L, System.currentTimeMillis() / 1000))}.")
        }
        hub.changes("reminders")
    }

    // ---- changing them ----

    /** Ends it now and keeps what there is. */
    fun stop(r: Recording) = does { hub ->
        hub.client.stopRecording(r.id).or {
            if (it.secs > 0) good("Kept ${Says.span(it.secs)} of ${r.card.title}.") else tv.notices.say("Nothing had come in yet, so nothing of ${r.card.title} is kept.")
        }
    }

    /** It asks first, because what comes after a stop is not recorded any more. */
    fun stops(r: Recording) = tv.sheets.show("stops") { StopQuestion(r, { stop(r) }) { tv.sheets.close("stops") } }

    private fun RecordWrite.must(yes: Boolean) = copy(must = yes)
    private fun change(r: Recording, how: (RecordWrite) -> RecordWrite, words: String) = does { hub ->
        hub.client.saveRecording(r.id, how(RecordWrite(r.channel, r.start, r.stop, r.card.title, must = r.must))).or { good(words) }
    }

    /** Leaves the screen at once, and the house six seconds later unless somebody takes it back. */
    fun remove(which: List<Recording>, words: String? = null) {
        val ids = which.map { it.id }
        gone += ids
        val r = which.singleOrNull()
        val say = words ?: when {
            r == null -> "${Says.many(ids.size, "recording")} deleted."
            r.isAhead -> "${r.card.title} will not be recorded."
            r.state == "missed" -> "${r.card.title} is off the list."
            else -> "The recording of ${r.card.title} is deleted."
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
        tv.notices.undo("${s.title} is not recorded any more. What is here stays.", back = { ended -= s.id }, gone = {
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
                hub.client.keepRecording(r.id, what == Does.HOLD).or { good(if (what == Does.HOLD) "It stays until somebody deletes it." else "It goes when its time comes.") }
            }
            Does.COMES_FIRST -> change(r, { it.must(true) }, "It takes the line when it begins. Places are kept.")
            Does.GIVES_WAY -> change(r, { it.must(false) }, "If somebody is watching then, they win.")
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
