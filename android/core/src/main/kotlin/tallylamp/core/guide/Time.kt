package tallylamp.core.guide

import java.util.Calendar
import java.util.GregorianCalendar
import java.util.TimeZone

/** The first and the last moment the guide can show. */
data class Extent(val from: Long, val to: Long)

/**
 * Times as somebody in the house reads them. [floorHalf] is called while drawing, so it asks the zone for
 * an offset and nothing else; day and hour arithmetic goes through a calendar, because a day is not always
 * 24 hours. Used from one thread.
 */
class WallClock(private val zone: TimeZone) {
    private val calendar = GregorianCalendar(zone)

    /** The half hour on the wall at or before [t]. Some zones are 45 minutes off. */
    fun floorHalf(t: Long): Long {
        val off = zone.getOffset(t * 1000) / 1000L
        return (t + off).floorDiv(HALF_HOUR) * HALF_HOUR - off
    }

    fun ceilHalf(t: Long): Long = floorHalf(t + HALF_HOUR - 1)

    fun midnight(t: Long): Long = timeOn(t, 0, 0)

    /** The same time on the wall, some days away. */
    fun daysOn(t: Long, days: Int): Long {
        calendar.timeInMillis = t * 1000
        calendar.add(Calendar.DAY_OF_MONTH, days)
        return calendar.timeInMillis / 1000
    }

    /** [hour]:[minute] on the day that holds [t]. */
    fun timeOn(t: Long, hour: Int, minute: Int): Long {
        calendar.timeInMillis = t * 1000
        calendar.set(Calendar.HOUR_OF_DAY, hour)
        calendar.set(Calendar.MINUTE, minute)
        calendar.set(Calendar.SECOND, 0)
        calendar.set(Calendar.MILLISECOND, 0)
        return calendar.timeInMillis / 1000
    }

    /** The earliest the guide ever goes back, however much the server holds. */
    fun oldest(now: Long): Long = floorHalf(daysOn(midnight(now), -8))

    /**
     * How far the guide reaches. [first] and [last] are what the server says it holds (0 when it does not):
     * without them, from yesterday to four days ahead. Never less than what is on now needs, never more
     * than eight days back or fifteen ahead.
     */
    fun extent(now: Long, first: Long, last: Long): Extent {
        val today = midnight(now)
        val from = maxOf(if (first > 0) first else daysOn(today, -1), oldest(now))
        val to = minOf(if (last > 0) last else daysOn(today, 4), daysOn(today, 15))
        return Extent(floorHalf(minOf(from, now - 2 * HOUR)), ceilHalf(maxOf(to, now + 12 * HOUR)))
    }
}
