package tallylamp.tv.recordings

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import tallylamp.core.house.Answer as HouseSays
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.keep.Does
import tallylamp.core.keep.GOES_AFTER
import tallylamp.core.keep.goesSay
import tallylamp.core.keep.Show
import tallylamp.core.keep.does
import tallylamp.core.wire.Card
import tallylamp.core.wire.Recording
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

private fun Does.icon() = when (this) {
    Does.LIVE -> Icon.TV
    Does.FROM_START -> Icon.RESTART
    Does.RESUME, Does.PLAY -> Icon.PLAY
    Does.SEEN, Does.UNSEEN -> Icon.CHECK
    Does.HOLD, Does.LET_GO, Does.COMES_FIRST -> Icon.LOCK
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

private fun Does.label(r: Recording) = when (this) {
    Does.LIVE -> "Watch it live"
    Does.FROM_START -> if (r.state == "recording") "Watch from the start" else "Start over"
    Does.RESUME -> "Resume"
    Does.PLAY -> "Play"
    Does.SEEN -> "Mark as watched"
    Does.UNSEEN -> "Mark as not watched"
    Does.BESIDE -> "Put it beside what is on"
    Does.ELSEWHERE -> "Play in another app"
    Does.HOLD -> "Keep this one"
    Does.GOES -> "Keep it for some days"
    Does.LET_GO -> "Let it go in its turn"
    Does.COMES_FIRST -> "Record it whoever is watching"
    Does.GIVES_WAY -> "Give way to whoever is watching"
    Does.TIMES -> if (r.state == "recording") "Change the end" else "Change the times"
    Does.STOP -> "Stop and keep"
    Does.SHOW -> "All of this show"
    Does.AGAIN -> "Other showings"
    Does.END_SERIES -> "Stop recording this show"
    Does.CANCEL -> "Don't record it"
    Does.OFF_LIST -> "Take off the list"
    Does.DELETE -> "Delete"
    Does.DROP -> "Stop and delete"
}

/** After how many days one goes by itself. What nobody has begun, or somebody is in the middle of, is the house's to look after. */
@Composable
internal fun GoesAfter(r: Recording) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val house by produceState(0) { value = (hub.client.houseSettings() as? Good)?.value?.recordDays ?: 0 }
    SideSheet("Deleted by itself", r.goes.ifEmpty { "${r.card.title} stays until somebody deletes it" }) {
        for (d in GOES_AFTER) ListRow(goesSay(d, house), { tv.sheets.close("goes"); tv.keeping.goes(r, d) }, Modifier.focusName("goes/$d", begins = d == r.goAfter), if (d > 0) "From the end of the recording, or from now when that is later" else "", chosen = d == r.goAfter, subLines = 2)
    }
}

/** What can be done with one recording. [several]: begins to choose more than one. */
@Composable
internal fun RecordingMenu(r: Recording, several: ((Recording) -> Unit)?) {
    val tv = LocalTv.current
    val now = LocalNow.current
    val says = tv.keeping.says
    SideSheet(r.card.title, listOf(r.channelName, says.time(r.start, now)).filter { it.isNotEmpty() }.joinToString(", ")) {
        for ((i, d) in does(r, tv.keeping.grown, tv.pictures.can(r.card) != null, tv.outside.any).withIndex()) ListRow(
            d.label(r), {
                tv.sheets.close("recording")
                tv.keeping.run(d, r)
            },
            Modifier.focusName("does/$d", begins = i == 0), icon = d.icon(),
        )
        if (several != null && tv.keeping.grown) ListRow("Choose several", {
            tv.sheets.close("recording")
            several(r)
        }, Modifier.focusName("does/several"), icon = Icon.CHECK)
        val more = listOf(r.clash.let { if (it.isEmpty()) "" else "$it." }, r.note, r.plan).filter { it.isNotBlank() }.distinct()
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
    SideSheet("Record", channel.title) {
        if (p != null) ListRow(p.t, act { keeping.record(channel.key, p.s, p.e, p.t) }, Modifier.focusName("record/this", begins = true), if (p.e <= now) "It is over. What there is of it is kept" else if (on) "Until ${keeping.says.clock(p.e)}, with what is here of it already" else keeping.says.whenOf(p.s, p.e, now), icon = Icon.RECORD, subLines = 2)
        if (p != null && keeping.grown) ListRow("Every episode", act { keeping.record(channel.key, p.s, p.e, p.t, everyEpisode = true) }, Modifier.focusName("record/all"), "New ones, about this hour", icon = Icon.LOOP)
        if (on) ListRow("Two hours from now", act { keeping.twoHours(channel, p?.t ?: channel.title) }, Modifier.focusName("record/two", begins = p == null), "Or until somebody stops it", icon = Icon.CLOCK)
        ListRow("Other times", act { keeping.ownTime(if (p != null) tallylamp.core.keep.OwnTime.of(channel, p, keeping.says) else tallylamp.core.keep.OwnTime.empty(now, keeping.says, channel)) }, Modifier.focusName("record/own"), "Begin, end and nights as you like", icon = Icon.EDIT)
    }
}

/** What comes after a stop is not recorded any more, so it is asked about; what there is stays in any case. */
@Composable
internal fun StopQuestion(r: Recording, stop: () -> Unit, close: () -> Unit) {
    val tv = LocalTv.current
    QuestionSheet(
        "Stop recording ${r.card.title}?", "What is here is kept. It would run until ${tv.keeping.says.clock(r.stop)}.",
        listOf(Answer("Go on recording", primary = true, onPress = close), Answer("Stop and keep", icon = Icon.STOP) {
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
            ListRow("Change the rule", act { if (of.rule.minutes > 0) keeping.ownTime(tallylamp.core.keep.OwnTime.of(of, System.currentTimeMillis() / 1000, keeping.says)) else keeping.show(of) }, Modifier.focusName("show/rule"), icon = Icon.EDIT)
            ListRow("Stop recording this show", act { keeping.end(of) }, Modifier.focusName("show/end"), "What is here stays", icon = Icon.CLOSE)
        }
        val done = s.episodes.filter { it.card.seen && !it.keep }
        if (done.isNotEmpty()) ListRow("Delete ${Say.many(done.size, "watched episode")}", act { keeping.remove(done, "${Say.many(done.size, "episode")} of ${s.title} deleted.") }, Modifier.focusName("show/seen"), icon = Icon.TRASH)
        if (s.episodes.size > done.size) ListRow("Delete all ${Say.many(s.episodes.size, "episode")}", act { keeping.remove(s.episodes, "${Say.many(s.episodes.size, "episode")} of ${s.title} deleted.") }, Modifier.focusName("show/all"), icon = Icon.TRASH)
    }
}

/** "Resume Ada Park, 24 min left". With one episode its name says nothing. */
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
    val found by produceState<HouseSays<List<Card>>?>(null, r.id) {
        // The program itself may have left the guide already; a search by its name knows about the others.
        val also = (hub.client.program(r.channel, r.start) as? Good)?.value?.also.orEmpty()
        value = if (also.isNotEmpty()) Good(also) else when (val a = hub.client.search(r.card.title)) {
            is Good -> Good(a.value.groups.flatMap { it.cards }.filter { it.kind == "program" && it.starts > now && it.title.equals(r.card.title, ignoreCase = true) })
            is Failed -> a
        }
    }
    SideSheet("Other showings", r.card.title) {
        when (val f = found) {
            null -> Waiting("Looking in the guide")
            is Failed -> Words(f.say, style = look.type.body, color = look.tones.ink2, lines = 4)
            is Good -> if (f.value.isEmpty()) Words("The guide doesn't have it again.", color = look.tones.ink2, lines = 3) else f.value.take(12).forEachIndexed { i, c ->
                ListRow(says.time(c.starts, now), {
                    tv.sheets.close("again")
                    tv.keeping.record(c.key.substringBeforeLast('@'), c.starts, c.ends, c.title)
                }, Modifier.focusName("again/$i", begins = i == 0), listOf(c.sub, "OK records it").filter { it.isNotEmpty() }.joinToString(". "), icon = Icon.RECORD)
            }
        }
    }
}
