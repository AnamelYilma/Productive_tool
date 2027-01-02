package com.anamelyilma.proa

import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class EthCalTest {
    @Test
    fun knownDates() {
        for ((iso, eth, month) in listOf(
            Triple("2023-09-11", EthDate(2015, 13, 6), "Pagume"), // leap day
            Triple("2023-09-12", EthDate(2016, 1, 1), "Meskerem"),
            Triple("2024-09-10", EthDate(2016, 13, 5), "Pagume"),
            Triple("2024-09-11", EthDate(2017, 1, 1), "Meskerem"),
            Triple("2025-09-11", EthDate(2018, 1, 1), "Meskerem"),
            Triple("2026-09-11", EthDate(2019, 1, 1), "Meskerem"),
            Triple("2026-12-30", EthDate(2019, 4, 21), "Tahsas"),
            Triple("2027-09-11", EthDate(2019, 13, 6), "Pagume"), // leap day
            Triple("2027-09-12", EthDate(2020, 1, 1), "Meskerem"),
            Triple("2024-02-29", EthDate(2016, 6, 21), "Yekatit"),
        )) {
            assertEquals(eth, LocalDate.parse(iso).toEthiopian())
            assertEquals(iso, eth.toGregorian().toString())
            assertEquals(month, ETH_MONTHS[eth.month - 1])
        }
        assertEquals(13, ETH_MONTHS.size)
        assertEquals(13, ETH_MONTHS_AM.size)
    }

    @Test
    fun monthLengths() {
        for (year in 2015..2020) {
            for (month in 1..12) assertEquals(30, ethDaysInMonth(year, month))
            assertEquals(if (year == 2015 || year == 2019) 6 else 5, ethDaysInMonth(year, 13))
        }
        assertEquals(0, ethDaysInMonth(2019, 0))
        assertEquals(0, ethDaysInMonth(2019, 14))
    }

    @Test
    fun invalidDates() {
        for (bad in listOf(EthDate(2016, 13, 6), EthDate(2019, 1, 31), EthDate(2019, 14, 1), EthDate(2019, 1, 0), EthDate(0, 1, 1))) {
            assertThrows(bad.toString(), IllegalArgumentException::class.java) { bad.toGregorian() }
        }
        assertEquals(EthDate(1, 1, 1), EthDate(1, 1, 1).toGregorian().toEthiopian())
        assertThrows(IllegalArgumentException::class.java) { EthDate(1, 1, 1).toGregorian().minusDays(1).toEthiopian() }
    }

    @Test
    fun everyDayGoesThereAndBack() {
        var day = LocalDate.of(2023, 1, 1)
        while (day.year < 2029) {
            val eth = day.toEthiopian()
            assertTrue("$day is $eth", eth.day in 1..ethDaysInMonth(eth.year, eth.month))
            assertEquals(day, eth.toGregorian())
            day = day.plusDays(1)
        }
    }
}
