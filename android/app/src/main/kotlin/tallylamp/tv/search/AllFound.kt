package tallylamp.tv.search

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import tallylamp.core.browse.LongList
import tallylamp.core.browse.id
import tallylamp.core.house.Failed
import tallylamp.core.house.HouseClient
import tallylamp.core.house.map
import tallylamp.core.wire.Card
import tallylamp.tv.cards.CardTile
import tallylamp.tv.cards.Form
import tallylamp.tv.cards.LocalActs
import tallylamp.tv.cards.PosterTile
import tallylamp.tv.frame.LocalHub
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.LocalFocusMemory
import tallylamp.tv.kit.focusName
import tallylamp.tv.look.look
import tallylamp.tv.settings.goSoon

/** All that a search finds of one kind, however many there are: what is in sight and a little around it. */
internal class AllOfAKind(private val client: HouseClient, private val scope: CoroutineScope, private val kind: String, private val words: String, private val all: Boolean, first: List<Card>, total: Int) {
    var version by mutableIntStateOf(0)
        private set
    private val list = LongList<Card, Unit>(PAGE, 6) { version++ }
    private val jobs = HashMap<Int, Job>()
    private var seen = 0..0

    /** Why a page of them did not come; its places are empty until it has. */
    val no get() = list.no
    fun again() = sees(seen.first, seen.last)

    /** What the search has shown of them is there in the first frame, and so is how many there are. */
    private val known = first
    val total = maxOf(total, first.size)
    operator fun get(i: Int): Card? = list[i] ?: known.getOrNull(i)

    fun sees(first: Int, last: Int) {
        seen = first..last
        for (page in list.sees(first, last)) if (list.asks(page)) jobs[page] = scope.launch {
            val answer = client.searchAll(kind, words, page * PAGE, PAGE, all).map { r -> r.groups.firstOrNull { it.id == kind }.let { Triple(it?.total ?: 0, it?.cards.orEmpty(), null as Unit?) } }
            list.came(page, answer)
            if (answer is Failed.Unreachable) delay(2.seconds)
            if (answer !is Failed || answer is Failed.Unreachable) sees(seen.first, seen.last)
        }
    }

    private companion object {
        const val PAGE = 60
    }
}

/** The whole of one kind, in lines as wide as the page has room for. It begins with what stood on the shelf. */
@Composable
internal fun AllFound(kind: String, words: String, all: Boolean, first: List<Card>, total: Int, press: (Card) -> Unit) {
    val acts = LocalActs.current
    val hub = LocalHub.current
    val scope = rememberCoroutineScope()
    val list = remember(hub, kind, words, all) { AllOfAKind(hub.client, scope, kind, words, all, first, total) }
    list.version
    val poster = kind != "channels"
    val across = if (poster) 5 else 3
    val state = rememberLazyListState()
    LaunchedEffect(list) { snapshotFlow { state.layoutInfo.visibleItemsInfo.let { v -> (v.firstOrNull()?.index ?: 0) * across to ((v.lastOrNull()?.index ?: 0) + 1) * across } }.collect { (a, b) -> list.sees(a, b) } }
    // Whoever came from the end of the shelf is on the first of them, which was there already. Whoever comes back from one of them is on that one, as everywhere.
    val memory = LocalFocusMemory.current
    LaunchedEffect(list) { if (memory?.last == "$kind/$MORE") memory.goSoon("$kind/${first[0].id}") }
    val space = look.space
    LazyColumn(Modifier.fillMaxSize(), state, PaddingValues(top = 5.dp, bottom = space.s48), verticalArrangement = Arrangement.spacedBy(space.s16)) {
        list.no?.let { item("no") { ListRow("Try again", list::again, Modifier.focusName("$kind/again"), it.say, icon = Icon.REFRESH) } }
        // A line is known by its place: the same card may come twice from the house, and none of them is asked to move.
        items((list.total + across - 1) / across) { n ->
            Row(Modifier.padding(start = space.s12), Arrangement.spacedBy(space.s12)) {
                for (i in n * across until minOf((n + 1) * across, list.total)) {
                    val c = list[i]
                    val here = Modifier.focusName("$kind/${c?.takeIf { i < first.size }?.id ?: "#$i"}")
                    if (c == null) Box(Modifier.width(if (poster) POSTER else Form.CHANNEL.width).height(ROOM))
                    else if (poster) PosterTile(c, POSTER, { press(c) }, { acts.menu(c) }, here) else CardTile(c, Form.CHANNEL, { press(c) }, { acts.menu(c) }, here)
                }
            }
        }
    }
}

private val POSTER: Dp = 98.dp
private val ROOM = 100.dp
