package com.anamelyilma.proa

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.LocalDate

class MonthTest {
    private val today = LocalDate.of(2027, 1, 2)

    @Test
    fun months() {
        val jan = Month.of(today, false)
        assertEquals("January 2027", jan.name); assertEquals("Tahsas, Tir 2019", jan.other); assertEquals(31, jan.days.size)
        val tahsas = Month.of(today, true)
        assertEquals("Tahsas 2019", tahsas.name); assertEquals(30, tahsas.days.size); assertEquals(today, tahsas.days[23])
    }

    @Test
    fun everyDayIsInExactlyOneMonth() {
        for (ethiopian in listOf(false, true)) {
            val first = Month.of(today, ethiopian)
            val days = (0..80).flatMap { Month(ethiopian, first.index + it).days }
            days.zipWithNext { a, b -> assertEquals(a.plusDays(1), b) }
        }
    }

    @Test
    fun pagume() {
        assertEquals(6, Month.of(LocalDate.of(2027, 9, 11), true).days.size) // leap year 2019
        assertEquals(5, Month.of(LocalDate.of(2026, 9, 10), true).days.size)
        assertEquals("Nehase, Pagume, Meskerem 2020", Month.of(LocalDate.of(2027, 9, 11), false).other)
    }
}
