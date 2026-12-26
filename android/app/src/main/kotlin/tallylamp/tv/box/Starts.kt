package tallylamp.tv.box

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.ActivityNotFoundException
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.provider.Settings
import android.util.Log
import androidx.core.app.ServiceCompat
import tallylamp.core.settings.All
import tallylamp.tv.BuildConfig
import tallylamp.tv.MainActivity
import tallylamp.tv.R

/**
 * Coming to the front without anybody pressing something. From Android 10 on that is allowed only to an app that may lie over others, and somebody has to turn that on by hand: the page for it is
 * [ask], and where a box has none, a computer does it ([COMMAND]).
 */
object InFront {
    fun may(context: Context): Boolean = Settings.canDrawOverlays(context)

    /** False when this box has no page for it. */
    fun ask(context: Context): Boolean = try {
        context.startActivity(Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION, Uri.parse("package:${context.packageName}")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        true
    } catch (e: ActivityNotFoundException) {
        Log.w(TAG, "this box has no page for drawing over other apps", e)
        false
    }

    const val COMMAND = "adb shell appops set ${BuildConfig.APPLICATION_ID} SYSTEM_ALERT_WINDOW allow"

    /** [itself]: nobody is there, so nothing is taken from anybody. */
    fun come(context: Context, itself: Boolean = true, how: Intent.() -> Unit = {}) {
        if (!may(context)) return
        context.startActivity(Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK).putExtra(MainActivity.BY_ITSELF, itself).apply(how))
    }
}

/** The box has started, or a new version of this app has just been put in. */
class Starts : BroadcastReceiver() {
    override fun onReceive(context: Context, i: Intent) {
        val tv = context.tv
        WakeWatch.adjust(context, tv.settings.now) // what was chosen for a box holds after its start too
        tv.reminders.sets()
        when (i.action) {
            Intent.ACTION_BOOT_COMPLETED -> if (tv.settings.now[All.ThisTv.boot]) InFront.come(context)
            // Somebody pressed Update a minute ago and is still sitting there.
            Intent.ACTION_MY_PACKAGE_REPLACED -> if (tv.known.updating == BuildConfig.VERSION_CODE.toLong()) {
                tv.knows(tv.known.copy(updating = 0))
                InFront.come(context, itself = false)
            }
        }
    }
}

/**
 * Brings the app to the front as the box wakes up. Android tells that only to who is running, so something has to run: this, alone in a small process, and only while it is wanted. It needs no
 * accessibility service: with the permission to lie over other apps this is enough (android/app/README.md, "Start by itself").
 */
class WakeWatch : Service() {
    private val on = object : BroadcastReceiver() {
        override fun onReceive(c: Context, i: Intent) {
            // The box puts up its own home first. Coming a moment later is coming last.
            Handler(Looper.getMainLooper()).postDelayed({ InFront.come(c) }, SETTLES)
        }
    }

    override fun onCreate() {
        super.onCreate()
        val channel = NotificationChannel(CHANNEL, getString(R.string.waits_for_the_box), NotificationManager.IMPORTANCE_MIN)
        getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
        val says = Notification.Builder(this, CHANNEL).setSmallIcon(R.drawable.banner).setContentTitle(getString(R.string.waits_for_the_box)).build()
        ServiceCompat.startForeground(this, 1, says, if (Build.VERSION.SDK_INT >= 34) ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE else 0)
        registerReceiver(on, IntentFilter(Intent.ACTION_SCREEN_ON))
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int) = START_STICKY
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onDestroy() {
        unregisterReceiver(on)
        super.onDestroy()
    }

    companion object {
        private const val CHANNEL = "wakes"
        private const val SETTLES = 400L

        /** There while it is wanted and allowed, and gone otherwise. */
        fun adjust(context: Context, s: tallylamp.core.settings.Settings) {
            val it = Intent(context, WakeWatch::class.java)
            if (!s[All.ThisTv.wake] || !InFront.may(context)) context.stopService(it)
            else try {
                context.startForegroundService(it)
            } catch (e: IllegalStateException) {
                // From Android 12 on nothing of the kind is started from behind. It is, the next time the app is in front.
                Log.w(TAG, "the wait for the box to wake up cannot begin now", e)
            }
        }
    }
}
