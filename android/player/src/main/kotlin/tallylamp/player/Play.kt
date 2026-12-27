package tallylamp.player

/** What to play. It holds what the player needs to know before the first byte is here. */
data class Play(
    val url: String,
    val form: Form,
    /** A channel, or a stretch of its past: positions are moments (unix seconds), not seconds from the start. */
    val live: Boolean = false,
    val start: Start = Start.AsSent,
    val facts: Facts = Facts(),
    /** Subtitles that lie beside the picture, each at an address of its own. They can change while it plays ([TvPlayer.lay]). */
    val beside: List<Beside> = emptyList(),
    val wishes: Wishes = Wishes(),
    /** A channel that was on already when it was asked for: there is enough of it, however slowly its sender had begun, and its first picture waits for nothing ([Beginning]). */
    val stocked: Boolean = false,
    /** What the box tells others that is on: the media session shows it. */
    val title: String = "",
    val under: String = "",
    val art: String? = null,
    /** The owner's name for this, the session's id. It comes back in every [PlayerState] about it. */
    val tag: String = url,
)

enum class Form { HLS, FILE }

sealed interface Start {
    /** Where the playlist says, or at the beginning of a file. */
    data object AsSent : Start

    /** So many seconds from the beginning of a film. */
    data class Second(val at: Double) : Start

    /** A moment that is in the playlist of a channel, in unix seconds. */
    data class Moment(val at: Double) : Start

    /** So many seconds behind the newest picture. */
    data class Behind(val seconds: Double) : Start
}

/** What the server measured of the picture. The player goes by it only where it has not seen for itself yet. */
data class Facts(
    val width: Int = 0,
    val height: Int = 0,
    /** Pictures a second, as measured: 23.976, 50, 59.94. For an interlaced picture whole pictures, two fields each. */
    val fps: Double = 0.0,
    val interlaced: Boolean = false,
) {
    /** How often the screen should change to show this evenly. Every field of an interlaced picture is a moment of its own. */
    val rate: Double get() = if (interlaced) fps * 2 else fps
}

data class Beside(
    val url: String,
    val lang: String = "",
    val name: String = "",
    val mime: String = "text/vtt",
    val forced: Boolean = false,
    /** For people who do not hear the picture. */
    val hearing: Boolean = false,
    /** What it is known by when its words or its timing change; its address without one. */
    val id: String = "",
    /** Another one means that what is at the address has changed, and is to be read again. */
    val mark: String = "",
)

/** Which sound and which words somebody wants, by language. Languages in any spelling: "en", "eng", "en-US". */
data class Wishes(
    /** Languages of sound, best first. Empty: what the file calls its own. */
    val sound: List<String> = emptyList(),
    /** No more than two channels, for somebody with two loudspeakers. */
    val stereo: Boolean = false,
    /** Sound with a voice that says what is seen. */
    val described: Boolean = false,
    val words: Words = Words.Off,
    /** Captions of a channel are shown whenever there are any, whatever [words] says of subtitles. */
    val captions: Boolean = false,
)

sealed interface Words {
    /** None, but for the few lines a film has translated for everybody. */
    data object Off : Words

    /** The first of these languages there is; with [foreign] only when the sound is in none of [knows]. */
    data class In(val langs: List<String>, val foreign: Boolean = false, val knows: List<String> = langs) : Words
}

/** How the player behaves. All of it can change while something plays. */
data class Settings(
    val between: Between = Between.PLAY_ON,
    val sound: SoundOut = SoundOut.PASS,
    /** Sound later (plus) or earlier (minus) than the picture. It works for passed-through sound as well. */
    val soundOffsetMs: Int = 0,
    /** Louder or quieter, in decibels. Not for passed-through sound, which nobody here can change. */
    val gainDb: Float = 0f,
    val shape: Shape = Shape.FIT,
    /** How much larger than the frame [Shape.ZOOM] makes the picture. */
    val zoom: Float = 1.15f,
    val look: WordLook = WordLook(),
    /** Subtitles later (plus) or earlier (minus). */
    val wordsOffsetMs: Int = 0,
    val matching: Matching = Matching(),
    /** Try the box's own programs before its chips: for the one channel the chip stumbles over. */
    val softwareFirst: Boolean = false,
    /** How much is kept ready, and how much has to be there before it goes on after it ran dry. */
    val ready: Ready = Ready.NORMAL,
)

/** For a box with little memory, and for a network that stutters. */
enum class Ready(internal val memory: Double, internal val afterDry: Double) { LITTLE(0.5, 1.0), NORMAL(1.0, 1.0), MUCH(1.75, 2.5) }

/** What is seen and heard between two channels. Never black, unless somebody wants it. */
enum class Between {
    /** The old one goes on from what is in memory until the new one is ready. */
    PLAY_ON,

    /** Its last picture stands, and it is quiet at once. */
    HOLD,
    BLACK,
}

enum class SoundOut {
    /** Dolby and DTS go to the receiver untouched when it says that it takes them. */
    PASS,

    /** Always unpacked here, as many channels as there are. */
    UNPACK,

    /** Unpacked and mixed to two channels, with the voices as loud as the sides. */
    STEREO,
}

enum class Shape {
    /** All of the picture, as large as it fits. */
    FIT,

    /** No bars: what does not fit is cut off. */
    FILL,

    /** A little larger than [FIT]. */
    ZOOM,

    /** No bars and nothing cut off: the picture is pulled out of shape. */
    STRETCH,

    /** One dot of the picture is one dot of the screen. */
    ONE_TO_ONE,
}

/** How words look, as a person's settings have it (Prefs.subtitleSize and subtitleBack). */
data class WordLook(val percent: Int = 100, val back: Back = Back.BOX) {
    enum class Back { BOX, SOLID, NONE }
}

/** When the screen takes over the picture's own rate. */
data class Matching(
    val films: Boolean = false,
    val live: Boolean = false,
    /** How long a channel must stay on before the screen follows it: surfing never turns the screen dark. */
    val liveAfterMs: Long = 1500,
    /** A receiver loses the sound a few times in the first moments after a switch, so it waits this much longer. */
    val settleMs: Long = 2000,
)
