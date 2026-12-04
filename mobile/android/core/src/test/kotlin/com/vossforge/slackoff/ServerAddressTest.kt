// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package com.vossforge.slackoff

import com.vossforge.slackoff.net.ServerAddress
import com.vossforge.slackoff.net.ServerAddress.Problem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerAddressTest {
    /** An address written by its numbers, so that no private address stands in the code as text. */
    private fun ip(a: Int, b: Int, c: Int, d: Int) = "$a.$b.$c.$d"

    private fun parsed(text: String) = ServerAddress.parse(text).let { it as? ServerAddress ?: throw AssertionError("$text: $it") }

    @Test
    fun `what is typed becomes an address`() {
        val a = parsed("  100.64.0.5 ")
        assertEquals("plain http and the port of the app are assumed", "http://100.64.0.5:7878/", a.base)
        assertEquals("100.64.0.5:7878", a.shown)
        assertEquals("http://100.64.0.5:9000/", parsed("100.64.0.5:9000").base)
        assertEquals("http://localhost:7878/", parsed("HTTP://LocalHost:7878/").base)
        assertEquals("https://slackoff.example.org/", parsed("https://slackoff.example.org").base)
        assertEquals("https://example.org/slackoff/", parsed("https://example.org/slackoff?x=1#y").base)
        assertEquals("https://example.org", parsed("https://example.org").shown)
        assertEquals("what is remembered reads back as the same address", parsed("100.64.0.5"), parsed(parsed("100.64.0.5").shown))
        assertEquals(parsed("[fd12:3456::1]:9000"), parsed(parsed("[FD12:3456::1]:9000").shown))
    }

    @Test
    fun `the server is called by its own name`() {
        assertNull(parsed("127.0.0.1:7878").hostHeader)
        assertNull(parsed("localhost").hostHeader)
        assertNull(parsed("[::1]:7878").hostHeader)
        assertEquals("127.0.0.1:7878", parsed("100.64.0.5").hostHeader)
        assertEquals("127.0.0.1:9000", parsed(ip(192, 168, 1, 20) + ":9000").hostHeader)
        assertEquals("127.0.0.1:7878", parsed("desk").hostHeader)
        assertNull("over https the name is left to whatever stands in front of the server", parsed("https://slackoff.example.org").hostHeader)
    }

    @Test
    fun `plain http only goes to a private address`() {
        val private = listOf(
            "127.0.0.1", ip(10, 1, 2, 3), ip(172, 16, 0, 1), ip(172, 31, 255, 1), ip(192, 168, 0, 9), ip(169, 254, 1, 1),
            "100.64.0.1", "100.127.255.254", "[fd12:3456::1]", "[fe80::1]", "desk", "desk" + ".local", "app.localhost",
        )
        for (text in private) assertTrue(text, ServerAddress.parse(text) is ServerAddress)
        val public = listOf("example.org", "http://example.org:7878", "8.8.8.8", ip(172, 32, 0, 1), "100.128.0.1", ip(192, 169, 0, 1), "[2001:db8::1]", "1.2.3", "999.1.1.1")
        for (text in public) assertEquals(text, Problem.PlainHttpToPublic, ServerAddress.parse(text))
        assertTrue("https may go anywhere", ServerAddress.parse("https://8.8.8.8") is ServerAddress)
    }

    @Test
    fun `what is not an address`() {
        assertEquals(Problem.Empty, ServerAddress.parse("   "))
        val wrong = listOf("ftp://desk", "http://", "://", "http://name:secret@desk", "desk:port", "desk:0", "desk:70000", "[fd12::1", "fd12::1", "two words", "[not:an:address]x")
        for (text in wrong) assertEquals(text, Problem.NotAnAddress, ServerAddress.parse(text))
    }
}
