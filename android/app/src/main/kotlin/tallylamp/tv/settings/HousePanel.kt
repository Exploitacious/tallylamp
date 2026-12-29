package tallylamp.tv.settings

import tallylamp.tv.kit.SheetWaiting
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Answer as HouseSays
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.settings.Holds
import tallylamp.core.wire.Disk
import tallylamp.core.wire.Guides
import tallylamp.core.wire.Line as ProviderLine
import tallylamp.core.wire.LineEntry
import tallylamp.core.wire.LineLog
import tallylamp.core.wire.Screen
import tallylamp.core.wire.ScreenEdit
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.lampOf
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.ChoiceList
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.NothingHere
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.asksFor
import tallylamp.tv.kit.focusName
import tallylamp.tv.kit.iconOf
import tallylamp.tv.look.look

/** What a grown-up wants to know about the house from the sofa: each in a line, with what can be done about it in one press, and the rest behind a code for a phone. */
@Composable
internal fun house(desk: Desk): List<Line> {
    val tv = desk.tv
    val hub = LocalHub.current
    val says = tv.keeping.says
    val now = System.currentTimeMillis() / 1000
    val boot by hub.boot.collectAsState()
    val line by hub.line.collectAsState()
    val shared = rememberHouse()
    var again by remember { mutableIntStateOf(0) }
    // A line that somebody pressed goes through the pad where the PIN's time is over, and then everything here that waited for it is asked anew.
    fun <T> presses(ask: suspend () -> HouseSays<T>): () -> Unit = {
        tv.scope.launch {
            if ((hub.client.past(ask) as? Failed)?.code != Failed.LEFT) {
                again++
                shared.again()
            }
        }
    }
    val screens by produceState<HouseSays<List<Screen>>?>(null, again, hub.settingsOpened) {
        suspend fun asks() {
            value = hub.client.screens()
        }
        asks()
        hub.changed.collect { if (it in setOf("screens", "all")) asks() }
    }
    val guides by produceState<HouseSays<Guides>?>(null, again, hub.settingsOpened) { value = hub.client.guides() }
    val c = boot?.catalog
    val services = tallylamp.tv.services.serviceLines(desk)
    fun phone(title: String, page: String) = { tv.sheets.show("phone") { OnPhone(title, page) } }
    fun <T> missing(id: String, what: String, no: Failed, ask: suspend () -> HouseSays<T>) = lacking(id, what, no.say, no.code == Failed.SETTINGS_LOCKED, presses(ask))
    return buildList {
        add(Line.Head("Provider connection"))
        add(
            Line.Does(
                "house/line", lineSays(line), sub = line?.taken?.say.orEmpty(), about = "Everyone in your household shares the connection to your provider. Press OK to see the activity log.",
                phone = "settings/log", trail = { Lamp(lampOf(line), Modifier.padding(horizontal = 3.dp)) }, holds = Holds.EVERYONE,
            ) { tv.sheets.show("line") { WhoHadIt() } },
        )
        val house = shared.house
        if (house == null) add(if (shared.known.why.isNotEmpty()) shared.missing("house/missing", "Household settings") else Line.Says("house/waiting", "Loading household settings\u2026"))
        shared.stale()?.let(::add)
        house?.expires?.takeIf { it > 0 }?.let { end ->
            val days = says.days(now, end) // by the calendar, as the house says it in its notice
            add(Line.Does("house/ends", "Subscription expires", says.full(end), sub = if (end < now) "Expired" else if (days > 14) "" else when (days) { 0 -> "Today"; 1 -> "Tomorrow"; else -> "In $days days" }, about = "The date your provider reports.", phone = "settings/connection", onPress = phone("Connection", "settings/connection")))
        }
        house?.connections?.takeIf { it > 0 }?.let { n ->
            add(Line.Does("house/connections", "Connections", "$n", about = "How many streams your subscription allows at once, as your provider reports. Your server uses one, which everyone shares.", phone = "settings/connection", onPress = phone("Connection", "settings/connection")))
        }
        if (c != null) add(
            Line.Does(
                "house/lists", REFRESH_LISTS, if (c.updated > 0) says.ago(c.updated, now) else "", c.problem.ifEmpty { if (c.state == "stale") "The provider isn't answering. These are the last saved lists." else "" },
                "${Say.many(c.channels, "channel")}, ${Say.many(c.films, "movie")}, ${Say.many(c.shows, "show")}. Press OK to refresh them and the guide. You can keep watching.", phone = "settings/connection", opens = false, holds = Holds.EVERYONE,
            ) {
                tv.scope.launch {
                    when (val a = hub.client.refresh()) {
                        is Good -> tv.notices.say("Refreshing channels, movies and the guide. You can keep watching.", Notices.Kind.GOOD)
                        is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
                    }
                }
            },
        )
        when (val g = guides) {
            is Failed -> {
                add(Line.Head("Program guides"))
                add(missing("guide/missing", "Program guides", g) { hub.client.guides() })
            }
            is Good -> {
                add(Line.Head("Program guides"))
                val of = g.value
                if (of.own > 0) add(Line.Does("guide/own", "Provider guide", if (of.own > now) "Until ${Say.midway(says.day(of.own, now))}" else "Expired", about = "${Say.many(of.ownChannels, "channel")} get listings from your provider.", icon = Icon.GUIDE, thing = true, phone = "settings/guides", onPress = phone("Program guides", "settings/guides")))
                for (it in of.sources) add(
                    Line.Does(
                        "guide/${it.id}", it.name, if (!it.on) "Off" else if (it.busy) "Updating" else if (it.until > 0) "Until ${Say.midway(says.day(it.until, now))}" else "", it.problem,
                        "From ${it.host}. Used by ${Say.many(it.channels, "channel")}." + if (it.fetched > 0) " Updated ${Say.midway(says.ago(it.fetched, now))}." else "", Icon.GUIDE, thing = true, phone = "settings/guides", holds = Holds.EVERYONE,
                        onPress = phone("Program guides", "settings/guides"),
                    ),
                )
                if (of.sources.isEmpty()) add(Line.Does("guide/add", "Add a program guide", sub = "For listings further ahead", about = "Free guides cover many countries. Scan the code to choose one.", phone = "settings/guides", holds = Holds.EVERYONE, onPress = phone("Program guides", "settings/guides")))
            }
            null -> {
                add(Line.Head("Program guides"))
                add(Line.Says("guide/waiting", "Loading program guides\u2026"))
            }
        }
        house?.disk?.let { d ->
            add(Line.Head("Storage"))
            add(Line.Does("house/disk", "${Say.size(d.freeBytes)} free", sub = "Live TV ${Say.size(d.reelBytes)}, movies ${Say.size(d.filmBytes)}, recordings ${Say.size(d.keepBytes)}", about = "When space runs low your server clears the oldest live TV and saved movies by itself. Recordings stay until you delete them or their rule does.", phone = "settings/storage", trail = { Room(d) }, onPress = phone("Storage and recording", "settings/storage")))
            // What somebody can go back to, or stand still for: the other app had it as a buffer that is turned on. Here it always runs, and this is its length.
            add(
                Line.Does("house/reel", REEL, Say.many(house.reelHours, "hour"), d.short, "How far back live TV can rewind while a channel is watched. Shorter when storage runs low.", holds = Holds.EVERYONE) {
                    tv.sheets.show("reel") {
                        SideSheet(REEL, "For everyone in your household") {
                            ChoiceList((listOf(1, 2, 3, 4, 6, 8, 12, 24, 48) + house.reelHours).distinct().sorted(), house.reelHours, { Say.many(it, "hour") }) { n ->
                                tv.sheets.close("reel")
                                if (n != house.reelHours) shared.change { it.copy(reelHours = n) }
                            }
                        }
                    }
                },
            )
        }
        addAll(services)
        add(Line.Head("Devices"))
        when (val of = screens) {
            is Failed -> add(missing("screen/missing", "Devices", of) { hub.client.screens() })
            is Good -> for (it in of.value) add(
                Line.Does(
                    "screen/${it.id}", it.name, if (it.first) "Priority on" else "", listOfNotNull(if (it.`this`) "This TV" else null, if (it.playing != null) "watching ${says.called(it.playing!!)}" else if (it.online) "on" else if (it.lastSeen > 0) "last seen ${Say.midway(says.ago(it.lastSeen, now))}" else null).joinToString(", ").replaceFirstChar { c -> c.uppercase() },
                    "Press OK to rename it or give it priority. Sign it out on a phone.", iconOf(it.kind), thing = true, phone = "settings/screens",
                ) { tv.sheets.show("screen") { ScreenSheet(it) } },
            )
            null -> add(Line.Says("screen/waiting", "Loading devices\u2026"))
        }
        add(Line.Head("Backup"))
        add(Line.Does("house/backup", "Automatic backups", "Last 14", about = "Every night your server backs up favorites, lists, profiles, settings, recording rules and the list of recordings, not recorded video. Scan the code to export or restore.", phone = "settings/data", holds = Holds.EVERYONE, onPress = phone("Your data", "settings/data")))
    }
}

internal const val REFRESH_LISTS = "Refresh channels and movies"

/** Who streamed what, when and where. */
internal const val ACTIVITY_LOG = "Activity log"
internal const val REEL = "Live TV buffer"

/** What the provider connection is doing, in the server's words. Only a server that says that it is free is believed to be so. */
internal fun lineSays(line: ProviderLine?): String = line?.say?.ifEmpty { null } ?: if (line?.state == "free") "Nothing is streaming" else "Status unavailable"

/** What takes the room, as a bar of four parts. The words beside it say how much. */
@Composable
private fun Room(d: Disk) {
    val tones = look.tones
    val all = listOf(d.reelBytes to tones.bar("sport").mark, d.filmBytes to tones.bar("film").mark, d.keepBytes to tones.bar("news").mark, d.freeBytes to tones.glass4)
    val sum = all.sumOf { it.first }.coerceAtLeast(1)
    Row(Modifier.size(56.dp, 10.dp).clip(RoundedCornerShape(3.dp)).background(tones.glass4), Arrangement.spacedBy(1.dp)) {
        for ((bytes, color) in all) if (bytes * 56 / sum > 0) Box(Modifier.weight(bytes.toFloat() / sum).fillMaxHeight().background(color))
    }
}

@Composable
private fun WhoHadIt() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val says = tv.keeping.says
    val now = System.currentTimeMillis() / 1000
    val log = asksFor(left = { tv.sheets.close("line") }) { hub.client.past { hub.client.lineLog() } }
    SideSheet(ACTIVITY_LOG, "The last 30 days") {
        when (val l = log.answer) {
            null -> SheetWaiting { tv.sheets.close() }
            is Failed -> Unavailable(l.say, { tv.sheets.close() }, again = log.again)
            is Good -> {
                if (l.value.entries.isEmpty()) NothingHere("No activity yet.") { tv.sheets.close() }
                l.value.entries.take(60).forEachIndexed { i, e ->
                    val time = says.day(e.at, now) + " " + if (e.until > 0) says.range(e.at, e.until) else "since ${says.clock(e.at)}"
                    val said = entrySays(time, e)
                    ListRow(e.what, { tv.sheets.show("entry") { QuestionSheet(e.what, said, listOf(Answer("Close", primary = true) { tv.sheets.close("entry") })) } }, Modifier.focusName("log/${e.id}", begins = i == 0), said, subLines = 3)
                }
            }
        }
    }
}

/** When, who, where and why, without the parts that the house does not have. */
internal fun entrySays(time: String, e: LineEntry): String = listOf(listOf(time, e.who, e.where.takeIf { it != e.who }.orEmpty()).filter { it.isNotEmpty() }.joinToString(", "), e.why).filter { it.isNotEmpty() }.joinToString(". ")

@Composable
private fun ScreenSheet(of: Screen) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var it by remember { mutableStateOf(of) }
    /** [back] undoes this change alone on what stands by then. */
    fun edit(e: ScreenEdit, next: Screen, back: (Screen) -> Screen) {
        it = next
        tv.scope.launch {
            (hub.client.editScreen(of.id, e) as? Failed)?.let { no ->
                it = back(it)
                tv.notices.say(no.say, Notices.Kind.WARN)
            }
            hub.did("screens")
            if (of.`this`) hub.greet()
        }
    }
    SideSheet(it.name, it.playing?.let { p -> "Watching ${p.title}" }.orEmpty()) {
        SwitchRow(FIRST, it.first, { on -> val was = it.first; edit(ScreenEdit(first = on), it.copy(first = on)) { s -> s.copy(first = was) } }, Modifier.focusName("screen/first", begins = true), FIRST_SAYS)
        ListRow("Rename", {
            typeName(tv, "Device name", it.name, "Kitchen iPad") { name, sending ->
                sending.send({ hub.client.editScreen(of.id, ScreenEdit(name = name)) }) { _ ->
                    it = it.copy(name = name)
                    tv.sheets.close("name")
                    hub.did("screens")
                    if (of.`this`) hub.greet()
                }
            }
        }, Modifier.focusName("screen/name"), icon = Icon.EDIT)
        ListRow("Sign out on a phone", { tv.sheets.show("phone") { OnPhone("Devices and sign-in", "settings/screens") } }, Modifier.focusName("screen/out"), "Scan to open Devices and sign-in.", icon = Icon.SIGN_OUT)
    }
}
