package tallylamp.tv.settings

import androidx.compose.runtime.Composable
import java.util.Locale
import tallylamp.core.settings.All
import tallylamp.core.settings.Group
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
        val icon: Icon? = null,
        /** On or off, where it is a switch. */
        val on: Boolean? = null,
        /** The page of the web app where all of it is, as a code for a phone. */
        val phone: String? = null,
        val before: (@Composable () -> Unit)? = null,
        val onHold: (() -> Unit)? = null,
        val onPress: () -> Unit,
    ) : Line

    /** Words that nobody presses. */
    class Says(override val id: String, val words: String) : Line
}

/** Settings that mean something only while another one is as it is. */
private val NEEDS: Map<String, (Settings) -> Boolean> = mapOf(
    All.ThisTv.channel.id to { it[All.ThisTv.opens] == Opens.CHANNEL },
    All.Picture.zoom.id to { it[All.Picture.shape] == PictureShape.ZOOM },
    All.Picture.matchAfter.id to { it[All.Picture.matchLive] },
    All.Picture.matchSize.id to { it[All.Picture.matchFilms] || it[All.Picture.matchLive] },
    All.Picture.matchOnly.id to { it[All.Picture.matchFilms] || it[All.Picture.matchLive] },
    All.Locks.open.id to { it[All.Locks.settings] },
    All.Locks.channelsOnly.id to { it[All.Locks.settings] && it[All.Locks.open] != 0 },
)

/** Where a list of this screen's settings begins something new, by the first one under each name. */
private val HEADS = mapOf(
    All.ThisTv.opens.id to "Start", All.ThisTv.twice.id to "Leaving", All.ThisTv.updates.id to "Updates and hints",
    All.Picture.shape.id to "Picture", All.Picture.matchFilms.id to "Match the television", All.Picture.soundWay.id to "Sound", All.Picture.captions.id to "Subtitles", All.Picture.memory.id to "Playing", All.Picture.besideSound.id to "Several pictures",
    All.Remote.upIsNext.id to "Channels", All.Remote.hold.id to "Keys", All.Remote.sides.id to "Skipping",
    All.Banner.onChange.id to "Banner", All.Banner.panel.id to "Bar and recent channels", All.Banner.listForm.id to "Channel list", All.Banner.corner.id to "Clock",
    All.Recordings.ask.id to "Recordings", All.Recordings.before.id to "Reminders",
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

/** The ones people here may want, before anybody has said what they speak. The house says which its own films and channels have (House.languagesFound). */
internal val LANGUAGES = listOf("en", "es", "fr", "de", "it", "pt", "nl", "pl", "uk", "ru", "tr", "ar", "hi", "ur", "zh", "ja", "ko", "vi", "tl", "sv", "no", "da", "fi", "el", "he", "ro", "hu", "cs", "sr", "hr", "sq", "fa")

/** "off", "auto" or a language, in words. */
internal fun subtitlesSay(word: String) = when (word) {
    "off" -> "Off"
    "auto" -> "When I don't follow what is spoken"
    else -> languageOf(word)
}

/** A sentence about a setting that depends on another one. */
internal fun aboutOf(it: Setting<*>, s: Settings): String = when (it.id) {
    All.Recordings.then.id -> if (s[All.Recordings.then] == Then.SWITCH) "It changes as the program begins, and there is time to say no. It never changes when that would stop somebody else." else it.about
    else -> it.about
}
