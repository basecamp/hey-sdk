// swift-tools-version: 6.0
// Development manifest: the library, its generator and their tests. Consumers resolve the
// library through the distribution manifest at the repository root, which builds the same
// Sources/Hey.
import PackageDescription

// Three checks a later Swift language mode may turn on, held to now: a protocol used as a type is
// written `any`, a member comes only from a module its file imports, and a weak capture is never
// assigned. A compiler that predates one ignores it, and the distribution manifest leaves them out,
// since they are for whoever changes this code and not for an app that builds it.
let swiftSettings: [SwiftSetting] = [
    .swiftLanguageMode(.v6),
    .enableUpcomingFeature("ExistentialAny"),
    .enableUpcomingFeature("MemberImportVisibility"),
    .enableUpcomingFeature("ImmutableWeakCaptures"),
]

let package = Package(
    name: "Hey",
    platforms: [
        .iOS(.v16),
        .macOS(.v13),
    ],
    products: [
        .library(name: "Hey", targets: ["Hey"]),
    ],
    targets: [
        .target(
            name: "Hey",
            path: "Sources/Hey",
            swiftSettings: swiftSettings
        ),
        .executableTarget(
            name: "HeyGenerator",
            path: "Sources/HeyGenerator",
            swiftSettings: swiftSettings
        ),
        .testTarget(
            name: "HeyTests",
            dependencies: ["Hey"],
            path: "Tests/HeyTests",
            swiftSettings: swiftSettings
        ),
        .testTarget(
            name: "HeyGeneratorTests",
            dependencies: ["HeyGenerator"],
            path: "Tests/HeyGeneratorTests",
            swiftSettings: swiftSettings
        ),
    ]
)
