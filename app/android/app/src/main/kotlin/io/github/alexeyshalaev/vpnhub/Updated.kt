package io.github.alexeyshalaev.vpnhub

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Handler
import android.os.Looper

/** Android closes the app and the VPN while it updates the app. Switches the VPN on again. */
class Updated : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        if (Vpn.wasOn(context) && VpnService.prepare(context) == null) Vpn.start(context)
        Pause.goOn(context)
        AutoUpdate.plan(context, again = true)
        HubWidget.update(context)
        val asked = AppUpdate.wasAsked(context)
        if (asked) say(context)
        // Android clears the notifications of the previous version, sometimes only after these ones have appeared
        val end = goAsync()
        Handler(Looper.getMainLooper()).postDelayed({
            if (asked) say(context)
            HubVpnService.sayAgain(context)
            end.finish()
        }, 4_000)
    }

    // the window has disappeared under the finger of the person, and Android does not let it open by itself
    private fun say(context: Context) {
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel(
                "updated", context.getString(R.string.channel_updated), NotificationManager.IMPORTANCE_HIGH,
            ),
        )
        manager.notify(
            NOTE,
            Notification.Builder(context, "updated")
                .setSmallIcon(R.drawable.ic_vpn)
                .setContentTitle(context.getString(R.string.app_name))
                .setContentText(context.getString(R.string.updated))
                .setContentIntent(HubVpnService.openApp(context))
                .setAutoCancel(true)
                .setOnlyAlertOnce(true)
                .build(),
        )
    }

    private companion object {
        const val NOTE = 3
    }
}
