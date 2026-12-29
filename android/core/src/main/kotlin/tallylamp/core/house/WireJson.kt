package tallylamp.core.house

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject

/**
 * How the app reads and writes JSON. The server may be newer than the app: fields it does not know are passed over, and a list
 * that Go never made comes as null and is an empty one. What has its default is left out of a request, because absent means
 * "not said" (internal/api/types.go).
 */
@OptIn(ExperimentalSerializationApi::class)
val WireJson: Json = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
    encodeDefaults = false
    explicitNulls = false
}

/** With what is at its default too: a choice back to the default is a choice, and has to be said. */
internal val Whole = Json(WireJson) { encodeDefaults = true }

/** What [next] says otherwise than [was], field by field. Sent alone, it leaves what another screen set meanwhile as it is. */
internal fun <T> changedFields(type: KSerializer<T>, was: T, next: T): JsonObject {
    val before = Whole.encodeToJsonElement(type, was).jsonObject
    return JsonObject(Whole.encodeToJsonElement(type, next).jsonObject.filter { before[it.key] != it.value })
}
