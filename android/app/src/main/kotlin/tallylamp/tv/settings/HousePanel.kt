package tallylamp.tv.settings

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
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
import tallylamp.core.wire.Disk
import tallylamp.core.wire.Guides
import tallylamp.core.wire.LineLog
import tallylamp.core.wire.Screen
import tallylamp.core.wire.ScreenEdit
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.lampOf
import tallylamp.tv.kit.ChoiceList
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Lamp
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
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
    val (house, keep) = rememberHouse()
    var screens by remember { mutableStateOf<List<Screen>>(emptyList()) }
    val guides by produceState<Guides?>(null) { value = (hub.client.guides() as? Good)?.value }
    LaunchedEffect(hub) {
        suspend fun asks() = (hub.client.screens() as? Good)?.let { screens = it.value }
        asks()
        hub.changed.collect { if (it in setOf("screens", "all")) asks() }
    }
    val c = boot?.catalog
    val services = tallylamp.tv.services.serviceLines(desk)
    return buildList {
        add(Line.Head("The line"))
        add(
            Line.Does(
                "house/line", line?.say?.ifEmpty { null } ?: "The line is free", sub = line?.taken?.say.orEmpty(), about = "There is one line to the provider, and everybody in the house shares it. OK shows who had it.",
                phone = "settings/log", before = { Lamp(lampOf(line), Modifier.padding(horizontal = 3.dp)) },
            ) { tv.sheets.show("line") { WhoHadIt() } },
        )
        house?.expires?.takeIf { it > 0 }?.let { end ->
            val days = says.days(now, end) // by the calendar, as the house says it in its notice
            add(Line.Does("house/ends", "The subscription ends", says.full(end), sub = if (end < now) "It is over" else if (days > 14) "" else when (days) { 0 -> "Today"; 1 -> "Tomorrow"; else -> "In $days days" }, about = "As the provider's own account says.", icon = Icon.CALENDAR, phone = "settings/connection") { tv.sheets.show("phone") { OnPhone("Connection", "settings/connection") } })
        }
        house?.connections?.takeIf { it > 0 }?.let { n ->
            add(Line.Does("house/connections", "Connections", "$n", about = "As many streams the subscription allows at once, as the provider's own account says. The house uses one, and everybody shares it.", icon = Icon.OUTSIDE, phone = "settings/connection") { tv.sheets.show("phone") { OnPhone("Connection", "settings/connection") } })
        }
        if (c != null) add(
            Line.Does(
                "house/lists", "Channels and movies", if (c.updated > 0) says.ago(c.updated, now) else "", c.problem.ifEmpty { if (c.state == "stale") "The lists are old: the provider does not answer." else "" },
                "${Say.many(c.channels, "channel")}, ${Say.many(c.films, "movie")}, ${Say.many(c.shows, "show")}. OK reads the lists and the guide again; you can go on watching.", Icon.REFRESH, phone = "settings/connection",
            ) {
                tv.scope.launch {
                    when (val a = hub.client.refresh()) {
                        is Good -> tv.notices.say("Reading the lists again. You can go on watching.", Notices.Kind.GOOD)
                        is Failed -> tv.notices.say(a.say, Notices.Kind.WARN)
                    }
                }
            },
        )
        guides?.let { g ->
            add(Line.Head("Program guides"))
            if (g.own > 0) add(Line.Does("guide/own", "The provider's own", if (g.own > now) "Until ${Say.midway(says.day(g.own, now))}" else "Over", about = "${Say.many(g.ownChannels, "channel")} have listings from the provider.", icon = Icon.GUIDE, phone = "settings/guides") { tv.sheets.show("phone") { OnPhone("Program guides", "settings/guides") } })
            for (it in g.sources) add(
                Line.Does(
                    "guide/${it.id}", it.name, if (!it.on) "Off" else if (it.busy) "Being read" else if (it.until > 0) "Until ${Say.midway(says.day(it.until, now))}" else "", it.problem,
                    "From ${it.host}. ${Say.many(it.channels, "channel")} follow it." + if (it.fetched > 0) " It was read ${Say.midway(says.ago(it.fetched, now))}." else "", Icon.GUIDE, phone = "settings/guides",
                ) { tv.sheets.show("phone") { OnPhone("Program guides", "settings/guides") } },
            )
            if (g.sources.isEmpty()) add(Line.Does("guide/add", "Add a guide", sub = "For listings further ahead", about = "There are free ones for many countries. Scan the code to choose one.", icon = Icon.PLUS, phone = "settings/guides") { tv.sheets.show("phone") { OnPhone("Program guides", "settings/guides") } })
        }
        house?.disk?.let { d ->
            add(Line.Head("Room on the disk"))
            add(Line.Does("house/disk", "${Say.size(d.freeBytes)} free", sub = "Live TV ${Say.size(d.reelBytes)}, movies ${Say.size(d.filmBytes)}, recordings ${Say.size(d.keepBytes)}", about = "Live TV and movies make room by themselves when it gets tight. Recordings stay until somebody deletes them, or their rule does.", phone = "settings/storage", before = { Room(d) }) { tv.sheets.show("phone") { OnPhone("Storage and recording", "settings/storage") } })
            // What somebody can go back to, or stand still for: the other app had it as a buffer that is turned on. Here it always runs, and this is its length.
            add(
                Line.Does("house/reel", "Live TV goes back", Say.many(house.reelHours, "hour"), d.short, "How much of a channel stays in the house while somebody watches it, for going back and for a long pause. It is shorter when the disk gets full.") {
                    tv.sheets.show("reel") {
                        SideSheet("Live TV goes back", "For the whole house") {
                            ChoiceList((listOf(1, 2, 3, 4, 6, 8, 12, 24, 48) + house.reelHours).distinct().sorted(), house.reelHours, { Say.many(it, "hour") }) { n ->
                                tv.sheets.close("reel")
                                if (n != house.reelHours) keep(house.copy(reelHours = n))
                            }
                        }
                    }
                },
            )
        }
        addAll(services)
        add(Line.Head("Screens"))
        for (it in screens) add(
            Line.Does(
                "screen/${it.id}", it.name, if (it.first) "Comes first" else "", listOfNotNull(if (it.`this`) "This TV" else null, if (it.playing != null) "watching ${it.playing!!.title}" else if (it.online) "on" else if (it.lastSeen > 0) "last seen ${Say.midway(says.ago(it.lastSeen, now))}" else null).joinToString(", ").replaceFirstChar { c -> c.uppercase() },
                "OK to name it, or to have it always come first. Signing a screen out is done on a phone.", iconOf(it.kind), phone = "settings/screens",
            ) { tv.sheets.show("screen") { ScreenSheet(it) } },
        )
        add(Line.Head("Backup"))
        add(Line.Does("house/backup", "Copied every night", "14 are kept", about = "Favorites, lists, recordings and rules, people and what was chosen on every screen. The copies are in the server's own folder; a phone can take one along or bring one back.", icon = Icon.FETCH, phone = "settings/data") { tv.sheets.show("phone") { OnPhone("Your data", "settings/data") } })
    }
}

private fun iconOf(kind: String) = when (kind) {
    "tv" -> Icon.TV
    "phone" -> Icon.PHONE
    "tablet" -> Icon.TABLET
    else -> Icon.DESKTOP
}

/** What takes the room, as a bar of four parts. The words beside it say how much. */
@Composable
private fun Room(d: Disk) {
    val tones = look.tones
    val all = listOf(d.reelBytes to tones.bar("sport").mark, d.filmBytes to tones.bar("film").mark, d.keepBytes to tones.bar("news").mark, d.freeBytes to tones.glass4)
    val sum = all.sumOf { it.first }.coerceAtLeast(1)
    Row(Modifier.size(72.dp, 12.dp).clip(RoundedCornerShape(3.dp)).background(tones.glass4), Arrangement.spacedBy(1.dp)) {
        for ((bytes, color) in all) if (bytes * 72 / sum > 0) Box(Modifier.weight(bytes.toFloat() / sum).fillMaxHeight().background(color))
    }
}

@Composable
private fun WhoHadIt() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val says = tv.keeping.says
    val now = System.currentTimeMillis() / 1000
    val log by produceState<HouseSays<LineLog>?>(null) { value = hub.client.lineLog() }
    SideSheet("Who had the line", "The last 30 days") {
        when (val l = log) {
            null -> Waiting()
            is Failed -> Words(l.say, Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 4)
            is Good -> {
                if (l.value.entries.isEmpty()) Words("Nobody yet.", Modifier.padding(look.space.s12), color = look.tones.ink2)
                l.value.entries.take(60).forEachIndexed { i, e ->
                    val time = says.day(e.at, now) + " " + if (e.until > 0) says.range(e.at, e.until) else "since ${says.clock(e.at)}"
                    ListRow(e.what, {}, Modifier.focusName("log/${e.id}", begins = i == 0), listOf("$time, ${e.who}" + if (e.where.isNotEmpty() && e.where != e.who) ", ${e.where}" else "", e.why).filter { it.isNotEmpty() }.joinToString(". "), subLines = 3)
                }
            }
        }
    }
}

@Composable
private fun ScreenSheet(of: Screen) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var it by remember { mutableStateOf(of) }
    fun edit(e: ScreenEdit, next: Screen) {
        val was = it
        it = next
        tv.scope.launch {
            (hub.client.editScreen(of.id, e) as? Failed)?.let { no ->
                it = was
                tv.notices.say(no.say, Notices.Kind.WARN)
            }
            hub.did("screens")
            if (of.`this`) hub.greet()
        }
    }
    SideSheet(it.name, it.playing?.let { p -> "Watching ${p.title}" }.orEmpty()) {
        SwitchRow("Always comes first", it.first, { on -> edit(ScreenEdit(first = on), it.copy(first = on)) }, Modifier.focusName("screen/first", begins = true), "What is turned on there starts at once and without a question.")
        ListRow("Call it something else", { typeName(tv, "What is it called?", it.name, "Kitchen iPad") { n -> edit(ScreenEdit(name = n), it.copy(name = n)) } }, Modifier.focusName("screen/name"), icon = Icon.EDIT)
        ListRow("Sign it out", { tv.sheets.show("phone") { OnPhone("Screens", "settings/screens") } }, Modifier.focusName("screen/out"), "On a phone", icon = Icon.SIGN_OUT)
    }
}
