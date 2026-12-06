// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Slackoff on a phone: what waits for the owner, read from the Slackoff
// server on their own computer.

package com.vossforge.slackoff

import android.app.Application
import android.content.Context
import android.content.SharedPreferences
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.vossforge.slackoff.ui.Launch
import com.vossforge.slackoff.ui.Look
import com.vossforge.slackoff.ui.Root
import kotlinx.coroutines.launch

/** The app for as long as it runs: it outlives a screen that is turned or left. */
class Phone(app: Application) : AndroidViewModel(app) {
    /** The passphrase behind the fingerprint, where the owner asked for it. */
    val vault = KeystoreVault(app)
    val store = Store(Saved.of(app), viewModelScope, vault = vault, bell = PhoneBell(app))

    /** Starts what has to end even when the screen that asked for it is gone. */
    fun launch(work: suspend Store.() -> Unit) {
        viewModelScope.launch { store.work() }
    }
}

/** The address, the length of the answers and whether to keep the passphrase, in the app's own settings on the phone. */
internal class Saved(private val settings: SharedPreferences) : Remembered {
    override var address: String?
        get() = settings.getString(KEY, null)
        set(value) = settings.edit().apply { if (value == null) remove(KEY) else putString(KEY, value) }.apply()

    /** Whole answers unless the owner chose short ones; an older "fullAnswers" choice is not carried over. */
    override var fullAnswers: Boolean
        get() = !settings.getBoolean(SHORT, false)
        set(value) = settings.edit().putBoolean(SHORT, !value).remove(OLD_FULL).apply()

    override var keepPassphrase: Boolean
        get() = settings.getBoolean(KEEP, true)
        set(value) = settings.edit().putBoolean(KEEP, value).apply()

    override var notify: Boolean
        get() = settings.getBoolean(NOTIFY, false)
        set(value) = settings.edit().putBoolean(NOTIFY, value).apply()

    companion object {
        private const val KEY = "serverAddress"
        private const val SHORT = "shortAnswers"
        private const val OLD_FULL = "fullAnswers"
        private const val KEEP = "keepPassphrase"
        private const val NOTIFY = "notify"

        fun of(context: Context) = Saved(context.getSharedPreferences("slackoff", Context.MODE_PRIVATE))
    }
}

class MainActivity : ComponentActivity() {
    private val phone: Phone by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // an address and a project's view handed over at the start, as on iOS, for the pictures of the pages
        val settings = getSharedPreferences("slackoff", Context.MODE_PRIVATE).edit()
        for (key in listOf("serverAddress", "projectView")) {
            intent?.getStringExtra(key)?.takeIf { it.isNotEmpty() }?.let { settings.putString(key, it) }
        }
        settings.apply()
        val launch = Launch.of(intent)
        enableEdgeToEdge()
        setContent {
            val shown by phone.store.state.collectAsState()
            // the theme chosen in the app's settings on the server; "system" follows the phone
            val dark = when (shown.snapshot?.settings?.theme) {
                "light" -> false
                "dark" -> true
                else -> isSystemInDarkTheme()
            }
            LaunchedEffect(dark) { bars(dark) }
            Look(dark) { Root(phone, shown, launch) }
        }
    }

    /** The clock and the battery at the top stay readable on the page's colour. */
    private fun bars(dark: Boolean) {
        val style = if (dark) SystemBarStyle.dark(Color.TRANSPARENT) else SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
        enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style)
    }

    override fun onStart() {
        super.onStart()
        phone.vault.showOn(this)
        phone.launch { open() }
    }

    // the phone keeps no connection for an app that is out of sight
    override fun onStop() {
        phone.store.pause()
        phone.vault.leave(this)
        super.onStop()
    }
}
