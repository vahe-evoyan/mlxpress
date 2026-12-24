// swift-tools-version:6.0
import PackageDescription

let package = Package(
    name: "MLXpress",
    platforms: [.macOS("26.0")],
    targets: [
        .executableTarget(name: "MLXpress", path: "Sources/MLXpress"),
        .testTarget(name: "MLXpressTests", dependencies: ["MLXpress"]),
    ],
    swiftLanguageModes: [.v5]
)
