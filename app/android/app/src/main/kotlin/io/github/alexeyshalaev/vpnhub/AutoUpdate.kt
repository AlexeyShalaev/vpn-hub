package io.github.alexeyshalaev.vpnhub

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.media.AudioManager
import android.os.Build
import android.util.Log
import core.Core
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread

/**
 * Installs new versions without a click. Android starts it on Wi-Fi while nobody uses the phone, because the
 * installation stops the VPN for some seconds. Where Android wants to ask the person, a notification tells about
 * the version, and the app has a button for it.
 */
class AutoUpdate : JobService() {
    override fun onStartJob(params: JobParameters): Boolean {
        thread {
            try {
                look()
            } catch (e: Exception) { // the network, the storage, or an answer that makes no sense
                Log.w(TAG, "auto update: ${e.message}")
            }
            jobFinished(params, false)
        }
        return true
    }

    override fun onStopJob(params: JobParameters) = false // the next time comes by itself

    private fun look() {
        if (busy()) return
        val state = Store(this).read("state")?.let(::JSONObject) ?: return
        if (!state.optBoolean("autoUpdate", true)) return
        val places = listOfNotNull(BuildConfig.FILES, hub(state)?.let { "$it/api/v1/client/files" })
        val version = places.firstNotNullOfOrNull(::offered) ?: return
        if (!newer(version, HubApi.version(this))) return
        if (!silent()) return tell(version)

        val tried = notes.getString("tried", "") == version
        if (tried && System.currentTimeMillis() - notes.getLong("at", 0) < TRY_AGAIN) return
        AppUpdate.load(this, places.map { "$it/vpn-hub.apk" })
        if (busy()) return
        notes.edit().putString("tried", version).putLong("at", System.currentTimeMillis()).commit()
        val end = CountDownLatch(1)
        AppUpdate.install(this, quiet = true, ask = {
            tell(version)
            end.countDown()
        }) { end.countDown() }
        end.await(3, TimeUnit.MINUTES) // after a success Android ends this process
    }

    private val notes by lazy { getSharedPreferences("auto", Context.MODE_PRIVATE) }

    /** The app is open, or the phone lies there but plays something or carries a call. */
    private fun busy(): Boolean {
        val audio = getSystemService(AudioManager::class.java)
        return Vpn.watched || audio.mode != AudioManager.MODE_NORMAL || audio.isMusicActive
    }

    /** Whether Android installs without a question, see [AppUpdate]. */
    private fun silent() =
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S && packageManager.canRequestPackageInstalls()

    private fun hub(state: JSONObject): String? {
        val hubs = state.optJSONArray("hubs") ?: return null
        val hub = (0 until hubs.length()).map(hubs::getJSONObject)
            .firstOrNull { it.optString("id") == state.optString("active") } ?: return null
        return Core.hubAt(Store(this).read(HubApi.file(hub.optString("id"))).orEmpty(), hub.optString("url"))
    }

    private fun offered(place: String): String? {
        val connection = URL("$place/app.json").openConnection() as HttpURLConnection
        return try {
            connection.connectTimeout = 15_000
            connection.readTimeout = 15_000
            connection.useCaches = false
            if (connection.responseCode != HttpURLConnection.HTTP_OK) return null
            val part = CharArray(64 * 1024)
            var size = 0
            connection.inputStream.reader().use {
                while (size < part.size) {
                    val n = it.read(part, size, part.size - size)
                    if (n < 0) break
                    size += n
                }
            }
            JSONObject(String(part, 0, size)).optString("android").ifEmpty { null }
        } catch (e: IOException) {
            Log.w(TAG, "auto update: ${e.javaClass.simpleName}")
            null
        } catch (e: org.json.JSONException) { // the sign-in page of a hotel network
            null
        } finally {
            connection.disconnect()
        }
    }

    /** Once for every version. */
    private fun tell(version: String) {
        if (notes.getString("told", "") == version) return
        notes.edit().putString("told", version).apply()
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel("new", getString(R.string.channel_new), NotificationManager.IMPORTANCE_LOW),
        )
        manager.notify(
            NOTE,
            Notification.Builder(this, "new")
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(getString(R.string.app_name))
                .setContentText(getString(R.string.new_version, version))
                .setContentIntent(HubVpnService.openApp(this))
                .setAutoCancel(true)
                .build(),
        )
    }

    companion object {
        private const val TAG = "VpnHub"
        private const val JOB = 1
        private const val NOTE = 4
        private const val EVERY = 12 * 3600_000L
        private const val TRY_AGAIN = 7 * 24 * 3600_000L

        /** Asks Android to start this from time to time. A new version of the app plans it [again]. */
        fun plan(context: Context, again: Boolean = false) {
            val jobs = context.getSystemService(JobScheduler::class.java)
            if (!again && jobs.getPendingJob(JOB) != null) return
            jobs.schedule(
                JobInfo.Builder(JOB, ComponentName(context, AutoUpdate::class.java))
                    .setPeriodic(EVERY)
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_UNMETERED)
                    .setRequiresDeviceIdle(true)
                    .setPersisted(true)
                    .build(),
            )
        }

        fun newer(offered: String, current: String): Boolean {
            fun numbers(text: String) = text.split(".").mapNotNull(String::toIntOrNull).takeIf { it.size == 3 }
            val a = numbers(offered) ?: return false
            val b = numbers(current) ?: return false
            return a.zip(b).firstOrNull { (x, y) -> x != y }?.let { (x, y) -> x > y } ?: false
        }
    }
}
