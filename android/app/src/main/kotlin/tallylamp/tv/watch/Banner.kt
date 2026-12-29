package tallylamp.tv.watch

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.house.Good
import tallylamp.core.keep.Cover
import tallylamp.core.keep.covers
import tallylamp.core.keep.partWord
import tallylamp.core.keep.word
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.Place
import tallylamp.core.keys.Press
import tallylamp.core.settings.All
import tallylamp.core.settings.When
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.Heard
import tallylamp.core.watch.Shows
import tallylamp.core.watch.factsOf
import tallylamp.core.wire.Card
import tallylamp.core.wire.LockShut
import tallylamp.core.words.Say
import tallylamp.core.keep.episodeOf
import tallylamp.player.PlayerState
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.LampState
import tallylamp.tv.kit.Passed
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.SevenBars
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.rememberBars
import tallylamp.tv.look.look

/** What a banner says of a channel, wherever that is known from: the list in memory names it with the press, and the house tells the rest. */
internal class Said(val card: Card, val title: String, val from: Long, val to: Long, val next: String, val hue: String, val sub: String = "")

/** The channel that is on is told by the house, at the moment that is watched; one that is passed or looked at by the list. */
internal fun saidOf(s: TunerState, card: Card): Said {
    val here = s.passing == null && card.key == s.card?.key
    val p = s.program?.takeIf { here }
    if (p != null) {
        val next = s.place.live?.programs?.filter { it.s >= p.e }?.minByOrNull { it.s }
        return Said(card, p.t, p.s, p.e, next?.t.orEmpty(), p.h.ifEmpty { card.hue }, listOf(p.n, p.sub).filter { it.isNotEmpty() }.joinToString(", "))
    }
    val on = card.on
    return Said(card, on?.title.orEmpty(), on?.start ?: 0, on?.stop ?: 0, on?.next.orEmpty(), card.hue)
}

/**
 * What is on: at the left the plate with the number under it, then the channel, the program large, its times with what has passed of it, a line of what it is about and what comes next; at
 * the right the time, and under it what is true of picture and sound. It answers with the press: everything it needs for that is in memory.
 */
@Composable
internal fun ChannelBanner(s: TunerState, card: Card, looks: Boolean, still: Boolean, modifier: Modifier = Modifier) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.watch
    val settings by tv.settings.state.collectAsState()
    val boot by hub.boot.collectAsState()
    val tones = look.tones
    val type = look.type
    val space = look.space
    val times = remember(boot?.prefs?.clock24) { Say(boot?.prefs?.clock24 == true) }
    val said = saidOf(s, card)
    val here = !looks && s.passing == null
    // Behind now, the bar and the minutes left are those of the moment that is watched.
    val at = if (here && s.place.live != null && !s.place.newest && s.place.at > 0) s.place.at.toLong() else LocalNow.current
    val wants = settings[All.Banner.plot] == When.ALWAYS || settings[All.Banner.plot] == When.CHANGE && !still
    LaunchedEffect(card.key, said.from, wants) {
        delay(300) // nobody reads it in a run through the channels
        if (wants) desk.askPlot(card.key, said.from)
    }
    Row(modifier.fillMaxWidth(), Arrangement.spacedBy(space.s16), Alignment.Top) {
        Column(Modifier.width(96.dp).padding(top = 3.dp), Arrangement.spacedBy(space.s4), Alignment.CenterHorizontally) {
            Plate(card.title, card.logo, card.plate, card.hue, 96.dp)
            if (card.number > 0) Words("${card.number}", style = type.label, color = tones.overInk2)
        }
        Column(Modifier.weight(1f)) {
            Row(Modifier.heightIn(min = 20.dp), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                if (said.title.isNotEmpty()) Words(if (card.kind == "event") feedOf(s, card) else card.title, Modifier.weight(1f, fill = false), type.label, tones.overInk2)
                if (desk.isFavorite(card)) Drawing(Icon.STAR_ON, size = 13.dp, color = tones.overInk2)
                if (settings[All.Banner.groupName]) GroupName(hub.lineup.collectAsState().value?.scope.orEmpty())
                val tuning = s.tuning
                if (!looks && (tuning != null || s.passing != null)) SevenBars(if (tuning != null && s.passing == null) rememberBars(tuning) { BoxClock.now } else 0, Modifier.padding(start = space.s4))
                if (looks) Words("OK to watch. Back to stay here.", Modifier.padding(start = space.s4), type.small, tones.overInk2)
            }
            // Without listings the channel itself is what is on, and that nobody knows more is said quietly.
            val name = said.title.ifEmpty { card.title }
            Words(name, style = if (name.length > LONG) type.title else type.display, color = tones.overInk, lines = if (name.length > LONG) 2 else 1)
            if (said.title.isEmpty() && card.kind != "event") Row(Modifier.padding(top = space.s4), Arrangement.spacedBy(space.s8), Alignment.CenterVertically) {
                if (card.lock == LockShut) Drawing(Icon.LOCK, size = 15.dp, color = tones.overInk2)
                Words(if (card.lock == LockShut) "Locked. OK to unlock." else "No program information", style = type.body, color = tones.overInk2)
            }
            if (said.to > said.from) {
                Row(Modifier.padding(top = space.s4), Arrangement.spacedBy(space.s12), Alignment.CenterVertically) {
                    val day = times.day(said.from, LocalNow.current).takeIf { here && it != "Today" && said.to < LocalNow.current }
                    Words(listOfNotNull(day, times.range(said.from, said.to)).joinToString(", "), style = type.body, color = tones.overInk)
                    Passed((at - said.from).toFloat() / (said.to - said.from), tones.bar(said.hue).mark, Modifier.width(140.dp), 4.dp) // short enough that the episode keeps its name with large words
                    Words(if (at >= said.to) "Ended" else Say.left((said.to - at).toDouble()), style = type.body, color = tones.overInk2)
                    if (said.sub.isNotEmpty()) Words(said.sub, Modifier.weight(1f, fill = false), type.body, tones.overInk2)
                }
            }
            if (wants && said.from > 0) {
                val plot = desk.plot(card.key, said.from)
                // Its line is kept while it is on its way: what somebody reads does not jump. Where nobody has written anything there is none.
                val room = remember(card.key, said.from) { plot == null || plot.isNotEmpty() }
                if (room) Words(plot.orEmpty().replace('\n', ' '), Modifier.widthIn(max = 660.dp).padding(top = space.s4), type.body, tones.overInk2)
            }
            if (said.next.isNotEmpty()) Words("Next: ${said.next}" + if (said.to > 0) ", ${times.clock(said.to)}" else "", Modifier.padding(top = space.s4), type.small, tones.overInk2)
            else if (said.to > 0) Words(" ", Modifier.padding(top = space.s4), type.small)
        }
        Column(horizontalAlignment = Alignment.End) {
            AtTheRight(s.takeIf { here && it.tuning == null }, tv, times)
            if (here && desk.over.shows == Shows.BANNER) WayBack(s, card)
        }
    }
}

/** Letters of a title that is too long for the large ones. */
private const val LONG = 34

/** Which channel carries a game, because its name is the title already. */
private fun feedOf(s: TunerState, card: Card): String = s.session?.takeIf { it.key == card.key }?.let { on -> on.variants.firstOrNull { it.source == on.source } ?: on.variants.firstOrNull() }?.label?.ifEmpty { null } ?: card.sub

/** After a change: which channel one key leads back to, for as long as the banner is there. */
@Composable
private fun WayBack(s: TunerState, card: Card) {
    val back = s.previous?.takeIf { it.key != card.key } ?: return
    val settings by LocalTv.current.settings.state.collectAsState()
    val byRight = settings.keys.action(Place.WATCHING, Key.RIGHT, Press.SHORT) == Action.CHANNEL_LAST
    Row(Modifier.padding(top = look.space.s8).widthIn(max = 200.dp), Arrangement.spacedBy(look.space.s4), Alignment.CenterVertically) {
        // A game's name takes two lines here: cut, nobody knows where the key leads.
        Words("Back to ${back.title}", Modifier.weight(1f, fill = false), look.type.small, look.tones.overInk2, lines = 2, align = TextAlign.End)
        if (byRight) Drawing(Icon.RIGHT, size = 12.dp, color = look.tones.overInk2)
    }
}

/** The clock, and under it the facts, each on a line of its own so that the eye finds it where it was. */
@Composable
internal fun AtTheRight(s: TunerState?, tv: Tv, times: Say, ends: String = "") {
    val settings by tv.settings.state.collectAsState()
    val player by tv.player.state.collectAsState()
    val tones = look.tones
    val type = look.type
    Column(Modifier.widthIn(min = 88.dp), horizontalAlignment = Alignment.End) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8), verticalAlignment = Alignment.CenterVertically) {
            PrivateMark()
            if (settings[All.Banner.clock]) Words(times.clock(LocalNow.current), style = type.title, color = tones.overInk)
        }
        if (ends.isNotEmpty()) Words(ends, style = type.small, color = tones.overInk2)
        if (s != null && settings[All.Banner.facts]) for (f in bannerFacts(tv, s, player)) Words(f, style = type.small, color = tones.overInk2)
        val kept = s?.let { tv.keeping.runningOn(it.card?.key, it.program) }
        if (kept != null) Row(Modifier.padding(top = 2.dp), Arrangement.spacedBy(look.space.s4), Alignment.CenterVertically) {
            // A stretch of what is on is no recording of it: a ring, and words that say so.
            val part = s.program?.let { p -> covers(kept, p.s, p.e, p.t) == Cover.PART } == true
            Lamp(if (part) LampState.FREE else LampState.ON, size = 9.dp, ink = tones.lamp)
            Words(if (part) kept.partWord() else kept.word(LocalNow.current), style = type.small, color = tones.overInk)
        }
    }
}

/** Whether the switch is on: what is put on from here goes into no history. That is what its button is about, whatever is on still. */
@Composable
internal fun privateIsOn(): Boolean = LocalHub.current.boot.collectAsState().value?.screen?.private == true

/** Whether what is on goes into no history: this screen is private, or what plays was begun while it was. */
@Composable
internal fun isPrivate(): Boolean {
    val hub = LocalHub.current
    return privateIsOn() || hub.onAir().value.private
}

/** The small mark beside the clock, wherever that stands: a closed eye and the word, since a sign alone would be a riddle. */
@Composable
internal fun PrivateMark() {
    if (!isPrivate()) return
    Row(Modifier.semantics { contentDescription = "Private" }, Arrangement.spacedBy(look.space.s4), Alignment.CenterVertically) {
        Drawing(Icon.PRIVATE, size = 15.dp, color = look.tones.overInk)
        Words("Private", style = look.type.small, color = look.tones.overInk)
    }
}

/** What is true of picture and sound now: what the server measured, and of the sound the track that is heard. */
@Composable
internal fun bannerFacts(tv: Tv, s: TunerState, player: PlayerState): List<String> {
    val settings by tv.settings.state.collectAsState()
    val session = s.session ?: return emptyList()
    val on = player.sound.takeIf { player.tag.isNotEmpty() && !player.old && it.codec.isNotEmpty() }
    val heard = tv.player.voices().firstOrNull { it.chosen }?.let { Heard(it.codec, it.channels) } ?: on?.let { Heard(it.codec, it.channels) } ?: session.quality.takeIf { it.measured && it.audio.isNotEmpty() }?.let { Heard(it.audio, it.channels) }
    return factsOf(session.quality, session.rate, heard, settings[All.Banner.size], settings[All.Banner.rate])
}

/** The name of the list the arrows go through. */
@Composable
private fun GroupName(scope: String) {
    val hub = LocalHub.current
    val name by produceState("", scope) { value = (hub.client.scopes() as? Good)?.value?.firstOrNull { it.id == scope }?.name.orEmpty() }
    if (name.isNotEmpty()) Words(name, style = look.type.small, color = look.tones.overInk2)
}

/** Which episode of a show it is, by its number and its name; of a recording that is in its entry, and not on its card. */
internal fun partOf(tv: Tv, card: Card): String = when (card.kind) {
    "recording" -> tv.keeping.all?.firstOrNull { it.card.key == card.key }?.let { r -> listOf(r.code, episodeOf(r)).filter { it.isNotEmpty() }.joinToString("  ") }.orEmpty().ifEmpty { tv.keeping.says.under(card, System.currentTimeMillis() / 1000) }
    else -> Say.part(card)
}

/** A film, an episode or a recording: what it is called, large, and over that what it is part of. */
@Composable
internal fun TitleBanner(s: TunerState, card: Card, modifier: Modifier = Modifier) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val player by tv.player.state.collectAsState()
    val times = remember(boot?.prefs?.clock24) { Say(boot?.prefs?.clock24 == true) }
    val tones = look.tones
    val left = s.place.duration - s.place.at
    val ends = if (s.place.duration > 0 && left > 0) "Ends at ${times.clock(LocalNow.current + (left / player.speed.coerceAtLeast(0.1f)).toLong())}" else ""
    Row(modifier.fillMaxWidth(), Arrangement.spacedBy(look.space.s16), Alignment.Bottom) {
        Column(Modifier.weight(1f)) {
            Row(Modifier.heightIn(min = 20.dp), Arrangement.spacedBy(look.space.s8), Alignment.CenterVertically) {
                Words(partOf(tv, card).ifEmpty { Say.year(card.year) }, Modifier.weight(1f, fill = false), look.type.label, tones.overInk2)
                s.tuning?.let { SevenBars(rememberBars(it) { BoxClock.now }) }
            }
            Words(card.title, style = look.type.display, color = tones.overInk)
        }
        Box { AtTheRight(s.takeIf { it.tuning == null }, tv, times, ends) }
    }
}
