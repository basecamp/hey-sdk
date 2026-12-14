# Contributing to HEY SDK

## Prerequisites

- Smithy CLI
- Go 1.26+
- Rust 1.88+ (with `rustfmt` and `clippy`; `rust-toolchain.toml` picks the exact stable for rustup users)
- [`cargo-deny`](https://github.com/EmbarkStudios/cargo-deny) (`cargo install cargo-deny --locked`), for `make rs-check`
- [`cargo-semver-checks`](https://github.com/obi1kenobi/cargo-semver-checks) only if you want the
  API-compatibility check locally (`cargo semver-checks -p hey-sdk --baseline-rev origin/main`
  from `rust/`); CI runs it on every pull request
- Node 22.12+, 24 or 26 and npm; `make ts-install` uses the frozen lockfile
- JDK 17 for the Kotlin library (`.mise.toml` pins a Temurin 17 for mise users); Gradle comes
  with the wrapper under `kotlin/`
- Swift 6.0 or newer for the Swift package, on Linux or macOS (Xcode on macOS for the iOS build)
- Make
- jq

## Development Workflow

1. Fork and clone the repository
2. Create a feature branch: `git checkout -b my-feature`
3. Make changes following the patterns in AGENTS.md
4. Run checks: `make check`
5. Commit and push
6. Open a pull request

## Adding a New API Operation

1. Add the operation to the Smithy spec in `spec/`
2. Run `make smithy-build` to regenerate OpenAPI, then refresh the derived files
   (`make url-routes`, `./scripts/generate-shape-fingerprint`, `./scripts/generate-route-coverage`)
3. Run `make go-generate` to regenerate the Go client, then add or update the hand-written
   service in `go/pkg/hey`
4. Run `make rs-generate`, `make ts-generate`, `make kt-generate` and `make swift-generate` to
   regenerate Rust, TypeScript, Kotlin and Swift
5. Add Go, Rust, TypeScript, Kotlin and Swift tests
6. Add conformance tests if the operation has behavioral requirements, with dispatch arms in
   the Go, Rust, Kotlin and Swift runners
7. Run `make check`

The full step-by-step, including how the drift gates work, is in [AGENTS.md](AGENTS.md).

## Versioning

The Go module, the Rust crate, the Kotlin library and the Swift package share one version and one `vX.Y.Z` tag. Pre-1.0, a breaking
change bumps the minor version and an additive one the patch. For Rust, what counts as
breaking is decided once, by the type policy in
[rust/hey-sdk/README.md](rust/hey-sdk/README.md#versioning): request-side types are literal
and exhaustive, so a new field there is a minor; response-side types and open enums are
`#[non_exhaustive]`, so a new field or variant there is a patch. Say which in the PR when a
change touches a public type.

The Kotlin library makes no binary-compatibility promise across
versions (recompile against each release), and source compatibility kept append-only where
the model allows. A generated model is a data class whose required members come first
without defaults and whose optional members follow with `null` defaults, so a member the
model adds is an addition for a caller that names its arguments; a member the model makes
required is a source break, called out in the release notes. The Swift package follows the
same policy: generated models list required members first and optional ones with `nil`
defaults in their memberwise initializers.

The crate's minimum supported Rust version is 1.88 (`rust-version` in `rust/Cargo.toml`). It
moves only when a dependency or a language feature the crate needs requires it, as a minor
release with a line in the release notes.

## Release Process

Two steps, in this order.

```bash
make bump VERSION=x.y.z     # rewrites Go, Rust, TypeScript, Kotlin and Swift versions and lockfiles
# commit that, open a PR, merge it
make release VERSION=x.y.z  # checks main's CI passed, then tags vx.y.z; go/vx.y.z follows once approved
make approve-release VERSION=x.y.z  # approves every publish of vx.y.z at once
```

The bump has to land on main *before* the tag, because the release workflows check that
`version.go`, `Cargo.toml`, `build.gradle.kts` and `HeyConfig.swift` match the tag they were pushed for and
refuse to publish otherwise. `make release` checks the same thing up front, so a forgotten bump fails
locally in a second rather than on GitHub after the tags are already pushed.

`make release` does not run the gate itself. It refuses a commit that is not on `origin/main` or
whose Test run on main has not passed, which needs `gh` signed in. That run builds and tests every
SDK, `cargo publish --dry-run` and Swift on Linux and macOS included; no single machine can, since
Swift publishes no toolchain for Arch. Each `release-*.yml` runs its own language's gate again on
the tag before it publishes anything.

The `vx.y.z` tag runs five workflows: `release-go.yml` tags the module, `release-rust.yml`
publishes the crate to crates.io, `release-kotlin.yml` publishes the library to GitHub
Packages when `.github/kotlin-publish-enabled` says `true` (see [Publishing
Kotlin](#publishing-kotlin); it says `false` today, so the tag only rehearses the build),
`release-swift.yml` verifies the tagged Swift package (see [Releasing Swift](#releasing-swift)),
and `release-github.yml` waits and then creates the GitHub release. Both git tags matter: the plain one triggers the release and is what a
git-dependency on the crate pins (there is no `rust/vx.y.z` tag; Cargo does not resolve tags
by path), and the `go/` one is what `go get github.com/basecamp/hey-sdk/go` resolves, since
the module lives in a subdirectory.

Each publish job waits in its own environment (`release-go`, `release-github-packages`,
`release-npm`, `release-crates`) for a required reviewer. `make approve-release VERSION=x.y.z`
approves them in one step: `scripts/approve-release` refuses a tag whose commit is not on
`main`, reads from the release workflows at that commit which environment each job enters,
waits (up to an hour; run it again to keep waiting) until every one is pending on the tag push's
own runs, prints them, asks once, checks nothing changed while it asked, and approves them as you,
one request per run, stopping at the first failure. It approves nothing if a release run was rejected or failed (Swift's
included; not the GitHub Release's, which fails whenever another run does, so a failed SDK run
can be re-run and approved), if the tag was pushed more than once at that commit, or if you aren't a reviewer of every
one; `--list` shows the state and approves nothing; no flag skips the prompt. The reviewers stay where they are, so this
removes the clicking, not a control. A person runs it; agents don't.

`Version` is not decorative — it goes out on every request as part of the User-Agent,
alongside `APIVersion`, which is how HEY sees which SDK and which contract a client is
working from.

### Publishing the crate

`release-rust.yml` publishes with [crates.io trusted
publishing](https://crates.io/docs/trusted-publishing): the `publish` job trades its GitHub
OIDC identity for a short-lived token through
[`rust-lang/crates-io-auth-action`](https://github.com/rust-lang/crates-io-auth-action), runs
`cargo publish`, and the token is revoked when the job ends. There is no long-lived token in
the repository's secrets. The job runs only for a pushed `v*` tag, inside the `release-crates`
environment, which is restricted to `v*` tags and needs a reviewer's approval: a member of
`sip` or `cli`, and not whoever pushed the tag. `release-github.yml` waits up to five and a
half hours for it; an approval that comes later leaves the crate published and the GitHub
release missing, so re-run that orchestrator run (`gh run rerun <run-id>`) once it has. A
`workflow_dispatch` run is a rehearsal that packages and dry-runs but never publishes and
never exercises the token exchange.

The job is safe to re-run. It publishes only when crates.io answers 404 for the version; a 200
means the version is there (an earlier run that failed after the upload, say) and the job
succeeds without publishing again, provided the checksum crates.io holds is the one this
commit packages to; a version published from anything else, or yanked, fails; any other
answer fails without trying. After a partial release, re-run the failed run
(`gh run rerun <run-id> --failed`, or the Re-run button); do not delete or move the tag.

Before publishing it packages the crate a second time and refuses unless the bytes match what
the `package` job built and verified from the same commit, and afterwards it compares the
checksum crates.io holds with what it packaged. `.cargo_vcs_info.json` inside the crate names
the commit and `rust/hey-sdk` as the path, which is the crate's provenance on crates.io.

#### The first publish, once

Trusted publishing is configured on an existing crate's settings page, so the first version
of `hey-sdk` on crates.io is published by hand, by a crates.io user who will own the crate,
and everything after it by the workflow. Until then `https://crates.io/api/v1/crates/hey-sdk`
answers 404 and the `publish` job fails pointing here, which holds the GitHub release for
that tag; finish these steps and re-run the failed run.

1. Create the `release-crates` environment on the repository (Settings → Environments) with
   deployment branches and tags restricted to the tag pattern `v*`, and required reviewers
   (`sip` and `cli`, with self-review prevented). Do this before the first tag: a job that references an environment that does
   not exist creates one with no protection.
2. On a clean checkout of `main` at the commit about to be tagged, with `make check` green:
   mint a crates.io API token scoped to `publish-new` and `change-owners`, crate-name
   pattern `hey-sdk`, with a one-day expiry.
3. `cd rust && cargo publish -p hey-sdk --locked` with that token (`CARGO_REGISTRY_TOKEN`).
4. `cargo owner --add github:basecamp:cli hey-sdk`, so ownership is the GitHub team and not
   the person.
5. On the crate's settings page on crates.io, add a trusted publisher: repository owner
   `basecamp`, repository `hey-sdk`, workflow filename `release-rust.yml` (the exact
   basename; renaming the file breaks the exchange), environment `release-crates`.
6. Revoke the token.
7. `make release VERSION=x.y.z` from that same commit. The tag's `release-rust.yml` run finds
   the version already on crates.io and succeeds; the next tag is the first real exchange.

### Publishing Kotlin

Kotlin publishing is switched off until GitHub Packages publishing is sorted out.
`.github/kotlin-publish-enabled` holds exactly `true` or `false`, read from the tagged
commit by both `release-kotlin.yml` and `release-github.yml` so the two agree; `false`
means a tag still runs the Kotlin gate and rehearses the publication in a job without
`packages: write`, nothing goes to GitHub Packages, and the GitHub release does not wait
for Kotlin. Manual Kotlin release dispatch is always a dry run. Flip the file to `true` in
a reviewed commit and merge it before the first tag that should publish.

When it does publish, it is with the workflow's own `GITHUB_TOKEN` (no secret to
provision). GitHub Packages holds a Maven version as several files and can neither finish
nor overwrite one, so the job lays the publication out locally first and compares every
file with the remote: none there and it publishes, all there byte for byte (a re-run of a
finished release) and it does nothing, anything else and it fails naming the files — delete
the version from the `com.basecamp.hey-sdk` and `com.basecamp.hey-sdk-jvm` packages, then
re-run.

### Releasing Swift

Swift has nothing to publish and nothing to switch on. Swift Package Manager resolves the
package straight from the `vX.Y.Z` tag on this repository and reads the root `Package.swift`,
which builds the `Hey` library alone, so the tag is the release. `release-swift.yml` checks the
tag is on main and that `swift/Sources/Hey/HeyConfig.swift` names its version, then runs the
Swift gate on macOS — the package's tests, the drift check, the conformance fixtures, a
consumer that resolves the package from a tag, and an iOS build — and `release-github.yml`
waits for it whenever the tagged commit has the workflow. Manual Swift release dispatch is a
dry run that runs the same gate and reports the tag that would release. A tag whose Swift run
fails is still resolvable by anyone who names it, so fix forward with the next patch rather than
moving the tag.

### Publishing TypeScript

TypeScript publishing is inactive until human npm/environment provisioning is complete.
Read [TypeScript release setup](TYPESCRIPT_RELEASE.md) before changing
`.github/typescript-publish-enabled` to `true`; `false` preserves Go and Rust release
orchestration and means **npm is not published**. Manual TypeScript release dispatch is
always a credential-free dry-run.
