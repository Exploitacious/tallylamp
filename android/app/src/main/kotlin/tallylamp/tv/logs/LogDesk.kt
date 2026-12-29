package tallylamp.tv.logs

import android.content.ComponentCallbacks2
import android.content.res.Configuration
import android.os.Build
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.logs.Told
import tallylamp.core.settings.All
import tallylamp.tv.BuildConfig
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Standing
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.licenses.Reader
import tallylamp.tv.look.look
import tallylamp.tv.settings.Line

/**
 * The log of this app: what it notes while it runs, and how it gets to the house. By itself only when the app ended by itself, while somebody has left the switch for that on, and only to a house in this
 * network; otherwise when somebody presses for it, in Settings, About.
 */
class LogDesk(private val tv: Tv, private val ends: Ends) {
    val diary = Diary(Ends.dir(tv.app))

    init {
        diary.note("start: version ${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE}), ${facts()}")
        follow()
        tv.scope.launch { tellsHowItEnded() }
        tv.app.registerComponentCallbacks(object : ComponentCallbacks2 {
            override fun onTrimMemory(level: Int) = diary.note("TV memory request (level $level)")
            override fun onConfigurationChanged(newConfig: Configuration) = Unit
            @Deprecated("Android's own") override fun onLowMemory() = diary.note("This TV is low on memory")
        })
    }

    private fun facts() = "${Build.MANUFACTURER} ${Build.MODEL}, Android ${Build.VERSION.RELEASE} (${Build.VERSION.SDK_INT}), ${Build.SUPPORTED_ABIS.firstOrNull()}, ${Runtime.getRuntime().maxMemory() shr 20} MB for the app"

    // ---- what is noted ----

    private fun follow() {
        tv.scope.launch {
            tv.hub.filterNotNull().collectLatest { hub ->
                coroutineScope {
                    launch { hub.standing.collect { diary.note("Server status (${it.javaClass.simpleName})") } }
                    launch { hub.link.link.map { it.up }.distinctUntilChanged().collect { diary.note(if (it) "Connected to the server" else "No connection to the server") } }
                    launch { hub.away.map { it?.code }.distinctUntilChanged().collect { if (it != null) diary.note("No response from the server ($it)") } }
                    launch { follows(hub) }
                }
            }
        }
    }

    /** What the player and the tuner go through, by its kind. Of what is watched in private there is not even that. */
    private suspend fun follows(hub: Hub) = combine(hub.tuner.state, tv.player.state) { t, p ->
        if (t.session?.private == true || hub.boot.value?.screen?.private == true) null
        else listOfNotNull(
            t.phase.name.lowercase(), t.session?.kind, t.session?.mode, t.session?.path,
            p.picture.takeIf { it.codec.isNotEmpty() && !p.old }?.let { "${it.codec} ${it.width}x${it.height} at ${"%.2f".format(java.util.Locale.US, p.screen?.hz ?: 0f)} Hz by ${it.decoder}" },
            p.sound.codec.ifEmpty { null }?.let { if (p.sound.passed) "$it passthrough" else "$it by ${p.sound.decoder}" },
            p.trouble?.let { "error ${it.kind} ${it.status} ${Told.plain(it.detail)}" }, if (p.repairs > 0) "recovered ${p.repairs} times" else null,
        ).joinToString(", ")
    }.distinctUntilChanged().collect { if (it != null) diary.note(it) }

    // ---- how it gets to the house ----

    /** What is sent, whole: what this box is, how the app ended, and its log. */
    suspend fun text(ended: String? = null): String = withContext(Dispatchers.IO) {
        listOfNotNull("Tallylamp for Android TV ${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})\n${facts()}\n", ended?.let { "\nHow the app closed last time\n\n$it\n" }, "\nLog\n\n${diary.read()}").joinToString("")
    }

    private suspend fun tellsHowItEnded() {
        val how = withContext(Dispatchers.IO) { ends.last() } ?: return
        diary.note("it ended by itself the last time")
        // What it was is worth the same tomorrow: it waits until there is a house that knows this screen.
        tv.hub.filterNotNull().collectLatest { hub ->
            hub.standing.first { it == Standing.In }
            if (!tv.settings.now[All.About.tells] || !Told.atHome(hub.address.host)) return@collectLatest
            val screen = hub.boot.filterNotNull().first { it.screen != null }.screen!!.id
            if (hub.client.leaveLog(screen, CLOSED_BY_ITSELF, text(how)) is Good) withContext(Dispatchers.IO) { ends.told() }
        }
    }

    /** Somebody pressed for it. */
    fun leave() {
        val hub = tv.hub.value ?: return
        tv.scope.launch {
            val screen = hub.boot.value?.screen?.id ?: return@launch tv.notices.say("Your server isn't answering. Try again in a moment.", Notices.Kind.WARN)
            val how = withContext(Dispatchers.IO) { ends.last() }
            when (val a = hub.client.leaveLog(screen, SENT_BY_HAND, text(how))) {
                is Good -> {
                    withContext(Dispatchers.IO) { ends.told() }
                    tv.notices.say(LOG_SENT, Notices.Kind.GOOD)
                }
                is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
            }
        }
    }
}

/** Words that tests go by; the first two are also how a log is listed on the server. */
internal const val SENT_BY_HAND = "Sent by hand"
internal const val CLOSED_BY_ITSELF = "The app closed unexpectedly"
internal const val LOG_SENT = "Sent to your server. On a phone, find it under Settings, About."
internal const val SEND_LOG = "Send a log to your server"

/** The line in Settings, About. */
internal fun leaveLogLine(tv: Tv) = Line.Does(
    "about/log", SEND_LOG, about = "What the app recorded about itself: versions, connections, decoders and errors. It holds no names and nothing you watched.", icon = Icon.OUTSIDE, phone = "settings/about",
) { tv.sheets.show("log") { LeaveLog(tv) } }

@Composable
private fun LeaveLog(tv: Tv) = SideSheet(SEND_LOG, "It goes to your server and nowhere else.") {
    ListRow("Send", { tv.sheets.close("log"); tv.logs.leave() }, Modifier.focusName("log/send", begins = true), "What the app did in the last few days", icon = Icon.OUTSIDE)
    ListRow("Read it first", { tv.sheets.show("read") { LogText(tv) } }, Modifier.focusName("log/read"), "Everything that would be sent", icon = Icon.INFO)
    Words("It holds no names and nothing you watched. Your server keeps 4 logs from each device for 30 days.", Modifier.padding(look.space.s12), look.type.small, look.tones.ink2, lines = 4)
}

@Composable
private fun LogText(tv: Tv) {
    val text by produceState<String?>(null) { value = tv.logs.text() }
    Reader("What would be sent", text, end = true)
}
