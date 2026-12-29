package tallylamp.tv.settings

import androidx.compose.runtime.Composable
import java.util.Locale
import tallylamp.core.settings.All
import tallylamp.core.settings.Elsewhere
import tallylamp.core.settings.Group
import tallylamp.core.settings.Holds
import tallylamp.core.settings.Kind
import tallylamp.core.settings.Opens
import tallylamp.core.settings.Person
import tallylamp.core.settings.PersonSetting
import tallylamp.core.settings.PictureShape
import tallylamp.core.settings.Setting
import tallylamp.core.settings.Settings
import tallylamp.core.settings.Then
import tallylamp.core.wire.Prefs
import tallylamp.core.settings.OWN
import tallylamp.core.settings.isIdle
import tallylamp.tv.kit.Icon

/** The headings that other lines are put before. */
internal const val REMINDERS = "Reminders"
internal const val SEARCHING = "Search"
internal const val CHANNEL_LIST = "Channel list"

/** One line of a part of the settings. [id] is what focus and the words at the right know it by. */
internal sealed interface Line {
    val id: String

    data class Head(val name: String) : Line {
        override val id get() = "head/$name"
    }

    /** Something of this screen, drawn by what kind of thing it is. */
    data class Screen(val of: Setting<*>) : Line {
        override val id get() = of.id
    }

    /** Something that goes with the person to every screen. */
    data class Mine(val of: PersonSetting<*>) : Line {
        override val id get() = of.id
    }

    /** Anything else: it opens or does something. */
    class Does(
        override val id: String,
        val label: String,
        val end: String = "",
        val sub: String = "",
        /** What stands at the right while it has focus. */
        val about: String = "",
        /** The sign of a [thing]. */
        val icon: Icon? = null,
        /** On or off, where it is a switch. */
        val on: Boolean? = null,
        /** The page of the web app where all of it is, as a code for a phone. */
        val phone: String? = null,
        val before: (@Composable () -> Unit)? = null,
        val onHold: (() -> Unit)? = null,
        /** One of a list of things, such as a profile, a device or a guide: only those have a sign before their name, so that the names of all plain lines begin in one column. */
        val thing: Boolean = false,
        /** What says at its end how it stands, such as a lamp or a bar. */
        val trail: (@Composable () -> Unit)? = null,
        /** OK leads somewhere or asks for more, which the small arrow says; false for a line that does its thing at once. */
        val opens: Boolean = true,
        /** Whom it holds for, where it changes something. */
        val holds: Holds? = null,
        /** It stands where something could not be had ([lacking]), and gives way to it. */
        val lacks: Boolean = false,
        val onPress: () -> Unit,
    ) : Line

    /** Words that nobody presses. */
    class Says(override val id: String, val words: String) : Line
}

/** Settings that mean something only while another one is as it is. */
private val NEEDS: Map<String, (Settings) -> Boolean> = mapOf(
    All.ThisTv.channel.id to { it[All.ThisTv.opens] == Opens.CHANNEL },
    All.ThisTv.resume.id to { it[All.ThisTv.opens] != Opens.HOME }, // whoever begins at Home never lands in a picture (core/pages/Start)
    All.Picture.zoom.id to { it[All.Picture.shape] == PictureShape.ZOOM },
    All.Picture.matchAfter.id to { it[All.Picture.matchLive] },
    All.Picture.matchSize.id to { it[All.Picture.matchFilms] || it[All.Picture.matchLive] },
    All.Picture.matchOnly.id to { it[All.Picture.matchFilms] || it[All.Picture.matchLive] },
    All.Guide.ok.id to { it[All.Guide.window] }, // without the preview OK fills the screen (All.Guide.fills)
    All.Guide.twoLineNames.id to { it[All.Guide.names] },
    All.Banner.size.id to { it[All.Banner.facts] },
    All.Banner.rate.id to { it[All.Banner.facts] },
    All.Banner.cornerAt.id to { it[All.Banner.corner] },
    All.Banner.cornerSize.id to { it[All.Banner.corner] },
    All.Banner.cornerGlass.id to { it[All.Banner.corner] },
    All.Banner.cornerDate.id to { it[All.Banner.corner] },
)

/** Where a list of this screen's settings begins something new, by the first one under each name. */
private val HEADS = mapOf(
    All.ThisTv.opens.id to "Startup", All.ThisTv.twice.id to "Exit and inactivity", All.ThisTv.watchNext.id to "TV home screen", All.ThisTv.updates.id to "Updates and tips",
    All.Picture.shape.id to "Picture", All.Picture.matchFilms.id to "Refresh rate and resolution", All.Picture.between.id to "Playback", All.Picture.besideAt.id to "Multiview",
    All.Picture.soundWay.id to "Audio on this TV", All.Picture.captions.id to "Subtitles on this TV", All.Picture.besideSound.id to "Multiview",
    All.Remote.upIsNext.id to "Channels", All.Remote.hold.id to "Buttons", All.Remote.sides.id to "Skipping",
    All.Banner.onChange.id to "Info banner", All.Banner.panel.id to "Player controls and recent channels", All.Banner.listForm.id to CHANNEL_LIST, All.Banner.clock.id to "Clock",
    All.Recordings.ask.id to "Recordings", All.Recordings.before.id to REMINDERS,
    All.Titles.shown.id to "Movies and shows", All.Searching.voice.id to SEARCHING,
)

/** What a page has of [group] from the model, in its order: what something reads, and what means something now. */
internal fun linesOf(group: Group, s: Settings, leaveOut: Set<String> = emptySet()): List<Line> = buildList {
    for (it in All.screen.filter { it.group == group && !it.isIdle && it.id !in OWN }) {
        HEADS[it.id]?.let { name -> add(Line.Head(name)) }
        if (it.id !in leaveOut && NEEDS[it.id]?.invoke(s) != false) add(Line.Screen(it))
    }
}

/** What goes with the person. When subtitles in one language are shown is a question only where a language was chosen: off is off, and the other choice says itself when. */
internal fun mineOf(group: Group, prefs: Prefs? = null): List<Line> =
    Person.all.filter { it.group == group && (it.id != Person.subtitlesWhen.id || prefs != null && prefs.subtitles !in setOf("", "off", "auto")) }.map(Line::Mine)

/** What stands at the end of a line. */
internal fun <T : Any> Setting<T>.valueIn(s: Settings): String = if (kind == Kind.Switch) "" else kind.say(s[this])

/** "English", out of "en" or "eng". */
internal fun languageOf(code: String): String = Locale.forLanguageTag(code).getDisplayLanguage(Locale.US).ifEmpty { code }

/** The ones that are offered before anybody has chosen. The house says which its own films and channels have (House.languagesFound). */
internal val LANGUAGES = listOf("en", "es", "fr", "de", "it", "pt", "nl", "pl", "uk", "ru", "tr", "ar", "hi", "ur", "zh", "ja", "ko", "vi", "tl", "sv", "no", "da", "fi", "el", "he", "ro", "hu", "cs", "sr", "hr", "sq", "fa")

/** "off", "auto" or a language, in words. */
internal fun subtitlesSay(word: String) = when (word) {
    "off" -> "Off"
    "auto" -> "Automatic"
    else -> languageOf(word)
}

/** A sentence about a setting that depends on another one, or on whether this TV has another app that plays ([players]). */
internal fun aboutOf(it: Setting<*>, s: Settings, players: Boolean): String = when (it.id) {
    // It stays chosen, for when there is one again.
    All.Picture.elsewhere.id -> if (!players && s[All.Picture.elsewhere] != Elsewhere.NEVER) "No other video app is installed, so Tallylamp plays videos on this TV." else it.about
    All.Recordings.then.id -> if (s[All.Recordings.then] == Then.SWITCH) "The channel changes as the program begins, with time to cancel. It never does when that would interrupt someone else." else it.about
    else -> it.about
}
