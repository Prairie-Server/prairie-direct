// swift-tools-version: 6.0
// Written by scripts/release-manifest.sh from apple/Package.swift for a release tag; edit that file, not this one.
import PackageDescription

// The Swift package of the bundle. PrairieDirectC.xcframework is built by scripts/build-xcframework.sh and is not committed.
//
// A release tag's commit adds a Package.swift at the repository root, so SwiftPM can resolve the repository by URL and
// version. scripts/release-manifest.sh writes it from this file, changing only the two lines marked "release:": the sources
// are under apple/ there, and the binary target is the release's zip, named by URL and checksum.
//
// Sources/ShunpikeDevice is a generated copy of shunpike's Swift glue (scripts/vendor-glue.sh), because a Swift package
// cannot name a source folder outside its own root; scripts/check-glue.sh fails when the copy differs from the glue of the
// shunpike version the Go side builds against.
let sources = "apple/Sources" // release: sources
let prairieDirectC = Target.binaryTarget(name: "PrairieDirectC", url: "https://github.com/Prairie-Server/prairie-direct/releases/download/v0.1.1/PrairieDirectC.xcframework.zip", checksum: "d8def674a4d4026ed1f94a552ab2f7ad3fb01032ecb11c4f8b450dd40727596f") // release: binary target

let package = Package(
    name: "PrairieDirect",
    platforms: [.iOS(.v18), .tvOS("26.0"), .macOS("26.0")],
    products: [
        .library(name: "PrairieDirect", targets: ["PrairieDirect"]),
    ],
    targets: [
        prairieDirectC,
        .target(name: "ShunpikeDevice", path: "\(sources)/ShunpikeDevice"),
        .target(
            name: "PrairieDirect",
            dependencies: ["PrairieDirectC", "ShunpikeDevice"],
            path: "\(sources)/PrairieDirect",
            resources: [.process("PrivacyInfo.xcprivacy")]
        ),
        // The Keychain checks, run as an app (scripts/run-apple-checks.sh): a package test bundle has no host app, so it has no
        // keychain entitlement. Not a product, so a package that depends on this one never sees it.
        .executableTarget(
            name: "KeyChecks",
            dependencies: ["PrairieDirect", "ShunpikeDevice", "PrairieDirectC"],
            path: "\(sources)/KeyChecks"
        ),
    ],
    // Swift 5 language mode: the client keeps its mutable state behind one lock, which strict concurrency cannot see.
    swiftLanguageModes: [.v5]
)
