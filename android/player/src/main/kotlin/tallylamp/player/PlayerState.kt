package tallylamp.player

/** Everything the outside can know about the player, all of it from the same moment. */
data class PlayerState(
    /** Which [Play] this is about: its tag. Empty when nothing was asked for. */
    val tag: String = "",
    val phase: Phase = Phase.IDLE,
    /** What is on the screen is still the last thing, while this one is opening. */
    val old: Boolean = false,
    /** Somebody wants it to run. It may be waiting for all that. */
    val wanted: Boolean = false,
    val unit: PlaceUnit = PlaceUnit.SECOND,
    /**
     * Where it is, in [unit]. -1 when that is not known yet, which is only so before a [Play] has shown what is in it: while the same one is
     * opened again, and when it fails, this is the last place that was known. Never to be told on as a place.
     */
    val at: Double = -1.0,
    /** The first and the last place that can be played without asking the server for another session. */
    val from: Double = 0.0,
    val until: Double = 0.0,
    /** Seconds that are here and not played yet. */
    val ahead: Double = 0.0,
    val speed: Float = 1f,
    val picture: Picture = Picture(),
    val sound: Sound = Sound(),
    val tracks: List<Track> = emptyList(),
    val screen: ScreenMode? = null,
    /** The screen is taking over another rate: it may be dark, and the sound waits. */
    val switching: Boolean = false,
    /** It was sent somewhere and is not there yet. */
    val seeking: Boolean = false,
    /** Why it stopped, with [Phase.FAILED]; or what it is still trying to get past. */
    val trouble: Trouble? = null,
    /** How long the last start took, step by step. */
    val times: Times = Times(),
    /** How often it helped itself since this began: a decoder that died, a picture that froze. */
    val repairs: Int = 0,
) {
    /** Seconds behind the newest picture of a channel. */
    val behind: Double get() = if (at < 0) 0.0 else (until - at).coerceAtLeast(0.0)
}

enum class Phase {
    IDLE,

    /** From the press to the first picture. */
    OPENING,
    PLAYING,

    /** It stands. When it is [PlayerState.wanted] all the same, another app has the sound for a moment, and it goes on by itself. */
    PAUSED,

    /** It ran dry and waits for more. */
    WAITING,
    ENDED,
    FAILED,
}

enum class PlaceUnit { SECOND, UNIX }

data class Picture(
    val width: Int = 0,
    val height: Int = 0,
    /** Width by height as it is meant to be seen, which for old channels is not that of the dots. */
    val ratio: Float = 0f,
    val fps: Double = 0.0,
    val range: Range = Range.SDR,
    /** "avc", "hevc", "mpeg2" and so on. */
    val codec: String = "",
    val decoder: String = "",
    val inHardware: Boolean = true,
    /** How many decoders were started since the app came to the front. A channel of the same kind takes over the one there is. */
    val starts: Int = 0,
    val shown: Int = 0,
    val dropped: Int = 0,
    /** Of everything together where picture and sound come in one piece. */
    val kbps: Int = 0,
)

enum class Range { SDR, HDR10, HLG, DOLBY_VISION }

data class Sound(
    /** What comes in: "ac3", "aac", "mp2" and so on. Empty when there is none or none can be heard. */
    val codec: String = "",
    val channels: Int = 0,
    val hz: Int = 0,
    val lang: String = "",
    /** The receiver gets it as it came. */
    val passed: Boolean = false,
    val decoder: String = "",
    /** Something is there that this box can neither unpack nor pass on. */
    val unheard: Boolean = false,
)

data class Track(
    val id: String,
    val kind: Kind,
    val lang: String = "",
    val name: String = "",
    val codec: String = "",
    val channels: Int = 0,
    val height: Int = 0,
    val forced: Boolean = false,
    /** For people who cannot hear, or who cannot see. */
    val described: Boolean = false,
    /** The file calls it the one to begin with. */
    val first: Boolean = false,
    val chosen: Boolean = false,
    /** False: this box can do nothing with it. It is listed all the same, so that nobody looks for it. */
    val playable: Boolean = true,
    /** Captions that are announced but have not said anything yet. */
    val silent: Boolean = false,
    /** It lies beside the picture ([Beside]) and is not in it. */
    val beside: Boolean = false,
) {
    enum class Kind {
        PICTURE, SOUND, SUBTITLES,

        /** Subtitles that are pictures: their size is not ours to choose. */
        SUBTITLE_PICTURES,
        CAPTIONS,
    }
}

data class ScreenMode(val id: Int, val width: Int, val height: Int, val hz: Float)

/** Milliseconds since the press; -1 for what has not happened, or was not needed. */
data class Times(val playlist: Long = -1, val segment: Long = -1, val handed: Long = -1, val picture: Long = -1, val sound: Long = -1)
