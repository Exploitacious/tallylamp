package tallylamp.tv.people

import android.content.Context
import androidx.activity.compose.BackHandler
import android.net.ConnectivityManager
import android.os.Build
import android.provider.Settings.Global
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import java.net.InetAddress
import kotlinx.coroutines.launch
import okhttp3.HttpUrl
import tallylamp.core.house.FoundHouse
import tallylamp.core.house.HouseClient
import tallylamp.core.house.PairStep
import tallylamp.core.house.findHouses
import tallylamp.core.house.isHouse
import tallylamp.core.house.neighbours
import tallylamp.core.house.pairing
import tallylamp.core.house.takenByItself
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Standing
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Button
import tallylamp.tv.kit.Entry
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.QrCode
import tallylamp.tv.kit.Weight
import tallylamp.tv.kit.Words
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look

/** The first two steps of a new box: which house, and being let in by somebody who already is. Nothing is typed when the house is on the same network. */
@Composable
fun PairingPage() {
    val tv = LocalTv.current
    val hub by tv.hub.collectAsState()
    var another by remember { mutableStateOf(false) }
    Box(Modifier.fillMaxSize().padding(horizontal = look.space.gutterX, vertical = look.space.gutterY), Alignment.Center) {
        val house = hub
        // Whoever pressed "Change server" by mistake finds the code again: the same one, which a phone may be typing by now. So it is asked for here, and goes on while another server is looked for.
        val pairing = house?.let { asksToBeLetIn(it) }
        BackHandler(house != null && another) { another = false }
        if (house == null || pairing == null || another) FindHouse(asked = another) { address ->
            another = false
            tv.belongsTo(address)
        } else LetIn(house, pairing) { another = true }
    }
}

/** The code this TV is let in by, and what became of the last question about it. */
private class Pairing {
    var step by mutableStateOf<PairStep?>(null)
    var code by mutableStateOf<PairStep.Code?>(null)
}

@Composable
private fun asksToBeLetIn(hub: Hub): Pairing {
    val context = LocalContext.current
    val standing by hub.standing.collectAsState()
    val pairing = remember(hub) { Pairing() }
    LaunchedEffect(hub, standing == Standing.SignedOut) {
        if (standing != Standing.SignedOut) return@LaunchedEffect
        hub.client.pairing(nameOf(context)).collect {
            pairing.step = it
            if (it is PairStep.Code) pairing.code = it
            if (it is PairStep.In) hub.came(it.boot)
        }
    }
    return pairing
}

@Composable
private fun FindHouse(/** Somebody pressed "Change server": they choose, also when there is one. */ asked: Boolean, onHouse: (HttpUrl) -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val found = remember { mutableStateListOf<FoundHouse>() }
    var looking by remember { mutableStateOf(true) }
    var typed by rememberSaveable { mutableStateOf("") } // still there when the window is made anew
    var say by remember { mutableStateOf("") }

    var times by remember { mutableIntStateOf(0) }
    LaunchedEffect(times) {
        looking = true
        val own = ownNetwork(context)
        if (own != null) findHouses(neighbours(own.first, own.second)).collect { house -> if (found.none { it.address == house.address }) found += house }
        looking = false
        takenByItself(found, asked, typed)?.let { onHouse(it.address) } // there is nothing to choose
    }
    fun go(text: String) {
        typed = text
        val tries = HouseClient.addresses(text)
        say = if (tries.isEmpty()) "That isn't an address. It looks like 192.168.1.5 or tallylamp.local." else "Connecting. This may take up to 15 seconds."
        scope.launch {
            for (address in tries) isHouse(address)?.let { return@launch onHouse(it.address) }
            if (tries.isNotEmpty()) say = "No Tallylamp answers there. Check the address, and that this TV is on your home network."
        }
    }
    Column(Modifier.widthIn(max = 480.dp), Arrangement.spacedBy(look.space.s16)) {
        Words("Connect to your Tallylamp server", style = look.type.display, lines = 2)
        Words(if (looking) "Searching the local network…" else if (found.isEmpty()) "No server was found on this network. Type its address, the one you open in a browser." else "Choose your server, or type its address.", color = look.tones.ink2, lines = 3)
        for ((i, h) in found.withIndex()) ListRow(h.address.host, { onHouse(h.address) }, Modifier.focusName("house/${h.address}", begins = i == 0), if (h.state == "setup") "Not set up yet" else "Tallylamp", icon = Icon.HOUSE)
        Entry(typed, { typed = it }, ::go, Modifier.focusName("address", begins = found.isEmpty()), "Address, such as 192.168.1.5", Icon.GLOBE, address = true)
        // The server may be starting, or this box have come into the network only now.
        if (!looking) ListRow("Search again", { times++ }, Modifier.focusName("again"), icon = Icon.REFRESH)
        Words(say, color = look.tones.ink2, lines = 3)
    }
}

/** Our address in the network of the house, and how large that is. */
private fun ownNetwork(context: Context): Pair<InetAddress, Int>? {
    val net = context.getSystemService(ConnectivityManager::class.java)
    return net.getLinkProperties(net.activeNetwork)?.linkAddresses?.firstOrNull { it.address is java.net.Inet4Address && it.address.isSiteLocalAddress }?.let { it.address to it.prefixLength }
}

/** What this box is called until a grown-up calls it something else (Settings, This TV). */
private fun nameOf(context: Context): String = Global.getString(context.contentResolver, Global.DEVICE_NAME)?.ifBlank { null } ?: Build.MODEL

@Composable
private fun LetIn(hub: Hub, pairing: Pairing, another: () -> Unit) {
    val standing by hub.standing.collectAsState()
    val away by hub.away.collectAsState()
    val step = pairing.step
    val code = pairing.code
    val host = hub.address.host + (if (hub.address.port == 80 || hub.address.port == 443) "" else ":${hub.address.port}") + hub.address.encodedPath.trimEnd('/')
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(look.space.s24)) {
        when {
            standing == Standing.NotSetUp -> {
                Words("Your server isn't set up yet", style = look.type.display)
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s32), verticalAlignment = Alignment.CenterVertically) {
                    QrCode(hub.address.toString(), 176.dp, "The address of your Tallylamp")
                    Words("Set it up first: scan this with a phone, or open $host in a browser. This TV then continues by itself.", Modifier.widthIn(max = 320.dp), lines = 6)
                }
                LaunchedEffect(Unit) { while (true) { kotlinx.coroutines.delay(4000); hub.greet() } }
            }
            code != null -> code?.let { c ->
                Words("Pair this TV", style = look.type.display)
                Row(horizontalArrangement = Arrangement.spacedBy(look.space.s32), verticalAlignment = Alignment.CenterVertically) {
                    QrCode(c.at.toString(), 184.dp, "Code to scan with a signed-in phone")
                    Column(Modifier.widthIn(max = 340.dp), Arrangement.spacedBy(look.space.s16)) {
                        Words("Scan with a signed-in phone, or open $host/pair on it and enter this code:", lines = 4)
                        Words(c.code.chunked(3).joinToString(" "), style = look.type.digits)
                        Words((step as? PairStep.Trouble)?.why?.say ?: "This TV then continues by itself.", color = look.tones.ink2, lines = 3)
                    }
                }
            }
            else -> Words((step as? PairStep.Trouble)?.why?.say ?: away?.say ?: "Connecting to $host", style = look.type.head, lines = 3, align = TextAlign.Center)
        }
        Button("Change server", another, Modifier.focusName("another", begins = true), Weight.QUIET, Icon.GLOBE)
    }
}
