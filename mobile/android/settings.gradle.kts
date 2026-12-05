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
