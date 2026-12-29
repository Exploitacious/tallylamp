package tallylamp.tv

import android.content.Context
import android.content.Intent
import androidx.test.platform.app.InstrumentationRegistry
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import okhttp3.Cookie
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import tallylamp.core.house.Answer
import tallylamp.core.house.CookiesInMemory
import tallylamp.core.house.Failed
import tallylamp.core.house.Good
import tallylamp.core.house.HouseClient
import tallylamp.core.house.PlayAnswer
import tallylamp.core.tune.Phase
import tallylamp.core.wire.Beat
import tallylamp.core.wire.Caps
import tallylamp.core.wire.Card
import tallylamp.core.wire.PlayRequest
import tallylamp.core.wire.Target
import tallylamp.tv.box.Standing
import tallylamp.tv.box.Tv
import tallylamp.tv.box.tv

/**
 * The house of a test (app/evening.sh, or any server with the synthetic provider): a phone that is in it, and the TV let in without the first evening, which EveningTest is about. What
 * somebody has done there before is done through the phone, as another screen would.
 */
class House {
    private val runner = InstrumentationRegistry.getInstrumentation()
    val app: Context = runner.targetContext
    private val address = checkNotNull(InstrumentationRegistry.getArguments().getString("house")) { "run it with app/evening.sh" }.toHttpUrl()
    val tv: Tv = Hands.onMain { app.tv }
    private val kept = CookiesInMemory()
    val phone = HouseClient(address, kept)
    val state get() = tv.hub.value!!.tuner.state.value

    fun <T> Answer<T>.good(): T = when (this) {
        is Good -> value
        is Failed -> error("$code: $say")
    }

    fun <T> ask(what: suspend HouseClient.() -> Answer<T>): T = runBlocking { phone.what().good() }

    /** Sam, on a phone and on this TV. */
    fun comeIn() {
        val boot = ask { signIn("evening-lamp", "Phone", "phone") }
        val sam = boot.profiles.first { it.name == "Sam" }.id
        ask { choose(sam) }
        val hub = Hands.onMain { tv.belongsTo(address) }
        if (hub.boot.value?.state != "ready") runBlocking {
            hub.client.signIn("evening-lamp", "Living room TV", "tv").good()
            check(hub.client.choose(sam) is Good)
        }
        Hands.onMain { hub.greet() }
        Hands.until("the TV is in") { hub.standing.value == Standing.In }
    }

    /** As it was before anybody did anything: what one test keeps is not there for the next. */
    fun forgetsAll() = runBlocking {
        val l = phone.library().good()
        l.watchlist.forEach { phone.watchlist(it.key, false) }
        l.favorites.forEach { phone.favorite(it.key, false) }
        l.teams.forEach { phone.follow(it.key, false) }
        (l.`continue` + l.shows).forEach { phone.forgetPlace(it.play?.key ?: it.key) }
        phone.reminders().good().forEach { phone.forgetReminder(it.key) }
        phone.taste().good().let { t -> (t.more + t.less).forEach { phone.judge(it.key, null) } }
        phone.forgetAllHistory()
        Hands.onMain { tv.settings.change { tallylamp.core.settings.Settings() } }
    }

    /** A profile is deleted in the web app; the TV app has no button for that. */
    fun deletesPerson(id: String) {
        val cookies = kept.text.lines().drop(1).mapNotNull { Cookie.parse(address, it) }.joinToString("; ") { "${it.name}=${it.value}" }
        val delete = Request.Builder().url(address.newBuilder().addPathSegments("api/profiles").addPathSegment(id).build()).delete().header("Cookie", cookies).header("Origin", address.toString().removeSuffix("/")).build()
        OkHttpClient().newCall(delete).execute().use { check(it.isSuccessful) { "the profile stays: ${it.code}" } }
    }

    fun open() {
        app.startActivity(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        Hands.until("the app is in front") { tv.isShown }
        Hands.until("somebody is in") { !tv.pages.top.gate }
    }

    /** Somebody watched this on the phone, for about [secs] seconds from [at] on. The house keeps a place from half a minute in, and believes nobody who watched more than time has passed. */
    fun watched(key: String, at: Double, secs: Int = 6) = runBlocking {
        val caps = Caps(nativeHls = false, mse = false, hevc = true, hevc10 = true, av1 = false, ac3 = true, eac3 = true, hdr = true, maxHeight = 2160, channels = 8, tallest = 2160, mkv = true)
        val s = when (val it = phone.play(PlayRequest(Target(key, at = at), caps, "original"), 20.seconds)) {
            is PlayAnswer.Playing -> it.session
            else -> error("$key does not play on the phone: $it")
        }
        phone.beat(s.id, Beat(1, at, "playing", 0.0, 10.0, 0, act = "play"))
        val steps = maxOf(1, secs / 6)
        for (n in 1..steps) {
            delay(1000)
            phone.beat(s.id, Beat(n + 1, at + n * 6, "playing", 6.0, 10.0, 0))
        }
        phone.end(s.id, Beat(steps + 2, at + steps * 6, "paused", 0.0, 10.0, 0, act = "pause"))
    }

    fun plays(what: String, key: String? = null) = Hands.until(what, 60_000) {
        state.phase == Phase.PLAYING && (key == null || state.session?.key == key) && tv.player.state.value.let { !it.old && it.picture.shown > 5 }
    }

    /** The plain channels of the demo; the odd ones take their time. */
    fun channels(): List<Card> = ask { guide("mine", limit = 100) }.channels.filter { c -> listOf("orbit", "silverline", "racing", "square", "copper").none { it in c.key } }
        .map { Card(it.key, "channel", it.name, number = it.number) }
}
