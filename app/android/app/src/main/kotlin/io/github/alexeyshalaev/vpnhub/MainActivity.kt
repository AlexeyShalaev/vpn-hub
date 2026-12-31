package io.github.alexeyshalaev.vpnhub

import android.Manifest
import android.app.Activity
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.UiModeManager
import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.OpenableColumns
import android.provider.Settings
import core.Core
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.net.Inet4Address
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/** Everything the interface asks from Android goes through one channel. */
class MainActivity : FlutterActivity() {
    private val background = Executors.newFixedThreadPool(4)
    private val patient = Executors.newCachedThreadPool() // for what waits for a person
    private val main = Handler(Looper.getMainLooper())
    private val store by lazy { Store(applicationContext) }
    private var channel: MethodChannel? = null
    private var link: String? = null
    private var screen: String? = null
    private var waiting: MethodChannel.Result? = null // the answer of another screen of the phone
    private var fileText = ""
    private var installing: MethodChannel.Result? = null
    private var asked = false // whether to install, by Android
    private val unanswered = Runnable { if (asked) installed(null) }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        link = intent?.pairingLink()
        screen = intent?.screen()
        channel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "vpnhub").apply {
            setMethodCallHandler(::handle)
        }
        app = channel
    }

    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        if (app === channel) app = null
        super.cleanUpFlutterEngine(flutterEngine)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        intent.pairingLink()?.let { channel?.invokeMethod("link", it) }
        intent.screen()?.let { channel?.invokeMethod("open", it) }
    }

    override fun onStart() {
        super.onStart()
        AutoUpdate.plan(this)
        Vpn.watched = true
        // the main screen tells it now
        getSystemService(NotificationManager::class.java).run {
            cancel(HubApi.ANSWER_NOTE)
            cancel(HubApi.NOTICE_NOTE)
        }
        Pause.goOn(this) // if Android has closed the service
        HubWidget.update(this) // the permission may have changed in the settings of the phone
    }

    // A touch beside the question of Android closes it, and up to Android 11 nobody hears that. After a real "yes" this
    // app ends sooner than the time is over.
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        main.removeCallbacks(unanswered)
        if (hasFocus && asked) main.postDelayed(unanswered, 15_000)
    }

    /** Null when the person said no. Only the first answer counts. */
    private fun installed(done: Boolean?) {
        val result = installing ?: return
        installing = null
        asked = false
        if (done == false) result.error("failed", "install", null) else result.success(done ?: false)
    }

    override fun onStop() {
        Vpn.watched = false
        super.onStop()
    }

    override fun onDestroy() {
        background.shutdown()
        patient.shutdown()
        super.onDestroy()
    }

    // opened again from the list of recent apps, the activity gets the same old link
    private fun Intent.pairingLink() =
        dataString.takeIf { action == Intent.ACTION_VIEW && flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0 }

    // Any app may ask for this, so it only shows a screen and changes nothing.
    private fun Intent.screen() = when (action.takeIf { flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0 }) {
        CITIES -> "cities"
        DIRECT -> "direct"
        CLOSED -> "closed"
        HELP -> "help"
        else -> null
    }

    private fun handle(call: MethodCall, result: MethodChannel.Result) {
        val text = call.arguments as? String ?: ""
        when (call.method) {
            "link" -> result.success(link).also { link = null }
            "open" -> result.success(screen).also { screen = null }
            "addWidget" -> result.success(HubWidget.add(this, text))
            "device" -> result.success(
                mapOf(
                    "name" to deviceName(),
                    "os" to "Android ${Build.VERSION.RELEASE}",
                    "version" to HubApi.version(this),
                ) + if (onTv(this)) mapOf("tv" to "yes", "lacks" to lacks().joinToString(" ")) else emptyMap(),
            )
            "read" -> inBackground(result) {
                store.read(text)?.also { if (text == "state") Pause.learn(this, JSONObject(it)) }
            }
            "save" -> inBackground(result) {
                store.write("state", text)
                JSONObject(text).let {
                    Words.learn(this, it)
                    Pause.learn(this, it)
                }
                HubWidget.update(this)
            }
            "forget" -> inBackground(result) {
                store.delete(HubApi.file(text))
                Core.forgetLists(HubApi.home(this), text)
                HubWidget.update(this)
            }
            "refresh" -> inBackground(result) {
                val outcome = HubApi(applicationContext).refresh(text)
                val changed = outcome == HubApi.Result.UPDATED || outcome == HubApi.Result.REVOKED
                // the service looks for a quiet moment every five minutes
                val waits = outcome == HubApi.Result.UPDATED && Vpn.error.isEmpty() && Plan.load(this)?.canWait() == true
                if (changed && !waits && Plan.chosenHub(this) == text) Vpn.restart(applicationContext)
                if (changed) HubWidget.update(this)
                outcome.name.lowercase()
            }
            "start" -> askAndStart(result)
            "restart" -> {
                Vpn.restart(this)
                result.success(null)
            }
            "stop" -> {
                Vpn.stop(this)
                result.success(null)
            }
            "pause" -> {
                Vpn.pause(this, (call.arguments as Number).toLong() * 1000)
                result.success(null)
            }
            "status" -> inBackground(result) {
                JSONObject().put("state", Vpn.state.name.lowercase()).put("error", Vpn.error)
                    .put("since", Vpn.since).put("hub", Vpn.hubId).put("lockdown", Vpn.lockdown)
                    .apply { if (Vpn.state == Vpn.State.OFF && Pause.lasts(this@MainActivity)) put("pause", Pause.until(this@MainActivity)) }
                    .apply { if (AppUpdate.percent >= 0) put("update", AppUpdate.percent) }
                    .put("core", if (Vpn.state == Vpn.State.ON) JSONObject(Core.status()) else JSONObject())
                    .toString()
            }
            // new choices about ads, fraud, allowed names, counting and whole services, without a new start of the VPN
            "guard" -> inBackground(result) {
                Plan.load(this)?.let {
                    Core.countUsage(HubApi.home(this), it.settings)
                    if (Vpn.state == Vpn.State.ON) Core.guard(HubApi.home(this), it.settings)
                }
                HubApi(applicationContext).loadLists()
            }
            "closed" -> inBackground(result) { Core.closed() }
            "journal" -> result.success(Core.journal())
            "connections" -> inBackground(result) { if (Vpn.state == Vpn.State.ON) Core.connections() else "[]" }
            "used" -> inBackground(result) { Core.usage(HubApi.home(this), (call.arguments as Number).toLong()) }
            "forgetUsed" -> inBackground(result) {
                Core.forgetUsage(HubApi.home(this))
                null
            }
            "opensPast" -> inBackground(result) { Core.opensPast(HubApi.home(this), text) }
            "service" -> inBackground(result) { Core.aboutService(text) }
            "services" -> inBackground(result) { Core.findServices(text) }
            "openedPast" -> inBackground(result) { Core.openedPast(HubApi.home(this)) }
            "probe" -> inBackground(result) {
                val profile = store.read(HubApi.file(call.argument<String>("hub")!!))
                    ?.let(::JSONObject)?.optJSONObject("profile")
                val tuning = JSONObject().tuned(store.read("state")?.let(::JSONObject) ?: JSONObject())
                Core.probe(
                    filesDir.resolve("probe").path, profile.toString(), tuning.toString(), call.argument<String>("name")!!,
                )
            }
            "site" -> inBackground(result) { runCatching { Core.normalizeSite(text) }.getOrNull() }
            "dns" -> inBackground(result) { runCatching { Core.normalizeDNS(text) }.getOrNull() }
            "own" -> inBackground(result) { Core.ownFile(text) }
            "ownName" -> inBackground(result) { runCatching { Core.normalizeOwnName(text) }.getOrNull() }
            "ownProbe" -> inBackground(result) { Core.probeOwn(text) }
            "ownLoad" -> inBackground(result) { Core.loadOwn(text) }
            "ownMerge" -> inBackground(result) { Core.mergeOwn(text) }
            "move" -> inBackground(result, patient) { Core.move(text) }
            "setup" -> inBackground(result, patient) { Core.setup(text) }
            "ownLook" -> inBackground(result) {
                Core.lookOwn(JSONObject(text).put("home", JSONArray(homeNetworks())).toString())
            }
            "led" -> inBackground(result) { Core.ledSites(text) }
            "apps" -> inBackground(result) { apps() }
            "icon" -> inBackground(result) { icon(text) }
            "otherVpn" -> result.success(Vpn.state == Vpn.State.OFF && otherVpn(this))
            "alwaysOn" -> result.success(open(Intent(Settings.ACTION_VPN_SETTINGS)))
            "url" -> result.success(open(Intent(Intent.ACTION_VIEW, Uri.parse(text))))
            "share" -> result.success(
                open(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null)),
            )
            // The empty session makes it a Custom Tab: the browser of the person, with their passkeys, over this app.
            // It closes by itself when the link of the answer opens this activity.
            "signIn" -> {
                val page = Intent(Intent.ACTION_VIEW, Uri.parse(text))
                    .putExtras(Bundle().apply { putBinder("android.support.customtabs.extra.SESSION", null) })
                if (open(page)) result.success(null) else result.error("failed", "no browser", null)
            }
            "update" -> inBackground(result) {
                AppUpdate.load(applicationContext, (call.arguments as List<*>).filterIsInstance<String>())
            }
            "install" -> {
                installed(null)
                installing = result
                AppUpdate.install(this, ask = { asked = open(it) }) { if (installing === result) installed(it) }
            }
            "exportFile" -> {
                fileText = call.argument<String>("text")!!
                forAnswer(
                    result, EXPORT,
                    Intent(Intent.ACTION_CREATE_DOCUMENT)
                        // Android adds .txt to a name that does not suit the type
                        .setType(if (call.argument<String>("name")!!.endsWith(".json")) "application/json" else "text/plain")
                        .addCategory(Intent.CATEGORY_OPENABLE).putExtra(Intent.EXTRA_TITLE, call.argument<String>("name")),
                )
            }
            "importFile" -> forAnswer(
                result, IMPORT,
                Intent(Intent.ACTION_OPEN_DOCUMENT).setType("*/*").addCategory(Intent.CATEGORY_OPENABLE),
            )
            else -> result.notImplemented()
        }
    }

    private fun inBackground(result: MethodChannel.Result, on: ExecutorService = background, task: () -> Any?) {
        on.execute {
            val answer = runCatching(task)
            main.post {
                answer.fold(
                    { result.success(if (it == Unit) null else it) },
                    { result.error("failed", it.javaClass.simpleName, null) },
                )
            }
        }
    }

    // --- switching on: Android asks for the permission once, and a newer one also for notifications ---

    private fun askAndStart(result: MethodChannel.Result) {
        val consent = VpnService.prepare(this)
        if (consent != null) return forAnswer(result, CONSENT, consent)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !onTv(this) && // a television shows none
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), NOTIFICATIONS) // works without it too
        }
        Vpn.start(this)
        result.success(true)
    }

    private fun forAnswer(result: MethodChannel.Result, code: Int, intent: Intent) {
        waiting?.success(null)
        waiting = result
        if (!open(intent, code)) {
            waiting = null
            result.success(null)
        }
    }

    private fun open(intent: Intent, code: Int = -1): Boolean = runCatching {
        @Suppress("DEPRECATION")
        startActivityForResult(intent, code)
    }.isSuccess

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION")
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode !in listOf(CONSENT, IMPORT, EXPORT)) return
        val result = waiting ?: return
        waiting = null
        val uri = data?.data
        when {
            requestCode == CONSENT && resultCode == Activity.RESULT_OK -> askAndStart(result)
            requestCode == CONSENT -> result.success(false)
            resultCode != Activity.RESULT_OK || uri == null -> result.success(null)
            requestCode == IMPORT -> inBackground(result) {
                val text = contentResolver.openInputStream(uri)!!.use { input ->
                    val bytes = ByteArray(MAX_FILE)
                    var size = 0
                    while (size < MAX_FILE) {
                        val n = input.read(bytes, size, MAX_FILE - size)
                        if (n < 0) break
                        size += n
                    }
                    String(bytes, 0, size)
                }
                mapOf("name" to nameOf(uri), "text" to text)
            }
            else -> inBackground(result) {
                contentResolver.openOutputStream(uri, "wt")!!.use { it.write(fileText.toByteArray()) }
                true
            }
        }
    }

    private fun nameOf(uri: Uri): String = runCatching {
        contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)!!.use {
            it.moveToFirst()
            it.getString(0)
        }
    }.getOrNull().orEmpty()

    /** The networks around the phone. This app is outside its own VPN, so it sees the one below. */
    private fun homeNetworks(): List<String> {
        val manager = getSystemService(ConnectivityManager::class.java)
        val now = manager.activeNetwork ?: return emptyList()
        if (manager.getNetworkCapabilities(now)?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) != false) return emptyList()
        return manager.getLinkProperties(now)?.linkAddresses.orEmpty()
            .filter { it.address is Inet4Address }.map { "${it.address.hostAddress}/${it.prefixLength}" }
    }

    // --- installed apps ---

    private fun apps(): List<Map<String, Any>> {
        val launchable = packageManager
            .queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER), 0)
            .plus(
                // apps for a television are often only in this list
                packageManager.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LEANBACK_LAUNCHER), 0),
            )
            .map { it.activityInfo.packageName }.toSet()
        return packageManager.getInstalledApplications(0)
            .filter { it.packageName != packageName }
            .filter { it.packageName in launchable || it.flags and ApplicationInfo.FLAG_SYSTEM == 0 }
            .filter {
                packageManager.checkPermission(Manifest.permission.INTERNET, it.packageName) ==
                    PackageManager.PERMISSION_GRANTED
            }
            .map {
                mapOf(
                    "id" to it.packageName, "name" to packageManager.getApplicationLabel(it).toString(),
                    "russian" to Core.isRussianApp(it.packageName),
                )
            }
    }

    private fun icon(id: String): ByteArray? = runCatching {
        val drawable = packageManager.getApplicationIcon(id)
        val bitmap = Bitmap.createBitmap(ICON, ICON, Bitmap.Config.ARGB_8888)
        drawable.setBounds(0, 0, ICON, ICON)
        drawable.draw(Canvas(bitmap))
        ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
    }.getOrNull()

    /** What this television does not have: some makers leave these screens out, others put an excuse in their place. */
    private fun lacks() = mapOf(
        "vpn" to Intent(Settings.ACTION_VPN_SETTINGS),
        "files" to Intent(Intent.ACTION_OPEN_DOCUMENT).setType("*/*").addCategory(Intent.CATEGORY_OPENABLE),
        "browser" to Intent(Intent.ACTION_VIEW, Uri.parse("https://example.com")).addCategory(Intent.CATEGORY_BROWSABLE),
    ).filterValues {
        val app = it.resolveActivity(packageManager)?.packageName
        app == null || app == "com.android.tv.frameworkpackagestubs"
    }.keys

    private fun deviceName(): String =
        Settings.Global.getString(contentResolver, Settings.Global.DEVICE_NAME)?.takeIf { it.isNotBlank() }
            ?: "${Build.MANUFACTURER} ${Build.MODEL}"

    companion object {
        const val CITIES = "io.github.alexeyshalaev.vpnhub.CITIES"
        const val DIRECT = "io.github.alexeyshalaev.vpnhub.DIRECT"
        const val CLOSED = "io.github.alexeyshalaev.vpnhub.CLOSED"
        const val HELP = "io.github.alexeyshalaev.vpnhub.HELP"
        private const val CONSENT = 1
        private const val IMPORT = 2
        private const val EXPORT = 3
        private const val NOTIFICATIONS = 4
        private const val ICON = 96
        private const val MAX_FILE = 1024 * 1024

        /** A remote instead of a finger, and no notifications. */
        fun onTv(context: Context) = context.packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK) ||
            context.getSystemService(UiModeManager::class.java).currentModeType == Configuration.UI_MODE_TYPE_TELEVISION

        /** The running interface, null when there is none. It answers only on the main thread. */
        @Volatile var app: MethodChannel? = null
            private set

        /** Opens the app at [screen]: [CITIES] or [DIRECT]. */
        fun open(context: Context, screen: String): PendingIntent = PendingIntent.getActivity(
            context, 0, Intent(context, MainActivity::class.java).setAction(screen), PendingIntent.FLAG_IMMUTABLE,
        )
    }
}
