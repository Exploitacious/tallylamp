package tallylamp.core.keys

import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonObject

private const val VERSION = 1

/** Saved as this when a press was taken off a key, so that it goes to the system. */
private const val UNBOUND = ""

/** place id to key id to press id to action id, as saved, also what this version does not know. */
private typealias Changes = Map<String, Map<String, Map<String, String>>>

/**
 * Which key does what: the defaults and the changes a person made. Never changed in place. No change is
 * taken that would leave a place without a way back, or full screen without a way to the settings.
 */
class KeyMap private constructor(private val changes: Changes) {
    /** A loaded map, and what of the saved text could not be used. */
    class Loaded(val map: KeyMap, val problems: List<String>)

    fun action(place: Place, key: Key, press: Press): Action? {
        val saved = changes[place.id]?.get(key.id)?.get(press.id) ?: return default(place, key, press)
        if (saved == UNBOUND) return null
        // An action of a newer app: the default still works here, and the newer app finds its change kept.
        return Action.byId(saved) ?: default(place, key, press)
    }

    fun default(place: Place, key: Key, press: Press): Action? = DEFAULTS[place]?.get(key)?.of(press)

    fun isChanged(place: Place, key: Key): Boolean = changes[place.id]?.containsKey(key.id) == true

    /** The keys that do something in a place, for the table in the settings. */
    fun keys(place: Place): List<Key> {
        val more = changes[place.id]?.keys.orEmpty().map { Key(it) }
        return (DEFAULTS[place]?.keys.orEmpty() + more).distinct()
            .filter { key -> Press.entries.any { action(place, key, it) != null } || isChanged(place, key) }
    }

    /**
     * The map with one press given [action], or taken off the key when null. Null when that would strand
     * a place; [stranded] on the answer of [trying] says which.
     */
    fun with(place: Place, key: Key, press: Press, action: Action?): KeyMap? =
        trying(place, key, press, action).takeIf { it.stranded().isEmpty() }

    /** The map as it would be, unchecked, to say what a change would strand. */
    fun trying(place: Place, key: Key, press: Press, action: Action?): KeyMap {
        val presses = changes[place.id]?.get(key.id).orEmpty().toMutableMap()
        if (action == default(place, key, press)) presses.remove(press.id) else presses[press.id] = action?.id ?: UNBOUND
        return KeyMap(edited(place, key, presses))
    }

    /** The key as it was out of the box. Null when another change relies on this one and would strand a place. */
    fun reset(place: Place, key: Key): KeyMap? =
        KeyMap(edited(place, key, emptyMap())).takeIf { it.stranded().isEmpty() }

    /** Everything as it was out of the box. */
    fun reset(): KeyMap = DEFAULT

    private fun edited(place: Place, key: Key, presses: Map<String, String>): Changes {
        val keys = changes[place.id].orEmpty().toMutableMap()
        if (presses.isEmpty()) keys.remove(key.id) else keys[key.id] = presses
        return changes.toMutableMap().apply { if (keys.isEmpty()) remove(place.id) else put(place.id, keys) }
    }

    /**
     * Places nobody could get out of with the Shield's own remote: no key goes back, or, from full screen,
     * no chain of keys reaches the settings.
     */
    fun stranded(): List<Place> = Place.entries.filter { place ->
        if (place == Place.WATCHING) !reachesSettings() else actions(place).none { it.back }
    }

    private fun actions(place: Place): List<Action> =
        Key.SHIELD.flatMap { key -> Press.entries.mapNotNull { action(place, key, it) } }

    private fun reachesSettings(): Boolean {
        val seen = hashSetOf(Place.WATCHING)
        val queue = ArrayDeque(listOf(Place.WATCHING))
        while (queue.isNotEmpty()) {
            for (action in actions(queue.removeFirst())) {
                if (action.settings) return true
                val next = action.opens ?: continue
                if (seen.add(next)) queue.add(next)
            }
        }
        return false
    }

    /** What was changed, for whoever writes it down one by one: place, key and press to an action, or to nothing where a press was taken off a key. */
    internal fun changed(): Map<String, Map<String, Map<String, String>>> = changes

    fun toJson(): String = buildJsonObject {
        put("version", VERSION)
        putJsonObject("changes") {
            for ((place, keys) in changes.toSortedMap()) {
                putJsonObject(place) {
                    for ((key, presses) in keys.toSortedMap()) {
                        putJsonObject(key) {
                            for ((press, action) in presses.toSortedMap()) {
                                put(press, if (action == UNBOUND) JsonNull else JsonPrimitive(action))
                            }
                        }
                    }
                }
            }
        }
    }.toString()

    override fun equals(other: Any?) = other is KeyMap && other.changes == changes
    override fun hashCode() = changes.hashCode()

    companion object {
        val DEFAULT = KeyMap(emptyMap())

        /**
         * Reads saved changes. Unknown places, keys and actions are kept for the app that knows them and
         * change nothing here. A place the changes would strand gets its defaults back.
         */
        fun read(text: String): Loaded {
            val problems = ArrayList<String>()
            val root = try {
                Json.parseToJsonElement(text)
            } catch (e: SerializationException) {
                return Loaded(DEFAULT, listOf("the saved button changes are damaged"))
            }
            val places = (root as? JsonObject)?.get("changes")?.obj()
                ?: return Loaded(DEFAULT, listOf("the saved button changes are not in a form this app knows"))
            val changes = LinkedHashMap<String, Map<String, Map<String, String>>>()
            for ((place, keys) in places) {
                val kept = LinkedHashMap<String, Map<String, String>>()
                for ((key, presses) in keys.obj() ?: notRead(problems, place)) {
                    val saved = LinkedHashMap<String, String>()
                    for ((press, action) in presses.obj() ?: notRead(problems, "$place, $key")) {
                        when {
                            action is JsonNull -> saved[press] = UNBOUND
                            action is JsonPrimitive && action.isString -> saved[press] = action.content
                            else -> problems.add("$place, $key: not an action")
                        }
                    }
                    if (saved.isNotEmpty()) kept[key] = saved
                }
                if (kept.isNotEmpty()) changes[place] = kept
            }
            var map = KeyMap(changes)
            for (place in map.stranded()) {
                problems.add("${place.label}: its buttons led nowhere and are back to normal")
                changes.remove(place.id)
            }
            map = KeyMap(changes)
            // Full screen can also be cut off by what was changed in the places on its way.
            if (map.stranded().isNotEmpty()) {
                problems.add("the saved button changes led nowhere and are all back to normal")
                map = DEFAULT
            }
            return Loaded(map, problems)
        }

        private fun JsonElement.obj() = this as? JsonObject

        /** Says that a part of the saved text was not what it should be, and stands for nothing in its place. */
        private fun notRead(problems: MutableList<String>, where: String): Map<String, JsonElement> {
            problems.add("$where: not in a form this app knows")
            return emptyMap()
        }
    }
}
