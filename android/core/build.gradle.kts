plugins {
    alias(libs.plugins.kotlin.jvm)
    alias(libs.plugins.kotlin.serialization)
}

kotlin { compilerOptions { jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17 } }
java { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }

// Tests that start the real server and the synthetic provider of this repo. They need Go and ffmpeg and take a while, so
// "test" and "check" do not run them: ./gradlew :core:houseTest
val houseTest: SourceSet = sourceSets.create("houseTest") {
    compileClasspath += sourceSets.main.get().output
    runtimeClasspath += sourceSets.main.get().output
}
configurations[houseTest.implementationConfigurationName].extendsFrom(configurations.testImplementation.get())
configurations[houseTest.runtimeOnlyConfigurationName].extendsFrom(configurations.testRuntimeOnly.get())

tasks.register<Test>("houseTest") {
    description = "Pairs, tunes, zaps and plays a film against the real server over cmd/fakepanel."
    group = "verification"
    testClassesDirs = houseTest.output.classesDirs
    classpath = houseTest.runtimeClasspath
    systemProperty("repo", rootDir.parent)
    outputs.upToDateWhen { false } // the server may have changed, which Gradle cannot see
    testLogging { events("passed", "failed"); showStandardStreams = true }
}

dependencies {
    api(libs.okhttp)
    api(libs.serialization.json)
    api(libs.coroutines.core)
    testImplementation(libs.junit)
    testImplementation(libs.coroutines.test)
}
