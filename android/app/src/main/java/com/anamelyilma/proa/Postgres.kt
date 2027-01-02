package com.anamelyilma.proa

import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.Closeable
import java.io.DataInputStream
import java.io.DataOutputStream
import java.io.EOFException
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URLDecoder
import java.security.KeyStore
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.Base64
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

// A small PostgreSQL client: an encrypted connection, a login, and queries with text values. A full driver would be
// larger than this whole app, and does not support Android.

/** A problem the user can fix, in their words. It never holds the password. */
class CloudProblem(message: String) : Exception(message)

class PgError(val code: String, message: String) : IOException(message)

class PgAddress(val user: String, val password: String, val host: String, val port: Int, val database: String) {
    val local get() = host == "localhost" || host == "127.0.0.1"
}

private val address = Regex("""^postgres(?:ql)?://([^:@/]+):(.*)@([^@:/?]+)(?::(\d{1,5}))?(?:/([^?]*))?(?:\?(.*))?$""")

/** Reads the same connection string as the desktop. Special characters in the password work with and without URL-encoding. */
fun parseAddress(text: String): PgAddress {
    val conn = text.trim()
    if (!conn.startsWith("postgres://") && !conn.startsWith("postgresql://")) throw CloudProblem("This is not a connection string. It starts with postgresql://")
    if ("[YOUR-PASSWORD]" in conn.uppercase() || "[YOUR-DATABASE-PASSWORD]" in conn.uppercase()) throw CloudProblem("Replace the password placeholder with your database password.")
    val m = address.find(conn) ?: throw CloudProblem("This connection string cannot be read. Copy it again from your database.")
    fun decoded(s: String) = runCatching { URLDecoder.decode(s.replace("+", "%2B"), "UTF-8") }.getOrDefault(s)
    val (user, password, host, port, database, options) = m.destructured
    val a = PgAddress(decoded(user), decoded(password), host, port.ifEmpty { "5432" }.toInt(), decoded(database).ifEmpty { "postgres" })
    if ("sslmode=disable" in options && !a.local) throw CloudProblem("This connection is not encrypted. Remove sslmode from the connection string.")
    return a
}

/**
 * One connection. pin is the fingerprint of the authority that the server showed at the first connection, or "": databases
 * such as Supabase use their own, which no phone knows. From then on, only the same one is accepted.
 */
class Postgres(private val at: PgAddress, pin: String) : Closeable {
    var pin = pin
        private set
    private var socket = Socket()
    private lateinit var input: DataInputStream
    private lateinit var output: DataOutputStream

    init {
        try {
            socket.connect(InetSocketAddress(at.host, at.port), 12_000)
            socket.soTimeout = 30_000
            socket.tcpNoDelay = true
            open()
            if (!at.local) {
                output.writeInt(8); output.writeInt(80877103) // asks for encryption
                output.flush()
                if (input.read() != 'S'.code) throw CloudProblem("This database does not offer an encrypted connection.")
                socket = secure(socket)
                open()
            }
            logIn()
        } catch (e: Throwable) {
            close()
            throw e
        }
    }

    private fun open() {
        input = DataInputStream(BufferedInputStream(socket.getInputStream()))
        output = DataOutputStream(socket.getOutputStream().buffered())
    }

    override fun close() { runCatching { socket.close() } }

    private fun secure(plain: Socket): SSLSocket {
        val system = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm()).apply { init(null as KeyStore?) }
            .trustManagers.filterIsInstance<X509TrustManager>().first()
        val trust = object : X509TrustManager {
            override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
            override fun checkClientTrusted(chain: Array<X509Certificate>, type: String) = throw CertificateException()
            override fun checkServerTrusted(chain: Array<X509Certificate>, type: String) {
                // A certificate that stands alone has no authority to vouch for the name, so there only the key counts
                if (chain.size > 1 && !covers(chain[0], at.host)) throw CertificateException("The certificate belongs to another server")
                if (pin.isEmpty() && runCatching { system.checkServerTrusted(chain, type) }.isSuccess) return
                chain.forEach { it.checkValidity() }
                for (i in 1 until chain.size) chain[i - 1].verify(chain[i].publicKey)
                val top = Base64.getEncoder().encodeToString(MessageDigest.getInstance("SHA-256").digest(chain.last().publicKey.encoded))
                if (pin.isNotEmpty() && pin != top) throw CertificateException(CHANGED)
                pin = top
            }
        }
        val tls = SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), SecureRandom()) }
        val s = tls.socketFactory.createSocket(plain, at.host, at.port, true) as SSLSocket
        s.sslParameters = s.sslParameters.apply { runCatching { serverNames = listOf(SNIHostName(at.host)) } } // an IP address has none
        s.startHandshake()
        return s
    }

    private fun send(type: Char?, vararg parts: Any) {
        val body = ByteArrayOutputStream()
        val out = DataOutputStream(body)
        for (p in parts) when (p) {
            is String -> { out.write(p.toByteArray()); out.write(0) }
            is Int -> out.writeInt(p)
            is Short -> out.writeShort(p.toInt())
            is ByteArray -> out.write(p)
        }
        if (type != null) output.write(type.code)
        output.writeInt(body.size() + 4)
        body.writeTo(output)
    }

    private class Message(val type: Char, val body: ByteArray) {
        val data = DataInputStream(body.inputStream())
        fun text(): String { // ends with a zero
            val out = ByteArrayOutputStream()
            while (true) { val b = data.read(); if (b <= 0) break; out.write(b) }
            return out.toString("UTF-8")
        }
    }

    private fun receive(): Message {
        while (true) {
            val type = input.read()
            if (type < 0) throw EOFException("The database closed the connection")
            val size = input.readInt() - 4
            if (size !in 0..100_000_000) throw IOException("The database sent something unreadable")
            val m = Message(type.toChar(), ByteArray(size).also { input.readFully(it) })
            if (m.type != 'N' && m.type != 'S') return m // notices and settings
        }
    }

    private fun error(m: Message): PgError {
        var code = ""; var text = ""
        while (true) {
            val field = m.data.read()
            if (field <= 0) break
            val value = m.text()
            if (field == 'C'.code) code = value
            if (field == 'M'.code) text = value
        }
        return PgError(code, text)
    }

    private fun logIn() {
        send(null, 196608, "user", at.user, "database", at.database, "client_encoding", "UTF8", "application_name", "ProA Android", byteArrayOf(0))
        output.flush()
        var scram: Scram? = null
        while (true) {
            val m = receive()
            when (m.type) {
                'E' -> throw error(m)
                'Z' -> return
                'R' -> when (val kind = m.data.readInt()) {
                    0 -> if (scram != null && !scram.proven) throw IOException("The database did not prove who it is")
                    3 -> send('p', at.password)
                    5 -> {
                        val salt = ByteArray(4).also { m.data.readFully(it) }
                        fun md5(b: ByteArray) = MessageDigest.getInstance("MD5").digest(b).joinToString("") { "%02x".format(it) }
                        send('p', "md5" + md5(md5((at.password + at.user).toByteArray()).toByteArray() + salt))
                    }
                    10 -> {
                        val ways = generateSequence { m.text().ifEmpty { null } }.toList()
                        if ("SCRAM-SHA-256" !in ways) throw CloudProblem("ProA does not know how this database logs in.")
                        scram = Scram(at.password)
                        val hello = scram.first().toByteArray()
                        send('p', "SCRAM-SHA-256", hello.size, hello)
                    }
                    11 -> send('p', scram!!.second(String(m.body, 4, m.body.size - 4)).toByteArray())
                    12 -> scram!!.check(String(m.body, 4, m.body.size - 4))
                    else -> throw CloudProblem("ProA does not know how this database logs in ($kind).")
                }
            }
            output.flush()
        }
    }

    /** Runs one statement. $1, $2 … take the values, so text in them is never read as SQL. */
    fun query(sql: String, vararg values: String): List<List<String>> {
        send('P', "", sql, 0.toShort())
        val bound = ByteArrayOutputStream()
        DataOutputStream(bound).apply {
            writeShort(0); writeShort(values.size)
            for (v in values) { val b = v.toByteArray(); writeInt(b.size); write(b) }
            writeShort(0)
        }
        send('B', "", "", bound.toByteArray())
        send('E', "", 0)
        send('S')
        output.flush()
        val rows = ArrayList<List<String>>()
        var problem: PgError? = null
        while (true) {
            val m = receive()
            when (m.type) {
                'D' -> rows += List(m.data.readShort().toInt()) {
                    val size = m.data.readInt()
                    if (size < 0) "" else String(ByteArray(size).also { m.data.readFully(it) })
                }
                'E' -> problem = error(m)
                'Z' -> { problem?.let { throw it }; return rows }
            }
        }
    }

    companion object {
        const val CHANGED = "The identity of this database changed"
    }
}

/** Whether a certificate is for this server. */
internal fun covers(cert: X509Certificate, host: String): Boolean {
    val names = cert.subjectAlternativeNames?.filter { it[0] == 2 || it[0] == 7 }?.map { it[1].toString() }.orEmpty()
        .ifEmpty { Regex("CN=([^,]+)").find(cert.subjectX500Principal.name)?.groupValues?.drop(1).orEmpty() }
    return names.any { n -> n.equals(host, true) || n.startsWith("*.") && host.substringAfter('.', "").equals(n.drop(2), true) }
}

/** The SCRAM-SHA-256 login: neither side ever sends the password, and the server has to prove that it knows it too. */
internal class Scram(private val password: String, private val nonce: String = ByteArray(18).also { SecureRandom().nextBytes(it) }.let { Base64.getEncoder().encodeToString(it) }) {
    private val hello = "n=,r=$nonce"
    private var signature = ""
    var proven = false
        private set

    fun first() = "n,,$hello"

    fun second(challenge: String): String {
        val fields = challenge.split(",").associate { it.substringBefore("=") to it.substringAfter("=") }
        val all = fields["r"].orEmpty()
        val rounds = fields["i"]?.toIntOrNull() ?: 0
        if (!all.startsWith(nonce) || all.length == nonce.length || rounds !in 1..1_000_000) throw IOException("The database sent an unreadable login")
        val salted = hash(password, Base64.getDecoder().decode(fields["s"]), rounds)
        val clientKey = hmac(salted, "Client Key")
        val end = "c=biws,r=$all"
        val auth = "$hello,$challenge,$end"
        val mine = hmac(MessageDigest.getInstance("SHA-256").digest(clientKey), auth)
        signature = Base64.getEncoder().encodeToString(hmac(hmac(salted, "Server Key"), auth))
        val proof = ByteArray(32) { (clientKey[it].toInt() xor mine[it].toInt()).toByte() }
        return "$end,p=" + Base64.getEncoder().encodeToString(proof)
    }

    fun check(answer: String) {
        proven = signature.isNotEmpty() && MessageDigest.isEqual(answer.removePrefix("v=").toByteArray(), signature.toByteArray())
        if (!proven) throw IOException("The database did not prove who it is")
    }

    private fun hash(password: String, salt: ByteArray, rounds: Int): ByteArray {
        val mac = Mac.getInstance("HmacSHA256").apply { init(SecretKeySpec(password.toByteArray(), "HmacSHA256")) }
        var u = mac.doFinal(salt + byteArrayOf(0, 0, 0, 1))
        val out = u.copyOf()
        repeat(rounds - 1) {
            u = mac.doFinal(u)
            for (i in out.indices) out[i] = (out[i].toInt() xor u[i].toInt()).toByte()
        }
        return out
    }

    private fun hmac(key: ByteArray, text: String): ByteArray = Mac.getInstance("HmacSHA256").apply { init(SecretKeySpec(key, "HmacSHA256")) }.doFinal(text.toByteArray())
}
