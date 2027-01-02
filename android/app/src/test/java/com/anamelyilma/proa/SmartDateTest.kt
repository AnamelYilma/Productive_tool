package com.anamelyilma.proa

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

private const val TODAY = "2026-12-31" // a Thursday

class SmartDateTest {
    private fun parse(text: String, base: String = "", now: String = "10:00") = parseSmartDate(text, TODAY, base, now)

    private fun ok(text: String, title: String, date: String, time: String = "") =
        assertEquals(text, SmartDate(title, date, time), parse(text))

    @Test
    fun datesAndTimes() {
        ok("Call Abel tomorrow 3pm", "Call Abel", "2027-01-01", "15:00")
        ok("tomorrow call Abel at 3:30 pm", "call Abel", "2027-01-01", "15:30")
        ok("Call Abel tomorrow about rent", "Call Abel about rent", "2027-01-01")
        ok("Lunch today 12pm", "Lunch", TODAY, "12:00")
        ok("Backup today 12am", "Backup", TODAY, "00:00")
        ok("Meeting friday at 14:30", "Meeting", "2027-01-01", "14:30")
        ok("Meeting thursday", "Meeting", "2027-01-07")
        ok("Meeting on Mon", "Meeting", "2027-01-04")
        ok("Pay rent in 2 weeks", "Pay rent", "2027-01-14")
        ok("Pay rent Jan 5", "Pay rent", "2027-01-05")
        ok("Pay rent on 5th January 2028", "Pay rent", "2028-01-05")
        ok("Trip dec 30", "Trip", "2027-12-30")
        ok("Trip 2027-02-03 09:15", "Trip", "2027-02-03", "09:15")
        ok("Visit the day after tomorrow", "Visit", "2027-01-02")
        ok("አበበን ደውል tomorrow 3pm", "አበበን ደውል", "2027-01-01", "15:00")
    }

    @Test
    fun besideAmharicLettersAndWideSpaces() {
        ok("ደውልtomorrow", "ደውል", "2027-01-01")
        ok("tomorrowደውል", "ደውል", "2027-01-01")
        ok("Call\u00a0Abel in\u00a02\u00a0days , please", "Call Abel, please", "2027-01-02")
    }

    @Test
    fun timeWithoutADate() {
        assertEquals(TODAY, parse("Call 3pm")?.date)
        assertEquals("2027-01-01", parse("Call 3pm", now = "17:00")?.date)
        assertEquals("2027-03-01", parse("Call 3pm", "2027-03-01", "17:00")?.date)
        assertEquals(TODAY, parse("Call today 3pm", now = "17:00")?.date)
    }

    @Test
    fun ordinaryTitlesStay() {
        for (text in listOf(
            "Buy milk", "Buy sun cream", "Read John 3:16", "Friday's report", "Call 5 people", "I may go",
            "Fix bug at 3", "tomorrow", "Feb 31 test", "March plan",
        )) assertNull(text, parse(text))
    }
}
