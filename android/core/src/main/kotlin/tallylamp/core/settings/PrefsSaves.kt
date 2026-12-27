package tallylamp.core.settings

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.WireJson
import tallylamp.core.wire.Prefs

/** With what is at its default too: a choice back to the default is a choice, and has to be said. */
private val Whole = Json(WireJson) { encodeDefaults = true }

private fun Prefs.fields(): JsonObject = Whole.encodeToJsonElement(Prefs.serializer(), this).jsonObject
fun Prefs.with(fields: Map<String, JsonElement>): Prefs = if (fields.isEmpty()) this else Whole.decodeFromJsonElement(Prefs.serializer(), JsonObject(fields() + fields))

/**
 * What goes with a person to the house. Only what was chosen is sent, so that a value that was changed elsewhere a moment before is not put back, with the number of the press: of two saves that overtake each
 * other the later press stands (docs/API.md, preferences). One is on its way at a time, and what is chosen meanwhile goes with the next.
 *
 * It lives on the thread of [scope], which in the app is the main one.
 */
class PrefsSaves(
    private val scope: CoroutineScope,
    /** The time in milliseconds: the number of a press grows also from one start of the app to the next. */
    private val clock: () -> Long,
    private val send: suspend (JsonObject) -> Answer<Prefs>,
    /** The house would not take these: each is to be again what the house has. */
    private val refused: (Failed, Map<String, JsonElement>) -> Unit,
) {
    private var unsent = LinkedHashMap<String, JsonElement>()
    private var sent: Map<String, JsonElement> = emptyMap()

    /** What the house has for each field that is on its way: where a refused one goes back to. */
    private val had = HashMap<String, JsonElement>()
    private var waiting = mutableListOf<() -> Unit>()
    private var press = 0L
    private var running: Job? = null

    /** What is on its way stands over whatever an answer of the house says until the house has it. */
    fun over(p: Prefs): Prefs = p.with(sent + unsent)

    /** [yes]: the house has it. */
    fun change(was: Prefs, now: Prefs, yes: () -> Unit = {}) {
        val before = was.fields()
        val changed = now.fields().filter { before[it.key] != it.value }
        if (changed.isEmpty()) return yes()
        for (name in changed.keys) if (name !in had) had[name] = before.getValue(name)
        unsent.putAll(changed)
        waiting += yes
        press = maxOf(clock(), press + 1)
        if (running?.isActive != true) running = scope.launch { drain() }
    }

    /** Another person is here: what was chosen by the one before is not saved as this one's. */
    fun forget() {
        running?.cancel()
        unsent.clear()
        sent = emptyMap()
        had.clear()
        waiting.clear()
    }

    private suspend fun drain() {
        while (unsent.isNotEmpty()) {
            sent = unsent
            unsent = LinkedHashMap()
            val asked = waiting
            waiting = mutableListOf()
            val answer = send(JsonObject(sent + ("press" to JsonPrimitive(press))))
            val batch = sent
            sent = emptyMap()
            when (answer) {
                is Good -> {
                    val saved = answer.value.fields()
                    for (name in batch.keys) if (name in unsent) had[name] = saved.getValue(name) else had.remove(name)
                    asked.forEach { it() }
                }
                is Failed -> {
                    // What was chosen again since goes with the next save, and stays.
                    val back = batch.keys.filter { it !in unsent }.mapNotNull { name -> had.remove(name)?.let { name to it } }.toMap()
                    refused(answer, back)
                }
            }
        }
    }
}
