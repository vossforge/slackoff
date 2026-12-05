// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff

import com.vossforge.slackoff.model.Action
import com.vossforge.slackoff.net.SessionInfo
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Stands in for the Keystore and the fingerprint: what is kept, and what the owner does at the prompt. */
class PretendVault : Vault {
    var way: String? = "fingerprint"
    var kept: String? = null

    /** What the owner does when asked to touch: null lets the kept passphrase out. */
    var owner: VaultOpening? = null
    var asked = 0

    override fun biometry() = way
    override fun holds() = kept != null

    override suspend fun keep(passphrase: String): Boolean {
        if (way == null) return false
        kept = passphrase
        return true
    }

    override suspend fun open(): VaultOpening {
        asked++
        owner?.let {
            if (it == VaultOpening.Gone) kept = null
            return it
        }
        val text = kept
        if (text == null || way == null) {
            kept = null
            return VaultOpening.Gone
        }
        return VaultOpening.Passphrase(text)
    }

    override fun remove() {
        kept = null
    }
}

private class Choices(override var address: String? = null, override var keepPassphrase: Boolean = true) : Remembered

@OptIn(ExperimentalCoroutinesApi::class)
class VaultTest {
    private val phrase = "correct horse battery staple"
    private val remembered = Choices()
    private val server = PretendServer().apply {
        asksForLogin()
        passphrase = phrase
    }
    private val vault = PretendVault()

    private fun TestScope.store() = Store(remembered, backgroundScope, { Fixture.now }, vault) { server }

    private val Store.shown get() = state.value

    /** A store that signed in once by typing and was started again, as after the app was closed. */
    private suspend fun TestScope.restarted(): Store {
        val first = store()
        first.connect("127.0.0.1")
        first.signIn(phrase)
        first.pause()
        server.asksForLogin()
        return store().also { it.open() }
    }

    @Test
    fun `a typed passphrase the server took is kept behind the fingerprint`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        assertEquals("the sign-in offers to keep it", "fingerprint", store.shown.keepWith)
        assertNull(store.shown.unlockWith)

        store.signIn("a guess")
        assertNull("a passphrase the server refused is not kept", vault.kept)

        assertNull(store.signIn(phrase))
        assertEquals(phrase, vault.kept)
        assertEquals("fingerprint", store.shown.unlockWith)
        assertNull("nothing more to offer", store.shown.keepWith)
        store.pause()
    }

    @Test
    fun `nothing is kept when the owner said no`() = runTest {
        val store = store()
        store.connect("127.0.0.1")
        store.keepPassphrase(false)
        store.signIn(phrase)
        assertNull(vault.kept)
        assertEquals("fingerprint", store.shown.keepWith)
        assertFalse("the answer is remembered", remembered.keepPassphrase)
        assertFalse(Store(remembered, backgroundScope, vault = vault) { server }.shown.keepPassphrase)
        store.pause()
    }

    @Test
    fun `nothing is offered without biometrics`() = runTest {
        vault.way = null
        val store = store()
        store.connect("127.0.0.1")
        assertNull(store.shown.keepWith)
        store.signIn(phrase)
        assertNull(vault.kept)
        assertNull(store.shown.unlockWith)
        store.pause()
    }

    @Test
    fun `the next time the fingerprint unlocks it`() = runTest {
        val store = restarted()
        assertTrue(store.shown.needsLogin)
        assertEquals("fingerprint", store.shown.unlockWith)
        assertNull(store.unlock())
        assertEquals(1, vault.asked)
        assertFalse(store.shown.needsLogin)
        assertEquals(true, store.shown.snapshot?.isOwn)
        store.pause()
    }

    @Test
    fun `choosing to type keeps the passphrase`() = runTest {
        val store = restarted()
        vault.owner = VaultOpening.Cancelled
        assertNull("typing is the way on; nothing went wrong", store.unlock())
        assertTrue(store.shown.needsLogin)
        assertEquals(phrase, vault.kept)
        assertEquals("fingerprint", store.shown.unlockWith)
    }

    @Test
    fun `changed biometrics delete it and typing is asked`() = runTest {
        val store = restarted()
        vault.owner = VaultOpening.Gone
        assertEquals(
            "The fingerprint could not unlock the passphrase, so the phone no longer keeps it. Type it, please.",
            store.unlock(),
        )
        assertTrue(store.shown.needsLogin)
        assertNull(vault.kept)
        assertNull(store.shown.unlockWith)
        assertEquals("typing it offers to keep it again", "fingerprint", store.shown.keepWith)
    }

    @Test
    fun `biometrics turned off delete it`() = runTest {
        val store = restarted()
        vault.way = null
        store.open() // the app comes back to the front
        assertNull(vault.kept)
        assertNull(store.shown.unlockWith)
        assertNull(store.shown.keepWith)
    }

    @Test
    fun `a passphrase changed on the computer is deleted`() = runTest {
        val store = restarted()
        server.passphrase = "a new one"
        assertEquals(
            "The kept passphrase is not taken any more, so the phone no longer keeps it. Type it, please.",
            store.unlock(),
        )
        assertNull(vault.kept)
        assertTrue(store.shown.needsLogin)
    }

    @Test
    fun `signing out and forgetting delete it`() = runTest {
        var store = restarted()
        store.unlock()
        store.signOut()
        assertNull(vault.kept)
        assertNull(store.shown.unlockWith)
        store.pause()

        store = restarted()
        assertNotNull(vault.kept)
        store.forget()
        assertNull(vault.kept)

        store = restarted()
        store.forgetPassphrase()
        assertNull(vault.kept)
        assertNull(store.shown.unlockWith)
        assertEquals("The phone no longer keeps the passphrase", store.shown.notice?.text)
    }

    @Test
    fun `switching to ones own data unlocks with the fingerprint`() = runTest {
        server.sessionAnswer = Result.success(SessionInfo())
        server.snapshotAnswer = Result.success(Fixture.snapshot)
        vault.kept = phrase
        val store = store()
        store.connect("127.0.0.1")
        assertNull("a passphrase kept for another server is deleted when an address is typed", vault.kept)
        vault.kept = phrase
        store.open()
        assertEquals("fingerprint", store.shown.unlockWith)
        assertNull(store.switchData("real", unlocking = true))
        assertEquals(listOf(Action("mode.set", mode = "real")), server.acted)
        assertEquals(true, store.shown.snapshot?.isOwn)
        store.pause()
    }

    @Test
    fun `the kept passphrase never shows in words`() {
        assertEquals("Passphrase(…)", VaultOpening.Passphrase(phrase).toString())
    }
}
