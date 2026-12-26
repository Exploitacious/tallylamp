package tallylamp.core.wire

import kotlinx.serialization.KSerializer
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import tallylamp.core.house.WireJson
import java.io.File

/**
 * Every answer the server's own tests wrote down (internal/app/golden_test.go) is read with the generated types. Nothing in one
 * may be unknown to them, and what is read is written again and held against the original, so that no value is lost on the way.
 */
class GoldenTest {
    private val strict = Json(WireJson) { ignoreUnknownKeys = false }
    private val whole = Json(strict) { encodeDefaults = true }

    private val types: Map<String, KSerializer<*>> = buildMap {
        for (name in listOf("setup", "signed-out", "pick-profile", "ready", "ready-home")) put("boot-$name", Boot.serializer())
        for (name in listOf("profile-needed", "pin-needed", "wrong-pin", "not-found", "config-changed", "too-large")) put("error-$name", Error.serializer())
        for (name in listOf("waiting", "approved", "expired")) put("pair-$name", PairState.serializer())
        put("pair-start", PairStart.serializer())
        put("prefs", Prefs.serializer())
        put("home", Home.serializer())
        put("scopes", ListSerializer(Scope.serializer()))
        put("guide", GuideWindow.serializer())
        put("guide-favorites", GuideWindow.serializer())
        put("guide-all", GuideWindow.serializer())
        put("guide-place", GuidePlace.serializer())
        put("guide-sync", GuideSync.serializer())
        put("hidden", Hidden.serializer())
        put("config-none", ScreenConfig.serializer())
        put("config", ScreenConfig.serializer())
        put("configs", ListSerializer(ScreenSetup.serializer()))
        put("channel", ChannelDetail.serializer())
        put("program", ProgramDetail.serializer())
        put("program-film", ProgramDetail.serializer())
        put("tune", ListSerializer(Card.serializer()))
        put("events", Events.serializer())
        put("browse-films", Browse.serializer())
        put("browse-shows", Browse.serializer())
        put("shelves-films", ListSerializer(Row.serializer()))
        put("title-film", TitlePage.serializer())
        put("title-show", TitlePage.serializer())
        put("search", Results.serializer())
        put("library", Library.serializer())
        put("history", History.serializer())
        put("lists", ListSerializer(Scope.serializer()))
        put("list-made", Scope.serializer())
        put("reminders", ListSerializer(Reminder.serializer()))
        put("taste", Taste.serializer())
        put("line-free", Line.serializer())
        put("line-busy", Line.serializer())
        put("play-live", Session.serializer())
        put("play-live-joined", Session.serializer())
        put("play-live-tracks", Session.serializer())
        put("play-film", Session.serializer())
        put("play-film-file", Session.serializer())
        put("beat-live", BeatReply.serializer())
        put("beat-live-tracks", BeatReply.serializer())
        put("beat-film", BeatReply.serializer())
        put("beat-stopped", BeatReply.serializer())
        put("conflict", Conflict.serializer())
        put("conflict-refused", Conflict.serializer())
        put("conflict-app", Conflict.serializer())
        put("recordings", ListSerializer(Recording.serializer()))
        put("series", ListSerializer(Series.serializer()))
        put("screens", ListSerializer(Screen.serializer()))
    }

    private val events: Map<String, KSerializer<*>> = mapOf(
        "hello" to Hello.serializer(),
        "line" to Line.serializer(),
        "screens" to ListSerializer(Screen.serializer()),
        "stage" to Stage.serializer(),
        "prompt" to Prompt.serializer(),
        "unprompt" to Gone.serializer(),
        "notice" to Notice.serializer(),
        "stopped" to Stopped.serializer(),
        "catalog" to Catalog.serializer(),
        "title" to JsonObject.serializer(),
        "changed" to Changed.serializer(),
        "command" to Command.serializer(),
    )

    @Test
    fun `every answer is read, and nothing in it is unknown`() {
        val seen = mutableSetOf<String>()
        for (file in goldenFiles()) {
            val name = file.nameWithoutExtension
            seen += name
            val text = Json.parseToJsonElement(file.readText())
            if (name.startsWith("event-")) {
                val kind = name.removePrefix("event-")
                check(name, events[kind] ?: error("$name: no type for this event"), text.jsonObject.getValue("data"))
            } else {
                check(name, types[name] ?: error("$name has no type here"), text)
            }
        }
        assertEquals("answers that are gone", emptySet<String>(), types.keys + events.keys.map { "event-$it" } - seen)
    }

    private fun <T> check(name: String, type: KSerializer<T>, text: JsonElement) {
        val value = strict.decodeFromJsonElement(type, text)
        // With every field written out: what the original has is all there.
        val again = whole.encodeToJsonElement(type, value)
        assertHolds(name, text, again)
    }

    /** Everything in [was] is in [now], with the same value. */
    private fun assertHolds(at: String, was: JsonElement, now: JsonElement?) {
        when (was) {
            is JsonObject -> for ((k, v) in was) assertHolds("$at.$k", v, now?.jsonObject?.get(k))
            is JsonArray -> {
                assertEquals(at, was.size, now?.jsonArray?.size)
                was.forEachIndexed { i, v -> assertHolds("$at[$i]", v, now!!.jsonArray[i]) }
            }
            JsonNull -> assertTrue(at, now == null || now == JsonNull || now == JsonArray(emptyList()))
            is JsonPrimitive -> {
                val number = was.content.toDoubleOrNull()?.takeUnless { was.isString }
                if (number != null) assertEquals(at, number, (now as JsonPrimitive).content.toDouble(), 1e-6) else assertEquals(at, was, now)
            }
        }
    }

    @Test
    fun `what a newer server adds is passed over`() {
        val answer = File(golden, "play-live.json").readText()
            .replaceFirst("{", "{\"moon\":{\"phase\":[1,2]},")
            .replace("\"kind\": \"channel\"", "\"kind\": \"hologram\"")
        val session = WireJson.decodeFromString(Session.serializer(), answer)
        assertEquals("hologram", session.kind)
        assertEquals("Lumen", session.card.title)
    }

    @Test
    fun `a list that was never made is an empty one`() {
        val home = WireJson.decodeFromString(Home.serializer(), """{"rows":null}""")
        assertEquals(emptyList<Row>(), home.rows)
    }

    @Test
    fun `a request says what was chosen, and nothing about the rest`() {
        val resume = PlayRequest(target = Target("m:the-lantern-1978"), caps = noCaps, quality = "original")
        assertEquals("""{"key":"m:the-lantern-1978"}""", WireJson.encodeToString(Target.serializer(), resume.target))
        // From the start is not the same as nothing said.
        assertEquals("""{"key":"m:a","at":0.0}""", WireJson.encodeToString(Target.serializer(), Target("m:a", at = 0.0)))
        assertTrue("again" !in WireJson.encodeToString(PlayRequest.serializer(), resume))
        // Go reads a missing list as "leave it": an empty one has to be there.
        assertEquals("""{"keys":[]}""", WireJson.encodeToString(KeyOrder.serializer(), KeyOrder()))
    }

    private val noCaps = Caps(
        nativeHls = false, mse = false, hevc = true, hevc10 = true, av1 = false, ac3 = true, eac3 = true, hdr = false, maxHeight = 1080,
    )

    private val golden = File(checkNotNull(javaClass.getResource("/golden")).toURI())
    private fun goldenFiles() = golden.listFiles { f -> f.extension == "json" }!!.sortedBy { it.name }.also { assertTrue(it.size > 40) }
}
