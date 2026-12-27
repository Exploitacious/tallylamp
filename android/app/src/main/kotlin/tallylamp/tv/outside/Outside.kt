package tallylamp.tv.outside

import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Intent
import android.content.pm.PackageManager
import android.util.Log
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.core.net.toUri
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import tallylamp.core.house.Failed
import tallylamp.core.house.PlayAnswer
import tallylamp.core.settings.All
import tallylamp.core.settings.Elsewhere
import tallylamp.core.wire.Card
import tallylamp.core.wire.Session
import tallylamp.core.wire.Target
import tallylamp.tv.box.TAG
import tallylamp.tv.box.Tv
import tallylamp.tv.cards.nameOf
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
import tallylamp.tv.kit.SwitchRow
import tallylamp.tv.kit.focusName
import tallylamp.tv.locks.LockDesk

/** An app of this box that plays what is at an address: VLC, for one. */
data class OtherApp(val pack: String, val activity: String, val name: String)

/**
 * Play in another app. The house gives an address that needs no sign-in and lives for as long as that app fetches from it (docs/API.md, "Another app plays it"). What the other one does nobody here hears of: the place, the next
 * episode and the house's questions stay behind, and one sentence says so before.
 */
class Outside(private val tv: Tv) {
    private var known: List<OtherApp>? = null
    private var opening: Job? = null

    /** Those there are. Looked for once each time the app comes to the front: one may have been put in since. */
    val apps: List<OtherApp> get() = known ?: find().also { known = it }

    /** Whether the box has any: without one nothing offers it. */
    val any: Boolean get() = apps.isNotEmpty()

    internal fun looksAgain() {
        known = null
    }

    private fun find(): List<OtherApp> {
        val packs = tv.app.packageManager
        // What opens a video from the network. A browser takes every address, and is no player.
        val films = Intent(Intent.ACTION_VIEW).setDataAndType("http://house.home.arpa/film.mkv".toUri(), FILM)
        return packs.queryIntentActivities(films, PackageManager.MATCH_DEFAULT_ONLY)
            // A box without any has a placeholder of Google's own there, which only says so. It stands behind everything else.
            // Nor one that only lets in whoever has a permission of its own: it would not open for us.
            .filter { it.priority >= 0 && it.activityInfo.exported && opensFor(it.activityInfo.permission) && it.activityInfo.packageName != tv.app.packageName }.distinctBy { it.activityInfo.packageName }
            .map { r -> OtherApp(r.activityInfo.packageName, r.activityInfo.name, r.activityInfo.applicationInfo.loadLabel(packs).toString().takeIf { it != r.activityInfo.packageName } ?: r.loadLabel(packs).toString()) }.sortedBy { it.name.lowercase() }
    }

    private fun opensFor(permission: String?) = permission.isNullOrEmpty() || tv.app.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    /** The one that was taken last. */
    private val last: OtherApp? get() = tv.settings.now[All.Picture.elsewhereApp].let { id -> apps.firstOrNull { it.pack == id } }

    /** Whether somebody has chosen that this always plays elsewhere: for this channel or show, or for movies, or for everything. */
    private fun wants(card: Card?, target: Target): Boolean {
        val s = tv.settings.now
        return when (s[All.Picture.elsewhere, target.key.substringBefore('/')]) {
            Elsewhere.NEVER -> false
            Elsewhere.ALWAYS -> true
            Elsewhere.TITLES -> (card?.kind ?: "") in TITLES || target.key.substringBefore(':') in setOf("m", "s")
        }
    }

    /** Something is to play: true when it goes to another app, and nothing is to be done here. */
    fun takes(target: Target, card: Card?): Boolean {
        if (!wants(card, target)) return false
        val app = last ?: apps.singleOrNull() ?: return any.also { if (it) asks(target, card) } // without any it plays here, and not nowhere
        plays(app, target, card)
        return true
    }

    /** Which app, and what is left behind. */
    fun asks(target: Target, card: Card?) {
        if (!any) return tv.notices.say("There is no other app on this TV that plays videos", Notices.Kind.WARN)
        tv.sheets.show("elsewhere") { ElsewhereSheet(this, target, card, last) }
    }

    /** What is on now, from where it is. */
    fun asksHere() {
        val s = tv.hub.value?.tuner?.state?.value ?: return
        val target = tallylamp.tv.watch.targetOf(s) ?: return tv.notices.say("Nothing is on that another app could play")
        asks(target, s.card)
    }

    fun plays(app: OtherApp, target: Target, card: Card?) {
        val hub = tv.hub.value ?: return
        if (opening?.isActive == true) return
        tv.settings.choose(All.Picture.elsewhereApp, app.pack)
        opening = tv.scope.launch {
            tv.pictures.closes() // the house ends all that is on this screen for it
            var a = hub.tuner.handOut(target, card)
            while (true) {
                val no = (a as? PlayAnswer.Not)?.why as? Failed.Refused
                if (no?.code != Failed.LOCKED) break
                if (!tv.locks.opens(LockDesk.CHANNELS, no.key, card?.title.orEmpty())) return@launch
                a = hub.tuner.handOut(target, card)
            }
            when (a) {
                is PlayAnswer.Playing -> if (!opens(app, a.session, target)) tv.notices.say("${app.name} did not open", Notices.Kind.WARN)
                is PlayAnswer.Asked -> tv.notices.say(a.conflict.title, Notices.Kind.WARN)
                is PlayAnswer.Not -> tv.notices.say(a.why.say, Notices.Kind.WARN)
            }
        }
    }

    private fun opens(app: OtherApp, s: Session, target: Target): Boolean {
        val list = s.mode != "file"
        val at = ((target.at ?: s.start.takeIf { s.live == null } ?: 0.0) * 1000).toLong()
        val intent = Intent(Intent.ACTION_VIEW).setComponent(ComponentName(app.pack, app.activity)).setDataAndType(s.url.toUri(), if (list) LIST else FILM).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        // Not what is watched privately: other apps keep lists too.
        if (!s.private) intent.putExtra("title", listOf(s.card.title, tallylamp.core.words.Say.part(s.card)).filter { it.isNotEmpty() }.joinToString(", "))
        // Both of the well known ones take a place in milliseconds under this name, one as a long number and the other as a short one.
        if (at > 0 && s.live == null) if (app.pack.startsWith("org.videolan")) intent.putExtra("position", at) else intent.putExtra("position", at.toInt())
        for (type in listOf(intent.type, FILM)) try {
            tv.app.startActivity(intent.setDataAndType(intent.data, type))
            tv.lent = true
            return true
        } catch (_: ActivityNotFoundException) {
            continue // it knows no lists by that name: as any other video it may
        } catch (e: SecurityException) { // it has changed its mind since it was looked for
            return false.also { Log.i(TAG, "${app.pack} does not open for this app", e) }
        }
        return false
    }

    private companion object {
        const val FILM = "video/*"
        const val LIST = "application/x-mpegURL"
        val TITLES = setOf("film", "episode", "show")
    }
}

@Composable
private fun ElsewhereSheet(of: Outside, target: Target, card: Card?, last: OtherApp?) {
    val tv = LocalTv.current
    val settings by tv.settings.state.collectAsState()
    val key = target.key.substringBefore('/')
    val name = card?.let(::nameOf).orEmpty()
    SideSheet("Play in another app", "Your place there, the next episode and the questions of the house stay behind.") {
        of.apps.forEachIndexed { i, a ->
            ListRow(a.name, {
                tv.sheets.close("elsewhere")
                of.plays(a, target, card)
            }, Modifier.focusName("app/${a.pack}", begins = a == last || last == null && i == 0), if (a == last) "The last one" else "", icon = Icon.OUTSIDE)
        }
        MenuPart("From now on")
        val always = settings.apart(All.Picture.elsewhere, key) == Elsewhere.ALWAYS
        SwitchRow("Always for ${card?.title?.ifEmpty { null } ?: name.ifEmpty { "this" }}", always, { tv.settings.choose(All.Picture.elsewhere, if (it) Elsewhere.ALWAYS else settings[All.Picture.elsewhere], key) }, Modifier.focusName("always"))
        val now = settings[All.Picture.elsewhere]
        ListRow("What else goes there", { tv.settings.choose(All.Picture.elsewhere, Elsewhere.entries.let { all -> all[(all.indexOf(now) + 1) % all.size] }) }, Modifier.focusName("which"), end = now.label)
    }
}
