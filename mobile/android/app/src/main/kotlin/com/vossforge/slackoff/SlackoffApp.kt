// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The app as a whole, before any screen: the channel for notifications, and
// where a push from Firebase lands when the app was built with it.

package com.vossforge.slackoff

import android.app.Application
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class SlackoffApp : Application() {
    private val work = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onCreate() {
        super.onCreate()
        PhoneBell.channel(this)
        PushHooks.onMessage = { note -> notifications().pushed(note) }
        PushHooks.onToken = { token -> work.launch { notifications().tokenArrived(token, PhoneBell.server(this@SlackoffApp)) } }
    }

    private fun notifications() = Notifications(Saved.of(this), PhoneBell(this))
}
