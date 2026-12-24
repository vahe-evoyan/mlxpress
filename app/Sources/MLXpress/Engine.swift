import Foundation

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

    /// Consume each JSON event in order. A command finishes only after EOF and process exit.
    @MainActor
    @discardableResult
    static func stream<Event: Decodable>(
        _ type: Event.Type,
        _ args: [String],
        executable: URL = binary,
        receive: @escaping @MainActor (Event) -> Void,
        finished: @escaping @MainActor (Int32) async -> Void
    ) throws -> Process {
        let process = Process()
        process.executableURL = executable
        process.arguments = args + ["--json"]
        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = FileHandle.nullDevice
        try process.run()

        Task.detached {
            do {
                for try await line in pipe.fileHandleForReading.bytes.lines {
                    let event = try decoder.decode(type, from: Data(line.utf8))
                    await receive(event)
                }
            } catch {
                try? pipe.fileHandleForReading.close()
                if process.isRunning { process.terminate() }
                process.waitUntilExit()
                await finished(1)
                return
            }
            process.waitUntilExit()
            await finished(process.terminationStatus)
        }
        return process
    }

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
