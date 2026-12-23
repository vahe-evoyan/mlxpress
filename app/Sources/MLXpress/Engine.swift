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

enum EngineError: LocalizedError {
    case failed(String)
    var errorDescription: String? {
        if case .failed(let s) = self { return s }
        return nil
    }
}

// MARK: - Engine: runs the bundled `mlxpress` CLI

enum Engine {
    static var binary: URL {
        let bundled = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/mlxpress-cli")
        if FileManager.default.isExecutableFile(atPath: bundled.path) { return bundled }
        return URL(fileURLWithPath: NSHomeDirectory() + "/.local/bin/mlxpress")
    }

    static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        return d
    }()

    static func run(_ args: [String]) async throws -> Data {
        try await withCheckedThrowingContinuation { cont in
            DispatchQueue.global(qos: .userInitiated).async {
                let p = Process()
                p.executableURL = binary
                p.arguments = args + ["--json"]
                let out = Pipe()
                p.standardOutput = out
                p.standardError = FileHandle.nullDevice
                do { try p.run() } catch {
                    cont.resume(throwing: error)
                    return
                }
                let data = out.fileHandleForReading.readDataToEndOfFile()
                p.waitUntilExit()
                cont.resume(returning: data)
            }
        }
    }

    static func decode<T: Decodable>(_ type: T.Type, _ args: [String]) async throws -> T {
        let data = try await run(args)
        if let v = try? decoder.decode(T.self, from: data) { return v }
        if let r = try? decoder.decode(ActionResult.self, from: data), let e = r.error {
            throw EngineError.failed(e)
        }
        let text = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        throw EngineError.failed(text.isEmpty ? "mlxpress returned no output" : text)
    }

    /// Runs an action command and returns its message, or throws its error.
    static func action(_ args: [String]) async throws -> String {
        let r = try await decode(ActionResult.self, args)
        guard r.ok else { throw EngineError.failed(r.error ?? "failed") }
        return r.message ?? ""
    }
}

// MARK: - Formatting

enum Fmt {
    static func bytes(_ n: Int64) -> String {
        let d = Double(n)
        switch n {
        case 1_000_000_000...: return String(format: "%.1f GB", d / 1e9)
        case 1_000_000...: return String(format: "%.0f MB", d / 1e6)
        case 1_000...: return String(format: "%.0f kB", d / 1e3)
        default: return "\(n) B"
        }
    }

    static func count(_ n: Int) -> String {
        switch n {
        case 1_000_000...: return String(format: "%.1fM", Double(n) / 1e6)
        case 1_000...: return String(format: "%.1fk", Double(n) / 1e3)
        default: return "\(n)"
        }
    }

    static func eta(left: Int64, speed: Double) -> String {
        guard speed > 0, left > 0 else { return "—" }
        let s = Int(Double(left) / speed)
        if s >= 3600 { return String(format: "%dh %02dm", s / 3600, (s % 3600) / 60) }
        return String(format: "%dm %02ds", s / 60, s % 60)
    }

    static func date(_ iso: String) -> String { String(iso.prefix(10)) }

    static func org(_ id: String) -> String {
        guard let i = id.firstIndex(of: "/") else { return "" }
        return String(id[..<i])
    }

    static func name(_ id: String) -> String {
        guard let i = id.firstIndex(of: "/") else { return id }
        return String(id[id.index(after: i)...])
    }
}
