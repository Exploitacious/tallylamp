package tallylamp.core.house

import java.io.IOException
import java.net.Inet4Address
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.channels.ProducerScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.channelFlow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.launch
import okhttp3.HttpUrl

/** A Tallylamp that answered. [state] as in Boot: "setup" is one that nobody has set up yet. */
data class FoundHouse(val address: HttpUrl, val state: String)

/**
 * The addresses beside [own] that are worth knocking at: those of its own network, and never more than the 254 around it. A house on a public address
 * is not looked for, and neither is one in a network that is not ours.
 */
fun neighbours(own: InetAddress, prefix: Int): List<InetAddress> {
    if (own !is Inet4Address || !own.isSiteLocalAddress) return emptyList()
    val bytes = own.address
    val mine = bytes.fold(0L) { n, b -> n shl 8 or (b.toLong() and 0xFF) }
    val size = 1L shl (32 - prefix.coerceIn(24, 32))
    val first = mine / size * size
    if (size < 4) return emptyList()
    return (first + 1 until first + size - 1).filter { it != mine }
        // The ones close to the lower end first, where routers and servers mostly are.
        .map { n -> InetAddress.getByAddress(byteArrayOf((n shr 24).toByte(), (n shr 16).toByte(), (n shr 8).toByte(), n.toByte())) }
}

/**
 * Knocks once at the port Tallylamp listens on, everywhere at a time, and asks whoever opens for its name. 254 addresses take two seconds and about as many small packets.
 * It is done while somebody looks at the page that says so, and at no other time.
 */
@OptIn(ExperimentalCoroutinesApi::class)
fun findHouses(at: List<InetAddress>, port: Int = HouseClient.PORT, patienceMs: Int = 500, on: CoroutineDispatcher = Dispatchers.IO.limitedParallelism(64)): Flow<FoundHouse> = channelFlow {
    for (address in at) launch { if (opens(address, port, patienceMs)) ask(address, port) }
}.flowOn(on)

private fun opens(address: InetAddress, port: Int, patienceMs: Int): Boolean = try {
    Socket().use { it.connect(InetSocketAddress(address, port), patienceMs) }
    true
} catch (_: IOException) {
    false // nobody there, or nobody who listens: that is what nearly all of them say
}

private suspend fun ProducerScope<FoundHouse>.ask(address: InetAddress, port: Int) {
    val url = HttpUrl.Builder().scheme("http").host(checkNotNull(address.hostAddress)).port(port).build()
    isHouse(url)?.let { send(it) }
}

/** Whether a Tallylamp lives at this address. Null when something else does, or nobody. */
suspend fun isHouse(address: HttpUrl): FoundHouse? =
    ((HouseClient(address, CookiesInMemory()).boot() as? Good)?.value)?.takeIf { it.name == "Tallylamp" }?.let { FoundHouse(address, it.state) }

/** The server a new box goes to without being told: the only one there is, unless somebody [asked] to choose another or is [typed]ing an address. */
fun takenByItself(found: List<FoundHouse>, asked: Boolean, typed: String): FoundHouse? = found.singleOrNull().takeIf { !asked && typed.isEmpty() }
