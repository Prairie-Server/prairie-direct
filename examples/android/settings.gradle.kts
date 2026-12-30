pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        // The bundle comes from a Maven folder, the format scripts/build-aar.sh publishes. An app takes it from wherever
        // its team hosts it; here -PprairiedirectRepo names the folder.
        maven { url = uri(providers.gradleProperty("prairiedirectRepo").get()) }
        google()
        mavenCentral()
    }
}

rootProject.name = "example-android"

include(":app")
