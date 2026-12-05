// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode = RepositoriesMode.FAIL_ON_PROJECT_REPOS
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "slackoff"

// core: what the app knows and says, in plain Kotlin, tested without a phone.
// app: the screens.
include(":core", ":app")

// fcm: pushes from Firebase, built only when the developer put their own
// project's google-services.json into app/ (see mobile/README.md). Without
// it the app looks for news in the background itself.
if (file("app/google-services.json").exists()) include(":fcm")
