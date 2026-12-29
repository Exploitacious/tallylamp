package tallylamp.tv.words

import android.util.Base64
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChangedBy
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import tallylamp.core.house.Answer
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.watch.languageOf
import tallylamp.core.wire.Session
import tallylamp.core.wire.Subtitle
import tallylamp.core.wire.SubtitleUpload
import tallylamp.core.wire.Subtitles
import tallylamp.tv.box.Hub
import tallylamp.tv.box.Tv
import tallylamp.tv.kit.Notices

/**
 * The subtitles the house keeps for the film or the episode that is on: which there are, also when a phone or the house itself adds one while it plays, and what somebody does about them here. The
 * player shows them beside the picture ([tallylamp.player.TvPlayer.lay]), so none of it is seen in the film.
 */
class WordsDesk(private val tv: Tv) {
    /** What the house says there is; null until then, and while nothing is on that can have any. */
    var kept by mutableStateOf<Subtitles?>(null)
        private set

    /** Why they could not be read, while that is so. */
    var no by mutableStateOf<Failed?>(null)
        private set

    fun again() {
        val hub = tv.hub.value ?: return
        no = null
        tv.scope.launch { asks(hub) }
    }

    /** Taken away here, and the house is told in a moment. */
    var gone by mutableStateOf(emptySet<Long>())
        private set

    /** Somebody has a phone in the hand to send one: what comes next is what they wait for. */
    var awaited by mutableStateOf(false)

    private var on: Session? = null

    /** As each was when this began. What has changed since is read again, and what has not is left alone. */
    private val began = HashMap<Long, Subtitle>()

    /** The film or the episode that is on, by its key. */
    val title: String? get() = on?.key

    init {
        tv.scope.launch {
            tv.hub.collectLatest { hub ->
                begins(null)
                hub?.tuner?.state?.map { s -> s.session?.takeIf { it.kind == "film" || it.kind == "episode" } }?.distinctUntilChangedBy { it?.id }?.collectLatest { s ->
                    begins(s)
                    if (s == null) return@collectLatest
                    asks(hub)
                    // The house says it by the key of the film, and for an episode by that of its show.
                    hub.changed.collect { if (it == "title:${s.key.substringBefore('/')}" || it == "all") asks(hub) }
                }
            }
        }
    }

    private fun begins(s: Session?) {
        if (s?.key != on?.key) {
            kept = null
            no = null
            gone = emptySet()
            began.clear()
        }
        on = s
    }

    private suspend fun asks(hub: Hub) {
        val s = on ?: return
        val answer = hub.client.subtitles(s.key)
        if (on?.id != s.id) return
        no = answer as? Failed
        val it = (answer as? Good)?.value ?: return // what came with the session is there all the same
        val had = kept?.items?.map { i -> i.id }
        kept = it
        shows()
        if (awaited && had != null) it.items.lastOrNull { i -> i.id !in had }?.let { new ->
            awaited = false
            tv.sheets.close(FROM_FILE)
            reads(new)
        }
    }

    private fun shows() {
        val s = on ?: return
        val items = kept?.items.orEmpty().filter { it.id !in gone }
        tv.player.lay(s.id, items.map { i -> i to if (began.getOrPut(i.id) { i } == i) "" else "${i.shift}/${i.lines}/${i.name}/${i.lang}" })
    }

    /** Switches one on that is here, and the house remembers its language for the next time. */
    fun reads(it: Subtitle) {
        val track = tv.player.state.value.tracks.firstOrNull { t -> t.id == trackOf(it.id) } ?: return
        tv.watch.read(track)
        // A sheet of subtitles that is open has its check on it by now.
        if (tv.sheets.all.none { s -> s.id == "watch/SUBTITLES" || s.id == "words/find" }) tv.notices.say("${languageOf(it.lang).ifEmpty { it.name }} subtitles are on", Notices.Kind.GOOD)
    }

    /** One more, wherever it comes from: it is tried at once. */
    suspend fun adds(key: String? = title, ask: suspend (Hub, title: String) -> Answer<Subtitle>): Failed? {
        val hub = tv.hub.value ?: return null
        if (key == null) return null
        val new = when (val a = ask(hub, key)) {
            is Good -> a.value
            is Failed -> return a
        }
        hub.did("title:${key.substringBefore('/')}")
        // The app that chose the file stood in front of this one, and the film is on its way back.
        withTimeoutOrNull(BACK) { while (title != key || tv.player.state.value.tracks.isEmpty()) delay(200) } ?: return null
        kept = kept?.let { k -> k.copy(items = k.items.filter { it.id != new.id } + new) }
        shows()
        reads(new)
        return null
    }

    private var picked: String? = null

    /** An app of the box is asked for a file, for this title: whatever is on when it answers. */
    internal fun picksFor(title: String) {
        picked = title
    }

    /** The file that was chosen there. */
    suspend fun file(name: String, data: ByteArray): Failed? {
        val text = withContext(Dispatchers.Default) { Base64.encodeToString(data, Base64.NO_WRAP) }
        return adds(picked) { hub, key -> hub.client.addSubtitles(key, SubtitleUpload(name, "", text)) } // its name mostly says which language it is in, and else it is taken for theirs
    }

    /** It leaves the film at once and the house in a moment, unless somebody presses the same line again. */
    fun removes(it: Subtitle) {
        if (it.id in gone) {
            gone = gone - it.id
            return shows()
        }
        val hub = tv.hub.value ?: return
        val key = title ?: return
        gone = gone + it.id
        shows()
        tv.scope.launch {
            delay(UNDO)
            if (it.id !in gone) return@launch
            val no = hub.client.removeSubtitles(it.id) as? Failed
            if (no != null) tv.notices.say(no.say, Notices.Kind.WARN) else kept = kept?.let { k -> k.copy(items = k.items.filter { i -> i.id != it.id }) }
            gone = gone - it.id
            shows()
            hub.did("title:${key.substringBefore('/')}")
        }
    }

    companion object {
        /** The sheet that shows a phone where to send one. */
        internal const val FROM_FILE = "words/file"

        /** Milliseconds in which it can be taken back, as everywhere (Notices). */
        internal const val UNDO = 6000L

        /** Milliseconds a film has to come back in after another app was in front. */
        private const val BACK = 20_000L
        fun trackOf(id: Long) = "beside:house/$id"
    }
}
