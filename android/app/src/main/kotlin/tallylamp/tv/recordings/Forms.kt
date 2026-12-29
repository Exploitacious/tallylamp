package tallylamp.tv.recordings

import tallylamp.tv.settings.Unavailable
import java.time.ZoneId
import androidx.compose.runtime.mutableIntStateOf
import tallylamp.core.house.Failed
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.house.Good
import tallylamp.core.keep.Keeping as Stays
import tallylamp.core.keep.OwnTime
import tallylamp.core.keep.RuleClock
import tallylamp.core.keep.Wall
import tallylamp.core.keep.paddingChoices
import tallylamp.core.keep.sent
import tallylamp.core.keep.turnsMinutes
import tallylamp.core.wire.Card
import tallylamp.core.wire.House
import tallylamp.core.wire.SeriesFind
import tallylamp.core.wire.SeriesRule
import tallylamp.core.wire.SeriesTry
import tallylamp.core.words.Say
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.ChoiceRow
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.draft
import tallylamp.tv.kit.each
import tallylamp.tv.kit.rememberRead
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.Unavailable

private const val PICK = "pick"

/** How wide the sheet of a form is. */
private val FORM = 400.dp

/** What the keys do on a wheel. */
private const val TURNS = "Up and Down change the value. Left and Right move between them. Press OK to confirm."

/** The choices of minutes, with what "Default" comes to: the household is asked as the list opens. A child is not told, and records nothing. [sheet]: under which name the list lies. */
@Composable
private fun Minutes(title: String, of: List<Int?>, chosen: Int?, says: (Int?, House?) -> String, sheet: String = PICK, onChoose: (Int?) -> Unit) {
    val tv = LocalTv.current
    val house = rememberRead { tv.hub.value?.client?.houseSettings() }
    // Behind the lock on the settings the read is refused until a PIN is entered, and a press on "Try again" is what asks for one.
    fun again() {
        val client = tv.hub.value?.client ?: return
        tv.scope.launch {
            client.past { client.houseSettings() }
            house.again()
        }
    }
    Pick(title, of, chosen, ::early, { says(it, house.value) }, {
        if (house.value == null) house.no.let { no ->
            if (no == null) Waiting("Loading the shared setting") else Unavailable(no.say, begins = false, again = ::again)
        }
    }, sheet, onChoose)
}

/** A list of choices in a sheet over the form it was opened from. */
@Composable
internal fun <T> Pick(title: String, of: List<T>, chosen: T, say: (T) -> String, sub: (T) -> String = { "" }, under: @Composable () -> Unit = {}, sheet: String = PICK, onChoose: (T) -> Unit) {
    val tv = LocalTv.current
    SideSheet(title) {
        of.forEachIndexed { i, o ->
            ListRow(say(o), {
                tv.sheets.close(sheet)
                onChoose(o)
            }, Modifier.focusName("pick/$i", begins = o == chosen), sub(o), chosen = o == chosen, subLines = 3) // two sentences under "Default", with large words
        }
        under()
    }
}

/**
 * A time of one's own: a channel, a day, from when, for how long, and on which days again. Every line opens what it is about; under them stands in one sentence what will happen. [reminds]: the same for
 * being told instead of recording.
 */
@Composable
internal fun OwnTimeSheet(first: OwnTime, reminds: Boolean = false) {
    val tv = LocalTv.current
    val keeping = tv.keeping
    val says = keeping.says
    var form by draft("form") { first }
    val now = maxOf(LocalNow.current, System.currentTimeMillis() / 1000) // read from the shell too, so that a time which passes while the form stands is said then
    val home = keeping.home
    fun open(content: @Composable () -> Unit) = tv.sheets.show(PICK, content = content)
    val fixed = form.recording > 0
    val title = if (reminds) "Set a custom reminder" else if (form.runs) "Change end time" else if (fixed) "Change times" else if (form.rule > 0) "Edit recording rule" else "Schedule a recording"
    val wrong = form.wrong(says.zone, now, reminds)
    // A household in another zone keeps what repeats by its own clock, which its changes to daylight saving time go by.
    val comes = form.comes(says, now, reminds) + if (form.nights != null && home.rules != says.zone.rules) " Repeats follow your household's clock (${Say.zoneName(home)})." else ""
    val late = !reminds && lateRepeat(form, says.zone, home, now)
    val save = @Composable {
        Words(wrong ?: comes, Modifier.padding(horizontal = look.space.s12), look.type.small, if (wrong != null) look.tones.warn else look.tones.ink2, lines = 4)
        Button(
            if (reminds) "Set reminder" else if (fixed || form.rule > 0) "Save" else "Schedule recording", {
                // What is there and was left alone is not written, and there is nothing to find wrong with it.
                if ((fixed || form.rule > 0) && form == first) tv.sheets.close("own-time")
                else if (wrong != null) tv.notices.say("$wrong.")
                // The form stays, with what was typed, until the house has said yes.
                else if (reminds) keeping.remind(form.channel!!.key, form.start(says.zone), form.title()) { tv.sheets.close("own-time") }
                else keeping.save(first, form) { tv.sheets.close("own-time") }
            },
            Modifier.padding(horizontal = 6.dp).focusName("own/save"), Weight.LAST, if (reminds) Icon.BELL else Icon.RECORD, wide = true,
        )
    }
    SideSheet(title, if (fixed) form.title() else "", foot = { save() }, width = FORM) {
        if (!fixed) ChoiceRow("Channel", form.channel?.title ?: "Choose", {
            open { ChannelPicker(form.channel?.key.orEmpty()) { tv.sheets.close(PICK); form = form.copy(channel = it) } }
        }, Modifier.focusName("own/channel", begins = form.channel == null))
        if (!form.runs) {
            if (form.nights == null) {
                val today = says.date(now)
                ChoiceRow("Day", says.day(form.day, today), {
                    open { Pick("Day", (0L..13L).map { today.plusDays(it) }, form.day, { says.day(it, today) }, { if (says.day(it, today) == says.short(it)) "" else says.short(it) }) { form = form.copy(day = it) } }
                }, Modifier.focusName("own/day", begins = form.channel != null))
            }
            val starts = if (reminds) "Time" else "Start time"
            // An alert cannot be set for a moment that has passed, so none is taken here either.
            val passed = { m: Int -> if (reminds) form.copy(from = m).wrong(says.zone, System.currentTimeMillis() / 1000, reminds = true).orEmpty() else "" }
            ChoiceRow(starts, says.ofDay(form.from), { open { Clock(starts, form.from, { says.ofDay(it) }, passed) { form = form.copy(from = it) } } }, Modifier.focusName("own/from", begins = form.nights != null))
        }
        if (!reminds) {
            ChoiceRow("Duration", Say.span(form.minutes * 60L), {
                open { Length(form.minutes, { "Ends at ${says.on(form.copy(minutes = it).stop(says.zone), form.start(says.zone))}" }) { form = form.copy(minutes = it) } }
            }, Modifier.focusName("own/long", begins = form.runs), "Ends at ${says.on(form.stop(says.zone), form.start(says.zone))}")
            // A rule that is there keeps repeating: "Never" would have made one recording and left the rule as it was. It is ended where that is said.
            if (!fixed) ChoiceRow("Repeat", form.nights?.let(Say::nights) ?: "Never", { open { Nights(form.nights, once = form.rule == 0L, title = "Repeat") { form = form.copy(nights = it) } } }, Modifier.focusName("own/again"), if (form.rule > 0) ENDS_ELSEWHERE else "")
        }
        if (!fixed) Entry(form.name, { form = form.copy(name = it) }, { form = form.copy(name = it) }, Modifier.padding(vertical = look.space.s4).focusName("own/name"), form.copy(name = "").title().let { if (it.isEmpty()) "Name" else "Name: $it" }, label = "Name: ")
        if (!reminds) {
            ChoiceRow("Start early", early(form.before), { open { Minutes("Start early", paddingChoices(BEFORE, form.before), form.before, { it, house -> sharedSays(it, house?.padStart) }) { form = form.copy(before = it) } } }, Modifier.focusName("own/before"))
            ChoiceRow("End late", early(form.after), { open { Minutes("End late", paddingChoices(AFTER, form.after), form.after, { it, house -> afterSays(it, house?.padStop, late) }) { form = form.copy(after = it) } } }, Modifier.focusName("own/after"), if (late && form.after == null) LATE_ABOUT else "")
            if (keeping.grown) SwitchRow(MUST, form.must, { form = form.copy(must = it) }, Modifier.focusName("own/must"), OwnTime.MUST_ABOUT)
        }
    }
}

private fun early(n: Int?) = when (n) {
    null -> "Default"
    0 -> "None"
    else -> Say.length(n)
}

/** Under "Default" in the list: what the household's setting comes to now. */
private fun sharedSays(chosen: Int?, shared: Int?): String =
    if (chosen != null || shared == null) "" else "Shared setting: ${if (shared == 0) "none" else Say.length(shared)}"

/** The same under "End late", in the list: what starts late in the evening and repeats gets ten minutes whatever the household has. */
internal fun afterSays(chosen: Int?, shared: Int?, late: Boolean): String = sharedSays(chosen, shared).let { if (it.isEmpty() || !late) it else "$it. $LATE_ABOUT" }

/** Only what repeats is given the ten minutes (internal/keep, lateStop), and late is what the household's clock says is late, not this TV's: one recording ends as the household has it. */
internal fun lateRepeat(form: OwnTime, screen: ZoneId, home: ZoneId, now: Long): Boolean =
    form.nights?.let { isLate(RuleClock.there(Wall(form.from, it), screen, home, now).at) } == true

/** The server's rule for a series that starts late in the evening (internal/keep/rule.go, lateStop): it gets ten minutes whatever is chosen for the household. */
internal const val LATE_ABOUT = "Late-night series get at least 10 extra minutes by default."
private fun isLate(householdMinutes: Int) = householdMinutes >= 22 * 60 || householdMinutes < 5 * 60

/** Only a rule by the clock has this form. */
private const val ENDS_ELSEWHERE = "To end this time slot, use Stop recording this time slot."

private val BEFORE = listOf(0, 1, 2, 5, 10, 15, 30)
private val AFTER = listOf(0, 1, 5, 10, 15, 30, 60, 120)

/** The server takes an airing for the rule from an hour before its time to an hour and a half after it (internal/keep). */
private const val AROUND = "Includes airings up to 1 hour earlier or 90 minutes later."

private const val MUST = "Record even if someone is watching"

/** Hours and minutes beside each other: Left and Right go between them, Up and Down turn them, OK is done. Nobody has to go through a hundred lines for a quarter past nine. [no]: why a time cannot be taken, "" when it can. */
@Composable
internal fun Clock(title: String, at: Int, say: (Int) -> String, no: (Int) -> String = { "" }, onDone: (Int) -> Unit) {
    val tv = LocalTv.current
    var now by remember { mutableStateOf(at) }
    val wrong = no(now)
    val done = {
        if (no(now).isEmpty()) {
            tv.sheets.close(PICK)
            onDone(now)
        }
    }
    SideSheet(title, say(now)) {
        Row(Modifier.fillMaxWidth().padding(vertical = look.space.s24), Arrangement.spacedBy(look.space.s12, Alignment.CenterHorizontally), Alignment.CenterVertically) {
            Wheel("own/hour", say(now).substringBefore(':'), "Hour ${say(now)}", true, { now = (now + it * 60).mod(24 * 60) }, done)
            Words(":", style = look.type.digits)
            Wheel("own/minute", "%02d".format(now % 60), "Minute ${now % 60}", false, { now = turnsMinutes(now, it) }, done)
            say(now).substringAfter(' ', "").let { half -> if (half.isNotEmpty()) Wheel("own/half", half, half, false, { now = (now + 12 * 60) % (24 * 60) }, done) }
        }
        if (wrong.isNotEmpty()) Words("$wrong.", Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.warn, lines = 2)
        Words(TURNS, Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2, lines = 3)
    }
}

/** How long: in steps of five minutes, with what that comes to. */
@Composable
internal fun Length(at: Int, say: (Int) -> String, onDone: (Int) -> Unit) {
    val tv = LocalTv.current
    var now by remember { mutableStateOf(at) }
    val done = {
        tv.sheets.close(PICK)
        onDone(now)
    }
    fun to(n: Int) { now = n.coerceIn(5, OwnTime.LONGEST) }
    SideSheet("Duration", say(now)) {
        Row(Modifier.fillMaxWidth().padding(vertical = look.space.s24), Arrangement.spacedBy(look.space.s12, Alignment.CenterHorizontally), Alignment.CenterVertically) {
            // Each unit stands under its wheel: beside it, "minutes" had no room in a sheet.
            val hours = if (now / 60 == 1) "hour" else "hours"
            val minutes = if (now % 60 == 1) "minute" else "minutes"
            Wheel("own/hours", "${now / 60}", "${now / 60} $hours", true, { to(now + it * 60) }, done, hours)
            Wheel("own/minutes", "%02d".format(now % 60), "${now % 60} $minutes", false, { to(turnsMinutes(now, it)) }, done, minutes)
        }
        Words(TURNS, Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.ink2, lines = 3)
    }
}

@Composable
private fun Wheel(name: String, shows: String, says: String, begins: Boolean, onTurn: (Int) -> Unit, onDone: () -> Unit, unit: String = "") {
    val turn by rememberUpdatedState(onTurn)
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s4)) {
        Drawing(Icon.UP, size = 14.dp, color = look.tones.ink3)
        Pressable(
            onDone,
            Modifier.focusName(name, begins).onKeyEvent { e ->
                val by = when (e.key) {
                    Key.DirectionUp -> 1
                    Key.DirectionDown -> -1
                    else -> return@onKeyEvent false
                }
                if (e.type == KeyEventType.KeyDown) turn(by)
                true
            },
            says = says, align = Alignment.Center,
        ) { focused ->
            Box(Modifier.background(if (focused) look.tones.glass4 else look.tones.glass2, RoundedCornerShape(look.space.control)).size(72.dp, 60.dp), Alignment.Center) { Words(shows, style = look.type.digitsSmall) }
        }
        Drawing(Icon.DOWN, size = 14.dp, color = look.tones.ink3)
        if (unit.isNotEmpty()) Words(unit, style = look.type.small, color = look.tones.ink2)
    }
}

/** Once, or on which days again. Days are ticked in and out, and the sheet stays until Back. Where there is no "once", the last day stays ticked: unticking it would mean either nothing or every day. */
@Composable
internal fun Nights(at: Set<Int>?, once: Boolean = true, sheet: String = PICK, title: String = "Days of the week", onChange: (Set<Int>?) -> Unit) {
    val tv = LocalTv.current
    var now by remember { mutableStateOf(at) }
    fun to(n: Set<Int>?) {
        now = n?.let { if (it.size == 7) emptySet() else it }
        onChange(now)
    }
    SideSheet(title, now?.let(Say::nights) ?: "Never") {
        if (once) ListRow("Never", { to(null); tv.sheets.close(sheet) }, Modifier.focusName("night/once", begins = now == null), chosen = now == null)
        ListRow("Every day", { to(emptySet()); tv.sheets.close(sheet) }, Modifier.focusName("night/all", begins = now?.isEmpty() == true), chosen = now?.isEmpty() == true)
        ListRow("Weekdays", { to(setOf(1, 2, 3, 4, 5)); tv.sheets.close(sheet) }, Modifier.focusName("night/week"), chosen = now == setOf(1, 2, 3, 4, 5))
        for (d in Say.NIGHTS) ListRow(Say.night(d), {
            val n = now.orEmpty()
            val next = if (d in n) n - d else n + d
            if (next.isNotEmpty()) to(next) else if (once) to(null) else tv.notices.say("Choose at least one day.")
        }, Modifier.focusName("night/$d", begins = now?.singleOrNull() == d), chosen = now?.contains(d) == true)
    }
}

/** Every channel of the list the arrows go through; a name typed or spoken finds the others. */
@Composable
fun ChannelPicker(at: String, onChoose: (Card) -> Unit) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var words by draft("words") { "" }
    var found by remember { mutableStateOf<List<Card>?>(null) }
    val lineup by hub.lineup.collectAsState() // it may still be on its way, and is asked for until it is here
    val all = remember(lineup) { lineup?.let { l -> generateSequence(l.first()) { l.beside(it.key, 1) }.take(l.size).toList() }.orEmpty() }
    // A search that was refused is no search that found nothing.
    var no by remember { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(words, again) {
        no = ""
        if (words.isBlank()) return@LaunchedEffect Unit.also { found = null }
        delay(250)
        when (val a = hub.client.search(words)) {
            is Good -> found = a.value.groups.firstOrNull { it.id == "channels" }?.cards.orEmpty()
            is Failed -> {
                found = null
                no = a.say
            }
        }
    }
    val list = if (no.isNotEmpty()) emptyList() else found ?: all
    // It opens where the channel is, with a few before it, and takes in the rest as somebody goes there: a sheet of four hundred rows would be slow to open.
    val here = list.indexOfFirst { it.key == at }.coerceAtLeast(0)
    SideSheet("Channel") {
        Entry(words, { words = it }, { words = it }, Modifier.padding(bottom = look.space.s4).focusName("channel/words"), "Search channels", Icon.SEARCH)
        if (no.isNotEmpty()) Unavailable(no) { again++ }
        else if (words.isNotBlank() && found == null) Waiting("Searching")
        else if (words.isBlank() && lineup == null) Waiting("Loading channels")
        else if (list.isEmpty()) Words(if (found != null) "No channel matches that name." else "Type or say a channel name.", Modifier.padding(look.space.s12), color = look.tones.ink2, lines = 2)
        androidx.compose.foundation.lazy.LazyColumn(Modifier.fillMaxWidth().height(400.dp), androidx.compose.foundation.lazy.rememberLazyListState((here - 2).coerceAtLeast(0))) {
            each(list, { it.key }) { i, c ->
                ListRow(c.title, { onChoose(c) }, Modifier.focusName("channel/${c.key}", begins = i == here), c.on?.title.orEmpty(), chosen = c.key == at, end = if (c.number > 0) "${c.number}" else "", before = { Plate(c.title, c.logo, c.plate, c.hue, 44.dp) })
            }
        }
    }
}

/** A show that is recorded every time it is on, whether or not that is today: by its name, and then the rule. */
@Composable
internal fun FindShow() {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    var words by draft("words") { "" }
    var found by remember { mutableStateOf<SeriesFind?>(null) }
    var no by remember { mutableStateOf("") }
    var again by remember { mutableIntStateOf(0) }
    LaunchedEffect(words, again) {
        no = ""
        if (words.trim().length < 2) return@LaunchedEffect
        delay(300)
        when (val a = hub.client.findSeries(words.trim())) {
            is Good -> found = a.value
            is Failed -> {
                found = null
                no = a.say
            }
        }
    }
    fun on(title: String, c: Card, at: String = "", names: List<String> = emptyList()) = tv.sheets.show(PICK) { RuleSheet(0, SeriesRule(c.key, title, at = at, names = names), c) }
    val now = System.currentTimeMillis() / 1000
    SideSheet("Record a series", "Choose a show and which episodes to record. You can enter a show even if it isn\u2019t in today\u2019s guide.") {
        Entry(words, { words = it }, { words = it }, Modifier.padding(vertical = look.space.s4).focusName("find/words", begins = true), "Show title", Icon.SEARCH)
        if (no.isNotEmpty()) Unavailable(no) { again++ }
        val f = found?.takeIf { words.trim().length >= 2 }
        if (f == null && no.isEmpty() && words.trim().length >= 2) Waiting("Searching the guide")
        f?.shows?.forEachIndexed { i, s ->
            ListRow(
                // Its page reads the rules itself, which may not have been read here yet.
                s.title, { if (s.series > 0) { tv.sheets.clear(); tv.open(tallylamp.core.pages.Page.Recorded("${s.series}")) } else on(s.title, s.channel, s.at, f.names) },
                Modifier.focusName("find/$i"),
                listOfNotNull(s.channel.title, if (s.series > 0) "already recorded" else s.next.takeIf { it > 0 }?.let { "next ${tv.keeping.says.at(it, now)}" }).joinToString(", "),
                before = { Plate(s.channel.title, s.channel.logo, s.channel.plate, s.channel.hue, 44.dp) },
            )
        }
        if (f != null) ListRow("Choose a channel for \"${f.title}\"", {
            tv.sheets.show("channel") { ChannelPicker("") { c -> tv.sheets.close("channel"); on(f.title, c, names = f.names) } }
        }, Modifier.focusName("find/other"), if (f.shows.isEmpty()) "Not in the guide yet. It is recorded when it airs." else "", icon = Icon.CHANNELS, subLines = 3)
    }
}

/** A rule: which nights, about when, repeats or not, how long episodes stay. What it would do stands under it in the house's own sentence, with the next dates, while somebody is still choosing. */
@Composable
internal fun RuleSheet(id: Long, first: SeriesRule, channel: Card?) {
    val tv = LocalTv.current
    val hub = tv.hub.value ?: return
    val keeping = tv.keeping
    val says = keeping.says
    // The rule is as the house keeps it, on the household's clock. What is shown and chosen is this screen's.
    var rule by draft("rule") { first }
    // A preview belongs to the choice it was made for: with another one it goes at once.
    var tried by remember(rule) { mutableStateOf<SeriesTry?>(null) }
    var wrong by remember(rule) { mutableStateOf("") }
    val now = System.currentTimeMillis() / 1000
    val home = keeping.home
    val shown = RuleClock.shown(rule, home, says.zone, now)
    val nights = shown?.nights ?: rule.nights.toSet()
    var asked by remember { mutableIntStateOf(0) }
    LaunchedEffect(rule, asked) {
        wrong = ""
        delay(200)
        when (val a = hub.client.trySeries(rule.sent())) {
            is Good -> { tried = a.value; wrong = "" }
            is tallylamp.core.house.Failed -> wrong = a.say
        }
    }
    val open = "rule/pick"
    fun <T> pick(title: String, of: List<T>, chosen: T, say: (T) -> String, about: String = "", onChoose: (T) -> Unit) = tv.sheets.show(PICK + open) {
        SideSheet(title, about) {
            of.forEachIndexed { i, o -> ListRow(say(o), { tv.sheets.close(PICK + open); onChoose(o) }, Modifier.focusName("pick/$i", begins = o == chosen), chosen = o == chosen) }
        }
    }
    val exists = tried?.exists?.takeIf { it > 0 && it != id }
    val foot: @Composable ColumnScope.() -> Unit = {
        val t = tried
        when {
            wrong.isNotEmpty() -> {
                Words(wrong, Modifier.padding(horizontal = look.space.s12), look.type.small, look.tones.warn, lines = 3)
                ListRow("Try again", { asked++ }, Modifier.focusName("rule/again"), icon = Icon.REFRESH)
            }
            t == null -> Waiting()
            else -> Words(if (exists != null) "This series is already recorded from this channel." else RuleClock.says(t.rule, t.say, channel?.title.orEmpty(), says, home, now), Modifier.padding(horizontal = look.space.s12), look.type.small, lines = 4)
        }
        Button(
            if (id > 0) "Save" else "Record series", {
                if (exists != null) {
                    tv.sheets.clear()
                    tv.open(tallylamp.core.pages.Page.Recorded("$exists"))
                } else if (id > 0 && rule == first) tv.sheets.clear()
                else keeping.save(id, first, rule) {
                    tv.sheets.clear()
                    if (id == 0L) tv.open(tallylamp.core.pages.Page.Recorded("${it.id}"))
                }
            },
            Modifier.padding(horizontal = 6.dp).focusName("rule/save"), Weight.LAST, Icon.RECORD, wide = true,
        )
    }
    SideSheet(rule.title, channel?.title.orEmpty(), foot = foot, width = FORM) {
        ChoiceRow("Days of the week", if (nights.isEmpty()) "Any" else Say.nights(nights), {
            tv.sheets.show(PICK + "n") { Nights(nights, once = false, sheet = PICK + "n") { rule = RuleClock.chosen(rule, shown?.at, it.orEmpty(), home, says.zone, now) } }
        }, Modifier.focusName("rule/nights", begins = true))
        val at = shown?.at
        val usual = remember { at ?: (20 * 60) }
        ChoiceRow("Start time", at?.let(says::ofDay) ?: "Any time", {
            pick("Start time", listOf(null) + (listOfNotNull(at, usual) + (0 until 24 * 60 step 30)).distinct().sorted(), at, { it?.let(says::ofDay) ?: "Any time" }, AROUND) { m -> rule = RuleClock.chosen(rule, m, nights, home, says.zone, now) }
        }, Modifier.focusName("rule/at"), if (at == null) "" else AROUND)
        SwitchRow("Include reruns", rule.every, { rule = rule.copy(every = it) }, Modifier.focusName("rule/every"))
        val stays = Stays.of(rule)
        ChoiceRow("Keep episodes", stays.label, { pick("Keep episodes", Stays.choices(stays), stays, { it.label }) { rule = rule.copy(keep = it.keep, keepN = it.n) } }, Modifier.focusName("rule/keep"))
        fun minutes(title: String, of: List<Int?>, chosen: Int?, says: (Int?, House?) -> String, onChoose: (Int?) -> Unit) = tv.sheets.show(PICK + open) { Minutes(title, of, chosen, says, PICK + open, onChoose) }
        ChoiceRow("Start early", early(rule.padStart), { minutes("Start early", paddingChoices(BEFORE, rule.padStart), rule.padStart, { it, house -> sharedSays(it, house?.padStart) }) { rule = rule.copy(padStart = it) } }, Modifier.focusName("rule/before"))
        val late = RuleClock.minutes(rule.at)?.let(::isLate) == true
        ChoiceRow("End late", early(rule.padStop), { minutes("End late", paddingChoices(AFTER, rule.padStop), rule.padStop, { it, house -> afterSays(it, house?.padStop, late) }) { rule = rule.copy(padStop = it) } }, Modifier.focusName("rule/after"), if (late && rule.padStop == null) LATE_ABOUT else "")
        SwitchRow(MUST, rule.must, { rule = rule.copy(must = it) }, Modifier.focusName("rule/must"), OwnTime.MUST_ABOUT)
        tried?.takeIf { wrong.isEmpty() }?.let { t ->
            val next = t.coming.take(3).joinToString(". ") { says.time(it.start, now) + if (it.sub.isNotEmpty()) ", ${it.sub}" else "" }.ifEmpty { says.written(t.waitTimed, t.wait, now) }
            Words(next, Modifier.padding(horizontal = look.space.s12, vertical = look.space.s8), look.type.small, look.tones.ink2, lines = 4)
        }
    }
}
