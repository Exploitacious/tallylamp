package tallylamp.tv.watch

import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.browse.sentence
import tallylamp.core.browse.unnamed
import tallylamp.core.browse.versionNotes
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
import tallylamp.core.words.Say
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
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.NumberRow
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.iconOf
import tallylamp.tv.look.look
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.SheetWaiting
import tallylamp.tv.settings.BUTTONS_NAME
import tallylamp.tv.settings.Pending
import tallylamp.tv.settings.Unavailable

/** The sheets at the right of the running picture. What is chosen in them holds at once, and where trying makes sense they stay open for it. */
internal enum class WatchSheet { ABOUT, BUTTON, BUTTONS, EPISODES, SUBTITLES, SOUND, DELAY, SPEED, PICTURE, VERSIONS, SLEEP, SCREENS }

@Composable
internal fun WatchSheetOf(of: WatchSheet) {
    val hub = LocalHub.current
    val s by hub.tuner.state.collectAsState()
    when (of) {
        WatchSheet.ABOUT -> AboutSheet(s)
        WatchSheet.BUTTON -> ButtonSheet(s)
        WatchSheet.BUTTONS -> ButtonsSheet()
        WatchSheet.EPISODES -> EpisodesSheet(s)
        WatchSheet.SUBTITLES -> tallylamp.tv.words.SubtitlesSheet(s)
        WatchSheet.SOUND -> SoundSheet(s, delay = false)
        WatchSheet.DELAY -> SoundSheet(s, delay = true)
        WatchSheet.SPEED -> SpeedSheet()
        WatchSheet.PICTURE -> PictureSheet(s)
        WatchSheet.VERSIONS -> VersionsSheet(s)
        WatchSheet.SLEEP -> SleepSheet(s)
        WatchSheet.SCREENS -> ScreensSheet(s)
    }
}

/** A setting that a sheet changes for what is on alone, with a line that makes it hold for everything. */
@Composable
internal fun NumberHere(setting: Setting<Int>, of: String, about: String = "", begins: Boolean = false) {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    NumberRow(setting.label, settings[setting, of], setting.kind as Kind.Number, { tv.settings.choose(setting, it, of) }, Modifier.focusName(setting.id, begins), about)
}

internal fun thisOne(s: TunerState) = when (s.session?.kind) {
    "episode" -> "this show"
    "film" -> "this movie"
    "recording" -> "this recording"
    else -> "this channel"
}

// ---- subtitles ----

/**
 * What can be read along. Every channel may have captions, and nobody knows before somebody says something in them: those that never have are only offered where there is nothing else, and once and not in
 * both of their kinds.
 */
internal fun wordsOf(p: PlayerState): List<Track> {
    val all = p.tracks.filter { it.kind == Track.Kind.SUBTITLES || it.kind == Track.Kind.SUBTITLE_PICTURES || it.kind == Track.Kind.CAPTIONS }
    val (silent, rest) = all.partition { it.silent && !it.chosen }
    return rest.ifEmpty { silent.take(1) }
}

internal fun wordsName(t: Track, nth: Int): String {
    val lang = languageOf(t.lang).ifEmpty { t.name.ifEmpty { if (t.kind == Track.Kind.CAPTIONS) "Captions $nth" else "Subtitles $nth" } }
    return if (t.forced) "$lang, foreign parts only" else if (t.described) "$lang, ${roleOf("hearing")}" else lang
}

internal fun subtitlesNow(p: PlayerState): String = wordsOf(p).run { firstOrNull { it.chosen }?.let { wordsName(it, indexOf(it) + 1) } } ?: "Off"

/** One of a few: every press takes the next. */
@Composable
internal fun <T : Any> Turns(setting: PersonSetting<T>, prefs: tallylamp.core.wire.Prefs) where T : tallylamp.core.settings.Named {
    val hub = LocalHub.current
    val options = (setting.kind as Kind.One<T>).options
    val now = setting.get(prefs)
    ListRow(setting.label, { options[(options.indexOf(now) + 1) % options.size].let { v -> hub.prefer { setting.set(it, v) } } }, Modifier.focusName(setting.id), end = now.label)
}

// ---- sound ----

internal fun soundNow(tv: Tv): String {
    val all = tv.player.voices()
    val v = all.firstOrNull { it.chosen } ?: return "Default"
    return listOf(languageOf(v.lang), soundOf(v.codec, v.channels)).filter { it.isNotEmpty() }.joinToString(", ").ifEmpty { "Default" }
}

/** [delay]: somebody pressed the button for the delay, so that is where the sheet begins. */
@Composable
private fun SoundSheet(s: TunerState, delay: Boolean) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val player by tv.player.state.collectAsState()
    val settings by tv.settings.state.collectAsState()
    val voices = remember(player, s.session) { tv.player.voices() }
    val key = keyOf(s)
    SideSheet("Audio", s.session?.here.orEmpty()) {
        voices.forEachIndexed { i, v ->
            ListRow(
                if (voices.size == 1 && v.lang.isEmpty() && v.name.isEmpty()) "Only audio track" else soundName(Heard(v.codec, v.channels, v.lang, v.name, v.role), i + 1),
                {
                    if (v.playable && !v.chosen) {
                        tv.player.hear(v)
                        hub.tuner.chose(audio = v.lang)
                    }
                },
                Modifier.focusName("voice/${v.id}", begins = v.chosen && !delay), if (v.playable) soundOf(v.codec, v.channels) else "This device can't play this format", chosen = v.chosen,
            )
        }
        if (voices.isEmpty()) Words(if (s.tuning != null) "Loading audio" else "No audio track available", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 2)
        MenuPart("For ${thisOne(s)}")
        NumberHere(All.Picture.soundDelay, key, "Adjust until the audio matches the video.", begins = delay || voices.none { it.chosen })
        NumberHere(All.Picture.gain, key, if (player.sound.passed) "Turn off passthrough to change the volume on this device." else "")
        val late = settings[All.Picture.soundDelay, key]
        if (settings.apart(All.Picture.soundDelay, key) != null) ListRow("Set this delay as the default", {
            tv.settings.choose(All.Picture.soundDelay, late)
            tv.notices.say("Audio delay is ${All.Picture.soundDelay.kind.say(late)} for all channels and titles", Notices.Kind.GOOD)
        }, Modifier.focusName("everywhere"))
        MenuPart("All channels and titles")
        val ways = SoundWay.entries
        val way = settings[All.Picture.soundWay]
        ListRow(All.Picture.soundWay.label, { tv.settings.choose(All.Picture.soundWay, ways[(ways.indexOf(way) + 1) % ways.size]) }, Modifier.focusName("way"), way.label)
        SwitchRow(All.Picture.described.label, settings[All.Picture.described], { tv.settings.choose(All.Picture.described, it) }, Modifier.focusName("described"), All.Picture.described.about)
    }
}

// ---- speed ----

internal val SPEEDS = listOf(0.5f, 0.75f, 1f, 1.25f, 1.5f, 1.75f, 2f)
internal fun speedOf(x: Float): String = if (x == 1f) "Normal" else "${if (x % 1 == 0f) x.toInt().toString() else x.toString().trimEnd('0')}x"

@Composable
private fun SpeedSheet() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val player by tv.player.state.collectAsState()
    val s by hub.tuner.state.collectAsState()
    if (s.place.live?.ends == 0L) return SideSheet("Playback speed", "Live TV plays at normal speed.") { ListRow("Close", { tv.sheets.close() }, Modifier.focusName("ok", begins = true)) }
    SideSheet("Playback speed", if (player.sound.passed) "Other speeds turn off audio passthrough while they play." else "") {
        for (x in SPEEDS) ListRow(speedOf(x), { tv.player.speed(x) }, Modifier.focusName("speed/$x", begins = x == player.speed), chosen = x == player.speed)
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
    SideSheet("Picture", "For ${thisOne(s)}. Changes apply right away.") {
        for (x in PictureShape.entries) ListRow(x.label, { tv.settings.choose(All.Picture.shape, x, key) }, Modifier.focusName("shape/${x.id}", begins = x == shape), chosen = x == shape)
        if (shape == PictureShape.ZOOM) NumberHere(All.Picture.zoom, key)
        if (settings.apart(All.Picture.shape, key) != null && shape != settings[All.Picture.shape]) ListRow("Set as default", {
            tv.settings.choose(All.Picture.shape, shape)
            tv.settings.choose(All.Picture.zoom, settings[All.Picture.zoom, key])
            tv.notices.say("${shape.label} is now the default", Notices.Kind.GOOD)
        }, Modifier.focusName("everywhere"))
        val pictures = player.tracks.filter { it.kind == Track.Kind.PICTURE }
        if (pictures.size > 1) {
            MenuPart("Video track")
            pictures.forEachIndexed { i, t -> ListRow(if (t.height > 0) "${t.height}p" else "Video ${i + 1}", { tv.player.glass?.choose(Track.Kind.PICTURE, t.id) }, Modifier.focusName("picture/${t.id}"), t.name, chosen = t.chosen) }
        }
        if (s.place.live != null) {
            MenuPart("Playback troubleshooting")
            SwitchRow(All.Picture.software.label, settings[All.Picture.software, key], { on ->
                tv.settings.choose(All.Picture.software, on, key)
                // Only a decoder that is started anew is another one.
                s.session?.source?.let { tv.hub.value?.tuner?.useSource(it) }
            }, Modifier.focusName("software"), All.Picture.software.about)
        }
    }
}

// ---- versions ----

/** A movie or a show has versions, a channel or an event has feeds. There may be none of either to name, and then the sheet says so and closes by its button. */
@Composable
private fun VersionsSheet(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val all = tv.watch.versions(s)
    val on = s.session?.source.orEmpty().ifEmpty { all.firstOrNull { it.best }?.source.orEmpty() }
    val live = s.place.live != null
    val one = if (live) "feed" else "version"
    SideSheet(
        versionsName(s),
        when (all.size) {
            0 -> "No ${one}s available"
            1 -> "Only one $one is available"
            else -> s.card?.title.orEmpty()
        },
    ) {
        for (v in all) {
            val name = listOf(v.spec.ifEmpty { v.picture }, v.label).filter { it.isNotEmpty() }.distinct().joinToString(", ")
            // Why it plays is a choice between several: of the only one, the head of the sheet has said that.
            val more = versionNotes(unnamed(v.line.takeIf { !live }.orEmpty(), name), v.here, if (v.slow) "Recent streams from this $one have been slow" else "", v.why.takeIf { all.size > 1 }.orEmpty())
            ListRow(name.ifEmpty { v.rawName }, { if (v.source != on) hub.tuner.useSource(v.source) }, Modifier.focusName("version/${v.source}", begins = v.source == on), more, end = sentence(v.size), chosen = v.source == on, subLines = 3)
        }
        // Until something else is on it stays with what was picked, also when that one fails.
        if (!s.target?.source.isNullOrEmpty()) ListRow("Automatic", { hub.tuner.useSource("") }, Modifier.focusName("any"), "The server picks the best one that works", icon = Icon.REFRESH, subLines = 2)
        if (all.isEmpty()) ListRow("Close", { tv.sheets.close() }, Modifier.focusName("ok", begins = true))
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
        // Opened from its button, the button is there again and says how long it is.
        if (desk.shows(MenuButton.SLEEP)) return
        val left = sleepNow(desk.sleep, BoxClock.now, s)
        tv.notices.say(if (desk.sleep == SleepAt.Never) "Sleep timer is off" else if (desk.sleep is SleepAt.Time) "Playback stops in ${left.removeSuffix(" left")}" else "Playback stops when this ends")
    }
    SideSheet("Sleep timer", if (at == SleepAt.Never) "Fades out and stops playback when the time is up." else if (at is SleepAt.Time) "Playback stops in ${sleepNow(at, now, s).removeSuffix(" left")}." else "Playback stops when this ends.") {
        ListRow("Off", { does { desk.sleeps(SleepAt.Never) } }, Modifier.focusName("off", begins = at == SleepAt.Never), chosen = at == SleepAt.Never)
        val live = s.place.live != null && s.place.live?.ends == 0L
        val program = s.program
        if (!live || program != null) ListRow(
            atTheEnd(s),
            { does { desk.sleepsWithThis() } }, Modifier.focusName("end", begins = at is SleepAt.End), if (live) "${program!!.t}, at ${desk.times.clock(program.e)}" else "", chosen = at is SleepAt.End,
        )
        for (m in SLEEP_CHOICES) ListRow("In ${Say.span(m * 60.0)}", { does { desk.sleepsIn(m) } }, Modifier.focusName("sleep/$m", begins = at is SleepAt.Time && at.minutes == m), "At ${desk.times.clock(LocalNow.current + m * 60)}", chosen = at is SleepAt.Time && at.minutes == m)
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
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(again) {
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
    val away = all.orEmpty().filter { !it.online }
    val play = there.filter { it.playing != null }
    val sends = here != null && there.isNotEmpty()
    SideSheet("Devices", if (there.isEmpty() && away.isNotEmpty()) "No other devices are online." else "") {
        if (all == null) return@SideSheet if (trouble.isEmpty()) SheetWaiting { tv.sheets.close() } else Unavailable(trouble, { tv.sheets.close() }) { trouble = ""; again++ }
        if (play.isNotEmpty()) {
            MenuPart("Play here")
            play.forEachIndexed { i, x -> ListRow(tv.keeping.says.called(x.playing!!), { scope.launch { bringHere(tv, x) } }, Modifier.focusName("from/${x.id}", begins = i == 0), "Playing on ${x.name}", icon = iconOf(x.kind)) }
        }
        if (here != null && sends) {
            MenuPart("Send ${tv.keeping.says.called(here)} to")
            there.forEachIndexed { i, x -> ListRow(x.name, { scope.launch { sendTo(tv, x, s, here) } }, Modifier.focusName("to/${x.id}", begins = i == 0 && play.isEmpty()), x.playing?.let { "Playing ${tv.keeping.says.called(it)}" }.orEmpty(), icon = iconOf(x.kind)) }
        }
        if (away.isNotEmpty()) {
            MenuPart("Offline devices")
            for (x in away) ListRow(x.name, { tv.notices.say("Open Tallylamp on ${x.name} first") }, Modifier.focusName("away/${x.id}", begins = play.isEmpty() && !sends && x == away.first()), icon = iconOf(x.kind))
        }
        if (play.isEmpty() && !sends && away.isEmpty()) NothingHere(if (there.isEmpty()) "No other devices are online." else "Nothing is playing on your other devices.") { tv.sheets.close() }
    }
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
            tv.notices.say("${tv.keeping.says.called(card)} continues on ${x.name}", Notices.Kind.GOOD)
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

// ---- one button, and which there are ----

@Composable
private fun ButtonSheet(s: TunerState) {
    val tv = LocalTv.current
    val desk = tv.watch
    // The one that was held, also when others come and go beside it while the sheet stands.
    val id = remember { desk.buttons(s).getOrNull(desk.over.at())?.id }
    val b = desk.buttons(s).firstOrNull { it.id == id }
    // Its button has gone from under it: a sheet with nothing in it would hold the keys and show nothing.
    if (b == null) return LaunchedEffect(Unit) { tv.sheets.close("watch/${WatchSheet.BUTTON.name}") }
    val settings by tv.settings.state.collectAsState()
    SideSheet(b.label, "Player controls") {
        ListRow("Move button", {
            desk.carries(b.id)
            tv.sheets.close()
        }, Modifier.focusName("move", begins = true), "Move with Left or Right. Press OK to finish.", icon = Icon.GRIP, subLines = 2)
        ListRow("Hide button", {
            tv.settings.choose(All.Banner.buttonsOff, settings[All.Banner.buttonsOff] + b.id)
            tv.sheets.close()
        }, Modifier.focusName("out"), icon = Icon.CLOSE)
        ListRow(BUTTONS_NAME, { desk.sheet(WatchSheet.BUTTONS) }, Modifier.focusName("all"), icon = Icon.CHANNELS)
        ListRow("Reset to default", {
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
    SideSheet(BUTTONS_NAME, "Choose the buttons to show during playback.") {
        ordered(settings[All.Banner.buttons]).forEachIndexed { i, b ->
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
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(show, again) {
        trouble = ""
        when (val it = hub.client.title(show)) {
            is Good -> page = it.value
            is Failed -> trouble = it.say
        }
    }
    val at = page
    if (at == null) return SideSheet("Episodes") { if (trouble.isEmpty()) SheetWaiting { tv.sheets.close() } else Unavailable(trouble, { tv.sheets.close() }) { again++ } }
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
                    Modifier.focusName("episode/${e.key}", begins = e.key == key), if (p != null && p.dur > 0 && !e.seen) Say.left(p.dur - p.pos) else "", end = if (e.seen) "Watched" else "", chosen = e.key == key,
                )
            }
        }
        ListRow("View details", { tv.open(Page.Title(show)) }, Modifier.focusName("page"), icon = Icon.SHOWS)
    }
}
