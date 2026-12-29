package tallylamp.tv.guide

import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.produceState
import tallylamp.core.house.Good
import tallylamp.core.house.Failed
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.BringIntoViewSpec
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.Do
import tallylamp.core.guide.ChannelRow
import tallylamp.core.guide.Program
import tallylamp.core.guide.facts
import tallylamp.core.wire.Card
import tallylamp.core.wire.FlagLive
import tallylamp.core.wire.FlagNew
import tallylamp.core.wire.FlagPremiere
import tallylamp.core.wire.FlagRepeat
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalSolid
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.SeeThroughGlass
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.covers
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** The page at the right: what is told about something fills it, with what can be done under it. */
@Composable
internal fun AboutPane(art: String, over: String, title: String, sub: String, facts: String, text: String, booked: @Composable () -> Unit = {}, below: @Composable () -> Unit) {
    val space = look.space
    val tones = look.tones
    var whole by remember { mutableStateOf(false) }
    var cut by remember { mutableStateOf(false) }
    val scroll = rememberScrollState()
    // On a television what gets the focus is brought to a third of the height. Here that would push the title out over the top before anybody has read it: it moves only as far as it has to.
    val solid = LocalSolid.current
    val shape = RoundedCornerShape(topStart = space.sheet, bottomStart = space.sheet)
    // Over a page it dims what it lies on and has an edge, as every sheet does ([SideSheet]).
    CompositionLocalProvider(LocalBringIntoViewSpec provides object : BringIntoViewSpec {}) { Box(Modifier.fillMaxSize().then(if (solid) Modifier.background(tones.veil) else Modifier), Alignment.CenterEnd) {
        Column(
            Modifier.covers().fillMaxHeight().width(400.dp).background(if (solid) tones.glass1 else tones.over, shape).then(if (solid) Modifier.border(1.dp, tones.lineStrong, shape) else Modifier)
                .padding(start = space.s16, end = space.gutterX - space.s12, top = space.gutterY, bottom = space.gutterY).verticalScroll(scroll),
        ) { SeeThroughGlass(if (solid) tones.glass1 else tones.over) {
            if (art.isNotEmpty() && !whole) Art(art, 340.dp, Modifier.padding(horizontal = space.s12).fillMaxWidth().height(150.dp).clip(RoundedCornerShape(space.tube)).background(tones.glass2))
            Column(Modifier.padding(horizontal = space.s12).padding(top = if (art.isEmpty()) 0.dp else space.s12), Arrangement.spacedBy(space.s4)) {
                if (over.isNotEmpty()) Words(over, style = look.type.small, color = tones.ink2)
                Words(title, style = look.type.title, lines = 3)
                if (sub.isNotEmpty()) Words(sub, style = look.type.label, lines = 2)
                if (facts.isNotEmpty()) Words(facts, style = look.type.small, color = tones.ink2, lines = 2)
                if (text.isNotEmpty()) BasicText(
                    text, Modifier.padding(top = space.s4), look.type.body.copy(color = tones.ink1), { if (it.hasVisualOverflow) cut = true }, TextOverflow.Ellipsis, maxLines = if (whole) 40 else if (art.isEmpty()) 10 else 5,
                )
            }
            booked()
            Column(Modifier.padding(top = space.s12), Arrangement.spacedBy(2.dp)) {
                below()
                if (cut && !whole) ListRow("Read more", { whole = true }, Modifier.focusName("whole"), icon = Icon.DOWN)
            }
        } }
    } }
    // All of the text at once, from its beginning.
    LaunchedEffect(whole) { if (whole) scroll.animateScrollTo(0) }
}

/**
 * The page of one program: what it is, what can be done with it, and when it is on again. The same from the guide, from the full picture and from any page. Its name and what can be done are there at once,
 * and what the house has to be asked comes into it. [p] null: the channel has no listings.
 */
@Composable
fun ProgramSheet(at: Where, c: ChannelRow, p: Program?) {
    var no by remember(p?.start) { mutableStateOf<Failed?>(null) }
    var again by remember { mutableIntStateOf(0) }
    val d = produceState(p?.let { at.room.known(c.key, it.start) }, c.key, p?.start, at.room.marks, again) {
        if (p == null) return@produceState
        when (val a = at.room.askDetail(c.key, p.start)) {
            is Good -> {
                value = a.value
                no = null
            }
            is Failed -> no = a
        }
    }.value
    val m = at.marked()
    val booked = at.asOpened(c, p)
    val words = at.room.words
    val now = LocalNow.current // the minutes left are counted down while somebody reads
    if (p == null) return AboutPane("", "", c.name, "", "", "No program information for this channel.") { ListRow("Close", { at.tv.sheets.close() }, Modifier.focusName("ok", begins = true)) }
    val facts = listOfNotNull(
        Say.year(d?.year ?: 0).ifEmpty { null }, d?.rating?.ifEmpty { null },
        "Live".takeIf { p.flags and FlagLive != 0 }, "Premiere".takeIf { p.flags and FlagPremiere != 0 }, "New".takeIf { p.flags and FlagNew != 0 && p.flags and FlagPremiere == 0 }, "Repeat".takeIf { p.flags and FlagRepeat != 0 },
        Say.left(p.start, p.stop, now).ifEmpty { null },
    ).joinToString(", ")
    AboutPane(
        d?.art.orEmpty(), "${c.name}, ${words.whenOf(p.start, p.stop, now)}", p.title, p.copy(flags = 0).facts, facts, if (d == null) no?.say.orEmpty() else d.desc.ifEmpty { "No description available." },
        booked = { BookedSays(at, c, p) },
    ) {
        val on = at.room.glass?.let { it.channel == c.key && it.start == 0L } == true
        // What is on already needs no button to put it on, where the picture is all there is under this.
        val entries = remember(d, booked) { at.entriesOf(c, p, d, m, booked!!, about = false).filterNot { it.does == Do.PLAY && on && !at.inGuide } }
        Entries(entries, begins = true) { at.does(it, c, p, d) }
        if (d == null && no != null) ListRow("Try again", { again++ }, Modifier.focusName("again", begins = entries.isEmpty()), icon = Icon.REFRESH)
        val also = d?.also.orEmpty()
        if (also.isNotEmpty()) MenuPart("Other airings")
        also.take(12).forEachIndexed { i, a -> On(at, c, a, i, now, begins = i == 0 && entries.isEmpty()) }
    }
}

/** Another airing: when, and where that is another channel. OK does there what it does on any program. */
@Composable
private fun On(at: Where, from: ChannelRow, a: Card, i: Int, now: Long, begins: Boolean) {
    val key = a.play?.key ?: a.key.substringBefore('@')
    val start = a.starts.takeIf { it > 0 } ?: a.play?.start ?: a.on?.start ?: 0
    val stop = maxOf(a.ends, a.on?.stop ?: 0, start + 60)
    val row = if (key == from.key) from else ChannelRow(key, a.sub.ifEmpty { a.title }, a.number, a.logo, a.plate, a.hue)
    val p = Program(start, stop, a.title)
    ListRow(if (start > 0) at.room.words.whenOf(start, stop, now) else a.title, { at.press(row, p) }, Modifier.focusName("also/$i", begins), row.name, { at.sheet("menu") { GuideMenu(at, row, p) } }, if (start > now) Icon.CALENDAR else Icon.PLAY)
}
