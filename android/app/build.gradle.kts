import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Not in git. Without this key, an update cannot replace the installed app and its tasks.
val signing = Properties().apply {
    rootProject.file("keystore.properties").takeIf { it.exists() }?.inputStream()?.use { load(it) }
}

android {
    namespace = "com.anamelyilma.proa"
    compileSdk = 34

    defaultConfig {
        applicationId = "com.anamelyilma.proa"
        minSdk = 26
        targetSdk = 34
        versionCode = 8
        versionName = "0.7.0"
        manifestPlaceholders["label"] = "ProA"
        testInstrumentationRunner = "com.anamelyilma.proa.DbCheck"
    }
    signingConfigs {
        if (!signing.isEmpty) create("release") {
            storeFile = rootProject.file(signing.getProperty("file"))
            storePassword = signing.getProperty("password")
            keyAlias = signing.getProperty("alias")
            keyPassword = signing.getProperty("password")
        }
    }
    buildTypes {
        // A separate app, so that testing never touches the real tasks
        debug { applicationIdSuffix = ".debug" }
        release {
            // gradle -Pcopy: the same app beside the real one, for testing
            if (project.hasProperty("copy")) {
                applicationIdSuffix = ".copy"
                manifestPlaceholders["label"] = "ProA TEST"
            }
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
            signingConfig = signingConfigs.findByName("release")
        }
    }
    buildFeatures { compose = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
}

dependencies {
    implementation(platform("androidx.compose:compose-bom:2024.09.03"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.9.3")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
