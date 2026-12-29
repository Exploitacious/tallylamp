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
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import tallylamp.core.locks.Door
import tallylamp.core.pages.Back
import tallylamp.core.pages.LeftAt
import tallylamp.core.pages.Page
import tallylamp.core.pages.Pages
import tallylamp.core.pages.Running
import tallylamp.core.pages.Start
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.settings.SettingsKeeper
import tallylamp.core.tune.Phase
import tallylamp.core.tune.Tuner
import tallylamp.core.wire.Card
import tallylamp.core.wire.Command
import tallylamp.core.wire.Target
import tallylamp.player.Asked
import tallylamp.player.TvPlayer
import tallylamp.tv.frame.CornerDesk
import tallylamp.tv.frame.KeyDesk
import tallylamp.tv.kit.Notices
import tallylamp.tv.locks.LockDesk
import tallylamp.tv.kit.Sheets
import tallylamp.tv.launcher.LauncherDesk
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
    val notices = Notices(scope)

    /** Something of this TV's settings was turned from [had] to what they are now, with the way back for as long as nobody has chosen otherwise there since. */
    fun undoChoice(words: String, had: Settings) {
        val after = settings.now
        notices.undo(words, back = { settings.change { it.undone(had, after) } }, gone = {}, about = listOf(SETTINGS), moved = { if (settings.now.holds(had, after)) null else "" })
    }
    val player = BoxPlayer(scope, { hub.value?.client?.media(it)?.toString() ?: it }, { settings.now }, { hub.value?.prefs })
    val keys = KeyDesk(this)

    /** Whatever waits for a PIN. */
    val locks = LockDesk(this)

    private val hubs = MutableStateFlow<Hub?>(null)
    val hub: StateFlow<Hub?> = hubs.asStateFlow()

    /** What somebody does over the full picture, and what goes on by itself there. It outlives the page: a sleep timer runs on in the guide. */
    val watch = WatchDesk(this)

    /** The pictures beside the large one, and a surface and a decoder for one more of them: null while there is no window. */
    var pane: (() -> TvPlayer)? = null
    val pictures = tallylamp.tv.pictures.PicturesDesk(this)

    /** Other apps of the box that play. */
    val outside = tallylamp.tv.outside.Outside(this)

    /** What this app writes down about itself, and how it gets to the house. */
    val logs by lazy { tallylamp.tv.logs.LogDesk(this, (app as TvApp).ends) }

    /** The subtitles the house keeps for what is on. */
    val words = tallylamp.tv.words.WordsDesk(this)

    /** What somebody does about recordings, and what this TV reminds of. */
    val keeping = Keeping(this)
    val reminders = RemindDesk(this)

    /** What this app has on the box's own home screen. Nobody needs it as the app starts, unless it is started from there: it reads what it knows from a file, and the first picture does not wait for that. */
    private val desk = lazy { LauncherDesk(this) }
    val launcher by desk

    /** What asks something by itself, whichever of them it is. */
    val corner = CornerDesk(this).also { keys.first += it::takes }

    /** Where somebody is. */
    var pages by mutableStateOf(Pages(Page.Watching))
        private set

    /** What Back does when nothing is left to go back to: the activity ends itself. */
    var leave: () -> Unit = {}

    /** Presses a key as if the remote had sent it, for a phone that is used as one. */
    var remote: ((code: Int) -> Unit)? = null

    /** The window that is there. For a moment there can be two of them, when somebody leaves and is back before the box has put the first one away: then the later one counts. */
    private var window: Any? = null

    /** The app is in front, or its picture is in a corner. */
    val isShown get() = window != null

    /**
     * Its picture is in a corner, and what somebody looks at is the box's home screen or another app: nothing that is drawn in our
     * window can be read there.
     */
    var inCorner = false
        private set

    /** The app has the screen. */
    val isInFront get() = isShown && !inCorner

    private var slept = false
    private var backAt = 0L

    /** They are asked who is watching although the house knows: at every start, when that was chosen. */
    private var asksWho = false

    init {
        settings.may = { was, next ->
            (!isKid || Door.childMay(was, next)).also { if (!it) notices.say("Only an adult can change this.") }
        }
        // A choice holds at once, wherever it was made.
        scope.launch {
            settings.state.drop(1).collect {
                player.adjust()
                hub.value?.tune()
                keys.adjust()
                WakeWatch.adjust(app, settings.now)
                reminders.sets()
                launcher.adjust()
                notices.heard(SETTINGS) // what a sentence says of a choice may not be so any more
            }
        }
        scope.launch {
            delay(SETTLED) // after the first picture: what a crash or another version of the app has left there can wait that long
            withContext(Dispatchers.IO) { launcher } // it reads what it knows, and nobody has to wait for that
            launcher.adjust(begins = true)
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
        if (known.person.isNotEmpty() && it.person != known.person) pages = pages.handedOver()
        val who = Triple(known.address, known.person, known.closed)
        known = it
        files.known.write(it)
        if (it.person.isNotEmpty()) reminders.belongTo(it.person)
        if (who != Triple(it.address, it.person, it.closed)) launcher.adjust()
    }

    /** This app belongs to the house at [address] from now on. What another one had let in is forgotten. */
    fun belongsTo(address: HttpUrl): Hub {
        hub.value?.let { if (it.address == address) return it else it.close() }
        if (known.address != address.toString()) {
            files.forgetSignIn()
            knows(Known(address = address.toString(), hints = known.hints))
        }
        return Hub(this, address).also {
            hubs.value = it
            goes(pages)
            if (isShown) it.wakes(begins = false)
        }
    }

    /** What the house said about this screen decides whether somebody has to do something first. */
    internal fun stands(it: Standing) {
        // The channel that came up with the app does not play on behind a pad, with its sound and the line: what was on waits for whoever gives the PIN.
        if (it in setOf(Standing.SignedOut, Standing.NotSetUp, Standing.Closed, Standing.NoPerson)) {
            pictures.closes()
            hub.value?.tuner?.appHidden()
        }
        when (it) {
            Standing.SignedOut, Standing.NotSetUp -> gate(Page.Pairing)
            Standing.Closed -> gate(Page.Closed)
            Standing.NoPerson -> gate(Page.People)
            Standing.In -> when {
                // Both were chosen: first the PIN, and then who it is.
                pages.top == Page.Closed && settings.now[All.Locks.ask] -> {
                    goes(Pages(Page.People))
                    asksWho = true
                }
                pages.top.gate && !asksWho -> begins()
            }
            Standing.Asking, Standing.TooOld -> Unit
        }
        if (it == Standing.SignedOut || it == Standing.NotSetUp || it == Standing.NoPerson || it == Standing.Closed) launcher.adjust()
    }

    private fun gate(page: Page) {
        asksWho = false
        if (pages.top == page) return
        // What somebody has just opened from outside was refused, because the house wants to know first who is there. They get it after that.
        lately?.takeIf { BoxClock.now - it.at < COMES }?.let { waits = it }
        sheets.clear()
        goes(if (page == Page.Pairing) pages.open(page) else Pages(page))
    }

    /** Where they are from now on. While they are asked who they are, a phone can put nothing on here: it would be on behind the question. */
    private fun goes(to: Pages) {
        // A movie that is over is put down as somebody leaves it. It would stand in the corner of every page as if it waited for them, and there is nothing to go on with.
        val leaves = pages.top == Page.Watching && to.top != Page.Watching && to.top != Page.Pictures
        pressed?.cancel()
        pages = to
        hub.value?.tuner?.let { if (leaves && running == Running.TITLE && it.state.value.phase == Phase.ENDED) it.stop() }
        hub.value?.tuner?.asks = to.top.gate
        pictures.settles()
    }

    /** Where they are from now on, when that is for whoever knows it to say: from several pictures to one. */
    internal fun stays(to: Pages) = goes(to)

    /** That page has nothing to show any more, whether they are on it or come from it. */
    internal fun without(page: Page) {
        if (page !in pages.all) return
        val rest = pages.all.filter { it != page }
        goes(if (rest.isEmpty() || pages.top == page) Pages(rest.filter { it != Page.Watching } + Page.Watching) else Pages(rest))
    }

    /** Whether a child is watching. Before the house has answered it is whoever was here last. */
    val isKid: Boolean get() = hub.value?.boot?.value?.profile?.let { it.kind == "kid" } ?: known.kid

    /** Somebody was let in, or has said who they are: on to what the app begins with, or back to where they were. */
    private fun begins() {
        val tuner = hub.value?.tuner ?: return
        if (isShown) tuner.inFront(attended = true) // also when nothing comes on: it was put away as they came to the gate
        val last = hub.value?.boot?.value?.recent?.firstOrNull()
        val start = Start.of(settings.now.with(All.Locks.ask, false), known = true, person = true, last = tuner.hasLast || last != null, left = null, now = BoxClock.now, boot = 0)
        // Behind somebody who came from the picture there is none any more: it was the last one's.
        val were = pages.through(start.pages.top).let { if (it.top == Page.Watching) start.pages else it }
        goes(were)
        val on = waits.also { waits = null }
        if (on != null) arrives(on) else if (were == start.pages) plays(start.plays, attended = true)
    }

    /** Somebody has answered the question who is watching. */
    fun answeredWho() {
        asksWho = false
        if (pages.top == Page.People) begins()
    }

    // ---- life ----

    /**
     * The app is in front. [attended]: somebody did that, and not the box by itself. It comes up as it was when it was away for a moment, and otherwise as the settings say; the picture does not
     * wait for the house to say hello. [by]: the window that is there.
     */
    fun shown(by: Any) {
        val came = came()
        val attended = came?.attended ?: !slept
        val again = isShown
        if (window !== by) inCorner = false
        window = by
        if (again) return came?.let(::arrives) ?: Unit // one window takes the place of another, and for whoever sits in front of it nothing has changed
        if (hub.value == null) known.address.toHttpUrlOrNull()?.let(::belongsTo)
        val hub = hub.value
        val anew = !began
        val left = files.left.takeIf { anew }?.read() ?: leftAt
        began = true
        val title = hub?.tuner?.state?.value?.left?.let { it.kind !in CHANNELS } == true
        val begins = Start.begins(settings.now, left, BoxClock.now, boots())
        // From the app that played it for us they come back to where they were, whatever this one begins with otherwise. Only a PIN at the start goes before that: after hours nobody knows who comes back.
        val back = left.takeIf { lent && !slept && hub != null && !Start.asksFirst(settings.now, left, BoxClock.now, boots(), known.closed) }
        lent = false
        val start = if (back != null) Start(back.pages, Start.Plays.AsItWas) else Start.of(settings.now, hub != null && files.signedIn, known.person.isNotEmpty(), hub?.tuner?.hasLast == true, left, BoxClock.now, boots(), title, known.closed, sheets.typed)
        asksWho = start.pages.top == Page.People && known.person.isNotEmpty()
        // Somebody was reminded over another app and said yes, or this TV may do that by itself. Whoever has to say first who they are gets it after that.
        val on = came?.on
        val gate = start.pages.top.gate
        val to = if (on != null && !gate) came.to ?: Pages(Page.Watching) else start.pages
        waits = came.takeIf { on != null && gate && attended }
        lately = came.takeIf { on != null && !gate && attended }
        if (to != pages) sheets.clear()
        goes(to)
        // Watching privately is over when the app is opened again, and what comes on by itself then is as open as anything: so the house hears of that before anything plays, whenever the network is there. Whoever was away for a
        // moment only goes on as they were.
        val ends = known.private && !settings.now[All.Locks.privateStays] && (anew || !(left != null && left.boot == boots() && BoxClock.now - left.at in 0 until MOMENT))
        hub?.wakes(begins, unhides = ends)
        // Whatever comes on now or in an hour: it ends when the app is left.
        hub?.tuner?.inFront(attended)
        updates.inFront()
        outside.looksAgain()
        begin(came, to, gate, attended, hub, start)
        if (attended) slept = false
        reminders.looks()
        if (desk.isInitialized()) launcher.shown() // nothing is being made otherwise
    }

    /** What comes on as the app does: what it was opened for ([came]), or what the start says. [to]: where it opens. */
    private fun begin(came: Comes?, to: Pages, gate: Boolean, attended: Boolean, hub: Hub?, start: Start) {
        val on = came?.on
        if (on == null || gate) plays(start.plays, attended)
        else if (came.to != null) {
            hub?.catalogue?.saw(on) // a page opens with what its tile has shown
            if (to.top == Page.Watching) hub?.tuner?.play(on)
        } else if (attended) hub?.tuner?.run {
            appShown(true)
            play(on)
        } else plays(Start.Plays.Channel(on.key), attended = false)
    }

    /**
     * The app is about to come to the front, and nobody has pressed its tile: [attended] is whether somebody wanted that, and [on] what it is for, most often a channel. [to]: where it opens, and
     * what lies under that; the full picture alone when that is not said.
     */
    private class Comes(val attended: Boolean, val on: Card?, val to: Pages?, val at: Long)

    private var comes: Comes? = null

    /** What it was opened for a moment ago. */
    private var lately: Comes? = null

    /** What the app does when it comes to the front next is said here and not in an intent: every app on the box can start this one, and none of them has a say in what plays. */
    internal fun comes(attended: Boolean, on: Card? = null, to: Pages? = null) {
        comes = Comes(attended, on, to, BoxClock.now)
    }

    /** When the box did not let it come, what it was for is over. */
    private fun came(): Comes? = comes?.takeIf { BoxClock.now - it.at < COMES }.also { comes = null }

    /** The window was in front already, and an answer to a card over it brought it here again. */
    internal fun resumed() {
        came()?.let(::arrives)
    }

    /** Another app has the screen because it plays something for us. */
    internal var lent = false

    /** What it came for, with the app in front and somebody in it. */
    private fun arrives(it: Comes) {
        val on = it.on ?: return
        if (it.to == null) return watch(on)
        if (pages.top.gate) {
            waits = it
            return
        }
        sheets.clear()
        hub.value?.catalogue?.saw(on)
        if (it.to.top == Page.Watching) hub.value?.tuner?.play(on)
        goes(it.to)
    }

    /** What somebody has opened the app for, until they have said who they are. */
    private var waits: Comes? = null

    private var began = false
    private var leftAt: LeftAt? = null

    private fun plays(what: Start.Plays, attended: Boolean) {
        val tuner = hub.value?.tuner ?: return
        when (what) {
            Start.Plays.Nothing -> tuner.inFront(attended) // whatever is put on from here ends when the app is left
            Start.Plays.AsItWas -> tuner.appShown(attended)
            Start.Plays.Last -> if (tuner.hasLast) tuner.openLast(attended, titles = settings.now[All.ThisTv.resume]) else hub.value?.boot?.value?.recent?.firstOrNull()?.let { tuner.openOn(it, attended) }
            is Start.Plays.Channel -> tuner.openOn(Card(key = what.key, kind = "channel", title = ""), attended)
        }
    }

    /** Another app is in front, and no picture stays in a corner. The line goes back at once. [by]: the window that has gone; when another one has taken its place, nobody has left. */
    fun hidden(by: Any) {
        if (window !== by) return
        window = null
        inCorner = false
        locks.leaves()
        notices.finish() // what somebody took away is gone: nobody can press Undo any more
        pictures.closes()
        lately = null
        // The screen goes dark a moment before or after the app is told to stop.
        val lit = app.getSystemService(PowerManager::class.java).isInteractive
        leaves(LeftAt(pages, BoxClock.now, boots(), asleep = !lit))
        val tuner = hub.value?.tuner
        if (lit) tuner?.appHidden() else {
            slept = true
            tuner?.screenAsleep()
        }
        hub.value?.rests()
        launcher.left()
    }

    /** The picture of this window ([by]) has gone into a corner ([on]), or is large again. The app goes on as it was, but the box's home screen is there to be seen. */
    fun corners(by: Any, on: Boolean) {
        if (window !== by || on == inCorner) return
        inCorner = on
        if (!on) outside.looksAgain() // behind the small picture somebody may have put an app in, or taken one away
        if (on) launcher.left() else launcher.shown()
    }

    /** The page of a movie says what somebody has watched: privately, it stays in memory alone. That is so too while something private still plays or stands there and the switch is off already. */
    private fun leaves(at: LeftAt, hides: Boolean = hub.value?.let { it.isPrivate || it.tuner.hides } == true) {
        leftAt = at
        leftHidden = hides
        if (!hides) files.left.write(at)
    }

    private var leftHidden = false

    private fun asleep() {
        slept = true
        leftAt?.let { if (!isShown && BoxClock.now - it.at < A_MOMENT) leaves(it.copy(asleep = true), leftHidden) }
        hub.value?.tuner?.screenAsleep()
    }

    /** Some boxes put the screen out without telling the app to stop. */
    private fun awake() {
        if (!isInFront) launcher.awake()
        if (isShown && !pages.top.gate) hub.value?.tuner?.appShown(attended = false)
    }

    private var touchedAt = 0L

    /** For how long nobody has pressed a key, in milliseconds. */
    val idle: Long get() = BoxClock.now - touchedAt

    /** A key: somebody is there. */
    fun touched() {
        slept = false
        touchedAt = BoxClock.now
        hub.value?.tuner?.touch()
    }

    private fun boots() = Global.getInt(app.contentResolver, Global.BOOT_COUNT, 0)

    // ---- the player of the activity ----

    /** Everything the player asks of whoever owns it: media keys that came through the system, a voice, another app that wants the sound. */
    val asked = object : Asked {
        override fun play() = if (pages.top.gate) Unit else hub.value?.tuner?.resume() ?: Unit
        override fun pause() = if (player.runs) hub.value?.tuner?.pause() ?: Unit else player.stood()
        override fun seek(at: Double) = hub.value?.tuner?.seek(at) ?: Unit
        override fun next() = beside(1)
        override fun previous() = beside(-1)
    }

    private fun beside(by: Int) {
        val tuner = hub.value?.tuner?.takeIf { !pages.top.gate } ?: return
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

    /** Goes to a page. While they are asked who is watching nothing leads past that but the answer, whatever asks for it: a key, a phone, a reminder. */
    fun open(page: Page) {
        if (pages.top.gate && !page.gate) return
        // Whoever opens the faces by hand is asked although the house knows, and a word of the house about something else does not take the page away.
        if (page == Page.People) asksWho = true
        sheets.clear()
        goes(pages.open(page))
    }

    /** There, with nothing to go back to: where a test begins. */
    internal fun only(page: Page) {
        sheets.clear()
        goes(Pages(page))
    }

    /**
     * One step back: a sheet, then the page. Out of the app only with a second press, unless somebody does not want that. [missed]: it leaves a channel that did not come, and that is left as any
     * other is: the guide opens at it.
     */
    fun back(missed: Boolean = false) {
        if (sheets.close()) return
        when (val to = pages.back(if (missed && pages.top == Page.Watching) Running.CHANNEL else running)) {
            is Back.To -> {
                // Whoever leaves a movie does not want to miss any of it, nor to hear it on every page: it waits, with its place, until they go on with it.
                if (pages.top == Page.Watching && to.pages.top != Page.Pictures && running == Running.TITLE && hub.value?.tuner?.state?.value?.paused == false) hub.value?.tuner?.pause()
                goes(to.pages)
            }
            Back.Tv -> {
                goes(Pages(pages.all + Page.Watching))
                watch.toTv()
            }
            Back.Out -> if (!settings.now[All.ThisTv.twice] || BoxClock.now - backAt < TWICE) leave() else {
                backAt = BoxClock.now
                notices.say("Press Back again to exit")
            }
        }
    }

    /** Plays something and shows it, full. */
    fun watch(card: Card) {
        if (pages.top.gate || outside.takes(card.play ?: Target(card.key), card)) return
        full { it?.play(card) }
    }

    fun watch(target: Target) {
        if (pages.top.gate || outside.takes(target, null)) return
        full { it?.play(target) }
    }

    /**
     * To the whole screen with what [asks] for. Where nothing comes of that (a question is closed, the house says no) and something else was on, everything is as it was: they are on the page they pressed on, and what was on
     * stands in its corner, paused if it was.
     */
    internal fun full(asks: (Tuner?) -> Unit) {
        val from = pages
        val tuner = hub.value?.tuner
        val before = tuner?.state?.value
        asks(tuner)
        open(Page.Watching)
        val had = before?.session?.id
        val now = tuner?.state?.value?.takeIf { it.tuning != null && it.tuning != before?.tuning } // what was on its way already is only shown larger
        val asked = now?.target?.key
        if (had == null || asked == null || from.top == Page.Watching) return
        pressed = scope.launch {
            val came = tuner.state.first { s -> s.question?.target?.key != asked && s.shut?.target?.key != asked && (s.tuning == null || s.target?.key != asked) }
            // Over the picture they may have gone on to something else meanwhile: then that is where they are.
            if (came.session?.id == had && came.passing == null && came.question == null && came.shut == null && came.trouble == null) goes(from)
        }
    }

    private var pressed: Job? = null

    /** To what is on, full. A movie that somebody has left goes on. */
    fun goOn() {
        if (hub.value?.tuner?.state?.value?.paused == true) hub.value?.tuner?.resume()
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

        /** Milliseconds after which the start of the app is over. */
        const val SETTLED = 4000L

        /** Milliseconds in which the box brings an app to the front, or does not. */
        const val COMES = 15_000

        /** Milliseconds for which whoever watches privately may be away without that being over. */
        const val MOMENT = 5 * 60_000L

        /** Milliseconds between the app being told to stop and the screen going dark, when it is the box that goes to sleep. */
        const val A_MOMENT = 3000

        /** Milliseconds in which a second press of Back leaves. */
        const val TWICE = 2000
    }
}

/** The process. There is a second one, which only waits for the box to wake up (WakeWatch) and has nothing to write down. */
class TvApp : Application() {
    internal val ends by lazy { tallylamp.tv.logs.Ends(this, tallylamp.tv.logs.Ends.dir(this)) }
    val tv: Tv by lazy { Tv(this).also { it.logs } }

    override fun onCreate() {
        super.onCreate()
        ends.watch()
    }
}

val Context.tv: Tv get() = (applicationContext as TvApp).tv

/** What a sentence is about that speaks of this TV's settings (Notices.heard). */
internal const val SETTINGS = "settings"
