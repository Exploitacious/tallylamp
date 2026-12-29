package tallylamp.tv.play

import tallylamp.core.display.Content
import tallylamp.core.display.DisplayMode
import tallylamp.core.display.MatchSettings
import tallylamp.core.display.ModeSwitcher
import tallylamp.core.display.VideoFormat
import tallylamp.core.settings.All
import tallylamp.core.settings.BetweenChannels
import tallylamp.core.settings.Memory
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Settings
import tallylamp.core.settings.SoundWay
import tallylamp.core.wire.Prefs
import tallylamp.core.wire.Session
import tallylamp.core.wire.Track
import tallylamp.player.Between
import tallylamp.player.Matching
import tallylamp.player.ModeChooser
import tallylamp.player.Ready
import tallylamp.player.ScreenMode
import tallylamp.player.Shape
import tallylamp.player.SoundOut
import tallylamp.player.Tongues
import tallylamp.player.WordLook
import tallylamp.player.Words
import tallylamp.player.Wishes
import tallylamp.core.display.Matching as Follows
import tallylamp.player.Settings as PlayerSettings

// What somebody chose, in the player's own words. All of it is plain functions, so that every rule can be tried without a player.

fun soundOut(s: Settings): SoundOut = when (s[All.Picture.soundWay]) {
    SoundWay.PASS -> SoundOut.PASS
    SoundWay.UNPACK -> SoundOut.UNPACK
    SoundWay.STEREO -> SoundOut.STEREO
}

/** [of]: the channel or title that is on, whose own choices go before those for all. An episode has those of its show. */
fun playerSettings(s: Settings, prefs: Prefs?, of: String): PlayerSettings {
    val key = of.substringBefore('/')
    return PlayerSettings(
        between = when (s[All.Picture.between]) {
            BetweenChannels.PLAY_ON -> Between.PLAY_ON
            BetweenChannels.HOLD -> Between.HOLD
            BetweenChannels.BLACK -> Between.BLACK
        },
        sound = soundOut(s),
        soundOffsetMs = s[All.Picture.soundDelay, key],
        gainDb = s[All.Picture.gain, key].toFloat(),
        shape = when (s[All.Picture.shape, key]) {
            PictureShape.FIT -> Shape.FIT
            PictureShape.FILL -> Shape.FILL
            PictureShape.ZOOM -> Shape.ZOOM
            PictureShape.STRETCH -> Shape.STRETCH
            PictureShape.ONE_TO_ONE -> Shape.ONE_TO_ONE
        },
        zoom = s[All.Picture.zoom, key] / 100f,
        look = WordLook(
            prefs?.subtitleSize ?: 100,
            when (prefs?.subtitleBack) {
                "solid" -> WordLook.Back.SOLID
                "none" -> WordLook.Back.NONE
                else -> WordLook.Back.BOX
            },
        ),
        wordsOffsetMs = s[All.Picture.wordsDelay, of], // each episode has its own file
        matching = Matching(films = s[All.Picture.matchFilms], live = s[All.Picture.matchLive], liveAfterMs = s[All.Picture.matchAfter].toLong()),
        softwareFirst = s[All.Picture.software, key],
        ready = when (s[All.Picture.memory]) {
            Memory.SMALL -> Ready.LITTLE
            Memory.NORMAL -> Ready.NORMAL
            Memory.LARGE -> Ready.MUCH
        },
    )
}

/** Which sound and which words to begin with: what they picked for this show or channel the last time, and otherwise what goes with the person. */
fun wishesOf(session: Session, s: Settings, prefs: Prefs?): Wishes {
    val langs = prefs?.languages.orEmpty()
    val picked = session.choice
    val sound = listOfNotNull(picked?.audio?.ifEmpty { null }) + langs
    val text = picked?.text.orEmpty()
    val words = when {
        text == "off" -> Words.Off
        text.isNotEmpty() -> Words.In(listOf(text), foreign = false)
        prefs == null || prefs.subtitles == "off" -> Words.Off
        // "auto" is the first of their languages, and only when what is spoken is in none of them.
        prefs.subtitles == "auto" -> Words.In(langs.take(1), foreign = true, knows = langs)
        else -> Words.In(listOf(prefs.subtitles), foreign = prefs.subtitlesWhen == "foreign", knows = langs)
    }
    return Wishes(sound, stereo = prefs?.sound == "stereo", described = s[All.Picture.described], words = words, captions = s[All.Picture.captions] && text != "off")
}

/** Whether it comes as the transport stream it is, whose sound tracks only the server can tell apart for this player ([withSound]). */
fun streams(s: Session) = s.mode == "hls" && s.kind in setOf("channel", "event", "catchup", "recording")

/**
 * The one sound track of a channel that is asked for, or null for the main one. The player hears one track of a transport stream and would take whichever it knows best, so which
 * it is has to be said in the address. What they picked here goes first, then a voice that says what is seen for who wants that, then a language of theirs when the main one is none.
 */
fun soundOf(tracks: List<Track>, picked: String, langs: List<String>, described: Boolean): Track? {
    val main = tracks.firstOrNull { it.default } ?: tracks.firstOrNull() ?: return null
    fun plain(lang: String) = tracks.filter { Tongues.same(it.lang, lang) }.let { of -> of.firstOrNull { it.role.isEmpty() } ?: of.firstOrNull() }
    val want = when {
        picked.isNotEmpty() -> plain(picked)
        described -> tracks.firstOrNull { it.role == "described" && (main.lang.isEmpty() || Tongues.same(it.lang, main.lang)) }
        main.lang.isEmpty() || langs.any { Tongues.same(it, main.lang) } -> null
        else -> langs.firstNotNullOfOrNull(::plain)
    }
    return want?.takeIf { it.id != main.id }
}

/**
 * The list with one sound track alone. A segment without that track has the main one (docs/API.md), and no track ever has the number 1, which transport streams keep for
 * something else: so 1 is the main sound, whichever that is, and nothing has to be known about a channel before it is tuned to.
 */
fun withSound(url: String, track: Int?): String = url + (if ('?' in url) "&" else "?") + "sound=" + (track ?: MAIN_SOUND)

const val MAIN_SOUND = 1

/**
 * The switcher of core decides which mode the television should be in; when that is asked, and what waits meanwhile, is the player's. The rate it is given is already that of the fields of an
 * interlaced picture.
 */
class Modes(private val settings: () -> Settings, private val home: () -> ScreenMode) : ModeChooser {
    override fun choose(now: ScreenMode, all: List<ScreenMode>, want: ModeChooser.Wanted): ScreenMode? {
        val s = settings()
        val follows = if (want.live) s[All.Picture.matchLive] else s[All.Picture.matchFilms]
        val switcher = ModeSwitcher(
            all.map { it.mode() }, home().mode(),
            MatchSettings(if (follows) Follows.ALWAYS else Follows.OFF, resolution = s[All.Picture.matchSize], only50And60 = s[All.Picture.matchOnly], settleMillis = 0),
        )
        switcher.shown(now.mode())
        switcher.tuned("it", if (want.live) Content.CHANNEL else Content.FILM, 0)
        switcher.format(VideoFormat(want.width, want.height, want.rate.toFloat()), 0)
        return switcher.due(0)?.let { m -> all.firstOrNull { it.id == m.id } }
    }

    private fun ScreenMode.mode() = DisplayMode(id, width, height, hz)
}
