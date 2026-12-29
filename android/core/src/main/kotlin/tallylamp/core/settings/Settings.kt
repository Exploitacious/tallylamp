package tallylamp.core.settings

import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import tallylamp.core.keys.KeyMap

/**
 * What was chosen on this screen, at one moment. Only what differs from the defaults is in it, one entry for each thing: `banner.seconds`, for one
 * channel `picture.shape@c:us:harbor-news`, for a press of a key `key/watching/ok/hold`. So two that were changed in different places are put together
 * entry by entry ([merged]), and what a newer app wrote is kept although nobody here knows what it means.
 */
class Settings(entries: Map<String, JsonElement> = emptyMap()) {
    val entries: Map<String, JsonElement> = LinkedHashMap(entries)

    operator fun <T : Any> get(s: Setting<T>): T = entries[s.id]?.let(s.kind::read) ?: s.default

    /** For one channel, film or group: what was chosen for it apart, and otherwise what holds for all. */
    operator fun <T : Any> get(s: Setting<T>, of: String): T = apart(s, of) ?: this[s]

    /** What was chosen for this one thing, or null when it goes with the rest. */
    fun <T : Any> apart(s: Setting<T>, of: String): T? = if (of.isEmpty()) null else entries[s.id + AT + of]?.let(s.kind::read)

    /** [of] empty: for all. What is chosen as it would be anyway is not written down, unless it was [said] of this one: that holds when the general choice changes. */
    fun <T : Any> with(s: Setting<T>, value: T, of: String = "", said: Boolean = false): Settings {
        require(of.isEmpty() || s.apart != Apart.NOTHING) { "$s cannot be chosen for one thing alone" }
        val name = if (of.isEmpty()) s.id else s.id + AT + of
        val next = LinkedHashMap(entries)
        next.remove(name) // what was touched last stands last
        if (said || value != if (of.isEmpty()) s.default else this[s]) next[name] = s.kind.write(value)
        // The house takes 64 KB. Whoever chose a shape for hundreds of channels does not miss the first ones.
        val many = next.keys.filter { it.startsWith(s.id + AT) }
        many.take(maxOf(0, many.size - MANY)).forEach(next::remove)
        return Settings(next)
    }

    /** As it was out of the box: this one, and with it what was chosen for single things. */
    fun without(s: Setting<*>): Settings = Settings(entries.filterKeys { it != s.id && !it.startsWith(s.id + AT) })

    /** For one thing alone nothing is chosen any more: it goes with the rest again. */
    fun without(s: Setting<*>, of: String): Settings = Settings(entries - (s.id + AT + of))

    fun without(group: Group): Settings {
        val rest = All.screen.filter { it.group == group }.fold(this) { all, s -> all.without(s) }
        return if (group == Group.REMOTE) rest.with(KeyMap.DEFAULT) else rest
    }

    /**
     * Undo of what turned [before] into [after]: only what that set or took away goes back, and of it only what nobody has changed since. So a choice made after a reset stays.
     */
    fun undone(before: Settings, after: Settings): Settings {
        val out = LinkedHashMap(entries)
        for (name in before.entries.keys + after.entries.keys) {
            val was = before.entries[name]
            if (was == after.entries[name] || entries[name] != after.entries[name]) continue
            if (was == null) out.remove(name) else out[name] = was
        }
        return Settings(out)
    }

    /** All that [undone] would put back is still as [after] left it. A choice made there since, here or from elsewhere, makes the Undo of before an old one. */
    fun holds(before: Settings, after: Settings): Boolean = (before.entries.keys + after.entries.keys).all { before.entries[it] == after.entries[it] || entries[it] == after.entries[it] }

    /** What the keys do. A key that is not in here is as it was out of the box. */
    val keys: KeyMap by lazy { KeyMap.read(changedKeys(entries)).map }

    fun with(keys: KeyMap): Settings = Settings(entries.filterKeys { !it.startsWith(KEY) } + entriesOf(keys))

    fun toJson(): JsonObject = buildJsonObject {
        put("version", VERSION)
        put("set", JsonObject(entries))
    }

    override fun equals(other: Any?) = other is Settings && other.entries == entries
    override fun hashCode() = entries.hashCode()
    override fun toString() = entries.toString()

    companion object {
        private const val VERSION = 1
        private const val AT = "@"
        private const val KEY = "key/"
        private const val MANY = 300

        /** Older versions kept the last Multiview here, with its names, for whoever sat down next. It is kept for each person now (LastSet), and this is dropped. */
        private const val OF_NOBODY = "beside.last"

        /** Something else than ours, or nothing: then nobody has chosen anything. */
        fun read(json: JsonElement): Settings = Settings(((json as? JsonObject)?.get("set") as? JsonObject).orEmpty() - OF_NOBODY)

        /**
         * Two that both come from [base]: what [mine] changed holds, and for the rest what [theirs] says. When both changed the same thing it is
         * mine, because somebody stands in front of this screen and has just seen it become so.
         */
        fun merged(base: Settings, mine: Settings, theirs: Settings): Settings {
            val out = LinkedHashMap(theirs.entries)
            for (name in base.entries.keys + mine.entries.keys) {
                val now = mine.entries[name]
                if (now == base.entries[name]) continue
                out.remove(name)
                if (now != null) out[name] = now
            }
            return Settings(out)
        }

        /** `key/<place>/<key>/<press>` to the action's id, or to null where a press was taken off a key: KeyMap has them one inside the other. */
        private fun entriesOf(keys: KeyMap): Map<String, JsonElement> = buildMap {
            for ((place, of) in keys.changed()) for ((key, presses) in of) for ((press, action) in presses) {
                put("$KEY$place/$key/$press", if (action.isEmpty()) JsonNull else JsonPrimitive(action))
            }
        }

        private fun changedKeys(entries: Map<String, JsonElement>): String {
            val places = LinkedHashMap<String, LinkedHashMap<String, LinkedHashMap<String, JsonElement>>>()
            for ((name, action) in entries) {
                val (place, key, press) = name.takeIf { it.startsWith(KEY) }?.split('/')?.takeIf { it.size == 4 }?.drop(1) ?: continue
                places.getOrPut(place, ::LinkedHashMap).getOrPut(key, ::LinkedHashMap)[press] = action
            }
            return buildJsonObject {
                put("changes", JsonObject(places.mapValues { (_, keys) -> JsonObject(keys.mapValues { JsonObject(it.value) }) }))
            }.toString()
        }
    }
}
