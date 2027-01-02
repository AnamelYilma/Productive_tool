package com.anamelyilma.proa

import java.time.LocalDate

// Ported from internal/ethcal/ethcal.go.

data class EthDate(val year: Int, val month: Int, val day: Int)

val ETH_MONTHS = listOf(
    "Meskerem", "Tikimt", "Hidar", "Tahsas", "Tir", "Yekatit", "Megabit",
    "Miazia", "Ginbot", "Sene", "Hamle", "Nehase", "Pagume",
)

val ETH_MONTHS_AM = listOf(
    "መስከረም", "ጥቅምት", "ኅዳር", "ታኅሣሥ", "ጥር", "የካቲት", "መጋቢት",
    "ሚያዝያ", "ግንቦት", "ሰኔ", "ሐምሌ", "ነሐሴ", "ጳጉሜ",
)

// Julian day numbers: one Ethiopian year before 1/1/1, and 1970-01-01.
private const val ETH_EPOCH = 1723856
private const val UNIX_EPOCH = 2440588

/** 0 for a month outside 1..13. */
fun ethDaysInMonth(year: Int, month: Int): Int = when (month) {
    in 1..12 -> 30
    13 -> if (year.mod(4) == 3) 6 else 5
    else -> 0
}

/** Throws IllegalArgumentException for a day before the Ethiopian year 1. */
fun LocalDate.toEthiopian(): EthDate {
    val diff = (toEpochDay() + UNIX_EPOCH - ETH_EPOCH).toInt()
    val r = diff.mod(1461)
    val n = r % 365 + 365 * (r / 1460)
    val year = 4 * diff.floorDiv(1461) + r / 365 - r / 1460
    require(year >= 1) { "$this is before the Ethiopian calendar" }
    return EthDate(year, n / 30 + 1, n % 30 + 1)
}

fun EthDate.toGregorian(): LocalDate {
    require(year >= 1 && day in 1..ethDaysInMonth(year, month)) { "invalid Ethiopian date $year-$month-$day" }
    val jdn = ETH_EPOCH + 365L * year + year / 4 + 30 * month + day - 31
    return LocalDate.ofEpochDay(jdn - UNIX_EPOCH)
}
