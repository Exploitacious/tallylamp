package tallylamp.tv.box

import android.app.Application
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.AudioManager
import android.net.ConnectivityManager
import android.net.Network
import android.os.PowerManager
import android.provider.Settings.Global
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.io.File
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import tallylamp.core.pages.Back
import tallylamp.core.pages.LeftAt
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.pages.Running
import tallylamp.core.pages.Start
import tallylamp.core.settings.All
import tallylamp.core.settings.SettingsKeeper
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Card
import tallylamp.core.wire.Command
import tallylamp.core.wire.Target
import tallylamp.player.Asked
import tallylamp.player.TvPlayer
import tallylamp.tv.frame.CornerDesk
import tallylamp.tv.frame.KeyDesk
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.Sheets
import tallylamp.tv.play.BoxPlayer
import tallylamp.tv.play.Modes
import tallylamp.tv.play.Probe
import tallylamp.tv.recordings.Keeping
import tallylamp.tv.remind.RemindDesk
import tallylamp.tv.watch.WatchDesk

/**
 * The one of everything, for as long as the process lives: what is on the box, the house, the player's owner, and where somebody is. The activity comes and goes and holds nothing. All of it is
 * used on the main thread.
 *
 * The life of the app comes in through [shown], [hidden] and [asleep]; a page does what somebody wants with [open], [back], [watch] and [Hub].
 */
class Tv(val app: Application) {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val files = BoxFiles(File(app.noBackupFilesDir, "tallylamp"), scope)
    val settings = SettingsKeeper(scope, files.settings)
    var known = files.known.read() ?: Known()
        private set

    /** For the house and for media. Whoever needs other patience makes a client of its own from it, which shares the connections. */
    val http: OkHttpClient = OkHttpClient.Builder().connectTimeout(8, TimeUnit.SECONDS).build()
    val probe = Probe(app)
    val updates = Updates(app, scope)
    val sheets = Sheets()
    val notices = Notices()
    val player = BoxPlayer(scope, { hub.value?.client?.media(it)?.toString() ?: it }, { settings.now }, { hub.value?.prefs })
    val keys = KeyDesk(this)

    private val hubs = MutableStateFlow<Hub?>(null)
    val hub: StateFlow<Hub?> = hubs.asStateFlow()

    /** What somebody does over the full picture, and what goes on by itself there. It outlives the page: a sleep timer runs on in the guide. */
    val watch = WatchDesk(this)

    /** What somebody does about recordings, and what this TV reminds of. */
    val keeping = Keeping(this)
    val reminders = RemindDesk(this)

    /** What asks something by itself, whichever of them it is. */
    val corner = CornerDesk(this).also { keys.first += it::takes }

    /** Where somebody is. */
    var pages by mutableStateOf(Pages(Page.Watching))
        private set

    /** What Back does when nothing is left to go back to: the activity ends itself. */
    var leave: () -> Unit = {}

    /** Presses a key as if the remote had sent it, for a phone that is used as one. */
    var remote: ((code: Int) -> Unit)? = null

    /** The app is in front, or its picture is in a corner. */
    var isShown = false
        private set
    private var slept = false
    private var backAt = 0L

    /** They are asked who is watching although the house knows: at every start, when that was chosen. */
    private var asksWho = false

    init {
        // A choice holds at once, wherever it was made.
        scope.launch {
            settings.state.drop(1).collect {
                player.adjust()
                hub.value?.tune()
                keys.adjust()
                WakeWatch.adjust(app, settings.now)
                reminders.sets()
            }
        }
        app.getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                scope.launch {
                    if (isShown) hub.value?.networkBack()
                    settings.again()
                }
            }
        })
        app.registerReceiver(object : BroadcastReceiver() {
            override fun onReceive(c: Context, i: Intent) = if (i.action == Intent.ACTION_SCREEN_OFF) asleep() else awake()
        }, IntentFilter(Intent.ACTION_SCREEN_OFF).apply { addAction(Intent.ACTION_SCREEN_ON) })
    }

    // ---- the house ----

    fun knows(it: Known) {
        if (it == known) return
        known = it
        files.known.write(it)
    }

    /** This app belongs to the house at [address] from now on. What another one had let in is forgotten. */
    fun belongsTo(address: HttpUrl): Hub {
        hub.value?.let { if (it.address == address) return it else it.close() }
        if (known.address != address.toString()) {
            files.cookies.write("")
            knows(Known(address = address.toString(), hints = known.hints))
        }
        return Hub(this, address).also {
            hubs.value = it
            if (isShown) it.wakes()
        }
    }

    /** What the house said about this screen decides whether somebody has to do something first. */
    internal fun stands(it: Standing) {
        when (it) {
            Standing.SignedOut, Standing.NotSetUp -> gate(Page.Pairing)
            Standing.NoPerson -> gate(Page.People)
            Standing.In -> if (pages.top.gate && !asksWho) begins()
            Standing.Asking, Standing.TooOld -> Unit
        }
    }

    private fun gate(page: Page) {
        asksWho = false
        if (pages.top == page) return
        sheets.clear()
        pages = if (page == Page.People) Pages(page) else pages.open(page)
    }

    /** Somebody was let in, or has said who they are: on to what the app begins with, or back to where they were. */
    private fun begins() {
        val tuner = hub.value?.tuner ?: return
        val last = hub.value?.boot?.value?.recent?.firstOrNull()
        val start = Start.of(settings.now.with(All.Locks.ask, false), known = true, person = true, last = tuner.hasLast || last != null, left = null, now = BoxClock.now, boot = 0)
        // Behind somebody who came from the picture there is none any more: it was the last one's.
        val were = pages.through(start.pages.top).let { if (it.top == Page.Watching) start.pages else it }
        pages = were
        if (were == start.pages) plays(start.plays, attended = true)
    }

    /** Somebody has answered the question who is watching. */
    fun answeredWho() {
        asksWho = false
        if (pages.top == Page.People) begins()
    }

    // ---- life ----

    /**
     * The app is in front. [attended]: somebody did that, and not the box by itself. It comes up as it was when it was away for a moment, and otherwise as the settings say; the picture does not
     * wait for the house to say hello.
     */
    fun shown(attended: Boolean = !slept) {
        if (isShown) return
        isShown = true
        if (hub.value == null) known.address.toHttpUrlOrNull()?.let(::belongsTo)
        val hub = hub.value
        val left = files.left.takeIf { !began }?.read() ?: leftAt
        began = true
        val title = hub?.tuner?.state?.value?.left?.let { it.kind !in CHANNELS } == true
        var start = Start.of(settings.now, hub != null && files.signedIn, known.person.isNotEmpty(), hub?.tuner?.hasLast == true, left, BoxClock.now, boots(), title)
        // Somebody was reminded over another app and said yes, or this TV may do that by itself.
        opensOn?.takeIf { !start.pages.top.gate }?.let { start = Start(Pages(Page.Watching), Start.Plays.Channel(it.key)) }
        asksWho = start.pages.top == Page.People && known.person.isNotEmpty()
        if (start.pages != pages) sheets.clear()
        pages = start.pages
        hub?.wakes()
        opensOn.let { if (it != null && !start.pages.top.gate && attended) hub?.tuner?.run { appShown(true); play(it) } else plays(start.plays, attended) }
        opensOn = null
        if (attended) slept = false
        reminders.looks()
    }

    /** When a PIN last opened the settings here, by [BoxClock]. Null since the app started: then it is asked for again. */
    var opened: Long? = null

    /** What the app opens with the next time it comes to the front, whatever it opens with otherwise. */
    var opensOn: Card? = null

    private var began = false
    private var leftAt: LeftAt? = null

    private fun plays(what: Start.Plays, attended: Boolean) {
        val tuner = hub.value?.tuner ?: return
        when (what) {
            Start.Plays.Nothing -> Unit
            Start.Plays.AsItWas -> tuner.appShown(attended)
            Start.Plays.Last -> if (tuner.hasLast) tuner.openLast(attended, titles = settings.now[All.ThisTv.resume]) else hub.value?.boot?.value?.recent?.firstOrNull()?.let { tuner.openOn(it, attended) }
            is Start.Plays.Channel -> tuner.openOn(Card(key = what.key, kind = "channel", title = ""), attended)
        }
    }

    /** Another app is in front, and no picture stays in a corner. The line goes back at once. */
    fun hidden() {
        if (!isShown) return
        isShown = false
        leftAt = LeftAt(pages, BoxClock.now, boots()).also(files.left::write)
        val tuner = hub.value?.tuner
        // The screen goes dark a moment before or after the app is told to stop.
        if (app.getSystemService(PowerManager::class.java).isInteractive) tuner?.appHidden() else {
            slept = true
            tuner?.screenAsleep()
        }
        hub.value?.rests()
    }

    private fun asleep() {
        slept = true
        hub.value?.tuner?.screenAsleep()
    }

    /** Some boxes put the screen out without telling the app to stop. */
    private fun awake() {
        if (isShown) hub.value?.tuner?.appShown(attended = false)
    }

    /** A key: somebody is there. */
    fun touched() {
        slept = false
        hub.value?.tuner?.touch()
    }

    private fun boots() = Global.getInt(app.contentResolver, Global.BOOT_COUNT, 0)

    // ---- the player of the activity ----

    /** Everything the player asks of whoever owns it: media keys that came through the system, a voice, another app that wants the sound. */
    val asked = object : Asked {
        override fun play() = hub.value?.tuner?.resume() ?: Unit
        override fun pause() = if (player.runs) hub.value?.tuner?.pause() ?: Unit else player.stood()
        override fun seek(at: Double) = hub.value?.tuner?.seek(at) ?: Unit
        override fun next() = beside(1)
        override fun previous() = beside(-1)
    }

    private fun beside(by: Int) {
        val tuner = hub.value?.tuner ?: return
        when (running) {
            Running.CHANNEL -> tuner.zap(by)
            Running.TITLE -> if (by > 0) tuner.next(taken = true) else tuner.before()
            Running.NOTHING -> Unit
        }
    }

    fun playerFor(activity: androidx.activity.ComponentActivity): TvPlayer {
        lateinit var made: TvPlayer
        made = TvPlayer(activity, http, Modes({ settings.now }) { made.rate.home }, asked)
        player.attach(made)
        player.adjust()
        return made
    }

    // ---- going around ----

    /** What the picture is of, as far as going back is concerned. A program from the past is a channel: the guide is where it came from. */
    val running: Running get() = hub.value?.tuner?.state?.value.let { s ->
        when {
            s == null || s.card == null || s.phase == Phase.IDLE || s.phase == Phase.FAILED -> Running.NOTHING
            s.card!!.kind in CHANNELS -> Running.CHANNEL
            else -> Running.TITLE
        }
    }

    fun open(page: Page) {
        // Whoever opens the faces by hand is asked although the house knows, and a word of the house about something else does not take the page away.
        if (page == Page.People) asksWho = true
        sheets.clear()
        pages = pages.open(page)
    }

    /** There, with nothing to go back to: where a test begins. */
    internal fun only(page: Page) {
        sheets.clear()
        pages = Pages(page)
    }

    /** One step back: a sheet, then the page. Out of the app only with a second press, unless somebody does not want that. */
    fun back() {
        if (sheets.close()) return
        when (val to = pages.back(running)) {
            is Back.To -> pages = to.pages
            Back.Out -> if (!settings.now[All.ThisTv.twice] || BoxClock.now - backAt < TWICE) leave() else {
                backAt = BoxClock.now
                notices.say("Press Back again to leave")
            }
        }
    }

    /** Plays something and shows it, full. */
    fun watch(card: Card) {
        hub.value?.tuner?.play(card)
        open(Page.Watching)
    }

    fun watch(target: Target) {
        hub.value?.tuner?.play(target)
        open(Page.Watching)
    }

    /** What a phone asks of this screen beside playing, which is the tuner's. */
    internal fun commanded(c: Command) {
        when (c.`do`) {
            "play" -> if (c.target != null) open(Page.Watching)
            "volume" -> c.value?.let(::volume)
            "key" -> keys.press(c.key)
        }
    }

    /** From 0 to 1 of what this box can do, which with a receiver may be nothing. */
    private fun volume(to: Double) = app.getSystemService(AudioManager::class.java).run {
        setStreamVolume(AudioManager.STREAM_MUSIC, (to.coerceIn(0.0, 1.0) * getStreamMaxVolume(AudioManager.STREAM_MUSIC)).toInt(), 0)
    }

    /** A hint is shown three times and then never again. True when this is one of them. */
    fun hints(at: String): Boolean {
        val n = known.hints[at] ?: 0
        if (n >= 3 || !settings.now[All.ThisTv.hints]) return false
        knows(known.copy(hints = known.hints + (at to n + 1)))
        return true
    }

    private companion object {
        val CHANNELS = setOf("channel", "event", "program", "catchup")

        /** Milliseconds in which a second press of Back leaves. */
        const val TWICE = 2000
    }
}

/** The process. */
class TvApp : Application() {
    val tv: Tv by lazy { Tv(this) }
}

val Context.tv: Tv get() = (applicationContext as TvApp).tv
