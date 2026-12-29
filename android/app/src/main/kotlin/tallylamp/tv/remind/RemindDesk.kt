package tallylamp.tv.remind

import android.app.AlarmManager
import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PowerManager
import android.util.Log
import android.widget.Toast
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import tallylamp.core.house.Good
import tallylamp.core.keep.words
import tallylamp.core.pages.Page
import tallylamp.core.remind.Did
import tallylamp.core.remind.Due
import tallylamp.core.remind.Remembered
import tallylamp.core.remind.Reminding
import tallylamp.core.remind.mayChange
import tallylamp.core.remind.says
import tallylamp.core.settings.All
import tallylamp.core.wire.Card
import tallylamp.core.wire.Notice
import tallylamp.core.words.Say
import tallylamp.tv.box.SHUT
import tallylamp.tv.box.Hub
import tallylamp.tv.box.InFront
import tallylamp.tv.box.TAG
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

private val Remembered.Kept.card get() = Card(channel, "channel", channelName.ifEmpty { title }, logo = logo, plate = plate, hue = hue)

/**
 * Reminders on this TV. What there is to remind of is the house's; when it rings is the box's own alarm, so it does so with the app closed, with the box asleep and without a network. A card says it: over
 * what plays, over another app where the box allows that, and otherwise in one line of the box's own.
 *
 * Which card is due and what happens when nobody answers is in tallylamp.core.remind; here is what Android has to do with it.
 */
class RemindDesk(private val tv: Tv) {
    private val app = tv.app
    private var has: Remembered = tv.files.reminders.read() ?: Remembered()

    /** What stands on the screen. */
    class Shown(val due: Due, val since: Long)

    var card by mutableStateOf<Shown?>(null)
        private set

    /** Somebody can read what is drawn in our own window: it is in front, and it is not the small picture Android keeps in a corner, where a card would be a smudge nobody sees. */
    private val seen get() = tv.isShown && !tv.inCorner

    /** Nobody has given the PIN this TV asks for before it opens: it stands there, or would as soon as somebody opens the app. */
    internal val closed get() = if (tv.isShown) tv.pages.top == Page.Closed else tv.known.closed

    /** Nobody has said yet who is watching, or whoever sits there has no PIN. Then nothing says what it is that begins, also not over another app. */
    internal val quiet get() = closed || tv.isShown && tv.pages.top.gate

    internal val away get() = !tv.isShown

    /** Over another app. */
    private val over = OverOthers(app) { tv.settings.now }
    private var leaves: Job? = null
    private var waits: Job? = null
    private var follows: Job? = null
    private val now get() = System.currentTimeMillis() / 1000

    init {
        tv.scope.launch {
            tv.hub.collect { hub ->
                follows?.cancel()
                follows = hub?.let { launch { follow(it) } }
            }
        }
        looksAgainNowAndThen(app)
    }

    private suspend fun follow(hub: Hub) {
        tv.scope.launch { hub.boot.collect { if (it?.profile != null) asks(hub) } }.let { boot ->
            try {
                hub.changed.collect { if (it == "reminders" || it == "all" || it == SHUT) asks(hub) }
            } finally {
                boot.cancel()
            }
        }
    }

    /** Somebody else is on this screen: what the last person wanted to be reminded of is not said to them, also when the house's list for them does not come at once. */
    internal fun belongTo(person: String) {
        if (has.person == person || has.list.isEmpty()) return
        note(Remembered(person))
        gone()
    }

    /** The house's list, with the names of the channels, which will not be there to be asked for when it rings. */
    private suspend fun asks(hub: Hub) {
        val who = hub.boot.value?.profile?.id ?: tv.known.person
        val there = (hub.client.reminders() as? Good)?.value ?: return // what was known holds
        if (who != (hub.boot.value?.profile?.id ?: tv.known.person)) return // somebody else by now: they are asked for anew
        val kept = there.map { r ->
            val had = has.list.firstOrNull { it.key == r.key && it.channelName.isNotEmpty() }
            val c = hub.lineup.value?.get(r.channel) ?: if (had == null) (hub.client.channel(r.channel) as? Good)?.value?.card else null
            Remembered.Kept(r.key, r.channel, r.start, r.title, r.before, c?.title ?: had?.channelName.orEmpty(), c?.logo ?: had?.logo.orEmpty(), c?.plate ?: had?.plate.orEmpty(), c?.hue ?: had?.hue.orEmpty())
        }
        note(has.with(who, now, kept))
        // It was taken off somewhere else while it stood here.
        card?.let { s -> if (has.list.none { it.key == s.due.of.key }) gone() }
        looks()
    }

    private fun note(next: Remembered) {
        if (next != has) {
            has = next
            tv.files.reminders.write(next)
        }
        sets()
    }

    // ---- when ----

    private fun alarm(flags: Int): PendingIntent? = PendingIntent.getBroadcast(app, 0, Intent(app, Rings::class.java), PendingIntent.FLAG_IMMUTABLE or flags)

    /** Sets the box's alarm to the next moment, and a clock of our own for as long as the process is awake. */
    fun sets() {
        val alarms = app.getSystemService(AlarmManager::class.java)
        val next = Reminding(tv.settings.now, has).next(now)
        waits?.cancel()
        if (next == null) {
            alarm(PendingIntent.FLAG_NO_CREATE)?.let(alarms::cancel)
            return
        }
        val it = checkNotNull(alarm(PendingIntent.FLAG_UPDATE_CURRENT))
        // Only this kind rings on time in a box that dozes.
        if (Build.VERSION.SDK_INT < 31 || alarms.canScheduleExactAlarms()) alarms.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, next * 1000, it)
        else alarms.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, next * 1000, it)
        waits = tv.scope.launch {
            delay((next * 1000 - System.currentTimeMillis()).coerceAtLeast(0).milliseconds + 50.milliseconds)
            looks()
        }
    }

    /** The alarm: it is asked first whether it still holds, because somebody may have taken it off on a phone while this app was closed. */
    internal suspend fun rings() {
        if (!tv.isShown) withTimeoutOrNull(3.seconds) { house()?.let { asks(it) } }
        looks()
    }

    /** The same in quiet hours, for what was added on a phone meanwhile. */
    internal suspend fun looksAgain() {
        if (!tv.isShown) withTimeoutOrNull(20.seconds) { house()?.let { asks(it) } }
    }

    private fun house(): Hub? = tv.hub.value ?: tv.known.address.toHttpUrlOrNull()?.let(tv::belongsTo)

    /** Shows what is due, if anything is. */
    fun looks() {
        val s = card
        val due = Reminding(tv.settings.now, has).due(now)
        Log.i(TAG, "reminders: ${has.list.size} known, ${if (due == null) "none" else "one"} due, ${if (s != null) "a card is there" else "no card"}")
        when {
            due == null -> Unit
            // One after the other: this one says when it goes. It lay over another app; now that this one is in front it stands in it, and not in both. And the other way round, when this one goes into a corner.
            s != null -> if (seen) over.goes() else if (tv.inCorner && !over.up) {
                // In the corner itself nobody can read it: over the other app in full where the box allows that, and in a line of the box's own where not.
                if (InFront.may(app)) liesOver(s.due) else {
                    gone()
                    inALine(s.due)
                }
            }
            seen -> shows(due)
            app.getSystemService(PowerManager::class.java).isInteractive -> overOthers(due)
            tv.settings.now[All.Recordings.wake] -> wakes(due)
            else -> Unit // the box sleeps and may. It is told when somebody is back, if that is not too late
        }
        sets()
    }

    // ---- the card ----

    private fun shows(due: Due) {
        card = Shown(due, now)
        tv.corner.comes()
        leaves?.cancel()
        leaves = tv.scope.launch {
            delay((due.until * 1000 - System.currentTimeMillis()).coerceAtLeast(1000).milliseconds)
            nobodySaid(due)
        }
    }

    /** Where the box lets nothing lie over other apps, it says it itself, over whatever is there. */
    private fun inALine(due: Due) {
        Toast.makeText(app, says(due.of.title, due.of.start, now) + due.of.channelName.let { if (it.isEmpty()) "" else " on $it" }, Toast.LENGTH_LONG).show()
        note(has.did(due.of.key, due.then))
    }

    private fun overOthers(due: Due) {
        if (!InFront.may(app)) return inALine(due)
        shows(due)
        liesOver(due)
    }

    /** Android puts the small picture at the bottom right, so while this app is one the card stands at the top. */
    private fun liesOver(due: Due) {
        val high = tv.inCorner
        over.shows { ReminderOver(this, due, high) }
    }

    /** What was in front as the box fell asleep is in front again as it wakes up. If that is this app the card stands in it, and otherwise over the box's home. */
    private fun wakes(due: Due) {
        @Suppress("DEPRECATION") // what replaces it belongs to an activity, and there is none
        val on = app.getSystemService(PowerManager::class.java).newWakeLock(PowerManager.SCREEN_BRIGHT_WAKE_LOCK or PowerManager.ACQUIRE_CAUSES_WAKEUP or PowerManager.ON_AFTER_RELEASE, "tallylamp:reminds")
        on.acquire((due.until - now + 10).coerceAtLeast(20) * 1000)
        // Some boxes take no notice of that alone, Android's own television image among them. A window that turns the screen on works on those.
        if (InFront.may(app)) app.startActivity(Intent(app, WakesActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_NO_ANIMATION))
        tv.scope.launch {
            delay(1500.milliseconds)
            if (card == null) if (seen) shows(due) else overOthers(due)
        }
    }

    private fun gone() {
        leaves?.cancel()
        card = null
        tv.corner.leaves()
        over.goes()
    }

    private fun nobodySaid(due: Due) {
        gone()
        note(has.did(due.of.key, due.then))
        if (due.switches) switches(due.of)
        looks()
    }

    /** The channel changes by itself, unless that takes the picture from somebody. */
    private fun switches(r: Remembered.Kept) {
        val hub = tv.hub.value ?: return
        if (!tv.isShown) return InFront.come(app, on = r.card)
        if (hub.tuner.state.value.card?.key == r.channel) return tv.open(Page.Watching)
        if (quiet) return // it would change behind the question
        if (mayChange(hub.line.value, hub.boot.value?.screen?.id.orEmpty(), r.channel)) return tv.watch(r.card)
        tv.notices.say("${says(r.title, r.start, now)}. ${hub.line.value?.words(tv.keeping.says, now)?.ifEmpty { null } ?: "Someone else is watching"}, so the channel didn't change.")
    }

    // ---- what somebody says ----

    fun watch() {
        val r = card?.due?.of ?: return
        answered(r, Did.DONE)
        if (!tv.isShown) return InFront.come(app, itself = false, on = r.card)
        val small = tv.inCorner
        tv.watch(r.card)
        // In a corner it has taken the channel already, and whoever pressed wants to see it.
        if (small) InFront.full(app)
    }

    fun later() = card?.due?.of?.let { answered(it, Did.AGAIN) }
    fun notNow() = card?.due?.of?.let { answered(it, Did.DONE) }

    private fun answered(r: Remembered.Kept, what: Did) {
        gone()
        note(has.did(r.key, what))
        looks()
    }

    /** The house tells it too, for screens that have no card. [Notice] names only the channel, so whatever is due on that is it. */
    internal fun tells(n: Notice): Boolean {
        val to = n.action?.takeIf { it.id == "watch" }?.target?.key ?: return false
        return has.list.any { it.channel == to && now >= it.at - 60 }
    }

    /** What the card says: "Harbor Derby begins in 5 minutes", and what will happen. */
    internal fun words(d: Due, at: Long): Pair<String, String> {
        val clock = Say(tv.hub.value?.prefs?.clock24 == true)
        val where = listOfNotNull(d.of.channelName.ifEmpty { null }, clock.clock(d.of.start)).joinToString(", ")
        val then = when {
            d.switches -> "The TV switches to it automatically."
            tv.settings.now[All.Recordings.then] == tallylamp.core.settings.Then.SWITCH -> "The TV will switch to it when it starts."
            else -> ""
        }
        return says(d.of.title, d.of.start, at) to "$where. $then".trim()
    }

    companion object {
        /** Every half hour, while the box is up anyway. */
        internal fun looksAgainNowAndThen(context: Context) {
            val jobs = context.getSystemService(JobScheduler::class.java)
            if (jobs.getPendingJob(1) != null) return
            jobs.schedule(JobInfo.Builder(1, ComponentName(context, LooksAgain::class.java)).setPeriodic(30.minutes.inWholeMilliseconds).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true).build())
        }
    }
}

/** Turns the screen on, which only a window can on some boxes, and leaves whatever is under it in front. */
class WakesActivity : android.app.Activity() {
    override fun onResume() {
        super.onResume()
        window.decorView.postDelayed(::finish, 800)
    }
}

class Rings : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val done = goAsync()
        val tv = context.tv
        tv.scope.launch {
            try {
                tv.reminders.rings()
            } finally {
                done.finish()
            }
        }
    }
}

/** The app is closed, and a reminder was added on a phone: nobody tells this box, so it asks now and then. */
class LooksAgain : JobService() {
    private var job: Job? = null

    override fun onStartJob(p: JobParameters): Boolean {
        job = tv.scope.launch {
            tv.reminders.looksAgain()
            Log.i(TAG, "looked for new reminders")
            jobFinished(p, false)
        }
        return true
    }

    override fun onStopJob(p: JobParameters): Boolean {
        job?.cancel()
        return false
    }
}
