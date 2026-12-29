package tallylamp.tv.recordings

import tallylamp.tv.kit.Trouble
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Answer
import tallylamp.tv.cards.Holder
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import tallylamp.tv.kit.each
import tallylamp.core.keep.OwnTime
import tallylamp.core.pages.Page
import tallylamp.core.tune.Phase
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.MainRail
import tallylamp.tv.frame.SmallPicture
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** One show that was recorded: its rule in a sentence, the next episodes, what is left out and why, and what is here, the newest unwatched first. */
@Composable
fun RecordedPage(id: String) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val keeping = tv.keeping
    val now = LocalNow.current
    val says = keeping.says
    LaunchedEffect(hub) { keeping.follow(hub) }
    val show = keeping.kept()?.show(id)
    var looked by remember { mutableStateOf<Looked?>(null) }
    // The buttons say by themselves where the page begins, when they are there with its first picture.
    if (remember { show == null }) BeginsAt(show?.let { if (it.next != null) "do/play" else if (it.series != null && keeping.grown) "do/rule" else "do/more" })
    Box(Modifier.fillMaxSize()) {
        Row(Modifier.fillMaxSize().padding(start = look.space.rail + look.space.gutterX - look.space.s32 + look.space.s12, end = look.space.gutterX), Arrangement.spacedBy(look.space.s24)) {
            Column(Modifier.weight(1f).fillMaxHeight()) {
                if (show == null) {
                    // What could not be read is not said to be gone, and is asked for again.
                    val no = keeping.trouble.takeIf { keeping.all == null } ?: keeping.noSeries
                    if (no != null) {
                        Holder()
                        Trouble(no.say, listOf(Answer("Try again", icon = Icon.REFRESH) { hub.did("recordings") }, Answer("Recordings", icon = Icon.RECORD) { tv.open(Page.Recordings) }), Modifier.padding(look.space.s24), "This series didn't load")
                    } else if (keeping.all == null || !keeping.ruled) {
                        Holder()
                        Waiting()
                    } else {
                        Empty("Series not found", "It is no longer recorded, and no episodes are saved.", icon = Icon.LOOP, answer = Answer("Recordings", icon = Icon.RECORD) { tv.open(Page.Recordings) })
                        LaunchedEffect(Unit) { looked = null }
                    }
                    return@Column
                }
                Head(show.title, listOfNotNull(if (show.episodes.isEmpty()) null else Say.many(show.episodes.size, "episode"), if (show.bytes > 0) Say.size(show.bytes) else null).joinToString(", ")) {}
                Words(ruleOf(show), Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2, lines = 3)
                Stale(keeping)
                Row(Modifier.onFocusChanged { if (it.hasFocus) looked = null }.padding(start = look.space.s8, top = look.space.s12, bottom = look.space.s4), Arrangement.spacedBy(look.space.s12)) {
                    val next = show.next
                    if (next != null) Button(playing(show, next, says, now), { keeping.play(next) }, Modifier.focusName("do/play", begins = true), Weight.PRIMARY, Icon.PLAY)
                    val s = show.series
                    if (s != null && keeping.grown) {
                        Button("Edit", { if (s.rule.minutes > 0) keeping.ownTime(OwnTime.of(s, now, says, keeping.home)) else keeping.show(s) }, Modifier.focusName("do/rule", begins = next == null), icon = Icon.EDIT)
                    }
                    if (keeping.grown) Button("More", { tv.sheets.show("show") { ShowMenu(show) } }, Modifier.focusName("do/more", begins = next == null && s == null), icon = Icon.MORE)
                }
                val rows = RowsOf({ looked = it }, own = true)
                val coming = show.series?.coming.orEmpty().filter { r -> keeping.kept()?.let { k -> (k.coming + k.running).any { it.id == r.id } } == true }
                KeepsPlace((coming + show.episodes).map { "r/${it.id}" })
                LazyColumn(Modifier.weight(1f).fillMaxWidth(), contentPadding = PaddingValues(bottom = look.space.gutterY)) {
                    val s = show.series
                    if (s != null) {
                        item("h/next") { Heading("Next") }
                        each(coming, { "c/${it.id}" }) { _, it -> if (it.state == "recording") RunningRow(it, rows) else RecordingRow(it, rows) }
                        if (coming.isEmpty()) item("wait") { Words(s.wait.ifEmpty { "No upcoming recordings." }, Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2, lines = 2) }
                        if (s.leftOut.isNotEmpty()) {
                            item("h/out") { Heading("Skipped episodes") }
                            each(s.leftOut, { "o/${it.start}" }) { _, x ->
                                ListRow(
                                    x.why.ifEmpty { "Skipped" }, { if (keeping.grown) keeping.anyway(s.id, x.start) }, Modifier.onFocusChanged { if (it.hasFocus) looked = null }.focusName("o/${x.start}"),
                                    listOf(says.time(x.start, now), x.sub, x.code).filter { it.isNotEmpty() }.joinToString(", "), end = if (keeping.grown) "OK to record" else "",
                                )
                            }
                        }
                    }
                    item("h/here") { Heading("Episodes") }
                    recordings(show.episodes, rows)
                    if (show.episodes.isEmpty()) item("none") { Words("No episodes saved yet.", Modifier.padding(horizontal = look.space.s12), color = look.tones.ink2) }
                }
            }
            Column(Modifier.width(SIDE).fillMaxHeight().padding(top = look.space.gutterY), Arrangement.spacedBy(look.space.s16)) {
                if (hub.onAir().value.let { it.card != null && it.phase != Phase.IDLE }) SmallPicture(Modifier.size(SIDE, SIDE * 9 / 16))
                looked?.asIn(tv.keeping.kept())?.let { Told(it) }
            }
        }
        MainRail(Page.Recordings)
    }
}
