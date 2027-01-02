package com.anamelyilma.proa

import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.net.Uri
import android.os.Build
import android.text.format.DateFormat
import android.util.Log
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import java.util.Date

object Reminders {
    const val EXTRA_TASK = "task"
    const val EXTRA_SUBTASK = "subtask"
    internal const val ACTION_YES = "com.anamelyilma.proa.YES"
    internal const val ACTION_LATER = "com.anamelyilma.proa.LATER"
    internal const val EXTRA_MINUTES = "minutes"
    internal const val ACTION_ALARM = "com.anamelyilma.proa.REMIND"
    private const val TRY = "try"

    /** Android fixes the sound of a channel when it is made, so every other way to alert gets a channel of its own. */
    private val channel get() = "reminders-" + listOf(Prefs.alert, Prefs.sound, Prefs.vibrate).hashCode()
    private const val NOTIFICATION_ID = 1 // the task id is the tag, so tasks never share a notification
    private val lock = Mutex() // the alarm and opening the app can both fire the same reminder

    /** Sets the one alarm for the next reminder. Call after every change to the tasks. */
    suspend fun schedule(context: Context) =
        // Looks one minute back: this call may replace an alarm that is due right now but not delivered yet.
        setAlarm(context, LocalDateTime.now().minusMinutes(1))

    /** Shows every due reminder, then sets the next alarm. */
    suspend fun fireDue(context: Context) = lock.withLock {
        val now = LocalDateTime.now()
        if (canNotify(context)) {
            val due = Store.dueReminders(now)
            if (due.isNotEmpty()) {
                makeChannel(context)
                Store.rang(due.map { it to ringAgain(now, it.every) }) // first: the popup shows what waits for an answer
                due.forEach { show(context, it) }
            }
        }
        // The same "now", so a reminder that became due meanwhile is not skipped.
        setAlarm(context, now)
    }

    fun canNotify(context: Context): Boolean {
        val manager = notifications(context)
        return manager.areNotificationsEnabled() &&
            manager.getNotificationChannel(channel)?.importance != NotificationManager.IMPORTANCE_NONE
    }

    /** Takes away messages of what was finished, deleted or answered on the PC. */
    fun tidy(context: Context) {
        val open = Store.data.value?.rings?.filter { it.waiting }?.map { it.id }?.toSet() ?: return
        notifications(context).activeNotifications.mapNotNull { it.tag }.filter { it != TRY && it !in open }.forEach { clear(context, it) }
    }

    fun clear(context: Context, task: Task) = (task.subtasks.map { it.id } + task.id).forEach { clear(context, it) }

    fun clear(context: Context, id: String) = notifications(context).cancel(id, NOTIFICATION_ID)

    /** When to ring again if there is no answer. At night, from 10 PM to 7 AM, it can wait for the morning. */
    fun ringAgain(now: LocalDateTime, every: Int, setting: Int = Prefs.remindEvery, quiet: Boolean = Prefs.quietNight): String {
        val minutes = if (every == ASK_SETTINGS) setting else every
        if (minutes <= 0) return NO_MORE_RINGS
        val next = now.plusMinutes(minutes.toLong())
        return reminderText(
            when {
                !quiet || next.hour in 7..21 -> next
                next.hour >= 22 -> next.plusDays(1).withHour(7).withMinute(0)
                else -> next.withHour(7).withMinute(0)
            },
        )
    }

    fun defaultSound(): Uri = RingtoneManager.getDefaultUri(if (Prefs.alert == "alarm") RingtoneManager.TYPE_ALARM else RingtoneManager.TYPE_NOTIFICATION)

    private fun makeChannel(context: Context) {
        val manager = notifications(context)
        val id = channel
        manager.notificationChannels.filter { it.id != id }.forEach { manager.deleteNotificationChannel(it.id) }
        if (manager.getNotificationChannel(id) != null) return
        manager.createNotificationChannel(
            NotificationChannel(id, "Reminders", NotificationManager.IMPORTANCE_HIGH).apply {
                if (Prefs.alert == "quiet") setSound(null, null)
                else setSound(
                    if (Prefs.sound.isEmpty()) defaultSound() else Uri.parse(Prefs.sound),
                    AudioAttributes.Builder().setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                        .setUsage(if (Prefs.alert == "alarm") AudioAttributes.USAGE_ALARM else AudioAttributes.USAGE_NOTIFICATION_EVENT).build(),
                )
                enableVibration(Prefs.vibrate)
                if (Prefs.vibrate) vibrationPattern = longArrayOf(0, 350, 200, 350)
            },
        )
    }

    /** Whether the popup may come up when the phone is opened. */
    fun canPopUp(context: Context) = Build.VERSION.SDK_INT < 34 || notifications(context).canUseFullScreenIntent()

    /** Shows a reminder now, so that the user can hear the chosen way. */
    fun tryOut(context: Context) {
        makeChannel(context)
        notifications(context).cancel(TRY, NOTIFICATION_ID) // or it would update without a sound
        post(context, TRY, "This is how a reminder looks", LocalDateTime.now(), Intent(context, MainActivity::class.java), Prefs.laterSameDay)
    }

    private fun notifications(context: Context) = context.getSystemService(NotificationManager::class.java)

    private fun millis(time: LocalDateTime) = time.atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()

    private suspend fun setAlarm(context: Context, after: LocalDateTime) {
        val alarms = context.getSystemService(AlarmManager::class.java)
        val fire = PendingIntent.getBroadcast(
            context, 0, Intent(context, ReminderReceiver::class.java).setAction(ACTION_ALARM),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val next = Store.nextReminder(after)
        if (next == null) {
            alarms.cancel(fire)
            return
        }
        val at = millis(next)
        try {
            if (Build.VERSION.SDK_INT < 31 || alarms.canScheduleExactAlarms()) {
                alarms.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, fire)
                return
            }
        } catch (e: SecurityException) {
            // The permission was taken away just now.
        }
        alarms.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, fire)
    }

    private fun show(context: Context, ring: Ring) {
        val open = Intent(context, MainActivity::class.java).putExtra(EXTRA_TASK, ring.task.id).putExtra(EXTRA_SUBTASK, ring.sub?.id)
        post(context, ring.id, ring.title, ring.at ?: return, open, Prefs.later(ring), ring.sub?.let { ring.task.title })
    }

    private fun post(context: Context, id: String, title: String, at: LocalDateTime, open: Intent, later: Int, parent: String? = null) {
        val self = Uri.fromParts("proa", id, null) // extras do not make a PendingIntent distinct, data does
        val flags = PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        val tap = PendingIntent.getActivity(
            context, 0, open.setData(self).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP), flags,
        )
        fun answer(action: String) = PendingIntent.getBroadcast(
            context, 0, Intent(context, ReminderReceiver::class.java).setAction(action).setData(self).putExtra(EXTRA_MINUTES, later), flags,
        )
        val day = at.toLocalDate()
        val time = DateFormat.getTimeFormat(context).format(Date(millis(at)))
        val notification = Notification.Builder(context, channel)
            .setSmallIcon(R.drawable.ic_notify)
            .setContentTitle(title)
            .setContentText(listOfNotNull(parent, if (day == LocalDate.now()) time else shortDay(day.toString(), LocalDate.now().toString()) + ", " + time).joinToString("  ·  "))
            .setWhen(System.currentTimeMillis())
            .setShowWhen(true)
            .setContentIntent(tap)
            .setCategory(if (Prefs.alert == "alarm") Notification.CATEGORY_ALARM else Notification.CATEGORY_REMINDER)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .addAction(Notification.Action.Builder(null, "Yes, I remember", answer(ACTION_YES)).build())
            .addAction(Notification.Action.Builder(null, "Later, ${minutesText(later)}", answer(ACTION_LATER)).build())
            .apply {
                // On a phone in use this is a normal message. On a locked one the popup waits until it is opened.
                if (id != TRY) setFullScreenIntent(PendingIntent.getActivity(context, 0, Intent(context, PopupActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), flags), true)
            }
            .build()
        if (Prefs.alert == "alarm") notification.flags = notification.flags or Notification.FLAG_INSISTENT // rings on until it is opened or answered
        notifications(context).notify(id, NOTIFICATION_ID, notification)
    }
}

class ReminderReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Reminders.ACTION_ALARM, Reminders.ACTION_YES, Reminders.ACTION_LATER, Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED,
            Intent.ACTION_TIME_CHANGED, Intent.ACTION_TIMEZONE_CHANGED -> Unit
            else -> return
        }
        val app = context.applicationContext
        val pending = goAsync()
        Store.scope.launch {
            try {
                Store.init(app)
                if (intent.action == Reminders.ACTION_YES || intent.action == Reminders.ACTION_LATER) {
                    val id = intent.data?.schemeSpecificPart ?: return@launch
                    Reminders.clear(app, id)
                    Store.answer(id, if (intent.action == Reminders.ACTION_YES) null else intent.getIntExtra(Reminders.EXTRA_MINUTES, 60))
                }
                Reminders.fireDue(app)
            } catch (e: Exception) {
                Log.e("ProA", "reminders failed", e)
            } finally {
                pending.finish()
            }
        }
    }
}
