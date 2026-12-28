package tallylamp.tv.locks

import tallylamp.tv.frame.onAir
import tallylamp.tv.kit.LocalPanel
import androidx.compose.runtime.CompositionLocalProvider
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.tune.TunerState
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.frame.Layer
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalNow
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.frame.TakesKeys
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.FocusArea
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.PinPad
import tallylamp.tv.kit.Plate
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** The pad, over whatever is there. Back leaves, and everything is as it was. */
@Composable
internal fun LockPad(tv: Tv) {
    val desk = tv.locks
    val ask = desk.asks ?: return
    TakesKeys(null, Layer.SHEET + 2) { false }
    BackHandler { desk.leaves() }
    FocusArea(Modifier.fillMaxSize(), closed = true) {
        Box(Modifier.fillMaxSize().background(look.tones.veil), Alignment.Center) {
            Box(Modifier.background(look.tones.glass1, RoundedCornerShape(look.space.sheet)).padding(horizontal = look.space.s32, vertical = look.space.s24)) {
                CompositionLocalProvider(LocalPanel provides { desk.panel = it }) { key(ask) { PinPad(ask.title, desk::types, desk.wrong, desk.busy, ask.sub, desk.tries) } }
            }
        }
    }
}

/** Somebody pressed for a channel that is locked, wherever that was: the pad comes, and after the PIN the picture, without another press. */
@Composable
internal fun AsksForLocked(tv: Tv, hub: Hub) {
    val shut = hub.onAir().value.shut
    LaunchedEffect(shut) {
        if (shut == null) return@LaunchedEffect
        if (tv.locks.opens(LockDesk.CHANNELS, shut.key, shut.card?.title.orEmpty())) hub.tuner.unlocked() else hub.tuner.dismiss()
    }
}

/** A locked channel somebody came to with the arrows: which one it is, as every other says it, and that OK opens it. The arrows go on from here. */
@Composable
internal fun LockedStop(s: TunerState) {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val t = s.trouble ?: return
    val card = t.resume
    val tones = look.tones
    val name = card?.title?.ifEmpty { null } ?: "This channel"
    Box(Modifier.fillMaxSize().background(tones.glass0), Alignment.Center) {
        Column(Modifier.widthIn(max = 460.dp), Arrangement.spacedBy(look.space.s16), Alignment.CenterHorizontally) {
            if (card?.kind == "channel") Plate(name, card.logo, card.plate, card.hue, 176.dp) else Drawing(Icon.LOCK, size = 40.dp, color = tones.ink2)
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Words(if ((card?.number ?: 0) > 0) "${card!!.number}  $name" else name, style = look.type.title, align = TextAlign.Center, lines = 2)
                Words("Locked", color = tones.ink2)
            }
            Button("Enter the PIN", { tv.locks.opens(LockDesk.CHANNELS, t.key, name) { hub.tuner.unlocked() } }, Modifier.focusName("locked", begins = true), Weight.PRIMARY, Icon.LOCK)
            if (card?.kind == "channel") Words("Press Up or Down for other channels.", style = look.type.small, color = tones.ink2)
        }
    }
}

/** The pad's title before the app opens, which tests go by. */
internal const val PIN_TO_CONTINUE = "Enter a PIN to continue"

/** This TV asks for a PIN before it opens: the pad and the time, and nothing of the house behind it. */
@Composable
fun ClosedPage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val away by hub.away.collectAsState()
    val boot by hub.boot.collectAsState()
    var wrong by remember { mutableStateOf("") }
    var tries by remember { mutableIntStateOf(0) }
    var busy by remember { mutableStateOf(false) }
    val clock = remember(boot?.prefs?.clock24) { tallylamp.core.words.Say(boot?.prefs?.clock24 == true) }
    // What a try without the server said of it is over once it is heard again.
    LaunchedEffect(away == null) { if (away == null) wrong = "" }
    // Beside each other, so that a reminder in the corner covers no key of the pad.
    Row(Modifier.fillMaxSize().padding(horizontal = look.space.gutterX, vertical = look.space.gutterY), verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.weight(1f), Alignment.Center) {
            // Without the house nobody can say whether a PIN is right. It is asked again by itself, and until then this says why nothing goes on.
            PinPad(PIN_TO_CONTINUE, { pin ->
                busy = true
                tv.scope.launch {
                    val no = hub.toldOfTheStart() ?: hub.client.unlock(pin, LockDesk.APP) as? Failed
                    if (no == null) hub.greet() else {
                        wrong = no.say
                        tries++
                    }
                    busy = false
                }
            }, wrong.ifEmpty { away?.say.orEmpty() }, busy, tries = tries)
        }
        Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) {
            Words(clock.clock(LocalNow.current), style = look.type.digits)
            Words(clock.shortDate(LocalNow.current), style = look.type.head, color = look.tones.ink2)
        }
    }
}
