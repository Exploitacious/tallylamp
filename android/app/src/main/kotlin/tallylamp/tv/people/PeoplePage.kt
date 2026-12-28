package tallylamp.tv.people

import tallylamp.tv.kit.Answer
import tallylamp.tv.kit.Trouble
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.wire.Profile
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Drawing
import tallylamp.tv.kit.Face
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.PinPad
import tallylamp.tv.kit.Pressable
import tallylamp.tv.kit.Waiting
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** Whom somebody meant to switch to as they opened this page (Settings, Profiles). */
internal var meant: String? = null

/** Who is watching: faces, and a pad for a PIN only where somebody has one. */
@Composable
fun PeoplePage() {
    val tv = LocalTv.current
    val hub = LocalHub.current
    val boot by hub.boot.collectAsState()
    val away by hub.away.collectAsState()
    var asks by remember { mutableStateOf<Profile?>(null) }
    var wrong by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    val people = boot?.profiles.orEmpty()

    fun choose(who: Profile, pin: String = "") {
        if (busy) return
        busy = true
        tv.scope.launch { // not the page's to cancel once it is asked: the house may have done it
            val no = hub.choose(who.id, pin)
            busy = false
            when {
                no == null -> tv.answeredWho()
                (no as? Failed.Refused)?.code == "pin_needed" -> asks = who
                asks != null -> wrong = no.say
                else -> tv.notices.say(no.say, tallylamp.tv.kit.Notices.Kind.WARN)
            }
        }
    }
    androidx.compose.runtime.LaunchedEffect(people) {
        val them = people.firstOrNull { it.id == meant } ?: return@LaunchedEffect
        meant = null
        if (them.hasPin) asks = them else choose(them)
    }
    androidx.activity.compose.BackHandler(asks != null) {
        asks = null
        wrong = ""
    }
    Box(Modifier.fillMaxSize(), Alignment.Center) {
        val who = asks
        when {
            who != null -> PinPad("Enter ${who.name}'s PIN", { choose(who, it) }, wrong, busy)
            people.isEmpty() -> away?.let { Trouble(it.say, listOf(Answer("Try again", icon = Icon.REFRESH) { hub.greet() })) } ?: Waiting("Loading profiles")
            else -> Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s32)) {
                Words("Who's watching?", style = look.type.display)
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s32)) {
                    val now = boot?.profile?.id ?: tv.known.person
                    for ((i, p) in people.withIndex()) {
                        val begins = p.id == now || i == 0 && people.none { it.id == now }
                        Column(Modifier.width(104.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s12)) {
                            Pressable({ if (p.hasPin) asks = p else choose(p) }, Modifier.focusName("person/${p.id}", begins), radius = 48.dp, lift = true, says = p.name) {
                                Face(p, 96.dp)
                                // On the face, where a long name cannot push it away.
                                if (p.hasPin) Box(Modifier.align(Alignment.BottomEnd).padding(6.dp).size(24.dp).background(look.tones.glass3, CircleShape), Alignment.Center) { Drawing(Icon.LOCK, size = 14.dp, color = look.tones.ink1) }
                            }
                            Words(p.name, style = if (p.name.length > 9) look.type.label else look.type.head, lines = 2, align = TextAlign.Center)
                        }
                    }
                }
            }
        }
    }
}
