# ADR-003: Hermetic Build

## Status

Accepted

## Context

The Smithy build requires a custom OpenAPI mapper (`smithy-bare-arrays`) to transform wrapped Smithy output structures into bare array/object schemas matching the HEY API's actual response format. This JAR must be available at build time.

Options considered:

1. **Gradle build on every `smithy build`** — adds JDK + Gradle as build prerequisites. Slow. Non-deterministic (dependency resolution).
2. **Publish to Maven Central** — heavyweight for an internal tool. Version coordination overhead.
3. **Vendor the JAR** — commit the built artifact. Deterministic. Zero external dependencies at build time.

## Decision

Vendor the JAR. Commit `spec/lib/com/basecamp/smithy-bare-arrays/<version>/smithy-bare-arrays-<version>.jar` (1.1.0 today) and reference via `file://` Maven repo in `smithy-build.json`:

```json
{
  "maven": {
    "repositories": [
      { "url": "https://repo1.maven.org/maven2/" },
      { "url": "file://lib" }
    ]
  }
}
```

The vendored artifact lives in a Maven-style directory layout under `spec/lib/com/basecamp/smithy-bare-arrays/<version>/`. The `file://lib` URL is relative to the `spec/` directory where `smithy-build.json` lives.

Keep Gradle source in `spec/smithy-bare-arrays/` for rebuilds. The Makefile's `smithy-mapper` target validates the JAR exists but does not rebuild it.

## Consequences

- `smithy build` works with only the Smithy CLI installed — no JDK/Gradle needed for normal development.
- Changing the mapper requires: edit source → bump `version` in `spec/smithy-bare-arrays/build.gradle.kts` → `./kotlin/gradlew -p spec/smithy-bare-arrays test publish` (publishes straight into `spec/lib/`) → point `spec/smithy-build.json` and the Makefile's `smithy-mapper` check at the new version → `git rm` the old version's directory → commit.
- The vendored JAR is ~15 KB. Acceptable for a committed artifact.
