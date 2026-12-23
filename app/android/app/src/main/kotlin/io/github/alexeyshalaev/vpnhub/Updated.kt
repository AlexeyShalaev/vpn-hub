package io.github.alexeyshalaev.vpnhub

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.VpnService

/** Android closes the app and the VPN while it updates the app. Switches the VPN on again. */
class Updated : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        if (Vpn.wasOn(context) && VpnService.prepare(context) == null) Vpn.start(context)
        AutoUpdate.plan(context, again = true)
        if (AppUpdate.wasAsked(context)) say(context)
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
                .build(),
        )
    }

    private companion object {
        const val NOTE = 3
    }
}
