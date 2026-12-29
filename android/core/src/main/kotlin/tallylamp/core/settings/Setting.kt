package tallylamp.core.settings

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.intOrNull

/** The parts of the settings, in the order in which they are shown. */
enum class Group(val label: String) {
    THIS_TV("This TV"),
    PICTURE("Picture"),
    AUDIO("Audio and subtitles"),
    REMOTE("Remote"),
    GUIDE("Guide"),
    BANNER("Channel info and lists"),
    CHANNELS("Channels"),
    RECORDINGS("Recordings and reminders"),

    /** Movies, shows and search. */
    TITLES("Browsing and search"),
    PEOPLE("Profiles and locks"),
    LOOK("Appearance"),
    HOUSE("Household"),
    ABOUT("About"),
}

/** Whom a choice holds for, which the page says beside every one of them. */
enum class Holds(val says: String) {
    TV("Applies to this TV."),
    PROFILE("Applies to your profile on all devices."),
    EVERYONE("Applies to everyone in your household."),
}

/** What a setting may be chosen for apart from all the rest: [Settings.get] with the key of one. */
enum class Apart { NOTHING, CHANNEL, TITLE, PLAYING, GROUP }

/**
 * One thing that can be chosen for this screen: what it is saved under, what it is called, what there is to choose from and what it is until
 * somebody chooses. All of them are in [All]; a page of settings draws what stands here, and the rest of the app reads [Settings] with it.
 *
 * [id] is what is written down. It is never changed and never used for something else: a box that was updated reads what the last version wrote.
 */
class Setting<T : Any>(
    val id: String,
    val group: Group,
    val label: String,
    val default: T,
    val kind: Kind<T>,
    /** A sentence where the label alone does not say enough. */
    val about: String = "",
    val apart: Apart = Apart.NOTHING,
) {
    override fun toString() = id
}

/** Something a person takes with them to every screen (Prefs). It is here so that a page can show it beside what belongs to the screen. */
class PersonSetting<T : Any>(
    val id: String,
    val group: Group,
    val label: String,
    val kind: Kind<T>,
    val about: String = "",
    val get: (tallylamp.core.wire.Prefs) -> T,
    val set: (tallylamp.core.wire.Prefs, T) -> tallylamp.core.wire.Prefs,
)

/** A value of an enumeration as it is written down, and as it is said. */
interface Named {
    val id: String
    val label: String
}

/** What kind of thing is chosen, which decides how it is written down and which control a page draws. */
sealed class Kind<T : Any> {
    /** Null: that is no value of this kind, such as a word of a newer app. Then the default holds, and what was written stays. */
    abstract fun read(e: JsonElement): T?
    abstract fun write(value: T): JsonElement

    /** What somebody reads of it. */
    abstract fun say(value: T): String

    object Switch : Kind<Boolean>() {
        override fun read(e: JsonElement) = (e as? JsonPrimitive)?.takeUnless { it.isString }?.booleanOrNull
        override fun write(value: Boolean) = JsonPrimitive(value)
        override fun say(value: Boolean) = if (value) "On" else "Off"
    }

    class One<T>(val options: List<T>) : Kind<T>() where T : Any, T : Named {
        override fun read(e: JsonElement) = (e as? JsonPrimitive)?.takeIf { it.isString }?.let { p -> options.firstOrNull { it.id == p.content } }
        override fun write(value: T) = JsonPrimitive(value.id)
        override fun say(value: T) = value.label
    }

    /** A number out of [offered]. Another one between the least and the most is taken as it is: a later version may offer more. */
    class Number(val offered: List<Int>, private val words: (Int) -> String) : Kind<Int>() {
        /** They are steps of one scale. Otherwise some of them mean something of their own: then only those that are offered are any. */
        val isScale = offered.zipWithNext().all { (a, b) -> a < b }
        override fun read(e: JsonElement) = (e as? JsonPrimitive)?.takeUnless { it.isString }?.intOrNull?.takeIf { if (isScale) it in offered.min()..offered.max() else it in offered }
        override fun write(value: Int) = JsonPrimitive(value)
        override fun say(value: Int) = words(value)

        /** What to choose from when [now] holds: one that was chosen elsewhere, such as on the web, stands among them, so that it is seen and can be kept. */
        fun choices(now: Int): List<Int> = if (!isScale || now in offered) offered else (offered + now).sorted()

        /** One step on, for left and right. It stops at the ends. */
        fun beside(value: Int, by: Int): Int =
            if (!isScale) offered.getOrNull(offered.indexOf(value) + if (by > 0) 1 else -1) ?: value
            else if (by > 0) offered.sorted().firstOrNull { it > value } ?: value else offered.sorted().lastOrNull { it < value } ?: value
    }

    object Text : Kind<String>() {
        override fun read(e: JsonElement) = (e as? JsonPrimitive)?.takeIf { it.isString }?.content
        override fun write(value: String) = JsonPrimitive(value)
        override fun say(value: String) = value
    }

    /** Keys or ids in an order that somebody chose. */
    object Keys : Kind<List<String>>() {
        override fun read(e: JsonElement) = (e as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.takeIf { p -> p.isString }?.content }
        override fun write(value: List<String>) = JsonArray(value.map(::JsonPrimitive))
        override fun say(value: List<String>) = value.size.toString()
    }
}
