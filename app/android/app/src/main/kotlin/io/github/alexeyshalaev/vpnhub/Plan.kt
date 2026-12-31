package io.github.alexeyshalaev.vpnhub

import android.content.Context
import core.Core
import org.json.JSONArray
import org.json.JSONObject

/** Everything needed to switch the VPN on without the interface: after a reboot there is none. */
class Plan(
    val hubId: String, val title: String, val revision: String, val profile: String, val settings: String,
    state: JSONObject,
) {
    val onlyApps = state.optBoolean("onlyApps")
    val apps = state.optJSONArray(if (onlyApps) "vpnApps" else "apps").strings()

    /** Russian apps go past the VPN by themselves, except for those that the person has taken back. */
    private val russian = state.optBoolean("ruApps") && !onlyApps && !state.optBoolean("onlySites")
    private val inside = state.optJSONArray("appsInside").strings().toSet()

    /** Apps with a way of their own, see core/ways.go: they use the VPN whatever else is said about them. */
    val led = state.objects("ways").map { it.optString("app") }.filter(String::isNotEmpty).toSet()

    /** With [closed] the phone gives no internet past the VPN, so only what the person has marked goes there. */
    fun marks(app: String, closed: Boolean) = when {
        app in led -> onlyApps && apps.isNotEmpty()
        else -> app in apps || (russian && !closed && app !in inside && Core.isRussianApp(app))
    }

    /** The profile is newer than the running one, but nothing in use has changed: a call must not break because of it. */
    fun canWait() = Core.canWait(profile, settings)

    companion object {
        /**
         * What the VPN uses: the chosen hub, or the own servers of the person when there is no hub, see core/alone.go.
         * Whether these can carry the internet, only their profile tells.
         */
        fun place(state: JSONObject): JSONObject? {
            val hubs = state.objects("hubs")
            if (hubs.isEmpty()) return (state.optJSONObject("alone") ?: JSONObject()).put("id", Core.Alone)
            return hubs.firstOrNull { it.getString("id") == state.optString("active") }
        }

        /** The hub that the VPN should use. It still runs the one before when this one has nothing ready. */
        fun chosenHub(context: Context): String? =
            runCatching { Store(context).read("state")?.let(::JSONObject)?.let(::place)?.getString("id") }.getOrNull()

        /** Null when there is nothing to connect to: no hub, or its keys were taken away. */
        fun load(context: Context): Plan? {
            val store = Store(context)
            val state = store.read("state")?.let(::JSONObject) ?: return null
            val hub = place(state) ?: return null
            val id = hub.getString("id")
            val profile = store.read(HubApi.file(id))?.let(::JSONObject)?.optJSONObject("profile") ?: return null
            val onlySites = state.optBoolean("onlySites")
            val settings = JSONObject()
                .put("server", hub.optString("server"))
                .put("protocols", hub.optJSONObject("protocols") ?: JSONObject())
                .put("protocolOrder", hub.optJSONObject("protocolOrder") ?: JSONObject())
                .put("protocolSkipped", hub.optJSONObject("protocolSkipped") ?: JSONObject())
                .put("order", hub.optJSONArray("order") ?: JSONArray())
                .put("skipped", hub.optJSONArray("skipped") ?: JSONArray())
                .put("through", hub.optString("through"))
                .put("hubSites", hub.optBoolean("hubSites"))
                .put("onlySites", onlySites)
                .put("sites", state.optJSONArray(if (onlySites) "vpnSites" else "sites") ?: JSONArray())
                .put("inside", state.optJSONArray("inside") ?: JSONArray())
                .put("lists", state.optJSONArray("lists") ?: JSONArray())
                .put("own", state.optJSONArray("own") ?: JSONArray())
                .put("ways", state.optJSONArray("ways") ?: JSONArray())
                .put("usage", state.optBoolean("usage"))
                .put("services", state.optJSONObject("services") ?: JSONObject())
                .put("lan", state.optBoolean("lan", true))
                .put("noAds", state.optBoolean("noAds"))
                .put("fraud", state.optBoolean("fraud", true))
                .put("allowed", state.optJSONArray("allowed") ?: JSONArray())
                .put("hub", id)
                .put("hubs", JSONArray(state.objects("hubs").map { it.optString("url") }))
                .put("dns", state.optString("dns"))
                .tuned(state)
            return Plan(
                id, hub.optString("name"), profile.optString("revision"), profile.toString(), settings.toString(), state,
            )
        }

        private fun JSONArray?.strings() = if (this == null) emptyList() else (0 until length()).map(::getString)
    }
}

fun JSONObject.objects(key: String): List<JSONObject> =
    optJSONArray(key)?.let { list -> (0 until list.length()).mapNotNull(list::optJSONObject) } ?: emptyList()

/** Adds what the person has set for difficult networks, see core/tuning.go. */
fun JSONObject.tuned(state: JSONObject): JSONObject =
    put("mtu", state.optInt("mtu")).put("browser", state.optString("browser"))
        .put("up", state.optInt("up")).put("down", state.optInt("down")).put("pick", state.optBoolean("pick", true))
