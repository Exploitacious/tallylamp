package tallylamp.core.guide

import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import java.io.File
import java.io.FileOutputStream
import java.io.IOException

/** Rises when the file's shape changes; another version's file is not read. */
private const val FORMAT = 1

/** A file much larger than anything written here is not ours. */
private const val MOST_BYTES = 16L * 1024 * 1024

@Serializable
data class SnapshotPage(
    val rows: Int,
    val block: Long,
    val channels: List<ChannelRow>,
    val programs: List<List<Program>>,
)

/** The pages of one list around the moment it was saved. */
@Serializable
data class GuideSnapshot(
    val scope: String,
    val savedAt: Long,
    val total: Int,
    val version: Long = 0,
    val first: Long = 0,
    val last: Long = 0,
    val pages: List<SnapshotPage> = emptyList(),
    val format: Int = 0,
    /** What the house called it, when it was given whole (GuideSync.tag): asked with that again, it says whether it is still true. */
    val tag: String = "",
)

/**
 * The guide's one file on the box, so that the grid is there before the network. It only saves a wait: a
 * file that is missing, broken or from another version is left alone and says why. Reads and writes block;
 * call them off the main thread.
 */
object GuideFile {
    class Read(val snapshot: GuideSnapshot?, val problem: String?)

    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = false
    }

    /** Writes beside the file and moves it into place, so that a box losing power leaves the old one. */
    fun write(file: File, snapshot: GuideSnapshot) {
        val text = json.encodeToString(GuideSnapshot.serializer(), snapshot.copy(format = FORMAT))
        val part = File(file.path + ".part")
        FileOutputStream(part).use { out ->
            out.write(text.toByteArray())
            out.fd.sync()
        }
        if (!part.renameTo(file)) {
            part.delete()
            throw IOException("could not move the saved guide into place: ${file.name}")
        }
    }

    fun read(file: File): Read {
        if (!file.exists()) return Read(null, null)
        val saved = try {
            if (file.length() > MOST_BYTES) return Read(null, "the saved guide is too large to be ours")
            json.decodeFromString(GuideSnapshot.serializer(), file.readText())
        } catch (e: IOException) {
            return Read(null, "the saved guide could not be read: ${e.message}")
        } catch (e: SerializationException) {
            return Read(null, "the saved guide is damaged")
        } catch (e: IllegalArgumentException) {
            return Read(null, "the saved guide is damaged")
        }
        if (saved.format != FORMAT) return Read(null, "the saved guide is from another version")
        if (saved.pages.any { it.channels.size != it.programs.size || it.channels.size > PAGE_ROWS }) {
            return Read(null, "the saved guide is damaged")
        }
        return Read(saved, null)
    }
}
