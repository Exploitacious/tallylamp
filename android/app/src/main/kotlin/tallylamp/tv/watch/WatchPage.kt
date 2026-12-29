package tallylamp.tv.watch

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.testTag
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import tallylamp.core.words.Say
import tallylamp.core.keys.Key
import tallylamp.core.pages.Running
import tallylamp.core.settings.All
import tallylamp.core.settings.BannerLook
import tallylamp.core.settings.Edge
import tallylamp.core.tune.TunerState
import tallylamp.core.watch.After
import tallylamp.core.watch.Shows
import tallylamp.core.wire.Card
import tallylamp.player.Phase
import tallylamp.player.PlayerState
import tallylamp.tv.box.BoxClock
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.guide.ChannelsOver
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.SeeThroughGlass
import tallylamp.tv.kit.TuningCard
import tallylamp.tv.look.look
import tallylamp.tv.play.isOnlyHeard
import tallylamp.tv.pictures.SmallOver

/**
 * The picture, and over it what somebody asked for: the banner, the bar, a list, a question. What lies there and what a key does with it is [WatchDesk]'s; this draws it.
 *
 * Nothing in here waits for the house before it answers a key. What the banner says of the next channel is in memory (Hub.lineup), and the rest is filled in.
 */
@Composable
fun WatchPage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.watch
    val s by hub.tuner.state.collectAsState()
    val end = desk.after as? After.Over
    // Where a channel does not come, and where nothing is on, somebody goes on from there as from any other: OK is for the button, and the arrows, the digits and the list are what they always are.
    val open = end == null && s.question == null && (s.card == null || s.trouble?.let { isChannel(it.resume?.kind) } == true)
    val asks = !open && (s.question != null || s.trouble != null || end != null)
    // Two answers stand beside each other, and then Left and Right are for those.
    val two = (s.trouble?.options?.size ?: 0) > 1 || s.card == null && desk.slept == null && s.left != null
    val keeps = if (!open || s.typed != null) emptySet() else if (two) setOf(Key.OK, Key.BACK, Key.LEFT, Key.RIGHT) else setOf(Key.OK, Key.BACK)
    TakesKeys(if (asks) null else desk.place(s), leaves = keeps) { run -> desk.takes(run) }
    val leaves = {
        val missed = s.trouble?.let { isChannel(it.resume?.kind) } == true // before that is taken away
        hub.tuner.dismiss()
        if (hub.tuner.state.value.card == null) tv.back(missed)
    }
    BackHandler(s.question != null || s.trouble != null, leaves)
    DisposableEffect(desk) { onDispose { desk.leaves() } }
    Box(Modifier.fillMaxSize()) {
        SmallOver() // under everything else that lies over the picture
        when {
            s.question != null -> Asked("question") {
                // Behind it is one thing: what is asked about, and not the picture of something else.
                if (s.question!!.target.key != s.target?.key) Box(Modifier.fillMaxSize().background(look.tones.glass0))
                LineQuestion(s, leaves)
            }
            // Under a list there is only the last picture, dimmed: half of a card would be a riddle.
            s.trouble != null && desk.list != null -> Box(Modifier.fillMaxSize().background(look.tones.veil))
            s.trouble != null -> Asked("trouble") { TroubleOf(s, leaves) }
            s.card == null -> Asked("nothing", desk.list == null) { NothingOn(s) }
            end != null -> Asked("end") { TheEnd(s, end) }
            else -> OverPicture(s, s.card!!)
        }
        if (s.question == null && end == null) desk.list?.let { ChannelsOver(it, desk::closeList) }
        Digits(s)
        if (desk.list == null) Facts(s) // they would lie over its words
    }
}

/**
 * Something that has to be answered, in the place of what lies over the picture. The page has nothing that could have the focus until this comes, and this takes it as it does: nobody
 * presses OK into nothing.
 */
@Composable
private fun Asked(name: String, free: Boolean = true, content: @Composable BoxScope.() -> Unit) {
    val page = LocalFocusMemory.current
    key(name) { FocusArea(Modifier.fillMaxSize(), active = free && page?.open != false, content = content) }
}

private fun isChannel(kind: String?) = kind == "channel" || kind == "event"

@Composable
private fun BoxScope.OverPicture(s: TunerState, on: Card) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val desk = tv.watch
    val player by tv.player.state.collectAsState()
    val lineup by hub.lineup.collectAsState()
    val settings by tv.settings.state.collectAsState()
    val tuning = s.tuning
    // A run through the channels keeps the last picture and the banner; the card is for what takes longer, and for what begins on a black screen.
    var long by remember(tuning?.since) { mutableStateOf(false) }
    LaunchedEffect(tuning?.since) {
        // The tuner is ahead of the player here: what is on the glass is still the last channel, which plays on.
        delay(if (dark(tv.player.state.value)) 300 else CARD_AFTER)
        long = true
    }
    if (player.isOnlyHeard) OnlySound(s, lineup?.get(on.key) ?: on, alone = desk.over.shows == Shows.NOTHING || tv.sheets.any)
    // A bar that is up stays, and says itself that something is on its way. A card in its place would leave the keys with a bar that nobody sees, and OK would press it.
    val covers = desk.over.shows != Shows.BAR
    // Nobody pressed for what comes back by itself, so there is no card that calls for attention: the picture of the title, and one line.
    if (covers && tuning != null && s.passing == null && tuning.again && tv.running == Running.TITLE && dark(player)) return ComesBack(on, tuning.say.ifEmpty { "Resuming where you left off" })
    if (covers && tuning != null && long && s.passing == null && desk.looks == null) return TuningCard(desk.times.called(on), if (tuning.at > 0) tuning.copy(say = "Going to ${desk.times.clock(tuning.at)}") else tuning, { BoxClock.now }, sub = if (Say.byChannel(on)) "" else (lineup?.get(on.key) ?: on).on?.title.orEmpty())

    val card = desk.looks ?: s.passing ?: on
    val shows = desk.over.shows
    // A sheet is for what is seen or heard: while it is there the picture is all there is beside it.
    val free = !tv.sheets.any && desk.list == null
    val low = settings[All.Banner.edge] == Edge.BOTTOM || shows == Shows.BAR
    val still = look.move.still
    var high by remember { mutableIntStateOf(0) }
    if (tv.sheets.any) tallylamp.tv.words.BesideTheWords()
    val lies = settings[All.Banner.look] == BannerLook.CARD
    // Whether the banner is on the screen is not what was asked for last: after Back or its time it fades for a moment more, and words that came down with the word would cross it.
    val seen = remember { MutableTransitionState(false) }
    seen.targetState = shows != Shows.NOTHING && free
    val there = seen.currentState || seen.targetState
    // The ramp begins as a shade that may be crossed; a card has its glass so far inside of what holds it.
    val clears = tallylamp.tv.words.wordsClearOf(if (there) high else 0, low, if (lies) look.space.gutterY - look.space.s8 else 28.dp)
    AnimatedVisibility(
        seen, Modifier.align(if (low) Alignment.BottomStart else Alignment.TopStart).testTag("banner").onSizeChanged { high = it.height; clears(it.height) },
        enter = fadeIn(tween(if (still) 0 else 100)), exit = fadeOut(tween(if (still) 0 else 200)),
    ) {
        Lies(low, lies) {
            val title = tv.running == Running.TITLE && desk.looks == null
            if (title) TitleBanner(s, card) else ChannelBanner(s, lineup?.get(card.key) ?: card, desk.looks != null, still = shows == Shows.BAR || desk.over.asked)
            if (shows == Shows.BAR) BarRows(s)
        }
    }
    if (shows == Shows.NOTHING && free) Mark(s)
    if (shows != Shows.BAR && free) {
        if (desk.dozes != null) Dozes() else (desk.after as? After.Offer)?.let { NextUp(it) }
    }
    if (shows != Shows.BANNER) CornerClock()
}

/** What the banner lies on: a soft ramp across the picture, or a card of its own. */
@Composable
private fun Lies(low: Boolean, card: Boolean, content: @Composable () -> Unit) {
    val space = look.space
    val on = look.tones.over
    if (card) return Column(
        Modifier.padding(horizontal = space.gutterX - space.s8, vertical = space.gutterY - space.s8).fillMaxWidth().background(on, RoundedCornerShape(space.sheet)).padding(space.s16), Arrangement.spacedBy(space.s16),
    ) { SeeThroughGlass(content = content) }
    val rise = 64.dp
    val ramp = with(LocalDensity.current) { rise.toPx() }.let { high ->
        // Dark enough under the first line also over snow, and gone long before the middle of the picture, however much stands on it.
        remember(on, high) { Brush.verticalGradient(0f to on.copy(alpha = 0f), 0.5f to on.copy(alpha = on.alpha * 0.45f), 1f to on, endY = high) }
    }
    Column(
        Modifier.fillMaxWidth().then(if (low) Modifier else Modifier.graphicsLayer { scaleY = -1f }).background(ramp).then(if (low) Modifier else Modifier.graphicsLayer { scaleY = -1f })
            .padding(start = space.gutterX, end = space.gutterX, top = if (low) rise + space.s4 else space.gutterY, bottom = if (low) space.gutterY else rise + space.s4),
        Arrangement.spacedBy(space.s16),
    ) { SeeThroughGlass(content = content) }
}

/** There is no picture that somebody could go on looking at. */
private fun dark(p: PlayerState) = p.phase == Phase.IDLE || p.phase == Phase.OPENING && !p.old

/** Milliseconds after which a channel that is still not there is worth a card of its own. */
private const val CARD_AFTER = 3000L
