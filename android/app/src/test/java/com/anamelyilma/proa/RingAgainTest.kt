package com.anamelyilma.proa

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.LocalDateTime

class RingAgainTest {
    private fun next(now: String, every: Int, quiet: Boolean = true) = Reminders.ringAgain(LocalDateTime.parse("2027-01-02T$now"), every, 60, quiet)

    @Test
    fun ringsUntilYes() {
        assertEquals("2027-01-02T16:00", next("15:00", ASK_SETTINGS))
        assertEquals("2027-01-02T15:10", next("15:00", 10))
        assertEquals(NO_MORE_RINGS, next("15:00", 0))
    }

    @Test
    fun waitsForTheMorning() {
        assertEquals("2027-01-02T21:59", next("20:59", 60))
        assertEquals("2027-01-03T07:00", next("21:30", 60))
        assertEquals("2027-01-03T07:00", next("23:30", 60)) // past midnight
        assertEquals("2027-01-02T07:00", next("03:00", 60))
        assertEquals("2027-01-03T00:30", next("23:30", 60, false))
    }
}
