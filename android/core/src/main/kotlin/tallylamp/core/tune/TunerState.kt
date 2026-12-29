package tallylamp.core.tune

import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import tallylamp.core.wire.Card
import tallylamp.core.wire.Conflict
import tallylamp.core.wire.ConflictOption
import tallylamp.core.wire.FilmStatus
import tallylamp.core.wire.LiveInfo
import tallylamp.core.wire.Program
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.Session
import tallylamp.core.wire.Target

/** What a screen draws about playing: all of it, at one moment. Nothing in it changes; there is a new one instead. */
data class TunerState(
    val phase: Phase = Phase.IDLE,
    /** What is on, or on its way. During a question it is what goes on under it; what was asked for is in [question]. */
    val card: Card? = null,
    val target: Target? = null,
    /** What the server says about it. Null until it has answered. */
    val session: Session? = null,
    /** The channel under the finger while somebody runs through them: named already, and asked for when the finger rests. */
    val passing: Card? = null,
    val typed: Typed? = null,
    /** The way to the first picture, while [phase] is TUNING or LOST. The last picture is still on the glass. */
    val tuning: Tuning? = null,
    /** Somebody paused it. Also while it is still on its way, or the house cannot be reached: then it comes back paused. */
    val paused: Boolean = false,
    val place: Place = Place(),
    /** How much of a film is in the house, and what it waits for. */
    val film: FilmStatus? = null,
    /** Why the picture stands still although nobody paused it. A picture never stands without this, a pause or [trouble]. */
    val waiting: String? = null,
    /** Somebody else has the line. */
    val question: Question? = null,
    /** Somebody pressed for something that the house has locked: a PIN is asked for, and what was on goes on under that. [Tuner.unlocked] goes there, [Tuner.dismiss] leaves everything as it was. */
    val shut: Shut? = null,
    /** The server asks this screen something, the one that ends soonest. */
    val prompt: Prompt? = null,
    /** It does not play, and what can be done about it. */
    val trouble: Trouble? = null,
    /** One sentence in passing. A new [Said.id] is a new one. */
    val said: Said? = null,
    /** The channel one press goes back to. While another one is on its way, that is the one that is still on. */
    val previous: Card? = null,
    /** The channel somebody was at last, also when nothing came of it or something else came on since: a list opens there while a game or a film plays, or nothing. */
    val last: Card? = null,
    /** Channels that were on for a while, newest first. */
    val recents: List<Card> = emptyList(),
    /** What was on when the screen was left, where that does not come back by itself: a film after a night. [Tuner.resume] goes on with it. */
    val left: Card? = null,
    /** Nobody answers. It keeps playing what it has, and this is no reason to say anything before that runs out. */
    val away: Boolean = false,
    /** What is on, or on its way, is watched privately: it is in no history, and nothing on this box may write down what it is. */
    val private: Boolean = false,
) {
    val isLive get() = session?.live != null

    /** What is on at the moment that is watched. */
    val program: Program? get() = place.live?.let { live -> live.programs.firstOrNull { place.at >= it.s && place.at < it.e } }
}

enum class Phase {
    /** Nothing is on. */
    IDLE,

    /** Asked for, no picture yet. */
    TUNING,
    PLAYING,
    PAUSED,

    /** It would play, and what comes next has not arrived. */
    WAITING,

    /** The house cannot be reached. It is asked again and again, and what was on comes back by itself. */
    LOST,
    ENDED,

    /** Somebody else has the line: see [TunerState.question]. What was on goes on under it. */
    ASKED,

    /** See [TunerState.trouble]. */
    FAILED,
}

/** [say] are the server's words for this step. [usual] is how many milliseconds the provider mostly takes to send the first bytes here. */
data class Tuning(
    val stage: String = "line",
    val say: String = "",
    /** By [TuneClock.now]. */
    val since: Long = 0,
    val usual: Long = 0,
    /** Nobody pressed anything: it comes back by itself. */
    val again: Boolean = false,
    /** The moment an archive is on its way to, in unix seconds; [say] has it by the clock of the house. */
    val at: Long = 0,
    /** It is on already, in another picture of this screen, and only changes its player: there is nothing to wait for that anybody would have to read of. */
    val quiet: Boolean = false,
)

/** Where they are. Seconds of a film, or unix seconds on a channel. */
data class Place(
    val at: Double = 0.0,
    /** Of what has an end; 0 when that is not known. */
    val duration: Double = 0.0,
    val live: LiveInfo? = null,
    /** The newest moment of a channel, now. */
    val edge: Double = 0.0,
    /** They watch what comes in, not something from before. */
    val atEdge: Boolean = false,
    /** There is nothing newer to go to. Somebody who has gone back by ten seconds is still at the edge as far as coming back is concerned, and not here. */
    val newest: Boolean = false,
    /** Seconds ready to play. */
    val ahead: Double = 0.0,
    /** Where they are going, when that is still on its way. */
    val going: Double? = null,
    /** They wanted to go further back than this, and nobody has that part: the reel begins here, and the archive gets it in a minute or two. */
    val short: Boolean = false,
) {
    val behind get() = if (live == null) 0.0 else maxOf(0.0, edge - at)
}

/** [armed]: the option that was pressed once and says now what it would end (ConflictOption.confirm); the next press does it. */
data class Question(
    val conflict: Conflict,
    /** What was asked for. */
    val card: Card?,
    val target: Target,
    val armed: String? = null,
    /** Somebody is being asked, until then by [TuneClock.now]. */
    val askingUntil: Long? = null,
)

/** What a PIN is to be asked for. [key]: what it is typed for, as the house says it. */
data class Shut(val key: String, val say: String, val card: Card?, val target: Target)

data class Trouble(
    /** The server's code, or one of ours: "provider", "stopped", "busy", "broken", "no_picture", "gone". "locked": a channel that needs a PIN here, which is a stop like any other for the arrows. */
    val code: String,
    val say: String,
    /** What to go on with, at its moment. [Tuner.resume] does that, and so does [Tuner.play] with it. */
    val resume: Card? = null,
    /** What else can be done: [Tuner.choose] takes the id. */
    val options: List<ConflictOption> = emptyList(),
    /** What plays without the line. */
    val free: List<Card> = emptyList(),
    val armed: String? = null,
    /** With "locked": what the PIN is typed for. */
    val key: String = "",
    /** Nobody has to press anything: it is looked for again every few seconds, for as long as somebody is there. */
    val again: Boolean = false,
)

/** Digits as they are typed. [none]: no channel has that number. */
data class Typed(val digits: String, val matches: List<Card> = emptyList(), val none: Boolean = false)

data class Said(val id: Long, val say: String, val kind: String = "info")

/** Answers for the arrows: the neighbour of a channel in the list that somebody zaps through. Asked with every press, so it has to be in memory. */
fun interface Ring {
    fun beside(key: String, by: Int): Card?
}

/** A list that goes round. */
class RingOf(private val cards: List<Card>) : Ring {
    private val at = cards.withIndex().associate { (i, card) -> card.key to i }
    override fun beside(key: String, by: Int): Card? = at[key]?.let { cards[Math.floorMod(it + by, cards.size)] }
}

data class TuneSettings(
    /** "original" is for a box that plays what comes: nothing is made smaller or converted for looks. */
    val quality: String = "original",
    /** How long a channel is on before it counts as watched, so that the ones in passing leave no trace. */
    val countsAfter: Duration = 30.seconds,
    val recents: Int = 12,
    /** After how many hours without a key this screen is asked "Still watching?", 0 never. Null: as the person has it (Prefs.stillHours). */
    val still: Int? = null,
    /** The same in minutes, 15 or 30: it counts before [still]. */
    val stillMinutes: Int? = null,
    /** Somebody watches privately here, as the house has it (Boot.screen.private). */
    val private: Boolean = false,
)
