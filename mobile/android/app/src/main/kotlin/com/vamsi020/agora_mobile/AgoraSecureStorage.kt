package com.vamsi020.agora_mobile

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Stores only the two checkpoint-approved non-content keys in a SharedPreferences file.
 * Values are AES-256-GCM envelopes encrypted by a non-exportable Android Keystore key.
 */
internal class AgoraSecureStorage(context: Context) {
    private val preferences = context.getSharedPreferences(FILE_NAME, Context.MODE_PRIVATE)

    fun read(key: String): String? = preferences.getString(requireAllowedKey(key), null)?.let(::decrypt)

    fun write(key: String, value: String) {
        requireAllowedKey(key)
        require(value.isNotEmpty()) { "Secure value must not be empty." }
        check(preferences.edit().putString(key, encrypt(value)).commit()) {
            "Secure preferences commit failed."
        }
    }

    fun delete(key: String) {
        requireAllowedKey(key)
        check(preferences.edit().remove(key).commit()) { "Secure preferences commit failed." }
    }

    private fun encrypt(value: String): String {
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val encrypted = cipher.doFinal(value.toByteArray(Charsets.UTF_8))
        val envelope = byteArrayOf(FORMAT_VERSION) + cipher.iv + encrypted
        return Base64.encodeToString(envelope, Base64.NO_WRAP)
    }

    private fun decrypt(encoded: String): String {
        val envelope = Base64.decode(encoded, Base64.NO_WRAP)
        require(envelope.size > 1 + IV_BYTES + GCM_TAG_BYTES) { "Invalid secure envelope." }
        require(envelope[0] == FORMAT_VERSION) { "Unsupported secure envelope version." }
        val iv = envelope.copyOfRange(1, 1 + IV_BYTES)
        val encrypted = envelope.copyOfRange(1 + IV_BYTES, envelope.size)
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(GCM_TAG_BITS, iv))
        return cipher.doFinal(encrypted).toString(Charsets.UTF_8)
    }

    private fun key(): SecretKey {
        val keyStore = KeyStore.getInstance(ANDROID_KEYSTORE).apply { load(null) }
        val existing = keyStore.getKey(KEY_ALIAS, null) as? SecretKey
        if (existing != null) return existing

        val purposes = KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        val spec = KeyGenParameterSpec.Builder(KEY_ALIAS, purposes)
            .setKeySize(256)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setRandomizedEncryptionRequired(true)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEYSTORE).run {
            init(spec)
            generateKey()
        }
    }

    private fun requireAllowedKey(key: String): String {
        require(key == REGION_PREFERENCE || key == PENDING_RECEIPT) { "Unknown secure key." }
        return key
    }

    companion object {
        const val FILE_NAME = "agora_secure"
        const val REGION_PREFERENCE = "region_preference"
        const val PENDING_RECEIPT = "pending_receipt"
        internal const val KEY_ALIAS = "com.vamsi020.agora.secure_storage.aes256"
        private const val ANDROID_KEYSTORE = "AndroidKeyStore"
        private const val TRANSFORMATION = "AES/GCM/NoPadding"
        private const val FORMAT_VERSION: Byte = 1
        private const val IV_BYTES = 12
        private const val GCM_TAG_BYTES = 16
        private const val GCM_TAG_BITS = GCM_TAG_BYTES * 8
    }
}
