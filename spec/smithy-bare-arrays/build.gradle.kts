plugins {
    java
    `maven-publish`
}

group = "com.basecamp"
version = "1.3.0"

java {
    sourceCompatibility = JavaVersion.VERSION_11
    targetCompatibility = JavaVersion.VERSION_11
}

repositories {
    mavenCentral()
}

dependencies {
    implementation("software.amazon.smithy:smithy-openapi:1.68.0")
    // JUnit 6 needs Java 17, and the jar targets 11 (what the Smithy CLI may run on).
    testImplementation("org.junit.jupiter:junit-jupiter:5.13.4")
    testRuntimeOnly("org.junit.platform:junit-platform-launcher")
}

tasks.test {
    useJUnitPlatform()
}

publishing {
    publications {
        create<MavenPublication>("maven") {
            from(components["java"])
        }
    }
    // `./gradlew publish` writes the jar where spec/smithy-build.json resolves it.
    repositories {
        maven {
            url = uri(layout.projectDirectory.dir("../lib"))
        }
    }
}
