package io.github.alexeyshalaev.vpnhub

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import core.Core
import java.io.File
import java.io.IOException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Encrypted files of the app. The key never leaves the Android Keystore, and the files are kept out of
 * backups: a copy on another phone could not be read anyway.
 *
 * `state` is written by the interface (hubs, tokens, choices), `profile-<hub id>` only by [HubApi]. The profile of a phone
 * without a hub has no file: it is made of the choices, see core/alone.go.
 */
class Store(context: Context) {
    private val dir = File(context.noBackupFilesDir, "store").apply { mkdirs() }

    /** Null only when there is no such file. A Keystore that fails for a moment must not look like "no hubs". */
    fun read(name: String): String? = synchronized(lock) {
        if (name == HubApi.file(Core.Alone)) return Core.ownProfile(read("state").orEmpty()).ifEmpty { null }
        val file = file(name)
        if (!file.exists()) return null
        val bytes = file.readBytes()
        try {
            val cipher = Cipher.getInstance(CIPHER)
            cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, bytes, 0, IV))
            String(cipher.doFinal(bytes, IV, bytes.size - IV))
        } catch (e: Exception) {
            throw IOException("cannot read $name: ${e.javaClass.simpleName}", e)
        }
    }

    fun write(name: String, text: String): Unit = synchronized(lock) {
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val part = File(dir, "$name.part")
        part.writeBytes(cipher.iv + cipher.doFinal(text.toByteArray()))
        if (!part.renameTo(file(name))) throw IOException("cannot save $name")
    }

    /** Reads and writes without anybody in between. */
    fun edit(name: String, change: (String) -> String?): Unit = synchronized(lock) {
        read(name)?.let(change)?.let { write(name, it) }
    }

    fun delete(name: String): Unit = synchronized(lock) { file(name).delete() }

    private fun file(name: String) = File(dir, name.also { require(NAME.matches(it)) })

    private fun key(): SecretKey {
        val keys = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (keys.getKey(KEY, null) as? SecretKey)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(KEY, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(spec)
            generateKey()
        }
    }

    private companion object {
        const val CIPHER = "AES/GCM/NoPadding"
        const val KEY = "store"
        const val IV = 12
        val NAME = Regex("[A-Za-z0-9-]+")
        val lock = Any()
    }
}
