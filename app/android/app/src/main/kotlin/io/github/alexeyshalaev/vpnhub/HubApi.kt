package io.github.alexeyshalaev.vpnhub

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.os.Build
import android.util.Log
import core.Core
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

/** Keeps the saved profile of a hub fresh. Used by the interface and, once an hour, by the running VPN. */
class HubApi(private val context: Context) {
    private val store = Store(context)

    /** `updated` means that the connections changed and a running VPN has to be restarted. */
    enum class Result { UPDATED, SAME, REVOKED, OFFLINE }

    fun refresh(hubId: String): Result = try {
        load(hubId).also { if (it != Result.REVOKED) loadLists() }
    } catch (e: Exception) { // the storage, or an answer that makes no sense
        Log.w("VpnHub", "refresh: ${e.message}")
        Result.OFFLINE
    }

    /** Takes newer lists of ads and fraud from the chosen hub, see core/guard.go. Does not wait for them. */
    fun loadLists() {
        val plan = Plan.load(context) ?: return
        val hub = hub(plan.hubId) ?: return
        val headers = JSONObject(headers(hub.getString("token"))).toString()
        Core.refreshLists(home(context), plan.hubId, hub.getString("url"), headers, plan.profile, plan.settings)
    }

    private fun load(hubId: String): Result {
        val hub = hub(hubId) ?: return Result.REVOKED
        val saved = store.read(file(hubId))?.let(::JSONObject)
        // which servers of this hub answer here, see core/reach.go
        val words = saved?.optJSONObject("profile")?.takeIf { reports() }?.let { Core.reach(it.toString()) }.orEmpty()
        val (code, body, etag) = try {
            load("${hub.getString("url")}/api/v1/client/profile", hub.getString("token"), saved?.optString("etag"), words)
        } catch (_: IOException) {
            return Result.OFFLINE
        }
        if (code == 200 || code == 304) Core.reachTold()
        when {
            code == 304 && saved != null -> {
                save(hubId, saved.put("fetchedAt", System.currentTimeMillis()))
                return Result.SAME
            }
            code == 200 -> {
                val profile = parse(body)?.takeIf {
                    it.optJSONArray("servers") != null && it.has("revision")
                } ?: return Result.OFFLINE
                val same = saved?.optJSONObject("profile")?.optString("revision") == profile.getString("revision")
                save(
                    hubId,
                    JSONObject().put("etag", etag).put("fetchedAt", System.currentTimeMillis()).put("profile", profile),
                )
                if (same) Core.reachHint(profile.toString())
                answered(profile).takeIf { it > answered(saved?.optJSONObject("profile")) && !Vpn.watched }?.let { sayAnswered(profile) }
                return if (same) Result.SAME else Result.UPDATED
            }
            // only the hub itself can take the keys away; the sign-in page of a hotel network cannot
            code == 401 && parse(body)?.optString("code") == "UNAUTHORIZED" -> {
                if (saved?.optBoolean("revoked") != true) save(hubId, JSONObject().put("revoked", true))
                return Result.REVOKED
            }
            else -> return Result.OFFLINE
        }
    }

    /** When the owner has answered the request for help, 0 when they have not. */
    private fun answered(profile: JSONObject?) =
        profile?.optJSONObject("help")?.optJSONObject("request")?.optJSONObject("answer")?.optLong("at") ?: 0

    private fun sayAnswered(profile: JSONObject) {
        val words = Words.of(context)
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel("answer", words.getString(R.string.channel_answer), NotificationManager.IMPORTANCE_DEFAULT),
        )
        val text = profile.getJSONObject("help").getJSONObject("request").getJSONObject("answer").optString("text")
            .ifEmpty { words.getString(R.string.answer_text) }
        manager.notify(
            ANSWER_NOTE,
            Notification.Builder(context, "answer")
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(words.getString(R.string.answer_title))
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setContentIntent(MainActivity.open(context, MainActivity.HELP))
                .setAutoCancel(true)
                .build(),
        )
    }

    // a hub that was removed while its answer was on the way must not come back
    private fun save(hubId: String, value: JSONObject) {
        if (hub(hubId) != null) store.write(file(hubId), value.toString())
    }

    private fun hub(id: String): JSONObject? {
        val hubs = store.read("state")?.let(::JSONObject)?.optJSONArray("hubs") ?: return null
        return (0 until hubs.length()).map(hubs::getJSONObject).firstOrNull { it.getString("id") == id }
    }

    private fun reports() = store.read("state")?.let(::JSONObject)?.optBoolean("reports", true) ?: false

    /** The hub should hear about its servers before the usual time. */
    fun news() = Core.reachNews() && reports()

    private fun headers(token: String) = mapOf(
        "Authorization" to "Bearer $token",
        "X-App-Version" to version(context),
        "X-Os-Version" to "Android ${Build.VERSION.RELEASE}",
    )

    private fun load(address: String, token: String, etag: String?, words: String): Triple<Int, String, String> {
        val headers = headers(token) +
            mapOf("If-None-Match" to etag.orEmpty(), "X-Reach" to words).filterValues(String::isNotEmpty)
        return try {
            get(address, headers)
        } catch (e: IOException) {
            if (Vpn.state != Vpn.State.ON) throw e
            // the address of the hub may be blocked here, the app itself is outside of its VPN
            val answer = try {
                Core.fetch(address, JSONObject(headers).toString())
            } catch (other: Exception) {
                throw IOException(other)
            }
            Triple(answer.code.toInt(), answer.body, answer.etag)
        }
    }

    private fun get(address: String, headers: Map<String, String>): Triple<Int, String, String> {
        val connection = URL(address).openConnection() as HttpURLConnection
        try {
            connection.connectTimeout = 10_000
            connection.readTimeout = 15_000
            connection.instanceFollowRedirects = false // the token is meant for this address only
            connection.useCaches = false
            headers.forEach(connection::setRequestProperty)
            val code = connection.responseCode
            val stream = if (code >= 400) connection.errorStream else connection.inputStream
            val body = stream?.use { it.readNBytesCompat(MAX_BODY) } ?: ByteArray(0)
            return Triple(code, String(body), connection.getHeaderField("ETag").orEmpty())
        } finally {
            connection.disconnect()
        }
    }

    companion object {
        private const val ANSWER_NOTE = 6
        private const val MAX_BODY = 4 * 1024 * 1024

        /** Where the core keeps its files. */
        fun home(context: Context): String = context.filesDir.resolve("core").path

        fun file(hubId: String) = "profile-$hubId"

        fun version(context: Context): String =
            context.packageManager.getPackageInfo(context.packageName, 0).versionName.orEmpty()

        private fun parse(text: String): JSONObject? = runCatching { JSONObject(text) }.getOrNull()

        private fun java.io.InputStream.readNBytesCompat(limit: Int): ByteArray {
            val out = java.io.ByteArrayOutputStream()
            val buffer = ByteArray(16 * 1024)
            while (true) {
                val n = read(buffer)
                if (n < 0) return out.toByteArray()
                if (out.size() + n > limit) throw IOException("answer too large")
                out.write(buffer, 0, n)
            }
        }
    }
}
