// Gradle init script for the security workflow's dependency scan only.
//
// Trivy reads a Gradle build's dependencies from gradle.lockfile, and this build commits none:
// its versions live in gradle/libs.versions.toml, which no scanner resolves. This turns on
// dependency locking for every configuration of every project, so that
// `dependencies --write-locks` writes each project's resolved graph, transitive versions
// included, into a gradle.lockfile beside its build file for Trivy to read. The lockfiles are
// written into the CI checkout and never committed; the repository's own build doesn't lock.
allprojects {
    dependencyLocking {
        lockAllConfigurations()
    }
}
