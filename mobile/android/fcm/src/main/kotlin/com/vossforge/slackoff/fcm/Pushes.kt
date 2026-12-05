// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A push from the server, by way of the developer's Firebase project. It is
// a data message, so the app shows it itself, in its own channel, and a tap
// opens the thing that waits.

package com.vossforge.slackoff.fcm

import android.content.ContentProvider
import android.content.ContentValues
import android.net.Uri
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import com.vossforge.slackoff.PushHooks
import com.vossforge.slackoff.model.Note

class Pushes : FirebaseMessagingService() {
    override fun onMessageReceived(message: RemoteMessage) {
        val data = message.data
        val id = data["id"].orEmpty()
        if (id.isEmpty()) return
        PushHooks.onMessage(Note(id, data["title"] ?: Note.TITLE, data["body"].orEmpty(), data["open"] ?: "home"))
    }

    override fun onNewToken(token: String) = PushHooks.onToken(token)
}

/** Asks for the current token as the app starts; the answer arrives after the app has set its hooks. */
class FirstToken : ContentProvider() {
    override fun onCreate(): Boolean {
        try {
            FirebaseMessaging.getInstance().token.addOnSuccessListener { PushHooks.onToken(it) }
        } catch (e: IllegalStateException) {
            // Firebase did not start: the app looks for news itself
        }
        return true
    }

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?, selectionArgs: Array<out String>?, sortOrder: String?) = null
    override fun getType(uri: Uri): String? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?) = 0
    override fun update(uri: Uri, values: ContentValues?, selection: String?, selectionArgs: Array<out String>?) = 0
}
