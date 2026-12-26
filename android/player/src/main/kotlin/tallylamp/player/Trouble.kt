package tallylamp.player

/** What went wrong, in a word the outside can act on. [detail] is for the panel with the facts, not for people. */
data class Trouble(val kind: Kind, val status: Int = 0, val detail: String = "") {
    enum class Kind {
        /** The session is over (410): play it again if somebody still wants it. */
        OVER,

        /** A piece is no longer kept (404): begin where the window begins now. */
        PIECE_GONE,

        /** The thing itself is not there (404). */
        NOT_THERE,

        /** The server said "not yet" (503) for longer than makes sense. */
        NOT_READY,

        /** Nobody answered. */
        NO_ANSWER,

        /** 401 or 403. */
        REFUSED,

        /** Any other bad answer. */
        SERVER,

        /** It came, and it is no video anybody can read. */
        BAD_MEDIA,

        /** No decoder here takes this picture, or the one that did gave up. */
        CANT_SHOW,
        CANT_HEAR,

        /** The sound could not be put out: the receiver went away. */
        SOUND_OUT,

        /** The picture stands though everything says that it runs. */
        FROZEN,

        /** Nothing new was written to the playlist for longer than makes sense. */
        STUCK,
        OTHER,
    }
}

/** One failed request, without anything of Android or of the player library in it. */
data class Miss(
    val status: Int = 0,
    /** What it was for. */
    val piece: Boolean = false,
    /** It came and could not be read. */
    val garbled: Boolean = false,
    /** What Retry-After said, in milliseconds; -1 without. */
    val againMs: Long = -1,
    /** How often this one has failed, this time included. */
    val tries: Int = 1,
    /** Since it failed for the first time. */
    val forMs: Long = 0,
)

/**
 * How long to go on asking. The server holds requests itself and says 503 when it has nothing yet, so
 * the player has no reason to give up before the server does: a lost source is tried for 45 s there, and
 * a film can wait minutes for the line.
 */
class Patience(private val live: Boolean) {

    /** Milliseconds until the next try, or null for giving up. */
    fun next(m: Miss): Long? {
        val within = when {
            m.garbled -> if (m.tries <= 2) Long.MAX_VALUE else return null // cut off on the way, perhaps
            m.status == 503 -> if (live) 90_000 else 10 * 60_000
            m.status == 0 || m.status == 408 || m.status == 429 -> 60_000 // the network, or a server that is starting again
            m.status >= 500 -> 20_000
            else -> return null // 410, 404 and all else that will be no different in a second
        }
        if (m.forMs >= within) return null
        if (m.againMs >= 0) return m.againMs.coerceIn(250, 5000)
        return (250L shl (m.tries - 1).coerceIn(0, 4)).coerceAtMost(if (m.status == 503) 2000 else 4000)
    }

    fun trouble(m: Miss, detail: String = ""): Trouble = Trouble(
        when {
            m.garbled -> Trouble.Kind.BAD_MEDIA
            m.status == 410 -> Trouble.Kind.OVER
            m.status == 404 -> if (m.piece) Trouble.Kind.PIECE_GONE else Trouble.Kind.NOT_THERE
            m.status == 401 || m.status == 403 -> Trouble.Kind.REFUSED
            m.status == 503 -> Trouble.Kind.NOT_READY
            m.status == 0 -> Trouble.Kind.NO_ANSWER
            else -> Trouble.Kind.SERVER
        },
        m.status, detail,
    )
}

/** What the player does about a trouble before it bothers anybody with it. */
enum class Repair {
    /** Open the same thing again at the same place. */
    HERE,

    /** The same, where the window begins now: the place is gone. */
    AT_START,
    NONE,
}

/**
 * A chip that lost its state, or a receiver that went away for a moment, is cured by opening the same thing
 * again. A second time within the minute it is not, and then somebody else has to decide.
 */
class Repairs(private val now: () -> Long) {
    private var last = Long.MIN_VALUE
    var count = 0
        private set

    fun of(kind: Trouble.Kind, leftWindow: Boolean = false): Repair {
        val again = last != Long.MIN_VALUE && now() - last < 60_000
        val what = when {
            again -> Repair.NONE
            leftWindow -> Repair.AT_START
            else -> when (kind) {
                Trouble.Kind.CANT_SHOW, Trouble.Kind.CANT_HEAR, Trouble.Kind.SOUND_OUT,
                Trouble.Kind.FROZEN, Trouble.Kind.STUCK,
                -> Repair.HERE
                else -> Repair.NONE
            }
        }
        if (what != Repair.NONE) {
            last = now()
            count++
        }
        return what
    }

    fun reset() {
        last = Long.MIN_VALUE
        count = 0
    }
}

/** Notices a picture that stands while the sound goes on, which the player library does not. */
class Stillness(private val limitMs: Long = 10_000) {
    private var frames = -1
    private var since = 0L

    /** [moving] is whether pictures are due at all: playing, not waiting, and there is a picture. */
    fun look(now: Long, moving: Boolean, shown: Int): Boolean {
        if (!moving || shown != frames) {
            frames = shown
            since = now
            return false
        }
        return now - since >= limitMs
    }

    fun reset() {
        frames = -1
    }
}
