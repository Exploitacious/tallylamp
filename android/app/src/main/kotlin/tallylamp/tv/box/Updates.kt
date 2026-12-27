package tallylamp.tv.box

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.util.Log
import androidx.core.content.ContextCompat
import androidx.core.content.IntentCompat
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl
import tallylamp.core.house.AppNews
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.house.NotThatApp
import tallylamp.core.house.fetchApp
import tallylamp.core.wire.AppOffer
import tallylamp.core.wire.Boot
import tallylamp.tv.BuildConfig

/** A newer app from the house's own server: fetched, checked against the hash the house gave, and put in by the system, which asks once. */
class Updates(private val context: Context, private val scope: CoroutineScope) {
    sealed interface State {
        data object None : State

        /** [must]: the house does not go on with this one. */
        data class Offered(val app: AppOffer, val must: Boolean) : State
        data class Fetching(val app: AppOffer, val far: Float) : State

        /** The box has to be told first that this app may put in others. */
        data class NotAllowed(val app: AppOffer) : State

        /** It is the system's turn: it asks, and then puts it in. */
        data class Installing(val app: AppOffer) : State
        data class Failed(val app: AppOffer, val say: String) : State
    }

    private val now = MutableStateFlow<State>(State.None)
    val state: StateFlow<State> = now.asStateFlow()

    /** This app is too old for its house, whether or not there is a newer one. */
    var tooOld = false
        private set
    private var at: HouseClient? = null
    private var work: Job? = null

    internal fun hears(boot: Boot, house: HouseClient) {
        at = house
        val news = AppNews.of(boot, BuildConfig.VERSION_CODE.toLong())
        tooOld = news == AppNews.TooOld || (news as? AppNews.Newer)?.must == true
        if (work?.isActive == true) return
        // The house says the same with every hello. What somebody is in the middle of with that version goes on.
        val s = now.value
        // The same offer, and not only the same version: when the file was put in anew it has another hash, and what is fetched by the old one is refused for ever.
        if (news is AppNews.Newer && s !is State.None && s !is State.Offered && app == news.app) return
        now.value = if (news is AppNews.Newer) State.Offered(news.app, news.must) else State.None
    }

    private val app: AppOffer? get() = when (val s = now.value) {
        is State.Offered -> s.app
        is State.Failed -> s.app
        is State.NotAllowed -> s.app
        is State.Installing -> s.app
        else -> null
    }

    /** Somebody pressed Update. */
    fun start() {
        val house = at ?: return
        val app = app ?: return
        if (work?.isActive == true) return
        if (!context.packageManager.canRequestPackageInstalls()) {
            now.value = State.NotAllowed(app)
            return
        }
        forgetAsked()
        work = scope.launch { brings(house, app, again = true) }
    }

    /** [again]: when what came is not what was offered, the house is asked once what it offers by now. */
    private suspend fun brings(house: HouseClient, app: AppOffer, again: Boolean) {
        now.value = State.Fetching(app, 0f)
        try {
            val file = fetch(house, house.app, app)
            context.tv.run { knows(known.copy(updating = app.versionCode)) }
            now.value = State.Installing(app)
            install(file)
        } catch (e: NotThatApp) {
            Log.w(TAG, "the app the house gave is not what it said: ${e.message}")
            val other = if (again) ((house.boot() as? Good)?.value?.let { AppNews.of(it, BuildConfig.VERSION_CODE.toLong()) } as? AppNews.Newer)?.app?.takeIf { it != app } else null
            if (other != null) return brings(house, other, again = false)
            now.value = State.Failed(app, "What came was not the whole app. Try again.")
        } catch (e: IOException) {
            Log.w(TAG, "the update did not come", e)
            now.value = State.Failed(app, "The update could not be fetched. Try again in a moment.")
        } catch (e: IllegalStateException) { // too many are begun already, or the box has let go of this one
            refused(app, e)
        } catch (e: SecurityException) { // whoever runs this box does not want apps put in
            refused(app, e)
        }
    }

    private fun refused(app: AppOffer, e: Exception) {
        Log.w(TAG, "the box did not take the update", e)
        now.value = State.Failed(app, "This box did not take it. Try again.")
    }

    /** The one the box asks about, or asked about. */
    private var asked: Int? = null

    /** What the box was given before is not wanted any more, whatever became of its question. */
    private fun forgetAsked() {
        val id = asked ?: return
        asked = null
        try {
            context.packageManager.packageInstaller.abandonSession(id)
        } catch (e: SecurityException) {
            Log.i(TAG, "the last update is gone already", e)
        }
    }

    /** Somebody is back in the app, and the box had asked whether to put it in: they pressed Home there, and nobody will ever answer. So it is offered again. */
    internal fun inFront() {
        val s = now.value as? State.Installing ?: return
        if (work?.isActive == true) return
        forgetAsked()
        now.value = State.Offered(s.app, tooOld)
    }

    /** Where the box is told that this app may put in others. False when the box has no page for that. */
    fun allow(): Boolean = open(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}")))

    private suspend fun fetch(house: HouseClient, from: HttpUrl, app: AppOffer): File {
        val dir = File(context.cacheDir, "app").apply { mkdirs() }
        val to = File(dir, "tallylamp-${app.versionCode}.apk")
        dir.listFiles()?.filter { it != to }?.forEach { it.delete() } // of an update that is in, or was never taken
        return fetchApp(house.http, from, app, to) { far -> now.value = State.Fetching(app, far) }
    }

    private suspend fun install(file: File) = withContext(Dispatchers.IO) {
        val installer = context.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(context.packageName)
            setSize(file.length())
            // From Android 12 on an app that updates itself need not ask; the Shield's asks once each time.
            if (Build.VERSION.SDK_INT >= 31) setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
        }
        val id = installer.createSession(params)
        withContext(Dispatchers.Main) { asked = id } // from here on it is there, and goes when it comes to nothing
        installer.openSession(id).use { session ->
            try {
                session.openWrite("app", 0, file.length()).use { out ->
                    file.inputStream().use { it.copyTo(out) }
                    session.fsync(out)
                }
            } catch (e: IOException) { // a full disk: half an app stays there for days otherwise
                session.abandon()
                throw e
            }
            val done = PendingIntent.getBroadcast(
                context, id, Intent(DONE).setPackage(context.packageName),
                PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0, // the system writes into it what came of it
            )
            session.commit(done.intentSender)
        }
    }

    init {
        ContextCompat.registerReceiver(context, object : BroadcastReceiver() {
            override fun onReceive(c: Context, i: Intent) = came(i)
        }, IntentFilter(DONE), ContextCompat.RECEIVER_NOT_EXPORTED)
    }

    private fun came(i: Intent) {
        val app = (now.value as? State.Installing)?.app ?: return // of one that was given up, nobody wants to hear
        when (val status = i.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                val asks = IntentCompat.getParcelableExtra(i, Intent.EXTRA_INTENT, Intent::class.java)
                if (asks == null || !open(asks)) now.value = State.Failed(app, "This box did not ask whether to put it in.")
            }
            PackageInstaller.STATUS_SUCCESS -> Unit // the new one starts by itself, or by a press
            PackageInstaller.STATUS_FAILURE_ABORTED -> now.value = State.Offered(app, tooOld)
            else -> {
                val why = i.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)
                Log.w(TAG, "the update was not put in: $status $why")
                now.value = State.Failed(
                    app,
                    when (status) {
                        PackageInstaller.STATUS_FAILURE_STORAGE -> "There is no room on this box for the update."
                        PackageInstaller.STATUS_FAILURE_CONFLICT, PackageInstaller.STATUS_FAILURE_INCOMPATIBLE ->
                            "This box does not take it in place of the app there is: it was signed by somebody else. Take the old one off first."
                        else -> "This box did not put it in."
                    },
                )
            }
        }
    }

    private fun open(i: Intent): Boolean = try {
        context.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        true
    } catch (e: android.content.ActivityNotFoundException) {
        Log.w(TAG, "nothing here opens ${i.action}", e)
        false
    } catch (e: SecurityException) {
        Log.w(TAG, "what opens ${i.action} here does not do so for this app", e)
        false
    }

    private companion object {
        const val DONE = "tallylamp.tv.UPDATE_DONE"
    }
}
