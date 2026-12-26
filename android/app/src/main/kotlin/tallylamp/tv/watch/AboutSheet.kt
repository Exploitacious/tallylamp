package tallylamp.tv.watch

import androidx.compose.foundation.background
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.Times
import tallylamp.core.wire.Action
import tallylamp.core.wire.Card
import tallylamp.core.wire.FlagLive
import tallylamp.core.wire.FlagNew
import tallylamp.core.wire.FlagPremiere
import tallylamp.core.wire.FlagRepeat
import tallylamp.core.wire.Program
import tallylamp.core.wire.ProgramDetail
import tallylamp.core.wire.ReminderRequest
import tallylamp.core.wire.TitlePage
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Art
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** About what is on: the program of a channel, at the moment that is watched or in the banner, or the film. */
@Composable
internal fun AboutSheet(s: TunerState) {
    val desk = LocalTv.current.watch
    val looked = desk.looks
    val card = looked ?: s.card ?: return
    // It stays about what it was opened for: a new program under somebody who reads is no reason to take the page away.
    val start = remember(card.key) { if (looked != null) looked.on?.start ?: 0 else s.program?.s ?: card.on?.start ?: 0 }
    if (s.place.live == null && looked == null && card.kind != "channel" && card.kind != "event") TitleAbout(s, card) else ProgramSheet(card, start)
}

/** The page at the right: what is told about something fills it, with what can be done under it. */
@Composable
private fun AboutPane(art: String, over: String, title: String, sub: String, facts: String, text: String, below: @Composable () -> Unit) {
    val space = look.space
    val tones = look.tones
    var whole by remember { mutableStateOf(false) }
    var cut by remember { mutableStateOf(false) }
    val scroll = rememberScrollState()
    // On a television what gets the focus is brought to a third of the height. Here that would push the title out over the top before anybody has read it: it moves only as far as it has to.
    CompositionLocalProvider(LocalBringIntoViewSpec provides object : BringIntoViewSpec {}) { Box(Modifier.fillMaxSize(), Alignment.CenterEnd) {
        Column(
            Modifier.fillMaxHeight().width(400.dp).background(tones.over, RoundedCornerShape(topStart = space.sheet, bottomStart = space.sheet))
                .padding(start = space.s16, end = space.gutterX - space.s12, top = space.gutterY, bottom = space.gutterY).verticalScroll(scroll),
        ) {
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
            Column(Modifier.padding(top = space.s12), Arrangement.spacedBy(2.dp)) {
                below()
                if (cut && !whole) ListRow("Read all of it", { whole = true }, Modifier.focusName("whole"), icon = Icon.DOWN)
            }
        }
    } }
    // All of the text at once, from its beginning.
    LaunchedEffect(whole) { if (whole) scroll.animateScrollTo(0) }
}

/**
 * The page of one program, for the full picture and for the guide: what it is, what can be done with it (the server says so), and when it is on again. [start] is when it begins, in unix
 * seconds; 0 where the channel has no listings.
 */
@Composable
fun ProgramSheet(channel: Card, start: Long) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.watch
    val scope = rememberCoroutineScope()
    var detail by remember(channel.key, start) { mutableStateOf<ProgramDetail?>(null) }
    var trouble by remember(channel.key, start) { mutableStateOf("") }
    var again by remember { mutableStateOf(0) }
    LaunchedEffect(channel.key, start, again) {
        if (start == 0L) return@LaunchedEffect
        when (val it = hub.client.program(channel.key, start)) {
            is Good -> detail = it.value
            is Failed -> trouble = it.say
        }
    }
    val now = LocalNow.current
    val times = desk.times
    val d = detail
    val p = d?.program
    val name = listOfNotNull(channel.title, p?.let { "${times.day(it.s, now)}, ${times.range(it.s, it.e)}" }).joinToString(", ")
    AboutPane(
        d?.art.orEmpty(), name, p?.t ?: channel.on?.title ?: channel.title, listOf(p?.n.orEmpty(), p?.sub.orEmpty()).filter { it.isNotEmpty() }.joinToString("  "),
        if (d == null) "" else factsOf(d, now), d?.desc.orEmpty().ifEmpty { if (d != null) "Nobody has written anything about it." else trouble.ifEmpty { if (start == 0L) "This channel has no listings." else "" } },
    ) {
        if (d == null) {
            if (start != 0L && trouble.isEmpty()) return@AboutPane Waiting()
            return@AboutPane ListRow("OK", { tv.sheets.close() }, Modifier.focusName("ok", begins = true))
        }
        val playing = hub.tuner.state.collectAsState().value
        // What is on already needs no button to put it on.
        val here = playing.card?.key == channel.key && playing.place.newest && now in d.program.s until d.program.e
        val actions = d.actions.filterNot { it.id == "watch" && here }
        actions.forEachIndexed { i, a -> ListRow(a.label, { scope.launch { if (acts(tv, a, d)) again++ } }, Modifier.focusName("act/${a.id}", begins = i == 0), a.note, icon = iconOf(a.id)) }
        val title = d.title
        if (title != null) ListRow("In the house: ${title.title}", { tv.open(Page.Title(title.key)) }, Modifier.focusName("title", begins = actions.isEmpty()), icon = Icon.MOVIES)
        if (d.also.isNotEmpty()) {
            MenuPart("Also on")
            d.also.take(8).forEachIndexed { i, c ->
                val at = c.starts.takeIf { it > 0 } ?: c.play?.start ?: c.on?.start ?: 0
                val on = channelOf(c)
                ListRow(if (at > 0) times.moment(at, now) else c.title, {
                    if (at > now) scope.launch { reminds(tv, on, at, d.program.t) } else c.play?.let { tv.watch(it) }
                }, Modifier.focusName("also/$i", begins = i == 0 && actions.isEmpty() && title == null), c.sub.ifEmpty { c.title }, icon = if (at > now) Icon.BELL else Icon.PLAY)
            }
        }
    }
}

/** The channel of another airing, whose card is a program's: "c:us:lumen@1931130000", or the channel itself. */
private fun channelOf(c: Card) = c.play?.key ?: c.key.substringBefore('@')

/** "2019, TV-PG, New". */
private fun factsOf(d: ProgramDetail, now: Long): String {
    val p: Program = d.program
    fun has(flag: Int) = p.f and flag != 0
    return listOfNotNull(
        d.year.takeIf { it > 0 }?.toString(), d.rating.ifEmpty { null },
        "Live".takeIf { has(FlagLive) }, "First showing".takeIf { has(FlagPremiere) }, "New".takeIf { has(FlagNew) && !has(FlagPremiere) }, "Seen before".takeIf { has(FlagRepeat) },
        if (now in p.s until p.e) Times.left((p.e - now).toDouble()) else null,
    ).joinToString(", ")
}

private fun iconOf(action: String) = when (action) {
    "watch" -> Icon.PLAY
    "start-over", "catchup" -> Icon.RESTART
    "record", "cancel-record" -> Icon.RECORD
    "record-series" -> Icon.CALENDAR
    "remind", "cancel-remind" -> Icon.BELL
    else -> null
}

/** Does one of them. True when the page has to be asked for anew, because there is something else to be done now. */
private suspend fun acts(tv: Tv, a: Action, d: ProgramDetail): Boolean {
    val hub = tv.hub.value ?: return false
    val channel = a.target?.key ?: d.channel.key
    val p = d.program
    when (a.id) {
        "watch", "start-over", "catchup" -> {
            tv.sheets.clear()
            a.target?.let { tv.watch(it) }
            return false
        }
        "record", "record-series" -> tv.watch.records(channel, p.s, p.e, p.t, series = a.id == "record-series")
        "cancel-record" -> tv.watch.recordings.firstOrNull { it.channel == d.channel.key && it.start <= p.s && it.stop >= p.e }?.let { r ->
            if (r.state == "recording") tv.watch.endRecording(r) else said(tv, hub.client.removeRecording(r.id), "${p.t} is not recorded")
        }
        "remind" -> reminds(tv, d.channel.key, p.s, p.t)
        "cancel-remind" -> said(tv, hub.client.forgetReminder("${d.channel.key}@${p.s}"), "The reminder is gone")
        else -> tv.notices.say("This app does not know how to do that yet", Notices.Kind.WARN)
    }
    return true
}

private suspend fun reminds(tv: Tv, channel: String, start: Long, title: String) {
    val hub = tv.hub.value ?: return
    said(tv, hub.client.remind("$channel@$start", ReminderRequest(channel, start, title, tv.settings.now[All.Recordings.before])), "You'll be reminded of $title")
}

private fun said(tv: Tv, it: Answer<*>, good: String) = if (it is Failed) tv.notices.say(it.say, Notices.Kind.WARN) else tv.notices.say(good, Notices.Kind.GOOD)

/** The film, the episode or the recording that is on. */
@Composable
private fun TitleAbout(s: TunerState, card: Card) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val key = s.session?.key ?: card.key
    val show = key.substringBefore('/')
    val recording = s.session?.kind == "recording"
    var page by remember(show) { mutableStateOf<TitlePage?>(null) }
    LaunchedEffect(show) { if (!recording) (hub.client.title(show) as? Good)?.let { page = it.value } }
    val e = page?.seasons?.flatMap { it.episodes }?.firstOrNull { it.key == key }
    val rec = tv.watch.recordings.firstOrNull { it.card.key == key }
    val t = page?.title
    AboutPane(
        page?.card?.wide.orEmpty().ifEmpty { card.wide }, if (recording) rec?.channelName.orEmpty() else "", card.title, e?.let { "S${it.season} E${it.number}  ${it.name}" } ?: card.sub,
        listOfNotNull(t?.year?.takeIf { it > 0 }?.toString(), t?.runtimeMin?.takeIf { it > 0 }?.let { Times.minutes(it * 60.0) }, t?.genres?.take(3)?.joinToString(", ")?.ifEmpty { null }).joinToString(", "),
        e?.plot.orEmpty().ifEmpty { t?.plot.orEmpty() }.ifEmpty { rec?.about.orEmpty() },
    ) {
        val cast = t?.cast.orEmpty()
        if (cast.isNotEmpty()) Words("With ${cast.take(6).joinToString(", ")}", Modifier.padding(start = look.space.s12, end = look.space.s12, bottom = look.space.s12), look.type.small, look.tones.ink2, lines = 3)
        val line = s.session?.line.orEmpty()
        if (line.isNotEmpty()) Words(listOf(line, s.session?.here.orEmpty()).filter { it.isNotEmpty() }.joinToString(". "), Modifier.padding(start = look.space.s12, end = look.space.s12, bottom = look.space.s12), look.type.small, look.tones.ink2, lines = 2)
        if (recording) ListRow("Recordings", { tv.open(Page.Recordings) }, Modifier.focusName("page", begins = true), icon = Icon.RECORD)
        else ListRow("The whole page", { tv.open(Page.Title(show)) }, Modifier.focusName("page", begins = true), icon = Icon.INFO)
        ListRow("Watch from the start", {
            tv.sheets.close()
            hub.tuner.startOver()
        }, Modifier.focusName("again"), icon = Icon.RESTART)
    }
}
