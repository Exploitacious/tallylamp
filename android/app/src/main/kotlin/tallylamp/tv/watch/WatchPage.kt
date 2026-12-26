package tallylamp.tv.watch

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.keys.Action
import tallylamp.core.keys.Key
import tallylamp.core.keys.KeyOutcome
import tallylamp.core.keys.Place
import tallylamp.core.keys.bent
import tallylamp.core.pages.Page
import tallylamp.core.settings.All
import tallylamp.core.tune.Phase
import tallylamp.core.tune.TunerState
import tallylamp.tv.box.BoxClock
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.guide.ChannelsOver
import tallylamp.tv.guide.ListAt
import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Empty
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.QuestionSheet
import tallylamp.tv.kit.SevenBars
import tallylamp.tv.kit.Trouble
import tallylamp.tv.kit.TuningCard
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.rememberBars
import tallylamp.tv.look.look

/**
 * The picture, and over it as little as there can be: which channel it is for a moment, a question about the line, and why nothing plays. The banner, the bar, the lists and the menus
 * of SCREENS come in this package.
 */
@Composable
fun WatchPage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val s by hub.tuner.state.collectAsState()
    val asks = s.question != null || s.trouble != null || s.card == null
    var list by remember { mutableStateOf<Pair<ListAt, Boolean?>?>(null) }
    TakesKeys(if (asks) null else Place.WATCHING) { run ->
        val opens = LISTS[run.action]
        if (opens != null) list = opens
        opens != null || takes(tv, hub, s, run)
    }
    BackHandler(s.question != null || s.trouble != null) {
        hub.tuner.dismiss()
        if (hub.tuner.state.value.card == null) tv.back()
    }
    Box(Modifier.fillMaxSize()) {
        val tuning = s.tuning
        val old = hub.lineup.collectAsState().value
        // A run through the channels keeps the last picture and a strip; the card is for what takes longer, and for what begins on a black screen.
        var long by remember(tuning?.since) { mutableStateOf(false) }
        val glass by tv.player.state.collectAsState()
        LaunchedEffect(tuning?.since) {
            delay(if (glass.old) 3000 else 300)
            long = true
        }
        val name = s.passing ?: s.card
        when {
            s.question != null -> LineQuestion(hub, s)
            s.trouble != null -> Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) { TroubleOf(tv, hub, s) }
            s.card == null -> NothingOn(tv, hub, s)
            tuning != null && long && s.passing == null -> TuningCard(s.card!!.title, tuning, { BoxClock.now }, sub = (old?.get(s.card!!.key) ?: s.card)?.on?.title.orEmpty())
            else -> Strip(tv, hub, s, name!!.let { old?.get(it.key) ?: it })
        }
        list?.let { (at, beside) -> ChannelsOver({ list = null }, at, beside) }
        s.typed?.let { typed ->
            Column(Modifier.align(Alignment.TopEnd).padding(look.space.gutterX, look.space.gutterY).background(look.tones.over).padding(look.space.s16), horizontalAlignment = Alignment.End) {
                Words(typed.digits, style = look.type.digits)
                Words(if (typed.none) "No channel has this number" else typed.matches.firstOrNull()?.title.orEmpty(), style = look.type.body, color = look.tones.ink2)
            }
        }
    }
}

/** The lists over the picture (tallylamp.tv.guide), by the action a key was given. Null: over it or beside it, as the settings say. */
private val LISTS = mapOf(
    Action.CHANNELS_OVER to (ListAt.CHANNELS to null), Action.CHANNELS_BESIDE to (ListAt.CHANNELS to true), Action.GROUPS_OVER to (ListAt.GROUPS to null), Action.GROUPS_BESIDE to (ListAt.GROUPS to true),
    Action.SCHEDULE_OVER to (ListAt.PROGRAMS to null), Action.SCHEDULE_BESIDE to (ListAt.PROGRAMS to true),
)

private fun takes(tv: Tv, hub: Hub, s: TunerState, run: KeyOutcome.Run): Boolean {
    val past = s.place.live?.let { it.ends > 0 } == true
    val does = bent(run.action, run.key, run.press, tv.running, past, tv.settings.now)
    return when {
        // Back is Back, whatever the table opens with it: from a film it goes to the page the film was started from.
        run.key == Key.BACK && does == Action.GUIDE_BESIDE -> tv.back().let { true }
        does == run.action -> false
        else -> tv.keys.does(does, run.repeat)
    }
}

/** What is on, for some seconds after it changes: the plate, the name, the program, and the bars while it is on its way. */
@Composable
private fun Strip(tv: Tv, hub: Hub, s: TunerState, card: tallylamp.core.wire.Card) {
    val settings by tv.settings.state.collectAsState()
    var fresh by remember { mutableStateOf(true) }
    LaunchedEffect(card.key, s.tuning == null) {
        fresh = true
        if (s.tuning != null || s.passing != null) return@LaunchedEffect
        settings[All.Banner.seconds].let { if (it > 0) delay(it * 1000L) }
        fresh = false
    }
    val say = s.waiting ?: if (s.paused) "Paused" else null
    if (!fresh && say == null) return
    val tones = look.tones
    val space = look.space
    Box(Modifier.fillMaxSize(), Alignment.BottomStart) {
        Row(
            Modifier.fillMaxWidth().background(Brush.verticalGradient(listOf(tones.over.copy(alpha = 0f), tones.over))).padding(start = space.gutterX, end = space.gutterX, top = space.s48, bottom = space.gutterY),
            Arrangement.spacedBy(space.s16), Alignment.Bottom,
        ) {
            val channel = card.kind == "channel" || card.kind == "event"
            if (channel) Plate(card.title, card.logo, card.plate, card.hue, 96.dp)
            Column(Modifier.weight(1f), Arrangement.spacedBy(space.s4)) {
                Row(horizontalArrangement = Arrangement.spacedBy(space.s12), verticalAlignment = Alignment.CenterVertically) {
                    Words(if (card.number > 0) "${card.number}  ${card.title}" else if (channel) card.title else card.sub, style = look.type.label, color = tones.overInk2)
                    s.tuning?.let { SevenBars(rememberBars(it) { BoxClock.now }) }
                }
                Words(s.program?.t ?: card.on?.title ?: card.title, style = look.type.display, color = tones.overInk)
                if (say != null) Words(say, color = tones.overInk2)
            }
        }
    }
}

/** Somebody else has the line. The words are the server's, and so are the choices; one that ends another's picture takes two presses. */
@Composable
private fun LineQuestion(hub: Hub, s: TunerState) {
    val q = s.question ?: return
    val asking = q.askingUntil != null
    val answers = q.conflict.options.map { o ->
        Answer(if (q.armed == o.id) o.confirm else o.label, o.note, o.primary) { hub.tuner.choose(o.id) }
    }
    QuestionSheet(
        q.conflict.title, if (asking) "Asking them. It takes 20 seconds at most." else q.conflict.body,
        if (asking) listOf(Answer("Never mind") { hub.tuner.dismiss() }) else answers.ifEmpty { listOf(Answer("OK") { hub.tuner.dismiss() }) },
    )
}

@Composable
private fun TroubleOf(tv: Tv, hub: Hub, s: TunerState) {
    val t = s.trouble ?: return
    val first = t.options.map { o -> Answer(if (t.armed == o.id) o.confirm else o.label) { hub.tuner.choose(o.id) } }
        .ifEmpty { listOfNotNull(t.resume?.let { Answer(if (t.code == "stopped") "Go on" else "Try again", icon = Icon.REFRESH) { hub.tuner.resume() } }) }
    Trouble(t.say, (first + Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) }).take(2), title = t.resume?.title.orEmpty())
}

/** The app came up with nothing on, or somebody stopped it. */
@Composable
private fun NothingOn(tv: Tv, hub: Hub, s: TunerState) = Box(Modifier.fillMaxSize().background(look.tones.glass0), Alignment.Center) {
    val left = s.left
    if (left != null) Empty("Go on with ${left.title}?", "It waits where you left it.", icon = Icon.PLAY, answer = Answer("Resume", icon = Icon.PLAY) { hub.tuner.resume() })
    else if (s.phase == Phase.IDLE) Empty("Nothing is on", "Pick a channel in the guide.", icon = Icon.TV, answer = Answer("Guide", icon = Icon.GUIDE) { tv.open(Page.Guide) })
}
