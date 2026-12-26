package tallylamp.tv.probe

import android.content.Intent
import android.os.Bundle
import android.os.SystemClock
import android.util.Log
import android.view.KeyEvent
import android.view.ViewGroup
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import org.json.JSONObject
import tallylamp.player.ModeChooser
import tallylamp.player.PlainModes
import tallylamp.player.PlayerState
import tallylamp.player.ScreenMode
import tallylamp.player.TvPlayer

/**
 * Measures a real box, by itself. Everything is said on the command line:
 *
 *     adb shell am start -n io.github.exploitacious.tallylamp.probe/tallylamp.tv.probe.ProbeActivity \
 *       -e server http://192.168.1.10:9292 -e runs facts,zaps -e channels "HARBOR NEWS,RIVER ARTS" -e interlaced "HARBOR RACING"
 *
 * Without a cookie it shows a code to approve on a phone, once. The numbers land in Android/data/<package>/files/probe.json and in the log.
 */
class ProbeActivity : ComponentActivity() {
    enum class Scene { PICTURE, KEYS, GUIDE, SHELVES }

    lateinit var player: TvPlayer
        private set
    lateinit var report: Report
        private set
    val scene = mutableStateOf(Scene.PICTURE)
    val keys = mutableStateListOf<JSONObject>()

    /** The mode a measurement wants the screen in, whatever is playing; null: as the app would choose. */
    var mode: ScreenMode? = null
    private var job: Job? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        player = TvPlayer(this, modes = ModeChooser { now, all, want -> mode?.takeIf { it.id != now.id } ?: if (mode != null) null else PlainModes.choose(now, all, want) })
        report = Report(this)
        setContent { Screen() }
        begin(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        begin(intent)
    }

    private fun begin(intent: Intent) {
        val kept = getPreferences(MODE_PRIVATE)
        fun text(name: String) = intent.getStringExtra(name).orEmpty()
        fun list(name: String) = text(name).split(',').map { it.trim() }.filter { it.isNotEmpty() }
        val server = text("server").ifEmpty { kept.getString("server", "").orEmpty() }
        kept.edit().putString("server", server).apply()
        job?.cancel()
        report.rows.clear()
        job = lifecycleScope.launch {
            Runs(
                this@ProbeActivity, player,
                Runs.Ask(
                    server = server,
                    cookie = text("cookie").ifEmpty { kept.getString("cookie", "").orEmpty() },
                    runs = list("runs").filter { it != "all" },
                    channels = list("channels"),
                    interlaced = text("interlaced"),
                    film = text("film"),
                    addresses = list("urls").map { it.substringBefore('=') to it.substringAfter('=') },
                    rounds = text("rounds").toIntOrNull() ?: 2,
                    keySeconds = text("keySeconds").toIntOrNull() ?: 0,
                ),
            ).go(report)
        }
    }

    fun keep(cookie: String) = getPreferences(MODE_PRIVATE).edit().putString("cookie", cookie).apply()

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (event.action == KeyEvent.ACTION_DOWN && event.device != null) {
            val o = JSONObject().put("code", event.keyCode).put("name", KeyEvent.keyCodeToString(event.keyCode)).put("scan", event.scanCode)
                .put("from", event.device?.name).put("repeat", event.repeatCount).put("at", SystemClock.uptimeMillis())
            if (event.repeatCount < 2) keys += o
            Log.i(Report.TAG, "key $o")
            if (scene.value == Scene.KEYS && event.keyCode != KeyEvent.KEYCODE_BACK) return true
        }
        return super.dispatchKeyEvent(event)
    }

    private val panes = mutableStateListOf<TvPlayer>()

    /** As many small pictures as asked for, side by side over the large one. */
    fun panes(n: Int): List<TvPlayer> {
        noPanes()
        repeat(n) { panes += TvPlayer(this, pane = true) }
        return panes.toList()
    }

    fun noPanes() {
        panes.forEach { it.close() }
        panes.clear()
    }

    @Composable
    private fun Screen() {
        Box(Modifier.fillMaxSize()) {
            AndroidView({ player.frame.also { (it.parent as? ViewGroup)?.removeView(it) } }, Modifier.fillMaxSize())
            // Each has a place of its own in the composition. In a layout of old views that is filled later a surface never comes to be.
            panes.forEachIndexed { i, p ->
                key(p) { AndroidView({ p.frame }, Modifier.fillMaxSize(0.5f).align(corners[i])) }
            }
            when (scene.value) {
                Scene.GUIDE -> DrawnGuide(ROWS)
                Scene.SHELVES -> Shelves()
                Scene.KEYS -> Column(Modifier.align(Alignment.Center).background(back).padding(24.dp)) {
                    BasicText("Press every button once, short and long", style = head)
                    keys.takeLast(6).forEach { BasicText("${it.getInt("code")}  ${it.getString("name")}  from ${it.optString("from")}", style = small) }
                }
                Scene.PICTURE -> Unit
            }
            val s by player.state.collectAsState()
            if (scene.value == Scene.PICTURE) Table(Modifier.align(Alignment.BottomStart), s)
        }
    }

    @Composable
    private fun Table(modifier: Modifier, s: PlayerState) {
        Column(modifier.padding(24.dp).background(back).padding(16.dp).fillMaxWidth(0.62f)) {
            BasicText("Tallylamp probe   ${report.now.value}", style = head)
            for (r in report.rows) Row(Modifier.padding(top = 4.dp)) {
                BasicText(r.name, Modifier.width(90.dp), small)
                BasicText(r.state.name.lowercase(), Modifier.width(74.dp), small.copy(color = when (r.state) {
                    Report.State.DONE -> Color(0xFF8FD6A3)
                    Report.State.FAILED -> Color(0xFFFF8F86)
                    Report.State.SKIPPED -> Color(0xFFE0C078)
                    Report.State.RUNS -> Color.White
                }))
                BasicText(r.text, style = small, maxLines = 2)
            }
            BasicText("${s.phase} ${if (s.old) "(old picture)" else ""} ${s.picture.width}x${s.picture.height} ${s.picture.codec} ${"%.2f".format(s.picture.fps)}/s, ${s.sound.codec} ${s.sound.channels}ch, ${"%.1f".format(s.ahead)} s ahead ${s.trouble?.kind ?: ""}", Modifier.padding(top = 8.dp), small)
        }
    }

    companion object {
        const val ROWS = 9000
        private val corners = listOf(Alignment.TopStart, Alignment.TopEnd, Alignment.BottomStart, Alignment.BottomEnd)
        private val back = Color(0xC8101616)
        private val head = TextStyle(Color.White, 15.sp)
        private val small = TextStyle(Color(0xFFD8DEDC), 11.sp)
    }
}
