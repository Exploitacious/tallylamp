package tallylamp.core.house

import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import okhttp3.HttpUrl
import tallylamp.core.wire.Boot
import tallylamp.core.wire.PairStart
import tallylamp.core.wire.PairState

/** What letting a screen in needs of the server. */
interface PairHouse {
    suspend fun pair(screen: String, kind: String = "tv"): Answer<PairStart>
    suspend fun paired(secret: String): Answer<PairState>
    suspend fun boot(home: Boolean = false, start: Boolean = false): Answer<Boot>
    fun approveAt(code: String): HttpUrl
}

sealed interface PairStep {
    /** Show [code], and [at] as a QR code: a grown-up who is signed in lets the screen in with either. [expires] in unix seconds. */
    data class Code(val code: String, val at: HttpUrl, val expires: Long) : PairStep

    /** It goes on trying. */
    data class Trouble(val why: Failed) : PairStep

    /** Let in. [Boot.state] says what comes next: "pick-profile", or "ready" when only one person can be meant. */
    data class In(val boot: Boot) : PairStep
}

/** Lets this screen in with a code. A code that has expired is followed by another one; the flow ends when the screen is in. */
fun PairHouse.pairing(screen: String, kind: String = "tv"): Flow<PairStep> = flow {
    while (true) {
        val start = when (val answer = pair(screen, kind)) {
            is Good -> answer.value
            is Failed -> {
                emit(PairStep.Trouble(answer))
                delay((answer as? Failed.Refused)?.retryAfter ?: if (answer is Failed.Refused) 30.seconds else 5.seconds)
                continue
            }
        }
        val code = PairStep.Code(start.code, approveAt(start.code), start.expires)
        emit(code)
        var trouble = false
        waiting@ while (true) {
            delay(POLL)
            when (val answer = paired(start.secret)) {
                is Good -> {
                    if (trouble) emit(code)
                    trouble = false
                    when (answer.value.state) {
                        "approved" -> {
                            emit(PairStep.In(booted { emit(PairStep.Trouble(it)) }))
                            return@flow
                        }
                        "expired" -> break@waiting
                    }
                }
                is Failed -> if (!trouble) { // the code is still good; the house may only be starting again
                    trouble = true
                    emit(PairStep.Trouble(answer))
                }
            }
        }
    }
}

/** The approval is given once and is kept as a cookie by now: from here on only this may be asked again. */
private suspend fun PairHouse.booted(trouble: suspend (Failed) -> Unit): Boot {
    while (true) {
        when (val answer = boot()) {
            is Good -> return answer.value
            is Failed -> trouble(answer)
        }
        delay(POLL)
    }
}

private val POLL = 2.seconds
