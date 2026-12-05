// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The address the owner types, and the two rules that keep it safe.
//
// 1. Plain http only goes to an address of a private network or of the phone
//    itself: there the owner's own network (a VPN, an SSH tunnel) does the
//    encrypting. Any other address has to be https.
// 2. The server answers only to its own name, 127.0.0.1. It is reached
//    through a port the owner forwarded on their computer, so over plain http
//    the app calls it by that name whatever address was typed.

package com.vossforge.slackoff.net

/** What typing an address gives: the address, or what is wrong with it. */
sealed interface Typed

/**
 * @property base where requests go, ending in a slash.
 * @property hostHeader the name the server is called by, when it is not the one in the address.
 */
data class ServerAddress(val base: String, val hostHeader: String?) : Typed {
    enum class Problem(val words: String) : Typed {
        Empty("Type the address first."),
        NotAnAddress("This is not an address the app can use. It looks like 100.64.0.5:7878."),
        PlainHttpToPublic("Plain http is only for an address in your own private network. For any other address use https."),
    }

    /** The address as the owner reads it: without the scheme when it is plain http. */
    val shown get() = base.removeSuffix("/").removePrefix("http://")

    /** Where a host name or address points, as far as its text says. */
    internal enum class Host { ThisDevice, PrivateNetwork, Elsewhere }

    companion object {
        const val DEFAULT_PORT = 7878

        /** Reads scheme://host:port/path by hand, so that both phone apps take and refuse the same texts. */
        fun parse(typed: String): Typed {
            val text = typed.trim()
            if (text.isEmpty()) return Problem.Empty
            val scheme = if ("://" in text) text.substringBefore("://").lowercase() else "http"
            val rest = text.substringAfter("://")
            val authority = rest.takeWhile { it !in "/?#" }
            val path = rest.drop(authority.length).takeWhile { it !in "?#" }
            val bracketed = authority.startsWith("[") // an address of the newer kind
            val host = (if (bracketed) authority.drop(1).substringBefore("]") else authority.substringBefore(":")).lowercase()
            val after = if (bracketed) authority.substringAfter("]", "?") else authority.drop(host.length)
            val port = if (after.isEmpty()) null else port(after) ?: return Problem.NotAnAddress
            val known = if (bracketed) "0123456789abcdef:" else NAME
            // a sign-in never travels in an address: "@" is no part of a name
            if ((scheme != "http" && scheme != "https") || host.isEmpty() || !host.all { it in known } || !path.all { it in PATH }) {
                return Problem.NotAnAddress
            }

            val kind = if (bracketed) kind6(groups(host) ?: return Problem.NotAnAddress) else kind(host)
            if (scheme == "http" && kind == Host.Elsewhere) return Problem.PlainHttpToPublic
            val asked = port ?: if (scheme == "http") DEFAULT_PORT else null
            return ServerAddress(
                base = "$scheme://" + (if (bracketed) "[$host]" else host) + (asked?.let { ":$it" } ?: "") + path.removeSuffix("/") + "/",
                hostHeader = if (scheme == "http" && kind != Host.ThisDevice) "127.0.0.1:$asked" else null,
            )
        }

        private const val NAME = "abcdefghijklmnopqrstuvwxyz0123456789.-"
        private const val PATH = "ABCDEFGHIJKLMNOPQRSTUVWXYZ" + NAME + "_~%/"

        /** The number in ":7878", or null when it is not a port. */
        private fun port(text: String): Int? =
            text.removePrefix(":").takeIf { text.startsWith(":") && it.length in 1..5 && it.all { c -> c in '0'..'9' } }?.toInt()?.takeIf { it in 1..65535 }

        internal fun kind(host: String): Host {
            if (host == "localhost" || host.endsWith(".localhost")) return Host.ThisDevice
            ipv4(host)?.let { return kind(it) }
            // a name without a dot, or one announced on the local network, never leaves it
            return if ("." !in host || host.endsWith(".local")) Host.PrivateNetwork else Host.Elsewhere
        }

        private fun ipv4(host: String): List<Int>? {
            val numbers = host.split(".").mapNotNull { part -> part.takeIf { it.length in 1..3 && it.all { c -> c in '0'..'9' } }?.toInt()?.takeIf { it <= 255 } }
            return numbers.takeIf { it.size == 4 && host.count { it == '.' } == 3 }
        }

        private fun kind(a: List<Int>): Host = when {
            a[0] == 127 -> Host.ThisDevice
            a[0] == 10 || (a[0] == 192 && a[1] == 168) || (a[0] == 169 && a[1] == 254) -> Host.PrivateNetwork
            a[0] == 172 && a[1] in 16..31 -> Host.PrivateNetwork
            a[0] == 100 && a[1] in 64..127 -> Host.PrivateNetwork // the shared range private networks hand out
            else -> Host.Elsewhere
        }

        /** The eight numbers of an address of the newer kind, or null when the text is not one. Read by hand: nothing is looked up. */
        private fun groups(text: String): List<Int>? {
            fun half(part: String): List<Int>? = if (part.isEmpty()) emptyList() else part.split(":").map { it.takeIf { g -> g.length in 1..4 }?.toIntOrNull(16) ?: return null }
            val halves = text.split("::")
            val head = half(halves[0]) ?: return null
            if (halves.size == 1) return head.takeIf { it.size == 8 }
            val tail = half(halves[1]) ?: return null
            val missing = 8 - head.size - tail.size
            return if (halves.size > 2 || missing < 1) null else head + List(missing) { 0 } + tail
        }

        private fun kind6(a: List<Int>): Host = when {
            a == listOf(0, 0, 0, 0, 0, 0, 0, 1) -> Host.ThisDevice
            a[0] and 0xfe00 == 0xfc00 -> Host.PrivateNetwork // unique local
            a[0] and 0xffc0 == 0xfe80 -> Host.PrivateNetwork // link-local
            else -> Host.Elsewhere
        }
    }
}
