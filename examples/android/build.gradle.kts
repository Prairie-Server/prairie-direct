// The example's Android plugin and Kotlin versions are the library's (../../android/build.gradle.kts).
// The Android plugin compiles Kotlin itself; this line picks the compiler version instead of the plugin's older default.
buildscript {
    repositories {
        google()
        mavenCentral()
    }
    dependencies {
        classpath("org.jetbrains.kotlin:kotlin-gradle-plugin:2.3.21")
    }
}

plugins {
    id("com.android.application") version "9.5.3" apply false
}
