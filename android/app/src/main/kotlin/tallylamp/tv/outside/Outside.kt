package tallylamp.tv.outside

import tallylamp.tv.kit.ChoiceList
import tallylamp.tv.kit.ChoiceRow
import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Intent
import android.content.pm.PackageManager
import android.util.Log
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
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
import tallylamp.tv.recordings.here
import tallylamp.tv.box.Tv
import tallylamp.tv.cards.nameOf
import tallylamp.tv.frame.LocalTv
import tallylamp.tv.kit.Icon
import tallylamp.tv.kit.ListRow
import tallylamp.tv.kit.MenuPart
import tallylamp.tv.kit.Notices
import tallylamp.tv.kit.SideSheet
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

    /** Moves with each new look, so that a page that says what there is says it anew. */
    private var looks by mutableIntStateOf(0)

    /** Those there are. Looked for once each time the app comes to the front: one may have been put in or taken away since. */
    val apps: List<OtherApp> get() = looks.let { known ?: find().also { known = it } }

    /** Whether the box has any: without one nothing offers it. */
    val any: Boolean get() = apps.isNotEmpty()

    internal fun looksAgain() {
        known = null
        looks++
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

    /** Whether this plays elsewhere, by what was chosen: for this channel or show, or for movies, or for everything. */
    internal fun wants(card: Card?, target: Target): Boolean {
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
        if (!any) return tv.notices.say("No other video app is installed on this TV", Notices.Kind.WARN)
        tv.sheets.show("elsewhere") { ElsewhereSheet(this, target, card, last) }
    }

    /** What is on now, from where it is. */
    fun asksHere() {
        val s = tv.hub.value?.tuner?.state?.value ?: return
        val target = tallylamp.tv.watch.targetOf(s) ?: return tv.notices.say("Nothing is playing")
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
                is PlayAnswer.Playing -> if (!opens(app, a.session, target)) tv.notices.say("${app.name} didn't open", Notices.Kind.WARN)
                is PlayAnswer.Asked -> tv.notices.say(a.conflict.here(tv.keeping.says, System.currentTimeMillis() / 1000).title, Notices.Kind.WARN)
                is PlayAnswer.Not -> tv.notices.say(a.why.say, Notices.Kind.WARN)
            }
        }
    }

    private fun opens(app: OtherApp, s: Session, target: Target): Boolean {
        val list = s.mode != "file"
        val at = ((target.at ?: s.start.takeIf { s.live == null } ?: 0.0) * 1000).toLong()
        val intent = Intent(Intent.ACTION_VIEW).setComponent(ComponentName(app.pack, app.activity)).setDataAndType(s.url.toUri(), if (list) LIST else FILM).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        // Not what is watched privately: other apps keep lists too.
        if (!s.private) intent.putExtra("title", listOf(s.card.title, if (tallylamp.core.words.Say.byChannel(s.card)) tv.keeping.says.under(s.card, System.currentTimeMillis() / 1000) else tallylamp.core.words.Say.part(s.card)).filter { it.isNotEmpty() }.joinToString(", "))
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
    val name = card?.let { nameOf(it, tv.keeping.says) }.orEmpty()
    SideSheet("Play in another app", "While you watch there, Tallylamp can't save your place, play the next episode or show alerts.") {
        of.apps.forEachIndexed { i, a ->
            ListRow(a.name, {
                tv.sheets.close("elsewhere")
                of.plays(a, target, card)
            }, Modifier.focusName("app/${a.pack}", begins = a == last || last == null && i == 0), if (a == last) "Used last time" else "", icon = Icon.OUTSIDE)
        }
        MenuPart("From now on")
        // What holds for this one, said as it will happen: an exception of its own, or what all others do. That of an episode holds for its show.
        val whose = (if (card?.kind == "episode") card.title else name).ifEmpty { "this" }
        val mine = settings.apart(All.Picture.elsewhere, key)
        val goes = mine ?: if (of.wants(card, target)) Elsewhere.ALWAYS else Elsewhere.NEVER
        val usual = if (of.wants(card, target)) "another app" else "Tallylamp"
        ChoiceRow("Player for $whose", if (mine == null) "Default: $usual" else goes.label, {
            tv.sheets.show("player-for") {
                val now by tv.settings.state.collectAsState()
                val chosen = now.apart(All.Picture.elsewhere, key)
                SideSheet("Player for $whose", "Choose which player to use for this title or channel.") {
                    ChoiceList(listOf(null, Elsewhere.NEVER, Elsewhere.ALWAYS), chosen, { it?.label ?: "Same as other videos" }) { to ->
                        tv.sheets.close("player-for")
                        tv.settings.change { if (to == null) it.without(All.Picture.elsewhere, key) else it.with(All.Picture.elsewhere, to, key, said = true) }
                    }
                }
            }
        }, Modifier.focusName("player-for"))
        // The same setting as in Settings, under its name there.
        ChoiceRow(All.Picture.elsewhere.label, settings[All.Picture.elsewhere].label, {
            tv.sheets.show("player-all") {
                val now by tv.settings.state.collectAsState()
                SideSheet(All.Picture.elsewhere.label) {
                    ChoiceList(Elsewhere.entries, now[All.Picture.elsewhere], Elsewhere::label) { to ->
                        tv.sheets.close("player-all")
                        tv.settings.choose(All.Picture.elsewhere, to)
                    }
                }
            }
        }, Modifier.focusName("which"))
    }
}
