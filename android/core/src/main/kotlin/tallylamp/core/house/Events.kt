package tallylamp.core.house

import java.io.IOException
import kotlin.random.Random
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.channels.ChannelResult
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.produceIn
import kotlinx.coroutines.selects.onTimeout
import kotlinx.coroutines.selects.select
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import tallylamp.core.wire.Catalog
import tallylamp.core.wire.Changed
import tallylamp.core.wire.Command
import tallylamp.core.wire.Gone
import tallylamp.core.wire.Hello
import tallylamp.core.wire.Line
import tallylamp.core.wire.Notice
import tallylamp.core.wire.Prompt
import tallylamp.core.wire.Screen
import tallylamp.core.wire.Stage
import tallylamp.core.wire.Stopped

/** What the house tells this screen without being asked: GET /api/stream (the list is in internal/api/types.go). */
sealed interface HouseEvent {
    /** The connection is there. [again]: after a break, so whatever is on screen is worth asking for again. */
    data class Greeting(val hello: Hello, val again: Boolean) : HouseEvent
    data class LineIs(val line: Line) : HouseEvent
    data class ScreensAre(val screens: List<Screen>) : HouseEvent
    /** A step of this screen's tune. */
    data class Staged(val stage: Stage) : HouseEvent
    data class Asks(val prompt: Prompt) : HouseEvent
    /** Answered elsewhere, or no longer needed. */
    data class Unasks(val prompt: String) : HouseEvent
    data class Says(val notice: Notice) : HouseEvent
    /** This screen's session was ended by somebody or something. */
    data class Ended(val stopped: Stopped) : HouseEvent
    data class CatalogIs(val catalog: Catalog) : HouseEvent
    /** Details of a film or a show arrived. */
    data class TitleCame(val key: String) : HouseEvent
    /** Something this person keeps was changed on another screen. */
    data class Changes(val changed: Changed) : HouseEvent
    /** Somebody drives this screen from a phone. */
    data class Told(val command: Command) : HouseEvent
    /** From a newer server, or [why] it could not be read. Nothing to do about it. */
    data class Unknown(val name: String, val why: String? = null) : HouseEvent
}

/** One connection to the stream after another: the lines as they come. Ends with an IOException when it breaks. */
fun interface EventWire {
    fun lines(last: String?): Flow<String>
}

/** The house answers, and does not let this screen in: it was signed out, for one. */
class NotLetIn(val why: Failed) : IOException(why.code)

/** How the connection is doing. A screen says nothing about it before [tries] is 2: one hiccup is not worth a word. */
data class Link(val up: Boolean = false, val tries: Int = 0, val refused: Failed? = null)

/**
 * The event stream of this screen: one connection, always trying. It backs off while the house is away, notices a connection
 * that died without saying so, asks for what it missed, and is back at once when the network is.
 *
 * Collect [events] first, then [run] it for as long as the app is on the screen. What was missed in between is asked for by the
 * number of the last event, so one object lives as long as the sign-in does.
 */
class EventLink(private val wire: EventWire, private val random: Random = Random.Default) {
    private val told = MutableSharedFlow<HouseEvent>(extraBufferCapacity = 64)
    private val state = MutableStateFlow(Link())
    private val kick = Channel<Unit>(Channel.CONFLATED)
    private var last: String? = null
    private var lost = false

    val events: SharedFlow<HouseEvent> = told.asSharedFlow()
    val link: StateFlow<Link> = state.asStateFlow()

    /** The box is on a network again: no reason to wait for the next try. */
    fun networkBack() {
        kick.trySend(Unit)
    }

    /** Runs until it is cancelled. */
    suspend fun run(): Nothing = try {
        keepTrying()
    } finally {
        lost = lost || state.value.up // what is told from here on is missed
        state.value = Link()
    }

    private suspend fun keepTrying(): Nothing {
        var wait = FIRST_TRY
        while (true) {
            var refused: Failed? = null
            try {
                listen { wait = FIRST_TRY }
            } catch (e: NotLetIn) {
                refused = e.why
            } catch (_: IOException) {
                // It broke. That is what the next round is for, and [link] says it.
            }
            lost = true
            state.value = Link(up = false, tries = state.value.tries + 1, refused = refused)
            val back = withTimeoutOrNull(wait * (0.7 + random.nextDouble() * 0.6)) { kick.receive() }
            wait = if (back != null) FIRST_TRY else minOf(wait * 2, LAST_TRY)
        }
    }

    @OptIn(ExperimentalCoroutinesApi::class) // the timeout inside select
    private suspend fun listen(greeted: () -> Unit) = coroutineScope {
        val lines = wire.lines(last).produceIn(this)
        val frame = Frame()
        var patience = SILENCE
        try {
            while (true) {
                val next = select<ChannelResult<String>?> {
                    lines.onReceiveCatching { it }
                    // After a change of networks a connection may be dead and not know it. A ping comes every 20 s.
                    kick.onReceive { patience = PING; null }
                    onTimeout(patience) { throw IOException("nothing came for $patience") }
                } ?: continue
                patience = SILENCE
                val line = next.getOrNull() ?: throw next.exceptionOrNull() ?: IOException("the server closed the stream")
                if (!frame.take(line)) continue
                frame.id?.let { last = it }
                val event = frame.name?.let { read(it, frame.data) }
                frame.clear()
                if (event is HouseEvent.Greeting) {
                    lost = false
                    greeted()
                    state.value = Link(up = true)
                }
                if (event != null) told.emit(event)
            }
        } finally {
            lines.cancel()
        }
    }

    private fun read(name: String, data: String): HouseEvent? = when (name) {
        "ping" -> null
        "hello" -> parsed(name, Hello.serializer(), data) { HouseEvent.Greeting(it, again = lost) }
        "line" -> parsed(name, Line.serializer(), data) { HouseEvent.LineIs(it) }
        "screens" -> parsed(name, ListSerializer(Screen.serializer()), data) { HouseEvent.ScreensAre(it) }
        "stage" -> parsed(name, Stage.serializer(), data) { HouseEvent.Staged(it) }
        "prompt" -> parsed(name, Prompt.serializer(), data) { HouseEvent.Asks(it) }
        "unprompt" -> parsed(name, Gone.serializer(), data) { HouseEvent.Unasks(it.id) }
        "notice" -> parsed(name, Notice.serializer(), data) { HouseEvent.Says(it) }
        "stopped" -> parsed(name, Stopped.serializer(), data) { HouseEvent.Ended(it) }
        "catalog" -> parsed(name, Catalog.serializer(), data) { HouseEvent.CatalogIs(it) }
        "title" -> parsed(name, TitleArrived.serializer(), data) { HouseEvent.TitleCame(it.key) }
        "changed" -> parsed(name, Changed.serializer(), data) { HouseEvent.Changes(it) }
        "command" -> parsed(name, Command.serializer(), data) { HouseEvent.Told(it) }
        else -> HouseEvent.Unknown(name)
    }

    private fun <T> parsed(name: String, type: DeserializationStrategy<T>, data: String, event: (T) -> HouseEvent): HouseEvent =
        try {
            event(WireJson.decodeFromString(type, data))
        } catch (e: SerializationException) {
            HouseEvent.Unknown(name, e.message ?: "unreadable")
        }

    /** One event as it comes, line by line (the format of server-sent events). */
    private class Frame {
        var name: String? = null
        var id: String? = null
        private val text = StringBuilder()
        val data get() = text.toString().removeSuffix("\n")

        /** True when the event is complete: an empty line ends it. One with only a number has no name and tells nothing else. */
        fun take(line: String): Boolean {
            if (line.isEmpty()) return true
            val value = line.substringAfter(':', "").removePrefix(" ")
            when (line.substringBefore(':')) {
                "event" -> name = value
                "data" -> text.append(value).append('\n')
                "id" -> id = value
            }
            return false
        }

        fun clear() {
            name = null
            id = null
            text.clear()
        }
    }

    companion object {
        val FIRST_TRY = 500.milliseconds
        val LAST_TRY = 15.seconds

        /** The server says something every 20 s. After this long without a word the connection is dead. */
        val SILENCE = 45.seconds
        private val PING = 22.seconds
    }
}
