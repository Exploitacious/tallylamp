package tallylamp.core.settings

import tallylamp.core.settings.Kind.Number
import tallylamp.core.settings.Kind.One
import tallylamp.core.settings.Kind.Switch

private val inSeconds = { n: Int -> if (n == 0) "Never" else if (n % 60 == 0) minutes(n / 60) else if (n == 1) "1 second" else "$n seconds" }
private fun minutes(n: Int) = if (n % 60 == 0 && n > 0) if (n == 60) "1 hour" else "${n / 60} hours" else if (n == 1) "1 minute" else "$n minutes"
private val percent = { n: Int -> "$n %" }
private val signed = { n: Int, unit: String -> if (n > 0) "+$n $unit" else "$n $unit" }

/** One part of the settings page. */
abstract class Part(val group: Group) {
    private val list = mutableListOf<Setting<*>>()
    val all: List<Setting<*>> get() = list

    protected fun <T : Any> add(id: String, label: String, default: T, kind: Kind<T>, about: String = "", apart: Apart = Apart.NOTHING) =
        Setting(id, group, label, default, kind, about, apart).also { list += it }
}

/**
 * Everything that can be chosen for a screen, once: the words, the choices and what holds until somebody chooses. The order is that of the page. What a person takes
 * along to every screen (languages, subtitles, skipping) is in [Person], and what belongs to the household is the server's (House).
 */
object All {
    object ThisTv : Part(Group.THIS_TV) {
        val opens = add("start.opens", "The app opens", Opens.HOME, One(Opens.entries))
        val channel = add("start.channel", "That channel", "", Kind.Text, "Hold OK on a channel and choose Start with this channel.")
        val asLeft = add("start.as-left-minutes", "As it was, when back within", 5, Number(listOf(0, 5, 15, 30, 60)) { if (it == 0) "Never" else minutes(it) })
        val resume = add("start.resume", "Go on with a movie that was left", true, Switch, "When a movie or a recording was on last. It waits for a press.")
        val boot = add("start.boot", "Open when the box starts", false, Switch, "The box has to allow the app to come to the front.")
        val wake = add("start.wake", "Open when the box wakes up", false, Switch, "Not needed when the app was open as it went to sleep: then it still is.")
        val twice = add("leave.twice", "Leave with a second press of Back", true, Switch)
        val corner = add("leave.corner", "Home keeps the picture in a corner", false, Switch, "Otherwise the picture stops and others can watch.")
        // 15 and 30 are minutes, and the others hours: nobody asks after fifteen of those.
        val still = add("still.hours", "Ask whether anybody still watches", -1, Number(listOf(-1, 0, 15, 30, 1, 2, 3, 4, 5, 6, 7, 8)) {
            when (it) {
                -1 -> "As the person has it"
                0 -> "Never"
                15, 30 -> "After ${minutes(it)}"
                else -> "After ${minutes(it * 60)}"
            }
        })
        val sides = add("margin.sides", "Margin at the sides", 0, Number((0..8).toList(), percent), "For a television that cuts off the edges.")
        val ends = add("margin.ends", "Margin at the top and bottom", 0, Number((0..8).toList(), percent))
        val watchNext = add("launcher.watch-next", "Watch Next on the box's home screen", true, Switch, "Movies, shows and recordings you are in the middle of, among those of other apps.")
        val row = add("launcher.row", "A Tallylamp row there", true, Switch, "What is on for you now, what was recorded, and what you may like.")
        val updates = add("update.look", "Say when there is a new version", true, Switch, "It comes from the house and is put in with one press.")
        val hints = add("hints", "Hints on what a key can do", true, Switch, "Each is shown three times and then never again.")
    }

    object Picture : Part(Group.PICTURE) {
        val shape = add("picture.shape", "Shape", PictureShape.FIT, One(PictureShape.entries), apart = Apart.PLAYING)
        val zoom = add("picture.zoom", "How much larger", 115, Number((105..150 step 5).toList(), percent), apart = Apart.PLAYING)
        val quality = add("picture.quality", "Picture from the house", HouseQuality.ORIGINAL, One(HouseQuality.entries))
        val matchFilms = add("match.films", "Match the frame rate of movies", true, Switch, "Auto frame rate: the television changes to 24, 50 or 60 Hz with what plays. It is dark for a moment.")
        val matchLive = add("match.live", "Match the frame rate of channels", false, Switch, "Auto frame rate for live TV. The television is dark for a moment, once somebody has stayed on a channel.")
        val matchAfter = add("match.after", "Match a channel after", 1500, Number(listOf(0, 500, 1000, 1500, 2000, 3000, 5000)) { if (it % 1000 == 0) "${it / 1000} s" else "${it / 1000}.${it % 1000 / 100} s" })
        val matchSize = add("match.size", "Match the resolution too", false, Switch, "Then the television makes a small picture large, and not this box.")
        val matchOnly = add("match.only-50-60", "Only between 50 and 60 Hz", false, Switch)
        val between = add("picture.between", "Between two channels", BetweenChannels.PLAY_ON, One(BetweenChannels.entries))
        val soundWay = add("sound.way", "Sound output", SoundWay.PASS, One(SoundWay.entries), "Passthrough: what the receiver takes is passed on as it comes. It cannot be shifted in loudness or speed.")
        val soundDelay = add("sound.delay", "Audio delay", 0, Number((-2000..2000 step 50).toList()) { signed(it, "ms") }, "Sound later or earlier than the picture.", apart = Apart.PLAYING)
        val gain = add("sound.gain", "Louder or quieter", 0, Number((-12..12).toList()) { signed(it, "dB") }, "For a channel that is louder than the others.", Apart.PLAYING)
        val described = add("sound.described", "Audio description", false, Switch, "A voice says what is seen, where a channel or a movie has it.")
        val captions = add("words.captions", "Always show captions", false, Switch)
        val wordsDelay = add("words.delay", "Subtitle delay", 0, Number((-10_000..10_000 step 250).toList()) { signed(it, "ms") }, "Subtitles later or earlier.", apart = Apart.PLAYING)
        val memory = add("picture.memory", "Buffer", Memory.NORMAL, One(Memory.entries), "How much is kept ready. A large one carries over a short break and takes a moment longer to begin.")
        val software = add("picture.software", "Software decoder", false, Switch, "The picture is made without the video chip of this box. For the one channel the chip stumbles over.", Apart.CHANNEL)
        val elsewhere = add("play.elsewhere", "Play in another app", Elsewhere.NEVER, One(Elsewhere.entries), "An external player, such as VLC. Your place, the next episode and the questions of the house stay behind here.", apart = Apart.GROUP)
        val elsewhereApp = add("play.elsewhere-app", "That app", "", Kind.Text)
        val besideSound = add("beside.sound", "Sound of several pictures", SoundGoes.WITH_RING, One(SoundGoes.entries), "Of all the pictures on the screen one is heard.")
        val besideAt = add("beside.corner", "The small picture stands", Corner.TOP_RIGHT, One(listOf(Corner.TOP_LEFT, Corner.TOP_RIGHT, Corner.BOTTOM_LEFT, Corner.BOTTOM_RIGHT)), "Hold OK, then Corner picture. While it has the ring the arrows move it.")
        val besideLarge = add("beside.large", "The small picture is larger", false, Switch)
        val besideLast = add("beside.last", "The last pictures", emptyList(), Kind.Keys)
    }

    object Remote : Part(Group.REMOTE) {
        val upIsNext = add("zap.up-is-next", "Up is the next channel", true, Switch, "Otherwise it is the one before.")
        val hold = add("key.hold", "Held means longer than", 500, Number(listOf(300, 400, 500, 700, 900)) { "$it ms" })
        val barBack = add("seek.bar-back", "Back on the time bar", 30, Number(listOf(10, 15, 30, 60, 120, 300), inSeconds))
        val barAhead = add("seek.bar-ahead", "Ahead on the time bar", 30, Number(listOf(10, 15, 30, 60, 120, 300), inSeconds))
        val sides = add("seek.sides", "Left and Right skip", true, Switch, "In a movie, a recording or a program from the past.")
        val upDown = add("seek.up-down", "Up and Down skip", false, Switch, "In the same.")
        val liveKeys = add("seek.live-keys", "Rewind goes back in a live channel", true, Switch)
        val liveLeft = add("seek.live-left", "Left goes back in a live channel", false, Switch)
        val liveDown = add("seek.live-down", "Down goes back in a live channel", false, Switch)
    }

    object Guide : Part(Group.GUIDE) {
        val ok = add("guide.ok", "OK on what is on", FirstOk.WINDOW, One(FirstOk.entries))
        val left = add("guide.left", "Left, from what is on now", FromNow.GROUPS, One(FromNow.entries), "Held, it goes a day back either way.")
        val backToNow = add("guide.back-to-now", "Back goes to now first", true, Switch)
        val idle = add("guide.idle", "Full screen by itself after", 120, Number(listOf(0, 30, 60, 120, 180, 300), inSeconds))
        val hours = add("guide.hours", "Hours in sight", 3, Number(listOf(2, 3, 4, 6)) { "$it hours" })
        val rows = add("guide.rows", "Channels in sight", 7, Number(listOf(5, 7, 9)) { "$it" })
        val window = add("guide.window", "Small picture", true, Switch)
        val numbers = add("guide.numbers", "Numbers", false, Switch)
        val logos = add("guide.logos", "Logos", true, Switch)
        val names = add("guide.names", "Names", true, Switch)
        val twoLineNames = add("guide.two-line-names", "Long names in two lines", false, Switch)
        val twoLineTitles = add("guide.two-line-titles", "Long titles in two lines", false, Switch)
        val stars = add("guide.stars", "A star on favorites", true, Switch)
        val archive = add("guide.archive", "A clock where the past can be played", true, Switch)
        val nowLine = add("guide.now-line", "The line of now through all rows", true, Switch)
        val passedOnly = add("guide.passed-only", "Color only what has passed of a program", false, Switch)
        val dimPast = add("guide.dim-past", "Fade what is over", true, Switch)
        val wrap = add("guide.wrap", "Go round at the ends", true, Switch)
        val stayOver = add("guide.stay-over", "Stay open over the picture after a choice", false, Switch)
    }

    object Banner : Part(Group.BANNER) {
        val onChange = add("banner.on-change", "Show the banner when the channel changes", true, Switch)
        val onProgram = add("banner.on-program", "Show the banner when a program begins", false, Switch)
        val seconds = add("banner.seconds", "The banner leaves after", 5, Number(listOf(2, 3, 5, 8, 10, 15, 30), inSeconds))
        val look = add("banner.look", "How the banner looks", BannerLook.OPEN, One(BannerLook.entries))
        val edge = add("banner.edge", "Where the banner is", Edge.BOTTOM, One(Edge.entries))
        val plot = add("banner.plot", "What the program is about", When.ALWAYS, One(When.entries))
        val groupName = add("banner.group", "The group's name", false, Switch)
        val clock = add("banner.clock", "The time", true, Switch)
        val facts = add("banner.facts", "Facts about picture and sound", true, Switch)
        val size = add("banner.size", "The size as numbers", false, Switch, "1920 by 1080 instead of 1080p.")
        val rate = add("banner.rate", "Megabits a second", false, Switch)

        val panel = add("panel.seconds", "The bar and lists leave after", 10, Number(listOf(0, 5, 10, 15, 30, 60), inSeconds))
        val recents = add("recent.count", "Recent channels in the bar", 10, Number(listOf(3, 5, 8, 10, 12, 15, 20)) { "$it" })
        val recentAfter = add("recent.after", "A channel counts after", 30, Number(listOf(5, 10, 30, 60, 120, 300), inSeconds))
        val recentNames = add("recent.names", "Names under recent channels", true, Switch)
        val guideButton = add("bar.guide", "Guide button in the bar", true, Switch)
        val historyButton = add("bar.history", "History button in the bar", true, Switch)
        val historyDays = add("history.days", "Days of history", 7, Number(listOf(1, 3, 7, 14, 30)) { if (it == 1) "1 day" else "$it days" })
        val buttons = add("menu.order", "Buttons, in this order", emptyList(), Kind.Keys, "Empty: as they are out of the box.")
        val buttonsOff = add("menu.off", "Buttons left out", listOf(MenuButton.OVER_APPS, MenuButton.RECORDINGS, MenuButton.MOVIES, MenuButton.SHOWS, MenuButton.LEAVE).map { it.id }, Kind.Keys)

        val listForm = add("list.form", "The channel list opens", ListForm.OVER, One(ListForm.entries))
        val listStays = add("list.stays", "The list stays open after a choice", false, Switch)
        val listPrograms = add("list.programs", "Programs beside the channel", false, Switch, "Without pressing Right first.")
        val listPlot = add("list.plot", "What the program is about", false, Switch)

        val corner = add("clock.show", "A clock over the picture", false, Switch)
        val cornerAt = add("clock.at", "The clock stands", Corner.TOP_RIGHT, One(Corner.entries))
        val cornerSize = add("clock.size", "Size of the clock", Size.NORMAL, One(Size.entries))
        val cornerGlass = add("clock.see-through", "See through the clock", SeeThrough.LITTLE, One(SeeThrough.entries))
        val cornerDate = add("clock.date", "The date beside the clock", false, Switch)
    }

    object Channels : Part(Group.CHANNELS) {
        val order = add("channel.order", "Channels are listed", Order.NUMBER, One(Order.entries), apart = Apart.GROUP)
        val favoritesFirst = add("channel.favorites-first", "Favorites first", false, Switch, apart = Apart.GROUP)
        val favoritesOnly = add("channel.favorites-only", "Favorites only", false, Switch, apart = Apart.GROUP)
        val groupsBy = add("group.by", "Groups are listed", GroupsBy.OURS, One(GroupsBy.entries), "Favorites, recent channels and all of them stand before either. The provider's own order is the one its lists have. Hold OK on a group to move it by hand.")
        val groups = add("group.order", "Groups, in this order", emptyList(), Kind.Keys)
        val groupsOff = add("group.off", "Groups left out", emptyList(), Kind.Keys)
        val counts = add("group.counts", "How many channels a group has", true, Switch)
        val prefixes = add("group.prefixes", "Country codes before a group's name", false, Switch)
        val adult = add("group.adult", "Groups for adults", false, Switch, "Out of sight until this is on. A child never has them.")
        val held = add("channel.held", "Channels in other languages too", false, Switch)
    }

    object Recordings : Part(Group.RECORDINGS) {
        val ask = add("record.ask", "Ask what to record", true, Switch, "This program, every episode or two hours. Otherwise it is the program.")
        val order = add("record.order", "Recordings are listed", RecordingOrder.DATE, One(RecordingOrder.entries))
        val before = add("remind.before", "Remind", 5, Number(listOf(0, 1, 2, 5, 10, 15, 30)) { if (it == 0) "As it begins" else "${minutes(it)} before" })
        val seconds = add("remind.seconds", "A reminder stays for", 30, Number(listOf(10, 20, 30, 60, 120), inSeconds))
        val then = add("remind.then", "And then", Then.NOTHING, One(Then.entries), "The channel never changes when that would stop somebody else.")
        val wake = add("remind.wake", "Wake the box for a reminder", false, Switch)
    }

    object Titles : Part(Group.TITLES) {
        val shown = add("title.shown", "Movies and shows in the menu", true, Switch)
        val rows = add("title.rows", "Rows of posters in sight", 1, Number(listOf(1, 2)) { "$it" })
        val ratings = add("title.ratings", "Ratings under posters", true, Switch)
        val marks = add("title.marks", "A mark on what is on my list", true, Switch)
        val stills = add("title.stills", "Pictures of episodes nobody has seen", true, Switch, "Off: they are blurred, because they can give something away.")
    }

    object Searching : Part(Group.SEARCH) {
        val voice = add("search.voice", "Begin with the microphone", false, Switch)
        val history = add("search.history", "Remember what was looked for", true, Switch)
        val stays = add("search.stays", "Stay on the page after a channel is chosen", false, Switch)
    }

    /** What is locked, and how this TV asks for a PIN, is the house's: it checks the PIN, and nothing on the box can take a lock off (Boot.locks, tallylamp.core.locks). */
    object Locks : Part(Group.PEOPLE) {
        val ask = add("lock.at-start", "Ask who is watching at every start", false, Switch)
        val channelsOnly = add("lock.channels-only", "Settings ask again each time", false, Switch, "The time after a PIN is for channels alone then: the settings are closed again as soon as somebody leaves them.")
        val privateStays = add("history.private-stays", "Private until it is turned off", false, Switch, "Otherwise watching privately is over when the app is opened again.")
    }

    object Look : Part(Group.LOOK) {
        val theme = add("look.theme", "Theme", Theme.EVENING, One(Theme.entries))
        val glass = add("look.glass", "Glass", Glass.TUBE, One(Glass.entries))
        val accent = add("look.accent", "Color of what has focus", Accent.LIGHT, One(Accent.entries))
        val text = add("look.text", "Size of the words", Size.NORMAL, One(Size.entries))
        val over = add("look.over", "See the picture through menus", SeeThrough.LITTLE, One(SeeThrough.entries))
        val still = add("look.still", "Less movement", false, Switch)
    }

    object About : Part(Group.ABOUT) {
        val keys = add("debug.keys", "Show what the remote sends", false, Switch, "For a key that does nothing, or the wrong thing.")
        val facts = add("debug.facts", "Playback facts over the picture", false, Switch)
        val tells = add("log.tells", "Tell the house when the app ends by itself", true, Switch, "What this app wrote down about itself before that goes to your own house, and nowhere else. It names nobody and nothing that was watched.")
    }

    /** All of them, for the page, for search and for the tests. */
    val screen: List<Setting<*>> by lazy { listOf(ThisTv, Picture, Remote, Guide, Banner, Channels, Recordings, Titles, Searching, Locks, Look, About).flatMap { it.all } }

    fun byId(id: String): Setting<*>? = screen.firstOrNull { it.id == id }
}

private enum class Subtitles(override val id: String, override val label: String) : Named { OFF("off", "Off"), AUTO("auto", "In the first of my languages") }
private enum class SubtitlesWhen(override val id: String, override val label: String) : Named { ALWAYS("always", "Always"), FOREIGN("foreign", "When I don't understand what is spoken") }
private enum class Behind(override val id: String, override val label: String) : Named { BOX("box", "A box"), SOLID("solid", "Black"), NONE("none", "Nothing, with an outline") }
private enum class Follow(override val id: String, override val label: String) : Named {
    READ("read", "What I can follow or read"),
    SPOKEN("spoken", "Only what is spoken in my languages"),
    ALL("all", "Everything"),
}
private enum class Speakers(override val id: String, override val label: String) : Named { SURROUND("surround", "Surround when there is"), ALWAYS("always", "Surround always"), STEREO("stereo", "Stereo") }

/** What goes with the person to every screen (Prefs on the server), in the same form. */
object Person {
    private val steps = Number(listOf(5, 10, 15, 20, 30, 60, 90, 120)) { "$it s" }
    private fun <T> T.named(id: String, all: List<T>) where T : Named = all.firstOrNull { it.id == id } ?: this

    val languages = PersonSetting("person.languages", Group.PICTURE, "My languages", Kind.Keys, "The first is what sound begins with.", { it.languages }, { p, v -> p.copy(languages = v) })
    val sound = PersonSetting<Named>("person.sound", Group.PICTURE, "Sound of movies", One(Speakers.entries), "", { Speakers.SURROUND.named(it.sound, Speakers.entries) }, { p, v -> p.copy(sound = v.id) })
    val subtitles = PersonSetting("person.subtitles", Group.PICTURE, "Subtitles", Kind.Text, "Off, auto, or a language.", { it.subtitles }, { p, v -> p.copy(subtitles = v) })
    val subtitlesWhen = PersonSetting<Named>("person.subtitles-when", Group.PICTURE, "These subtitles are shown", One(SubtitlesWhen.entries), "", { SubtitlesWhen.ALWAYS.named(it.subtitlesWhen, SubtitlesWhen.entries) }, { p, v -> p.copy(subtitlesWhen = v.id) })
    val subtitleSize = PersonSetting("person.subtitle-size", Group.PICTURE, "Size of subtitles", Number((50..250 step 25).toList(), percent), "", { it.subtitleSize }, { p, v -> p.copy(subtitleSize = v) })
    val subtitleBack = PersonSetting<Named>("person.subtitle-back", Group.PICTURE, "Behind subtitles", One(Behind.entries), "", { Behind.BOX.named(it.subtitleBack, Behind.entries) }, { p, v -> p.copy(subtitleBack = v.id) })
    val skipBack = PersonSetting("person.skip-back", Group.REMOTE, "Rewind skips", steps, "", { it.skipBack }, { p, v -> p.copy(skipBack = v) })
    val skipAhead = PersonSetting("person.skip-ahead", Group.REMOTE, "Fast forward skips", steps, "", { it.skipAhead }, { p, v -> p.copy(skipAhead = v) })
    val autoNext = PersonSetting("person.auto-next", Group.TITLES, "The next episode by itself", Switch, "", { it.autoNext }, { p, v -> p.copy(autoNext = v) })
    val follow = PersonSetting<Named>("person.follow", Group.TITLES, "Lists have", One(Follow.entries), "", { Follow.READ.named(it.follow, Follow.entries) }, { p, v -> p.copy(follow = v.id) })
    val spoilers = PersonSetting("person.spoilers", Group.TITLES, "Scores and results in names", Switch, "", { it.spoilers }, { p, v -> p.copy(spoilers = v) })
    val clock24 = PersonSetting("person.clock-24", Group.LOOK, "24-hour clock", Switch, "", { it.clock24 }, { p, v -> p.copy(clock24 = v) })

    val all: List<PersonSetting<*>> = listOf(languages, sound, subtitles, subtitlesWhen, subtitleSize, subtitleBack, skipBack, skipAhead, autoNext, follow, spoilers, clock24)
}
