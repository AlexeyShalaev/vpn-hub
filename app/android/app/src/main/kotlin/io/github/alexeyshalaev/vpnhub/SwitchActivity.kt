package io.github.alexeyshalaev.vpnhub

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.widget.Toast

/**
 * A long press on the icon switches the VPN. It has no window and is not exported: Android starts a shortcut in the
 * name of this app, and another app cannot do the same.
 */
class SwitchActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        when {
            Vpn.state != Vpn.State.OFF -> {
                Vpn.stop(this)
                say(R.string.turning_off)
            }
            Vpn.ready(this) -> {
                Vpn.start(this)
                say(R.string.turning_on)
            }
            else -> startActivity(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        }
        finish()
    }

    private fun say(text: Int) =
        Toast.makeText(applicationContext, Words.of(this).getString(text), Toast.LENGTH_SHORT).show()
}
