package io.github.alexeyshalaev.vpnhub

import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import android.provider.Settings
import android.text.format.DateFormat
import android.util.Log
import java.util.Calendar
import java.util.Date
import kotlin.math.abs
import org.json.JSONObject

/**
 * The VPN is off for some time and comes back by itself. [HubVpnService] stays in the foreground meanwhile, because
 * Android 12 and newer do not let an app start a service from the background: a running one only opens its interface again.
 *
 * When Android has closed the app all the same, an alarm starts the service anew. An exact one would need a permission
 * that people have to look for in the settings, so this one may be an hour late, and Android may refuse the service then.
 * In that case a notification asks for one tap.
 */
object Pause {
    private const val USUAL = 15 // minutes

    private fun notes(context: Context) = context.getSharedPreferences("pause", Context.MODE_PRIVATE)

    /** The notification offers the length that the person has set in the app, see ownPause in lib/model.dart. */
    fun learn(context: Context, state: JSONObject) {
        val own = state.optInt("pause").takeIf { it in 1..24 * 60 } ?: 0
        if (own != own(context)) lengths(context).edit().putInt("own", own).apply()
    }

    private fun lengths(context: Context) = context.getSharedPreferences("pauses", Context.MODE_PRIVATE)

    private fun own(context: Context) = lengths(context).getInt("own", 0)

    fun offered(context: Context) = (own(context).takeIf { it > 0 } ?: USUAL) * 60_000L

    /** "Pause 15 min", "Pause 1:30 h": three buttons share the line, and a longer text is cut. */
    fun offer(context: Context): String {
        val words = Words.of(context)
        val own = own(context)
        if (own == 0 || own == USUAL) return words.getString(R.string.pause)
        val hours = own / 60
        val minutes = own % 60
        val length = when {
            hours == 0 -> words.getString(R.string.minutes, minutes)
            minutes == 0 -> words.getString(R.string.hours, "$hours")
            else -> words.getString(R.string.hours, "$hours:${"$minutes".padStart(2, '0')}")
        }
        return words.getString(R.string.pause_own, length)
    }

    fun begin(context: Context, asked: Long) {
        val length = if (BuildConfig.PAUSE > 0) BuildConfig.PAUSE * 1000 else asked // a trial does not wait so long
        notes(context).edit()
            .putLong("until", System.currentTimeMillis() + length)
            .putLong("uptime", SystemClock.elapsedRealtime() + length)
            .putLong("length", length)
            .putInt("boot", boot(context))
            .commit() // before the VPN goes off
    }

    /** True until the VPN is on again or the person does not want it any more, also after the end. */
    fun exists(context: Context) = notes(context).contains("until")

    fun lasts(context: Context) = left(context) > 0

    /**
     * Whoever sets the clock back does not make it longer: the clock that runs since the start of the phone decides then.
     * After a restart that one knows nothing, and a pause that seems to be longer than it ever was is over.
     */
    fun left(context: Context): Long {
        val notes = notes(context)
        val byClock = notes.getLong("until", 0) - System.currentTimeMillis()
        if (notes.getInt("boot", -2) == boot(context)) {
            return minOf(byClock, notes.getLong("uptime", 0) - SystemClock.elapsedRealtime())
        }
        return if (byClock > notes.getLong("length", 0)) 0 else byClock
    }

    /** The end by the clock that the person sees. */
    fun until(context: Context): Long {
        val planned = notes(context).getLong("until", 0)
        val real = System.currentTimeMillis() + left(context)
        return if (abs(real - planned) < 2_000) planned else real
    }

    /** "15:40", the way the phone writes the time, or "9:15 tomorrow". */
    fun time(context: Context): String {
        val end = Date(until(context))
        val text = DateFormat.getTimeFormat(context).format(end)
        val today = Calendar.getInstance().get(Calendar.DAY_OF_YEAR)
        val day = Calendar.getInstance().apply { time = end }.get(Calendar.DAY_OF_YEAR)
        return if (day == today) text else Words.of(context).getString(R.string.tomorrow, text)
    }

    fun clear(context: Context) {
        if (!exists(context)) return
        notes(context).edit().clear().commit()
        context.getSystemService(AlarmManager::class.java).cancel(alarm(context))
    }

    /** For an app that is not running at the end. */
    fun wake(context: Context) = context.getSystemService(AlarmManager::class.java).setAndAllowWhileIdle(
        AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + left(context), alarm(context),
    )

    /** Goes on after a restart of the phone or of the app: waits for the end, or turns the VPN on. */
    fun goOn(context: Context) {
        if (!exists(context)) return
        HubVpnService.pausing?.let { return it.lookAtPause() }
        try {
            context.startForegroundService(Intent(context, HubVpnService::class.java).setAction(HubVpnService.GO_ON))
        } catch (e: IllegalStateException) { // not from the background
            Log.w(TAG, "the VPN cannot come back by itself: ${e.message}")
            if (lasts(context)) return wake(context)
            clear(context)
            sayNotBack(context, R.string.not_back_android)
        }
    }

    /** The person expects the VPN to be on. One tap turns it on. */
    fun sayNotBack(context: Context, why: Int) {
        val words = Words.of(context)
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel("off", words.getString(R.string.channel_off), NotificationManager.IMPORTANCE_HIGH),
        )
        val start = PendingIntent.getForegroundService(
            context, 3, Intent(context, HubVpnService::class.java).setAction(HubVpnService.START), PendingIntent.FLAG_IMMUTABLE,
        )
        manager.notify(
            HubVpnService.OFF_NOTE,
            Notification.Builder(context, "off")
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(words.getString(R.string.not_back))
                .setContentText(words.getString(why))
                .setStyle(Notification.BigTextStyle().bigText(words.getString(why)))
                .setContentIntent(start)
                .setAutoCancel(true)
                .build(),
        )
    }

    private fun alarm(context: Context) = PendingIntent.getBroadcast(
        context, 0, Intent(context, PauseEnd::class.java), PendingIntent.FLAG_IMMUTABLE,
    )

    private fun boot(context: Context) = Settings.Global.getInt(context.contentResolver, Settings.Global.BOOT_COUNT, -1)

    private const val TAG = "VpnHub"
}

/** The alarm of [Pause.wake], and the start of the phone or of the television. */
class PauseEnd : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (Pause.exists(context)) return Pause.goOn(context)
        if (intent.action == Intent.ACTION_BOOT_COMPLETED && Vpn.comesBack(context)) Vpn.start(context)
    }
}
