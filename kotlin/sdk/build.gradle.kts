plugins {
    alias(libs.plugins.kotlin.multiplatform)
    alias(libs.plugins.kotlin.serialization)
    `maven-publish`
}

group = "com.basecamp"
version = "0.40.0"

kotlin {
    jvm {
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

    sourceSets {
        commonMain.dependencies {
            api(libs.ktor.client.core)
            api(libs.kotlinx.serialization.json)
            implementation(libs.kotlinx.coroutines.core)
        }
        jvmMain.dependencies {
            implementation(libs.ktor.client.cio)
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
