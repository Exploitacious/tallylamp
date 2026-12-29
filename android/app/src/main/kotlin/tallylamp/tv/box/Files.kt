package tallylamp.tv.box

import android.os.SystemClock
import android.util.Log
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import tallylamp.core.browse.Looked
import tallylamp.core.house.CookieStore
import tallylamp.core.pages.LeftAt
import tallylamp.core.settings.Kept
import tallylamp.core.settings.SettingsFile
import tallylamp.core.tune.Remembered
import tallylamp.core.tune.TuneClock
import tallylamp.core.tune.TuneMemory
import tallylamp.core.wire.Home

const val TAG = "Tallylamp"

/** What the box remembers is written so that an older app can still read what a newer one wrote, and the other way round. */
private val json = Json {
    ignoreUnknownKeys = true
    coerceInputValues = true
}

/** All of a file or none of it: the power of a box is cut whenever somebody pulls the plug. */
internal fun writeWhole(file: File, text: String) {
    val part = File(file.path + ".part")
    FileOutputStream(part).use {
        it.write(text.encodeToByteArray())
        it.fd.sync()
    }
    if (!part.renameTo(file)) throw IOException("${file.name} cannot be put in its place")
}

/**
 * One small thing in a file of its own. Reading is done once, as the app starts; a write does not hold up whoever asks for it, and of several that wait only the newest is done. A file
 * that cannot be read is as if there was none: the app starts, and says so in the log.
 */
class SmallFile<T : Any>(private val file: File, private val type: KSerializer<T>, scope: CoroutineScope) {
    private val next = Channel<T>(Channel.CONFLATED)

    init {
        scope.launch(Dispatchers.IO) {
            for (it in next) try {
                writeWhole(file, json.encodeToString(type, it))
            } catch (e: IOException) {
                Log.w(TAG, "${file.name} is not written", e) // a full disk. What is in memory holds, and the next change tries again
            }
        }
    }

    fun read(): T? = try {
        if (file.exists()) json.decodeFromString(type, file.readText()) else null
    } catch (e: IOException) {
        Log.w(TAG, "${file.name} cannot be read", e)
        null
    } catch (e: SerializationException) {
        Log.w(TAG, "${file.name} is damaged", e)
        null
    }

    fun write(it: T) {
        next.trySend(it)
    }

    /** At once and on this thread, for what has to be on the disk before anything else is done. False when it is not. A file is written in one of the two ways, never in both. */
    fun writeNow(it: T): Boolean = try {
        writeWhole(file, json.encodeToString(type, it))
        true
    } catch (e: IOException) {
        Log.w(TAG, "${file.name} is not written", e)
        false
    }
}

/** Which house this app belongs to, and who was on this screen last, so that it can start before the house has answered. */
@Serializable
data class Known(
    val address: String = "",
    /** The profile that is on this screen, "" when nobody was chosen. */
    val person: String = "",
    /** The list the arrows go through, of each person: a scope of the guide. */
    val lists: Map<String, String> = emptyMap(),
    /** The person is a child, the settings were locked here, and the app asked for a PIN before it opened: what the house said last, for as long as it has not answered. */
    val kid: Boolean = false,
    val locked: Boolean = false,
    val closed: Boolean = false,
    /** A PIN has opened here what the house locked, until the app starts again. */
    val opened: Boolean = false,
    /** Somebody watches privately on this screen, as the house said last. Not what. It stays here until the house has heard that it is over. */
    val private: Boolean = false,
    /** How often each hint was shown. */
    val hints: Map<String, Int> = emptyMap(),
    /** The version of an update that somebody has put off. */
    val update: Long = 0,
    /** The version somebody is putting in: the app that starts after that comes to the front again, as it was. */
    val updating: Long = 0,
) {
    val list: String get() = lists[person].orEmpty()
}

/**
 * Everything the app keeps on the box, in a directory that no backup takes along: the sign-in is as good as the household's password on this screen, and a copy of it has no business in
 * somebody's cloud. What a person chose is in the house besides.
 */
class BoxFiles(private val dir: File, private val scope: CoroutineScope) {
    init {
        dir.mkdirs()
    }

    val known = SmallFile(File(dir, "house.json"), Known.serializer(), scope)
    val left = SmallFile(File(dir, "left.json"), LeftAt.serializer(), scope)

    /** What stood side by side last, by person: LastSet. */
    val beside = SmallFile(File(dir, "beside.json"), MapSerializer(String.serializer(), ListSerializer(String.serializer())), scope)

    /** What this TV has to remind of, so that it does so also without the house. */
    val reminders = SmallFile(File(dir, "reminders.json"), tallylamp.core.remind.Remembered.serializer(), scope)

    /** What stands on the box's home screen, and what is known about the things there. */
    val launcher = SmallFile(File(dir, "launcher.json"), tallylamp.core.launcher.Kept.serializer(), scope)
    val launcherFacts = SmallFile(File(dir, "launcher-facts.json"), tallylamp.core.launcher.Facts.serializer(), scope)

    val settings = object : SettingsFile {
        private val file = SmallFile(File(dir, "settings.json"), Kept.serializer(), scope)
        override fun read() = file.read()
        override fun write(it: Kept) = file.write(it)
    }

    /** Written at once and on the thread that has it: a sign-in that is lost is a TV that has to be let in again. */
    val cookies = object : CookieStore {
        private val file = File(dir, "sign-in")

        /** What holds, also when it could not be written: a full disk is no reason to ask for a code again before the app starts anew. */
        @Volatile private var here: String? = null
        override fun read(): String? = here ?: if (file.exists()) file.readText() else null
        override fun write(text: String) {
            here = text
            try {
                writeWhole(file, text)
            } catch (e: IOException) {
                Log.w(TAG, "the sign-in is not written", e)
                throw e // the client keeps it for whoever has words for that (HouseClient.unkept)
            }
        }
    }

    val signedIn: Boolean get() = !cookies.read().isNullOrEmpty()

    /** Another house: nothing of the last one goes along. */
    fun forgetSignIn() = try {
        cookies.write("")
    } catch (e: IOException) {
        Unit // it is in the log, and what is in memory holds
    }

    /** Home as it was, and what was looked for: of each person. */
    fun home(who: String) = SmallFile(File(dir, "home-${plain(who)}.json"), Home.serializer(), scope)
    fun looked(who: String) = SmallFile(File(dir, "looked-${plain(who)}.json"), Looked.serializer(), scope)

    private fun plain(who: String) = who.filter { it.isLetterOrDigit() || it == '-' || it == '_' }

    /** One file for each person. */
    val memory = object : TuneMemory {
        private val files = HashMap<String, SmallFile<Remembered>>()
        private fun of(who: String) = files.getOrPut(who) { SmallFile(File(dir, "been-${plain(who)}.json"), Remembered.serializer(), scope) }
        override fun read(who: String) = of(who).read()
        override fun write(who: String, it: Remembered) = of(who).write(it)
    }
}

/** The clocks of the box. */
object BoxClock : TuneClock {
    override val now get() = SystemClock.elapsedRealtime()
    override val wall get() = System.currentTimeMillis()
}
