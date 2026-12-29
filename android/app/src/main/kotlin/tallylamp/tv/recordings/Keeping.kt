package tallylamp.tv.recordings

import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import tallylamp.core.browse.Board
import tallylamp.core.browse.Entry
import tallylamp.core.browse.Menus
import tallylamp.core.guide.Marks
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.Stamped
import tallylamp.core.keep.Cover
import tallylamp.core.keep.Does
import tallylamp.core.keep.Kept
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.RecordWrite
import tallylamp.core.keep.RuleClock
import tallylamp.core.keep.Span
import tallylamp.core.keep.Take
import tallylamp.core.keep.span
import tallylamp.core.keep.takeOf
import tallylamp.core.keep.canceledSaid
import tallylamp.core.keep.covers
import tallylamp.core.keep.isOpen
import tallylamp.core.keep.keepingAll
import tallylamp.core.keep.keptSay
import tallylamp.core.keep.movedOf
import tallylamp.core.keep.stillBooked
import tallylamp.core.keep.stillOffered
import tallylamp.core.locks.shut
import tallylamp.core.keep.partsOf
import tallylamp.core.keep.isAhead
import tallylamp.core.keep.notDeleted
import tallylamp.core.keep.recordHere
import tallylamp.core.keep.shelve
import tallylamp.core.keep.sent
import tallylamp.core.keep.seriesName
import tallylamp.core.keep.taking
import tallylamp.core.keep.ends
import tallylamp.core.pages.Page
import tallylamp.core.remind.alertSays
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.Conflict
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.EventCard
import tallylamp.core.wire.Program
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.RecordRequest
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Reminder
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.Series
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.Target
import tallylamp.core.words.Say
import tallylamp.tv.box.Hub
import tallylamp.tv.box.SHUT
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Answer as Press
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.locks.LockDesk

/**
 * Everything somebody does about recordings and reminders, from wherever they do it, and what is known of them: the guide's marks, the red dot over the picture, the bells on tiles and the page of
 * recordings all read it here. The house records and reminds; here it is asked for, said in one sentence, and taken back for six seconds where something goes away.
 *
 * Every time here is on this TV's clock, also where the house stands in another time zone: what comes from it with a time in words is written anew as it arrives, so that no page has to think of it.
 */
class Keeping(private val tv: Tv) {
    private val hub: Hub? get() = tv.hub.value

    /** Null until the house has said it once. What was there last stands until something newer is here. */
    var all by mutableStateOf<List<Recording>?>(null)
        private set

    /** What the person who is here is reminded of. */
    var told by mutableStateOf<List<Reminder>>(emptyList())
        private set

    /** Whether they have been read at all, and why not where they could not be: none to be seen is not none. */
    var toldRead by mutableStateOf(false)
        private set
    var noTold by mutableStateOf<Failed?>(null)
        private set
    var series by mutableStateOf<List<Series>>(emptyList())
        private set

    /** The rules have been read. */
    var ruled by mutableStateOf(false)
        private set
    var free by mutableStateOf<Long?>(null)
        private set
    var trouble by mutableStateOf<Failed?>(null)
        private set

    /** Why the series and their rules could not be read, for a page that would otherwise say that there are none. */
    var noSeries by mutableStateOf<Failed?>(null)
        private set

    /**
     * Moves on with what is done about bookings and reminders on this screen: a button that holds its words while the ring is on it ([tallylamp.tv.kit.heldWhile]) shows what its own press did all the
     * same.
     */
    var acted by mutableIntStateOf(0)
        private set

    /** Taken away, and the house is told in a moment. */
    private val gone = mutableStateListOf<Long>()
    private val ended = mutableStateListOf<Long>()

    /** In which order shows and single ones stand. As state here: the settings are none that Compose watches, and a page that stands still has to sort by itself. */
    private var order by mutableStateOf(tv.settings.now[All.Recordings.order])

    /** By program, for whoever draws a guide: what is taken away is not marked any more, though the house does not know yet. */
    val marks: Marks by derivedStateOf { Marks(all.orEmpty().filter { it.id !in gone }, told) }

    private val here get() = all.orEmpty().filter { it.id !in gone }

    /** What is being recorded on a channel now: the one that keeps what is on [p] before one that keeps a stretch of it. */
    fun runningOn(channel: String?, p: Program? = null): Recording? {
        val runs = here.filter { it.channel == channel && it.state == "recording" }
        return runs.firstOrNull { p == null || covers(it, p.s, p.e, p.t).let { c -> c == Cover.OWN || c == Cover.ALL } } ?: runs.firstOrNull()
    }

    /**
     * What the record key and the player's button stop or cancel: what keeps all of the program that is on, or is meant. A stretch of it is none of that, so the key records the program then. Where nobody
     * says what is on, it is whatever runs.
     */
    fun target(card: Card, p: Program?): Recording? =
        if (p == null) runningOn(card.key) else marks.recording(card.key, p.s, p.e, p.t) ?: here.firstOrNull { card.kind == "event" && it.isOpen && it.event == card.key }

    /** Only a stretch of what is on is being recorded. */
    fun partRuns(card: Card, p: Program?): Boolean = p != null && target(card, p) == null && runningOn(card.key)?.let { covers(it, p.s, p.e, p.t) == Cover.PART } == true

    /** What is made or will be of a game, on whichever of its feeds: all of it, or only parts. */
    fun of(e: EventCard): Recording? = here.keepingAll(e)

    fun partsOf(e: EventCard): List<Recording> = if (of(e) != null) emptyList() else here.partsOf(e)

    /** Where the card of a program or a game would have "Record" and all of it is booked already: the line that takes that away. */
    fun booked(c: Card): Entry? {
        val (r, span) = when (c.kind) {
            "program" -> marks.recording(c.key, c.starts, c.ends, c.title) to Span(c.starts, c.ends, c.title)
            "event" -> Board.game(c).let { of(it) to it.span }
            else -> return null
        }
        return r?.let { Menus.unrecord(it, span, says, whole = true) }
    }

    /** By the key of the reminder: "<channel>@<start>" of a program (Menus.reminder), or that of a game. */
    fun isTold(id: String): Boolean = told.any { it.key == id }

    init {
        tv.scope.launch { tv.settings.state.collect { order = it[All.Recordings.order] } }
        tv.scope.launch {
            tv.hub.collectLatest { hub ->
                forgets()
                if (hub != null) coroutineScope {
                    launch {
                        hub.boot.map { it?.profile?.id }.distinctUntilChanged().collect { who ->
                            forgets() // the next one is reminded of other things
                            if (who != null) {
                                launch { asks(hub) } // the rules, so that a first look at the recordings need not wait for them
                                knows(hub)
                            }
                        }
                    }
                    // The times in what was read are written by this person's clock and the household's zone.
                    launch { hub.boot.map { it?.prefs?.clock24 to it?.zone }.distinctUntilChanged().drop(1).collect { knows(hub); if (series.isNotEmpty()) asks(hub) } }
                    launch {
                        hub.changed.collect {
                            // What was read of an opened channel is not said again, also while the house is being asked.
                            if (it == SHUT) {
                                all = all?.map { r -> r.copy(card = r.card.shut()) }
                                series = series.map { s -> s.copy(card = s.card.shut()) }
                            }
                            if (it in setOf("recordings", "series", "reminders", "seen", "progress", "all", SHUT)) knows(hub)
                            if (ended.isNotEmpty() && it in setOf("recordings", "series", "all") || it == SHUT && series.isNotEmpty()) asks(hub)
                        }
                    }
                }
            }
        }
    }

    private fun forgets() {
        all = null
        told = emptyList()
        toldRead = false
        noTold = null
        series = emptyList()
        ruled = false
        noSeries = null
        gone.clear()
        ended.clear()
    }

    private suspend fun knows(hub: Hub) {
        when (val a = hub.client.recordings()) {
            is Good -> {
                all = a.value.map { it.here() }
                trouble = null
            }
            is Failed -> trouble = a // what was known stands; a child is told nothing about them, and then there is nothing to draw
        }
        when (val a = hub.client.reminders()) {
            is Good -> {
                told = a.value
                toldRead = true
                noTold = null
            }
            is Failed -> noTold = a
        }
    }

    val says get() = Say(hub?.prefs?.clock24 == true)

    /** The household's time zone, in which the hours of a rule are. */
    val home: ZoneId get() = hub?.boot?.value?.zone?.takeIf { it.isNotEmpty() }?.let { runCatching { ZoneId.of(it) }.getOrNull() } ?: says.zone
    private val now get() = System.currentTimeMillis() / 1000

    /** With the times in its words on this clock. */
    private fun Recording.here(): Recording = says.let { says ->
        copy(
            clash = Say.once(says.written(clashTimed, clash, start)), plan = Say.once(says.written(planTimed, plan, start)),
            note = says.written(noteTimed, note, start), say = Say.once(says.written(sayTimed, say, now)),
        )
    }

    private fun Series.here(): Series = says.let { says ->
        copy(
            say = RuleClock.says(rule, say, channelName, says, home, now), wait = says.written(waitTimed, wait, now), warn = Say.once(says.written(warnTimed, warn, now)),
            next = next?.here(), coming = coming.map { it.here() }, leftOut = leftOut.map { it.copy(why = says.written(it.whyTimed, it.why, it.start)) },
        )
    }

    val grown get() = hub?.boot?.value?.profile?.kind != "kid"

    /** Read this in a page: it is drawn anew when any of it changes. */
    fun kept(): Kept? = all?.let { shelve(it, series, order, gone.toSet(), ended.toSet(), ruled, says, ::calledSeries) }

    /** A weekly one that nobody named is called with its hour, as its recordings are. */
    private fun calledSeries(s: Series) = seriesName(s, says, home, now)

    /** The rules and the room there is, for as long as a page shows them. */
    suspend fun follow(hub: Hub): Unit = coroutineScope {
        launch { asks(hub) }
        if (all == null) launch { knows(hub) }
        hub.changed.collect { if (it in setOf("recordings", "series", "all")) asks(hub) }
    }

    private suspend fun asks(hub: Hub) = coroutineScope {
        launch {
            when (val a = hub.client.series()) {
                is Good -> {
                    series = a.value.map { s -> s.here() }
                    ruled = true
                    noSeries = null
                }
                is Failed -> noSeries = a
            }
        }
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

    private fun good(words: String, about: List<String> = emptyList(), moved: (suspend () -> String?)? = null) = tv.notices.say(words, Notices.Kind.GOOD, about, moved)
    /** [what]: what did not happen, before what the server said against it, where its words alone would not say that. */
    private fun warns(no: Failed, what: String = "") = tv.notices.say("$what ${no.say}".trim(), Notices.Kind.WARN)
    private inline fun <T> Answer<T>.or(good: (T) -> Unit) = when (this) {
        is Good -> good(value)
        is Failed -> warns(this)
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
        val r = target(channel, p)
        when {
            !grown -> tv.notices.say("Only adults can record.")
            r != null -> unrecord(r, p?.let { Span(it.s, it.e, it.t) })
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
        // Of what is on, the house takes what it has. By its beginning it would find the part that somebody has recorded and stopped before, and nothing would go on.
        val it = if (start <= now && stop > now && game.isEmpty()) recordHere(channel, title, stop, everyEpisode)
        else RecordRequest(channel = channel, start = start, stop = stop, title = title, fromReel = start <= now, series = everyEpisode)
        hub.client.record(if (game.isEmpty()) it else it.copy(padStart = 2, padStop = 30, event = game)).or { r -> knows(r, everyEpisode) }
    }

    /**
     * It is marked before the list has come again, and said in the house's words of what will really happen. What is not simply what was asked for (something else has that hour, the connection is taken) is read in
     * a sheet, which has room for all of it: two lines of a notice have not.
     */
    private fun knows(answer: Recording, everyEpisode: Boolean = false) {
        val r = answer.here()
        all = all.orEmpty().filter { it.id != r.id } + r
        acted++
        val words = r.say.ifEmpty { sayOf(r, everyEpisode) }
        // The sentence speaks of this booking: taken off, changed or ended by somebody else, it goes.
        val still: suspend () -> String? = { (hub?.client?.recordings() as? Good)?.value?.let { now -> if (stillBooked(answer, now)) null else "" } }
        // An overlap that costs nothing is read there too: it names two programs and what happens to one of them.
        // The server begins that one with what the sheet is called: it is said once, over the sheet.
        // Of one that goes by its channel the server says the hour after the name.
        val named = "Recording conflict for ${r.card.title}"
        val cut = if (words.startsWith(named)) words.indexOf(". ", named.length) else -1
        when {
            r.clash.isNotEmpty() && cut > 0 -> explains(words.substring(0, cut), words.substring(cut + 2))
            r.clash.isNotEmpty() -> explains("Recording conflict", words)
            r.later -> explains("Recording overlap", words)
            r.warn -> explains("Check this recording", words)
            else -> good(words, listOf(RECORDINGS), still)
        }
    }

    /** For a house that does not say what will happen. */
    private fun sayOf(r: Recording, everyEpisode: Boolean): String {
        val what = when {
            r.state == "done" || r.state == "partial" -> "${says.called(r.card)} is saved."
            r.stop <= now -> "${says.called(r.card)} will be saved."
            r.state == "recording" || r.start <= now -> "Recording ${says.called(r.card)} until ${says.on(r.ends, now)}."
            else -> "${r.card.title} is scheduled ${says.at(r.start, now)}."
        }
        return listOf(what, if (r.clash.isEmpty()) "" else "${r.clash}. ${r.plan}", if (everyEpisode) "A rule for new episodes is saved." else "").filter { it.isNotEmpty() }.joinToString(" ")
    }

    private fun explains(title: String, words: String) = tv.sheets.show("told") {
        val close: () -> Unit = { tv.sheets.close("told") }
        val there = tv.pages.top.let { it == Page.Recordings || it is Page.Recorded }
        QuestionSheet(
            title, words,
            listOfNotNull(
                Press("OK", primary = true, onPress = close),
                if (there) null else Press("Open Recordings", icon = Icon.RECORD) { tv.sheets.clear(); tv.open(Page.Recordings) },
            ),
        )
    }

    /** From the form for a time of one's own, new or changed: [first] is how it opened. */
    fun save(first: OwnTime, form: OwnTime, done: () -> Unit) = does { hub ->
        fun came(r: Recording) {
            done()
            knows(r)
        }
        // A rule that is changed stays a rule: it never falls through to one more recording beside the one that goes on.
        if (form.rule > 0) changes(hub, form.rule, first.rule(says, home, now), form.rule(says, home, now)) { done() }
        else if (form.nights != null) add(hub, form.rule(says, home, now)) { done() }
        else if (form.recording == 0L) hub.client.record(form.write(says)).or(::came)
        else hub.client.editRecording(form.recording) { form.write(says, first, it) }.or(::came)
    }

    /** A rule from its sheet: a new one, or the changes to one that was [was] as the sheet opened. */
    fun save(id: Long, was: SeriesRule, rule: SeriesRule, done: (Series) -> Unit) = does { hub -> if (id > 0) changes(hub, id, was, rule, done) else add(hub, rule, done) }

    private suspend fun add(hub: Hub, rule: SeriesRule, done: (Series) -> Unit) = saved(hub.client.addSeries(rule.sent()), done)

    private suspend fun changes(hub: Hub, id: Long, was: SeriesRule, to: SeriesRule, done: (Series) -> Unit) =
        saved(hub.client.editSeries(id) { it?.taking(was.sent(), to.sent()) ?: to.sent() }, done)

    private fun saved(answer: Answer<Series>, done: (Series) -> Unit) = answer.or {
        val s = it.here()
        series = series.map { had -> if (had.id == s.id) s else had } // a form that is opened again shows it, also where no page follows the rules
        done(s) // first: it puts the form away, and what follows may be a sheet of its own
        val words = "Recording rule saved for ${calledSeries(s)}."
        if (s.warn.isEmpty()) good(words) else explains("Recording conflict", "$words ${s.warn}")
    }

    /** One that a rule leaves out, all the same. */
    fun anyway(series: Long, start: Long) = does { hub -> hub.client.recordShowing(series, start).or { knows(it) } }

    // ---- reminders ----

    /**
     * [id]: of a game its key; of a program it is made of the channel and the hour. The bell is there at once, but nothing is promised before the house has said yes: until then it says that it is being saved, and a
     * refused one is taken back alone. [done]: the house has it.
     */
    fun remind(channel: String, start: Long, title: String, before: Int = tv.settings.now[All.Recordings.before], id: String = Marks.key(channel, start), done: () -> Unit = {}) {
        val hub = hub ?: return
        val had = told.firstOrNull { it.key == id }
        told = told.filter { it.key != id } + Reminder(id, channel, start, title, before)
        acted++
        tv.notices.say("Saving reminder\u2026")
        // While it is not known which reminders there are, one that is there is not to be written over.
        val unread = !toldRead || noTold != null
        tv.scope.launch {
            when (val it = hub.client.remind(id, ReminderRequest(channel, start, title, before, ifNone = unread))) {
                is Good -> {
                    done()
                    // One that was there stands with its own minutes: where that was not known, they are read before they are said.
                    val stands = if (!unread) before else (hub.client.reminders() as? Good)?.value?.firstOrNull { r -> r.key == id }?.before
                    good(stands?.let { m -> alertSays(title, start, m, now, says) } ?: "A reminder for $title is set.", listOf("$REMINDERS/$id"))
                }
                is Failed -> {
                    told = told.filter { r -> r.key != id } + listOfNotNull(had)
                    // By name: another one may have been saved meanwhile, and has said so.
                    warns(it, "The reminder for $title wasn't set.")
                }
            }
            hub.did("reminders")
        }
    }

    /** It leaves the screen at once. Said, and offered back, when the house has taken it off. */
    fun forgetReminder(id: String) {
        val hub = hub ?: return
        val one = told.firstOrNull { it.key == id } ?: return
        told = told - one
        acted++
        tv.scope.launch {
            when (val it = hub.client.forgetReminder(id)) {
                // Undo brings back this one, and only while nothing stands under its name: a newer one, from here or elsewhere, is not written over.
                is Good -> tv.notices.show("Reminder for ${one.title} canceled.", Notices.Kind.INFO, Notices.UNDO, { restores(one) }, about = listOf("$REMINDERS/${one.key}"))
                is Failed -> {
                    told = told.filter { r -> r.key != id } + one
                    warns(it, "The reminder for ${one.title} wasn't canceled.")
                }
            }
            hub.did("reminders")
        }
    }

    /**
     * Several that somebody takes off with something larger, whose request and sentence are the caller's: they leave the screen now. The answer puts them back, for a request that was refused.
     */
    internal fun drops(ids: Collection<String>): () -> Unit {
        val these = told.filter { it.key in ids }
        told = told - these.toSet()
        acted++
        return { told = told.filter { r -> these.none { it.key == r.key } } + these }
    }

    /**
     * The Undo of a canceled one: it is there again, unless one stands for the same by now. That is for the server to say (`ifNone`): reading first left a moment in which the new one of another screen was
     * written over, and a read that failed counted as none.
     */
    private fun restores(r: Reminder) {
        val hub = hub ?: return
        if (told.none { it.key == r.key }) told = told + r
        tv.scope.launch {
            (hub.client.remind(r.key, ReminderRequest(r.channel, r.start, r.title, r.before, ifNone = true)) as? Failed)?.let {
                told = told.filter { t -> t.key != r.key }
                warns(it, "The reminder for ${r.title} wasn't set again.")
            }
            hub.did("reminders") // and then the one that stands is here
        }
    }

    // ---- changing them ----

    /** Ends it now and keeps what there is. */
    fun stop(r: Recording) = does { hub ->
        hub.client.stopRecording(r.id).or {
            val what = says.called(r.card)
            if (it.state == "waiting") good("Recording stopped. The part of $what that already aired is saved from catch-up.")
            else if (it.secs > 0) good("Saved ${Say.span(it.secs)} of $what.") else tv.notices.say("Nothing was recorded yet, so $what wasn't saved.")
        }
    }

    /** One that runs is asked about, and what there is of it stays; one that is still to come leaves the list, and Undo brings it back. [of]: the program it was pressed on. */
    fun unrecord(r: Recording, of: Span? = null) = if (r.state == "recording") stops(r) else remove(listOf(r), of = of)

    /**
     * A line of a menu takes away the booking it was drawn for, as it was drawn, and no other (takeOf). The program's own that runs is stopped, and what there is of it stays; another booking goes by its
     * name, "Stop and delete". [of]: the program or game the line stood on.
     */
    fun takes(drawn: Recording, of: Span) {
        val client = hub?.client ?: return
        acted++
        tv.scope.launch {
            // What this screen changed of it while the menu stood there is its own: the line stands for that version too.
            val mine = client.ownStamp(Stamped.RECORDING, drawn.id, drawn.stamp)
            val line = if (here.any { it.id == drawn.id && it.stamp == mine }) drawn.copy(stamp = mine) else drawn
            when (val it = takeOf(line, here, of)) {
                is Take.Stop -> stops(it.r)
                is Take.Remove -> remove(listOf(it.r), of = of)
                Take.Changed -> tv.notices.say(changedSaid(drawn), Notices.Kind.WARN)
                Take.Gone -> Unit
            }
        }
    }

    /** A booking that is not what somebody pressed to take away any more. */
    private fun changedSaid(r: Recording) = "${calledOf(r, says)} was changed meanwhile, so it was not deleted."

    /** It asks first, because what comes after a stop is not recorded any more. */
    fun stops(r: Recording) = tv.sheets.show("stops") { StopQuestion(r, { stop(r) }) { tv.sheets.close("stops") } }

    private fun RecordWrite.must(yes: Boolean) = copy(must = yes)
    private fun change(of: Recording, how: (RecordWrite) -> RecordWrite) = does { hub ->
        val r = all?.firstOrNull { it.id == of.id } ?: of
        // No hours, which keeps those it has: a menu that was drawn earlier must not write back what somebody has changed since.
        hub.client.saveRecording(r.id, how(RecordWrite(r.channel, 0, 0, r.card.title, must = r.must))).or { knows(it) }
    }

    /** What is told to the house only when nobody has taken it back asks for a PIN at the press, and not six seconds later over something else. The channel's opens all of its recordings. */
    private fun opened(channels: List<Recording>, then: () -> Unit) {
        val shut = channels.filter { it.card.lock == LockShut }.map { it.channel }.distinct()
        if (shut.isEmpty()) return then()
        tv.scope.launch { if (shut.all { tv.locks.opens(LockDesk.CHANNELS, it, "This recording") }) then() }
    }

    /**
     * Leaves the screen at once, and the house six seconds later unless somebody takes it back. [of]: the program it was pressed on, where another booking than its own is named. [episodes]: they are episodes
     * of that show, and with [watched] they were named as watched ones.
     */
    fun remove(which: List<Recording>, of: Span? = null, episodes: String? = null, watched: Boolean = false) = opened(which) { removes(which, of, episodes, watched) }

    /** [which] as they were offered, each in the version it has by [now] where writes of this screen made that one (HouseClient.ownStamp). */
    private suspend fun asMine(which: List<Recording>, now: List<Recording>): List<Recording> {
        val client = hub?.client ?: return which
        return which.map { was ->
            val mine = client.ownStamp(Stamped.RECORDING, was.id, was.stamp)
            if (now.any { it.id == was.id && it.stamp == mine }) was.copy(stamp = mine) else was
        }
    }

    private fun removes(offered: List<Recording>, of: Span?, episodes: String?, watched: Boolean) {
        // Only what is still what was offered: what has become more since stays, and what is gone is not counted.
        val (which, turned) = all?.let { stillOffered(offered, it, watched) } ?: (offered to emptyList())
        val stays = if (turned.isEmpty()) null else if (episodes == null && turned.size == 1) changedSaid(turned[0]) else keptSay(turned.size, episodes)
        if (which.isEmpty()) {
            stays?.let { tv.notices.say(it, Notices.Kind.WARN) }
            return
        }
        val ids = which.map { it.id }
        gone += ids
        acted++
        val r = which.singleOrNull()
        // The house has not been asked, and Undo means that it never is: so this says what is about to happen, and not that it has.
        val named = episodes?.let { "Deleting ${Say.many(ids.size, "episode")} of $it." } ?: of?.let { o -> r?.let { canceledSaid(it, o, says) } }
        val say = named ?: when {
            r == null -> "Deleting ${Say.many(ids.size, "recording")}."
            r.isAhead -> "Canceling the recording of ${says.called(r.card)}."
            r.state == "missed" -> "Removing ${says.called(r.card)} from the list."
            else -> "Deleting the recording of ${says.called(r.card)}."
        }
        val show = says.called(which[0].card).takeIf { r == null && which.all { x -> says.called(x.card) == it && x.card.lock != LockShut } }
        val moved: suspend () -> String? = { (hub?.client?.recordings() as? Good)?.value?.let { now -> movedOf(asMine(which, now), now) { n -> if (r != null) changedSaid(r) else keptSay(n, show) } } }
        // Somebody else changed them or was quicker: they are shown as they are, and nothing of them is deleted.
        fun back() {
            gone -= ids.toSet()
            acted++
        }
        fun leaves(why: String) {
            back()
            if (why.isNotEmpty()) tv.notices.say(why, Notices.Kind.WARN)
        }
        tv.notices.undo(listOfNotNull(say, stays).joinToString(" "), back = ::back, about = listOf(RECORDINGS), moved = moved, lost = ::leaves, gone = {
            does { hub ->
                // Each goes with the stamp of what was pressed on: the house keeps those that were changed since, and the others are gone.
                val no = hub.client.inOneGo { which.mapNotNull { r -> (hub.client.removeRecording(r.id, r.stamp) as? Failed)?.let { r to it } } }.filter { (it.second as? Failed.Refused)?.status != 404 }
                val kept = no.map { it.first.id }
                all = all?.filter { it.id !in ids || it.id in kept }
                gone -= ids.toSet()
                notDeleted(which, no, show)?.let { tv.notices.say(it, Notices.Kind.WARN) }
            }
        })
    }

    fun end(s: Series) {
        ended += s.id
        suspend fun since(now: List<Series>): String? {
            val it = now.firstOrNull { it.id == s.id } ?: return ""
            return if (it.stamp == s.stamp || it.stamp == hub?.client?.ownStamp(Stamped.SERIES, s.id, s.stamp)) null else "The rule of ${calledSeries(s)} was changed meanwhile, so it was not ended."
        }
        fun leaves(why: String) {
            ended -= s.id
            if (why.isNotEmpty()) tv.notices.say(why, Notices.Kind.WARN)
        }
        tv.notices.undo(
            if (s.rule.minutes > 0) "${calledSeries(s)} won't be recorded anymore. What was recorded stays." else "Ending the series ${calledSeries(s)}. What was recorded stays.", back = { ended -= s.id }, about = listOf(RECORDINGS), lost = ::leaves,
            moved = { (hub?.client?.series() as? Good)?.value?.let { since(it) } },
            gone = {
                does { hub ->
                    val no = (hub.client.endSeries(s.id, s.stamp) as? Failed)?.takeIf { (it as? Failed.Refused)?.status != 404 } // somebody else ended it
                    if (no == null) series = series.filter { it.id != s.id }
                    ended -= s.id
                    no?.let(::warns)
                }
            },
        )
    }

    fun seen(r: Recording, yes: Boolean) = does { hub ->
        hub.client.seen(r.card.key, yes).or { all = all?.map { if (it.id == r.id) it.copy(card = it.card.copy(seen = yes)) else it } }
    }

    /** After so many days it goes by itself: 0 as the house has it, -1 never. */
    fun goes(r: Recording, days: Int) = if (days == r.goAfter) Unit else does { hub ->
        hub.client.recordingGoes(r.id, days).or { now ->
            all = all?.map { if (it.id == r.id) now else it }
            good(now.goes.ifEmpty { "${says.called(r.card)} is kept until someone deletes it." })
        }
    }

    // ---- watching them ----

    fun play(r: Recording, fromStart: Boolean = false) {
        val target = r.card.play ?: Target(r.card.key)
        if (fromStart) tv.watch(target.copy(at = 0.0)) else tv.watch(r.card)
    }

    /** What a line of a menu does. The sheet it stood in is closed already. [rule] and [page]: of its series, as they were when the menu was opened. */
    fun run(what: Does, r: Recording, rule: Series? = null, page: String = "") {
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
            Does.COMES_FIRST -> change(r) { it.must(true) }
            Does.GIVES_WAY -> change(r) { it.must(false) }
            Does.TIMES -> ownTime(OwnTime.of(r, says))
            Does.STOP -> stops(r)
            Does.SHOW -> tv.open(Page.Recorded(page.ifEmpty { "${r.series}" }))
            Does.AGAIN -> tv.sheets.show("again") { OtherShowings(r) }
            Does.END_SERIES -> rule?.let(::end) ?: tv.notices.say(noSeries?.say ?: "Your server didn't say how this series is recorded, so it was not stopped.", Notices.Kind.WARN)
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

/** What a sentence calls it: a locked one keeps its name to itself. */
internal fun calledOf(r: Recording, says: Say) = if (r.card.lock == LockShut) "Something on ${r.channelName}" else says.called(r.card)

/** A question of the house with its times on this clock. */
internal fun Prompt.here(says: Say, now: Long): Prompt = copy(title = says.written(titleTimed, title, now), options = options.map { it.copy(label = says.written(it.labelTimed, it.label, now)) })

/** The same for who has the provider connection and until when. */
internal fun Conflict.here(says: Say, now: Long): Conflict = copy(title = says.written(titleTimed, title, now))

/** As the house names these changes (tallylamp.core.house.speaksOf). */
internal const val RECORDINGS = "recordings"
internal const val REMINDERS = "reminders"
