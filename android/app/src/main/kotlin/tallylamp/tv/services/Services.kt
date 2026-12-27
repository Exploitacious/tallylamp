package tallylamp.tv.services

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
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
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QrCode
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.Desk
import tallylamp.tv.settings.Line
import tallylamp.tv.kit.Answer as Press

/** What the house and whoever is here have on the internet, for Settings, House. Keys and passwords are typed on a phone; what they do is chosen here too. */
@Composable
internal fun serviceLines(desk: Desk): List<Line> {
    val hub = LocalHub.current
    val now = LocalNow.current
    val says = desk.tv.keeping.says
    var trakt by remember { mutableStateOf<Trakt?>(null) }
    var all by remember { mutableStateOf<Services?>(null) }
    var locked by remember { mutableStateOf(false) }
    LaunchedEffect(hub, desk.tv.sheets.any) {
        while (true) { // a sheet over the page may have changed any of it, and so may somebody who sets it up on a phone and looks here whether it holds
            (hub.client.trakt() as? Good)?.let { trakt = it.value }
            when (val a = hub.client.services()) {
                is Good -> all = a.value
                is Failed -> locked = (a as? Failed.Refused)?.code == Failed.SETTINGS_LOCKED
            }
            delay(8.seconds)
        }
    }
    return buildList {
        val t = trakt
        val o = all?.subtitles
        if (t == null && o == null && !locked) return@buildList
        add(Line.Head("Services on the internet"))
        if (t != null) add(
            Line.Does(
                "service/trakt", "Trakt", if (t.connected) t.name.ifEmpty { "Connected" } else if (!t.available) "Not set up" else "Not connected", t.problem,
                "Keeps count of what you watch, in an account of your own. The movies and episodes you finish go there; channels and what is watched in private never do.", Icon.LOOP, phone = "settings/trakt",
            ) { desk.tv.sheets.show("trakt") { TraktSheet() } },
        )
        if (o != null) add(
            Line.Does(
                "service/subtitles", "OpenSubtitles", if (!o.hasKey) "Not set up" else SubtitleWords.left(SubtitleOffers(left = o.left, allowed = o.allowed, reset = o.reset), says, now).ifEmpty { "On" }, o.problem,
                "Where subtitles are searched for from the player. One account for the house, with so many downloads a day.", Icon.CAPTIONS, phone = "settings/online",
            ) { desk.tv.sheets.show("subtitles-service") { SubtitleServiceSheet() } },
        ) else if (locked) add( // the time of the PIN was over while somebody was on the page
            Line.Does("service/subtitles", "OpenSubtitles", "Locked", about = "Where subtitles are searched for from the player. OK asks for the PIN.", icon = Icon.CAPTIONS) { desk.tv.sheets.show("subtitles-service") { SubtitleServiceSheet() } },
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
    fun <T> asks(what: suspend () -> Answer<T>, then: suspend (T) -> Unit) = scope.launch {
        when (val a = what()) {
            is Good -> then(a.value)
            is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
        }
    }
    LaunchedEffect(hub) {
        while (true) {
            when (val a = hub.client.trakt()) {
                is Good -> { at = a.value; no = "" }
                is Failed -> no = a.say
            }
            delay(3.seconds) // somebody types the code on a phone, or this screen is not the only one
        }
    }
    val t = at ?: return SideSheet("Trakt") { if (no.isEmpty()) Waiting() else Words(no, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4) }
    val code = t.code
    if (!t.available) return QuestionSheet(
        "Trakt isn't set up for this house", "A grown-up registers the house there once, on a phone. After that everybody connects an account of their own.", listOf(Press("Close", primary = true) { tv.sheets.close("trakt") }),
    ) { Code("settings/online") }
    if (code != null) return QuestionSheet(
        "Type this at ${code.url.removePrefix("https://").removePrefix("http://").trimEnd('/')}", "Or scan the code, and it is typed for you. This page goes on by itself. It is good for ${Say.span((code.expires - now).coerceAtLeast(0))}.",
        listOf(Press("Never mind", primary = true) { asks({ hub.client.forgetTraktCode() }) { at = t.copy(code = null) } }),
    ) {
        Words(code.code, style = look.type.display)
        QrCode(if (code.url.trimEnd('/').endsWith("activate")) "${code.url.trimEnd('/')}/${code.code}" else code.url, 148.dp, "Code for a phone: ${code.url}")
    }
    if (!t.connected) return SideSheet("Trakt", "An account of your own that keeps count of what you watch.") {
        ListRow("Connect", { asks({ hub.client.connectTrakt() }) { at = it } }, Modifier.focusName("trakt/connect", begins = true), "With a code, on a phone", icon = Icon.PLUS)
        Words("The movies and episodes you finish go there, each with the time. Channels, recordings and what is watched in private never do.", Modifier.padding(look.space.s12), look.type.small, look.tones.ink2, lines = 5)
    }
    SideSheet("Trakt", listOf("Connected as ${t.name.ifEmpty { "you" }}", t.problem).filter { it.isNotEmpty() }.joinToString(". ")) {
        fun edit(e: TraktEdit, seen: Trakt) {
            at = seen
            asks({ hub.client.saveTrakt(e) }) { at = it }
        }
        SwitchRow("Show what I'm watching now", t.playing, { edit(TraktEdit(playing = it), t.copy(playing = it)) }, Modifier.focusName("trakt/playing", begins = true), "To whoever follows you there")
        SwitchRow("Bring in my watchlist", t.watchlist, { edit(TraktEdit(watchlist = it), t.copy(watchlist = it)) }, Modifier.focusName("trakt/watchlist"), "What you save there is on My list here")
        ListRow(
            "Look now", { asks({ hub.client.syncTrakt() }) { tv.notices.say("Trakt is asked", Notices.Kind.GOOD) } }, Modifier.focusName("trakt/sync"),
            listOf(if (t.synced > 0) "Asked ${Say.midway(says.ago(t.synced, now))}" else "", if (t.waiting > 0) "${Say.many(t.waiting, "title")} to tell" else "", if (t.unknown > 0) "${Say.many(t.unknown, "title")} Trakt does not know" else "").filter { it.isNotEmpty() }.joinToString(", "), icon = Icon.REFRESH, subLines = 2,
        )
        ListRow("Disconnect", { tv.sheets.show("trakt-out") { leaves(tv, "Disconnect Trakt?", "What was watched stays here and there. Nothing more goes over.", "trakt-out", "Disconnect") { asks({ hub.client.leaveTrakt() }) { at = t.copy(connected = false, name = ""); tv.notices.say("Trakt is disconnected") } } } }, Modifier.focusName("trakt/out"), icon = Icon.SIGN_OUT)
    }
}

@Composable
private fun leaves(tv: Tv, title: String, body: String, id: String, does: String, yes: () -> Unit) =
    QuestionSheet(title, body, listOf(Press("Stay", primary = true) { tv.sheets.close(id) }, Press(does, icon = Icon.SIGN_OUT) { tv.sheets.close(id); yes() }))

/** The house's account for subtitles: what is left of the day, whether it looks by itself, and a way out. */
@Composable
private fun SubtitleServiceSheet() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val now = LocalNow.current
    val scope = rememberCoroutineScope()
    var at by remember { mutableStateOf<Services?>(null) }
    var no by remember { mutableStateOf("") }
    fun takes(a: Answer<Services>) = when (a) {
        is Good -> at = a.value
        is Failed -> no = a.say
    }
    suspend fun asks() = takes(hub.client.services())
    LaunchedEffect(hub) {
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
    val s = at?.subtitles ?: return SideSheet("OpenSubtitles") { if (no.isEmpty()) Waiting() else Words(no, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4) }
    if (!s.hasKey) return QuestionSheet("OpenSubtitles needs a key", "It is free, and belongs to the house. Scan this with a phone: what to do stands there, step by step.", listOf(Press("Close", primary = true) { tv.sheets.close("subtitles-service") })) { Code("settings/online") }
    fun edit(e: SubtitleServiceEdit) = scope.launch {
        when (val a = hub.client.saveSubtitleService(e)) {
            is Good -> at = a.value
            is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
        }
    }
    val left = SubtitleWords.left(SubtitleOffers(left = s.left, allowed = s.allowed, reset = s.reset), tv.keeping.says, now)
    SideSheet("OpenSubtitles", listOf(if (s.username.isNotEmpty()) "Signed in as ${s.username}" else "Without a sign-in", left, s.problem).filter { it.isNotEmpty() }.joinToString(". ")) {
        SwitchRow("Get them by itself", s.auto, { edit(SubtitleServiceEdit(auto = it)) }, Modifier.focusName("os/auto", begins = true), "When a movie or an episode has none in your language")
        if (s.username.isNotEmpty()) ListRow("Sign out", { tv.sheets.show("os-out") { leaves(tv, "Sign out of OpenSubtitles?", "The key stays. Without an account there are only a few downloads a day.", "os-out", "Sign out") { edit(SubtitleServiceEdit(signOut = true)) } } }, Modifier.focusName("os/signout"), icon = Icon.SIGN_OUT)
        ListRow("Disconnect", {
            tv.sheets.show("os-out") {
                leaves(tv, "Disconnect OpenSubtitles?", "The key and the sign-in are forgotten. The subtitles that are here stay.", "os-out", "Disconnect") {
                    scope.launch {
                        (hub.client.removeSubtitleService() as? Failed)?.let { tv.notices.say(it.say, Notices.Kind.WARN) } ?: tv.notices.say("OpenSubtitles is disconnected")
                        asks()
                    }
                }
            }
        }, Modifier.focusName("os/out"), icon = Icon.CLOSE)
        ListRow("Another key", { tv.sheets.show("os-key") { QuestionSheet("On a phone", "Keys are typed there.", listOf(Press("Close", primary = true) { tv.sheets.close("os-key") })) { Code("settings/online") } } }, Modifier.focusName("os/key"), icon = Icon.PHONE)
    }
}
