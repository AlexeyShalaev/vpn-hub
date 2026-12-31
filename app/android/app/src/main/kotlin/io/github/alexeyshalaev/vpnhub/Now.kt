package io.github.alexeyshalaev.vpnhub

import android.content.Context
import android.content.res.Configuration
import core.Core
import org.json.JSONObject
import java.util.Locale

/** Texts in the language that the person has chosen in the app, which may differ from the one of the phone. */
object Words {
    fun of(context: Context): Context {
        val language = notes(context).getString("language", null) ?: return context
        val setting = Configuration(context.resources.configuration).apply { setLocale(Locale.forLanguageTag(language)) }
        return context.createConfigurationContext(setting)
    }

    fun learn(context: Context, state: JSONObject) {
        val language = state.optString("language").takeIf { it == "ru" || it == "en" }
        if (notes(context).getString("language", null) != language) {
            notes(context).edit().putString("language", language).apply()
        }
    }

    private fun notes(context: Context) = context.getSharedPreferences("words", Context.MODE_PRIVATE)
}

/**
 * What the widgets and the notification say about the VPN. The app says the same, see SwitchView and _city in
 * lib/screens/home.dart.
 */
class Now private constructor(
    val look: Look, val city: String, val text: String, val hub: String, val chosen: String, val cities: List<City>,
    /** A longer explanation when something is wrong. */
    val about: String? = null,
) {
    enum class Look { OFF, WAIT, ON, TROUBLE }

    class City(val id: String, val name: String)

    companion object {
        /** The WireGuard files of the person that are for the whole internet, see core/own.go. */
        private fun ownCities(state: JSONObject) = state.objects("own").filter {
            it.optBoolean("on") && it.optJSONArray("networks")?.optString(0) == "0.0.0.0/0"
        }

        /** Throws when the storage fails for a moment. */
        fun load(context: Context): Now {
            val store = Store(context)
            val state = store.read("state")?.let(::JSONObject) ?: JSONObject()
            Words.learn(context, state)
            val words = Words.of(context)
            fun servers(hub: String) = store.read(HubApi.file(hub))?.let(::JSONObject)?.optJSONObject("profile")
                ?.objects("servers").orEmpty()

            val alone = state.objects("hubs").isEmpty()
            val place = Plan.place(state)
            val servers = place?.let { servers(it.getString("id")) }.orEmpty()
            val hub = place.takeIf { !alone || servers.isNotEmpty() }
            val id = hub?.getString("id").orEmpty()
            val chosen = hub?.optString("server").orEmpty()
            val own = if (alone) emptyList() else ownCities(state) // there they are the servers
            val name = when {
                hub == null -> words.getString(R.string.app_name)
                chosen.isNotEmpty() -> (servers + own).firstOrNull { it.optString("id") == chosen }?.optString("name")
                servers.size == 1 -> servers.single().optString("name")
                else -> null
            } ?: words.getString(R.string.auto)
            val cities = if (servers.isEmpty()) emptyList() else {
                listOf(City("", words.getString(R.string.auto))) +
                    (servers.filter { it.optString("state") == "ready" || it.optString("id") == chosen } + own)
                        .map { City(it.optString("id"), it.optString("name")) }
            }
            fun now(look: Look, text: Int, city: String = name, about: Int? = null) =
                Now(look, city, words.getString(text), id, chosen, cities, about?.let(words::getString))

            return when (Vpn.state) {
                Vpn.State.CONNECTING -> now(Look.WAIT, R.string.connecting)
                Vpn.State.OFF -> when {
                    hub == null -> now(Look.OFF, R.string.not_set_up)
                    servers.isEmpty() -> now(Look.OFF, R.string.disconnected)
                    Pause.lasts(context) ->
                        Now(Look.OFF, name, words.getString(R.string.paused_short, Pause.time(context)), id, chosen, cities)
                    else -> now(Look.OFF, R.string.off_title)
                }
                Vpn.State.ON -> {
                    val core = JSONObject(Core.status())
                    val health = core.optString("health")
                    val chain = core.optJSONArray("chain")
                    val used = chain?.optString(chain.length() - 1).orEmpty().substringBefore('/')
                    // it may still run the hub that was chosen before
                    val city = ((if (Vpn.hubId == id) servers else servers(Vpn.hubId)) + own)
                        .firstOrNull { it.optString("id") == used }?.optString("name")
                    val error = if (Vpn.hubId == id) Vpn.error else ""
                    when {
                        error == "no_hub" -> now(Look.TROUBLE, R.string.disconnected, about = R.string.blocked_no_hub)
                        error.isNotEmpty() -> now(Look.TROUBLE, R.string.no_internet, about = R.string.blocked_no_server)
                        core.optBoolean("picking") -> now(Look.TROUBLE, R.string.picking, about = R.string.picking_about)
                        health == "ok" -> now(Look.ON, R.string.vpn_on, city ?: name)
                        core.optBoolean("listed") -> now(Look.TROUBLE, R.string.listed, about = R.string.listed_about)
                        health == "down" -> now(Look.TROUBLE, R.string.no_answer, about = R.string.no_answer_about)
                        else -> now(Look.WAIT, R.string.connecting)
                    }
                }
            }
        }
    }
}
