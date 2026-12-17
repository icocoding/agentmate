plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

android {
    namespace = "app.cocoding.agentmate"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "app.cocoding.agentmate"
        minSdk = 33
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }


    // An isolated signing key can be supplied for local community testing.
    val testKeystore = providers.environmentVariable("AGMA_TEST_KEYSTORE").orNull
    if (testKeystore != null) {
        signingConfigs.create("communityTest") {
            storeFile = file(testKeystore)
            storePassword = providers.environmentVariable("AGMA_TEST_KEYSTORE_PASSWORD").get()
            keyAlias = "community-test"
            keyPassword = storePassword
        }
        buildTypes.getByName("debug").signingConfig = signingConfigs.getByName("communityTest")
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
