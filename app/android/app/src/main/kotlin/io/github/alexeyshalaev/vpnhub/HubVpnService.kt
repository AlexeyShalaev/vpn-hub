package io.github.alexeyshalaev.vpnhub

import android.annotation.TargetApi
import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.os.Process
import android.os.SystemClock
import android.provider.Settings
import android.service.quicksettings.TileService
import android.system.OsConstants
import android.telephony.SubscriptionManager
import android.telephony.TelephonyManager
import android.util.Log
import core.Core
import core.Host
import java.net.Inet6Address
import java.net.InetSocketAddress
import java.net.NetworkInterface
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.json.JSONObject

/** Whether the VPN of another app is on, while ours is off. Android does not tell whose it is. */
fun otherVpn(context: Context): Boolean {
    val connectivity = context.getSystemService(ConnectivityManager::class.java)
    return connectivity.allNetworks.any {
        connectivity.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
    }
}

/** What the interface, the tile and the notification know about the VPN. */
object Vpn {
    enum class State { OFF, CONNECTING, ON }

    @Volatile var state = State.OFF
        private set

    /**
     * Why the VPN is off although nobody switched it off: `no_hub`, `no_server`, `permission`, `failed`.
     * With the VPN on, the first two mean that the hub took the connections away: the interface stays, so
     * that nothing goes past the VPN until the person decides.
     */
    @Volatile var error = ""
        private set

    @Volatile var since = 0L
        private set

    @Volatile var hubId = ""

    /** The phone lets nothing out without the VPN, not even the apps that go past it. */
    @Volatile var lockdown = false

    /** The app is on the screen and tells everything itself. */
    @Volatile var watched = false

    fun set(context: Context, value: State, why: String = "") {
        if (value == State.ON && state != State.ON) since = System.currentTimeMillis()
        state = value
        error = why
        if (value != State.CONNECTING) remember(context, value == State.ON)
        // throws in a work profile on Android 13
        runCatching { TileService.requestListeningState(context, ComponentName(context, HubTile::class.java)) }
        HubWidget.update(context)
    }

    @Volatile private var stopping = false

    /** Applies new choices or a new profile, but never turns on what the person has just turned off. */
    fun restart(context: Context) {
        if (state != State.OFF && !stopping) start(context)
    }

    /** Whether the VPN was on when the process ended. A reboot forgets it: that is what "Always-on VPN" is for. */
    fun wasOn(context: Context) = notes(context).getInt("on", 0) == boot(context)

    /** A television often has no "Always-on VPN", so there the app itself turns the VPN on after a restart. */
    fun comesBack(context: Context) = MainActivity.onTv(context) && notes(context).getInt("on", 0) != 0 && ready(context) &&
        runCatching { JSONObject(Store(context).read("state")!!).optBoolean("autoStart", true) }.getOrDefault(false)

    private fun remember(context: Context, on: Boolean) =
        notes(context).edit().putInt("on", if (on) boot(context) else 0).apply()

    private fun notes(context: Context) = context.getSharedPreferences("vpn", Context.MODE_PRIVATE)

    private fun boot(context: Context) = Settings.Global.getInt(context.contentResolver, Settings.Global.BOOT_COUNT, -1)

    /** False when the permission or the hub is missing: only the app can ask for them. */
    fun ready(context: Context) =
        VpnService.prepare(context) == null && runCatching { Plan.load(context) }.getOrNull() != null

    fun start(context: Context) {
        stopping = false
        context.startForegroundService(Intent(context, HubVpnService::class.java))
    }

    fun stop(context: Context) {
        if (state != State.OFF || Pause.lasts(context)) {
            stopping = true
            Pause.clear(context)
            context.startService(Intent(context, HubVpnService::class.java).setAction(HubVpnService.STOP))
        }
    }

    fun pause(context: Context, length: Long) {
        context.startService(
            Intent(context, HubVpnService::class.java).setAction(HubVpnService.PAUSE).putExtra("length", length),
        )
    }

    /** The service has got the order to go off for a while, or goes on after that. */
    fun waits(wait: Boolean) {
        stopping = wait
    }
}

class HubVpnService : VpnService(), Host {
    // everything that touches the core runs here, one after another
    private val worker = Executors.newSingleThreadScheduledExecutor()
    // the hub may take long to answer, and switching off must not wait for it
    private val network = Executors.newSingleThreadScheduledExecutor()
    private var refreshing = false
    private var refreshedAt = 0L
    private var lostAt = -30_000L // when the hub was asked because no server answers
    private var asksSoon = false
    private var revision = "" // of the profile that the core runs
    @Volatile private var command = 0 // the last one received
    private lateinit var watcher: NetworkWatcher
    private val connectivity by lazy { getSystemService(ConnectivityManager::class.java) }
    @Volatile private var divided = false // some apps are in the VPN and some are not
    @Volatile private var led = emptySet<String>() // apps with a way of their own
    private var split: Pair<Boolean, Set<String>>? = null // of the interface, see splitOf

    override fun onCreate() {
        super.onCreate()
        watcher = NetworkWatcher(this) { network, dns, mobile, place ->
            setUnderlyingNetworks(network?.let { arrayOf(it) })
            Core.onMobile(mobile) // a start that waits for the network must know it too
            Core.networkIs(place)
            worker.submitSafely { Core.networkChanged(dns) }
        }
        registerReceiver(installed, IntentFilter(Intent.ACTION_PACKAGE_ADDED).apply { addDataScheme("package") })
        Core.listen {
            worker.submitSafely { tell() }
            worker.submitSafely { sayClosed() }
            HubWidget.update(this)
            network.submitSafely { runCatching(::refreshLost) }
        }
    }

    // Android itself starts the service without our intent when "Always-on VPN" is on
    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        command = startId
        if (intent?.action == STOP) {
            forgetPause()
            worker.submitSafely { shutDown(by = startId) }
            return START_NOT_STICKY
        }
        if (intent?.action == PAUSE) {
            if (Vpn.state == Vpn.State.OFF && !Pause.lasts(this)) { // it has gone off since the person saw the button
                stopSelf(startId)
                return START_NOT_STICKY
            }
            if (Vpn.state == Vpn.State.ON) lookAtLockdown()
            if (Vpn.lockdown) { // switched on since the VPN connected: a pause would leave no internet at all
                worker.submitSafely { tell() }
                return START_STICKY
            }
            Pause.begin(this, intent.getLongExtra("length", Pause.offered(this)))
            return hold()
        }
        // Not the person: Android starts it after it has closed the app, or because of "Always-on VPN".
        val byItself = intent == null || intent.action == SERVICE_INTERFACE || intent.action == GO_ON
        if (byItself && Pause.lasts(this)) return hold()
        if (byItself && Pause.exists(this)) {
            showNotification(Words.of(this).getString(R.string.connecting))
            endPause()
            return START_STICKY
        }
        begin(startId)
        return START_STICKY
    }

    private fun begin(startId: Int) {
        forgetPause()
        Vpn.waits(false)
        val before = shown
        if (Vpn.state == Vpn.State.ON && before != null) show(before) else showNotification(Words.of(this).getString(R.string.connecting))
        if (Vpn.state == Vpn.State.OFF) Vpn.set(this, Vpn.State.CONNECTING)
        worker.submitSafely {
            connect(startId)
            keepFresh()
        }
    }

    // --- a pause, everything here is on the main thread, see Pause.kt ---

    private val main = Handler(Looper.getMainLooper())
    private val look = Runnable { lookAtPause() }
    private var end = "" // as the notification says it
    private val lookAtAlarm = AlarmManager.OnAlarmListener { lookAtPause() }
    private val lookAtOnce = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) = lookAtPause()
    }

    private fun hold(): Int {
        Vpn.waits(true)
        try {
            showPause()
        } catch (e: IllegalStateException) { // Android has started the service anew and does not let it stay
            Log.w(TAG, "the pause goes on without the service: ${e.message}")
            Pause.wake(this)
            stopSelf()
            return START_NOT_STICKY
        }
        if (pausing == null) {
            pausing = this
            registerReceiver(
                lookAtOnce, IntentFilter(Intent.ACTION_SCREEN_ON).apply { addAction(Intent.ACTION_TIME_CHANGED) },
            )
        }
        worker.submitSafely {
            if (!Pause.exists(this)) return@submitSafely // the person was faster
            if (Vpn.state != Vpn.State.OFF) {
                watcher.stop()
                Core.stop()
            }
            Vpn.set(this, Vpn.State.OFF)
            main.post { if (pausing == this) runCatching(::showPause) } // a connection that has just failed takes it away
        }
        Pause.wake(this)
        val alarms = getSystemService(AlarmManager::class.java)
        val end = SystemClock.elapsedRealtime() + Pause.left(this)
        try {
            alarms.setExact(AlarmManager.ELAPSED_REALTIME_WAKEUP, end, TAG, lookAtAlarm, main)
        } catch (e: SecurityException) { // Android 12 and 13 want a permission for it, without one it may be ten minutes late
            alarms.setWindow(AlarmManager.ELAPSED_REALTIME_WAKEUP, end, 10 * 60_000, TAG, lookAtAlarm, main)
        }
        lookAtPause()
        return START_STICKY
    }

    /** Called when the phone wakes, when somebody sets its clock, and every few seconds while it is awake. */
    fun lookAtPause() {
        main.removeCallbacks(look)
        if (pausing != this || !Pause.exists(this)) return
        if (Pause.lasts(this)) {
            main.postDelayed(look, Pause.left(this).coerceIn(50, 5_000))
            if (end != Pause.time(this)) { // "tomorrow" is over at midnight
                runCatching(::showPause)
                HubWidget.update(this)
            }
        } else {
            endPause()
        }
    }

    private fun endPause() {
        if (otherVpn(this)) {
            Log.i(TAG, "another VPN is on after the pause")
            forgetPause()
            Pause.sayNotBack(this, R.string.not_back_other)
            worker.submitSafely { shutDown() }
            return
        }
        prepare(this) // after a restart of the phone nobody is prepared; without the permission connect says so
        begin(command)
    }

    private fun forgetPause() {
        Pause.clear(this)
        main.removeCallbacks(look)
        getSystemService(AlarmManager::class.java).cancel(lookAtAlarm)
        if (pausing != this) return
        pausing = null
        unregisterReceiver(lookAtOnce)
    }

    private fun showPause() {
        val words = Words.of(this)
        fun button(text: Int, action: String) = Notification.Action.Builder(
            null, words.getString(text),
            PendingIntent.getService(
                this, 1, Intent(this, HubVpnService::class.java).setAction(action), PendingIntent.FLAG_IMMUTABLE,
            ),
        ).build()
        end = Pause.time(this)
        val title = words.getString(R.string.paused, end)
        show(
            notification(title, words.getString(R.string.paused_about))
                .addAction(button(R.string.turn_on_now, START)).addAction(button(R.string.keep_off, STOP)).build(),
        )
    }

    /** Android 10 and newer say it only while our interface is there, and "no" before. */
    private fun lookAtLockdown() {
        Vpn.lockdown = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            isLockdownEnabled
        } else {
            Settings.Secure.getString(contentResolver, "always_on_vpn_app") == packageName &&
                Settings.Secure.getInt(contentResolver, "always_on_vpn_lockdown", 0) == 1
        }
    }

    private fun connect(by: Int = command) {
        val plan = try {
            Plan.load(this)
        } catch (e: Exception) { // the storage failed for a moment, a working connection is worth more
            Log.w(TAG, "cannot read the choices: ${e.message}")
            return if (Vpn.state == Vpn.State.ON) Unit else shutDown("failed", by)
        } ?: return unusable("no_hub", by)
        val home = HubApi.home(this)
        try {
            Core.check(home, plan.profile, plan.settings) // before the working connection is replaced
        } catch (e: Exception) {
            Log.w(TAG, "the profile cannot be used: ${e.message}")
            return if (Core.gone(plan.settings)) shutDown("no_server", by) else unusable("no_server", by)
        }
        if (takesRules(home, plan)) return works(plan)
        watcher.start()
        val tun = try {
            val assumed = Vpn.lockdown
            val first = open(plan)
            lookAtLockdown()
            if (Vpn.lockdown == assumed) first else open(plan).also { first?.close() } // other apps belong into it then
        } catch (e: Exception) {
            Log.w(TAG, "cannot create the interface", e)
            null
        } ?: return shutDown("permission", by)
        try {
            tun.use { Core.start(home, plan.profile, plan.settings, it.fd, this) }
        } catch (e: Exception) {
            Log.w(TAG, "cannot start: ${e.message}")
            return shutDown("failed", by)
        }
        works(plan)
    }

    /** Most choices only say what goes where. The interface stays then, and a call does not break, see core/rules.go. */
    private fun takesRules(home: String, plan: Plan): Boolean {
        if (Vpn.state != Vpn.State.ON) return false
        lookAtLockdown()
        if (split != splitOf(plan)) return false // only a new interface leads other apps around it
        led = plan.led
        return Core.retune(home, plan.profile, plan.settings, this)
    }

    private fun works(plan: Plan) {
        revision = plan.revision
        Vpn.hubId = plan.hubId
        Vpn.set(this, Vpn.State.ON)
        tell()
        settle()
        network.submitSafely { runCatching { HubApi(this).loadLists() } } // of another hub, or of a new choice
        getSystemService(NotificationManager::class.java).cancel(OFF_NOTE)
    }

    /** The hub has nothing to connect to. A running VPN stays closed and waits, see [Vpn.error]. */
    private fun unusable(why: String, by: Int) {
        if (Vpn.state != Vpn.State.ON) return shutDown(why, by)
        Vpn.set(this, Vpn.State.ON, why)
        tell()
    }

    /** The core needs a moment to find a way that works. Later changes come from its listener. */
    private fun settle(left: Int = 40) {
        runCatching {
            worker.schedule({
                if (Vpn.state != Vpn.State.ON) return@schedule
                if (left > 0 && Core.health() == "checking") return@schedule settle(left - 1)
                worker.submitSafely { tell() }
                HubWidget.update(this)
            }, 250, TimeUnit.MILLISECONDS)
        }
    }

    /**
     * Says in the notification what the VPN does now. A city that has changed by itself only changes the text: the
     * notification makes no sound, and there is nothing for the person to do.
     */
    private fun tell() {
        if (Vpn.state != Vpn.State.ON || pausing != null) return
        val now = runCatching { Now.load(this) }.getOrNull() ?: return
        showNotification(now.text, now.about ?: now.city, since = if (now.look == Now.Look.ON) Vpn.since else 0)
    }

    /** The networks of all interfaces, also of a hotspot, which Android itself does not list. */
    private fun networks(): String = runCatching {
        NetworkInterface.getNetworkInterfaces().asSequence().flatMap { it.interfaceAddresses }
            .joinToString(" ") { "${it.address.hostAddress}/${it.networkPrefixLength}" }
    }.getOrDefault("")

    /** The apps that Android has to lead another way than all others, and whether only these use the VPN. */
    private fun splitOf(plan: Plan) = plan.onlyApps to packageManager.getInstalledApplications(0).map { it.packageName }
        .filter { it != packageName && plan.marks(it, Vpn.lockdown) }.toSet()

    private fun open(plan: Plan): ParcelFileDescriptor? {
        Core.chooseAddress(networks())
        // No IPv6 address and no route for it: Android then refuses IPv6 connections instead of letting
        // them pass by the VPN.
        val builder = Builder()
            .setSession(getString(R.string.app_name))
            .setMtu(Core.TunMTU.toInt())
            .addAddress(Core.tunAddress(), Core.TunAddressPrefix.toInt())
            .addRoute("0.0.0.0", 0)
            .addDnsServer(Core.tunDNS())
            .setConfigureIntent(openApp(this))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) builder.setMetered(false)
        val apps = splitOf(plan).also { split = it }.second
        divided = apps.isNotEmpty()
        led = plan.led
        if (plan.onlyApps && apps.isNotEmpty()) {
            apps.forEach(builder::addAllowedApplication)
        } else {
            if (!plan.onlyApps) apps.forEach(builder::addDisallowedApplication)
            // Updating an app that is inside its own running VPN makes Android block its network until the
            // next reboot. A blocked hub is reached with Core.fetch instead.
            builder.addDisallowedApplication(packageName)
        }
        return builder.establish()
    }

    /** Android leads an app around the interface, but the app may still send into it on purpose, see core/owner.go. */
    override fun inside(udp: Boolean, from: String, fromPort: Int, to: String, toPort: Int, site: String): Boolean {
        if (!divided || Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return true
        return try {
            // Android itself asks the private DNS of the person, also for the only apps of the VPN
            owner(udp, from, fromPort, to, toPort) != Process.INVALID_UID || (site.isNotEmpty() &&
                site == connectivity.activeNetwork?.let(connectivity::getLinkProperties)?.privateDnsServerName)
        } catch (e: Exception) {
            Log.w(TAG, "the owner of a connection is unknown: ${e.message}")
            true
        }
    }

    /** Tells only about apps that are in this VPN. */
    @TargetApi(Build.VERSION_CODES.Q)
    private fun owner(udp: Boolean, from: String, fromPort: Int, to: String, toPort: Int) = connectivity.getConnectionOwnerUid(
        if (udp) OsConstants.IPPROTO_UDP else OsConstants.IPPROTO_TCP,
        InetSocketAddress(from, fromPort), InetSocketAddress(to, toPort),
    )

    /** Which app with a way of its own has opened a connection, see core/ways.go. */
    override fun program(udp: Boolean, from: String, fromPort: Int, to: String, toPort: Int): String {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return ""
        return try {
            packageManager.getPackagesForUid(owner(udp, from, fromPort, to, toPort))?.firstOrNull { it in led } ?: ""
        } catch (e: Exception) {
            Log.w(TAG, "the owner of a connection is unknown: ${e.message}")
            ""
        }
    }

    /**
     * An app that must not be in the VPN is led around it only when the interface is made anew. Android then takes the old
     * one away before the new one is there ("Handover not possible due to changes to allowed/denied apps"), and for that
     * moment, 40 to 500 ms in an emulator, the other apps may go past the VPN. No app can prevent it, only the system with
     * "Block connections without VPN", and then nobody is led around. So it happens only for an app that needs it.
     */
    private val installed = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            val app = intent.data?.schemeSpecificPart ?: return
            if (intent.getBooleanExtra(Intent.EXTRA_REPLACING, false)) return
            worker.submitSafely {
                if (Vpn.state == Vpn.State.ON && Vpn.error.isEmpty() && Plan.load(context)?.marks(app, Vpn.lockdown) == true) connect()
            }
        }
    }

    private fun keepFresh() {
        if (refreshing) return
        refreshing = true
        network.scheduleWithFixedDelay({
            try {
                refresh()
            } catch (e: Throwable) {
                Log.w(TAG, "refresh failed", e) // an exception would cancel all later runs
            }
        }, 5, 300, TimeUnit.SECONDS)
    }

    /**
     * Once an hour, and every five minutes while the hub has nothing to connect to or no server answers: one of them may
     * have another address already, so it is also asked right after the servers fall silent.
     */
    private fun refresh() {
        if (Vpn.state != Vpn.State.ON) return
        val now = SystemClock.elapsedRealtime()
        val hurry = Vpn.error.isNotEmpty() || lost()
        val hubId = Plan.chosenHub(this) ?: return
        if (!hurry && refreshedAt != 0L && now - refreshedAt < 3_500_000 && !HubApi(this).news()) {
            return apply(hubId)
        }
        val result = HubApi(this).refresh(hubId)
        if (result == HubApi.Result.OFFLINE) return
        refreshedAt = now
        if (result != HubApi.Result.SAME) HubWidget.update(this)
        apply(hubId, result)
    }

    /** Takes the saved profile, unless it can wait for a quiet moment. [result] is what the hub has just said, if it was asked. */
    private fun apply(hubId: String, result: HubApi.Result? = null) = worker.submitSafely {
        if (Vpn.state != Vpn.State.ON || Plan.chosenHub(this) != hubId) return@submitSafely
        // the interface may have saved a newer profile a moment before this VPN was started
        val changed = result == HubApi.Result.REVOKED || Plan.load(this)?.let { it.revision != revision && !it.canWait() } ?: true
        if (changed || (result != null && Vpn.error.isNotEmpty())) connect()
    }

    private fun refreshLost() {
        if (!lost()) return
        if (Vpn.error.isEmpty()) Plan.chosenHub(this)?.let { apply(it) } // a newer profile that has been waiting may help
        val wait = lostAt + 30_000 - SystemClock.elapsedRealtime()
        if (wait > 0) {
            if (!asksSoon) network.schedule({ asksSoon = false; runCatching(::refreshLost) }, wait, TimeUnit.MILLISECONDS)
            asksSoon = true
            return
        }
        lostAt = SystemClock.elapsedRealtime()
        refresh()
    }

    private fun lost() = Core.health() == "down" && !Core.listed()

    /** [by] is the command that led here: if a newer one has arrived, the service goes on with that one. */
    private fun shutDown(why: String = "", by: Int = command) {
        watcher.stop()
        Core.stop()
        Vpn.set(this, Vpn.State.OFF, why)
        stopForeground(STOP_FOREGROUND_REMOVE)
        if (why.isNotEmpty() && !Vpn.watched) sayOff()
        stopSelf(by)
    }

    override fun onRevoke() { // another VPN was switched on, or the permission was taken away
        if (pausing != null) return // the end of the pause looks at that
        worker.submitSafely { shutDown() }
    }

    override fun onDestroy() {
        unregisterReceiver(installed)
        if (pausing == this) { // the alarm for a closed app stays
            pausing = null
            main.removeCallbacks(look)
            unregisterReceiver(lookAtOnce)
        }
        watcher.stop()
        if (Vpn.state != Vpn.State.OFF) { // otherwise a new service may already be using the core
            worker.submitSafely {
                Core.stop()
                Vpn.set(this, Vpn.State.OFF)
            }
        }
        network.shutdown()
        worker.shutdown()
        super.onDestroy()
    }

    private fun java.util.concurrent.ExecutorService.submitSafely(task: () -> Unit) {
        try {
            execute {
                try {
                    task()
                } catch (e: Throwable) {
                    Log.e(TAG, "unexpected", e)
                    if (Vpn.state != Vpn.State.OFF) shutDown("failed")
                }
            }
        } catch (_: java.util.concurrent.RejectedExecutionException) {
            // the service is already being destroyed
        }
    }

    /** A site of fraud was closed. The app tells it itself while it is on the screen. */
    private fun sayClosed() {
        val site = Core.closedNews()
        if (site.isEmpty() || Vpn.watched) return
        val words = Words.of(this)
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel("closed", words.getString(R.string.channel_closed), NotificationManager.IMPORTANCE_DEFAULT),
        )
        val text = words.getString(R.string.closed_text)
        manager.notify(
            CLOSED_NOTE,
            Notification.Builder(this, "closed")
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(words.getString(R.string.closed_title, site))
                .setContentText(text)
                .setStyle(Notification.BigTextStyle().bigText(text))
                .setContentIntent(MainActivity.open(this, MainActivity.CLOSED))
                .setAutoCancel(true)
                .build(),
        )
    }

    /** The VPN went off by itself. Without this the person would learn it only by opening the app. */
    private fun sayOff() {
        val words = Words.of(this)
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel("off", words.getString(R.string.channel_off), NotificationManager.IMPORTANCE_HIGH),
        )
        manager.notify(
            OFF_NOTE,
            Notification.Builder(this, "off")
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(words.getString(R.string.off_title))
                .setContentText(words.getString(if (Vpn.lockdown) R.string.off_text_lockdown else R.string.off_text))
                .setContentIntent(openApp(this))
                .setAutoCancel(true)
                .build(),
        )
    }

    private fun notification(title: String, text: String, since: Long = 0): Notification.Builder {
        val words = Words.of(this)
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel("vpn", words.getString(R.string.channel), NotificationManager.IMPORTANCE_LOW)
                .apply { setShowBadge(false) },
        )
        return Notification.Builder(this, "vpn")
            .setSmallIcon(R.drawable.ic_vpn)
            .setContentTitle(title)
            .setContentText(text)
            .setStyle(Notification.BigTextStyle().bigText(text))
            .setContentIntent(openApp(this))
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(since > 0)
            .setWhen(since)
            .setUsesChronometer(since > 0)
            .setCategory(Notification.CATEGORY_SERVICE)
            .setVisibility(Notification.VISIBILITY_PUBLIC)
    }

    private fun showNotification(title: String, text: String = "", since: Long = 0) {
        val words = Words.of(this)
        fun order(action: String) = PendingIntent.getService(
            this, 1, Intent(this, HubVpnService::class.java).setAction(action), PendingIntent.FLAG_IMMUTABLE,
        )
        val built = notification(title, text, since)
            .addAction(
                Notification.Action.Builder(null, words.getString(R.string.change_city), MainActivity.open(this, MainActivity.CITIES))
                    .build(),
            )
            .apply {
                // The phone itself would allow no internet meanwhile. Whether it does so is known only when the VPN is on.
                if (Vpn.state == Vpn.State.ON && !Vpn.lockdown) {
                    addAction(Notification.Action.Builder(null, Pause.offer(this@HubVpnService), order(PAUSE)).build())
                }
            }
            .addAction(Notification.Action.Builder(null, words.getString(R.string.switch_off), order(STOP)).build())
            .build()
        show(built)
    }

    private fun show(notification: Notification) {
        shown = notification
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(1, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED)
        } else {
            startForeground(1, notification)
        }
    }

    companion object {
        const val STOP = "io.github.alexeyshalaev.vpnhub.STOP"
        const val START = "io.github.alexeyshalaev.vpnhub.START"
        const val PAUSE = "io.github.alexeyshalaev.vpnhub.PAUSE"
        const val GO_ON = "io.github.alexeyshalaev.vpnhub.GO_ON" // with the pause, or after it

        /** The service while it waits for the end of a pause. */
        @Volatile var pausing: HubVpnService? = null
            private set
        private const val TAG = "VpnHub"
        const val OFF_NOTE = 2
        private const val CLOSED_NOTE = 5
        @Volatile private var shown: Notification? = null

        /** Shows the notification of the VPN once more, see [Updated]. */
        fun sayAgain(context: Context) {
            if (Vpn.state == Vpn.State.OFF && pausing == null) return
            shown?.let { context.getSystemService(NotificationManager::class.java).notify(1, it) }
        }

        fun openApp(context: Context): PendingIntent = PendingIntent.getActivity(
            context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
    }
}

/** Follows the network under the VPN: Wi-Fi, mobile data, and the DNS servers that come with them. */
private class NetworkWatcher(
    private val context: Context, private val changed: (Network?, String, Boolean, String) -> Unit,
) {
    private val manager = context.getSystemService(ConnectivityManager::class.java)
    private val ready = CountDownLatch(1)
    private var callback: ConnectivityManager.NetworkCallback? = null
    private var thread: HandlerThread? = null
    private var last: Pair<Network, String>? = null

    /** Returns when the current network is known, or after a second without any network. */
    @Synchronized
    fun start() {
        if (callback != null) return
        val created = object : ConnectivityManager.NetworkCallback() {
            override fun onLinkPropertiesChanged(network: Network, link: LinkProperties) = seen(network, link)

            override fun onLost(network: Network) = lost(network)
        }
        val request = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .build()
        val handler = HandlerThread("network").also { it.start(); thread = it }.let { Handler(it.looper) }
        callback = created
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            manager.registerBestMatchingNetworkCallback(request, created, handler)
        } else {
            try {
                manager.requestNetwork(request, created, handler)
            } catch (e: SecurityException) {
                // Android 11 mixes up the name of an app that starts while a VPN is closing, as after an update, and
                // refuses until the app starts anew. Asking still works.
                Log.w("VpnHub", "the network is asked for: ${e.message}")
                handler.post { ask(handler) }
            }
        }
        ready.await(1, TimeUnit.SECONDS)
    }

    private fun ask(handler: Handler) {
        val network = manager.activeNetwork // of this app, which stays outside of the VPN
        val link = network?.let(manager::getLinkProperties)
        if (link != null) seen(network, link) else last?.let { lost(it.first) }
        handler.postDelayed({ ask(handler) }, 3_000)
    }

    private fun seen(network: Network, link: LinkProperties) {
        val dns = link.dnsServers
            .filterNot { it is Inet6Address && it.isLinkLocalAddress }
            .joinToString(",") { it.hostAddress.orEmpty() }
        // also called when nothing that matters has changed; reacting would drop all connections
        if (last != network to dns) {
            last = network to dns
            val mobile = manager.getNetworkCapabilities(network)?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true
            changed(network, dns, mobile, place(link, mobile))
        }
        ready.countDown()
    }

    /**
     * Tells this network from others without a permission for the location, which the name of a Wi-Fi network needs:
     * the operator, or the router and the DNS servers. The core remembers for it which settings have worked there.
     */
    private fun place(link: LinkProperties, mobile: Boolean): String {
        if (mobile) {
            val operator = context.getSystemService(TelephonyManager::class.java)
                ?.createForSubscriptionId(SubscriptionManager.getDefaultDataSubscriptionId())?.networkOperator
            if (!operator.isNullOrEmpty()) return operator
        }
        val routers = link.routes.filter { it.isDefaultRoute }.mapNotNull { it.gateway?.hostAddress }
        return (routers + link.dnsServers.map { it.hostAddress.orEmpty() }).sorted().joinToString(" ") + " " + link.domains.orEmpty()
    }

    private fun lost(network: Network) {
        if (last?.first == network) {
            last = null
            changed(null, "", false, "")
        }
    }

    @Synchronized
    fun stop() {
        callback?.let { runCatching { manager.unregisterNetworkCallback(it) } }
        callback = null
        last = null
        thread?.quitSafely()
        thread = null
    }
}
