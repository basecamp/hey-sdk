import org.jetbrains.kotlin.gradle.plugin.mpp.KotlinNativeTarget
import org.jetbrains.kotlin.gradle.tasks.KotlinNativeCompile

plugins {
    alias(libs.plugins.kotlin.multiplatform)
    alias(libs.plugins.kotlin.serialization)
    `maven-publish`
}

group = "com.basecamp"
version = "0.42.0"

kotlin {
    jvm {
        // JDK 17 bytecode whatever JDK builds it, since 17 is what the README promises: a
        // build that includes this one from a newer daemon, as the native apps do, would
        // otherwise publish classes an Android app on 17 cannot read.
        compilerOptions {
            jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        }
        // The generated common+jvm main sources compile with every warning promoted to an
        // error, so a deprecated call or an unused parameter fails the build rather than
        // scrolling past.
        compilations.named("main") {
            compileTaskProvider.configure {
                compilerOptions {
                    allWarningsAsErrors.set(true)
                }
            }
        }
    }

    // HEY's native apps share one Kotlin core across Apple, Linux and Windows, and this client
    // is part of it. A host builds the targets it can: Linux compiles every target's klib, and
    // runs linuxX64's tests; only a Mac links and runs the Apple ones, and only Windows mingwX64's.
    iosArm64()
    iosSimulatorArm64()
    macosArm64()
    macosX64()
    // Linked as it comes, the Linux test binary names libcrypt.so.1 as needed though it takes
    // no symbol from it, and a distribution that ships only libcrypt.so.2 would not start it.
    // --as-needed keeps only the libraries a binary takes a symbol from.
    listOf(linuxX64(), linuxArm64()).forEach { linux ->
        linux.binaries.all { linkerOpts("-Wl,--as-needed") }
    }
    mingwX64()

    sourceSets {
        commonMain.dependencies {
            api(libs.ktor.client.core)
            api(libs.kotlinx.serialization.json)
            implementation(libs.kotlinx.coroutines.core)
            // The storage body's lock (StorageHop.kt). Ktor's own I/O already depends on it.
            implementation(libs.kotlinx.atomicfu)
        }
        jvmMain.dependencies {
            implementation(libs.ktor.client.cio)
        }
        nativeMain.dependencies {
            implementation(libs.kotlinx.datetime)
            implementation(libs.kotlincrypto.sha2)
            implementation(libs.kotlincrypto.md)
            implementation(libs.kotlincrypto.random)
        }
        // Each the engine its platform's own networking is: CIO speaks no TLS off the JVM.
        appleMain.dependencies {
            implementation(libs.ktor.client.darwin)
        }
        linuxMain.dependencies {
            implementation(libs.ktor.client.curl)
        }
        // Ktor's own engine stays a dependency for an app's code that asks Ktor for one; the
        // SDK's clients take its copy in winhttp/ (VENDORED.md).
        mingwMain.dependencies {
            implementation(libs.ktor.client.winhttp)
        }
        commonTest.dependencies {
            implementation(kotlin("test"))
            implementation(libs.ktor.client.mock)
            implementation(libs.kotlinx.coroutines.test)
            // The tests' locks, which a common source set takes from atomicfu, not the JVM.
            implementation(libs.kotlinx.atomicfu)
        }
        jvmTest.dependencies {
            implementation(libs.junit.jupiter)
        }
    }
}

/*
 * Kotlin/Native's platform libraries, posix, zlib and the rest, reach a native compilation in the
 * order the file system lists the distribution's folder of them: KGP 2.4.21 takes File.listFiles as
 * it comes (listLibraryFiles, SetupKotlinNativePlatformDependenciesAndStdlib.kt). A native compile
 * fingerprints its libraries as a classpath, whose order is part of its build cache key, and a file
 * system need not list a folder in any one order: ext4 hashes the names with a seed of its own. So
 * a build cache shared across machines never serves these compiles: an app that builds this
 * library from source on CI runners sharing one cache compiles every native target in every run,
 * since two runners list the same five libraries in different orders. The order reaches nothing
 * but the key: the compiler is handed a compile's libraries without the platform ones
 * (createCompilerArguments excludes originalPlatformLibraries). So the platform libraries keep
 * their place among a compilation's files and only their order among themselves is fixed, by path.
 *
 * KGP prepends them in a step of its plugin lifecycle that runs after this script's afterEvaluate,
 * so the compilation's files are replaced once every project is evaluated; replaced any earlier,
 * they would sit inside KGP's list and leave the platform libraries outside it. A native compile
 * that still meets them out of order fails (PlatformLibraryOrder): GitHub's runners list them out
 * of order, so a KGP that stops reading the compilation's files fails CI instead of missing the
 * cache unseen. A shared native source set's metadata compile, nativeMain's or linuxMain's, which
 * reads the commonized libraries, is left as it is: only a publish builds one, from no shared
 * cache. The fix belongs in KGP, whose listLibraryFiles should sort.
 */
val nativeTargets = kotlin.targets.withType<KotlinNativeTarget>()
nativeTargets.configureEach {
    compilations.configureEach {
        compileTaskProvider.configure { doFirst(PlatformLibraryOrder()) }
    }
}
gradle.projectsEvaluated {
    nativeTargets.configureEach {
        compilations.configureEach {
            val given = compileDependencyFiles
            compileDependencyFiles =
                project
                    .files(
                        given.elements.map { all ->
                            PlatformLibraryOrder.sorted(all.map { it.asFile })
                        }
                    )
                    .builtBy(given)
        }
    }
}

// A class of its own, naming nothing of this script, so the configuration cache can store the
// action a compile runs.
class PlatformLibraryOrder : Action<Task> {
    override fun execute(task: Task) {
        val libraries = (task as KotlinNativeCompile).libraries.files.toList()
        if (libraries != sorted(libraries)) {
            throw GradleException(
                "${task.path} fingerprints Kotlin/Native's platform libraries in the order the " +
                    "file system lists them, so its build cache key differs from machine to " +
                    "machine: ${libraries.filter { isPlatformLibrary(it) }.map { it.name }}. " +
                    "kotlin/sdk/build.gradle.kts sorts them in the compilation's files, which " +
                    "this KGP no longer reads."
            )
        }
    }

    companion object {
        fun sorted(files: List<File>): List<File> {
            val platform = files.filter { isPlatformLibrary(it) }.sortedBy { it.path }.iterator()
            return files.map { if (isPlatformLibrary(it)) platform.next() else it }
        }

        private fun isPlatformLibrary(file: File): Boolean =
            file.name.startsWith("org.jetbrains.kotlin.native.platform.")
    }
}

java {
    targetCompatibility = JavaVersion.VERSION_17
}

tasks.withType<Test> {
    useJUnitPlatform()
    // CI runs Gradle quietly; a failing test is still named, with what it failed on.
    testLogging {
        quiet {
            events("failed")
            exceptionFormat = org.gradle.api.tasks.testing.logging.TestExceptionFormat.FULL
        }
    }
}

// The same commit and toolchain build the same bytes, so the release workflow can tell a
// re-run that finds the version already on GitHub Packages from one that finds something
// else there: zip entry timestamps and directory order are the only things that would differ.
// The repository's MIT notice travels inside every archive, binary and sources alike, since a
// distributed copy has to carry it; the POM names the licence too, for the tools that read it.
tasks.withType<AbstractArchiveTask>().configureEach {
    isPreserveFileTimestamps = false
    isReproducibleFileOrder = true
    from(rootProject.file("../LICENSE")) {
        into("META-INF")
    }
}

// The mingwX64 klib holds Ktor's WinHttp engine compiled (src/mingwMain/.../winhttp/VENDORED.md),
// which is Apache 2.0, and that licence's section 4(a) asks a copy in object form to carry it:
// Ktor's LICENSE goes in beside the library's own. Ktor ships no NOTICE file at the copied tag.
tasks.withType<AbstractArchiveTask>().matching { it.name == "mingwX64Klib" }.configureEach {
    from(file("src/mingwMain/kotlin/com/basecamp/hey/winhttp/LICENSE")) {
        into("META-INF/ktor-winhttp")
    }
}

publishing {
    publications.withType<MavenPublication>().configureEach {
        pom {
            name.set("HEY SDK for Kotlin")
            description.set("Kotlin client for the HEY API, generated from its Smithy model")
            url.set("https://github.com/basecamp/hey-sdk")
            licenses {
                license {
                    name.set("MIT License")
                    url.set("https://opensource.org/licenses/MIT")
                }
            }
            scm {
                url.set("https://github.com/basecamp/hey-sdk")
                connection.set("scm:git:https://github.com/basecamp/hey-sdk.git")
            }
        }
    }
    repositories {
        maven {
            name = "GitHubPackages"
            url = uri("https://maven.pkg.github.com/basecamp/hey-sdk")
            credentials {
                username = System.getenv("GITHUB_USER") ?: "x-access-token"
                password = System.getenv("GITHUB_ACCESS_TOKEN") ?: ""
            }
        }
        // Every file the publication is made of, laid out as GitHub Packages will hold it. The
        // release workflow publishes here first and checks each one against the remote before
        // and after publishing, since a Maven version there is several files and a partial
        // upload is one it can neither finish nor overwrite.
        maven {
            name = "staging"
            url = (findProperty("hey.staging") as String?)?.let { uri(it) } ?: uri(layout.buildDirectory.dir("staging-repo"))
        }
    }
}
