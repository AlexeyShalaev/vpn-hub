package io.github.alexeyshalaev.vpnhub

import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/** The switch in the quick settings of the phone. */
class HubTile : TileService() {
    override fun onStartListening() {
        qsTile?.run {
            state = if (Vpn.state == Vpn.State.OFF) Tile.STATE_INACTIVE else Tile.STATE_ACTIVE
            updateTile()
        }
    }

    override fun onClick() {
        when {
            Vpn.state != Vpn.State.OFF -> Vpn.stop(this)
            // the permission or the hub is missing: only the app can ask for them
            VpnService.prepare(this) != null || runCatching { Plan.load(this) }.getOrNull() == null -> openMain()
            else -> Vpn.start(this)
        }
    }

    @Suppress("DEPRECATION", "StartActivityAndCollapseDeprecated")
    private fun openMain() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(HubVpnService.openApp(this))
        } else {
            startActivityAndCollapse(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }
    }
}
