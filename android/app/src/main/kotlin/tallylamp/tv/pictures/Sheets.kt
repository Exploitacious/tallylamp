package tallylamp.tv.pictures

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import tallylamp.core.browse.id
import tallylamp.core.pictures.LastSet
import tallylamp.core.pictures.PictureDo
import tallylamp.core.pictures.PictureMenu
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockShut
import tallylamp.core.wire.Target
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.kit.Wide
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.once
import tallylamp.tv.look.look
import tallylamp.tv.settings.Unavailable

/** So many channels are named here. Any other one is put beside from its own menu, in the guide or in a search. */
private const val CHANNELS = 40

/**
 * What can stand beside what is on: just that, so that nothing here is ever refused. The house names it ([PicturesDesk.offers]), and while nobody has the line, any channel too.
 */
@Composable
internal fun BesideSheet(desk: PicturesDesk) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val of = remember { desk.changes }
    var asked by remember { mutableStateOf(false) }
    var no by remember { mutableStateOf("") }
    var turn by remember { mutableIntStateOf(0) }
    LaunchedEffect(turn) {
        asked = false
        no = desk.refresh()?.say.orEmpty()
        if (of == null) desk.looksBack()
        asked = true
    }
    val offers = desk.offers
    // The one that brings a channel in may bring in another one instead.
    val brings = of != null && of.state.let { s -> s.place.live?.ends == 0L && s.session?.joined != true }
    val any = offers?.free == true || brings
    val last = if (of == null) desk.lastTime else emptyList()
    val say = if (any) "You can add one more live channel." else "Only one channel can stream at a time. Everything listed here can play beside it."
    SideSheet(if (of == null) "Add a picture" else "Replace this picture", if (offers != null && offers.full.isEmpty() && (any || offers.rows.any { it.cards.isNotEmpty() })) say else "") {
        when {
            // What comes back from last time stands first, and the ring begins there: it is waited for.
            !asked && (offers == null || of == null) -> return@SideSheet SheetWaiting("Looking for options") { tv.sheets.close("beside") }
            offers == null && no.isNotEmpty() -> return@SideSheet Unavailable(no, { tv.sheets.close("beside") }) { turn++ }
            offers == null -> return@SideSheet Nothing("Play something first, then add a picture.")
            offers.full.isNotEmpty() && of == null -> return@SideSheet Nothing(offers.full)
        }
        val channels = if (any) channels(desk, hub.tuner.state.value.recents) else emptyList()
        val rows = offers!!.rows.filter { it.cards.isNotEmpty() } + listOfNotNull(channels.takeIf { it.isNotEmpty() }?.let { tallylamp.core.wire.Row("channels", "Channels", "channel", it) })
        if (rows.isEmpty() && last.isEmpty()) return@SideSheet Nothing("Nothing can play beside this yet. Recordings, saved movies and channels you watched recently appear here.")
        var first = true
        if (last.isNotEmpty()) {
            ListRow("Same as last time", {
                tv.sheets.close("beside")
                desk.again()
            }, Modifier.focusName("last", begins = true), LastSet.say(last), icon = Icon.REFRESH, subLines = 8)
            first = false
        }
        // A row may come while the sheet is open: each is known by its name and not by where it stands, or the ring would stay at the place and OK would add something else than what was ringed.
        for (r in rows) key(r.id) {
            MenuPart(r.title)
            val names = once(r.cards) { "${r.id}/${it.id}/${it.play?.start ?: 0}" }
            r.cards.forEachIndexed { i, c ->
                key(names[i]) {
                    ListRow(
                        c.title, { desk.chosen(c, c.play ?: Target(c.key)) }, Modifier.focusName(names[i], begins = first && i == 0), subOf(c, tv.keeping.says),
                        before = { Box(Modifier.width(56.dp), Alignment.Center) { if (c.kind == "channel" || c.wide.isEmpty() && c.poster.isEmpty()) Plate(c.title, c.logo, c.plate, c.hue, 52.dp) else Wide(c, 56.dp) } },
                    )
                }
            }
            first = false
        }
    }
}

@Composable
private fun Nothing(say: String) {
    val tv = LocalTv.current
    Words(say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 6)
    ListRow("Close", { tv.sheets.close("beside") }, Modifier.focusName("ok", begins = true))
}

private fun subOf(c: Card, says: Say) = if (c.lock == LockShut) "Locked" else if (Say.byChannel(c)) says.under(c, System.currentTimeMillis() / 1000) else listOf(c.on?.title.orEmpty(), Say.part(c), if (c.kind == "film" && c.year > 0) "${c.year}" else "").filter { it.isNotEmpty() }.distinct().joinToString(", ")

/** Where somebody was lately first, and then the list the arrows go through. */
@Composable
private fun channels(desk: PicturesDesk, recents: List<Card>): List<Card> {
    val list = LocalHub.current.lineup.value
    val on = desk.all.mapNotNull { it.state.session?.key }.toSet()
    return remember(list, recents) {
        val all = list?.let { l -> generateSequence(l.first()) { l.beside(it.key, 1) }.take(minOf(l.size, CHANNELS)).toList() }.orEmpty()
        (recents.map { list?.get(it.key) ?: it.copy(on = null) } + all).distinctBy { it.key }.filter { it.key !in on }.take(CHANNELS)
    }
}

/** What can be done with one of them. */
@Composable
internal fun PictureSheet(desk: PicturesDesk, p: Picture) {
    val tv = LocalTv.current
    val card = p.state.card ?: p.card
    // As it was when it was opened: a line that changes its words under a thumb is pressed for the wrong thing.
    val entries = remember { desk.now(p).let { if (p === desk.small) PictureMenu.corner(it) else PictureMenu.tile(it) } }
    // One that goes by its channel has no hours beside it here: the heading says the hour, and under it stands the day.
    val day = card?.takeIf(Say::byChannel)?.let { tv.keeping.says.day(it.starts, System.currentTimeMillis() / 1000) }
    SideSheet(card?.let(tv.keeping.says::called).orEmpty(), day ?: p.state.program?.t ?: card?.let(Say::part).orEmpty()) {
        entries.forEachIndexed { i, e ->
            ListRow(e.label, {
                tv.sheets.close("picture")
                desk.does(e.does, p)
            }, Modifier.focusName("picture/${e.does}", begins = i == 0), e.note, icon = iconOf(e.does, p))
        }
    }
}

private fun iconOf(d: PictureDo, p: Picture) = when (d) {
    PictureDo.FULL -> Icon.FULL
    PictureDo.SWAP -> Icon.LOOP
    PictureDo.SOUND -> Icon.VOLUME
    PictureDo.SOUND_GOES -> Icon.AUDIO
    PictureDo.PAUSE -> if (p.state.paused) Icon.PLAY else Icon.PAUSE
    PictureDo.LIVE -> Icon.TV
    PictureDo.LARGER -> Icon.EXPAND
    PictureDo.SMALLER -> Icon.UNFULL
    PictureDo.MOVE -> Icon.PIP
    PictureDo.CHANGE -> Icon.CHANNELS
    PictureDo.SIDE_BY_SIDE -> Icon.TILES
    PictureDo.ADD -> Icon.PLUS
    PictureDo.CLOSE -> Icon.CLOSE
}
