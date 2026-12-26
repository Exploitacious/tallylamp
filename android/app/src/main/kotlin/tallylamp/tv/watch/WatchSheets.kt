package tallylamp.tv.watch

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.settings.Kind
import tallylamp.core.settings.MenuButton
import tallylamp.core.settings.Person
import tallylamp.core.settings.PersonSetting
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Setting
import tallylamp.core.settings.SoundWay
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.Heard
import tallylamp.core.watch.SLEEP_CHOICES
import tallylamp.core.watch.SleepAt
import tallylamp.core.watch.Times
import tallylamp.core.watch.languageOf
import tallylamp.core.watch.ordered
import tallylamp.core.watch.roleOf
import tallylamp.core.watch.soundName
import tallylamp.core.watch.soundOf
import tallylamp.core.wire.Card
import tallylamp.core.wire.Command
import tallylamp.core.wire.Screen
import tallylamp.core.wire.Target
import tallylamp.core.wire.TitlePage
import tallylamp.player.PlayerState
import tallylamp.player.Track
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.NumberRow
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** The sheets at the right of the running picture. What is chosen in them holds at once, and where trying makes sense they stay open for it. */
internal enum class WatchSheet { ABOUT, RECORD, BUTTON, BUTTONS, EPISODES, SUBTITLES, SOUND, SPEED, PICTURE, VERSIONS, SLEEP, SCREENS }

@Composable
internal fun WatchSheetOf(of: WatchSheet) {
    val hub = LocalHub.current
    val s by hub.tuner.state.collectAsState()
    when (of) {
        WatchSheet.ABOUT -> AboutSheet(s)
        WatchSheet.RECORD -> RecordSheet(s)
        WatchSheet.BUTTON -> ButtonSheet(s)
        WatchSheet.BUTTONS -> ButtonsSheet()
        WatchSheet.EPISODES -> EpisodesSheet(s)
        WatchSheet.SUBTITLES -> SubtitlesSheet(s)
        WatchSheet.SOUND -> SoundSheet(s)
        WatchSheet.SPEED -> SpeedSheet()
        WatchSheet.PICTURE -> PictureSheet(s)
        WatchSheet.VERSIONS -> VersionsSheet(s)
        WatchSheet.SLEEP -> SleepSheet(s)
        WatchSheet.SCREENS -> ScreensSheet(s)
    }
}

/** A setting that a sheet changes for what is on alone, with a line that makes it hold for everything. */
@Composable
private fun NumberHere(setting: Setting<Int>, of: String, about: String = "", begins: Boolean = false) {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    NumberRow(setting.label, settings[setting, of], setting.kind as Kind.Number, { tv.settings.choose(setting, it, of) }, Modifier.focusName(setting.id, begins), about)
}

private fun thisOne(s: TunerState) = when (s.session?.kind) {
    "episode" -> "this show"
    "film" -> "this movie"
    "recording" -> "this recording"
    else -> "this channel"
}

// ---- subtitles ----

internal fun wordsOf(p: PlayerState): List<Track> = p.tracks.filter { it.kind == Track.Kind.SUBTITLES || it.kind == Track.Kind.SUBTITLE_PICTURES || it.kind == Track.Kind.CAPTIONS }

internal fun wordsName(t: Track, nth: Int): String {
    val lang = languageOf(t.lang).ifEmpty { t.name.ifEmpty { if (t.kind == Track.Kind.CAPTIONS) "Captions $nth" else "Subtitles $nth" } }
    return if (t.forced) "$lang, only what is foreign" else if (t.described) "$lang, ${roleOf("hearing")}" else lang
}

internal fun subtitlesNow(p: PlayerState): String = wordsOf(p).run { firstOrNull { it.chosen }?.let { wordsName(it, indexOf(it) + 1) } } ?: "off"

@Composable
private fun SubtitlesSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val player by tv.player.state.collectAsState()
    val boot by hub.boot.collectAsState()
    val settings by tv.settings.state.collectAsState()
    val all = wordsOf(player)
    val chosen = all.firstOrNull { it.chosen }
    SideSheet("Subtitles", if (all.isEmpty()) "There are none here." else "") {
        ListRow("Off", { tv.watch.read(null) }, Modifier.focusName("off", begins = chosen == null), chosen = chosen == null)
        all.forEachIndexed { i, t ->
            val sub = when {
                !t.playable -> "This box cannot show them"
                t.kind == Track.Kind.CAPTIONS -> if (t.silent) "Nothing has been said in them yet" else "Captions"
                t.kind == Track.Kind.SUBTITLE_PICTURES -> "Pictures: their size stays as it is"
                else -> ""
            }
            ListRow(wordsName(t, i + 1), { if (t.playable) tv.watch.read(t) }, Modifier.focusName("words/${t.id}", begins = t.id == chosen?.id), sub, chosen = t.id == chosen?.id)
        }
        // The captions of a channel are there only once somebody says something.
        SwitchRow(All.Picture.captions.label, settings[All.Picture.captions], { tv.settings.choose(All.Picture.captions, it) }, Modifier.focusName("captions"))
        val prefs = boot?.prefs
        if (prefs != null) {
            MenuPart("How they look")
            NumberRow(Person.subtitleSize.label, prefs.subtitleSize, Person.subtitleSize.kind as Kind.Number, { v -> tv.watch.prefer { Person.subtitleSize.set(it, v) } }, Modifier.focusName("size"))
            Turns(Person.subtitleBack, prefs)
        }
        if (all.isNotEmpty()) NumberHere(All.Picture.wordsDelay, s.session?.key.orEmpty(), "For ${if (s.session?.kind == "episode") "this episode" else thisOne(s)} alone.")
    }
}

/** One of a few: every press takes the next. */
@Composable
private fun <T : Any> Turns(setting: PersonSetting<T>, prefs: tallylamp.core.wire.Prefs) where T : tallylamp.core.settings.Named {
    val desk = LocalTv.current.watch
    val options = (setting.kind as Kind.One<T>).options
    val now = setting.get(prefs)
    ListRow(setting.label, { options[(options.indexOf(now) + 1) % options.size].let { v -> desk.prefer { setting.set(it, v) } } }, Modifier.focusName(setting.id), end = now.label)
}

// ---- sound ----

internal fun soundNow(tv: Tv): String {
    val all = tv.player.voices()
    val v = all.firstOrNull { it.chosen } ?: return "as it comes"
    return listOf(languageOf(v.lang), soundOf(v.codec, v.channels)).filter { it.isNotEmpty() }.joinToString(", ").ifEmpty { "as it comes" }
}

@Composable
private fun SoundSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val player by tv.player.state.collectAsState()
    val settings by tv.settings.state.collectAsState()
    val voices = remember(player, s.session) { tv.player.voices() }
    val key = keyOf(s)
    SideSheet("Sound", s.session?.here.orEmpty()) {
        voices.forEachIndexed { i, v ->
            ListRow(
                if (voices.size == 1 && v.lang.isEmpty() && v.name.isEmpty()) "The one there is" else soundName(Heard(v.codec, v.channels, v.lang, v.name, v.role), i + 1),
                {
                    if (v.playable && !v.chosen) {
                        tv.player.hear(v)
                        hub.tuner.chose(audio = v.lang)
                    }
                },
                Modifier.focusName("voice/${v.id}", begins = v.chosen), if (v.playable) soundOf(v.codec, v.channels) else "This box can neither unpack nor pass it on", chosen = v.chosen,
            )
        }
        if (voices.isEmpty()) Words(if (s.tuning != null) "It is on its way." else "There is no sound here.", Modifier.padding(look.space.s12), color = look.tones.ink2)
        MenuPart("For ${thisOne(s)}")
        NumberHere(All.Picture.soundDelay, key, "Until lips and voices fit.", begins = voices.none { it.chosen })
        NumberHere(All.Picture.gain, key, if (player.sound.passed) "The receiver unpacks this sound, so it cannot be changed here." else "")
        val delay = settings[All.Picture.soundDelay, key]
        if (settings.apart(All.Picture.soundDelay, key) != null) ListRow("The same timing for everything", {
            tv.settings.choose(All.Picture.soundDelay, delay)
            tv.notices.say("Sound is ${All.Picture.soundDelay.kind.say(delay)} everywhere", Notices.Kind.GOOD)
        }, Modifier.focusName("everywhere"))
        MenuPart("For everything")
        val ways = SoundWay.entries
        val way = settings[All.Picture.soundWay]
        ListRow(All.Picture.soundWay.label, { tv.settings.choose(All.Picture.soundWay, ways[(ways.indexOf(way) + 1) % ways.size]) }, Modifier.focusName("way"), way.label)
        SwitchRow(All.Picture.described.label, settings[All.Picture.described], { tv.settings.choose(All.Picture.described, it) }, Modifier.focusName("described"), All.Picture.described.about)
    }
}

// ---- speed ----

internal val SPEEDS = listOf(0.5f, 0.75f, 1f, 1.25f, 1.5f, 1.75f, 2f)
internal fun speedOf(x: Float): String = if (x == 1f) "normal" else "${if (x % 1 == 0f) x.toInt().toString() else x.toString().trimEnd('0')} times"

@Composable
private fun SpeedSheet() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val player by tv.player.state.collectAsState()
    val s by hub.tuner.state.collectAsState()
    if (s.place.live?.ends == 0L) return SideSheet("Speed", "A channel that is live has one speed.") { ListRow("OK", { tv.sheets.close() }, Modifier.focusName("ok", begins = true)) }
    SideSheet("Speed", if (player.sound.passed) "The box unpacks the sound while it is not the normal one." else "") {
        for (x in SPEEDS) ListRow(speedOf(x).replaceFirstChar { it.uppercase() }, { tv.player.speed(x) }, Modifier.focusName("speed/$x", begins = x == player.speed), chosen = x == player.speed)
    }
}

// ---- picture ----

@Composable
private fun PictureSheet(s: TunerState) {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    val player by tv.player.state.collectAsState()
    val key = keyOf(s)
    val shape = settings[All.Picture.shape, key]
    SideSheet("Picture", "For ${thisOne(s)}. It is seen at once.") {
        for (x in PictureShape.entries) ListRow(x.label, { tv.settings.choose(All.Picture.shape, x, key) }, Modifier.focusName("shape/${x.id}", begins = x == shape), chosen = x == shape)
        if (shape == PictureShape.ZOOM) NumberHere(All.Picture.zoom, key)
        if (settings.apart(All.Picture.shape, key) != null && shape != settings[All.Picture.shape]) ListRow("Use it for everything", {
            tv.settings.choose(All.Picture.shape, shape)
            tv.settings.choose(All.Picture.zoom, settings[All.Picture.zoom, key])
            tv.notices.say("${shape.label}: that is for everything now", Notices.Kind.GOOD)
        }, Modifier.focusName("everywhere"))
        val pictures = player.tracks.filter { it.kind == Track.Kind.PICTURE }
        if (pictures.size > 1) {
            MenuPart("Which picture")
            pictures.forEachIndexed { i, t -> ListRow(if (t.height > 0) "${t.height} lines" else "Picture ${i + 1}", { tv.player.glass?.choose(Track.Kind.PICTURE, t.id) }, Modifier.focusName("picture/${t.id}"), t.name, chosen = t.chosen) }
        }
        if (s.place.live != null) {
            MenuPart("When it does not play well")
            SwitchRow(All.Picture.software.label, settings[All.Picture.software, key], { on ->
                tv.settings.choose(All.Picture.software, on, key)
                // Only a decoder that is started anew is another one.
                s.session?.source?.let { tv.hub.value?.tuner?.useSource(it) }
            }, Modifier.focusName("software"), All.Picture.software.about)
        }
    }
}

// ---- versions ----

@Composable
private fun VersionsSheet(s: TunerState) {
    val hub = LocalHub.current
    val all = LocalTv.current.watch.versions(s)
    val on = s.session?.source.orEmpty().ifEmpty { all.firstOrNull { it.best }?.source.orEmpty() }
    val live = s.place.live != null
    SideSheet(if (live) "Other versions" else "Version", if (all.size < 2) (if (live) "This channel comes in one version." else "There is one copy of it.") else s.card?.title.orEmpty()) {
        for (v in all) {
            val name = listOf(v.spec.ifEmpty { v.picture }, v.label).filter { it.isNotEmpty() }.distinct().joinToString(", ")
            val more = listOf(v.line.takeIf { !live }.orEmpty(), v.here, if (v.slow) "The provider has not been fast enough for it lately" else "", v.why).filter { it.isNotEmpty() }.joinToString(". ")
            ListRow(name.ifEmpty { v.rawName }, { if (v.source != on) hub.tuner.useSource(v.source) }, Modifier.focusName("version/${v.source}", begins = v.source == on), more, end = v.size, chosen = v.source == on, subLines = 2)
        }
        if (all.isEmpty()) ListRow("OK", { }, Modifier.focusName("ok", begins = true))
        // Until something else is on it stays with what was picked, also when that one fails.
        if (!s.target?.source.isNullOrEmpty()) ListRow("As the house chooses", { hub.tuner.useSource("") }, Modifier.focusName("any"), "The best one that works", icon = Icon.REFRESH)
    }
}

// ---- the sleep timer ----

@Composable
private fun SleepSheet(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    var now by remember { mutableStateOf(BoxClock.now) }
    LaunchedEffect(Unit) {
        while (true) {
            delay(1000)
            now = BoxClock.now
        }
    }
    val at = desk.sleep
    fun does(what: () -> Unit) {
        what()
        tv.sheets.close()
        val left = sleepNow(desk.sleep, BoxClock.now)
        tv.notices.say(if (desk.sleep == SleepAt.Never) "The sleep timer is off" else if (desk.sleep is SleepAt.Time) "It stops in ${left.removeSuffix(" left")}" else "It stops when this is over")
    }
    SideSheet("Sleep timer", if (at == SleepAt.Never) "The sound goes down, the picture stops and the line is free." else "On: ${sleepNow(at, now)}") {
        ListRow("Off", { does { desk.sleeps(SleepAt.Never) } }, Modifier.focusName("off", begins = at == SleepAt.Never), chosen = at == SleepAt.Never)
        val live = s.place.live != null && s.place.live?.ends == 0L
        val program = s.program
        if (!live || program != null) ListRow(
            if (live) "When this program is over" else if (s.session?.kind == "episode") "When this episode is over" else if (s.session?.kind == "film") "When this movie is over" else "When this is over",
            { does { desk.sleepsWithThis() } }, Modifier.focusName("end", begins = at is SleepAt.End), if (live) "${program!!.t}, at ${desk.times.clock(program.e)}" else "", chosen = at is SleepAt.End,
        )
        for (m in SLEEP_CHOICES) ListRow("In ${Times.minutes(m * 60.0)}", { does { desk.sleepsIn(m) } }, Modifier.focusName("sleep/$m", begins = at is SleepAt.Time && at.minutes == m), "At ${desk.times.clock(LocalNow.current + m * 60)}", chosen = at is SleepAt.Time && at.minutes == m)
    }
}

// ---- screens ----

/** What plays goes on at another screen, or what plays there goes on here. The one that gives it up stops first: the other finds the line free and the place saved. */
@Composable
private fun ScreensSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val scope = rememberCoroutineScope()
    var all by remember { mutableStateOf<List<Screen>?>(null) }
    var trouble by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        while (true) {
            when (val it = hub.client.screens()) {
                is Good -> all = it.value.filter { x -> !x.`this` }
                is Failed -> trouble = it.say
            }
            delay(5000)
        }
    }
    val here = s.card
    val there = all.orEmpty().filter { it.online }
    SideSheet("Screens", if (all != null && there.isEmpty()) "No other screen is on." else "") {
        if (all == null) return@SideSheet if (trouble.isEmpty()) Waiting() else Words(trouble, color = look.tones.ink2, lines = 3)
        val play = there.filter { it.playing != null }
        if (play.isNotEmpty()) {
            MenuPart("Play here")
            play.forEachIndexed { i, x -> ListRow(x.playing!!.title, { scope.launch { bringHere(tv, x) } }, Modifier.focusName("from/${x.id}", begins = i == 0), "On ${x.name}", icon = iconOf(x.kind)) }
        }
        if (here != null && there.isNotEmpty()) {
            MenuPart("Send ${here.title} to")
            there.forEachIndexed { i, x -> ListRow(x.name, { scope.launch { sendTo(tv, x, s, here) } }, Modifier.focusName("to/${x.id}", begins = i == 0 && play.isEmpty()), x.playing?.let { "Plays ${it.title}" }.orEmpty(), icon = iconOf(x.kind)) }
        }
        val away = all.orEmpty().filter { !it.online }
        if (away.isNotEmpty()) {
            MenuPart("Not on now")
            for (x in away) ListRow(x.name, { tv.notices.say("Open Tallylamp on ${x.name} first") }, Modifier.focusName("away/${x.id}", begins = there.isEmpty() && x == away.first()), icon = iconOf(x.kind))
        }
    }
}

private fun iconOf(kind: String) = when (kind) {
    "tv" -> Icon.TV
    "phone" -> Icon.PHONE
    "tablet" -> Icon.TABLET
    else -> Icon.DESKTOP
}

/** What is on, at the moment it is at: a film with its place, a channel at now, or at the moment somebody went back to. */
internal fun targetOf(s: TunerState): Target? {
    val t = s.target ?: return null
    val live = s.place.live ?: return t.copy(key = s.session?.key ?: t.key, at = s.place.at)
    return if (live.ends == 0L && s.place.atEdge) Target(s.session?.key ?: t.key, source = t.source) else t.copy(key = s.session?.key ?: t.key, start = s.place.at.toLong())
}

private suspend fun sendTo(tv: Tv, x: Screen, s: TunerState, card: Card) {
    val hub = tv.hub.value ?: return
    val target = targetOf(s) ?: return
    val stood = s.paused
    hub.tuner.pause()
    when (val it = hub.client.command(x.id, Command("play", target))) {
        is Good -> {
            hub.tuner.stop()
            tv.sheets.close()
            tv.notices.say("${card.title} goes on at ${x.name}", Notices.Kind.GOOD)
        }
        is Failed -> {
            if (!stood) hub.tuner.resume()
            tv.notices.say(it.say, Notices.Kind.WARN)
        }
    }
}

private suspend fun bringHere(tv: Tv, x: Screen) {
    val hub = tv.hub.value ?: return
    val card = x.playing ?: return
    when (val it = hub.client.command(x.id, Command("stop"))) {
        is Good -> {
            tv.sheets.close()
            delay(500) // its last word is on the way: then the place is the newest one
            hub.tuner.play(card)
        }
        is Failed -> tv.notices.say(it.say, Notices.Kind.WARN)
    }
}

// ---- recording ----

@Composable
private fun RecordSheet(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    val card = s.card
    val p = s.program
    val on = desk.records(card?.key)
    fun does(what: () -> Unit) {
        tv.sheets.close()
        what()
    }
    if (card == null) return
    SideSheet("Record", card.title) {
        if (on != null) ListRow("Stop recording", { does { desk.endRecording(on) } }, Modifier.focusName("stop", begins = true), "${on.card.title}. What is there is kept.", icon = Icon.STOP)
        if (p != null && on == null) ListRow("This program", { does { desk.records(card.key, p.s, p.e, p.t) } }, Modifier.focusName("this", begins = true), "${p.t}, until ${desk.times.clock(p.e)}", icon = Icon.RECORD)
        if (p != null) ListRow("Every new episode", { does { desk.records(card.key, p.s, p.e, p.t, series = true) } }, Modifier.focusName("every"), p.t, icon = Icon.CALENDAR)
        if (on == null) ListRow("From now on", { does { desk.records(card.key, 0, 0, p?.t ?: card.title) } }, Modifier.focusName("now", begins = p == null), "For two hours, or until somebody stops it", icon = Icon.CLOCK)
    }
}

// ---- one button, and which there are ----

@Composable
private fun ButtonSheet(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    val b = desk.buttons(s).getOrNull(desk.over.at()) ?: return
    val settings by tv.settings.state.collectAsState()
    SideSheet(b.label, "The buttons over the picture") {
        ListRow("Move it", {
            desk.carries(b.id)
            tv.sheets.close()
        }, Modifier.focusName("move", begins = true), "Then Left and Right, and OK", icon = Icon.GRIP)
        ListRow("Leave it out", {
            tv.settings.choose(All.Banner.buttonsOff, settings[All.Banner.buttonsOff] + b.id)
            tv.sheets.close()
        }, Modifier.focusName("out"), icon = Icon.CLOSE)
        ListRow("Choose the buttons", { desk.sheet(WatchSheet.BUTTONS) }, Modifier.focusName("all"), icon = Icon.CHANNELS)
        ListRow("As they were at first", {
            tv.settings.choose(All.Banner.buttons, All.Banner.buttons.default)
            tv.settings.choose(All.Banner.buttonsOff, All.Banner.buttonsOff.default)
            tv.sheets.close()
        }, Modifier.focusName("reset"), icon = Icon.REFRESH)
    }
}

@Composable
private fun ButtonsSheet() {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    val off = settings[All.Banner.buttonsOff]
    SideSheet("Buttons", "Those that are off are left out.") {
        // ponytail: the button for several pictures is not offered until there is a page for them (WatchDesk.buttons).
        ordered(settings[All.Banner.buttons]).filter { it != MenuButton.MULTIVIEW }.forEachIndexed { i, b ->
            SwitchRow(b.label, b.id !in off, { on -> tv.settings.choose(All.Banner.buttonsOff, if (on) off - b.id else off + b.id) }, Modifier.focusName("button/${b.id}", begins = i == 0))
        }
    }
}

// ---- episodes ----

@Composable
private fun EpisodesSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val key = s.session?.key.orEmpty()
    val show = key.substringBefore('/')
    var page by remember { mutableStateOf<TitlePage?>(null) }
    var trouble by remember { mutableStateOf("") }
    LaunchedEffect(show) {
        when (val it = hub.client.title(show)) {
            is Good -> page = it.value
            is Failed -> trouble = it.say
        }
    }
    val at = page
    if (at == null) return SideSheet("Episodes", trouble) { if (trouble.isEmpty()) Waiting() else ListRow("OK", { tv.sheets.close() }, Modifier.focusName("ok", begins = true)) }
    val seasons = at.seasons.sortedBy { x -> if (x.number == 0) Int.MAX_VALUE else x.number }
    val now = key.split('/').getOrNull(1)?.toIntOrNull()
    var open by remember { mutableStateOf(now ?: seasons.firstOrNull()?.number ?: 1) }
    SideSheet(at.card.title) {
        for (x in seasons) {
            if (seasons.size > 1) ListRow(x.name, { open = if (open == x.number) -1 else x.number }, Modifier.focusName("season/${x.number}"), icon = if (open == x.number) Icon.DOWN else Icon.RIGHT, end = "${x.episodes.size}")
            if (open == x.number) for (e in x.episodes) {
                val p = e.progress
                ListRow(
                    "${e.number}  ${e.name.ifEmpty { "Episode ${e.number}" }}", {
                        tv.sheets.close()
                        if (e.key != key) hub.tuner.play(Target(e.key))
                    },
                    Modifier.focusName("episode/${e.key}", begins = e.key == key), if (p != null && p.dur > 0 && !e.seen) Times.left(p.dur - p.pos) else "", end = if (e.seen) "Watched" else "", chosen = e.key == key,
                )
            }
        }
        ListRow("The whole page", { tv.open(Page.Title(show)) }, Modifier.focusName("page"), icon = Icon.SHOWS)
    }
}
