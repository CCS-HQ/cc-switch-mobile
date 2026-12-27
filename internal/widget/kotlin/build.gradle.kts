plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "ccswitch_mobile.internal.widget"
    defaultConfig {
        consumerProguardFiles("consumer-rules.pro")
    }
}

dependencies {
}
