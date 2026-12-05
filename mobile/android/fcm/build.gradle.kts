// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Pushes from Firebase Cloud Messaging, built only when the developer put
// their own project's google-services.json into app/ (settings.gradle.kts).
// The file is read here, so no Google plugin is needed: Firebase finds its
// project in the same resources the plugin would write.

import groovy.json.JsonSlurper

plugins {
    // The root build already puts the Android plugin on the classpath.
    id("com.android.library")
}

@Suppress("UNCHECKED_CAST")
val firebase: Map<String, String> = run {
    val file = rootProject.file("app/google-services.json")
    val json = JsonSlurper().parse(file) as Map<String, Any?>
    val project = json["project_info"] as Map<String, Any?>
    val clients = json["client"] as List<Map<String, Any?>>
    val app = "com.vossforge.slackoff"
    val client = clients.firstOrNull {
        val info = it["client_info"] as Map<String, Any?>
        (info["android_client_info"] as Map<String, Any?>)["package_name"] == app
    } ?: throw GradleException("app/google-services.json has no Android app $app; add it in the Firebase project and download the file again")
    val keys = client["api_key"] as List<Map<String, Any?>>
    mapOf(
        "google_app_id" to (client["client_info"] as Map<String, Any?>)["mobilesdk_app_id"].toString(),
        "gcm_defaultSenderId" to project["project_number"].toString(),
        "project_id" to project["project_id"].toString(),
        "google_api_key" to keys.first()["current_key"].toString(),
    )
}

android {
    namespace = "com.vossforge.slackoff.fcm"
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        minSdk = 26
        for ((name, value) in firebase) resValue("string", name, value)
    }

    buildFeatures {
        resValues = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(project(":core"))
    implementation(platform(libs.firebase.bom))
    implementation(libs.firebase.messaging)
}
