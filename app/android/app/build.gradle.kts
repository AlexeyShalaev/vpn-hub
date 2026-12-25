import java.util.Base64
import java.util.Properties

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

// The signing key lives outside the repository. Android updates an app only when the key is the same.
val signing = Properties().apply {
    rootProject.file("key.properties").takeIf { it.exists() }?.inputStream()?.use(::load)
}

// a trial has its own values
val defined = (findProperty("dart-defines") as String?).orEmpty().split(",").filter { it.isNotEmpty() }
    .map { String(Base64.getDecoder().decode(it)).split("=", limit = 2) }.associate { it[0] to it.getOrElse(1) { "" } }

// where new versions are, the same as in lib/update.dart
val updates = defined["FILES"] ?: "https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest"

android {
    namespace = "io.github.alexeyshalaev.vpnhub"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "io.github.alexeyshalaev.vpnhub"
        minSdk = 26 // the core is built for it, see tool/build_core.sh
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
        buildConfigField("String", "FILES", "\"$updates\"")
        buildConfigField("long", "PAUSE", "${defined["PAUSE"] ?: "0"}L") // seconds instead of what the person asked for
    }

    buildFeatures {
        buildConfig = true
    }

    signingConfigs {
        if (signing.isNotEmpty()) {
            create("release") {
                storeFile = file(signing.getProperty("storeFile"))
                storePassword = signing.getProperty("storePassword")
                keyAlias = signing.getProperty("keyAlias")
                keyPassword = signing.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.getByName(if (signing.isEmpty()) "debug" else "release")
        }
    }

    // compressed inside the APK: people download it by hand, and the core is large
    packaging {
        jniLibs {
            useLegacyPackaging = true
            // the core is built for phones with ARM, so libraries of plugins for other processors are useless
            excludes += "lib/x86/**"
            // an emulator on a PC, see .github/workflows/app-android.yml
            if (findProperty("target-platform") != "android-x64") excludes += "lib/x86_64/**"
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

dependencies {
    implementation(files("../../build/core.aar"))
}
