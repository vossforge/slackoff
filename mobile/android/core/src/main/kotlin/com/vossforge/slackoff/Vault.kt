// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The passphrase, kept on this phone behind the fingerprint when the owner
// asks for it, so that the next sign-in is a touch instead of typing. The
// app keeps it encrypted with a key of the Android Keystore that opens only
// after a strong biometric check (KeystoreVault in the app); a new finger,
// biometrics turned off or a failed check make it unreadable, and then it is
// deleted.

package com.vossforge.slackoff

/** What came of asking for the kept passphrase. */
sealed interface VaultOpening {
    class Passphrase(val text: String) : VaultOpening {
        override fun toString() = "Passphrase(…)" // never in a log
    }

    /** The owner said no, or chose to type: the passphrase stays kept. */
    data object Cancelled : VaultOpening

    /** It cannot be read any more (biometrics changed, turned off or failed); it was deleted. */
    data object Gone : VaultOpening
}

/** Where the passphrase is kept behind biometrics. The store asks only this, so tests can stand in for it. */
interface Vault {
    /** How this phone checks the owner, in words ("fingerprint"); null when it cannot now. */
    fun biometry(): String?

    /** A passphrase is kept. Asks nothing of the owner. */
    fun holds(): Boolean

    /** Keeps the passphrase in place of any kept before; the owner may be asked to touch. Says whether it is kept now. */
    suspend fun keep(passphrase: String): Boolean

    /** Asks the owner to touch, then gives back the passphrase. */
    suspend fun open(): VaultOpening

    fun remove()
}

/** For a phone, or a test, that keeps nothing. */
object NoVault : Vault {
    override fun biometry(): String? = null
    override fun holds() = false
    override suspend fun keep(passphrase: String) = false
    override suspend fun open(): VaultOpening = VaultOpening.Gone
    override fun remove() {}
}
