// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Notifications on this phone: the channel they come in, the look every
// quarter of an hour where the server sends no push, and what is kept for
// them in the app's own settings (the key the server knows the phone by, the
// push token, and the ids already told; never a title).

package com.vossforge.slackoff

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.vossforge.slackoff.model.Note
import com.vossforge.slackoff.net.Server
import com.vossforge.slackoff.net.ServerAddress
import java.util.concurrent.TimeUnit

class PhoneBell(context: Context) : Bell {
    private val app = context.applicationContext
    private val kept = app.getSharedPreferences("notifications", Context.MODE_PRIVATE)

    override fun allowed() = NotificationManagerCompat.from(app).areNotificationsEnabled()

    override fun ring(note: Note) {
        if (!allowed()) return
        // a tap starts the app anew on the page of the thing that waits
        val open = Intent(app, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK
            for ((name, value) in note.opening) putExtra(name, value)
        }
        val tap = PendingIntent.getActivity(app, note.id.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val shown = NotificationCompat.Builder(app, CHANNEL)
            .setSmallIcon(R.drawable.ic_note)
            .setContentTitle(note.title)
            .setContentText(note.body)
            .setContentIntent(tap)
            .setAutoCancel(true)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .build()
        try {
            NotificationManagerCompat.from(app).notify(note.id, 0, shown)
        } catch (e: SecurityException) {
            // the permission was taken back a moment ago
        }
    }

    override fun lookEvery(on: Boolean) {
        val work = WorkManager.getInstance(app)
        if (!on) {
            work.cancelUniqueWork(LOOK)
            return
        }
        val every = PeriodicWorkRequestBuilder<Look>(15, TimeUnit.MINUTES)
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
            .build()
        work.enqueueUniquePeriodicWork(LOOK, ExistingPeriodicWorkPolicy.KEEP, every)
    }

    override var key: String?
        get() = kept.getString("key", null)
        set(value) = kept.edit().apply { if (value == null) remove("key") else putString("key", value) }.apply()

    override var token: String?
        get() = kept.getString("token", null)
        set(value) = kept.edit().apply { if (value == null) remove("token") else putString("token", value) }.apply()

    override var seen: Set<String>?
        get() = kept.getStringSet("seen", null)?.toSet()
        set(value) = kept.edit().apply { if (value == null) remove("seen") else putStringSet("seen", value) }.apply()

    /** The look in the background: asks the server what waits and rings for what is new. */
    class Look(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
        override suspend fun doWork(): Result {
            val notifications = Notifications(Saved.of(applicationContext), PhoneBell(applicationContext))
            val backend = server(applicationContext) ?: return Result.success()
            if (!notifications.look(backend)) PhoneBell(applicationContext).lookEvery(false)
            return Result.success()
        }
    }

    companion object {
        const val CHANNEL = "attention"
        private const val LOOK = "attention"

        /** The channel notifications come in; the owner can quiet it in the phone's settings. */
        fun channel(context: Context) {
            val channel = NotificationChannel(CHANNEL, "Something new waits", NotificationManager.IMPORTANCE_DEFAULT).apply {
                description = "A question, a plan, a review or another thing that waits for you. Only its kind is shown."
            }
            context.getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
        }

        /** The server this phone reads, outside the screens; it knows the phone by its key, not by a login. */
        fun server(context: Context): Server? =
            (Saved.of(context).address?.let { ServerAddress.parse(it) } as? ServerAddress)?.let { Server(it) }
    }
}
