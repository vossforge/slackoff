// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Which screen there is to show, and the small ones: where the owner's
// Slackoff is, and the two that stand in for Home when it cannot be shown,
// the login and nothing at all.

package com.vossforge.slackoff.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.vossforge.slackoff.Phone
import com.vossforge.slackoff.Shown

/** Which screen there is to show: the address, the login, Home, or that nothing can be read. */
@Composable
fun Root(phone: Phone, shown: Shown, launch: Launch = Launch()) {
    // the page stays clear of the clock at the top, the bar at the bottom and the keyboard
    Box(Modifier.fillMaxSize().background(palette.paper).windowInsetsPadding(WindowInsets.safeDrawing)) {
        when {
            shown.address == null -> ConnectScreen(phone)
            !shown.loaded -> Opening()
            shown.needsLogin -> SignInScreen(phone, shown)
            shown.snapshot == null -> NothingScreen(phone, shown)
            else -> MainScreen(phone, shown, launch)
        }
    }
}

@Composable
private fun Opening() {
    Column(Modifier.fillMaxSize(), Arrangement.spacedBy(12.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        CircularProgressIndicator(color = palette.soft)
        Text("Opening…", style = Type.body, color = palette.soft)
    }
}

/** A short page under the name of the app. */
@Composable
private fun Page(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Column(Modifier.widthIn(max = 520.dp).padding(horizontal = 20.dp, vertical = 28.dp), Arrangement.spacedBy(14.dp)) {
            Brand(Modifier.padding(bottom = 18.dp))
            content()
        }
    }
}

@Composable
private fun Heading(text: String) {
    Text(text, Modifier.semantics { heading() }, style = Type.heading)
}

@Composable
private fun ConnectScreen(phone: Phone) {
    val typed = rememberTextFieldState()
    var problem by rememberSaveable { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val connect = {
        if (!busy) {
            busy = true
            phone.launch {
                problem = connect(typed.text.toString())
                busy = false
            }
        }
    }
    Page {
        Heading("Where is your Slackoff?")
        Text("Type the address of the computer it runs on, as this phone reaches it over your own private network.", style = Type.body)
        Field(typed, hint = "100.64.0.5:7878", label = "The server's address", keyboard = KeyboardType.Uri, onGo = connect)
        problem?.let { Text(it, style = Type.body, color = palette.warn) }
        PrimaryButton(if (busy) "One moment…" else "Connect", enabled = !busy, onClick = connect)
        Text("Slackoff has no cloud and no account. The app talks to this address and to nothing else.", style = Type.small, color = palette.soft)
    }
}

@Composable
private fun SignInScreen(phone: Phone, shown: Shown) {
    // not kept when the screen is turned or the app is put away: the phone does not keep the passphrase
    val passphrase = remember { TextFieldState() }
    var problem by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val signIn = {
        if (!busy && passphrase.text.isNotEmpty()) {
            busy = true
            val typed = passphrase.text.toString()
            passphrase.clearText()
            phone.launch {
                problem = signIn(typed)
                busy = false
            }
        }
    }
    Page {
        Heading("Sign in")
        if (shown.session?.passphraseSet == false) {
            Text("Your own data has no passphrase yet. Choose one on the computer first, in the app's own page.", style = Type.body)
        } else {
            Text("Your own data is behind your passphrase.", style = Type.body)
            shown.unlockWith?.let { way ->
                PrimaryButton(if (busy) "One moment…" else "Unlock with $way", enabled = !busy) {
                    busy = true
                    phone.launch {
                        problem = unlock()
                        busy = false
                    }
                }
                Text("Or type the passphrase:", Modifier.padding(top = 6.dp), style = Type.small, color = palette.soft)
            }
            Field(passphrase, hint = "Passphrase", label = "Passphrase", keyboard = KeyboardType.Password, secret = true, onGo = signIn)
            shown.keepWith?.let { KeepSwitch(phone, it, shown.keepPassphrase) }
            problem?.let { Text(it, style = Type.body, color = palette.warn) }
            if (shown.unlockWith == null) {
                PrimaryButton(if (busy) "One moment…" else "Sign in", enabled = !busy && passphrase.text.isNotEmpty(), onClick = signIn)
            } else {
                PlainButton("Sign in", enabled = !busy && passphrase.text.isNotEmpty(), onClick = signIn)
            }
            val way = shown.unlockWith ?: shown.keepWith?.takeIf { shown.keepPassphrase }
            Text(
                if (way == null) {
                    "The phone does not keep the passphrase. Forgot it? Run the app once with -reset-login on the computer, then choose a new one."
                } else {
                    "The passphrase is kept on this phone only, behind your $way; Sign out deletes it. Forgot it? Run the app once with -reset-login on the computer, then choose a new one."
                },
                style = Type.small, color = palette.soft,
            )
        }
        ServerLine(phone, shown)
    }
}

/** The server never answered and the phone has nothing to show from before. */
@Composable
private fun NothingScreen(phone: Phone, shown: Shown) {
    var busy by remember { mutableStateOf(false) }
    Page {
        Banner("The server cannot be reached and nothing was saved on this device yet.")
        Text("Nothing to show.", style = Type.body, color = palette.soft)
        PrimaryButton(if (busy) "One moment…" else "Try again", enabled = !busy) {
            busy = true
            phone.launch {
                open()
                busy = false
            }
        }
        ServerLine(phone, shown)
    }
}

/** The owner's answer to keeping a typed passphrase behind [way], asked where it is typed. */
@Composable
fun KeepSwitch(phone: Phone, way: String, on: Boolean) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text("Unlock with $way next time", Modifier.weight(1f), style = Type.body)
        Spacer(Modifier.width(12.dp))
        Switch(
            on, { phone.store.keepPassphrase(it) },
            Modifier.semantics { contentDescription = "Unlock with $way next time" },
            colors = switchColours(),
        )
    }
}

/** Which server this phone reads, and the way to another one. */
@Composable
fun ServerLine(phone: Phone, shown: Shown) {
    Column(Modifier.padding(top = 10.dp), Arrangement.spacedBy(8.dp)) {
        Text("This phone reads ${shown.address?.shown.orEmpty()}.", style = Type.small, color = palette.soft)
        PlainButton("Change the address") { phone.store.forget() }
    }
}
