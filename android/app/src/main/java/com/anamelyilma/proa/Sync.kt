package com.anamelyilma.proa

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.SharedPreferences
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.IOException
import java.net.UnknownHostException
import java.security.KeyStore
import java.time.LocalDateTime
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.net.ssl.SSLException

/** Keeps the phone and the user's own database the same. Everything works without it. */
object Sync {
    private lateinit var app: Context
    private lateinit var file: SharedPreferences
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val one = Mutex()

    var host by mutableStateOf(""); private set // "" when not connected
    var busy by mutableStateOf(""); private set
    var problem by mutableStateOf(""); private set
    var lastSync by mutableStateOf(""); private set

    /** A working connection whose database has no tables yet. It waits for the user's yes. */
    var ask by mutableStateOf<String?>(null); private set

    val on get() = host.isNotEmpty()

    fun init(context: Context) {
        app = context.applicationContext
        file = app.getSharedPreferences("sync", Context.MODE_PRIVATE)
        host = file.getString("host", "")!!
        lastSync = file.getString("last_sync", "")!!
    }

    /** Tries a database and keeps it if it works. create: the user agreed to make the tables. */
    fun connect(text: String, create: Boolean = false) {
        if (busy.isNotEmpty()) return
        problem = ""; ask = null
        scope.launch {
            one.withLock {
                busy = if (create) "Creating tables…" else "Connecting…"
                try {
                    val address = parseAddress(text)
                    Postgres(address, "").use { pg ->
                        if (create) createTables(pg)
                        busy = "Syncing…"
                        // Only kept once it has worked; a wrong connection never replaces a good one
                        trade(pg)
                        file.edit().putString("connection", lock(text.trim())).putString("host", address.host).putString("pin", pg.pin).apply()
                    }
                    host = address.host
                    daily()
                } catch (e: NoTables) {
                    ask = text
                } catch (e: Exception) {
                    problem = explain(e, runCatching { parseAddress(text).host }.getOrDefault(""))
                } finally {
                    busy = ""
                }
            }
        }
    }

    fun cancelAsk() { ask = null }

    /** Forgets the database. The tasks stay, here and there. */
    fun disconnect() {
        app.getSystemService(JobScheduler::class.java).run { cancel(SOON); cancel(DAILY) }
        file.edit().clear().apply()
        host = ""; problem = ""; lastSync = ""
    }

    fun now(): Job = scope.launch { run() }

    /** Syncs once. Returns false when it is worth trying again later. */
    suspend fun run(): Boolean = one.withLock {
        val saved = file.getString("connection", null) ?: return true
        busy = "Syncing…"
        try {
            val address = parseAddress(unlock(saved))
            Postgres(address, file.getString("pin", "")!!).use { trade(it) }
            problem = ""
            true
        } catch (e: Exception) {
            Log.w("ProA", "sync: " + e.javaClass.simpleName)
            problem = explain(e, host)
            e !is IOException || e is PgError
        } finally {
            busy = ""
        }
    }

    private suspend fun trade(pg: Postgres) {
        val before = Store.work { cloudState() }
        val result = exchange(pg, before.rows, before.cloudId, before.rev)
        // If this part fails, the next sync simply does the same again
        Store.work(reload = true) { applyCloud(before, result, LocalDateTime.now()) }
        lastSync = nowUtc()
        file.edit().putString("last_sync", lastSync).apply()
        Reminders.tidy(app)
        Reminders.schedule(app)
    }

    private fun explain(e: Exception, host: String): String = when {
        e is CloudProblem -> e.message!!
        e is PgError && (e.code == "28P01" || e.code == "28000") -> "The user name or password is wrong."
        e is PgError && "tenant or user not found" in e.message!!.lowercase() -> "Supabase does not know this user or project. Copy the connection string again."
        e is PgError -> "The database refused: ${e.message}"
        e is SSLException && generateSequence<Throwable>(e) { it.cause }.any { it.message == Postgres.CHANGED } ->
            "The identity of this database changed. If you expected that, disconnect and connect again."
        e is SSLException -> "No safe connection to this database."
        host.startsWith("db.") && host.endsWith(".supabase.co") -> "This Supabase address needs IPv6. In Supabase, open Connect, choose Session pooler, and copy that whole link."
        e is UnknownHostException || e is IOException -> "No connection. It syncs by itself when the internet is back."
        else -> "Sync did not work. Your tasks are safe on this phone."
    }

    private const val SOON = 1
    private const val DAILY = 2

    /** Syncs a few seconds after the last change, or as soon as there is internet, also when the app is closed by then. */
    fun soon() {
        if (!on) return
        app.getSystemService(JobScheduler::class.java).schedule(
            JobInfo.Builder(SOON, ComponentName(app, SyncJob::class.java)).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setMinimumLatency(3_000).setBackoffCriteria(30_000, JobInfo.BACKOFF_POLICY_EXPONENTIAL).setPersisted(true).build(),
        )
    }

    /** Gets changes of the PC now and then while the app is closed. Android allows this every 15 minutes at most. */
    private fun daily() {
        app.getSystemService(JobScheduler::class.java).schedule(
            JobInfo.Builder(DAILY, ComponentName(app, SyncJob::class.java)).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setPeriodic(15 * 60_000L).setPersisted(true).build(),
        )
    }

    // The connection string holds a password. Its key never leaves the phone's key store, so a copied file is useless.

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey("sync", null) as SecretKey?)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply {
            init(
                KeyGenParameterSpec.Builder("sync", KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).setKeySize(256).build(),
            )
        }.generateKey()
    }

    private fun lock(text: String): String {
        val c = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
        return Base64.encodeToString(c.iv + c.doFinal(text.toByteArray()), Base64.NO_WRAP)
    }

    private fun unlock(text: String): String {
        val b = Base64.decode(text, Base64.NO_WRAP)
        return try {
            val c = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, b, 0, 12)) }
            String(c.doFinal(b, 12, b.size - 12))
        } catch (e: java.security.GeneralSecurityException) {
            throw CloudProblem("The saved connection cannot be read. Disconnect and connect again.")
        }
    }
}

class SyncJob : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onStartJob(params: JobParameters): Boolean {
        scope.launch {
            val done = Sync.run()
            jobFinished(params, !done)
        }
        return true
    }

    override fun onStopJob(params: JobParameters) = true // a sync that was cut off changed nothing halfway; try again
}
