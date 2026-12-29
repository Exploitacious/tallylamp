package tallylamp.tv.recordings

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keep.Cancel
import tallylamp.core.keep.Cover
import tallylamp.core.keep.Does
import tallylamp.core.keep.Span
import tallylamp.core.keep.cancelOf
import tallylamp.core.keep.covers
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.goesChoices
import tallylamp.core.keep.goesSay
import tallylamp.core.keep.Show
import tallylamp.core.keep.does
import tallylamp.core.keep.ends
import tallylamp.core.keep.isOpen
import tallylamp.core.keep.goesChoices
import tallylamp.core.keep.goesSay
import tallylamp.core.wire.Card
import tallylamp.core.wire.Recording
import tallylamp.core.wire.Series
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.look.look
import tallylamp.tv.settings.Unavailable

private fun Does.icon() = when (this) {
    Does.LIVE -> Icon.TV
    Does.FROM_START -> Icon.RESTART
    Does.RESUME, Does.PLAY -> Icon.PLAY
    Does.SEEN, Does.UNSEEN -> Icon.CHECK
    Does.HOLD -> Icon.LOCK
    Does.LET_GO -> Icon.UNLOCK
    Does.COMES_FIRST -> Icon.TO_TOP
    Does.BESIDE -> Icon.DOCK
    Does.ELSEWHERE -> Icon.OUTSIDE
    Does.GOES -> Icon.CALENDAR
    Does.GIVES_WAY -> Icon.PEOPLE
    Does.TIMES -> Icon.CLOCK
    Does.STOP -> Icon.STOP
    Does.SHOW -> Icon.LOOP
    Does.AGAIN -> Icon.CALENDAR
    Does.END_SERIES, Does.OFF_LIST, Does.CANCEL -> Icon.CLOSE
    Does.DELETE, Does.DROP -> Icon.TRASH
}

/** A rule by the clock records a time slot and no series. One rule has one name, in every menu of what it records. */
internal fun byClock(s: Series?) = s != null && s.rule.minutes > 0
internal fun stopsRule(s: Series?) = if (byClock(s)) "Stop recording this time slot" else "Stop recording this series"

private fun Does.label(r: Recording, rule: Series?) = when (this) {
    Does.LIVE -> "Watch live"
    Does.FROM_START -> if (r.state == "recording") "Watch from beginning" else "Start over"
    Does.RESUME -> "Resume"
    Does.PLAY -> "Play"
    Does.SEEN -> "Mark as watched"
    Does.UNSEEN -> "Mark as unwatched"
    Does.BESIDE -> "Add to multiview"
    Does.ELSEWHERE -> "Play in another app"
    Does.HOLD -> "Protect from auto-delete"
    Does.GOES -> "Auto-delete"
    Does.LET_GO -> "Allow auto-delete"
    Does.COMES_FIRST -> "Record even if someone is watching"
    Does.GIVES_WAY -> "Don't interrupt viewers"
    Does.TIMES -> if (r.state == "recording") "Change end time" else "Change times"
    Does.STOP -> "Stop and keep"
    Does.SHOW -> "View all episodes"
    Does.AGAIN -> "Other airings"
    Does.END_SERIES -> stopsRule(rule)
    Does.CANCEL -> "Cancel recording"
    Does.OFF_LIST -> "Remove from list"
    Does.DELETE -> "Delete"
    Does.DROP -> "Stop and delete"
}

/** After how many days one goes by itself. What nobody has begun, or somebody is in the middle of, is the house's to look after. */
@Composable
internal fun GoesAfter(r: Recording) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    // Only the label of the default needs it, so no pad comes for it: where it cannot be read, the default is not said to be anything.
    val house by produceState<Int?>(null) { value = (hub.client.houseSettings() as? Good)?.value?.recordDays }
    SideSheet("Auto-delete", r.goes.ifEmpty { "${tv.keeping.says.called(r.card)} is kept until someone deletes it." }) {
        for (d in goesChoices(r.goAfter)) ListRow(goesSay(d, house), { tv.sheets.close("goes"); tv.keeping.goes(r, d) }, Modifier.focusName("goes/$d", begins = d == r.goAfter), if (d > 0) "Counted from the end of the recording, or from today if that is later" else "", chosen = d == r.goAfter, subLines = 2)
    }
}

/** What can be done with one recording. [several]: begins to choose more than one. */
@Composable
internal fun RecordingMenu(r: Recording, several: ((Recording) -> Unit)?) {
    val tv = LocalTv.current
    val now = LocalNow.current
    val says = tv.keeping.says
    // The rule of its series as it is when the menu opens: "Stop recording this series" ends that version or is refused. What a page read earlier may be old by now, and stands only until this is here.
    val rules = rememberRead(r.id) { if (r.series > 0) tv.hub.value?.client?.series() else null }
    val had = remember { tv.keeping.series }
    val rule = (rules.value ?: had).firstOrNull { it.id == r.series }
    // Whether it has one is known: that there is none is an answer too.
    val known = rules.value != null || tv.keeping.ruled
    // Where its episodes stand now, taken with the menu: a series that has ended has no page under its number any more.
    val page = remember(known) { tv.keeping.kept()?.showOf(r).orEmpty() }
    // Deleted elsewhere while this stood: nothing in it offers anything any more.
    if (tv.keeping.all?.none { it.id == r.id } == true) LaunchedEffect(Unit) {
        tv.sheets.close("recording")
        tv.notices.say("${calledOf(r, says)} was removed meanwhile.")
    }
    // The heading of one that goes by its channel has the channel and the hour: under it stands the day.
    SideSheet(says.called(r.card), if (Say.byChannel(r.card)) says.day(r.start, now) else listOf(r.channelName, Say.midway(says.time(r.start, now))).filter { it.isNotEmpty() }.joinToString(", ")) {
        // A show that is not recorded anymore keeps its episodes, and there is nothing of it left to stop.
        val lines = does(r, tv.keeping.grown, tv.pictures.can(r.card) != null, tv.outside.any).filter { (it != Does.END_SERIES || rule != null || rules.value == null) && (it != Does.SHOW || page.isNotEmpty() || !known) }
        if (lines.isEmpty()) NothingHere("Only adults can change recordings.") { tv.sheets.close("recording") }
        for ((i, d) in lines.withIndex()) if (d == Does.END_SERIES && rule == null) {
            // Without the rule there is nothing for the line to end: in its place stands that it is on its way, or why it did not come.
            val no = rules.no
            if (no == null) Waiting("Loading the series rule") else ListRow("Try again", rules.again, Modifier.focusName("does/rule"), "The series rule didn't load. ${no.say}", icon = Icon.REFRESH, subLines = 9)
        } else ListRow(
            d.label(r, rule), {
                tv.sheets.close("recording")
                tv.keeping.run(d, r, rule, page)
            },
            // What OK does to whoever is watching stands on the line, before it is pressed.
            Modifier.focusName("does/$d", begins = i == 0), if (d == Does.COMES_FIRST) OwnTime.MUST_ABOUT else "", icon = d.icon(), subLines = 9,
        )
        if (several != null && tv.keeping.grown) ListRow("Select multiple", {
            tv.sheets.close("recording")
            several(r)
        }, Modifier.focusName("does/several"), icon = Icon.CHECK)
        val more = listOf(r.clash, r.note, r.plan).filter { it.isNotBlank() }.map(Say::sentence).distinct()
        if (more.isNotEmpty()) Words(more.joinToString(" "), Modifier.padding(horizontal = look.space.s12, vertical = look.space.s8), look.type.small, look.tones.ink2, lines = 6)
    }
}

/** How much of it. The program is the first answer, because that is what is mostly meant. */
@Composable
internal fun WhatToRecord(channel: Card, p: tallylamp.core.wire.Program?) {
    val tv = LocalTv.current
    val keeping = tv.keeping
    val now = LocalNow.current
    fun act(what: () -> Unit) = {
        tv.sheets.close("record")
        what()
    }
    val on = p == null || p.s <= now
    val span = p?.let { Span(it.s, it.e, it.t) }
    // What keeps all of it is stopped or canceled here, and so is what keeps a stretch of it, each by its name: "Record" beside those books the whole program. As it was when the sheet was opened:
    // a row that another device has just booked for would turn into its cancel under the ring.
    val read = keeping.all != null
    val whole = remember(channel.key, p?.s, read) { keeping.target(channel, p) }
    val booked = remember(channel.key, p?.s, read) { listOfNotNull(whole) + p?.let { keeping.marks.parts(channel.key, it.s, it.e, it.t) }.orEmpty() }
    SideSheet("Record", channel.title) {
        if (p != null && whole == null) ListRow(p.t, act { keeping.record(channel.key, p.s, p.e, p.t) }, Modifier.focusName("record/this", begins = true), if (p.e <= now) "Already ended. Saves what is still available." else if (on) "Until the program ends at ${keeping.says.on(p.e, now)}, plus End late time. Includes what is in the live TV buffer." else keeping.says.whenOf(p.s, p.e, now), icon = Icon.RECORD, subLines = 3)
        if (keeping.grown) booked.forEachIndexed { i, r ->
            val words = when {
                span == null || covers(r, span) == Cover.OWN -> Cancel(if (r.state == "recording") "Stop recording" else "Cancel recording", "")
                // One that runs keeps what there is of it from here, as from the player of the web app.
                r.state == "recording" -> Cancel("Stop recording \u201c${r.card.title}\u201d", keeping.says.range(r.start, r.stop))
                else -> cancelOf(r, span, keeping.says)
            }
            // Stopping asks first and keeps what there is; a booking that has not begun goes by what it was when its row was drawn.
            ListRow(words.label, act { if (r.state == "recording" || span == null) keeping.stops(r) else keeping.takes(r, span) }, Modifier.focusName("record/booked/${r.id}", begins = whole != null && i == 0), words.note, icon = if (r.state == "recording") Icon.STOP else Icon.CLOSE, subLines = 2)
        }
        if (p != null && keeping.grown && whole == null) ListRow("Record series", act { keeping.record(channel.key, p.s, p.e, p.t, everyEpisode = true) }, Modifier.focusName("record/all"), "New episodes at about this time", icon = Icon.LOOP)
        if (on) ListRow("Next 2 hours", act { keeping.twoHours(channel, p?.t ?: channel.title) }, Modifier.focusName("record/two", begins = booked.isEmpty() && p == null), "Or until you stop it", icon = Icon.CLOCK)
        ListRow("Custom schedule", act { keeping.ownTime(if (p != null) tallylamp.core.keep.OwnTime.of(channel, p, keeping.says) else tallylamp.core.keep.OwnTime.empty(now, keeping.says, channel)) }, Modifier.focusName("record/own"), "Choose the day, time, and duration", icon = Icon.EDIT)
    }
}

/** What comes after a stop is not recorded any more, so it is asked about; what there is stays in any case. */
@Composable
internal fun StopQuestion(r: Recording, stop: () -> Unit, close: () -> Unit) {
    val tv = LocalTv.current
    // Stopped elsewhere, or over: there is nothing left to ask about.
    if (tv.keeping.all?.none { it.id == r.id && it.isOpen } == true) LaunchedEffect(Unit) {
        close()
        tv.notices.say("${calledOf(r, tv.keeping.says)} is not being recorded anymore.")
    }
    QuestionSheet(
        "Stop recording ${tv.keeping.says.called(r.card)}?", "What has been recorded is kept. It was set to run until ${tv.keeping.says.on(r.ends, System.currentTimeMillis() / 1000)}.",
        listOf(Answer("Keep recording", primary = true, onPress = close), Answer("Stop and keep", icon = Icon.STOP) {
            close()
            stop()
        }),
    )
}

/** What can be done with a show and its rule. */
@Composable
internal fun ShowMenu(s: Show) {
    val tv = LocalTv.current
    val keeping = tv.keeping
    fun act(what: () -> Unit) = {
        tv.sheets.close("show")
        what()
    }
    SideSheet(s.title, ruleOf(s)) {
        val next = s.next
        if (next != null) ListRow(playing(s, next, keeping.says, LocalNow.current), act { keeping.play(next) }, Modifier.focusName("show/play", begins = true), icon = Icon.PLAY)
        ListRow("Open", act { tv.open(tallylamp.core.pages.Page.Recorded(s.id)) }, Modifier.focusName("show/open", begins = next == null), icon = Icon.RIGHT)
        if (!keeping.grown) return@SideSheet
        s.series?.let { of ->
            ListRow("Edit recording rule", act { if (of.rule.minutes > 0) keeping.ownTime(OwnTime.of(of, System.currentTimeMillis() / 1000, keeping.says, keeping.home)) else keeping.show(of) }, Modifier.focusName("show/rule"), icon = Icon.EDIT)
            ListRow(stopsRule(of), act { keeping.end(of) }, Modifier.focusName("show/end"), "Recorded episodes are kept", icon = Icon.CLOSE)
        }
        val done = s.episodes.filter { it.card.seen && !it.keep }
        if (done.isNotEmpty()) ListRow("Delete ${Say.many(done.size, "watched episode")}", act { keeping.remove(done, episodes = s.title, watched = true) }, Modifier.focusName("show/seen"), icon = Icon.TRASH)
        if (s.episodes.size > done.size) ListRow("Delete all ${Say.many(s.episodes.size, "episode")}", act { keeping.remove(s.episodes, episodes = s.title) }, Modifier.focusName("show/all"), icon = Icon.TRASH)
    }
}

/** "Resume Ada Park, 24 minutes left". With one episode its name says nothing. */
internal fun playing(s: Show, r: Recording, says: Say, now: Long): String {
    val p = r.card.progress
    val what = if (s.episodes.size > 1) " " + tallylamp.core.keep.episodeOf(r).ifEmpty { Say.midway(says.day(r.start, now)) } else ""
    return when {
        p != null && p.pos > 30 && !r.card.seen -> "Resume$what, ${Say.left((p.dur - p.pos).toLong())}"
        r.card.seen -> "Watch$what again"
        else -> "Play$what"
    }
}

/** When it is on again, by what the guide knows about that program. */
@Composable
internal fun OtherShowings(r: Recording) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val now = LocalNow.current
    val says = tv.keeping.says
    val said = asksFor(r.id) {
        // The program itself may have left the guide already; a search by its name knows about the others.
        val also = (hub.client.program(r.channel, r.start) as? Good)?.value?.also.orEmpty()
        if (also.isNotEmpty()) Good(also) else when (val a = hub.client.search(r.card.title)) {
            is Good -> Good(a.value.groups.flatMap { it.cards }.filter { it.kind == "program" && it.starts > now && it.title.equals(r.card.title, ignoreCase = true) })
            is Failed -> a
        }
    }
    SideSheet("Other airings", says.called(r.card)) {
        when (val f = said.answer) {
            null -> SheetWaiting("Searching the guide") { tv.sheets.close("again") }
            is Failed -> Unavailable(f.say, { tv.sheets.close("again") }, again = said.again)
            is Good -> if (f.value.isEmpty()) NothingHere("No other airings in the guide.") { tv.sheets.close("again") } else f.value.take(12).forEachIndexed { i, c ->
                ListRow(says.time(c.starts, now), {
                    tv.sheets.close("again")
                    tv.keeping.record(c.key.substringBeforeLast('@'), c.starts, c.ends, c.title)
                }, Modifier.focusName("again/$i", begins = i == 0), listOf(c.sub, "OK to record").filter { it.isNotEmpty() }.joinToString(". "), icon = Icon.RECORD)
            }
        }
    }
}
