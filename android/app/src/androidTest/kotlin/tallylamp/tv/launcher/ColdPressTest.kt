package tallylamp.tv.launcher

import android.content.Intent
import android.media.tv.TvContract.PreviewPrograms
import android.media.tv.TvContract.WatchNextPrograms
import android.net.Uri
import android.view.KeyEvent.KEYCODE_HOME
import java.io.File
import org.junit.Test
import tallylamp.core.settings.All
import tallylamp.tv.Hands
import tallylamp.tv.House

/**
 * Leaves an evening on the box's home screen, and what stands there in a file, for app/evening.sh -t: that ends the app, presses the tiles from outside, and looks at what comes up in a process of its
 * own each time.
 */
class ColdPressTest {
    @get:org.junit.Rule
    val ring = tallylamp.tv.Hands.WhenItFails()

    @Test
    fun leavesTiles() {
        val house = House()
        house.comeIn()
        house.forgetsAll()
        val films = house.ask { browse("films", mapOf("sort" to "title")) }.cards.filter { !it.inHouse && "4K" !in it.badges }
        house.watched(films[0].key, 60.0, 12)
        house.ask { watchlist(films[3].key, true) }
        val channel = house.channels()[0]
        house.ask { favorite(channel.key, true) }
        house.open()
        Hands.onMain { house.tv.settings.choose(All.ThisTv.hints, false) }
        val was = house.tv.launcher.times
        Hands.shell("input keyevent $KEYCODE_HOME")
        Hands.until("the launcher has it") { house.tv.launcher.times > was }

        fun intent(of: Uri, key: String): String = house.app.contentResolver.query(of, arrayOf(PreviewPrograms.COLUMN_INTERNAL_PROVIDER_ID, PreviewPrograms.COLUMN_INTENT_URI), null, null, null)!!.use { c ->
            generateSequence { if (c.moveToNext()) c.getString(0) to c.getString(1) else null }.first { it.first.endsWith("/$key") }.second
        }
        val film = intent(WatchNextPrograms.CONTENT_URI, films[0].key)
        val strange = Intent.parseUri(film, Intent.URI_INTENT_SCHEME).apply { data = Uri.parse("tallylamp://tile/${"0".repeat(32)}") }.toUri(Intent.URI_INTENT_SCHEME)
        @Suppress("DEPRECATION") File(house.app.externalMediaDirs.first(), "shots").apply { mkdirs() }.resolve("tiles.txt").writeText(
            listOf("film|${films[0].key}|${films[0].title}|$film", "channel|${channel.key}|${channel.title}|${intent(PreviewPrograms.CONTENT_URI, channel.key)}", "page|${films[3].key}|${films[3].title}|${intent(PreviewPrograms.CONTENT_URI, films[3].key)}", "strange|||$strange")
                .joinToString("\n", postfix = "\n"),
        )
        Thread.sleep(3000) // the end of an instrumentation is the end of the process, and the last word about a place is on its way
    }
}
