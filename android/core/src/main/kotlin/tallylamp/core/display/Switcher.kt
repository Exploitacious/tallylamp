package tallylamp.core.display

/** When the screen is matched to what plays. */
enum class Matching(val id: String) { OFF("off"), FILMS("films"), ALWAYS("always") }

/** What plays: live channels are surfed through, a film was chosen. */
enum class Content { CHANNEL, FILM }

data class MatchSettings(
    val matching: Matching = Matching.FILMS,
    /** Change the size too, not only the rate. */
    val resolution: Boolean = false,
    /** Switch only for video at 50 or 60 (25 and 30 included): leave film rates to the screen. */
    val only50And60: Boolean = false,
    /** How long a channel has to stay on before the screen follows it. */
    val settleMillis: Long = 1_500,
)

/**
 * Decides when the screen changes its mode. A film is matched at once; a channel after it has been on for
 * [MatchSettings.settleMillis], so that surfing shows no black screen. What is not matched gets the home
 * mode back, the one the screen ran before anything here touched it.
 *
 * The app tells it what happens ([tuned], [format], [stopped]), calls [due] then and again at [deadline],
 * and sets the mode [due] returns. Times are milliseconds of one steady clock. One thread.
 */
class ModeSwitcher(
    private val modes: List<DisplayMode>,
    home: DisplayMode,
    settings: MatchSettings = MatchSettings(),
) {
    var settings = settings
        private set

    /** What the screen runs with nothing asked of it. */
    var home = home
        private set

    /** The mode the screen runs, or was last asked to. */
    var current = home
        private set

    private var item: String? = null
    private var content = Content.CHANNEL
    private var since = 0L
    private var video: VideoFormat? = null
    private var due: Long? = null

    /** A channel or a film starts. The same one told again, as after a retry, changes nothing. */
    fun tuned(item: String, content: Content, at: Long) {
        if (item == this.item && content == this.content) return
        this.item = item
        this.content = content
        since = at
        video = null
        due = waitFrom(at)
    }

    /** The player read the video's format, or it changed. */
    fun format(video: VideoFormat, at: Long) {
        if (item == null || video == this.video) return
        this.video = video
        due = waitFrom(at)
    }

    /** The person changed how the screen is matched: it takes effect on what plays now. */
    fun change(settings: MatchSettings, at: Long) {
        this.settings = settings
        due = if (item == null) at else waitFrom(at)
    }

    /** Nothing plays anymore. */
    fun stopped(at: Long) {
        item = null
        video = null
        due = at
    }

    private fun waitFrom(at: Long): Long =
        if (content == Content.FILM) at else maxOf(at, since + settings.settleMillis)

    fun deadline(): Long? = due

    /** The mode to set now, or null. Each change is said once. */
    fun due(at: Long): DisplayMode? {
        val from = due ?: return null
        if (at < from) return null
        due = null
        val next = target()
        if (next == current) return null
        current = next
        return next
    }

    /**
     * The screen says what it runs. It never changes home: the report of an earlier switch can arrive after
     * the film that asked for it has stopped.
     */
    fun shown(mode: DisplayMode) {
        current = mode
    }

    /** The person gave the screen another mode in the system settings: that is home now. */
    fun homeIs(mode: DisplayMode) {
        home = mode
    }

    private fun target(): DisplayMode {
        if (item == null) return home
        val matched = when (settings.matching) {
            Matching.OFF -> false
            Matching.FILMS -> content == Content.FILM
            Matching.ALWAYS -> true
        }
        if (!matched) return home
        // Not read yet: stay as it is rather than go home and switch again in a moment.
        val video = video ?: return current
        val rate = rateOf(video)
        if (settings.only50And60 && rate > 0f && rate < 24.5f) return home
        return modeFor(modes, current, home, video, settings.resolution)
    }
}
