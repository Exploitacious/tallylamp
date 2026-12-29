package tallylamp.tv.probe

import android.os.Build
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import tallylamp.player.Abilities
import tallylamp.player.Facts
import tallylamp.player.Form
import tallylamp.player.Play
import tallylamp.player.SoundOut
import tallylamp.player.Start
import tallylamp.core.house.WireJson
import tallylamp.core.wire.Caps
import tallylamp.tv.play.capsOf
import tallylamp.tv.play.withSound
import java.io.IOException
import java.util.concurrent.TimeUnit

/** As much of the server's API as a measurement needs, on its own so that the probe works whatever state the app is in. */
class House(address: String, var cookie: String) {
    val at = address.trimEnd('/').let { if ("://" in it) it else "http://$it" }
    private val http = OkHttpClient.Builder().readTimeout(60, TimeUnit.SECONDS).build()

    class Answer(val status: Int, val body: JSONObject)

    suspend fun ask(method: String, path: String, body: JSONObject? = null): Answer = withContext(Dispatchers.IO) {
        val request = Request.Builder().url(at + path).header("Origin", at)
            .apply { if (cookie.isNotEmpty()) header("Cookie", "tallylamp=$cookie") }
            .method(method, if (method == "GET") null else (body?.toString() ?: "").toRequestBody("application/json".toMediaType()))
            .build()
        http.newCall(request).execute().use { r ->
            r.headers("Set-Cookie").firstOrNull { it.startsWith("tallylamp=") }?.let { cookie = it.substringAfter('=').substringBefore(';') }
            val text = r.body.string()
            Answer(r.code, if (text.startsWith("{")) JSONObject(text) else JSONObject().put("text", text.take(300)))
        }
    }

    private suspend fun must(method: String, path: String, body: JSONObject? = null): JSONObject {
        val a = ask(method, path, body)
        if (a.status !in 200..299) throw IOException("$method $path: ${a.status} ${a.body.optJSONObject("error")?.optString("message") ?: a.body.optString("title")}")
        return a.body
    }

    /** Signs this box in with a code that a grown-up approves on another screen, unless it is signed in already. */
    suspend fun enter(show: (String) -> Unit) {
        var boot = must("GET", "/api/boot")
        if (boot.optString("state") == "signed-out") {
            val start = must("POST", "/api/pair", JSONObject().put("screen", "Probe on ${Build.MODEL}").put("kind", "tv"))
            show("On a phone: Settings, Screens, and the code ${start.getString("code")}")
            while (true) {
                when (must("GET", "/api/pair/${start.getString("secret")}").getString("state")) {
                    "approved" -> break
                    "expired" -> throw IOException("nobody approved the code")
                }
                delay(1500)
            }
            boot = must("GET", "/api/boot")
        }
        if (boot.optString("state") == "pick-profile") {
            val people = boot.getJSONArray("profiles").objects()
            val one = people.firstOrNull { !it.optBoolean("hasPin") && it.optString("kind") == "adult" } ?: throw IOException("everybody here has a PIN")
            must("POST", "/api/profile", JSONObject().put("id", one.getString("id")))
        }
    }

    class Channel(val key: String, val name: String)

    suspend fun channels(limit: Int): List<Channel> =
        must("GET", "/api/guide?scope=mine&hours=1&limit=$limit").getJSONArray("channels").objects().map { Channel(it.getString("key"), it.getString("name")) }

    /** By key ("c:...") or by name. */
    suspend fun channel(words: String): Channel? {
        if (words.startsWith("c:")) return Channel(words, words)
        return must("GET", "/api/search?q=${java.net.URLEncoder.encode(words, "UTF-8")}").getJSONArray("groups").objects()
            .firstOrNull { it.getString("id") == "channels" }?.getJSONArray("cards")?.objects()?.firstOrNull()?.let { Channel(it.getString("key"), it.getString("title")) }
    }

    suspend fun films(limit: Int): List<Pair<String, String>> =
        must("GET", "/api/browse/films?limit=$limit").getJSONArray("cards").objects().map { it.getString("key") to it.getString("title") }

    class Session(val id: String, val play: Play, val line: String, val path: String)

    private var last: String? = null

    /** Takes the place of what this screen played before, as changing the channel does. */
    suspend fun play(key: String, able: Abilities, from: Double? = null): Session {
        val target = JSONObject().put("key", key)
        if (from != null) target.put("at", from)
        val body = JSONObject().put("target", target).put("caps", caps(able)).put("quality", "original")
        last?.let { body.put("replace", it) }
        val s = must("POST", "/api/play", body)
        last = s.getString("id")
        val live = s.optString("kind") in setOf("channel", "event", "catchup")
        val q = s.optJSONObject("live")?.optJSONObject("comes")?.optJSONObject("quality") ?: s.optJSONObject("quality") ?: JSONObject()
        val url = s.getString("url").let { if (it.startsWith("/")) at + it else it }.let { if (live && s.optString("mode") == "hls") withSound(it, null) else it }
        return Session(
            s.getString("id"),
            Play(
                url = url,
                form = if (s.optString("mode") == "file") Form.FILE else Form.HLS,
                live = live,
                start = if (live) Start.AsSent else Start.Second(s.optDouble("start", 0.0)),
                facts = Facts(q.optInt("width"), q.optInt("height"), q.optDouble("fps", 0.0), q.optBoolean("interlace")),
                title = s.optJSONObject("card")?.optString("title").orEmpty(),
                tag = s.getString("id"),
            ),
            s.optString("line"), s.optString("path"),
        )
    }

    /** Without this the session is over after half a minute. */
    suspend fun beat(seq: Int, at: Double, state: String) {
        last?.let { ask("POST", "/api/play/$it/beat", JSONObject().put("seq", seq).put("pos", at).put("state", state).put("played", 5).put("ahead", 5).put("drops", 0).put("touch", true)) }
    }

    suspend fun stop() {
        last?.let { ask("DELETE", "/api/play/$it") }
        last = null
    }

    companion object {
        /** What the app says of this box, so that what is measured is what the app gets. */
        fun caps(a: Abilities): JSONObject = JSONObject(WireJson.encodeToString(Caps.serializer(), capsOf(a, SoundOut.PASS)))
    }
}

fun JSONArray.objects(): List<JSONObject> = (0 until length()).map { getJSONObject(it) }
