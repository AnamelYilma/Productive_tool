package com.anamelyilma.proa

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class CloudTest {
    @Test
    fun readsConnectionStrings() {
        fun read(s: String) = parseAddress(s).run { "$user|$password|$host|$port|$database" }
        assertEquals("postgres.abc|p@ss:w/o#r?d|aws-0.pooler.example.com|5432|postgres", read(" postgresql://postgres.abc:p@ss:w/o#r?d@aws-0.pooler.example.com:5432/postgres\n"))
        assertEquals("u|a@b%|h.example|6543|db", read("postgres://u:a%40b%25@h.example:6543/db?sslmode=require"))
        assertEquals("u|100%+x|h.example|5432|postgres", read("postgresql://u:100%+x@h.example"))
        for ((bad, why) in listOf(
            "https://abc.example.com" to "starts with postgresql://", "postgresql://u:[YOUR-PASSWORD]@h:5432/postgres" to "placeholder",
            "postgresql://hush" to "cannot be read", "postgresql://u:hush@h.example/db?sslmode=disable" to "not encrypted",
        )) {
            val message = assertThrows(CloudProblem::class.java) { parseAddress(bad) }.message!!
            assertTrue(message, why in message && "hush" !in message)
        }
    }

    /** The example of RFC 7677. */
    @Test
    fun scram() {
        val s = Scram("pencil", "rOprNGfwEbeRWgbNEkqO")
        val answer = s.second("r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF\$k0,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096")
        assertTrue(answer, answer.startsWith("c=biws,r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF\$k0,p="))
        assertThrows(java.io.IOException::class.java) { s.check("v=AAAA") }
        assertThrows(java.io.IOException::class.java) { Scram("x", "abc").second("r=other,s=AAAA,i=4096") }
    }

    private val base = mapOf(
        "id" to "1", "title" to "a", "note" to "", "date_type" to "specific", "start_date" to "2027-01-01", "end_date" to "",
        "recur_day" to "0", "updated_at" to "2027-01-01T08:00:00Z", "deleted_at" to "",
    )
    private val now = "2027-01-01T12:00:00Z"
    private fun edit(time: String, vararg change: Pair<String, String>): Row = base + change + ("updated_at" to "2027-01-01T$time:00Z")

    @Test
    fun keepsTheEditsOfBothSides() {
        val both = merge(base, edit("09:00", "title" to "phone"), edit("10:00", "note" to "pc"), now)
        assertEquals("phone pc $now", "${both["title"]} ${both["note"]} ${both["updated_at"]}")
        assertEquals("pc", merge(base, edit("09:00", "title" to "phone"), edit("10:00", "title" to "pc"), now)["title"])
        assertEquals("phone", merge(base, edit("11:00", "title" to "phone"), edit("10:00", "title" to "pc"), now)["title"])
    }

    @Test
    fun datesStayTogether() {
        val row = merge(base, edit("09:00", "date_type" to "range", "end_date" to "2027-01-05"), edit("10:00", "start_date" to "2027-02-01"), now)
        assertEquals("specific 2027-02-01 ", "${row["date_type"]} ${row["start_date"]} ${row["end_date"]}")
    }

    @Test
    fun aLaterEditBringsBackWhatWasDeleted() {
        val gone = edit("09:00", "deleted_at" to "2027-01-01T09:00:00Z")
        assertEquals("", merge(base, edit("10:00", "title" to "new"), gone, now)["deleted_at"])
        assertEquals("2027-01-01T09:00:00Z", merge(base, edit("08:30", "title" to "old"), gone, now)["deleted_at"])
        assertEquals("pc", merge(null, edit("09:00", "title" to "phone"), edit("10:00", "title" to "pc"), now)["title"])
    }

    /** Needs an empty PostgreSQL: its todo_calendar tables are removed. */
    @Test
    fun twoPhonesAndADatabase() {
        val conn = System.getenv("TODO_TEST_POSTGRES")
        assumeTrue(conn != null)
        val a = parseAddress(conn!!)
        fun <T> pg(work: (Postgres) -> T) = Postgres(a, "").use(work)
        val none = List(3) { emptyMap<String, LocalRow>() }
        pg { it.query("DROP SCHEMA IF EXISTS todo_calendar CASCADE") }
        assertThrows(NoTables::class.java) { pg { exchange(it, none, "", 0) } }
        pg { createTables(it); createTables(it) }
        assertEquals("'; DROP TABLE x; --ሰላም \"q\"", pg { it.query("SELECT $1::text", "'; DROP TABLE x; --ሰላም \"q\"") }[0][0])
        assertEquals("42601", assertThrows(PgError::class.java) { pg { it.query("SELEC 1") } }.code)
        assertEquals("28P01", assertThrows(PgError::class.java) { Postgres(PgAddress(a.user, "wrong", a.host, a.port, a.database), "") }.code)

        fun row(t: CloudTable, vararg v: Pair<String, String>): Row =
            t.columns.associateWith { if (t.isNumber(it)) "0" else "" } + ("updated_at" to "2027-01-01T08:00:00Z") + v
        val (lists, tasks, subs) = cloudTables
        val first = listOf(
            mapOf("l" to LocalRow(row(lists, "id" to "l", "name" to "ቤት"), true, null)),
            (1..1200).associate { "t$it" to LocalRow(row(tasks, "id" to "t$it", "title" to "task \"$it\" \\ ሰላም\nx"), true, null) },
            mapOf("s" to LocalRow(row(subs, "id" to "s", "task_id" to "t1", "note" to "phone only"), true, null)),
        )
        val sent = pg { exchange(it, first, "", 0) }
        val other = pg { exchange(it, none, "", 0) }
        assertEquals(sent.rows, other.rows)
        assertEquals("phone only", other.rows[2]["s"]!!["note"])
        assertEquals(0, pg { exchange(it, none, other.id, other.rev) }.rows.sumOf { it.size }) // nothing new

        val t1 = sent.rows[1]["t1"]!!
        fun changed(vararg v: Pair<String, String>) = listOf(emptyMap(), mapOf("t1" to LocalRow(t1 + v, true, t1)), emptyMap<String, LocalRow>())
        pg { exchange(it, changed("title" to "A", "updated_at" to "2027-01-01T09:00:00Z"), sent.id, sent.rev) }
        val merged = pg { exchange(it, changed("note" to "B", "updated_at" to "2027-01-01T10:00:00Z"), sent.id, sent.rev) }.rows[1]["t1"]!!
        assertEquals("A B", "${merged["title"]} ${merged["note"]}")
        assertEquals(merged, pg { exchange(it, none, sent.id, sent.rev) }.rows[1]["t1"])
    }

    @Test
    fun remembersWhoTheDatabaseIs() {
        val conn = System.getenv("TODO_TEST_POSTGRES_TLS")
        assumeTrue(conn != null)
        val a = parseAddress(conn!!)
        val pin = Postgres(a, "").use { assertEquals("1", it.query("SELECT 1")[0][0]); it.pin }
        assertTrue(pin.isNotEmpty())
        Postgres(a, pin).close()
        assertThrows(javax.net.ssl.SSLException::class.java) { Postgres(a, pin.reversed()) }
    }
}
