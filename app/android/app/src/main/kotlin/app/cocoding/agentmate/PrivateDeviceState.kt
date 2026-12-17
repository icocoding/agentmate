package app.cocoding.agentmate

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

internal class PrivateDeviceState(context: Context) {
    private val preferences = context.getSharedPreferences("agentmate.private", Context.MODE_PRIVATE)
    private val keyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    private fun key(create: Boolean): SecretKey {
        (keyStore.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        check(create)
        val options = KeyGenParameterSpec.Builder(
            ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        ).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(options)
            generateKey()
        }
    }

    fun read(): String? {
        val value = preferences.getString("state", null) ?: return null
        val sealed = Base64.decode(value, Base64.NO_WRAP)
        require(sealed.size >= 28)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key(false), GCMParameterSpec(128, sealed, 0, 12))
        return cipher.doFinal(sealed, 12, sealed.size - 12).toString(Charsets.UTF_8)
    }

    fun write(value: String) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key(true))
        require(cipher.iv.size == 12)
        val sealed = cipher.iv + cipher.doFinal(value.toByteArray())
        check(preferences.edit().putString("state", Base64.encodeToString(sealed, Base64.NO_WRAP)).commit())
    }

    fun delete() {
        check(preferences.edit().remove("state").commit())
    }

    private companion object {
        const val ALIAS = "app.cocoding.agentmate.private-device-state-v1"
    }
}
