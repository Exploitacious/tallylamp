import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

/**
 * The key a release is signed with. It is never in the repo: a file somewhere else says where it is (TALLYLAMP_KEYSTORE_PROPERTIES, or tallylampKeystore in
 * ~/.gradle/gradle.properties), with storeFile, storePassword, keyAlias and keyPassword; or the four are in the environment, as TALLYLAMP_KEY_STORE_FILE and so on.
 * With neither the release is built all the same, and is not signed.
 */
val releaseKey: Map<String, String>? = run {
    val names = listOf("storeFile", "storePassword", "keyAlias", "keyPassword")
    val file = providers.environmentVariable("TALLYLAMP_KEYSTORE_PROPERTIES").orElse(providers.gradleProperty("tallylampKeystore")).orNull
    val found = if (file != null) {
        val text = providers.fileContents(layout.file(providers.provider { File(file) })).asText.orNull ?: error("$file, which should say what a release is signed with, is not there")
        val read = Properties().apply { load(text.reader()) }
        names.associateWith { read.getProperty(it).orEmpty() }
    } else {
        names.associateWith { providers.environmentVariable("TALLYLAMP_KEY_" + it.replace(Regex("([A-Z])"), "_$1").uppercase()).getOrElse("") }
    }
    when {
        found.values.all { it.isEmpty() } -> null
        found.values.any { it.isEmpty() } -> error("a release cannot be signed: ${found.filterValues { it.isEmpty() }.keys} not given")
        else -> found
    }
}

android {
    namespace = "tallylamp.tv"
    compileSdk { version = release(37) { minorApiLevel = 1 } }

    defaultConfig {
        applicationId = "io.github.exploitacious.tallylamp"
        minSdk = 26
        targetSdk = 36
        // A house offers an update by this number (internal/apk): it rises with every build that is given out.
        // -PversionCode=2 makes one that is newer, to try an update with.
        versionCode = providers.gradleProperty("versionCode").map { it.toInt() }.getOrElse(1)
        versionName = "0.1.0"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    // "-Ptests=probe" runs the device tests against the small, fast build that goes to a real box.
    testBuildType = providers.gradleProperty("tests").getOrElse("debug")

    signingConfigs {
        if (releaseKey != null) create("release") {
            storeFile = File(releaseKey.getValue("storeFile"))
            storePassword = releaseKey.getValue("storePassword")
            keyAlias = releaseKey.getValue("keyAlias")
            keyPassword = releaseKey.getValue("keyPassword")
            enableV3Signing = true // so that the key can be changed one day without everybody installing anew
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
        // The probe for a real box: what debug has, built the way the release is, because a debug build
        // draws several times slower and its frame times would say nothing. It lies beside the app under a name of its own.
        create("probe") {
            initWith(getByName("release"))
            applicationIdSuffix = ".probe"
            signingConfig = signingConfigs.getByName("debug")
            matchingFallbacks += "release"
            proguardFile("proguard-probe.pro")
            testProguardFile("proguard-probe.pro")
        }
    }

    sourceSets.getByName("probe") {
        kotlin.directories += "src/debug/kotlin"
        res.directories += "src/debug/res"
        manifest.srcFile("src/debug/AndroidManifest.xml")
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    // The log is Android's, and says nothing in a test that runs without one.
    testOptions { unitTests.isReturnDefaultValues = true }

    buildFeatures {
        compose = true
        buildConfig = true
    }
}

dependencies {
    implementation(project(":core"))
    implementation(project(":player"))
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.foundation)
    implementation(libs.activity.compose)
    implementation(libs.lifecycle.compose)
    implementation(libs.core.ktx)
    implementation(libs.coil.compose)
    implementation(libs.coil.okhttp)
    testImplementation(libs.junit)
    testImplementation(libs.coroutines.test)
    androidTestImplementation(libs.test.runner)
    androidTestImplementation(libs.junit)
}

/** The licenses the app shows in full: those that are written down here (assets/licenses), and with them the project's own and what the house is made with, which stand at the top of the repo. */
abstract class TakesAlong : DefaultTask() {
    @get:InputFiles abstract val from: ConfigurableFileCollection
    @get:OutputDirectory abstract val into: DirectoryProperty

    @TaskAction
    fun copy() {
        val to = into.get().asFile.resolve("licenses").apply { deleteRecursively(); mkdirs() }
        for (f in from) f.copyTo(to.resolve(if (f.name == "LICENSE") "LICENSE.txt" else f.name))
    }
}

val notices = tasks.register<TakesAlong>("notices") { from.from(rootDir.resolveSibling("LICENSE"), rootDir.resolveSibling("THIRD_PARTY_NOTICES.md")) }

androidComponents { onVariants { v -> v.sources.assets?.addGeneratedSourceDirectory(notices, TakesAlong::into) } }

/** Every package that is packed into the app has a line in used.tsv that says whose it is and under which license. One that is new has to be looked at. */
val checkLicenses = tasks.register("checkLicenses") {
    val packed = configurations.named("releaseRuntimeClasspath").flatMap { it.incoming.resolutionResult.rootComponent }.map { root ->
        val all = sortedSetOf<String>()
        fun walk(c: org.gradle.api.artifacts.result.ResolvedComponentResult) {
            val id = c.id
            if (id is org.gradle.api.artifacts.component.ModuleComponentIdentifier && !all.add("${id.group}:${id.module}")) return
            c.dependencies.filterIsInstance<org.gradle.api.artifacts.result.ResolvedDependencyResult>().forEach { walk(it.selected) }
        }
        walk(root)
        all.toList()
    }
    val used = layout.projectDirectory.file("src/main/assets/licenses/used.tsv")
    inputs.file(used)
    inputs.property("packed", packed)
    doLast {
        val known = used.asFile.readLines().filter { it.isNotBlank() && !it.startsWith("#") }.map { it.split('\t')[4] }
        val new = packed.get().filter { p -> known.none { p.startsWith(it) } }
        check(new.isEmpty()) { "no license is written down for ${new.joinToString()}: add a line to ${used.asFile.name}" }
    }
}
tasks.withType<Test>().configureEach { dependsOn(checkLicenses) }
