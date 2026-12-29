package tallylamp.tv.play

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import tallylamp.core.words.Say
import tallylamp.core.settings.All
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Broken
import tallylamp.core.tune.Media
import tallylamp.core.tune.PlayerPlace
import tallylamp.core.tune.PlayerReport
import tallylamp.core.tune.TunePlayer
import tallylamp.core.tune.TunerState
import tallylamp.core.wire.Prefs
import tallylamp.core.wire.Session
import tallylamp.player.Beside
import tallylamp.player.Facts
import tallylamp.player.Form
import tallylamp.player.Phase
import tallylamp.player.PlaceUnit
import tallylamp.player.Play
import tallylamp.player.PlayerState
import tallylamp.player.Start
import tallylamp.player.Track
import tallylamp.player.Trouble
import tallylamp.player.TvPlayer

/** One sound that can be chosen, wherever it is told from: the server names those of a channel, the player those of a film. */
data class Voice(val id: String, val lang: String, val name: String, val codec: String, val channels: Int, val role: String, val chosen: Boolean, val playable: Boolean)

/**
 * The player as the tuner knows it, over the one of the activity. The tuner lives as long as the app does, and the activity may come and go under it: with none there is nothing to show, and
 * nothing is.
 */
class BoxPlayer(
    private val scope: CoroutineScope,
    /** Where an address in an answer leads. */
    private val address: (String) -> String,
    private val settings: () -> Settings,
    private val prefs: () -> Prefs?,
) : TunePlayer {
    private val told = MutableSharedFlow<PlayerReport>(extraBufferCapacity = 64)
    override val reports: Flow<PlayerReport> = told
    private val reading = Reading { told.tryEmit(it) }

    var glass: TvPlayer? = null
        private set
    private var following: Job? = null
    private val shown = MutableStateFlow(PlayerState())

    /** What the player itself knows: picture, sound, tracks, times. */
    val state: StateFlow<PlayerState> = shown.asStateFlow()

    private var media: Media? = null

    /** The sound track that was asked for of a channel; null is the main one. */
    private var sound: Int? = null

    /** What somebody picked by hand for what is on, for when it has to be opened anew: the server remembers the language, and not which of two English ones. */
    private var picked: Picked? = null

    /** Which subtitles lie beside what is on: those the session came with, and then what the house has said since. */
    private var beside: List<Beside> = emptyList()

    private class Picked(val key: String, var sound: String? = null, var words: String? = null, var wordsOff: Boolean = false, var speed: Float = 1f)

    fun attach(player: TvPlayer) {
        val was = shown.value
        glass = player
        if (player.loud != heard) player.loud = heard
        following?.cancel()
        following = scope.launch {
            player.state.collect {
                shown.value = it
                reading.sees(it)
                picksAgain(it)
            }
        }
        // Another window has taken the place of the one that showed it, and nobody has left meanwhile: it goes on there, where it was.
        media?.let { m ->
            adjust()
            show(m.session, was.at.takeIf { it >= 0 && was.tag == m.id.toString() }, run = was.wanted || was.tag != m.id.toString() && m.play)
        }
    }

    fun detach(player: TvPlayer) {
        if (glass !== player) return
        following?.cancel()
        glass = null
        media = null
    }

    override fun open(media: Media) {
        this.media = media
        reading.begins(media.id)
        if (picked?.key != media.session.key) picked = null
        sound = wanted(media.session)
        beside = besideOf(media.session)
        repicked = false
        adjust()
        show(media.session, media.start, media.play)
    }

    private fun show(s: Session, start: Double?, run: Boolean) {
        val m = media ?: return
        val live = s.live != null
        glass?.play(
            Play(
                url = address(s.url).let { if (streams(s)) withSound(it, sound) else it },
                form = if (s.mode == "file") Form.FILE else Form.HLS,
                live = live,
                start = if (start == null) Start.AsSent else if (live) Start.Moment(start) else Start.Second(start),
                // How many different pictures a second reach this screen is what the television should follow, and not what the sender counts.
                facts = with(s.quality) { if (s.rate > 0) Facts(width, height, s.rate) else Facts(width, height, fps, interlace) },
                beside = beside,
                wishes = wishesOf(s, settings(), prefs()),
                stocked = s.joined || m.stocked,
                // The box tells its own bar, a voice and other apps what is on. Of what is watched privately it does not know.
                title = if (s.private) "" else s.card.title,
                under = if (s.private) "" else if (Say.byChannel(s.card)) Say(prefs()?.clock24 == true).under(s.card, System.currentTimeMillis() / 1000) else s.card.on?.title ?: s.card.sub,
                tag = m.id.toString(),
            ),
            run = run,
        )
    }

    private fun besideOf(s: Session) = s.text.filter { it.url.isNotEmpty() }
        .map { Beside(address(it.url), it.lang, it.name, forced = it.forced, hearing = it.role == "hearing", id = if (it.house > 0) "house/${it.house}" else "text/${it.id}") }

    /** The subtitles the house keeps for what [session] plays, as they are now, each with a mark that is another one when its words or its timing have changed. The picture does not notice. */
    fun lay(session: String, items: List<Pair<tallylamp.core.wire.Subtitle, String>>) {
        val s = media?.session?.takeIf { it.id == session } ?: return
        // Every one of them has an address under that of the session (docs/API.md, "Subtitles the house keeps").
        val root = Regex("^.*?/m/[^/]+").find(s.url)?.value ?: return
        val now = besideOf(s).filterNot { it.id.startsWith("house/") } + items.map { (it, mark) -> Beside(address("$root/text/house-${it.id}.vtt"), it.lang, it.name, hearing = it.hearing, id = "house/${it.id}", mark = mark) }
        if (now == beside) return
        beside = now
        glass?.lay(now)
    }

    /** Somebody chose something about picture or sound, or something else is on now, which may have choices of its own. */
    fun adjust() {
        glass?.settings = playerSettings(settings(), prefs(), media?.session?.key.orEmpty()).let { if (loud < 1f) it.copy(gainDb = it.gainDb + quieter(loud)) else it }
    }

    /** Of several pictures one is heard. The sound of a silent one is not even unpacked, so that a receiver gets one thing. */
    fun sound(on: Boolean) {
        heard = on
        glass?.run { if (loud != on) loud = on }
    }

    private var heard = true

    private var loud = 1f

    /** The sleep timer lets the sound go down, from 1 to 0. Sound that the receiver unpacks stays as it is: nobody here can change it. */
    fun hush(to: Float) {
        if (to == loud) return
        loud = to
        adjust()
    }

    /** Whether somebody is on the way to something else than what is on the glass. */
    fun sees(s: TunerState) {
        val on = media?.session?.key
        val to = (s.passing ?: s.card)?.key
        val leaves = on != null && to != null && to != on && (s.passing != null || s.phase == tallylamp.core.tune.Phase.TUNING && s.tuning?.again == false)
        if (leaves == leaving) return
        leaving = leaves
        glass?.leaving(leaves)
    }

    private var leaving = false

    override fun play() = glass?.resume() ?: Unit
    override fun pause() = glass?.pause() ?: Unit

    override fun seek(to: Double): Boolean {
        val there = glass?.seek(to) == true
        if (there) reading.goes()
        return there
    }

    override fun toEdge() {
        if (glass?.toEdge() == true) reading.goes()
    }

    override fun close(keepPicture: Boolean) {
        media = null
        glass?.stop(keepPicture)
    }

    override fun place(): PlayerPlace? {
        val m = media ?: return null
        val s = glass?.state?.value ?: return null
        // A channel whose list has not said yet which moments it shows would be at its fifth second, in January 1970.
        if (s.tag != m.id.toString() || s.at < 0 || (s.unit == PlaceUnit.UNIX) != (m.session.live != null)) return null
        return PlayerPlace(s.at, s.ahead, s.picture.dropped)
    }

    /** Another app took the sound for good, and nobody pressed anything: the player stands already. */
    fun stood() {
        media?.let { told.tryEmit(PlayerReport.Stood(it.id, person = false)) }
    }

    /** Whether the pause that came from outside was a person's: what takes the sound has made the player stand before it says so. */
    val runs: Boolean get() = glass?.state?.value?.wanted == true

    // ---- sound and words ----

    private fun wanted(s: Session): Int? {
        if (!streams(s)) return null
        picked?.sound?.toIntOrNull()?.let { id -> if (s.audio.isEmpty() || s.audio.any { it.id == id }) return id }
        return soundOf(s.audio, s.choice?.audio.orEmpty(), prefs()?.languages.orEmpty(), settings()[All.Picture.described])?.id
    }

    /** What comes in is known now, or has changed under way: a channel that has their language after all is heard in it. */
    fun comes(s: Session) {
        val m = media?.takeIf { it.session.id == s.id } ?: return
        media = m.copy(session = s)
        if (!streams(s) || s.audio.isEmpty() || s.audio == m.session.audio) return
        hear(wanted(s))
    }

    private fun hear(track: Int?) {
        if (track == sound) return
        sound = track
        val now = glass?.state?.value ?: return
        val m = media ?: return
        show(m.session, now.at.takeIf { it >= 0 && now.tag == m.id.toString() }, now.wanted) // the same list with another sound: every place in it is the same
    }

    fun voices(): List<Voice> {
        val m = media ?: return emptyList()
        if (streams(m.session)) {
            val on = sound ?: (m.session.audio.firstOrNull { it.default } ?: m.session.audio.firstOrNull())?.id
            return m.session.audio.map { Voice(it.id.toString(), it.lang, it.name, it.codec, it.channels, it.role, it.id == on, true) }
        }
        return state.value.tracks.filter { it.kind == Track.Kind.SOUND }
            .map { Voice(it.id, it.lang, it.name, it.codec, it.channels, if (it.described) "described" else "", it.chosen, it.playable) }
    }

    /** By hand. Whoever calls it tells the tuner too (Tuner.chose), so that the house remembers the language for this show or channel. */
    fun hear(v: Voice) {
        val m = media ?: return
        remember(m).sound = v.id
        if (streams(m.session)) hear(v.id.toInt().takeIf { id -> id != (m.session.audio.firstOrNull { it.default } ?: m.session.audio.firstOrNull())?.id }) else glass?.choose(Track.Kind.SOUND, v.id)
    }

    /** Subtitles and captions; null turns them off. */
    fun read(track: Track?) {
        val m = media ?: return
        remember(m).run {
            words = track?.id
            wordsOff = track == null
        }
        glass?.choose(track?.kind ?: Track.Kind.SUBTITLES, track?.id)
    }

    fun speed(x: Float) {
        val m = media ?: return
        remember(m).speed = x
        glass?.speed(x)
    }

    private fun remember(m: Media) = picked?.takeIf { it.key == m.session.key } ?: Picked(m.session.key).also { picked = it }

    private var repicked = false

    /** The player forgets with every new thing what was picked by hand. When it is the same thing, opened anew by itself, it is picked again as soon as its tracks are known. */
    private fun picksAgain(s: PlayerState) {
        val p = picked ?: return
        val m = media ?: return
        if (repicked || s.tag != m.id.toString() || s.tracks.isEmpty() || p.key != m.session.key) return
        repicked = true
        val g = glass ?: return
        if (!streams(m.session)) p.sound?.let { id -> if (s.tracks.none { it.id == id && it.chosen }) g.choose(Track.Kind.SOUND, id) }
        if (p.wordsOff) g.choose(Track.Kind.SUBTITLES, null) else p.words?.let { id -> s.tracks.firstOrNull { it.id == id && !it.chosen }?.let { g.choose(it.kind, id) } }
        if (p.speed != 1f && s.speed != p.speed) g.speed(p.speed)
    }
}

/** In decibels, for a share of the loudness: half of it is heard as half. */
internal fun quieter(loud: Float): Float = if (loud >= 1f) 0f else maxOf(-40f, 33f * kotlin.math.log10(loud.coerceAtLeast(0.001f)))

/**
 * Tells the tuner in its words what became of the player from one state to the next. States of what was on before are passed over: the server ends the old session when it opens the
 * new one, and that word may come late.
 */
internal class Reading(private val tell: (PlayerReport) -> Unit) {
    private var id = 0L
    private var pictured = false
    private var dry = false
    private var runs = false
    private var broken = false
    private var over = false
    private var goes = false
    private var until = 0.0

    fun begins(id: Long) {
        this.id = id
        pictured = false
        dry = false
        runs = false
        broken = false
        over = false
        goes = false
        until = 0.0
    }

    /** It was sent somewhere, and took it. */
    fun goes() {
        goes = true
    }

    fun sees(s: PlayerState) {
        if (id == 0L || s.tag != id.toString() || s.phase == Phase.IDLE) return
        if (!pictured && s.times.picture >= 0 && s.phase != Phase.OPENING) {
            pictured = true
            tell(PlayerReport.Shown(id))
        }
        if (goes && !s.seeking && s.phase != Phase.OPENING) {
            goes = false
            tell(PlayerReport.Arrived(id))
        }
        if (s.until > until + 0.01) {
            until = s.until
            tell(PlayerReport.Grew(id))
        }
        val plays = s.phase == Phase.PLAYING
        if (plays && !runs) tell(PlayerReport.Moves(id))
        runs = plays
        // While the television changes its rate everything waits for it, and that is nobody's fault. A cure is a wait like any other.
        val starves = pictured && s.wanted && !s.switching && (s.phase == Phase.WAITING || s.phase == Phase.OPENING)
        if (starves && !dry) tell(PlayerReport.Starves(id))
        dry = starves
        val ended = s.phase == Phase.ENDED
        if (ended && !over) tell(PlayerReport.Finished(id))
        over = ended
        val failed = s.phase == Phase.FAILED
        if (failed && !broken) s.trouble.let { tell(PlayerReport.Broke(id, brokenBy(it?.kind ?: Trouble.Kind.OTHER), "${it?.kind} ${it?.status} ${it?.detail}")) }
        broken = failed
    }
}

/** What the tuner does about each: ask for a new session, go on where the reel begins now, wait for the network, or have it converted for this screen. */
internal fun brokenBy(kind: Trouble.Kind): Broken = when (kind) {
    Trouble.Kind.OVER, Trouble.Kind.NOT_THERE, Trouble.Kind.REFUSED -> Broken.GONE
    Trouble.Kind.PIECE_GONE -> Broken.LEFT_BEHIND
    Trouble.Kind.NO_ANSWER -> Broken.NETWORK
    // It came and this box makes nothing of it, not even after a second try with a new decoder.
    Trouble.Kind.CANT_SHOW, Trouble.Kind.CANT_HEAR, Trouble.Kind.BAD_MEDIA, Trouble.Kind.FROZEN -> Broken.PICTURE
    // The server has nothing, or something went wrong once that a fresh session may not have.
    Trouble.Kind.NOT_READY, Trouble.Kind.SERVER, Trouble.Kind.STUCK, Trouble.Kind.SOUND_OUT, Trouble.Kind.OTHER -> Broken.NOT_READY
}

/** A radio: there is sound, and no picture that anybody could look at. */
internal val tallylamp.player.PlayerState.isOnlyHeard: Boolean
    get() = !old && tracks.any { it.kind == tallylamp.player.Track.Kind.SOUND } && tracks.none { it.kind == tallylamp.player.Track.Kind.PICTURE }
