package tallylamp.core.tune

import kotlin.time.Duration
import tallylamp.core.house.Answer
import tallylamp.core.house.PlayAnswer
import tallylamp.core.wire.Beat
import tallylamp.core.wire.BeatReply
import tallylamp.core.wire.Card
import tallylamp.core.wire.Line
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.SeekRequest

/** What the [Tuner] asks of the server. [tallylamp.core.house.HouseClient] is the real one. */
interface TuneHouse {
    /**
     * Cancelling it is how a newer press takes back an older one. A session that the server had opened by then is ended by
     * whoever implements this: the tuner never hears its name.
     */
    suspend fun play(request: PlayRequest, deadline: Duration): PlayAnswer

    /** A moment that is not in the list the player has. The same is true of cancelling it. */
    suspend fun seek(session: String, request: SeekRequest, deadline: Duration): PlayAnswer
    suspend fun beat(session: String, beat: Beat): Answer<BeatReply>
    suspend fun end(session: String, last: Beat?): Answer<Unit>
    suspend fun line(): Answer<Line>

    /** What time it is there, in unix seconds. */
    suspend fun now(): Answer<Long>
    suspend fun numbers(digits: String): Answer<List<Card>>
    suspend fun reply(prompt: String, option: String): Answer<Unit>
}
