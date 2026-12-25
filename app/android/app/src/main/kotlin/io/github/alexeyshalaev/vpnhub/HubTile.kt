package io.github.alexeyshalaev.vpnhub

import android.content.Intent
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/** The switch in the quick settings of the phone. */
class HubTile : TileService() {
    override fun onStartListening() {
        qsTile?.run {
            state = if (Vpn.state == Vpn.State.OFF) Tile.STATE_INACTIVE else Tile.STATE_ACTIVE
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                val paused = Pause.lasts(this@HubTile)
                subtitle = if (paused) Words.of(this@HubTile).getString(R.string.paused_short, Pause.time(this@HubTile)) else null
            }
            updateTile()
        }
    }

    override fun onClick() {
        when {
            Vpn.state != Vpn.State.OFF -> Vpn.stop(this)
            Vpn.ready(this) -> Vpn.start(this)
            else -> openMain()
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
