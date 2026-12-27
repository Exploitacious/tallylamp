package tallylamp.tv.launcher

import android.content.ContentProviderOperation
import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.OperationApplicationException
import android.database.Cursor
import android.graphics.Bitmap
import android.graphics.Canvas
import android.media.tv.TvContract
import android.media.tv.TvContract.Channels
import android.media.tv.TvContract.PreviewPrograms
import android.media.tv.TvContract.WatchNextPrograms
import android.net.Uri
import android.os.RemoteException
import android.util.Log
import java.io.IOException
import tallylamp.core.launcher.Changes
import tallylamp.core.launcher.Kept
import tallylamp.core.launcher.Kind
import tallylamp.core.launcher.Line
import tallylamp.core.launcher.Place
import tallylamp.core.launcher.Tile
import tallylamp.core.launcher.Tiles
import tallylamp.core.launcher.changes
import tallylamp.core.launcher.weights
import tallylamp.tv.MainActivity
import tallylamp.tv.R
import tallylamp.tv.box.TAG

/**
 * The box's own list of what apps have to show on its home screen (Android's TvContract), as far as it is ours: an app sees and writes only what it has put there. Everything here waits for another
 * process, so none of it is for the main thread.
 */
internal class Listing(private val app: Context) {
    private val box = app.contentResolver

    /** What stands there now, null on a box that has no such list. */
    fun read(): Map<Place, List<Line>>? = guarded { mapOf(Place.NEXT to lines(WatchNextPrograms.CONTENT_URI, NEXT), Place.ROW to lines(PreviewPrograms.CONTENT_URI, ROW)) }

    /**
     * Makes both places say what [kept] has, but for the tiles in [leave]. All of it is one step for the box, so no launcher sees half of it. False when the box would not have it, and [stop] is asked at
     * the last moment: somebody else may be there by now.
     */
    fun write(kept: Kept, has: Map<Place, List<Line>>, leave: Set<String>, stop: () -> Boolean): Boolean = guarded {
        val there = has.mapValues { (_, lines) -> lines.filter { it.key !in leave } }
        val tiles = Tiles(kept.tiles.next.filter { it.key !in leave }, kept.tiles.row.filter { it.key !in leave })
        val row = if (tiles.row.isEmpty()) 0 else channel()
        // What somebody has put there by hand says what it says in the row. Of what kind it is and when that was is the box's.
        val byHand = there.getValue(Place.NEXT).filter { it.shown }.map { it.key }.let { keys -> kept.added.filter { it.key in keys }.associate { it.key to says(it, kept) } }
        val next = changes(there.getValue(Place.NEXT), byHand + tiles.next.associate { it.key to says(it, kept) + mapOf(WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE to "${if (it.next) WatchNextPrograms.WATCH_NEXT_TYPE_NEXT else WatchNextPrograms.WATCH_NEXT_TYPE_CONTINUE}", WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS to "${it.watched * 1000}") })
        val had = there.getValue(Place.ROW).filter { it.shown }.associateBy { it.key }
        val heavy = weights(tiles.row.map { had[it.key]?.says?.get(PreviewPrograms.COLUMN_WEIGHT)?.toIntOrNull() })
        val ours = changes(there.getValue(Place.ROW), tiles.row.withIndex().associate { (i, it) -> it.key to says(it, kept) + mapOf(PreviewPrograms.COLUMN_CHANNEL_ID to "$row", PreviewPrograms.COLUMN_WEIGHT to "${heavy[i]}") })
        val all = steps(WatchNextPrograms.CONTENT_URI, next) + steps(PreviewPrograms.CONTENT_URI, ours)
        if (all.isEmpty() || stop()) return@guarded all.isEmpty()
        box.applyBatch(TvContract.AUTHORITY, ArrayList(all))
        Log.i(TAG, "launcher: ${next.new.size + ours.new.size} new, ${next.changed.size + ours.changed.size} changed, ${next.gone.size + ours.gone.size} gone")
        true
    } == true

    private fun lines(of: Uri, columns: Array<String>): List<Line> = checkNotNull(box.query(of, columns, null, null, null)) { "no list" }.use { c -> c.each { Line(getLong(0), getString(2).orEmpty(), getInt(1) != 0, (2 until columns.size).associate { columns[it] to getString(it) }) } }

    private fun <T> Cursor.each(what: Cursor.() -> T): List<T> = buildList { while (moveToNext()) add(what()) }

    private fun steps(of: Uri, it: Changes): List<ContentProviderOperation> =
        it.gone.map { ContentProviderOperation.newDelete(ContentUris.withAppendedId(of, it)).build() } +
            it.changed.map { (row, says) -> ContentProviderOperation.newUpdate(ContentUris.withAppendedId(of, row)).withValues(values(says)).build() } +
            it.new.map { ContentProviderOperation.newInsert(of).withValues(values(it)).build() }

    private fun values(says: Map<String, String?>) = ContentValues().apply { for ((column, it) in says) put(column, it) }

    /**
     * Column by column, in the box's words for it. What is not known is empty, or a launcher would say "0 min". That something is live is not said: Google's launcher then lays a sign over the hour at which
     * it ends, and the picture has its lamp already.
     */
    private fun says(t: Tile, kept: Kept): Map<String, String?> {
        fun some(n: Long) = if (n > 0) "$n" else null
        val type = when (t.kind) {
            Kind.FILM -> PreviewPrograms.TYPE_MOVIE
            Kind.SHOW -> PreviewPrograms.TYPE_TV_SERIES
            Kind.EPISODE -> PreviewPrograms.TYPE_TV_EPISODE
            // One that has no number would be "Season nothing".
            Kind.RECORDING -> if (t.season > 0) PreviewPrograms.TYPE_TV_EPISODE else PreviewPrograms.TYPE_MOVIE
            Kind.CHANNEL, Kind.PROGRAM -> PreviewPrograms.TYPE_CHANNEL
            Kind.GAME -> PreviewPrograms.TYPE_EVENT
        }
        return mapOf(
            PreviewPrograms.COLUMN_INTERNAL_PROVIDER_ID to t.key,
            PreviewPrograms.COLUMN_TYPE to "$type",
            PreviewPrograms.COLUMN_TITLE to t.title,
            PreviewPrograms.COLUMN_SHORT_DESCRIPTION to t.about,
            PreviewPrograms.COLUMN_SEASON_DISPLAY_NUMBER to some(t.season.toLong()),
            PreviewPrograms.COLUMN_EPISODE_DISPLAY_NUMBER to some(t.number.toLong()),
            PreviewPrograms.COLUMN_EPISODE_TITLE to t.name.ifEmpty { null },
            PreviewPrograms.COLUMN_RELEASE_DATE to some(t.year.toLong()),
            PreviewPrograms.COLUMN_DURATION_MILLIS to some(t.secs * 1000),
            PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS to some(t.at * 1000),
            PreviewPrograms.COLUMN_POSTER_ART_ASPECT_RATIO to "${PreviewPrograms.ASPECT_RATIO_16_9}",
            PreviewPrograms.COLUMN_POSTER_ART_URI to kept.pictures[t.key]?.let { TilePictures.uri(app, it.name).toString() },
            PreviewPrograms.COLUMN_INTENT_URI to OpensActivity.intent(app, kept.tokens.getValue(t.key)).toUri(Intent.URI_INTENT_SCHEME),
        )
    }

    // ---- the row itself ----

    /** Our one row, by the box's number for it. It is made once and stays, also with nothing in it, which no launcher shows: one that was taken away comes back only when somebody adds it by hand. */
    private fun channel(): Long {
        val had = box.query(Channels.CONTENT_URI, arrayOf(Channels._ID, Channels.COLUMN_INTERNAL_PROVIDER_ID), null, null, null)?.use { c -> c.each { getLong(0) to getString(1) } }.orEmpty().firstOrNull { it.second == NAME }?.first
        if (had != null) return had
        val made = box.insert(
            Channels.CONTENT_URI,
            ContentValues().apply {
                put(Channels.COLUMN_TYPE, Channels.TYPE_PREVIEW)
                put(Channels.COLUMN_DISPLAY_NAME, app.getString(R.string.app_name))
                put(Channels.COLUMN_INTERNAL_PROVIDER_ID, NAME)
                put(Channels.COLUMN_APP_LINK_INTENT_URI, Intent(app, MainActivity::class.java).toUri(Intent.URI_INTENT_SCHEME))
            },
        )?.let(ContentUris::parseId) ?: throw IllegalStateException("the box made no row")
        logo(made)
        // The first row of an app is shown without anybody being asked, and where a launcher does ask, it asks once.
        TvContract.requestChannelBrowsable(app, made)
        return made
    }

    private fun logo(of: Long) {
        val it = Bitmap.createBitmap(LOGO, LOGO, Bitmap.Config.ARGB_8888)
        Canvas(it).run {
            drawColor(app.getColor(R.color.icon_ground))
            checkNotNull(app.getDrawable(R.drawable.logo)).apply { setBounds(-LOGO / 6, -LOGO / 6, LOGO + LOGO / 6, LOGO + LOGO / 6) }.draw(this) // the drawing leaves room for a mask of the box's own
        }
        try {
            box.openOutputStream(TvContract.buildChannelLogoUri(of))?.use { out -> it.compress(Bitmap.CompressFormat.PNG, 100, out) }
        } catch (e: IOException) {
            Log.w(TAG, "launcher: the row has no logo", e) // it has the app's own beside it on most launchers
        }
    }

    /** A box without such a list, or one that takes away the right to write there, is one without tiles, and no reason for the app to end. */
    private fun <T> guarded(what: () -> T): T? = try {
        what()
    } catch (e: SecurityException) {
        null.also { Log.w(TAG, "launcher: this box does not let us", e) }
    } catch (e: IllegalArgumentException) {
        null.also { Log.w(TAG, "launcher: this box has no such list", e) }
    } catch (e: IllegalStateException) {
        null.also { Log.w(TAG, "launcher: this box has no such list", e) }
    } catch (e: OperationApplicationException) {
        null.also { Log.w(TAG, "launcher: not written", e) }
    } catch (e: RemoteException) {
        null.also { Log.w(TAG, "launcher: not written", e) }
    } catch (e: android.database.SQLException) {
        null.also { Log.w(TAG, "launcher: not written", e) }
    }

    private companion object {
        const val NAME = "tallylamp"
        const val LOGO = 320

        /** The first two are the box's: its number of a line, and whether somebody has taken it off. The rest is held against what it should say, and begins with what we call it. */
        val BOTH = arrayOf(
            PreviewPrograms._ID, PreviewPrograms.COLUMN_BROWSABLE,
            PreviewPrograms.COLUMN_INTERNAL_PROVIDER_ID, PreviewPrograms.COLUMN_TYPE, PreviewPrograms.COLUMN_TITLE, PreviewPrograms.COLUMN_SHORT_DESCRIPTION, PreviewPrograms.COLUMN_SEASON_DISPLAY_NUMBER,
            PreviewPrograms.COLUMN_EPISODE_DISPLAY_NUMBER, PreviewPrograms.COLUMN_EPISODE_TITLE, PreviewPrograms.COLUMN_RELEASE_DATE, PreviewPrograms.COLUMN_DURATION_MILLIS, PreviewPrograms.COLUMN_LAST_PLAYBACK_POSITION_MILLIS,
            PreviewPrograms.COLUMN_POSTER_ART_ASPECT_RATIO, PreviewPrograms.COLUMN_POSTER_ART_URI, PreviewPrograms.COLUMN_INTENT_URI,
        )
        val NEXT = BOTH + arrayOf(WatchNextPrograms.COLUMN_WATCH_NEXT_TYPE, WatchNextPrograms.COLUMN_LAST_ENGAGEMENT_TIME_UTC_MILLIS)
        val ROW = BOTH + arrayOf(PreviewPrograms.COLUMN_CHANNEL_ID, PreviewPrograms.COLUMN_WEIGHT)
    }
}
