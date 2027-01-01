plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

val glashVersionName = providers.environmentVariable("GLASH_VERSION").orElse("3.9.2-android").get()
val glashVersionCode = providers.environmentVariable("GLASH_VERSION_CODE").orElse("30902").get().toIntOrNull() ?: 30902

android {
    namespace = "dev.glash.android"
    compileSdk = 36

    defaultConfig {
        applicationId = "dev.glash.android"
        minSdk = 24
        targetSdk = 35
        versionCode = glashVersionCode
        versionName = glashVersionName
    }

    buildFeatures {
        buildConfig = true
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            // Sign release builds with debug key by default so `./android/build.sh` produces an immediately installable APK.
            // Override with a real release keystore via GLASH_KEYSTORE_* if publishing.
            signingConfig = signingConfigs.getByName("debug")
        }
        debug {
            applicationIdSuffix = ""
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlin {
        compilerOptions {
            jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        }
    }

    packaging {
        jniLibs {
            // REQUIRED on Android 10+ W^X: extract libglashd.so & libmihomo.so to nativeLibraryDir so they are executable.
            useLegacyPackaging = true
        }
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.appcompat:appcompat:1.7.1")
    implementation("androidx.activity:activity-ktx:1.11.0")
    implementation("com.google.android.material:material:1.13.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.10.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
}
