package io.github.alexeyshalaev.vpnhub

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.os.Build
import android.util.Log
import core.Core
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.ExecutorCompletionService
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

/** Keeps the saved profile of a hub fresh. Used by the interface and, once an hour, by the running VPN. */
class HubApi(private val context: Context) {
    private val store = Store(context)

    /** `updated` means that the connections changed and a running VPN has to be restarted. */
    enum class Result { UPDATED, SAME, REVOKED, OFFLINE }

    fun refresh(hubId: String): Result = if (hubId == Core.Alone) Result.SAME else try { // nobody to ask there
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
        val at = Core.hubAt(store.read(file(plan.hubId)).orEmpty(), hub.getString("url"))
        Core.refreshLists(home(context), plan.hubId, at, headers, plan.profile, plan.settings)
    }

    private fun load(hubId: String): Result {
        val hub = hub(hubId) ?: return Result.REVOKED
        val url = hub.getString("url")
        val saved = store.read(file(hubId))?.let(::JSONObject)
        // which servers of this hub answer here, see core/reach.go
        val words = saved?.optJSONObject("profile")?.takeIf { reports() }?.let { Core.reach(it.toString()) }.orEmpty()
        val headers = headers(hub.getString("token")) +
            mapOf("If-None-Match" to saved?.optString("etag").orEmpty(), "X-Reach" to words).filterValues(String::isNotEmpty)
        val answer = ask(Core.hubAddresses(saved?.toString().orEmpty(), url).lines(), headers) ?: return Result.OFFLINE
        if (answer.refused) {
            if (saved?.optBoolean("revoked") != true) save(hubId, JSONObject().put("revoked", true))
            return Result.REVOKED
        }
        Core.reachTold()
        fun keep(value: JSONObject) =
            save(hubId, value.put("fetchedAt", System.currentTimeMillis()).put("address", answer.at).put("url", url))
        val profile = answer.profile ?: run { // 304, it has not changed
            keep(saved ?: return Result.OFFLINE)
            return Result.SAME
        }
        val last = saved?.optJSONObject("profile")
        val same = last?.optString("revision") == profile.getString("revision")
        keep(JSONObject().put("etag", answer.etag).put("profile", profile))
        if (same) Core.reachHint(profile.toString())
        if (!Vpn.watched) {
            if (answered(profile) > answered(last)) sayAnswered(profile)
            if (notice(profile) != notice(last) && notice(profile).isNotEmpty()) sayNotice(profile, hub.optString("name"))
        }
        return if (same) Result.SAME else Result.UPDATED
    }

    /** When the owner has answered the request for help, 0 when they have not. */
    private fun answered(profile: JSONObject?) =
        profile?.optJSONObject("help")?.optJSONObject("request")?.optJSONObject("answer")?.optLong("at") ?: 0

    private fun sayAnswered(profile: JSONObject) {
        val words = Words.of(context)
        val text = profile.getJSONObject("help").getJSONObject("request").getJSONObject("answer").optString("text")
            .ifEmpty { words.getString(R.string.answer_text) }
        val opens = MainActivity.open(context, MainActivity.HELP)
        say(ANSWER_NOTE, "answer", words.getString(R.string.channel_answer), words.getString(R.string.answer_title), text, opens)
    }

    /** Which announcement of the owner the profile has, empty when none. */
    private fun notice(profile: JSONObject?) = profile?.optJSONObject("notice")?.optString("id").orEmpty()

    private fun sayNotice(profile: JSONObject, hub: String) {
        val channel = Words.of(context).getString(R.string.channel_notice)
        val text = profile.getJSONObject("notice").optString("text")
        say(NOTICE_NOTE, "notice", channel, hub, text, HubVpnService.openApp(context))
    }

    private fun say(note: Int, channel: String, channelName: String, title: String, text: String, opens: PendingIntent) {
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel(channel, channelName, NotificationManager.IMPORTANCE_DEFAULT),
        )
        manager.notify(
            note,
            Notification.Builder(context, channel)
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setContentIntent(opens)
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
    fun news() = Core.reachNews() && reports() && Plan.chosenHub(context) != Core.Alone

    private fun headers(token: String) = mapOf(
        "Authorization" to "Bearer $token",
        "X-App-Version" to version(context),
        "X-Os-Version" to "Android ${Build.VERSION.RELEASE}",
    )

    /** What one address of the hub has answered. */
    private class Answer(val at: String, private val code: Int, body: String, val etag: String) {
        private val said = parse(body)

        /** Null for 304 too: the saved one is still right. */
        val profile = said?.takeIf { code == 200 && it.optJSONArray("servers") != null && it.has("revision") }

        /** False for a page that only looks like an answer: a parked name, the notice of a provider. */
        val tells = code == 304 || profile != null

        /** Only the hub itself can take the keys away; the sign-in page of a hotel network cannot. */
        val refused = code == 401 && said?.optString("code") == "UNAUTHORIZED"
    }

    /**
     * The first profile that one of the addresses answers with. A refusal counts only when nobody has a profile. The way
     * through the VPN comes last, for all of them. The same for computers is `ask` in core/hub/client.go.
     */
    private fun ask(addresses: List<String>, headers: Map<String, String>): Answer? {
        var no: Answer? = null
        fun heard(answer: Answer?): Answer? {
            if (answer?.refused == true) no = answer
            return answer?.takeIf { it.tells }
        }
        val threads = Executors.newCachedThreadPool()
        try {
            val answers = ExecutorCompletionService<Answer?>(threads)
            var asked = 0
            var left = addresses.size
            while (left > 0) {
                if (asked < addresses.size) {
                    val at = addresses[asked++]
                    answers.submit { load(at, headers) }
                }
                val done = (if (asked < addresses.size) answers.poll(HEAD_START, TimeUnit.SECONDS) else answers.take()) ?: continue
                left--
                heard(done.get())?.let { return it }
            }
        } finally {
            threads.shutdown() // those that still wait end by themselves
        }
        if (no != null || Vpn.state != Vpn.State.ON) return no
        // the addresses of the hub may be blocked here, the app itself is outside of its VPN
        return addresses.firstNotNullOfOrNull { heard(loadThrough(it, headers)) } ?: no
    }

    private fun load(at: String, headers: Map<String, String>): Answer? = try {
        val (code, body, etag) = get("$at$PROFILE", headers)
        Answer(at, code, body, etag)
    } catch (e: Exception) { // no network, or an address that makes no sense
        Log.i("VpnHub", "hub: ${e.javaClass.simpleName}")
        null
    }

    private fun loadThrough(at: String, headers: Map<String, String>): Answer? = try {
        Core.fetch("$at$PROFILE", JSONObject(headers).toString()).let { Answer(at, it.code.toInt(), it.body, it.etag) }
    } catch (_: Exception) {
        null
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
        const val ANSWER_NOTE = 6
        const val NOTICE_NOTE = 7
        private const val PROFILE = "/api/v1/client/profile"
        private const val HEAD_START = 4L // seconds that an address may think before the next one is asked too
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
