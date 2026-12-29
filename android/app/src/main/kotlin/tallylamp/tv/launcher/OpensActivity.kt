package tallylamp.tv.launcher

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import tallylamp.tv.MainActivity
import tallylamp.tv.box.tv

/**
 * What a press on a tile starts: nothing to see, and gone before anything is drawn. It says in [tallylamp.tv.box.Tv] what the app is wanted for and brings the app to the front, whose own intent has nothing in it then, as
 * always: so whatever the box starts anew later, after a rotation, a crash or from the list of recent apps, opens nothing a second time.
 *
 * Any app on the box can start this, with whatever in the intent. Only one thing is looked at, and it is a word that means something only when this app has made it up itself (Kept.means). Anything
 * else is somebody who opens the app.
 */
class OpensActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val again = savedInstanceState != null || intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0
        if (!again) tv.launcher.opens(intent.data?.takeIf { it.isHierarchical && it.scheme == SCHEME }?.lastPathSegment)
        startActivity(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_NO_ANIMATION))
        finish()
    }

    companion object {
        private const val SCHEME = "tallylamp"

        /** The word is in the address and not in an extra: nothing has to be unpacked to read it, which with a stranger's intent can end an app. */
        internal fun intent(app: Context, token: String): Intent = Intent(app, OpensActivity::class.java).setAction(Intent.ACTION_VIEW).setData(Uri.Builder().scheme(SCHEME).authority("tile").appendPath(token).build())
    }
}
