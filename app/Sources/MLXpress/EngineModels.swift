import Foundation

// MARK: - JSON models (mirror `mlxpress ... --json`)

struct ServerStatus: Decodable, Equatable {
    var serverUp: Bool
    var serverLoaded: Bool
    var serverUrl: String
    var defaultModel: String
    var mlxLmVersion: String
    var ram: Int64
    var diskFree: Int64
    var hubDir: String
    var opencodeConfig: String
    var plistPath: String
    var logPath: String
    var version: String
    /// nil from engines older than first-run setup; treat as ready
    var setupReady: Bool?
}

struct SetupInfo: Decodable, Equatable {
    var ready: Bool
    var uv: String
    var mlxLm: String
    var hf: Bool
    var server: Bool
    var opencode: Bool
    var missing: [String]
}

struct SetupEvent: Decodable {
    var event: String
    var step: String?
    var state: String?
    var message: String?
    var error: String?
    var setup: SetupInfo?
}

struct LocalModel: Decodable, Identifiable, Equatable {
    var id: String
    var size: Int64
    var partial: Bool
    var inOpencode: Bool
    var serverDefault: Bool
}

struct SearchResult: Decodable, Identifiable, Equatable {
    var id: String
    var downloads: Int
    var likes: Int
    var lastModified: String
    var gated: Bool
    var local: Bool
    var partial: Bool
    var inOpencode: Bool
}

struct ModelInfo: Decodable, Equatable {
    var id: String
    var size: Int64
    var files: Int
    var lastModified: String
    var gated: Bool
    var modelType: String
    var context: Int
    var bits: Int
    var supportKnown: Bool
    var supported: Bool
    var supportMsg: String
    var fit: String
    var ram: Int64
    var local: Bool
    var partial: Bool
    var localSize: Int64
    var inOpencode: Bool
    var serverDefault: Bool
    var url: String
}

struct ActionResult: Decodable {
    var ok: Bool
    var message: String?
    var error: String?
}

struct PullEvent: Decodable {
    var event: String
    var id: String
    var done: Int64?
    var total: Int64?
    var speed: Double?
    var attempt: Int?
    var message: String?
    var error: String?
}

struct TestResult: Decodable, Equatable {
    var id: String
    var ok: Bool
    var chatOk: Bool
    var toolOk: Bool
    var reply: String
    var reasoning: Bool
    var error: String?
    var seconds: Double
}
