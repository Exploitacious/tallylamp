package tallylamp.core.guide

import kotlinx.serialization.Serializable
import tallylamp.core.words.Say

/** All times in this package are unix seconds, unless a name says millis. */
const val HALF_HOUR = 1_800L
const val HOUR = 3_600L
const val DAY = 86_400L

/** The guide is held and asked for in pages of this many rows by this much time. */
const val PAGE_ROWS = 30
const val PAGE_SECONDS = 4 * HOUR

/** A channel as a row of the guide. */
@Serializable
data class ChannelRow(
    val key: String,
    val name: String,
    val number: Int = 0,
    val logo: String = "",
    val plate: String = "",
    val hue: String = "",
    /** How many days back the provider keeps this channel; 0 when it keeps nothing. */
    val catchupDays: Int = 0,
    val favorite: Boolean = false,
    /** The measured picture, "1080p60", when somebody measured it. */
    val spec: String = "",
    /** The house locked it: "shut" while it needs a PIN here, and then nobody says what is on; "open" while one has opened it. */
    val lock: String = "",
) {
    val shut: Boolean get() = lock == SHUT

    companion object {
        const val SHUT = "shut"

        /** The house locked it, and a PIN has opened it here for now. */
        const val OPEN = "open"
    }
}

/** One entry of a channel's listings. The description is asked for one program at a time, not here. */
@Serializable
data class Program(
    val start: Long,
    val stop: Long,
    val title: String,
    val sub: String = "",
    val code: String = "",
    val hue: String = "",
    val flags: Int = 0,
)

/** One page asked of the server: [limit] rows from [offset], for the hours from [from] to [to]. */
data class PageRequest(val scope: String, val offset: Int, val limit: Int, val from: Long, val to: Long)

/** A window of the guide as the server answers it. rows[i] belongs to channels[i]. */
data class GuidePage(
    val offset: Int,
    val total: Int,
    val channels: List<ChannelRow>,
    val rows: List<List<Program>>,
    /** Names the server's snapshot of the guide; another one means that what was read before is old. */
    val version: Long = 0,
    /** The earliest start and the latest end the whole guide holds; 0 when the server does not say. */
    val first: Long = 0,
    val last: Long = 0,
)

/** Where pages come from. It does its own waiting off the caller's thread and gives up when cancelled. */
fun interface GuideSource {
    suspend fun page(request: PageRequest): GuidePage

    /** The place of a channel number in a list, where the source can tell; null where it cannot. */
    suspend fun indexOf(scope: String, number: Int): Int? = null
}

/** The time now. Not a `() -> Long`: that would box a Long on every frame. */
fun interface Clock {
    fun now(): Long
}

/** What is known of an episode in one line: "New, S4 E66, The one with the boat". */
val Program.facts: String get() = Say.facts(flags, code, sub)
