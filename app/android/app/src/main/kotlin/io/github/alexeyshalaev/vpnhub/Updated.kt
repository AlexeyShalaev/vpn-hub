package io.github.alexeyshalaev.vpnhub

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.VpnService

/** Android closes the VPN while it updates the app. Switches it on again. */
class Updated : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        if (Vpn.wasOn(context) && VpnService.prepare(context) == null) Vpn.start(context)
    }
}
