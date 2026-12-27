package tallylamp.core.settings

import tallylamp.core.settings.Kind.Number
import tallylamp.core.settings.Kind.One
import tallylamp.core.settings.Kind.Switch

private val inSeconds = { n: Int -> if (n == 0) "Never" else if (n % 60 == 0) minutes(n / 60) else if (n == 1) "1 second" else "$n seconds" }
private fun minutes(n: Int) = if (n % 60 == 0 && n > 0) if (n == 60) "1 hour" else "${n / 60} hours" else if (n == 1) "1 minute" else "$n minutes"
private val percent = { n: Int -> "$n%" }
private val signed = { n: Int, unit: String -> if (n > 0) "+$n $unit" else "$n $unit" }

/** "0.5 seconds", "1 second". */
private fun tenths(ms: Int) = if (ms % 1000 == 0) if (ms == 1000) "1 second" else "${ms / 1000} seconds" else "${ms / 1000}.${ms % 1000 / 100} seconds"

/** One part of the settings page. */
abstract class Part(val group: Group) {
    private val list = mutableListOf<Setting<*>>()
    val all: List<Setting<*>> get() = list

    /** [under]: a part may hold settings of the next part of the page too, which stand after its own. */
    protected fun <T : Any> add(id: String, label: String, default: T, kind: Kind<T>, about: String = "", apart: Apart = Apart.NOTHING, under: Group = group) =
        Setting(id, under, label, default, kind, about, apart).also { list += it }
}

/**
 * Everything that can be chosen for a screen, once: the words, the choices and what holds until somebody chooses. The order is that of the page. What a person takes
 * along to every screen (languages, subtitles, skipping) is in [Person], and what belongs to the household is the server's (House).
 *
 * The words are read from a sofa by somebody who has never seen the app: the name says what it is, and [Setting.about] says what changes for them (docs/DESIGN.md, "Words").
 */
object All {
    object ThisTv : Part(Group.THIS_TV) {
        val opens = add("start.opens", "Start screen", Opens.HOME, One(Opens.entries), "What opens when Tallylamp starts.")
        val channel = add("start.channel", "Startup channel", "", Kind.Text, "The channel to watch when Tallylamp starts. You can also long press OK on a channel and choose Set as startup channel.")
        val asLeft = add(
            "start.as-left-minutes", "Restore the last screen within", 5, Number(listOf(0, 5, 15, 30, 60)) { if (it == 0) "Never" else minutes(it) },
            "Come back within this time and you are where you left off. With Home as the start screen, a video that filled the screen doesn't come back.",
        )
        val resume = add("start.resume", "Resume unfinished videos", true, Switch, "When a movie or recording you hadn't finished was the last thing on, it opens again where you stopped.")
        val boot = add("start.boot", "Open at startup", false, Switch, "Tallylamp opens by itself when this TV turns on. Android asks for a permission first.")
        val wake = add("start.wake", "Open on wake", false, Switch, "Tallylamp comes to the front when this TV wakes from sleep. An app that was open when the TV fell asleep is there anyway.")
        val twice = add("leave.twice", "Press Back twice to exit", true, Switch, "The first press asks, and the second one closes Tallylamp.")
        val corner = add("leave.corner", "Picture in picture on Home", false, Switch, "Video plays on in a small window when you press Home. When off, it stops, and others can watch.")
        // 15 and 30 are minutes, and the others hours: nobody asks after fifteen of those.
        val still = add("still.hours", "Inactivity timer", -1, Number(listOf(-1, 0, 15, 30, 1, 2, 3, 4, 5, 6, 7, 8)) {
            when (it) {
                -1 -> "Use profile setting"
                0 -> "Never"
                15, 30 -> "After ${minutes(it)}"
                else -> "After ${minutes(it * 60)}"
            }
        }, "Asks if you're still watching after this long without a button press. Playback stops if nobody answers within 2 minutes.")
        val sides = add("margin.sides", "Side margins", 0, Number((0..8).toList(), percent), "Moves the left and right edges inward, for a TV that cuts them off.")
        val ends = add("margin.ends", "Top and bottom margins", 0, Number((0..8).toList(), percent), "Moves the top and bottom edges inward, for a TV that cuts them off.")
        val watchNext = add("launcher.watch-next", "Show in Watch Next", true, Switch, "What you are partway through shows in Watch Next on the TV's home screen.")
        val row = add("launcher.row", "Tallylamp row on the home screen", true, Switch, "A row with what is on for you, new recordings, and suggestions.")
        val updates = add("update.look", "Notify me about app updates", true, Switch, "Asks when your server has a newer version of this app.")
        val hints = add("hints", "Show remote tips", true, Switch, "Short tips about what a long press does. Each one appears up to three times.")
    }

    object Picture : Part(Group.PICTURE) {
        val shape = add("picture.shape", "Aspect ratio", PictureShape.FIT, One(PictureShape.entries), "How video fits the screen.", Apart.PLAYING)
        val zoom = add("picture.zoom", "Zoom level", 115, Number((105..150 step 5).toList(), percent), "How much larger the picture gets. Its edges are cut off.", Apart.PLAYING)
        val quality = add(
            "picture.quality", "Streaming quality", HouseQuality.ORIGINAL, One(HouseQuality.entries),
            "Your server can make video smaller before sending it. Automatic does so only when you're away from home and the connection needs it.",
        )
        val matchFilms = add("match.films", "Match frame rate for videos", true, Switch, "The TV switches to the frame rate of the movie or show. The screen goes black for a moment.")
        val matchLive = add("match.live", "Match frame rate for live TV", false, Switch, "The TV switches to the channel's frame rate once you stay on it. The screen goes black for a moment.")
        val matchAfter = add(
            "match.after", "Delay after changing channels", 1500, Number(listOf(0, 500, 1000, 1500, 2000, 3000, 5000)) { if (it == 0) "Immediately" else tenths(it) },
            "How long you stay on a channel before the TV switches, so that going through channels stays quick.",
        )
        val matchSize = add("match.size", "Match video resolution", false, Switch, "The TV also switches to the video's resolution, and does the scaling itself.")
        val matchOnly = add("match.only-50-60", "Limit switching to 50 and 60 Hz", false, Switch, "Never switches to another refresh rate, such as 24 Hz.")
        val between = add("picture.between", "While changing channels", BetweenChannels.PLAY_ON, One(BetweenChannels.entries), "What you see while the next channel loads.")
        val memory = add("picture.memory", "Playback buffer", Memory.NORMAL, One(Memory.entries), "How much video is kept ready. Large rides out a weak network but starts a little later. Small suits a device with little memory.")
        val software = add("picture.software", "Use software decoding", false, Switch, "Try this when a channel stutters or won't play. It uses the processor instead of the video chip.", Apart.CHANNEL)
        val elsewhere = add(
            "play.elsewhere", "Play in another app", Elsewhere.NEVER, One(Elsewhere.entries),
            "Opens video in a player such as VLC. Tallylamp can't save your place, play the next episode or show alerts there.", Apart.GROUP,
        )
        val elsewhereApp = add("play.elsewhere-app", "Chosen app", "", Kind.Text)
        val besideAt = add("beside.corner", "Picture in picture position", Corner.TOP_RIGHT, One(listOf(Corner.TOP_LEFT, Corner.TOP_RIGHT, Corner.BOTTOM_LEFT, Corner.BOTTOM_RIGHT)), "Where the small video sits. While it is highlighted, the arrows move it too.")
        val besideLarge = add("beside.large", "Larger picture in picture", false, Switch, "Shows the small video larger.")
        val besideLast = add("beside.last", "Last multiview", emptyList(), Kind.Keys)

        // ---- what is heard and read, the next part of the page ----

        val soundWay = add(
            "sound.way", "Audio output", SoundWay.PASS, One(SoundWay.entries),
            "Passthrough sends audio to your receiver or soundbar unchanged, so volume adjustment doesn't work with it.", under = Group.AUDIO,
        )
        val soundDelay = add("sound.delay", "Audio delay", 0, Number((-2000..2000 step 50).toList()) { signed(it, "ms") }, "A positive value plays audio later, a negative one earlier.", Apart.PLAYING, Group.AUDIO)
        val gain = add("sound.gain", "Volume adjustment", 0, Number((-12..12).toList()) { signed(it, "dB") }, "Makes one channel louder or quieter than the others. Not available with passthrough.", Apart.PLAYING, Group.AUDIO)
        val described = add("sound.described", "Audio description", false, Switch, "Plays the narrated description of what is on screen, where there is one.", under = Group.AUDIO)
        val captions = add("words.captions", "Prefer closed captions", false, Switch, "Shows captions when a channel has them, with sound effects and speaker names.", under = Group.AUDIO)
        val wordsDelay = add("words.delay", "Subtitle delay", 0, Number((-10_000..10_000 step 250).toList()) { signed(it, "ms") }, "A positive value shows subtitles later, a negative one earlier.", Apart.PLAYING, Group.AUDIO)
        val besideSound = add("beside.sound", "Multiview audio", SoundGoes.WITH_RING, One(SoundGoes.entries), "With several videos on screen, you hear only one of them.", under = Group.AUDIO)
    }

    object Remote : Part(Group.REMOTE) {
        val upIsNext = add("zap.up-is-next", "Up changes to the next channel", true, Switch, "Turn off to swap Up and Down when changing channels.")
        val hold = add("key.hold", "Long press duration", 500, Number(listOf(300, 400, 500, 700, 900), ::tenths), "How long a button must stay down to count as a long press.")
        val barBack = add("seek.bar-back", "Timeline skip back", 30, Number(listOf(10, 15, 30, 60, 120, 300), inSeconds), "How far Left moves while the timeline is selected.")
        val barAhead = add("seek.bar-ahead", "Timeline skip forward", 30, Number(listOf(10, 15, 30, 60, 120, 300), inSeconds), "How far Right moves while the timeline is selected.")
        val sides = add("seek.sides", "Skip with Left and Right", true, Switch, "In movies, recordings and programs that already aired, Left skips back and Right skips forward.")
        val upDown = add("seek.up-down", "Skip with Up and Down", false, Switch, "In movies, recordings and programs that already aired, Up skips forward and Down skips back.")
        val liveKeys = add("seek.live-keys", "Rewind and fast-forward on live TV", true, Switch, "These buttons move through the live TV buffer. When off, they show what is on.")
        val liveLeft = add("seek.live-left", "Rewind live TV with Left", false, Switch, "Left rewinds instead of opening the channel list.")
        val liveDown = add("seek.live-down", "Rewind live TV with Down", false, Switch, "Down rewinds instead of changing the channel.")
    }

    object Guide : Part(Group.GUIDE) {
        val ok = add("guide.ok", "Press OK on a live program", FirstOk.WINDOW, One(FirstOk.entries), "What OK does in the guide on a program that is on now.")
        val left = add("guide.left", "Press Left on the current program", FromNow.GROUPS, One(FromNow.entries), "A long press on Left goes back a day with either choice.")
        val backToNow = add("guide.back-to-now", "Back returns to now first", true, Switch, "When you have moved to another time, Back returns to now before it closes the guide.")
        val idle = add("guide.idle", "Return to full screen after", 120, Number(listOf(0, 30, 60, 120, 180, 300), inSeconds), "Closes the guide after this long without a button press while something is playing.")
        val hours = add("guide.hours", "Hours shown", 3, Number(listOf(2, 3, 4, 6)) { "$it hours" }, "How many hours the guide shows across. Fewer while the channel groups are open.")
        val rows = add("guide.rows", "Channel rows", 7, Number(listOf(5, 7, 9)) { "Up to $it" }, "Choose the most rows to show. Fewer may fit with large text, two-line titles or a video preview.")
        val window = add("guide.window", "Show video preview", true, Switch, "Shows what is playing in the corner of the guide.")
        val numbers = add("guide.numbers", "Show channel numbers", false, Switch, "Puts each channel's number beside it in the guide.")
        val logos = add("guide.logos", "Show channel logos", true, Switch, "Logos are required when both channel names and numbers are hidden.")
        val names = add("guide.names", "Show channel names", true, Switch, "Puts each channel's name beside it in the guide.")
        val twoLineNames = add("guide.two-line-names", "Allow two lines for channel names", false, Switch, "Long names wrap instead of being cut short.")
        val twoLineTitles = add("guide.two-line-titles", "Allow two lines for program titles", false, Switch, "Long titles wrap instead of being cut short.")
        val stars = add("guide.stars", "Show a star on favorite channels", true, Switch, "Marks your favorite channels in the guide.")
        val archive = add("guide.archive", "Show catch-up icons", true, Switch, "A clock marks the channels with catch-up: you can watch programs that already aired.")
        val nowLine = add("guide.now-line", "Show a line at the current time", true, Switch, "A red line across the guide marks now.")
        val passedOnly = add("guide.passed-only", "Highlight elapsed time only", false, Switch, "Colors only the part of a program that has already aired.")
        val dimPast = add("guide.dim-past", "Dim past programs", true, Switch, "Fades programs that are over and can't be played anymore.")
        val wrap = add("guide.wrap", "Wrap around the channel list", true, Switch, "Going past the last channel continues at the first, and back.")
        val stayOver = add("guide.stay-over", "Keep the guide open after tuning", false, Switch, "When the guide lies over video, it stays open after you choose a channel.")
    }

    object Banner : Part(Group.BANNER) {
        val onChange = add("banner.on-change", "Show info when changing channels", true, Switch, "The info banner appears with each channel change.")
        val onProgram = add("banner.on-program", "Show info when a new program starts", false, Switch, "The info banner appears when the next program begins.")
        val seconds = add("banner.seconds", "Hide the info banner after", 5, Number(listOf(2, 3, 5, 8, 10, 15, 30), inSeconds), "How long the info banner stays on screen.")
        val look = add("banner.look", "Banner style", BannerLook.OPEN, One(BannerLook.entries), "The info banner spans the screen, or stands on a smaller card.")
        val edge = add("banner.edge", "Banner position", Edge.BOTTOM, One(Edge.entries), "Where the info banner appears.")
        val plot = add("banner.plot", "Program description", When.ALWAYS, One(When.entries), "When the info banner shows what the program is about.")
        val groupName = add("banner.group", "Show channel group", false, Switch, "The info banner names the channel group you are in.")
        val facts = add("banner.facts", "Show video and audio details", true, Switch, "The info banner lists resolution, audio format and other details.")
        val size = add("banner.size", "Show resolution in pixels", false, Switch, "Shows 1920 x 1080 instead of 1080p.")
        val rate = add("banner.rate", "Show bitrate", false, Switch, "Adds how many megabits per second the video uses.")

        val panel = add("panel.seconds", "Hide controls and lists after", 10, Number(listOf(0, 5, 10, 15, 30, 60), inSeconds), "How long player controls and channel lists stay without a button press. With Never they stay until you close them.")
        val recents = add("recent.count", "Number of recent channels", 10, Number(listOf(3, 5, 8, 10, 12, 15, 20)) { "$it" }, "How many recent channels the player controls show.")
        val recentAfter = add("recent.after", "Add to recent channels after", 30, Number(listOf(5, 10, 30, 60, 120, 300), inSeconds), "How long you watch a channel before it counts as recent.")
        val recentNames = add("recent.names", "Show recent channel names", true, Switch, "Writes the channel's name under each recent channel.")
        val guideButton = add("bar.guide", "Show Guide in recent channels", true, Switch, "A tile before the recent channels opens the guide.")
        val historyButton = add("bar.history", "Show History in recent channels", true, Switch, "A tile after the recent channels opens what you watched.")
        val historyDays = add("history.days", "History to show", 7, Number(listOf(1, 3, 7, 14, 30)) { if (it == 1) "1 day" else "$it days" }, "How many days back the History page goes.")
        val buttons = add("menu.order", "Order of the player controls", emptyList(), Kind.Keys, "Empty: the default order.")
        val buttonsOff = add("menu.off", "Hidden player controls", listOf(MenuButton.OVER_APPS, MenuButton.RECORDINGS, MenuButton.MOVIES, MenuButton.SHOWS, MenuButton.LEAVE).map { it.id }, Kind.Keys)

        val listForm = add("list.form", "Channel list layout", ListForm.OVER, One(ListForm.entries), "The channel list covers the video, or stands beside a smaller one.")
        val listStays = add("list.stays", "Keep the channel list open after tuning", false, Switch, "The list stays open after you choose a channel.")
        val listPrograms = add("list.programs", "Show the schedule beside channels", false, Switch, "The schedule is there without pressing Right.")
        val listPlot = add("list.plot", "Show program descriptions", false, Switch, "The channel list shows what the current program is about.")

        // The two clocks together: one comes and goes with the banner, the other one stays.
        val clock = add("banner.clock", "Show the time in the info banner", true, Switch, "The time is there as long as the info banner is.")
        val corner = add("clock.show", "Show a clock during playback", false, Switch, "A clock stays on screen over the video.")
        val cornerAt = add("clock.at", "Clock position", Corner.TOP_RIGHT, One(Corner.entries), "Where the clock stands on the screen.")
        val cornerSize = add("clock.size", "Clock size", Size.NORMAL, One(Size.entries), "How large the clock is.")
        val cornerGlass = add("clock.see-through", "Clock background", SeeThrough.LITTLE, One(SeeThrough.entries), "How much video shows behind the time.")
        val cornerDate = add("clock.date", "Show date beside the clock", false, Switch, "Adds the date to the clock.")
    }

    object Channels : Part(Group.CHANNELS) {
        val order = add("channel.order", "Channel order", Order.NUMBER, One(Order.entries), "The order of channels in the guide and the channel lists. A group can have its own.", Apart.GROUP)
        val favoritesFirst = add("channel.favorites-first", "Show favorites first", false, Switch, "Favorite channels move to the top of each group.", Apart.GROUP)
        val favoritesOnly = add("channel.favorites-only", "Show favorites only", false, Switch, "Hide channels in this group that aren't in your favorites.", Apart.GROUP)
        val groupsBy = add("group.by", "Group order", GroupsBy.OURS, One(GroupsBy.entries), "Choose how to sort channel groups. To set your own order, long press OK on a group in the guide.")
        val groups = add("group.order", "Channel groups order", emptyList(), Kind.Keys)
        val groupsOff = add("group.off", "Hidden channel groups", emptyList(), Kind.Keys)
        val counts = add("group.counts", "Show channel counts", true, Switch, "Shows how many channels each group has.")
        val prefixes = add("group.prefixes", "Show country codes in group names", false, Switch, "Keeps the codes your provider puts before group names.")
        val adult = add("group.adult", "Show adult groups", false, Switch, "Groups for adults stay hidden until this is on. A child never sees them.")
        val held = add("channel.held", "Show other-language channels", false, Switch, "Includes channels in other languages in the guide.")
    }

    object Recordings : Part(Group.RECORDINGS) {
        val ask = add("record.ask", "Show recording options", true, Switch, "Choose what to record when you press the Record button. With this off, a listed program starts recording or gets scheduled right away.")
        val order = add("record.order", "Sort recordings", RecordingOrder.DATE, One(RecordingOrder.entries), "The order of the list of recordings.")
        val before = add(
            "remind.before", "Remind me before a program starts", 5, Number(listOf(0, 1, 2, 5, 10, 15, 30)) { if (it == 0) "At start time" else "${minutes(it)} before" },
            "When a new reminder comes up.",
        )
        val seconds = add("remind.seconds", "Reminder duration", 30, Number(listOf(10, 20, 30, 60, 120), inSeconds), "How long a reminder stays on screen.")
        val then = add("remind.then", "When the program starts", Then.NOTHING, One(Then.entries), "Dismiss the reminder without changing the channel.")
        val wake = add("remind.wake", "Wake this TV for reminders", false, Switch, "Turns the screen on when a reminder is due. Android asks for a permission first.")
    }

    object Titles : Part(Group.TITLES) {
        val shown = add("title.shown", "Show Movies and Shows in the menu", true, Switch, "Hiding them removes nothing from your library.")
        val rows = add("title.rows", "Poster rows", 1, Number(listOf(1, 2)) { "$it" }, "With 2 rows the posters are smaller, and more of them fit.")
        val ratings = add("title.ratings", "Show ratings below posters", true, Switch, "Adds the rating under each movie and show.")
        val marks = add("title.marks", "Show watchlist badges", true, Switch, "Marks the posters of titles on your Watchlist.")
        val stills = add("title.stills", "Show images for unwatched episodes", true, Switch, "When off, they are blurred, so that nothing is given away.")
    }

    object Searching : Part(Group.TITLES) {
        val voice = add("search.voice", "Start with voice search", false, Switch, "Opens the microphone when you open Search.")
        val history = add("search.history", "Save recent searches", true, Switch, "Your recent searches stay on this TV, to choose again.")
        val stays = add("search.stays", "Keep search results open after tuning", false, Switch, "A channel you choose plays in the small picture, and you stay in Search.")
    }

    /** What is locked, and how this TV asks for a PIN, is the house's: it checks the PIN, and nothing on the box can take a lock off (Boot.locks, tallylamp.core.locks). */
    object Locks : Part(Group.PEOPLE) {
        val ask = add("lock.at-start", "Choose a profile at startup", false, Switch, "Asks who's watching every time Tallylamp opens on this TV.")
        val channelsOnly = add("lock.channels-only", "Always ask for a PIN in Settings", false, Switch, "Settings lock again as soon as you leave them, even while channels stay open.")
        val privateStays = add("history.private-stays", "Stay private after a restart", false, Switch, "When off, private watching ends after a restart or when you return after 5 minutes away.")
    }

    object Look : Part(Group.LOOK) {
        val theme = add("look.theme", "Theme", Theme.EVENING, One(Theme.entries), "Black is made for OLED screens.")
        val glass = add("look.glass", "Background color", Glass.TUBE, One(Glass.entries), "The tint of menus and pages.")
        val accent = add("look.accent", "Focus color", Accent.LIGHT, One(Accent.entries), "The color of what is selected, and of main buttons.")
        val text = add("look.text", "Text size", Size.NORMAL, One(Size.entries), "Makes all text in the app smaller or larger.")
        val over = add("look.over", "Menu transparency", SeeThrough.LITTLE, One(SeeThrough.entries), "How much video shows through menus that lie over it.")
        val still = add("look.still", "Reduce motion", false, Switch, "Turns off sliding and zoom effects.")
    }

    object About : Part(Group.ABOUT) {
        val keys = add("debug.keys", "Show remote button codes", false, Switch, "Shows what Android receives from each button, for a remote that does the wrong thing.")
        val facts = add("debug.facts", "Show playback statistics", false, Switch, "Shows technical details over the video while it plays.")
        val tells = add("log.tells", "Send crash logs to your server", true, Switch, "When the app closes unexpectedly, its log goes to your server, if it is on this network. It holds no names and nothing you watched.")
    }

    /** All of them, for the page, for search and for the tests. */
    val screen: List<Setting<*>> by lazy { listOf(ThisTv, Picture, Remote, Guide, Banner, Channels, Recordings, Titles, Searching, Locks, Look, About).flatMap { it.all } }

    fun byId(id: String): Setting<*>? = screen.firstOrNull { it.id == id }
}

private enum class Subtitles(override val id: String, override val label: String) : Named { OFF("off", "Off"), AUTO("auto", "Automatic") }
private enum class SubtitlesWhen(override val id: String, override val label: String) : Named { ALWAYS("always", "Always"), FOREIGN("foreign", "Only for other languages") }
private enum class Behind(override val id: String, override val label: String) : Named { BOX("box", "Translucent box"), SOLID("solid", "Solid black"), NONE("none", "Outline only") }
private enum class Follow(override val id: String, override val label: String) : Named {
    READ("read", "Preferred audio or subtitles"),
    SPOKEN("spoken", "Preferred audio only"),
    ALL("all", "All languages"),
}
private enum class Speakers(override val id: String, override val label: String) : Named { SURROUND("surround", "Automatic"), ALWAYS("always", "Prefer surround"), STEREO("stereo", "Stereo") }

/** What goes with the person to every screen (Prefs on the server), in the same form. */
object Person {
    private val steps = Number(listOf(5, 10, 15, 20, 30, 60, 90, 120), inSeconds)
    private fun <T> T.named(id: String, all: List<T>) where T : Named = all.firstOrNull { it.id == id } ?: this

    val languages = PersonSetting("person.languages", Group.AUDIO, "Preferred languages", Kind.Keys, "Video starts with the first of these that it has.", { it.languages }, { p, v -> p.copy(languages = v) })
    val sound = PersonSetting<Named>(
        "person.sound", Group.AUDIO, "Preferred audio format", One(Speakers.entries), "Choose the audio format you prefer when more than one track is available in your language.",
        { Speakers.SURROUND.named(it.sound, Speakers.entries) }, { p, v -> p.copy(sound = v.id) },
    )
    val subtitles = PersonSetting("person.subtitles", Group.AUDIO, "Subtitles", Kind.Text, "Automatic shows subtitles in your first language when the audio is in none of your languages.", { it.subtitles }, { p, v -> p.copy(subtitles = v) })
    val subtitlesWhen = PersonSetting<Named>(
        "person.subtitles-when", Group.AUDIO, "Show subtitles", One(SubtitlesWhen.entries), "Always, or only when the audio is in none of your languages.",
        { SubtitlesWhen.ALWAYS.named(it.subtitlesWhen, SubtitlesWhen.entries) }, { p, v -> p.copy(subtitlesWhen = v.id) },
    )
    val subtitleSize = PersonSetting("person.subtitle-size", Group.AUDIO, "Subtitle size", Number((50..250 step 25).toList(), percent), "How large subtitles are.", { it.subtitleSize }, { p, v -> p.copy(subtitleSize = v) })
    val subtitleBack = PersonSetting<Named>("person.subtitle-back", Group.AUDIO, "Subtitle background", One(Behind.entries), "What stands behind the words of subtitles.", { Behind.BOX.named(it.subtitleBack, Behind.entries) }, { p, v -> p.copy(subtitleBack = v.id) })
    val skipBack = PersonSetting("person.skip-back", Group.REMOTE, "Skip back", steps, "How far Rewind jumps.", { it.skipBack }, { p, v -> p.copy(skipBack = v) })
    val skipAhead = PersonSetting("person.skip-ahead", Group.REMOTE, "Skip forward", steps, "How far Fast-forward jumps.", { it.skipAhead }, { p, v -> p.copy(skipAhead = v) })
    val autoNext = PersonSetting("person.auto-next", Group.TITLES, "Autoplay next episode", Switch, "The next episode starts after a countdown, which you can cancel.", { it.autoNext }, { p, v -> p.copy(autoNext = v) })
    val follow = PersonSetting<Named>(
        "person.follow", Group.TITLES, "Languages in browse lists", One(Follow.entries), "Which movies and shows the lists offer. Search still finds everything.",
        { Follow.READ.named(it.follow, Follow.entries) }, { p, v -> p.copy(follow = v.id) },
    )
    val clock24 = PersonSetting("person.clock-24", Group.LOOK, "24-hour clock", Switch, "Shows times as 21:00 instead of 9:00 PM.", { it.clock24 }, { p, v -> p.copy(clock24 = v) })

    val all: List<PersonSetting<*>> = listOf(languages, sound, subtitles, subtitlesWhen, subtitleSize, subtitleBack, skipBack, skipAhead, autoNext, follow, clock24)
}
