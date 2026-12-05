// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The passphrase behind the fingerprint: encrypted with an AES key of the
// Android Keystore that opens only after a strong biometric check, each time.
// A new finger or face makes the key unusable; then the kept passphrase is
// deleted and the owner types it again. Android 11 and later.

package com.vossforge.slackoff

import android.app.Activity
import android.content.Context
import android.hardware.biometrics.BiometricManager
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.annotation.RequiresApi
import kotlinx.coroutines.suspendCancellableCoroutine
import java.lang.ref.WeakReference
import java.security.GeneralSecurityException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlin.coroutines.resume

class KeystoreVault(context: Context) : Vault {
    private val app = context.applicationContext
    private val saved = app.getSharedPreferences("slackoff-vault", Context.MODE_PRIVATE)
    private var prompter: WeakReference<Activity>? = null

    /** The screen the fingerprint is asked on; the prompt needs one in front. */
    fun showOn(activity: Activity) {
        prompter = WeakReference(activity)
    }

    fun leave(activity: Activity) {
        if (prompter?.get() === activity) prompter = null
    }

    override fun biometry(): String? {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return null
        val manager = app.getSystemService(BiometricManager::class.java) ?: return null
        val can = manager.canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_STRONG)
        return if (can == BiometricManager.BIOMETRIC_SUCCESS) "fingerprint" else null
    }

    override fun holds() = saved.contains(SEALED)

    override suspend fun keep(passphrase: String): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return false
        remove()
        val cipher = try {
            Cipher.getInstance(AES_GCM).apply { init(Cipher.ENCRYPT_MODE, newKey()) }
        } catch (e: GeneralSecurityException) {
            remove()
            return false
        }
        val asked = ask(cipher, "Keep the passphrase", "Touch to keep the Slackoff passphrase on this phone.", "Not now")
        if (asked !is Asked.Yes) {
            remove()
            return false
        }
        return try {
            val sealed = asked.cipher.doFinal(passphrase.toByteArray(Charsets.UTF_8))
            saved.edit().putString(SEALED, encode(sealed)).putString(IV, encode(asked.cipher.iv)).apply()
            true
        } catch (e: GeneralSecurityException) {
            remove()
            false
        }
    }

    override suspend fun open(): VaultOpening {
        val sealed = saved.getString(SEALED, null)?.let(::decode)
        val iv = saved.getString(IV, null)?.let(::decode)
        if (sealed == null || iv == null || Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return gone()
        val cipher = try {
            val key = keyStore().getKey(ALIAS, null) as? SecretKey ?: return gone()
            Cipher.getInstance(AES_GCM).apply { init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG_BITS, iv)) }
        } catch (e: GeneralSecurityException) {
            return gone() // KeyPermanentlyInvalidatedException: a new finger or face, or biometrics turned off
        }
        return when (val asked = ask(cipher, "Unlock Slackoff", "Sign in to your own data.", "Type the passphrase")) {
            is Asked.Yes -> try {
                VaultOpening.Passphrase(String(asked.cipher.doFinal(sealed), Charsets.UTF_8))
            } catch (e: GeneralSecurityException) {
                gone()
            }
            Asked.No -> VaultOpening.Cancelled
            Asked.Failed -> gone()
        }
    }

    override fun remove() {
        saved.edit().remove(SEALED).remove(IV).apply()
        try {
            keyStore().deleteEntry(ALIAS)
        } catch (e: GeneralSecurityException) {
            // nothing to delete
        }
    }

    private fun gone(): VaultOpening {
        remove()
        return VaultOpening.Gone
    }

    private sealed interface Asked {
        class Yes(val cipher: Cipher) : Asked
        data object No : Asked
        data object Failed : Asked
    }

    /** Asks for a strong biometric check that opens [cipher]. */
    @RequiresApi(Build.VERSION_CODES.R)
    private suspend fun ask(cipher: Cipher, title: String, subtitle: String, instead: String): Asked {
        val activity = prompter?.get()?.takeUnless { it.isFinishing || it.isDestroyed } ?: return Asked.No
        return suspendCancellableCoroutine { going ->
            val signal = CancellationSignal()
            going.invokeOnCancellation { signal.cancel() }
            fun answer(asked: Asked) {
                if (going.isActive) going.resume(asked)
            }
            val prompt = BiometricPrompt.Builder(activity)
                .setTitle(title)
                .setSubtitle(subtitle)
                .setAllowedAuthenticators(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                .setNegativeButton(instead, activity.mainExecutor) { _, _ -> answer(Asked.No) }
                .build()
            prompt.authenticate(
                BiometricPrompt.CryptoObject(cipher), signal, activity.mainExecutor,
                object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                        answer(result.cryptoObject?.cipher?.let(Asked::Yes) ?: Asked.Failed)
                    }

                    // one finger that did not match is not the end: the prompt asks again by itself
                    override fun onAuthenticationError(code: Int, words: CharSequence?) {
                        answer(if (code in QUIET) Asked.No else Asked.Failed)
                    }
                },
            )
        }
    }

    @RequiresApi(Build.VERSION_CODES.R)
    private fun newKey(): SecretKey {
        val spec = KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .setUserAuthenticationRequired(true)
            .setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG) // every use asks
            .setInvalidatedByBiometricEnrollment(true)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE).apply { init(spec) }.generateKey()
    }

    private fun keyStore() = KeyStore.getInstance(KEYSTORE).apply { load(null) }

    private fun encode(bytes: ByteArray) = Base64.encodeToString(bytes, Base64.NO_WRAP)

    private fun decode(text: String): ByteArray? = try {
        Base64.decode(text, Base64.NO_WRAP)
    } catch (e: IllegalArgumentException) {
        null
    }

    private companion object {
        const val KEYSTORE = "AndroidKeyStore"
        const val ALIAS = "slackoff-passphrase"
        const val AES_GCM = "AES/GCM/NoPadding"
        const val TAG_BITS = 128
        const val SEALED = "sealed"
        const val IV = "iv"

        /** The owner closed the prompt, chose to type, or let it wait: the passphrase stays kept. */
        val QUIET = setOf(
            BiometricPrompt.BIOMETRIC_ERROR_CANCELED,
            BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED,
            BiometricPrompt.BIOMETRIC_ERROR_TIMEOUT,
        )
    }
}
