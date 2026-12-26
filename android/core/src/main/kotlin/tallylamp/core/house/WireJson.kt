package tallylamp.core.house

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.json.Json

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
