package com.anamelyilma.proa

import org.junit.Assert.assertEquals
import org.junit.Test

class LaterTest {
    private fun early(day: String, reminder: String, subDay: String? = null) =
        Ring(Task("t", "x", startDate = day, reminderAt = reminder), subDay?.let { Subtask("s", "t", "y", startDate = it, reminderAt = reminder) }).early

    @Test
    fun laterIsLongerWhenThereIsTime() {
        assertEquals(true, early("2027-01-03", "2027-01-02T15:00"))
        assertEquals(false, early("2027-01-02", "2027-01-02T15:00"))
        assertEquals(false, early("", "2027-01-02T15:00"))
        assertEquals(false, early("2027-01-05", "2027-01-02T15:00", "2027-01-02")) // the day of the sub-task counts
        assertEquals(true, early("2027-01-05", "2027-01-02T15:00", "")) // without one, the day of its task
        assertEquals(60, Prefs.later(Ring(Task("t", "x", startDate = "2027-01-03", reminderAt = "2027-01-02T15:00"))))
        assertEquals(5, Prefs.later(Ring(Task("t", "x", startDate = "2027-01-02", reminderAt = "2027-01-02T15:00"))))
    }
}
