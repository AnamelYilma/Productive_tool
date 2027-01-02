package com.anamelyilma.proa

import android.app.Application
import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.time.LocalDateTime
import java.util.concurrent.Executors

class App : Application() {
    override fun onCreate() {
        super.onCreate()
        Sync.init(this)
        Prefs.init(this) // first: reminders need to know how to ring
        Store.init(this)
    }
}

/** The tasks for the screens. Everything that touches the database runs on one background thread, in order. */
object Store {
    private val thread = Executors.newSingleThreadExecutor().asCoroutineDispatcher()
    val scope = CoroutineScope(SupervisorJob() + thread)

    private lateinit var app: Context
    private val db by lazy { Db(app) }
    private val loaded = MutableStateFlow<Data?>(null)

    /** null until the first load is done. */
    val data: StateFlow<Data?> = loaded

    /** Problems to tell the user about. */
    val problems = MutableSharedFlow<String>(extraBufferCapacity = 4)

    fun init(context: Context) {
        if (::app.isInitialized) return
        app = context.applicationContext
        scope.launch {
            try {
                db.purgeFinished(syncing = Sync.on)
                loaded.value = db.load()
            } catch (e: Exception) {
                Log.e("ProA", "load", e)
                problems.emit("Your tasks could not be opened")
            }
        }
    }

    /** Runs a change, then shows the new state and sets the next alarm. */
    fun <T> change(then: (T) -> Unit = {}, work: Db.() -> T) {
        scope.launch {
            try {
                val result = db.work()
                loaded.value = db.load()
                then(result)
                Reminders.schedule(app)
                Sync.soon()
            } catch (e: Exception) {
                Log.e("ProA", "change", e)
                problems.emit("This could not be saved")
            }
        }
    }

    suspend fun dueReminders(now: LocalDateTime) = withContext(thread) { db.dueReminders(now) }
    suspend fun nextReminder(now: LocalDateTime) = withContext(thread) { db.nextReminder(now) }
    suspend fun rang(rings: List<Pair<Ring, String>>) = withContext(thread) {
        rings.forEach { (ring, again) -> db.rang(ring, again) }
        loaded.value = db.load()
    }
    /** later: minutes until it rings again, or null for "yes, I remember". */
    suspend fun answer(id: String, later: Int?) = withContext(thread) {
        if (later == null) db.answer(id) else db.later(id, later)
        loaded.value = db.load()
        Sync.soon()
    }

    /** For the sync: work in order with everything else. */
    suspend fun <T> work(reload: Boolean = false, work: Db.() -> T): T = withContext(thread) {
        db.work().also { if (reload) loaded.value = db.load() }
    }
}

/** Settings, with the desktop's names and values. */
object Prefs {
    private lateinit var file: SharedPreferences

    var theme by mutableStateOf("system"); private set // light, dark, system
    var ethiopian by mutableStateOf(false); private set
    var both by mutableStateOf(true); private set // the other calendar's dates too
    var weekStart by mutableStateOf(1); private set // 0 = Sunday, 1 = Monday
    var showSubtasks by mutableStateOf(true); private set

    // How to remind. These stay on the phone: each device has its own sounds.
    var alert by mutableStateOf("sound"); private set // sound, alarm (rings on until answered, also on silent), quiet
    var sound by mutableStateOf(""); private set // address of the chosen sound, "" for the phone's own
    var vibrate by mutableStateOf(true); private set
    var remindEvery by mutableStateOf(60); private set // minutes, 0 for once
    var quietNight by mutableStateOf(true); private set
    var laterSameDay by mutableStateOf(5); private set // minutes that "Later" waits
    var laterEarly by mutableStateOf(60); private set // the same, for a reminder a day or more before

    fun later(ring: Ring) = if (ring.early) laterEarly else laterSameDay

    var sort by mutableStateOf("date"); private set // manual, date, priority, name
    fun sort(v: String) { sort = v; file.edit().putString("sort", v).apply() }

    /** Tasks whose sub-tasks are shown or hidden against showSubtasks. */
    var flipped by mutableStateOf(emptySet<String>()); private set

    fun init(context: Context) {
        file = context.getSharedPreferences("settings", Context.MODE_PRIVATE)
        theme = file.getString("theme", theme)!!
        ethiopian = file.getString("calendar_system", "") == "ethiopian"
        both = file.getBoolean("show_secondary_calendar", both)
        weekStart = file.getInt("week_starts_on", weekStart)
        showSubtasks = file.getBoolean("show_subtasks", showSubtasks)
        sort = file.getString("sort", sort)!!
        alert = file.getString("alert", alert)!!
        sound = file.getString("sound", sound)!!
        vibrate = file.getBoolean("vibrate", vibrate)
        remindEvery = file.getInt("remind_every", remindEvery)
        quietNight = file.getBoolean("quiet_night", quietNight)
        laterSameDay = file.getInt("later_same_day", laterSameDay)
        laterEarly = file.getInt("later_early", laterEarly)
        flipped = file.getStringSet("flipped", null)?.toSet() ?: emptySet()
    }

    fun theme(v: String) { theme = v; file.edit().putString("theme", v).apply() }
    fun ethiopian(v: Boolean) { ethiopian = v; file.edit().putString("calendar_system", if (v) "ethiopian" else "gregorian").apply() }
    fun both(v: Boolean) { both = v; file.edit().putBoolean("show_secondary_calendar", v).apply() }
    fun weekStart(v: Int) { weekStart = v; file.edit().putInt("week_starts_on", v).apply() }
    fun showSubtasks(v: Boolean) { showSubtasks = v; flipped = emptySet(); file.edit().putBoolean("show_subtasks", v).remove("flipped").apply() }
    fun alert(v: String) { alert = v; sound = ""; file.edit().putString("alert", v).remove("sound").apply() } // alarms have other sounds
    fun sound(v: String) { sound = v; file.edit().putString("sound", v).apply() }
    fun vibrate(v: Boolean) { vibrate = v; file.edit().putBoolean("vibrate", v).apply() }
    fun remindEvery(v: Int) { remindEvery = v; file.edit().putInt("remind_every", v).apply() }
    fun quietNight(v: Boolean) { quietNight = v; file.edit().putBoolean("quiet_night", v).apply() }
    fun laterSameDay(v: Int) { laterSameDay = v; file.edit().putInt("later_same_day", v).apply() }
    fun laterEarly(v: Int) { laterEarly = v; file.edit().putInt("later_early", v).apply() }
    fun flip(id: String) { flipped = if (id in flipped) flipped - id else flipped + id; file.edit().putStringSet("flipped", flipped).apply() }

    /** As the desktop's Settings. */
    fun json(): JSONObject = JSONObject()
        .put("calendar_system", if (ethiopian) "ethiopian" else "gregorian").put("show_secondary_calendar", both)
        .put("week_starts_on", weekStart).put("theme", theme)
        .put("supabase_url", "").put("supabase_anon_key", "").put("supabase_user_email", "")
}
