package com.anamelyilma.proa

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class RepeatTest {
    private fun task(repeat: String, start: String) = Task(id = "1", title = "x", startDate = start, recurrence = repeat)

    private fun check(repeat: String, start: String, today: String, want: String) =
        assertEquals("$repeat from $start done on $today", want to "", nextDates(task(repeat, start), today))

    @Test
    fun chosenDays() {
        check("weekly:1,2", "2026-12-28", "2026-12-28", "2026-12-29") // Monday, then Tuesday
        check("weekly:1,2", "2026-12-29", "2026-12-29", "2027-01-04") // then Monday of the next week
        check("weekly:1,2", "2026-12-28", "2026-12-31", "2027-01-04") // finished late: no day in the past
        check("weekly:0", "2026-12-27", "2026-12-27", "2027-01-03")
        check("weekly", "2026-12-28", "2026-12-28", "2027-01-04")
        check("monthly:1,15", "2026-12-15", "2026-12-15", "2027-01-01")
        check("monthly:31", "2027-01-31", "2027-01-31", "2027-02-28") // a short month: its last day
        check("monthly:31", "2027-02-28", "2027-02-28", "2027-03-31")
        check("monthly:30,31", "2027-02-28", "2027-02-28", "2027-03-30")
    }

    @Test
    fun invalidRepeats() {
        for (bad in listOf("weekly:", "weekly:7", "monthly:0", "monthly:32", "daily:1", "weekly:x", "sometimes")) {
            assertThrows(bad, IllegalArgumentException::class.java) { repeatDays(bad) }
        }
        assertThrows(IllegalArgumentException::class.java) { nextDates(task(NONE, "2027-01-01"), "2027-01-01") }
        assertThrows(IllegalArgumentException::class.java) { nextDates(task(DAILY, ""), "2027-01-01") }
    }

    @Test
    fun lateRepeatSkipsPastDates() {
        check("daily", "2026-12-20", "2026-12-30", "2026-12-30")
        check("weekly", "2026-12-20", "2026-12-30", "2027-01-03")
        check("daily", "2027-01-05", "2026-12-30", "2027-01-06")
        check("yearly", "2024-02-29", "2027-06-01", "2028-02-29")
    }

    @Test
    fun monthlyReturnsToDay31() {
        var t = task(MONTHLY, "2027-01-31")
        for (want in listOf("2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31")) {
            t = t.copy(startDate = nextDates(t, "2027-01-31").first, recurDay = t.aimedDay())
            assertEquals(want, t.startDate)
        }
    }

    @Test
    fun rangeKeepsItsLength() {
        val t = task(WEEKLY, "2026-12-28").copy(dateType = RANGE, endDate = "2026-12-30")
        assertEquals("2027-01-04" to "2027-01-06", nextDates(t, "2026-12-28"))
    }

    @Test
    fun reminderMovesWithTheTask() {
        fun shift(reminder: String) = shiftReminder(reminder, "2027-01-01", "2027-01-10")
        assertEquals("2027-01-10T09:00", shift("2027-01-01T09:00"))
        assertEquals("2027-01-09T09:00:00", shift("2026-12-31T09:00:00"))
        assertEquals("2027-01-10T09:00:00Z", shift("2027-01-01T09:00:00Z"))
        assertEquals("2027-01-10T09:00:00+03:00", shift("2027-01-01T09:00:00.5+03:00"))
        assertEquals("", shift(""))
        assertEquals("", shift("soon"))
        assertEquals("", shiftReminder("2027-01-01T09:00", "", "2027-01-10"))
    }

    @Test
    fun texts() {
        for ((repeat, want) in listOf(
            "none" to "", "daily" to "Every day", "weekly" to "Every week", "weekly:0,3,1" to "Mon, Wed, Sun",
            "monthly" to "Every month", "monthly:15,1" to "Monthly on 1, 15", "yearly" to "Every year",
        )) assertEquals(want, repeatText(repeat))
    }
}
