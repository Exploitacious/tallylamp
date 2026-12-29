package tallylamp.player

import android.app.PictureInPictureParams
import android.content.pm.PackageManager
import android.os.SystemClock
import android.util.Rational
import androidx.activity.ComponentActivity
import androidx.annotation.MainThread
import androidx.annotation.OptIn
import androidx.core.app.PictureInPictureModeChangedInfo
import androidx.core.util.Consumer
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.Format
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.PlaybackException
import androidx.media3.common.PlaybackParameters
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.common.Tracks
import androidx.media3.common.VideoSize
import androidx.media3.common.text.CueGroup
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.DecoderReuseEvaluation
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.SeekParameters
import androidx.media3.exoplayer.analytics.AnalyticsListener
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.hls.HlsManifest
import androidx.media3.exoplayer.hls.playlist.HlsMediaPlaylist
import androidx.media3.exoplayer.source.LoadEventInfo
import androidx.media3.exoplayer.source.MediaLoadData
import androidx.media3.session.MediaSession
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

/**
 * What others ask of us: a voice, a headset or the box's own bar through the media session, and another app that takes the sound. It is
 * the owner's to do, with [TvPlayer.pause] and so on, as if it had been pressed here: it tells the server what goes on, and would go on
 * saying "it plays" of a picture that stands.
 */
interface Asked {
    fun play()

    /** Also when another app has taken the sound for good. Then the player stands already, and this is how its owner hears of it. */
    fun pause()

    /** To a place in [PlayerState.unit]. */
    fun seek(at: Double)
    fun next() = Unit
    fun previous() = Unit
}

/**
 * The one player of the app: one ExoPlayer and one [frame] for as long as [activity] lives. It is told what
 * to play and says in [state] what became of it; which channel, whose line and what the server thinks is
 * all the owner's. Everything here is called on the main thread.
 *
 * It lets go of the decoder, the sound and the memory when the activity stops, unless the picture
 * goes on in a corner of the screen, and [state] is then IDLE with the place it was at. The owner plays again when it is back.
 *
 * With [pane] it is one of several pictures beside the main one: small in memory, silent until [loud] says otherwise, unknown to the
 * box's media keys, and without a say in the screen's rate. Such a one is closed with [close] when its place on the screen goes.
 */
@OptIn(UnstableApi::class)
@MainThread
class TvPlayer(
    private val activity: ComponentActivity,
    http: OkHttpClient = OkHttpClient(),
    private val modes: ModeChooser = PlainModes,
    asked: Asked? = null,
    private val pane: Boolean = false,
) {
    /** Put this into the screen once, and only ever change its size and place. */
    val frame = PictureFrame(activity)
    val rate = ScreenRate(activity)

    /** Without an owner that listens the player does what it can by itself. */
    private val asked: Asked = asked ?: object : Asked {
        override fun play() = resume()
        override fun pause() = this@TvPlayer.pause()
        override fun seek(at: Double) {
            this@TvPlayer.seek(at)
        }
    }

    private val told = MutableStateFlow(PlayerState())
    val state: StateFlow<PlayerState> = told.asStateFlow()

    // The server holds a first playlist for up to 43 s until there is a picture, and says why when there is none.
    private val http = http.newBuilder().connectTimeout(8, TimeUnit.SECONDS).readTimeout(50, TimeUnit.SECONDS).build()
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val knobs = Knobs()
    private val heard = Heard()
    private val buffering = Buffering(Runtime.getRuntime().maxMemory(), pane, panes::get)
    private val beginning = Beginning(SystemClock::elapsedRealtime)
    private val warm = Warm(this.http)
    private val repairs = Repairs(SystemClock::elapsedRealtime)
    private val stillness = Stillness()
    private val cadence = Cadence()

    private var core: Core? = null

    /** What was asked for last. The player may still be showing what was before it. */
    private var wants: Play? = null
    private var wanted = false
    private var pressedAt = 0L

    /** It has been handed over before. When it is opened again that is a cure, and what somebody picked for it stays. */
    private var begun = false

    /** All that was known of it when it was last complete. A cure takes seconds, and nobody may hear in between that it is at its beginning. */
    private var last = PlayerState()
    private var opening: Job? = null
    private var following: Job? = null

    var settings: Settings = Settings()
        set(new) {
            val old = field
            field = new
            apply(old, new)
        }

    /** Whether it is heard. The sound of a silent one is not even unpacked. */
    var loud: Boolean = !pane
        set(on) {
            field = on
            core?.run {
                selector.mute = !on
                selector.again()
            }
        }

    private val life = LifecycleEventObserver { _, event ->
        when (event) {
            Lifecycle.Event.ON_START -> core()
            Lifecycle.Event.ON_STOP -> if (!activity.isInPictureInPictureMode) release()
            Lifecycle.Event.ON_DESTROY -> close()
            else -> Unit
        }
    }

    // Somebody closed the corner: the activity was stopped long ago, and nothing else will say that it is over.
    private val corners = Consumer<PictureInPictureModeChangedInfo> {
        if (!it.isInPictureInPictureMode && !activity.lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) release()
    }

    private var counts = pane

    init {
        if (pane) panes.incrementAndGet()
        if (pane) frame.surface.setZOrderMediaOverlay(true) // over the main picture, under the words and menus
        apply(null, settings)
        activity.lifecycle.addObserver(life)
        activity.addOnPictureInPictureModeChangedListener(corners)
        scope.launch {
            while (isActive) {
                delay(250)
                core?.tick()
            }
        }
    }

    /**
     * Plays [p] as soon as it can, in place of what is on. [Settings.between] says what is seen until then.
     * [pressed] is when somebody asked for it, by the clock that counts since the start of the box: [PlayerState.times] counts from there.
     * With [run] false it shows its first picture and waits.
     */
    fun play(p: Play, pressed: Long = SystemClock.elapsedRealtime(), run: Boolean = true) {
        pressedAt = pressed
        wants = p
        wanted = run
        begun = false
        last = PlayerState(tag = p.tag)
        repairs.reset()
        open(p)
    }

    /** Nothing comes of it any more. The main player does this by itself when the activity goes. */
    fun close() {
        release()
        if (counts) panes.decrementAndGet()
        counts = false
        activity.lifecycle.removeObserver(life)
        activity.removeOnPictureInPictureModeChangedListener(corners)
        scope.cancel()
    }

    /** Lets go of the decoder and of what is in memory. [keepPicture]: the last one stays, as words over it say why it stands. */
    fun stop(keepPicture: Boolean = false) {
        wants = null
        wanted = false
        opening?.cancel()
        following?.cancel()
        if (!pane) rate.leave()
        core?.empty(keepPicture)
        told.value = PlayerState(screen = rate.now)
    }

    /**
     * Something else was asked for, and until the house has it there is nothing to [play]. For who wants the old picture to stand still, or to be gone, that is so from the press on ([Settings.between]).
     * [on] false: nothing came of it, and what is on goes on; or it is there.
     */
    fun leaving(on: Boolean) {
        if (settings.between == Between.PLAY_ON) return
        core?.leaving(on)
    }

    fun resume() = want(true)
    fun pause() = want(false)

    private fun want(on: Boolean) {
        if (wants == null) return
        wanted = on
        core?.run {
            if (on && exo.playbackState == Player.STATE_ENDED) exo.seekTo(0)
            follow()
            publish()
        }
    }

    /**
     * Goes to a place in [PlayerState.unit]. False: it is not in what the player has, so the server must open another session.
     * [quick] goes to the nearest whole picture, for a key that is held.
     */
    fun seek(at: Double, quick: Boolean = false): Boolean = core?.seek(at, quick) ?: false

    /** The newest picture of a channel that does not run dry at once: one piece and a little behind the end. */
    fun toEdge(): Boolean = core?.toEdge() ?: false

    /** Half to twice, for what is on; the next thing begins at 1. Sound that is passed on as it came knows one speed only, so it is unpacked while this is not 1. */
    fun speed(x: Float) {
        val to = x.coerceIn(0.5f, 2f)
        val passed = knobs.passes
        knobs.speed = to
        core?.exo?.setPlaybackSpeed(to)
        if (passed != knobs.passes) core?.soundAnew()
        core?.publish()
    }

    /** [id] of a [Track] of that kind; null for no words, or for our own choice of sound and picture. */
    fun choose(kind: Track.Kind, id: String?) {
        val c = core ?: return
        val track = told.value.tracks.firstOrNull { it.id == id }
        if (track?.beside == true) c.laid.again(track.id)
        if (id != null && track == null) return // from a list that is no longer true, and no reason to forget what was picked before
        val pick = track?.let { Pick(it.id, it) }
        when (kind) {
            Track.Kind.SOUND -> c.selector.sound = pick
            Track.Kind.PICTURE -> c.selector.picture = pick
            else -> {
                c.selector.words = pick
                c.selector.wordsOff = pick == null
            }
        }
        c.selector.again()
    }

    /** Which words lie beside what is on ([Play.beside]), from now on. The picture never notices. */
    fun lay(beside: List<Beside>) {
        wants = wants?.copy(beside = beside) ?: return
        core?.lay(beside)
    }

    /** Other wishes for what is on, as when somebody else takes the remote. What was picked by hand is forgotten. */
    fun wish(w: Wishes) {
        wants = wants?.copy(wishes = w) ?: return
        core?.wish(w)
    }

    val canCorner: Boolean get() = activity.packageManager.hasSystemFeature(PackageManager.FEATURE_PICTURE_IN_PICTURE)

    /** The picture goes on in a corner over other apps. False where the box has no such thing. */
    fun corner(): Boolean {
        if (!canCorner || wants == null) return false
        val p = told.value.picture
        val shape = if (p.ratio > 0) Rational((p.ratio * 1000).toInt().coerceIn(420, 2390), 1000) else Rational(16, 9)
        return activity.enterPictureInPictureMode(PictureInPictureParams.Builder().setAspectRatio(shape).build())
    }

    /** [anew]: with a new decoder, since the one there is may be what is wrong. */
    private fun open(p: Play, anew: Boolean = false) {
        opening?.cancel()
        val c = core()
        c.leave()
        if (anew) c.exo.stop()
        opening = scope.launch {
            val begin = beginning(p)
            val marks = if (p.form == Form.HLS && p.live) warm.fetch(p.url, begin) else null
            if (marks != null) c.times = c.times.copy(playlist = marks.playlistAt - pressedAt, segment = if (marks.pieceAt < 0) -1 else marks.pieceAt - pressedAt)
            c.hand(p, begin)
        }
        c.publish()
    }

    /** Changes where the first playlist says to begin. The place of a moment can only be known once it is here. */
    private fun beginning(p: Play): (String) -> String = { text ->
        when (val s = p.start) {
            Start.AsSent -> text
            is Start.Second -> if (p.live) Listing.beginAt(text, s.at) else text
            is Start.Behind -> Listing.beginAt(text, -s.seconds.coerceAtLeast(0.01))
            is Start.Moment -> {
                val l = Listing.read(text)
                Reel().apply { take(l) }.let { reel -> l.window(reel).place(s.at, nearest = true) }?.let { Listing.beginAt(text, it) } ?: text
            }
        }
    }

    private fun apply(old: Settings?, new: Settings) {
        knobs.soundOffsetUs = new.soundOffsetMs.coerceIn(-5000, 5000) * 1000L
        knobs.wordsOffsetUs = new.wordsOffsetMs * 1000L
        knobs.gainDb(new.gainDb)
        knobs.softwareFirst = new.softwareFirst
        knobs.out = new.sound
        buffering.ready = new.ready
        frame.shape(new.shape, new.zoom)
        frame.look(new.look)
        val c = core ?: return
        if (old == null) return
        if (new.sound != old.sound) {
            c.aim(wants?.wishes ?: Wishes())
            c.soundAnew() // which chooses anew
        }
        if (new.softwareFirst != old.softwareFirst) again(Repair.HERE)
        if (new.matching != old.matching) c.matchLater()
    }

    /** Opens what is on once more, for a cure. */
    private fun again(how: Repair) {
        val p = wants ?: return
        val start = when {
            how == Repair.AT_START -> if (p.live) Start.Moment(0.0) else Start.Second(0.0)
            last.at < 0 -> p.start
            last.unit == PlaceUnit.UNIX -> Start.Moment(last.at)
            else -> Start.Second(last.at)
        }
        open(p.copy(start = start), anew = true)
    }

    private fun core(): Core = core ?: Core().also { core = it }

    private fun release() {
        val c = core ?: return
        opening?.cancel()
        following?.cancel()
        val was = told.value
        c.release()
        core = null
        if (!pane) rate.leave()
        wanted = false
        wants = null
        frame.keepScreenOn = false
        told.value = PlayerState(tag = was.tag, unit = was.unit, at = was.at, from = was.from, until = was.until, screen = rate.now)
    }

    /** All that is there only while the activity can be seen. */
    private inner class Core : Player.Listener, AnalyticsListener {
        val selector = Selector(activity)
        private val asking = Asking(SystemClock::elapsedRealtime) { t -> scope.launch { trying = t; publish() } }
        val laid = Laid(this@TvPlayer.http, scope) { relay() }
        private var along: Job? = null
        private val sources = Sources(warm.over(OkHttpDataSource.Factory(this@TvPlayer.http)), asking, heard)
        val exo: ExoPlayer = ExoPlayer.Builder(activity)
            .setRenderersFactory(Renderers(activity, knobs))
            .setTrackSelector(selector)
            .setLoadControl(Stock(buffering, beginning))
            .setAudioAttributes(AudioAttributes.Builder().setUsage(C.USAGE_MEDIA).setContentType(C.AUDIO_CONTENT_TYPE_MOVIE).build(), !pane)
            // Never on here: the box says "the headphones were pulled out" while a television changes its rate.
            .setHandleAudioBecomingNoisy(false)
            // The rate of the screen is ScreenRate's. Two that turn it would undo each other's work.
            .setVideoChangeFrameRateStrategy(C.VIDEO_CHANGE_FRAME_RATE_STRATEGY_OFF)
            .build()
        private val session = if (pane) null else MediaSession.Builder(activity, Remote(exo)).setId("tallylamp-${System.identityHashCode(this)}").build()

        /** What the library has open, which is not what was asked for while that is still being fetched. */
        private var has: Play? = null

        /** Something else is being opened, or the same anew: what the library says until then is about the past. */
        private var away = false
        private var reel = Reel()
        private var pictured = false
        private var handedAt = 0L

        /** The screen is changing, so nothing runs. */
        private var holding = false
        private var hold = 0 // which switch it is: a late word of one that was given up counts for nothing
        private var matched = false
        private var seeking = false
        private var failed: Trouble? = null
        private var trying: Trouble? = null
        var times = Times()

        /** The picture that went to the screen last. Only the player's own thread knows it. */
        private var framed = Proportions()
        private var video: Format? = null
        private var audio: Format? = null
        private var passed = false
        private var videoDecoder = ""
        private var decoderStarts = 0
        private var audioDecoder = ""
        private var tracks: List<Track> = emptyList()
        private var known: Set<String> = emptySet()
        private var turn = Turn()
        private val weights = ArrayDeque<Pair<Long, Long>>() // bits and milliseconds of the last pieces
        private var window: Window? = null
        private var windowOf: HlsMediaPlaylist? = null

        init {
            exo.addListener(this)
            exo.addAnalyticsListener(this)
            exo.setVideoSurfaceView(frame.surface)
            // On the player's own thread, before the picture goes to the screen. The library tells its size only after that.
            exo.setVideoFrameMetadataListener { us, dueNs, format, media ->
                cadence.picture(us)
                val next = proportionsOf(format, media)
                if (next != framed) frame.await(next, dueNs)
                framed = next
            }
            selector.mute = !loud
            selector.onBeside = { id -> scope.launch { readsAlong(id) } }
        }

        // ---- words beside the picture ----

        fun lay(beside: List<Beside>) {
            laid.lay(beside)
            // Which of them is wanted may be another one now: what was picked by hand stays, and somebody's language may be among them for the first time.
            if (has != null) selector.again()
        }

        private fun relay() {
            selector.beside = laid.tracks
            if (tracks.isNotEmpty()) read(exo.currentTracks)
            publish()
        }

        private fun readsAlong(id: String?) {
            if (id == laid.on) return
            laid.choose(id)
            along?.cancel()
            if (id == null) return frame.say(emptyList())
            along = scope.launch {
                while (isActive) {
                    // The words of the last film have nothing to say about the next one, while that is on its way.
                    if (current()) laid.look(exo.currentPosition * 1000 - knobs.wordsOffsetUs)?.let(frame::say)
                    delay(40)
                }
            }
        }

        /** Something else was asked for, or the same anew. What is on goes on, or not. */
        fun leave() {
            away = true
            if (!begun) times = Times()
            failed = null
            trying = null
            pictured = false
            letGo()
            seeking = false
            when (settings.between) {
                Between.PLAY_ON -> Unit
                Between.HOLD -> exo.playWhenReady = false
                Between.BLACK -> {
                    exo.playWhenReady = false
                    if (!begun) frame.cover(true)
                }
            }
        }

        fun leaving(on: Boolean) {
            if (away || has == null) return // it is on its way here already
            if (on) {
                exo.playWhenReady = false
                if (settings.between == Between.BLACK) frame.cover(true)
            } else {
                frame.cover(false)
                follow()
            }
        }

        fun hand(p: Play, begin: (String) -> String) {
            has = p
            away = false
            if (!begun) forget()
            begun = true
            reel = Reel()
            window = null
            windowOf = null
            matched = false
            letGo()
            turn = Turn()
            stillness.reset()
            weights.clear()
            tracks = emptyList()
            laid.lay(p.beside)
            asking.live = p.live
            buffering.live = p.live
            if (p.live && !p.stocked) beginning.opens() else beginning.over()
            aim(p.wishes)
            handedAt = SystemClock.elapsedRealtime()
            times = times.copy(handed = handedAt - pressedAt)
            // No stop() and no clearing in between: the decoder goes from one to the other, and the last picture stays on the surface.
            val s = p.start
            exo.setMediaSource(Played(sources.of(p, reel, begin), buffering), if (s is Start.Second && !p.live) (s.at * 1000).toLong() else C.TIME_UNSET)
            exo.prepare()
            // A film begins once the screen has its rate; a channel is seen first and followed later. One that is not to be
            // followed ends the rate of the film before it, by the same clock, and need not have a picture for that.
            if (!p.live) match() else if (!followed(p)) matchLater()
            follow()
            publish()
        }

        /** What was picked, seen and heard belongs to the last thing. */
        private fun forget() {
            selector.sound = null
            selector.words = null
            selector.wordsOff = false
            selector.picture = null
            knobs.speed = 1f
            exo.setPlaybackSpeed(1f)
            heard.forget()
            known = emptySet()
            selector.spoke = emptySet()
            cadence.forget()
            video = null
            audio = null
        }

        fun empty(keepPicture: Boolean) {
            has = null
            along?.cancel()
            laid.choose(null)
            laid.lay(emptyList())
            exo.stop()
            exo.clearMediaItems()
            frame.say(emptyList())
            frame.cover(!keepPicture)
            frame.keepScreenOn = false
        }

        fun release() {
            along?.cancel()
            session?.release()
            // Stopped first, and the surface is let go of by release() itself: taking it away from a decoder that runs left some graphics buffers open each time.
            exo.stop()
            exo.release()
        }

        /** Makes the player do what somebody wants, as far as the screen lets it. */
        fun follow() {
            // While another thing is being opened, what is on obeys [Between] and nobody else.
            if (has?.tag != wants?.tag) return
            exo.playWhenReady = wanted && !holding
        }

        fun wish(w: Wishes) {
            selector.sound = null
            selector.words = null
            selector.wordsOff = false
            aim(w)
            selector.again()
        }

        /** What the next choice goes by. What is on is not chosen anew. */
        fun aim(w: Wishes) {
            selector.wishes = w.copy(stereo = w.stereo || settings.sound == SoundOut.STEREO)
        }

        // ---- places ----

        private fun window(): Window? {
            val list = (exo.currentManifest as? HlsManifest)?.mediaPlaylist ?: return null
            if (list !== windowOf) {
                windowOf = list
                val starts = DoubleArray(list.segments.size) { list.segments[it].relativeStartTimeUs / 1e6 }
                window = Window(list.mediaSequence, starts, list.durationUs / 1e6, reel)
            }
            return window
        }

        fun seek(at: Double, quick: Boolean): Boolean {
            val p = has ?: return false
            if (p.tag != wants?.tag || exo.playbackState == Player.STATE_IDLE) return false
            val place = if (p.live) {
                val w = window() ?: return false
                (w.place(at) ?: return false).coerceIn(0.0, (w.length - 0.1).coerceAtLeast(0.0))
            } else {
                at.coerceAtLeast(0.0).let { if (exo.duration > 0) it.coerceAtMost(exo.duration / 1000.0) else it }
            }
            beginning.over()
            val to = (place * 1000).toLong()
            // To the very moment only where it is here. A whole picture may be ten seconds before it, which of a large film is a hundred megabytes that somebody waits for and never sees.
            val here = to in exo.currentPosition - BACK_MS..exo.currentPosition + exo.totalBufferedDuration
            exo.setSeekParameters(if (quick) SeekParameters.CLOSEST_SYNC else if (here || p.live) SeekParameters.EXACT else NEAR_IT)
            exo.seekTo(to)
            stillness.reset()
            seeking = true
            publish()
            return true
        }

        /** What a place in the library's list is to the owner: a moment for a channel. */
        fun placeOf(ms: Long): Double = (ms / 1000.0).let { (if (has?.live == true) window()?.moment(it) else null) ?: it }

        fun toEdge(): Boolean {
            val w = window() ?: return false
            if (has?.live != true) return false
            beginning.over()
            exo.seekTo(((w.length - w.last - 1.5).coerceAtLeast(0.0) * 1000).toLong())
            seeking = true
            publish()
            return true
        }

        // ---- the screen's rate ----

        private fun rateNow(): Double {
            has?.facts?.rate?.let { if (it > 0) return it }
            video?.frameRate?.let { if (it > 0) return it.toDouble() }
            return cadence.fps
        }

        /** Whether the screen takes over the rate of this. */
        private fun followed(p: Play) = if (p.live) settings.matching.live else settings.matching.films

        /** Nothing waits for the screen any more. */
        private fun letGo() {
            following?.cancel()
            holding = false
            hold++
        }

        /** Decides once somebody has stayed on a channel, which is when surfing is over. */
        fun matchLater() {
            following?.cancel()
            following = scope.launch {
                val p = has ?: return@launch
                delay(if (p.live) settings.matching.liveAfterMs else 0)
                while (followed(p) && rateNow() <= 0) delay(200)
                matched = false
                match()
            }
        }

        /** Gives the screen the rate of what is on, or the box its own back. */
        private fun match() {
            val p = has ?: return
            if (pane || matched) return
            val want = if (followed(p)) ModeChooser.Wanted(rateNow(), p.live, p.facts.width, p.facts.height) else null
            if (want != null && want.rate <= 0) return matchLater()
            matched = true
            val to = modes.belongs(rate.going, rate.asked, rate.all, want)
            if (rate.at(to)) return
            holding = true
            val mine = ++hold
            follow()
            following = scope.launch {
                try {
                    rate.to(to, settings.matching.settleMs)
                } finally {
                    if (mine == hold) {
                        holding = false
                        follow()
                        publish()
                    }
                }
            }
        }

        // ---- the sound ----

        /**
         * The sound begins anew, because another way out only counts from its beginning. It is let go of and taken
         * again: a new choice of the same track alone would change nothing.
         */
        fun soundAnew() {
            scope.launch {
                selector.mute = true
                selector.again()
                for (i in 0 until 20) if (exo.currentTracks.isTypeSelected(C.TRACK_TYPE_AUDIO)) delay(25) else break
                selector.mute = !loud
                selector.again()
            }
        }

        // ---- what the library says ----

        override fun onPlaybackStateChanged(playbackState: Int) {
            if (playbackState != Player.STATE_BUFFERING) seeking = false
            // Sound without a picture has begun as soon as it can be heard.
            if (playbackState == Player.STATE_READY && !exo.currentTracks.isTypeSelected(C.TRACK_TYPE_VIDEO)) firstPicture(SystemClock.elapsedRealtime())
            publish()
        }

        /** A channel's list has become longer. */
        override fun onTimelineChanged(timeline: Timeline, reason: Int) = publish()

        override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
            // Said once: an owner that answers with pause() makes the library say the same again, now and then without an end.
            val taken = reason == Player.PLAY_WHEN_READY_CHANGE_REASON_AUDIO_FOCUS_LOSS && !playWhenReady && wants != null && wanted
            if (taken) wanted = false
            publish()
            if (taken) asked.pause()
        }

        override fun onVideoSizeChanged(videoSize: VideoSize) {
            // Between two channels it is told that there is no size. The last picture is still there and keeps its shape.
            if (videoSize.height > 0) frame.picture(Proportions(videoSize.width, videoSize.height, videoSize.pixelWidthHeightRatio))
        }

        override fun onCues(cueGroup: CueGroup) {
            if (laid.on == null) frame.say(cueGroup.cues)
        }

        override fun onTracksChanged(tracks: Tracks) {
            read(tracks)
            val pictures = this.tracks.filter { it.kind == Track.Kind.PICTURE }
            if (current() && pictures.isNotEmpty() && pictures.none { it.playable }) {
                fail(Trouble(Trouble.Kind.CANT_SHOW, detail = "no decoder for ${pictures.joinToString { it.codec }}"))
            }
            publish()
        }

        private fun read(t: Tracks) {
            tracks = t.groups.flatMap { g ->
                if (g.type != C.TRACK_TYPE_VIDEO && g.type != C.TRACK_TYPE_AUDIO && g.type != C.TRACK_TYPE_TEXT) emptyList()
                else (0 until g.length).map { trackOf(g.mediaTrackGroup, it, g.isTrackSupported(it), g.isTrackSelected(it), known) }
            }
            if (tracks.isNotEmpty()) tracks = tracks + laid.tracks
        }

        override fun onRenderedFirstFrame(eventTime: AnalyticsListener.EventTime, output: Any, renderTimeMs: Long) {
            if (current()) firstPicture(renderTimeMs)
        }

        private fun firstPicture(at: Long) {
            if (pictured || !current()) return
            pictured = true
            frame.cover(false)
            if (times.picture < 0) times = times.copy(picture = at - pressedAt)
            if (!matched && has?.let { it.live && followed(it) } == true) matchLater()
            publish()
        }

        override fun onAudioPositionAdvancing(eventTime: AnalyticsListener.EventTime, playoutStartSystemTimeMs: Long) {
            if (current() && times.sound < 0) times = times.copy(sound = SystemClock.elapsedRealtime() - pressedAt)
        }

        override fun onVideoInputFormatChanged(eventTime: AnalyticsListener.EventTime, format: Format, reuse: DecoderReuseEvaluation?) {
            video = format
        }

        override fun onAudioInputFormatChanged(eventTime: AnalyticsListener.EventTime, format: Format, reuse: DecoderReuseEvaluation?) {
            audio = format
        }

        override fun onVideoDecoderInitialized(eventTime: AnalyticsListener.EventTime, decoderName: String, initializedTimestampMs: Long, initializationDurationMs: Long) {
            videoDecoder = decoderName
            decoderStarts++
        }

        override fun onAudioDecoderInitialized(eventTime: AnalyticsListener.EventTime, decoderName: String, initializedTimestampMs: Long, initializationDurationMs: Long) {
            audioDecoder = decoderName
        }

        override fun onAudioDecoderReleased(eventTime: AnalyticsListener.EventTime, decoderName: String) {
            audioDecoder = ""
        }

        override fun onAudioTrackInitialized(eventTime: AnalyticsListener.EventTime, config: AudioSink.AudioTrackConfig) {
            passed = config.encoding != C.ENCODING_PCM_16BIT && config.encoding != C.ENCODING_PCM_FLOAT
        }

        override fun onLoadCompleted(eventTime: AnalyticsListener.EventTime, info: LoadEventInfo, media: MediaLoadData) {
            if (!current()) return
            val since = SystemClock.elapsedRealtime() - pressedAt
            when (media.dataType) {
                C.DATA_TYPE_MANIFEST -> if (times.playlist < 0) times = times.copy(playlist = since)
                C.DATA_TYPE_MEDIA -> {
                    if (times.segment < 0) times = times.copy(segment = since)
                    val length = media.mediaEndTimeMs - media.mediaStartTimeMs
                    if (media.mediaEndTimeMs != C.TIME_UNSET && media.mediaStartTimeMs != C.TIME_UNSET && length > 0) {
                        weights += info.bytesLoaded * 8 to length
                        if (weights.size > 6) weights.removeFirst()
                    }
                }
            }
        }

        override fun onPlayerError(error: PlaybackException) {
            // What was on may end while the next is being opened: the server closed its session for it.
            if (!current()) return
            // The same, but the news came late: the next was handed to a player that had stopped and nobody here knew it yet. It
            // has the next one, and only waits to be told to go on.
            if (error.timestampMs < handedAt) return exo.prepare()
            val trouble = troubleOf(error, has?.form == Form.HLS)
            when (val how = repairs.of(trouble.kind, leftWindow(error))) {
                Repair.NONE -> fail(trouble)
                else -> again(how)
            }
        }

        private fun fail(t: Trouble) {
            failed = t
            frame.cover(false)
            exo.playWhenReady = false
            publish()
        }

        /**
         * A channel that comes in slower than it plays runs a trace slower until it has something in hand. Nobody hears that, where sound is unpacked here; a receiver that unpacks it knows one speed only.
         */
        private fun paces() {
            val on = beginning.slow && has?.live == true && knobs.speed == 1f && !passed && exo.totalBufferedDuration / 1000.0 < Beginning.CAUGHT_UP
            val to = if (on) Beginning.A_TRACE else knobs.speed
            if (!on && beginning.slow && exo.totalBufferedDuration / 1000.0 >= Beginning.CAUGHT_UP) beginning.over()
            if (exo.playbackParameters.speed != to) exo.setPlaybackSpeed(to)
        }

        /** Whether the library's news is about what was asked for last. */
        private fun current() = has != null && has?.tag == wants?.tag && !away

        // ---- telling ----

        fun tick() {
            if (has == null || !exo.isPlaying && told.value.phase == phase()) return
            heard.all.let { if (it != known) { known = it; read(exo.currentTracks) } }
            if (turn.look(SystemClock.elapsedRealtime(), tracks.filter { it.kind == Track.Kind.CAPTIONS })) {
                turn = Turn()
                selector.spoke = known
                selector.again()
            }
            val shown = exo.videoDecoderCounters?.renderedOutputBufferCount ?: 0
            if (stillness.look(SystemClock.elapsedRealtime(), current() && exo.isPlaying && exo.currentTracks.isTypeSelected(C.TRACK_TYPE_VIDEO), shown)) {
                stillness.reset()
                val how = repairs.of(Trouble.Kind.FROZEN)
                if (how == Repair.NONE) return fail(Trouble(Trouble.Kind.FROZEN, detail = "no new picture for 10 s"))
                again(how)
            }
            paces()
            publish()
        }

        private fun phase(): Phase = when {
            wants == null -> Phase.IDLE
            failed != null -> Phase.FAILED
            !current() || !pictured && exo.playbackState != Player.STATE_ENDED -> Phase.OPENING
            exo.playbackState == Player.STATE_ENDED -> Phase.ENDED
            !wanted || exo.playbackSuppressionReason != Player.PLAYBACK_SUPPRESSION_REASON_NONE -> Phase.PAUSED
            exo.playbackState == Player.STATE_READY && !holding -> Phase.PLAYING
            else -> Phase.WAITING
        }

        fun publish() {
            val p = wants ?: return
            val phase = phase()
            frame.keepScreenOn = wanted && phase != Phase.ENDED && phase != Phase.FAILED
            val ready = !exo.currentTimeline.isEmpty && !exo.currentTimeline.getWindow(exo.currentMediaItemIndex, Timeline.Window()).isPlaceholder
            if (!current() || !ready || tracks.isEmpty()) {
                told.value = last.copy(
                    phase = phase, old = if (current()) !pictured && phase == Phase.OPENING else has != null, wanted = wanted, ahead = 0.0, times = times,
                    screen = rate.now, switching = holding, seeking = seeking, trouble = failed ?: trying, repairs = repairs.count,
                )
                return
            }
            val w = if (p.live) window() else null
            val place = exo.currentPosition / 1000.0
            val moment = w?.moment(place)
            val length = if (exo.duration > 0) exo.duration / 1000.0 else 0.0
            val counters = exo.videoDecoderCounters
            val v = video
            last = PlayerState(
                tag = p.tag,
                phase = phase,
                old = !pictured && phase == Phase.OPENING,
                wanted = wanted,
                unit = if (moment != null) PlaceUnit.UNIX else PlaceUnit.SECOND,
                at = moment ?: place,
                from = w?.moment(0.0) ?: 0.0,
                until = w?.moment(w.length) ?: length,
                ahead = exo.totalBufferedDuration / 1000.0,
                speed = knobs.speed,
                picture = Picture(
                    width = exo.videoSize.width, height = exo.videoSize.height,
                    ratio = if (exo.videoSize.height > 0) exo.videoSize.width * exo.videoSize.pixelWidthHeightRatio / exo.videoSize.height else 0f,
                    fps = cadence.fps.takeIf { it > 0 } ?: p.facts.fps,
                    range = v?.let(::rangeOf) ?: Range.SDR,
                    codec = word(v?.sampleMimeType),
                    decoder = videoDecoder,
                    inHardware = hardware(videoDecoder),
                    starts = decoderStarts,
                    shown = counters?.renderedOutputBufferCount ?: 0,
                    dropped = counters?.droppedBufferCount ?: 0,
                    kbps = weights.sumOf { it.second }.let { ms -> if (ms > 0) (weights.sumOf { it.first } / ms).toInt() else 0 },
                ),
                sound = sound(),
                tracks = tracks,
                screen = rate.now,
                switching = holding,
                seeking = seeking,
                trouble = failed ?: trying,
                times = times,
                repairs = repairs.count,
            )
            told.value = last
        }

        private fun sound(): Sound {
            val on = tracks.firstOrNull { it.kind == Track.Kind.SOUND && it.chosen }
            if (on == null) return Sound(unheard = tracks.any { it.kind == Track.Kind.SOUND } && !selector.mute)
            val f = audio
            return Sound(on.codec, f?.channelCount?.coerceAtLeast(0) ?: on.channels, f?.sampleRate?.coerceAtLeast(0) ?: 0, on.lang, passed, if (passed) "" else audioDecoder)
        }
    }

    /** The player as others see it. What they press goes to the owner and comes back from there the way a press here does. */
    private inner class Remote(under: Player) : ForwardingPlayer(under) {
        override fun play() = asked.play()
        override fun pause() = asked.pause()
        override fun setPlayWhenReady(playWhenReady: Boolean) = if (playWhenReady) asked.play() else asked.pause()
        override fun stop() = asked.pause()
        override fun seekTo(positionMs: Long) = core?.let { asked.seek(it.placeOf(positionMs)) } ?: Unit
        override fun seekBack() = by(-seekBackIncrement)
        override fun seekForward() = by(seekForwardIncrement)
        override fun seekToNext() = asked.next()
        override fun seekToNextMediaItem() = asked.next()
        override fun seekToPrevious() = asked.previous()
        override fun seekToPreviousMediaItem() = asked.previous()
        override fun setPlaybackSpeed(speed: Float) = this@TvPlayer.speed(speed)
        override fun setPlaybackParameters(playbackParameters: PlaybackParameters) = this@TvPlayer.speed(playbackParameters.speed)
        override fun getAvailableCommands(): Player.Commands = super.getAvailableCommands().buildUpon()
            .addAll(COMMAND_SEEK_TO_NEXT, COMMAND_SEEK_TO_PREVIOUS)
            // What is on is the server's to say, and nobody else puts a list together or opens one again. Which tracks play and how loud is chosen here.
            .removeAll(
                COMMAND_SET_MEDIA_ITEM, COMMAND_CHANGE_MEDIA_ITEMS, COMMAND_SET_VIDEO_SURFACE, COMMAND_PREPARE, COMMAND_SEEK_TO_DEFAULT_POSITION,
                COMMAND_SEEK_TO_MEDIA_ITEM, COMMAND_SET_REPEAT_MODE, COMMAND_SET_SHUFFLE_MODE, COMMAND_SET_TRACK_SELECTION_PARAMETERS, COMMAND_SET_VOLUME,
            )
            .build()

        /** Ahead no further than there is something; back as far as somebody likes, as the server may still have what the player has not. */
        private fun by(ms: Long) {
            val s = told.value
            if (s.at >= 0) asked.seek((s.at + ms / 1000.0).coerceAtLeast(0.0).coerceAtMost(maxOf(s.until, s.at)))
        }

        override fun isCommandAvailable(command: Int) = availableCommands.contains(command)
    }

    private companion object {
        /** Small pictures there are now, which the main one leaves room for in memory. It is read on the threads that load. */
        val panes = AtomicInteger()
        const val BACK_MS = 30_000L

        /** So far before and after what was asked for a jump may end, in microseconds, where a whole picture is. */
        val NEAR_IT = SeekParameters(10_000_000, 4_000_000)
        private val hard = HashMap<String, Boolean>()

        fun hardware(name: String): Boolean = name.isEmpty() || hard.getOrPut(name) { Decoder.all().firstOrNull { it.name == name }?.hardware ?: true }
    }
}
