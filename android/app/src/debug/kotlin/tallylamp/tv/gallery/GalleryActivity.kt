package tallylamp.tv.gallery

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import tallylamp.core.settings.All
import tallylamp.core.settings.Kind
import tallylamp.core.settings.Settings
import tallylamp.core.tune.Tuning
import tallylamp.core.wire.Card
import tallylamp.core.wire.OnAir
import tallylamp.core.wire.Profile
import tallylamp.core.wire.Progress
import tallylamp.tv.kit.*
import tallylamp.tv.look.WithLook
import tallylamp.tv.look.look

/** Everything a page is made of, on pages of its own: "Tallylamp gallery" in debug builds. Left and Right at the tabs go through them. */
class GalleryActivity : ComponentActivity() {
    var settings by mutableStateOf(Settings())
    var page by mutableIntStateOf(0)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { WithLook(settings) { Gallery(page, { page = it }, settings) { settings = it } } }
    }
}

val galleryPages = listOf("Type and color", "Buttons and rows", "Shelves", "Menu at the side", "Side sheet", "Question", "PIN", "Tuning card", "Empty and trouble", "Codes and notices")

private const val NOW = 1_931_125_000L
private fun channel(n: Int, name: String, hue: String, on: String, fav: Boolean = false) =
    Card("c:us:$n", "channel", name, number = n, hue = hue, on = OnAir(on, NOW - 600L * n, NOW + 1800), fav = fav)

private val channels = listOf(
    channel(1, "Harbor News", "news", "Evening Watch", fav = true), channel(2, "Tumble Sports", "sport", "Gulls at Otters"), channel(3, "Otter Kids", "kids", "Harbor Pups"),
    channel(4, "Lantern Movies", "film", "The Lantern"), channel(5, "River Arts", "music", "Night Concert"), channel(6, "Field Notes", "docs", "The Glass Harbor"),
)
private val films = listOf("The Lantern" to "film", "The Glass Harbor" to "docs", "Larks in the Attic" to "general", "Harbor Pups at Sea" to "kids", "The Snow Orchard" to "film", "Night Desk" to "news", "The Paper Ferry" to "music")
    .mapIndexed { i, (t, h) -> Card("m:$i", "film", t, year = 1978 + i * 7, rating = 7.1 + i / 10.0, hue = h, progress = if (i == 1) Progress(1800.0, 6900.0, NOW) else null) }
private val sam = Profile("sam", "Sam", "adult", "news", hasPin = true)

@Composable
fun Gallery(page: Int, onPage: (Int) -> Unit, settings: Settings, onSettings: (Settings) -> Unit) {
    val space = look.space
    Box(Modifier.fillMaxSize().background(look.tones.glass0)) {
        val sheets = remember { Sheets() }
        key(page) { FocusArea(Modifier.fillMaxSize(), active = !sheets.any) {
            Column(Modifier.fillMaxSize()) {
                if (page != 7 && page != 3) Tabs(galleryPages, page, onPage, Modifier.padding(top = space.s12).focusName("tabs", begins = page == 0), side = space.gutterX)
                when (page) {
                    0 -> TypeAndColor()
                    1 -> ButtonsAndRows(settings, onSettings)
                    2 -> Shelves()
                    3 -> Box(Modifier.fillMaxSize()) {
                        Rail(
                            listOf(Place("home", "Home", Icon.HOME) {}, Place("guide", "TV", Icon.GUIDE) {}, Place("movies", "Movies", Icon.MOVIES) {}, Place("settings", "Settings", Icon.SETTINGS) {}),
                            "guide", person = sam, lamp = LampState.ON, lampSays = "Living room: Harbor News",
                        )
                    }
                    4 -> SideSheet("Harbor News", "Evening Watch, 9 to 10 PM") {
                        MenuPart("This program")
                        ListRow("Record", {}, Modifier.focusName("record", begins = true), icon = Icon.RECORD)
                        ListRow("Start over", {}, icon = Icon.RESTART)
                        MenuPart("This channel")
                        ListRow("Favorite", {}, icon = Icon.STAR_ON, chosen = true)
                        SwitchRow("Captions", true, {})
                        ChoiceRow("Shape", "Whole picture", {})
                    }
                    5 -> QuestionSheet(
                        "Mila is watching Otter Kids", "In the kitchen, since 8:10 PM.",
                        listOf(Answer("Watch along", primary = true) {}, Answer("Ask Mila", "It takes 20 seconds at most") {}, Answer("Switch to Harbor News", "Stops the kitchen") {}),
                    )
                    6 -> Box(Modifier.fillMaxSize(), Alignment.Center) { PinPad("PIN of Sam", {}, "That is not it. Two more tries.") }
                    7 -> remember { android.os.SystemClock.elapsedRealtime() }.let { TuningCard("Harbor News", Tuning("opening", "Waiting for the provider", since = it, usual = 2300), android.os.SystemClock::elapsedRealtime, sub = "Evening Watch") }
                    8 -> Row(Modifier.padding(space.gutterX), Arrangement.spacedBy(space.s48)) {
                        Empty("No favorites yet", "Press the star on a channel to keep it here.", Modifier.width(300.dp), Icon.STAR, Answer("Guide") {})
                        Trouble("The provider isn't answering. Trying again in 5 s.", listOf(Answer("Try again") {}, Answer("Guide") {}), Modifier.width(380.dp), "Harbor News")
                    }
                    9 -> CodesAndNotices()
                }
            }
        } }
        SheetHost(sheets)
        BackHandler(sheets.any) { sheets.close() }
    }
}

@Composable
private fun TypeAndColor() = Row(Modifier.padding(horizontal = look.space.gutterX, vertical = look.space.s16), Arrangement.spacedBy(look.space.s32)) {
    val type = look.type
    val tones = look.tones
    Column(Modifier.width(420.dp), Arrangement.spacedBy(look.space.s8)) {
        Words("The Glass Harbor", style = type.display)
        Words("Movies", style = type.title)
        Words("Continue watching", style = type.head)
        Words("A keeper of a lamp finds letters that were never sent. What was in them changes the town.", style = type.body, lines = 3)
        Words("Resume, 41 min left", style = type.label)
        Words("Evening Watch, 9 to 10 PM", style = type.cell)
        Words("1080i 59.94, Dolby 5.1", style = type.small, color = tones.ink2)
        Words("KFR MPT  0123456789", style = type.digits)
    }
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
        for (line in listOf(listOf(tones.glass0, tones.glass1, tones.glass2, tones.glass3, tones.glass4), listOf(tones.ink1, tones.ink2, tones.ink3, tones.focus), listOf(tones.lamp, tones.warn))) {
            Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8)) { for (c in line) Box(Modifier.size(56.dp, 34.dp).background(c, RoundedCornerShape(look.space.cell))) }
        }
        for (hue in listOf("general", "kids", "docs", "sport", "film", "news", "music")) Row(horizontalArrangement = Arrangement.spacedBy(look.space.s8), verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(12.dp).background(tones.bar(hue).mark))
            Box(Modifier.size(140.dp, 24.dp).background(tones.bar(hue).wash, RoundedCornerShape(look.space.cell)).padding(horizontal = 8.dp), Alignment.CenterStart) { Words(hue, style = type.cell) }
            Box(Modifier.size(60.dp, 24.dp).background(tones.bar(hue).lit, RoundedCornerShape(look.space.cell)))
        }
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) { for (s in LampState.entries) Lamp(s, size = 18.dp) }
    }
}

@Composable
private fun ButtonsAndRows(settings: Settings, onSettings: (Settings) -> Unit) = Row(Modifier.padding(horizontal = look.space.gutterX, vertical = look.space.s16), Arrangement.spacedBy(look.space.s48)) {
    var text by remember { mutableStateOf("") }
    Column(Modifier.width(400.dp), Arrangement.spacedBy(look.space.s16)) {
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s12)) {
            Button("Resume", {}, Modifier.focusName("resume", begins = true), Weight.PRIMARY, Icon.PLAY)
            Button("My list", {}, icon = Icon.PLUS)
            Button("Not now", {}, weight = Weight.QUIET)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16)) {
            IconButton(Icon.CAPTIONS, "Subtitles", {})
            IconButton(Icon.AUDIO, "Sound", {})
            IconButton(Icon.STAR_ON, "Favorite", {}, on = true)
            IconButton(Icon.RECORD, "Record", {})
        }
        Entry(text, { text = it }, { text = it }, hint = "Channels, games, movies", icon = Icon.SEARCH)
    }
    Column(Modifier.width(400.dp).verticalScroll(rememberScrollState())) {
        SwitchRow(All.Look.still.label, settings[All.Look.still], { onSettings(settings.with(All.Look.still, it)) })
        ChoiceRow(All.Picture.shape.label, settings[All.Picture.shape].label, {})
        NumberRow(All.Banner.seconds.label, settings[All.Banner.seconds], All.Banner.seconds.kind as Kind.Number, { onSettings(settings.with(All.Banner.seconds, it)) }, Modifier.focusName("seconds"))
        ListRow("Harbor News", {}, sub = "Evening Watch", end = "18 min left", chosen = true, before = { Plate("Harbor News", "", "", "news", 48.dp) })
    }
}

@Composable
private fun Shelves() = Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(vertical = look.space.s12), Arrangement.spacedBy(look.space.s16)) {
    Shelf("channels", "Channels you watch", channels, {}, shape = Shape.CHANNEL, now = NOW, begins = true)
    Shelf("films", "New movies", films, {}, shape = Shape.POSTER)
}

@Composable
private fun CodesAndNotices() = Row(Modifier.padding(horizontal = look.space.gutterX, vertical = look.space.s24), Arrangement.spacedBy(look.space.s32)) {
    val scope = rememberCoroutineScope()
    val notices = remember { Notices(scope).apply { undo("Otter Kids is no favorite any more", {}, {}) } }
    QrCode("http://192.168.1.5:9292/pair?code=KFRMPT", 184.dp, "a code")
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s16)) {
        Button("Something else", {}, Modifier.focusName("other", begins = true))
        SevenBars(4)
        Passed(0.4f, look.tones.bar("news").mark, Modifier.width(200.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(look.space.s16)) { Face(sam, 48.dp); Plate("Harbor News", "", "", "news", 96.dp); Plate("ABC 25 Fairmont", "", "", "general", 96.dp) }
    }
    NoticeHost(notices)
}
