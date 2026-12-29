package tallylamp.tv.services

import tallylamp.tv.settings.lacking
import tallylamp.tv.settings.Unavailable
import tallylamp.tv.kit.SheetWaiting
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.Holds
import tallylamp.core.watch.SubtitleWords
import tallylamp.core.wire.Services
import tallylamp.core.wire.SubtitleOffers
import tallylamp.core.wire.SubtitleServiceEdit
import tallylamp.core.wire.Trakt
import tallylamp.core.wire.TraktEdit
import tallylamp.core.words.Say
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Answer as Press
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QrCode
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.Desk
import tallylamp.tv.settings.Line
import tallylamp.tv.settings.Unavailable

/** Words that tests go by, and that the subtitles sheet says too. */
internal const val ONLINE_SERVICES = "Online services"
internal const val CONNECT_TRAKT = "Connect Trakt"
internal const val SHARE_PLAYBACK = "Share current playback"
internal const val DOWNLOAD_MISSING = "Download missing subtitles automatically"
internal const val REMOVE_OS = "Remove OpenSubtitles"
internal const val OS_NEEDS_KEY = "OpenSubtitles needs an API key"
internal const val OS_KEY_SAYS = "The API key is free and shared by your household. Scan with a phone for step-by-step setup."

/** What the house and whoever is here have on the internet, for Settings, Household. Keys and passwords are typed on a phone; what they do is chosen here too. */
@Composable
internal fun serviceLines(desk: Desk): List<Line> {
    val hub = LocalHub.current
    val now = LocalNow.current
    val says = desk.tv.keeping.says
    var trakt by remember { mutableStateOf<Trakt?>(null) }
    var all by remember { mutableStateOf<Services?>(null) }
    var locked by remember { mutableStateOf(false) }
    // What the server said of what could not be read: without a word of it the lines were simply not there.
    var no by remember { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(hub, desk.tv.sheets.any, hub.settingsOpened, again) {
        while (true) { // a sheet over the page may have changed any of it, and so may somebody who sets it up on a phone and looks here whether it holds
            var why = ""
            when (val a = hub.client.trakt()) {
                is Good -> trakt = a.value
                is Failed -> why = a.say
            }
            when (val a = hub.client.services()) {
                is Good -> all = a.value
                is Failed -> {
                    locked = (a as? Failed.Refused)?.code == Failed.SETTINGS_LOCKED
                    if (!locked) why = a.say
                }
            }
            no = why
            delay(8.seconds)
        }
    }
    return buildList {
        val t = trakt
        val o = all?.subtitles
        val missing = no.isNotEmpty() && (t == null || o == null && !locked)
        val coming = no.isEmpty() && (t == null || all == null && !locked) // either of the two reads
        if (t == null && o == null && !locked && !missing && !coming) return@buildList
        add(Line.Head(ONLINE_SERVICES))
        if (missing) add(lacking("service/missing", ONLINE_SERVICES, no, locked = false) { again++ })
        // A later look that failed leaves the lines, which may be old by now: that is said.
        else if (no.isNotEmpty()) add(lacking("service/stale", "New online service status", no, locked = false) { again++ })
        if (coming) add(Line.Says("service/waiting", "Loading online services\u2026"))
        if (t != null) add(
            Line.Does(
                "service/trakt", "Trakt", if (t.connected) t.name.ifEmpty { "Connected" } else if (!t.available) "Not set up" else "Not connected", t.problem,
                "Keeps your watch history in your own Trakt account. Channels and private watching are never sent.", Icon.LOOP, phone = "settings/trakt", holds = Holds.PROFILE,
            ) { desk.tv.sheets.show("trakt") { TraktSheet() } },
        )
        if (o != null) add(
            Line.Does(
                "service/subtitles", "OpenSubtitles", if (!o.hasKey) "Not set up" else SubtitleWords.left(SubtitleOffers(left = o.left, allowed = o.allowed, reset = o.reset), says, now).ifEmpty { "On" }, o.problem,
                "Finds subtitles for movies and episodes. Your household shares one account, with a daily download limit.", Icon.CAPTIONS, phone = "settings/online", holds = Holds.EVERYONE,
            ) { desk.tv.sheets.show("subtitles-service") { SubtitleServiceSheet() } },
        ) else if (locked) add( // the time of the PIN was over while somebody was on the page
            Line.Does("service/subtitles", "OpenSubtitles", "Locked", about = "Finds subtitles for movies and episodes. OK asks for the PIN.", icon = Icon.CAPTIONS, holds = Holds.EVERYONE) { desk.tv.sheets.show("subtitles-service") { SubtitleServiceSheet() } },
        )
    }
}

@Composable
private fun Code(page: String) {
    val at = LocalHub.current.client.page(page).toString()
    Column(verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
        QrCode(at, 168.dp, "Code for a phone: $at")
        Words(at, style = look.type.small, color = look.tones.ink2, lines = 2)
    }
}

/** The account of whoever is on this screen: with a code to connect it, and what goes to and fro when it is. */
@Composable
private fun TraktSheet() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val now = LocalNow.current
    val says = tv.keeping.says
    val scope = rememberCoroutineScope()
    var at by remember { mutableStateOf<Trakt?>(null) }
    var no by remember { mutableStateOf("") }
    var turn by remember { mutableIntStateOf(0) }
    fun <T> asks(what: suspend () -> Answer<T>, then: suspend (T) -> Unit) = scope.launch {
        when (val a = what()) {
            is Good -> then(a.value)
            is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
        }
    }
    LaunchedEffect(hub, turn) {
        no = ""
        while (true) {
            when (val a = hub.client.trakt()) {
                is Good -> { at = a.value; no = "" }
                is Failed -> no = a.say
            }
            delay(3.seconds) // somebody types the code on a phone, or this screen is not the only one
        }
    }
    val t = at ?: return SideSheet("Trakt") {
        if (no.isEmpty()) SheetWaiting { tv.sheets.close("trakt") } else Unavailable(no, { tv.sheets.close("trakt") }) { turn++ }
    }
    val code = t.code
    if (!t.available) return QuestionSheet(
        "Trakt isn't set up yet", "An adult sets it up once on a phone. Then each profile can connect its own account.", listOf(Press("Close", primary = true) { tv.sheets.close("trakt") }),
    ) { Code("settings/online") }
    if (code != null) return QuestionSheet(
        "Connect Trakt", "Enter this code at ${code.url.removePrefix("https://").removePrefix("http://").trimEnd('/')}, or scan the QR code to fill it in. This TV then continues by itself. The code expires in ${Say.span((code.expires - now).coerceAtLeast(0))}.",
        listOf(Press("Cancel", primary = true) { asks({ hub.client.forgetTraktCode() }) { at = t.copy(code = null) } }),
    ) {
        Words(code.code, style = look.type.display)
        QrCode(if (code.url.trimEnd('/').endsWith("activate")) "${code.url.trimEnd('/')}/${code.code}" else code.url, 148.dp, "Code for a phone: ${code.url}")
    }
    // A later look that failed leaves what was read, which may be old by now: that is said, with the way to ask again.
    val stale: @Composable () -> Unit = { if (no.isNotEmpty()) Unavailable(no, begins = false) { turn++ } }
    if (!t.connected) return SideSheet("Trakt", "Connect your own account to keep your watch history there.") {
        stale()
        ListRow(CONNECT_TRAKT, { asks({ hub.client.connectTrakt() }) { at = it } }, Modifier.focusName("trakt/connect", begins = true), "Uses a code on your phone", icon = Icon.PLUS)
        Words("What you finish here is added to your Trakt history, and what you watched elsewhere is marked as watched here. Channels and private watching are never sent.", Modifier.padding(look.space.s12), look.type.small, look.tones.ink2, lines = 6)
    }
    SideSheet("Trakt", listOf("Connected as ${t.name.ifEmpty { "you" }}", t.problem).filter { it.isNotEmpty() }.joinToString(". ")) {
        stale()
        fun edit(e: TraktEdit, seen: Trakt) {
            at = seen
            scope.launch {
                when (val a = hub.client.saveTrakt(e)) {
                    is Good -> at = a.value
                    is Failed -> {
                        // What was refused goes back at once, and not with the next look at the account.
                        at = at?.let { now -> now.copy(playing = if (e.playing != null) t.playing else now.playing, watchlist = if (e.watchlist != null) t.watchlist else now.watchlist) }
                        tv.notices.say(a.say, Notices.Kind.WARN)
                    }
                }
            }
        }
        SwitchRow(SHARE_PLAYBACK, t.playing, { edit(TraktEdit(playing = it), t.copy(playing = it)) }, Modifier.focusName("trakt/playing", begins = true), "Tells Trakt when you play or pause a movie or episode.")
        SwitchRow("Import my Trakt watchlist", t.watchlist, { edit(TraktEdit(watchlist = it), t.copy(watchlist = it)) }, Modifier.focusName("trakt/watchlist"), "Adds its titles that are available here to your watchlist.")
        ListRow(
            "Sync now", { asks({ hub.client.syncTrakt() }) { tv.notices.say("Syncing with Trakt", Notices.Kind.GOOD) } }, Modifier.focusName("trakt/sync"),
            listOf(if (t.synced > 0) "Synced ${Say.midway(says.ago(t.synced, now))}" else "", if (t.waiting > 0) "${Say.many(t.waiting, "title")} pending sync" else "", if (t.unknown > 0) "Trakt couldn't match ${Say.many(t.unknown, "title")}" else "").filter { it.isNotEmpty() }.joinToString(", "), icon = Icon.REFRESH, subLines = 2,
        )
        ListRow("Disconnect", { tv.sheets.show("trakt-out") { leaves(tv, "Disconnect Trakt?", "Stops syncing. Your watch history stays on Trakt and here.", "trakt-out", "Disconnect") { asks({ hub.client.leaveTrakt() }) { at = t.copy(connected = false, name = ""); tv.notices.say("Trakt is disconnected") } } } }, Modifier.focusName("trakt/out"), icon = Icon.SIGN_OUT)
    }
}

@Composable
private fun leaves(tv: Tv, title: String, body: String, id: String, does: String, icon: Icon = Icon.SIGN_OUT, yes: () -> Unit) =
    QuestionSheet(title, body, listOf(Press("Cancel", primary = true) { tv.sheets.close(id) }, Press(does, icon = icon) { tv.sheets.close(id); yes() }))

/** The house's account for subtitles: what is left of the day, whether it looks by itself, and a way out. */
@Composable
private fun SubtitleServiceSheet() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val now = LocalNow.current
    val scope = rememberCoroutineScope()
    var at by remember { mutableStateOf<Services?>(null) }
    var no by remember { mutableStateOf("") }
    var turn by remember { mutableIntStateOf(0) }
    fun takes(a: Answer<Services>) = when (a) {
        is Good -> { at = a.value; no = "" }
        is Failed -> no = a.say
    }
    suspend fun asks() = takes(hub.client.services())
    LaunchedEffect(hub, turn) {
        no = ""
        val first = hub.client.past { hub.client.services() } // somebody pressed for it, so the pad may ask
        if ((first as? Failed.Refused)?.code == Failed.LEFT) {
            tv.sheets.close("subtitles-service")
            return@LaunchedEffect
        }
        takes(first)
        while (true) {
            delay(5.seconds) // a key is typed on a phone while this is open
            asks()
        }
    }
    val s = at?.subtitles ?: return SideSheet("OpenSubtitles") {
        if (no.isEmpty()) SheetWaiting { tv.sheets.close("subtitles-service") } else Unavailable(no, { tv.sheets.close("subtitles-service") }) { turn++ }
    }
    if (!s.hasKey) return QuestionSheet(OS_NEEDS_KEY, OS_KEY_SAYS, listOf(Press("Close", primary = true) { tv.sheets.close("subtitles-service") })) { Code("settings/online") }
    fun edit(e: SubtitleServiceEdit) = scope.launch {
        when (val a = hub.client.saveSubtitleService(e)) {
            is Good -> at = a.value
            is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
        }
    }
    val left = SubtitleWords.left(SubtitleOffers(left = s.left, allowed = s.allowed, reset = s.reset), tv.keeping.says, now)
    SideSheet("OpenSubtitles", listOf(if (s.username.isNotEmpty()) "Signed in as ${s.username}" else "Not signed in", left, s.problem).filter { it.isNotEmpty() }.joinToString(". ")) {
        if (no.isNotEmpty()) Unavailable(no, begins = false) { turn++ }
        SwitchRow(DOWNLOAD_MISSING, s.auto, { edit(SubtitleServiceEdit(auto = it)) }, Modifier.focusName("os/auto", begins = true), "For movies and episodes with no subtitles in your language. Each counts toward the daily limit.")
        if (s.username.isNotEmpty()) ListRow("Sign out", { tv.sheets.show("os-out") { leaves(tv, "Sign out of OpenSubtitles?", "The API key stays. Without an account you get only a few downloads a day.", "os-out", "Sign out") { edit(SubtitleServiceEdit(signOut = true)) } } }, Modifier.focusName("os/signout"), icon = Icon.SIGN_OUT)
        ListRow(REMOVE_OS, {
            tv.sheets.show("os-out") {
                leaves(tv, "Remove OpenSubtitles?", "Removes the API key and the sign-in. Subtitle search stops until a new API key is entered. Downloaded subtitles stay.", "os-out", "Remove", Icon.CLOSE) {
                    scope.launch {
                        (hub.client.removeSubtitleService() as? Failed)?.let { tv.notices.say(it.say, Notices.Kind.WARN) } ?: tv.notices.say("The API key and sign-in for OpenSubtitles are removed")
                        asks()
                    }
                }
            }
        }, Modifier.focusName("os/out"), icon = Icon.CLOSE)
        ListRow("Change API key", { tv.sheets.show("os-key") { QuestionSheet("Enter the new API key on a phone", "Scan the code to open the page for it.", listOf(Press("Close", primary = true) { tv.sheets.close("os-key") })) { Code("settings/online") } } }, Modifier.focusName("os/key"), icon = Icon.PHONE)
    }
}
