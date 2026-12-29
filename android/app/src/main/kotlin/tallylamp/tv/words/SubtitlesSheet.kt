package tallylamp.tv.words

import android.content.Intent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.All
import tallylamp.core.settings.Kind
import tallylamp.core.settings.Person
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.SubtitleWords
import tallylamp.core.watch.languageOf
import tallylamp.core.wire.Subtitle
import tallylamp.core.wire.SubtitleOffer
import tallylamp.core.wire.SubtitleOffers
import tallylamp.core.words.Say
import tallylamp.player.Track
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.NumberRow
import tallylamp.tv.kit.QrCode
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.goSoon
import tallylamp.tv.watch.NumberHere
import tallylamp.tv.watch.Turns
import tallylamp.tv.watch.thisOne
import tallylamp.tv.watch.wordsName
import tallylamp.tv.watch.wordsOf

/**
 * Subtitles and captions of what is on. One that is chosen is on at once and the sheet stays, because the first one is not always the right one; and where a film has none, or none that fit, there is a
 * file to give it and a search on the internet.
 */
@Composable
internal fun SubtitlesSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.words
    val player by tv.player.state.collectAsState()
    val boot by hub.boot.collectAsState()
    val settings by tv.settings.state.collectAsState()
    val all = wordsOf(player)
    val chosen = all.firstOrNull { it.chosen }
    val kept = desk.kept
    val removed = kept?.items.orEmpty().filter { it.id in desk.gone }
    val title = s.session?.kind == "film" || s.session?.kind == "episode"
    val grown = boot?.profile?.kind != "kid"
    // Until the server has said what it keeps for this title, that there is none is not known.
    SideSheet("Subtitles", if (all.isEmpty() && removed.isEmpty() && !(title && kept == null)) "No subtitles available." + if (title && grown) " You can find some below." else "" else "") {
        ListRow("Off", { tv.watch.read(null) }, Modifier.focusName("off", begins = chosen == null), chosen = chosen == null)
        // One line for each, whatever becomes of it: what is taken away and brought back is under the same ring.
        val lines = all.map { it.id } + removed.map { WordsDesk.trackOf(it.id) }
        for (id in lines.sortedBy { l -> kept?.items?.indexOfFirst { WordsDesk.trackOf(it.id) == l } ?: -1 }) key(id) {
            val t = all.firstOrNull { it.id == id }
            val own = kept?.items?.firstOrNull { WordsDesk.trackOf(it.id) == id }
            val away = own != null && own.id in desk.gone
            ListRow(
                if (t != null) wordsName(t, all.indexOf(t) + 1) else languageOf(own?.lang.orEmpty()).ifEmpty { own?.name.orEmpty() },
                { if (away) desk.removes(own) else if (t != null && (t.playable || t.beside)) tv.watch.read(t) },
                Modifier.focusName("words/$id", begins = id == chosen?.id), if (away) "Removed. Press OK to undo." else t?.let { about(it, own) }.orEmpty(), chosen = id == chosen?.id, subLines = 2,
                onHold = if (own != null && !away && kept.change) ({ tv.sheets.show("words/one") { OneOfOurs(own) } }) else null,
            )
        }
        if (title && kept == null) desk.no.let { why ->
            if (why == null) Waiting("Loading subtitles") else {
                Words(why.say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
                ListRow("Try again", desk::again, Modifier.focusName("kept/again"), icon = Icon.REFRESH)
            }
        }
        // The captions of a channel are there only once somebody says something.
        if (!title) SwitchRow(All.Picture.captions.label, settings[All.Picture.captions], { tv.settings.choose(All.Picture.captions, it) }, Modifier.focusName("captions"), "On every channel that has captions")
        if (title && kept?.change == true) {
            MenuPart("Find more")
            ListRow("Search online", { if (kept.find) tv.sheets.show("words/find") { FindSheet(s) } else tv.sheets.show("words/find") { NotSetUp() } }, Modifier.focusName("find"), if (kept.find) "OpenSubtitles" else "OpenSubtitles is not set up yet", icon = Icon.SEARCH)
            ListRow("From a file", { fromFile(tv) }, Modifier.focusName("file"), "From a phone or a computer", icon = Icon.PHONE)
        }
        val prefs = boot?.prefs
        if (prefs != null) {
            MenuPart("Subtitle appearance")
            NumberRow(Person.subtitleSize.label, prefs.subtitleSize, Person.subtitleSize.kind as Kind.Number, { v -> hub.prefer { Person.subtitleSize.set(it, v) } }, Modifier.focusName("size"))
            Turns(Person.subtitleBack, prefs)
        }
        if (all.isNotEmpty()) NumberHere(All.Picture.wordsDelay, s.session?.key.orEmpty(), "For ${if (s.session?.kind == "episode") "this episode" else thisOne(s)} only.")
    }
}

/** While a sheet is open over the picture the words stand beside it: whoever tries which ones are right wants to read them, and so does everybody else. */
@Composable
internal fun BesideTheWords() {
    val frame = LocalTv.current.player.glass?.frame ?: return
    val space = look.space
    val dots = with(LocalDensity.current) { (space.sheetWidth + space.gutterX - space.s24).roundToPx() }
    DisposableEffect(frame, dots) {
        frame.aside = dots
        onDispose { frame.aside = 0 }
    }
}

/**
 * The banner and the bar lie where words stand: [high] dots at the lower edge of the picture, or at its upper one where [low] is false, or none. As long as one of them is there, also while it fades,
 * the words stand clear of it. [soft]: how much of it, at the side of the words, nobody has to keep clear of.
 *
 * What comes back takes the height in the pass that lays it out: the words move with what is over them, and not a frame after it.
 */
@Composable
internal fun wordsClearOf(high: Int, low: Boolean, soft: Dp): (Int) -> Unit {
    val frame = LocalTv.current.player.glass?.frame ?: return {}
    val free = with(LocalDensity.current) { soft.roundToPx() }
    // Read as they are when called: the call is handed to the layout of the banner and may come later, while the edge changes as the bar opens.
    val lowNow by rememberUpdatedState(low)
    val freeNow by rememberUpdatedState(free)
    val clears = remember(frame) {
        { dots: Int ->
            val room = maxOf(0, dots - freeNow)
            frame.clear(top = if (lowNow) 0 else room, bottom = if (lowNow) room else 0)
        }
    }
    DisposableEffect(frame, high, low, free) {
        clears(high)
        onDispose { frame.clear(0, 0) }
    }
    return clears
}

private fun about(t: Track, own: Subtitle?): String = when {
    t.beside && !t.playable -> "Couldn't load. OK to try again."
    !t.playable -> "This device can't display this subtitle format"
    own != null -> SubtitleWords.of(own)
    t.kind == Track.Kind.CAPTIONS -> if (t.silent) "Waiting for the first caption" else if (t.codec == "cea708") "Digital captions" else "Captions"
    t.codec == "teletext" -> "Teletext"
    t.kind == Track.Kind.SUBTITLE_PICTURES -> "Image subtitles have a fixed size"
    else -> ""
}

/** Held: one that the house keeps can leave it again. */
@Composable
private fun OneOfOurs(it: Subtitle) {
    val tv = LocalTv.current
    SideSheet(languageOf(it.lang).ifEmpty { it.name }, SubtitleWords.of(it)) {
        ListRow("Remove", {
            tv.sheets.close("words/one")
            tv.words.removes(it)
        }, Modifier.focusName("one/remove", begins = true), "Removes it for everyone", icon = Icon.TRASH)
    }
}

// ---- from a file ----

/** Few televisions have an app that chooses files. Where one is, it is asked, and otherwise there is only the way over a phone. */
internal fun fromFile(tv: tallylamp.tv.box.Tv) = tv.sheets.show(WordsDesk.FROM_FILE) { FromFile() }

@Composable
private fun FromFile() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.words
    val picks = remember { PickActivity.can(tv.app) }
    val key = desk.title.orEmpty()
    val at = remember(key) { hub.client.page("title/${android.net.Uri.encode(key.substringBefore('/'))}?subtitles=1") }
    DisposableEffect(Unit) {
        desk.awaited = true // what a phone sends now is what they wait for
        onDispose { desk.awaited = false }
    }
    QuestionSheet(
        "Send a file from a phone",
        if ('/' in key) "Scan with a phone, open the menu for ${Say.episode(key)} and choose Subtitles. They turn on here when they arrive."
        else "Scan with a phone and choose the file (.srt, .vtt, .ass or .ssa). They turn on here when they arrive.",
        listOfNotNull(
            Answer("Close", primary = true) { tv.sheets.close(WordsDesk.FROM_FILE) },
            if (picks) Answer("On this TV", icon = Icon.OUTSIDE) { desk.picksFor(key); tv.app.startActivity(Intent(tv.app, PickActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } else null,
        ),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
            QrCode(at.toString(), 168.dp, "QR code: $at")
            Words(at.toString(), style = look.type.small, color = look.tones.ink2, lines = 3)
        }
    }
}

// ---- online ----

@Composable
private fun NotSetUp() {
    val tv = LocalTv.current
    val at = LocalHub.current.client.page("settings/online")
    QuestionSheet(
        tallylamp.tv.services.OS_NEEDS_KEY, tallylamp.tv.services.OS_KEY_SAYS,
        listOf(Answer("Close", primary = true) { tv.sheets.close("words/find") }),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
            QrCode(at.toString(), 168.dp, "QR code: $at")
            Words(at.toString(), style = look.type.small, color = look.tones.ink2, lines = 2)
        }
    }
}

/** What there is on the internet for what is on, in one's own language first. OK gets one and it is on at once; the list stays for the next try. */
@Composable
private fun FindSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.words
    val scope = rememberCoroutineScope()
    val now = LocalNow.current
    val key = s.session?.key.orEmpty()
    val mine = desk.kept?.languages.orEmpty().ifEmpty { listOf("en") }
    var lang by remember { mutableStateOf(mine[0]) }
    var found by remember { mutableStateOf<SubtitleOffers?>(null) }
    var no by remember { mutableStateOf("") }
    var turn by remember { mutableIntStateOf(0) }
    var gets by remember { mutableStateOf("") }
    var fresh by remember { mutableStateOf(true) }
    LaunchedEffect(key, lang, turn) {
        no = ""
        when (val a = hub.client.findSubtitles(key, lang, s.session?.source.orEmpty())) {
            is Good -> found = a.value
            is Failed -> no = a.say
        }
    }
    fun get(o: SubtitleOffer) {
        if (gets.isNotEmpty()) return
        val here = desk.kept?.items?.firstOrNull { it.id == o.kept }
        if (here != null) return desk.reads(here)
        gets = o.id
        scope.launch {
            val failed = desk.adds { h, title -> h.client.fetchSubtitles(title, o.id).also { a -> if (a is Good) found = found?.let { f -> f.copy(items = f.items.map { if (it.id == o.id) it.copy(kept = a.value.id) else it }, left = f.left?.let { n -> maxOf(0, n - 1) }) } } }
            gets = ""
            if (failed == null) return@launch
            // An offer is good for half an hour. The same list is asked for anew, and they press once more.
            if ((failed as? Failed.Refused)?.code == "search_again") {
                found = null
                turn++
            }
            tv.notices.say(failed.say, Notices.Kind.WARN)
        }
    }
    val f = found
    val on = tv.player.state.collectAsState().value.tracks.firstOrNull { it.beside && it.chosen }?.id
    val credit: @Composable ColumnScope.() -> Unit = { Words("Subtitles provided by OpenSubtitles.com", Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2) }
    SideSheet("Search online", if (f == null) "" else SubtitleWords.left(f, tv.keeping.says, now), foot = credit) {
        ListRow("Language", { tv.sheets.show("words/lang") { WhichLanguage(mine, lang) { if (it != lang) { found = null; lang = it; fresh = true } } } }, Modifier.focusName("lang", begins = f == null), end = nameOf(lang))
        // Whoever has waited for the answers is on the first of them. Somebody who went to the languages meanwhile stays there.
        val memory = LocalFocusMemory.current
        LaunchedEffect(f != null) { if (f?.items.isNullOrEmpty() || memory?.last != "lang" || !fresh) return@LaunchedEffect else memory.goSoon("offer/${f!!.items[0].id}"); fresh = false }
        when {
            no.isNotEmpty() -> {
                Words(no, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
                ListRow("Try again", { found = null; turn++ }, Modifier.focusName("again"), icon = Icon.REFRESH)
            }
            f == null -> Waiting("Searching OpenSubtitles")
            f.items.isEmpty() -> Words(if (lang == "all") "No subtitles found." else "No subtitles found in ${nameOf(lang)}. Try another language.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 3)
            else -> f.items.take(MOST).forEachIndexed { i, o ->
                val here = o.kept > 0
                val plays = here && on == WordsDesk.trackOf(o.kept)
                ListRow(
                    SubtitleWords.named(o.release).ifBlank { nameOf(o.lang) }, { get(o) }, Modifier.focusName("offer/${o.id}", begins = i == 0),
                    SubtitleWords.of(o), end = if (gets == o.id) "Downloading" else if (here && !plays) "Downloaded" else "", chosen = plays, subLines = 2,
                )
            }
        }
    }
}

private fun nameOf(lang: String) = if (lang == "all") "Any language" else languageOf(lang).ifEmpty { lang }

/** Nobody reads further than this, and each of them is a line that is drawn. */
private const val MOST = 40

private val MANY = listOf("en", "es", "fr", "de", "it", "pt", "nl", "pl", "sv", "da", "no", "fi", "el", "tr", "ru", "uk", "cs", "hu", "ro", "bg", "hr", "he", "ar", "fa", "hi", "th", "vi", "id", "ja", "ko", "zh")

@Composable
private fun WhichLanguage(mine: List<String>, now: String, choose: (String) -> Unit) {
    val tv = LocalTv.current
    SideSheet("Language") {
        for (l in (mine + "all" + MANY).distinct()) ListRow(nameOf(l), { tv.sheets.close("words/lang"); choose(l) }, Modifier.focusName("lang/$l", begins = l == now), chosen = l == now)
    }
}
