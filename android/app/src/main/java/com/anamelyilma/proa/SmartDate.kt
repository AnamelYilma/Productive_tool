package com.anamelyilma.proa

import java.time.LocalDate

// Reads a date and time out of a task title: "Call Abel tomorrow 3pm".
// Ported from frontend/src/utils/smart-date.ts.

/** title is without the date and time words; time is HH:MM, or "" when only a date was found. */
data class SmartDate(val title: String, val date: String, val time: String)

private val MONTH_KEYS = listOf("jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec")
private val DAY_KEYS = listOf("sun", "mon", "tue", "wed", "thu", "fri", "sat")

// \b, \w, \d and \s mean different things on the JVM, on Android and in JavaScript, so the classes are spelled out.
private const val B = "(?<![A-Za-z0-9_])" // JavaScript's \b before a word
private const val S = """[\s\p{Z}]"""
private const val END = "(?![A-Za-z0-9_'’])" // "Friday's report" is a name, not a date
private const val MONTH =
    "(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)"
private const val DAY_FULL = "(?:sunday|monday|tuesday|wednesday|thursday|friday|saturday)"
private const val DAY_SHORT = "(?:sun|mon|tues?|wed|thur?s?|fri|sat)"
private const val PREP = "(?:$B(?:on|by)$S+)?"

/** read gets the matched groups ("" for an unused one) and today. */
private class SmartRule(source: String, val read: (List<String>, LocalDate) -> String?) {
    val pattern = Regex(source + END, RegexOption.IGNORE_CASE)
}

private fun real(year: Int, month: Int, day: Int): LocalDate? = runCatching { LocalDate.of(year, month, day) }.getOrNull()

private fun monthDay(today: LocalDate, monthName: String, day: String, year: String): String? {
    val month = MONTH_KEYS.indexOf(monthName.take(3).lowercase()) + 1
    val date = if (year.isNotEmpty()) {
        real(year.toInt(), month, day.toInt())
    } else {
        real(today.year, month, day.toInt())?.takeIf { it >= today } ?: real(today.year + 1, month, day.toInt())
    }
    return date?.toString()
}

// These compile once, when the first title is read: Kotlin sets up a file's values on its first use.
private val DATE_RULES = listOf(
    SmartRule("$PREP$B([0-9]{4})-([0-9]{2})-([0-9]{2})") { m, _ -> real(m[1].toInt(), m[2].toInt(), m[3].toInt())?.toString() },
    SmartRule("$B(?:the$S+)?day after tomorrow") { _, today -> today.plusDays(2).toString() },
    SmartRule("$PREP$B(?:tomorrow|tmrw?)") { _, today -> today.plusDays(1).toString() },
    SmartRule("$PREP${B}today") { _, today -> today.toString() },
    SmartRule("${B}in$S+([0-9]{1,3})$S+(day|week)s?") { m, today ->
        today.plusDays(m[1].toLong() * if (m[2].lowercase() == "week") 7 else 1).toString()
    },
    SmartRule("${B}next week") { _, today -> today.plusDays(7).toString() },
    SmartRule("$PREP$B$MONTH\\.?$S+([0-9]{1,2})(?:st|nd|rd|th)?(?:,?$S+(20[0-9]{2}))?") { m, today -> monthDay(today, m[1], m[2], m[3]) },
    SmartRule("$PREP$B([0-9]{1,2})(?:st|nd|rd|th)?$S+$MONTH(?:,?$S+(20[0-9]{2}))?") { m, today -> monthDay(today, m[2], m[1], m[3]) },
    // Short names need a word before them, so "Buy sun cream" stays as it is
    SmartRule("(?:$PREP(?:$B(?:this|next)$S+)?$B($DAY_FULL)|$B(?:on|by|this|next)$S+($DAY_SHORT))") { m, today ->
        val wanted = DAY_KEYS.indexOf(m[1].ifEmpty { m[2] }.take(3).lowercase())
        val ahead = (wanted - today.dayOfWeek.value).mod(7)
        today.plusDays(if (ahead == 0) 7 else ahead.toLong()).toString()
    },
)

private fun hhmm(hour: Int, minute: String) = "${hour.toString().padStart(2, '0')}:${minute.ifEmpty { "00" }}"

private val TIME_RULES = listOf(
    SmartRule("(?:${B}at$S+)?$B(1[0-2]|0?[1-9])(?::([0-5][0-9]))?$S*([ap])\\.?m\\.?") { m, _ ->
        hhmm(m[1].toInt() % 12 + if (m[3].lowercase() == "p") 12 else 0, m[2])
    },
    // "3:16" alone may be a verse or a score, so a 24-hour time needs "at" or two digits
    SmartRule("(?:${B}at$S+([01]?[0-9]|2[0-3])|$B([01][0-9]|2[0-3])):([0-5][0-9])") { m, _ ->
        hhmm(m[1].ifEmpty { m[2] }.toInt(), m[3])
    },
)

private val SPACES = Regex("$S+")
private val SPACE_BEFORE_MARK = Regex(" ([,.;:!?])")

/** The value found ("" for none) and the text without it. */
private fun take(text: String, rules: List<SmartRule>, today: LocalDate): Pair<String, String> {
    for (rule in rules) {
        val m = rule.pattern.find(text) ?: continue
        val value = rule.read(m.groupValues, today) ?: continue
        return value to text.replaceRange(m.range, " ")
    }
    return "" to text
}

/**
 * Returns null when the title holds no date or time.
 * base is the date already chosen for the task ("" for none); now is the local time as HH:MM.
 */
fun parseSmartDate(text: String, today: String, base: String, now: String): SmartDate? {
    val todayDate = LocalDate.parse(today)
    val (date, withoutDate) = take(text, DATE_RULES, todayDate)
    val (time, rest) = take(withoutDate, TIME_RULES, todayDate)
    if (date.isEmpty() && time.isEmpty()) return null

    val title = rest.replace(SPACES, " ").replace(SPACE_BEFORE_MARK, "\$1").trim { it in " ,;:-" }
    if (title.isEmpty()) return null

    var day = date.ifEmpty { base.ifEmpty { today } }
    // "3pm" typed at 5pm means tomorrow
    if (date.isEmpty() && day == today && time <= now) day = todayDate.plusDays(1).toString()
    return SmartDate(title, day, time)
}
