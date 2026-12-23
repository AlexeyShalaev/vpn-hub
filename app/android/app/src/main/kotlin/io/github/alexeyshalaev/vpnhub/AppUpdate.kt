package io.github.alexeyshalaev.vpnhub

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import android.util.Log
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

/**
 * Loads a new version and hands it to Android. Android itself refuses a file that somebody else has signed, or an
 * older one. It asks the person the first time; from Android 12 on the next versions need no question.
 */
object AppUpdate {
    /** How much is loaded, -1 when nothing is loading. */
    @Volatile var percent = -1
        private set
    private var session = -1

    private fun notes(context: Context) = context.getSharedPreferences("update", Context.MODE_PRIVATE)

    /** Whether the version that runs now was installed from this app. Tells it once. */
    fun wasAsked(context: Context): Boolean =
        notes(context).getBoolean("asked", false).also { notes(context).edit().clear().apply() }

    /** Tries the addresses in turn. */
    @Synchronized
    fun load(context: Context, addresses: List<String>) {
        val installer = context.packageManager.packageInstaller
        installer.mySessions.forEach { runCatching { installer.abandonSession(it.sessionId) } }
        session = -1
        percent = 0
        try {
            for (address in addresses) {
                try {
                    session = load(installer, context.packageName, address)
                    return
                } catch (e: IOException) {
                    Log.w("VpnHub", "update: ${e.javaClass.simpleName}")
                }
            }
            throw IOException("nobody gives the file")
        } finally {
            percent = -1
        }
    }

    private fun load(installer: PackageInstaller, app: String, address: String): Int {
        val connection = URL(address).openConnection() as HttpURLConnection
        var id = -1
        try {
            connection.connectTimeout = 15_000
            connection.readTimeout = 60_000
            connection.useCaches = false
            if (connection.responseCode != HttpURLConnection.HTTP_OK) throw IOException("code ${connection.responseCode}")
            val size = connection.contentLengthLong
            val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
            params.setAppPackageName(app)
            params.setInstallReason(PackageManager.INSTALL_REASON_USER)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                params.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
            }
            id = installer.createSession(params)
            installer.openSession(id).use { session ->
                session.openWrite("app", 0, size).use { out ->
                    connection.inputStream.use { input ->
                        val part = ByteArray(128 * 1024)
                        var done = 0L
                        while (true) {
                            val n = input.read(part)
                            if (n < 0) break
                            out.write(part, 0, n)
                            done += n
                            if (size > 0) percent = (done * 100 / size).toInt()
                        }
                        if (size > 0 && done != size) throw IOException("the file is cut")
                    }
                    session.fsync(out)
                }
            }
            return id
        } catch (e: Exception) {
            if (id != -1) runCatching { installer.abandonSession(id) }
            throw e as? IOException ?: IOException(e)
        } finally {
            connection.disconnect()
        }
    }

    /**
     * [done] gets null when the person said no, and otherwise whether it worked. After a success nobody hears it:
     * Android ends the app to replace it. [ask] opens the question of Android. A [quiet] one tells nothing to the
     * person afterwards.
     */
    fun install(context: Context, quiet: Boolean = false, ask: (Intent) -> Unit, done: (Boolean?) -> Unit) {
        val id = session
        session = -1
        if (id == -1) return done(false)
        val app = context.applicationContext
        val action = "${app.packageName}.INSTALLED"
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                if (intent.getIntExtra(PackageInstaller.EXTRA_SESSION_ID, -1) != id) return
                val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
                if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
                    @Suppress("DEPRECATION")
                    val question = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                    if (question != null) return ask(question)
                }
                app.unregisterReceiver(this)
                notes(app).edit().clear().apply()
                Log.i("VpnHub", "update: $status ${intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)}")
                done(if (status == PackageInstaller.STATUS_FAILURE_ABORTED) null else status == PackageInstaller.STATUS_SUCCESS)
            }
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            app.registerReceiver(receiver, IntentFilter(action), Context.RECEIVER_NOT_EXPORTED)
        } else {
            @Suppress("UnspecifiedRegisterReceiverFlag")
            app.registerReceiver(receiver, IntentFilter(action))
        }
        // Android writes the answer into this intent
        val change = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0
        val answer = PendingIntent.getBroadcast(
            app, id, Intent(action).setPackage(app.packageName), PendingIntent.FLAG_UPDATE_CURRENT or change,
        )
        notes(app).edit().putBoolean("asked", !quiet).commit() // before Android ends this process
        try {
            app.packageManager.packageInstaller.openSession(id).use { it.commit(answer.intentSender) }
        } catch (e: Exception) {
            Log.w("VpnHub", "update: ${e.message}")
            app.unregisterReceiver(receiver)
            notes(app).edit().clear().apply()
            done(false)
        }
    }
}
