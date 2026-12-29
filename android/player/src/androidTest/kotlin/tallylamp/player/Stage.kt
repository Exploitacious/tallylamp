package tallylamp.player

import android.os.Bundle
import androidx.activity.ComponentActivity
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import okio.Buffer
import java.time.Instant
import java.util.Collections

/** An activity with nothing in it but the player, and its owner for what others ask of it. */
class Stage : ComponentActivity(), Asked {
    lateinit var player: TvPlayer

    /** Says which rate the screen should have. An emulator has only one, so a test that wants to see it asked for another says so here. */
    var chooser: ModeChooser = PlainModes

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        player = TvPlayer(this, modes = { now, all, want -> chooser.choose(now, all, want) }, asked = this)
        setContentView(player.frame)
    }

    val asked: MutableList<String> = Collections.synchronizedList(ArrayList())

    /** An owner has reasons of its own not to do what it is asked. */
    @Volatile var obeys = true

    override fun play() {
        asked += "play"
        if (obeys) player.resume()
    }

    override fun pause() {
        asked += "pause"
        if (obeys) player.pause()
    }

    override fun seek(at: Double) {
        asked += "seek ${at.toLong()}"
        if (obeys) player.seek(at)
    }

    override fun next() {
        asked += "next"
    }
}

/**
 * A small server with channels made of the same twelve seconds over and over. Piece n of a channel is number n % 12 of the
 * media, so what a piece shows and when it was on air have nothing to do with each other, as in the real reel.
 */
class Reels(private val open: (String) -> ByteArray) : Dispatcher() {
    val asked: MutableList<String> = Collections.synchronizedList(ArrayList())
    val server = MockWebServer().apply { dispatcher = this@Reels }

    /** What a path answers instead of what it would. */
    @Volatile var instead: (path: String) -> MockResponse? = { null }

    /** Text of the playlist for a path, asked anew every time. */
    @Volatile var list: (path: String, msn: Long) -> String = { _, _ -> stretch(0, 12) + "#EXT-X-ENDLIST\n" }

    fun url(path: String) = server.url(path).toString()

    override fun dispatch(request: RecordedRequest): MockResponse {
        val path = request.url.encodedPath
        asked += path
        instead(path)?.let { return it }
        if (path.endsWith(".m3u8")) return MockResponse(body = list(path, request.url.queryParameter("_HLS_msn")?.toLong() ?: -1))
        val name = path.substringAfterLast('/')
        val file = if (name == "i.mp4" || name.startsWith("film.")) name else "${name.substringBefore('.').toLong() % 12}.${name.substringAfter('.')}"
        return MockResponse.Builder().body(Buffer().write(open(file))).build()
    }

    companion object {
        const val HEAD = "#EXTM3U\n#EXT-X-VERSION:9\n#EXT-X-TARGETDURATION:2\n"

        /** Pieces from [first] on, dated from [at] when it is given. Each run of twelve starts its clock anew. */
        fun stretch(first: Long, count: Int, at: Double? = null, form: String = "ts", head: String = "$HEAD#EXT-X-MEDIA-SEQUENCE:$first\n"): String = buildString {
            append(head)
            if (form == "m4s") append("#EXT-X-MAP:URI=\"i.mp4\"\n")
            for (n in first until first + count) {
                if (n > first && n % 12 == 0L) append("#EXT-X-DISCONTINUITY\n")
                if (at != null && (n == first || n % 12 == 0L)) append("#EXT-X-PROGRAM-DATE-TIME:${Instant.ofEpochMilli(((at + n - first) * 1000).toLong())}\n")
                append("#EXTINF:1.0,\n$n.$form\n")
            }
        }
    }
}
