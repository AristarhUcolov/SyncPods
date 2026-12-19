import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// VERSION=1.2.3 sets the version (build.sh and CI pass it).
val appVersion = (System.getenv("VERSION") ?: "1.2.0").removePrefix("v")
val appVersionCode = appVersion.substringBefore('-').split('.')
    .map { it.toIntOrNull() ?: 0 }
    .let { (it + listOf(0, 0, 0)).take(3) }
    .let { (major, minor, patch) -> maxOf(1, major * 10000 + minor * 100 + patch) }

// Release signing, only when a keystore is given:
// SYNCPODS_KEYSTORE, SYNCPODS_KEYSTORE_PASSWORD, SYNCPODS_KEY_ALIAS, SYNCPODS_KEY_PASSWORD.
val keystore: String? = System.getenv("SYNCPODS_KEYSTORE")

android {
    namespace = "app.syncpods"
    compileSdk = 35

    defaultConfig {
        applicationId = "app.syncpods"
        minSdk = 26
        targetSdk = 35
        versionCode = appVersionCode
        versionName = appVersion
    }

    signingConfigs {
        keystore?.let { path ->
            create("release") {
                storeFile = file(path)
                storePassword = System.getenv("SYNCPODS_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("SYNCPODS_KEY_ALIAS")
                keyPassword = System.getenv("SYNCPODS_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            // R8 stays off until the release build has been tested on phones:
            // the Go core is reached through JNI, where a missing keep rule
            // would only show up as a crash at run time.
            isMinifyEnabled = false
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            if (keystore != null) signingConfig = signingConfigs.getByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    // The Go core, built with: gomobile bind ... -o android/app/libs/syncpods.aar ./mobile
    implementation(fileTree(mapOf("dir" to "libs", "include" to listOf("*.aar"))))
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.activity:activity-ktx:1.9.3")
    // Access to the hidden Classic L2CAP socket API (AirPods control channel).
    implementation("org.lsposed.hiddenapibypass:hiddenapibypass:4.3")
}
