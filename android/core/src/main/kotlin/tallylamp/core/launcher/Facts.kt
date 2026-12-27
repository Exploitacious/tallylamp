package tallylamp.core.launcher

import kotlinx.serialization.Serializable
import tallylamp.core.wire.ChannelDetail
import tallylamp.core.wire.TitlePage

/**
 * What a card does not say and somebody has to be asked for once: what a film is about, its wide picture, and whether it is for adults, which no card tells. It is kept, so that a list that is made
 * anew every half hour asks for what is new in it and for nothing else.
 */
@Serializable
data class Fact(
    /** For adults only, or [refused]: it goes on no launcher. */
    val no: Boolean = false,
    /** The house has no such thing, or not for this person. The next one may be told something else. */
    val refused: Boolean = false,
    val plot: String = "",
    /** The wide picture of the film or the show. An episode's own is on its card. */
    val wide: String = "",
    val poster: String = "",
    val tone: String = "",
    val secs: Long = 0,
    /** Of a channel: the provider's groups it is in, for whoever has hidden those. */
    val groups: List<String> = emptyList(),
    /** Of a channel: the house has locked it, or a group it is in. It can be locked and unlocked at any time, so where anything is locked this is asked anew every time. */
    val locked: Boolean = false,
    /** The rest of it is on its way to the house, and here in a moment. */
    val half: Boolean = false,
    /** Asked again after this moment. */
    val until: Long = 0,
) {
    companion object {
        /** Lists change slowly, and what a provider corrects may take a few weeks to get here. */
        private const val KEEPS = 21 * 24 * 3600L
        private const val SOON = 5 * 60L

        /** [key]: the film or the show, or one episode, whose own plot and length it then has. */
        fun of(key: String, page: TitlePage, now: Long): Fact {
            val e = page.seasons.firstNotNullOfOrNull { s -> s.episodes.firstOrNull { it.key == key } }
            val t = page.title
            val minutes = if (key == key.substringBefore('/')) t.runtimeMin else e?.runtimeMin ?: 0
            return Fact(
                t.adult, plot = e?.plot.orEmpty().ifEmpty { t.plot }, wide = t.backdropId, poster = t.posterId, tone = page.card.tone, secs = minutes * 60L,
                half = page.pending, until = now + if (page.pending) SOON else KEEPS,
            )
        }

        fun of(c: ChannelDetail, now: Long) = Fact(c.channel.adult, groups = c.channel.groups, locked = c.card.lock.isNotEmpty() || c.lockedBy.isNotEmpty(), until = now + KEEPS)

        fun none(now: Long) = Fact(no = true, refused = true, until = now + 24 * 3600)
    }
}

/** What was asked so far, the oldest first. */
@Serializable
data class Facts(val all: Map<String, Fact> = emptyMap(), val address: String = "", val person: String = "") {
    /** What of it holds for whoever is there now: another house knows other things, and what was refused to one person is not refused to the next. */
    fun of(whose: Whose): Facts = when {
        whose.address != address -> Facts(emptyMap(), whose.address, whose.person)
        whose.person != person -> Facts(all.filterValues { !it.refused }, address, whose.person)
        else -> this
    }

    operator fun get(key: String, now: Long): Fact? = all[key]?.takeIf { it.until > now }
    /** Without what was known of channels, which is to be asked again. */
    fun withoutChannels() = copy(all = all.filterKeys { !it.startsWith("c:") })
    fun with(key: String, it: Fact) = copy(all = (all - key) + (key to it))

    /** What is looked at stays, and of the rest the newest. */
    fun trimmed(used: Set<String>) = if (all.size <= MOST) this else copy(all = all.entries.reversed().sortedByDescending { it.key in used }.take(MOST).reversed().associate { it.toPair() })

    companion object {
        private const val MOST = 160
    }
}
