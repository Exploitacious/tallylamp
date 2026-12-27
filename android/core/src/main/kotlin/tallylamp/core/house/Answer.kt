package tallylamp.core.house

import kotlin.time.Duration
import kotlinx.serialization.Serializable
import tallylamp.core.wire.Conflict
import tallylamp.core.wire.Session

/**
 * What came of a question to the server. A refusal is an answer like any other and no exception: whoever asks says in one
 * `when` what the screen does about each. Only being cancelled is thrown.
 */
sealed interface Answer<out T>

/** [same] says that nothing has changed since this was last asked, so a screen that shows it has nothing to draw. */
data class Good<out T>(val value: T, val same: Boolean = false) : Answer<T>

/** It did not work. [code] is stable and for the app, [say] is a sentence that a person can act on: show it as it is. */
sealed interface Failed : Answer<Nothing> {
    val code: String
    val say: String

    /** The server said no. [retryAfter] is when it wants to be asked again, where it says so. */
    data class Refused(
        val status: Int,
        override val code: String,
        override val say: String,
        val retryAfter: Duration? = null,
        /** With [LOCKED]: what a PIN is to be typed for. */
        val key: String = "",
    ) : Failed {
        /** Nobody is signed in on this screen any more: only pairing again helps. */
        val signedOut get() = status == 401
    }

    /** Nobody answered, or not in time. It is worth trying again, and the last known answer is still good. */
    data class Unreachable(override val code: String, override val say: String) : Failed {
        val late get() = code == LATE
    }

    /** Something answered that was not Tallylamp, or a Tallylamp that this app cannot follow any more. */
    data class Garbled(val status: Int, override val code: String, override val say: String) : Failed

    companion object {
        const val GONE = "unreachable"
        const val LATE = "deadline"

        /** The house locked it, and a grown-up's PIN opens it here ([Refused.key]). */
        const val LOCKED = "locked"

        /** What grown-ups change about the house waits for a PIN on this screen. */
        const val SETTINGS_LOCKED = "settings_locked"

        /** Nobody is let in here before a PIN was given. */
        const val APP_LOCKED = "app_locked"

        /** Whoever was asked for a PIN thought better of it. There is nothing to say about that. */
        const val LEFT = "left"
    }
}

fun <T> Answer<T>.orNull(): T? = (this as? Good)?.value

inline fun <T, R> Answer<T>.map(change: (T) -> R): Answer<R> = when (this) {
    is Good -> Good(change(value), same)
    is Failed -> this
}

/** What came of pressing play. That somebody else has the line is a question to the person, with its words and its choices. */
sealed interface PlayAnswer {
    data class Playing(val session: Session) : PlayAnswer
    data class Asked(val conflict: Conflict) : PlayAnswer
    data class Not(val why: Failed) : PlayAnswer
}

/** The event `title`: what the engine tells about a film or a show has arrived, ask for its page again. */
@Serializable
data class TitleArrived(val key: String)
