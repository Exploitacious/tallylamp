package tallylamp.tv.watch

import androidx.compose.runtime.mutableIntStateOf
import tallylamp.core.house.Failed
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Card
import tallylamp.core.wire.TitlePage
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.guide.AboutPane
import tallylamp.tv.guide.OnPage
import tallylamp.tv.guide.ProgramSheet
import tallylamp.core.house.programOf
import tallylamp.tv.guide.programOf
import tallylamp.tv.guide.rowOf
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** About what is on: the program of a channel, at the moment that is watched or in the banner, or the film. */
@Composable
internal fun AboutSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val looked = tv.watch.looks
    val card = looked ?: s.card ?: return
    // It stays about what it was opened for: a new program under somebody who reads is no reason to take the page away.
    val p = remember(card.key) { s.program?.takeIf { looked == null }?.let(::programOf) ?: programOf(card, System.currentTimeMillis() / 1000) }
    if (s.place.live == null && looked == null && card.kind != "channel" && card.kind != "event") TitleAbout(s, card) else ProgramSheet(remember { OnPage(tv, hub) }, remember(card.key) { rowOf(card, hub) }, p)
}

/** The film, the episode or the recording that is on. */
@Composable
private fun TitleAbout(s: TunerState, card: Card) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val key = s.session?.key ?: card.key
    val show = key.substringBefore('/')
    val recording = s.session?.kind == "recording"
    var page by remember(show) { mutableStateOf<TitlePage?>(null) }
    var no by remember(show) { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(show, again) {
        no = ""
        if (!recording) when (val a = hub.client.title(show)) {
            is Good -> page = a.value
            is Failed -> no = a.say
        }
    }
    val e = page?.seasons?.flatMap { it.episodes }?.firstOrNull { it.key == key }
    val rec = tv.keeping.all?.firstOrNull { it.card.key == key }
    val t = page?.title
    AboutPane(
        page?.card?.wide.orEmpty().ifEmpty { card.wide }, if (recording) rec?.channelName.orEmpty() else "", card.title, e?.let { "S${it.season} E${it.number}  ${it.name}" } ?: tv.keeping.says.under(card, System.currentTimeMillis() / 1000),
        listOfNotNull(Say.year(t?.year ?: 0).ifEmpty { null }, t?.runtimeMin?.takeIf { it > 0 }?.let { Say.span(it * 60.0) }, t?.genres?.take(3)?.joinToString(", ")?.ifEmpty { null }).joinToString(", "),
        e?.plot.orEmpty().ifEmpty { t?.plot.orEmpty() }.ifEmpty { rec?.about.orEmpty() }.ifEmpty { no },
    ) {
        val cast = t?.cast.orEmpty()
        if (cast.isNotEmpty()) Words("Cast: ${cast.take(6).joinToString(", ")}", Modifier.padding(start = look.space.s12, end = look.space.s12, bottom = look.space.s12), look.type.small, look.tones.ink2, lines = 3)
        val line = s.session?.line.orEmpty()
        if (line.isNotEmpty()) Words(listOf(line, s.session?.here.orEmpty()).filter { it.isNotEmpty() }.joinToString(". "), Modifier.padding(start = look.space.s12, end = look.space.s12, bottom = look.space.s12), look.type.small, look.tones.ink2, lines = 2)
        if (!recording && page == null && no.isEmpty()) Waiting("Loading details")
        if (recording) ListRow("Recordings", { tv.open(Page.Recordings) }, Modifier.focusName("page", begins = true), icon = Icon.RECORD)
        else ListRow("View details", { tv.open(Page.Title(show)) }, Modifier.focusName("page", begins = true), icon = Icon.INFO)
        if (no.isNotEmpty()) ListRow("Try again", { again++ }, Modifier.focusName("read/again"), icon = Icon.REFRESH)
        ListRow("Watch from beginning", {
            tv.sheets.close()
            hub.tuner.startOver()
        }, Modifier.focusName("again"), icon = Icon.RESTART)
    }
}
