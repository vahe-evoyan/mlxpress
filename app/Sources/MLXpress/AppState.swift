import AppKit
import Foundation

struct DownloadState: Equatable {
    var id: String
    var done: Int64 = 0
    var total: Int64 = 0
    var speed: Double = 0
    var attempt: Int = 1
    var note: String = ""

    var fraction: Double { total > 0 ? min(1, Double(done) / Double(total)) : 0 }
}

struct Banner: Equatable {
    var text: String
    var isError: Bool
}

@MainActor
final class AppState: ObservableObject {
    static let shared = AppState()

    @Published var status: ServerStatus?
    @Published var local: [LocalModel] = []
    @Published var results: [SearchResult] = []
    @Published var query = ""
    @Published var searching = false
    @Published var searchError: String?
    @Published var infos: [String: ModelInfo] = [:]
    @Published var infoErrors: [String: String] = [:]
    @Published var download: DownloadState?
    @Published var busy: Set<String> = []
    @Published var testing: Set<String> = []
    @Published var tests: [String: TestResult] = [:]
    @Published var serverBusy = false
    @Published var banner: Banner?
    @Published var setup = SetupProgress()

    var openWindowAction: (() -> Void)?

    func openMainWindow() {
        WindowPresence.show()
        openWindowAction?()
    }

    private var pullProcess: Process?
    private var timer: Timer?

    private init() {
        Task {
            await refreshStatus()
            await refreshLocal()
            await search()
        }
        timer = Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { _ in
            Task { @MainActor in await AppState.shared.refreshStatus() }
        }
    }

    // MARK: derived

    var serverState: String {
        guard let s = status else { return "Checking server…" }
        if serverBusy { return "Server restarting…" }
        if s.serverUp { return "Server running" }
        if s.serverLoaded { return "Server starting…" }
        return "Server stopped"
    }


    var readyModels: [LocalModel] { local.filter { !$0.partial } }

    var serverTone: Tone {
        guard let s = status else { return .neutral }
        if serverBusy || (!s.serverUp && s.serverLoaded) { return .caution }
        return s.serverUp ? .positive : .critical
    }

    private var bannerTask: Task<Void, Never>?

    /// Shows a toast; non-errors dismiss themselves after a few seconds.
    func show(_ text: String, error: Bool = false) {
        let b = Banner(text: text, isError: error)
        banner = b
        bannerTask?.cancel()
        guard !error else { return }
        bannerTask = Task { @MainActor in
            try? await Task.sleep(for: .seconds(6))
            if !Task.isCancelled, banner == b { banner = nil }
        }
    }

    // MARK: refresh

    func refreshStatus() async {
        if let s = try? await Engine.decode(ServerStatus.self, ["status"]) {
            if s != status { status = s }
        }
    }

    func refreshLocal() async {
        do {
            local = try await Engine.decode([LocalModel].self, ["list"])
        } catch {
            show("Could not list local models: \(error.localizedDescription)", error: true)
        }
    }

    func search() async {
        searching = true
        searchError = nil
        defer { searching = false }
        let terms = query.split(separator: " ").map(String.init)
        do {
            results = try await Engine.decode([SearchResult].self, ["search"] + terms)
        } catch {
            searchError = error.localizedDescription
            results = []
        }
    }

    func loadInfo(_ id: String, force: Bool = false) async {
        if infos[id] != nil && !force { return }
        do {
            infos[id] = try await Engine.decode(ModelInfo.self, ["info", id])
            infoErrors[id] = nil
        } catch {
            infoErrors[id] = error.localizedDescription
        }
    }

    private func afterChange(_ id: String? = nil) async {
        await refreshLocal()
        await refreshStatus()
        if let id, infos[id] != nil { await loadInfo(id, force: true) }
        // keep the badges in search results in sync
        let byID = Dictionary(uniqueKeysWithValues: local.map { ($0.id, $0) })
        results = results.map { r in
            var r = r
            r.local = byID[r.id] != nil
            r.partial = byID[r.id]?.partial ?? false
            r.inOpencode = byID[r.id]?.inOpencode ?? false
            return r
        }
    }

    // MARK: actions

    private func perform(_ id: String, _ args: [String]) async {
        busy.insert(id)
        defer { busy.remove(id) }
        do {
            let msg = try await Engine.action(args)
            show(msg)
        } catch {
            show(error.localizedDescription, error: true)
        }
        await afterChange(id)
    }

    func setOpenCode(_ id: String, _ on: Bool) async {
        await perform(id, [on ? "add" : "remove", id])
    }

    func delete(_ id: String) async {
        await perform(id, ["delete", id])
        tests[id] = nil
    }

    func setDefault(_ id: String) async {
        serverBusy = true
        await perform(id, ["set-default", id])
        serverBusy = false
    }

    func server(_ action: String) async {
        serverBusy = true
        defer { serverBusy = false }
        do {
            _ = try await Engine.action(["server", action])
            // give launchd a moment before re-checking
            for _ in 0..<20 {
                try? await Task.sleep(for: .seconds(1))
                await refreshStatus()
                if action == "stop" ? status?.serverUp == false : status?.serverUp == true { break }
            }
        } catch {
            show(error.localizedDescription, error: true)
        }
    }

    func test(_ id: String) async {
        guard !testing.contains(id) else { return }
        testing.insert(id)
        defer { testing.remove(id) }
        do {
            let r = try await Engine.decode(TestResult.self, ["test", id])
            tests[id] = r
            if r.ok {
                show("✓ \(Fmt.name(id)) passed: chat and tool calling work (\(Int(r.seconds))s)")
            } else {
                show("\(Fmt.name(id)) test failed: \(r.error ?? "unknown problem")", error: true)
            }
        } catch {
            show(error.localizedDescription, error: true)
        }
    }

    // MARK: download

    func pull(_ id: String) {
        guard download == nil else {
            show("Already downloading \(download!.id) — one at a time", error: true)
            return
        }
        let p = Process()
        p.executableURL = Engine.binary
        p.arguments = ["pull", id, "--json"]
        let pipe = Pipe()
        p.standardOutput = pipe
        p.standardError = FileHandle.nullDevice

        let reader = LineReader()
        pipe.fileHandleForReading.readabilityHandler = { h in
            let data = h.availableData
            if data.isEmpty {
                h.readabilityHandler = nil
                return
            }
            for line in reader.feed(data) {
                guard let ev = try? Engine.decoder.decode(PullEvent.self, from: line) else { continue }
                Task { @MainActor in AppState.shared.handle(ev) }
            }
        }
        p.terminationHandler = { proc in
            let status = proc.terminationStatus
            Task { @MainActor in await AppState.shared.pullFinished(id: id, status: status) }
        }
        do {
            try p.run()
            pullProcess = p
            download = DownloadState(id: id, note: "Starting…")
        } catch {
            show("Could not start download: \(error.localizedDescription)", error: true)
        }
    }

    func cancelPull() {
        download?.note = "Stopping…"
        pullProcess?.interrupt()
    }

    /// Called on quit: stop the download (it resumes next time).
    func stopPullForQuit() {
        guard let p = pullProcess, p.isRunning else { return }
        p.interrupt()
        let deadline = Date().addingTimeInterval(6)
        while p.isRunning && Date() < deadline { usleep(100_000) }
    }

    private var lastOutcome: [String: PullEvent] = [:]

    private func handle(_ ev: PullEvent) {
        guard var d = download, d.id == ev.id else { return }
        switch ev.event {
        case "start":
            d.total = ev.total ?? 0
            d.done = ev.done ?? 0
            d.note = ""
        case "progress":
            d.done = ev.done ?? d.done
            d.total = ev.total ?? d.total
            d.speed = ev.speed ?? 0
            d.note = ""
        case "retry":
            d.attempt = ev.attempt ?? d.attempt + 1
            d.note = "Network error — retrying (attempt \(d.attempt))"
        case "done", "error", "cancelled":
            lastOutcome[ev.id] = ev
        default:
            break
        }
        download = d
    }

    private func pullFinished(id: String, status: Int32) async {
        // let the last lines arrive
        try? await Task.sleep(for: .milliseconds(300))
        pullProcess = nil
        download = nil
        let ev = lastOutcome.removeValue(forKey: id)
        await afterChange(id)
        switch (ev?.event, status) {
        case ("done", _):
            show("✓ \(ev?.message ?? "Downloaded \(id)") — testing it now…")
            await test(id)
        case ("cancelled", _), (_, 130):
            show("Download of \(Fmt.name(id)) stopped. Partial files are kept; download again to resume.")
        default:
            show(ev?.error ?? "Download of \(Fmt.name(id)) failed (exit \(status))", error: true)
        }
    }
}

// MARK: - First-run setup

struct SetupStep: Equatable, Identifiable {
    var id: String
    var title: String
    var state = "pending"   // pending, running, ok, skipped, failed
    var message = ""
}

struct SetupProgress: Equatable {
    var running = false
    var finished = false
    var error: String?
    var log = ""
    var steps: [SetupStep] = [
        SetupStep(id: "uv", title: "uv (Python installer)"),
        SetupStep(id: "mlx-lm", title: "MLX-LM"),
        SetupStep(id: "metal", title: "Metal GPU"),
        SetupStep(id: "opencode", title: "OpenCode"),
    ]
}

extension AppState {
    /// The welcome screen shows until setup is done and the user has moved on.
    var needsSetup: Bool {
        if setup.running || setup.finished || setup.error != nil { return true }
        return status?.setupReady == false
    }

    func runSetup() {
        guard !setup.running else { return }
        setup = SetupProgress()
        setup.running = true
        let p = Process()
        p.executableURL = Engine.binary
        p.arguments = ["setup", "--json"]
        let pipe = Pipe()
        p.standardOutput = pipe
        p.standardError = FileHandle.nullDevice
        let reader = LineReader()
        pipe.fileHandleForReading.readabilityHandler = { h in
            let data = h.availableData
            if data.isEmpty {
                h.readabilityHandler = nil
                return
            }
            for line in reader.feed(data) {
                guard let ev = try? Engine.decoder.decode(SetupEvent.self, from: line) else { continue }
                Task { @MainActor in AppState.shared.handleSetup(ev) }
            }
        }
        p.terminationHandler = { proc in
            let status = proc.terminationStatus
            Task { @MainActor in
                try? await Task.sleep(for: .milliseconds(300))
                AppState.shared.setupFinished(status: status)
            }
        }
        do {
            try p.run()
        } catch {
            setup.running = false
            setup.error = "Could not start setup: \(error.localizedDescription)"
        }
    }

    private func handleSetup(_ ev: SetupEvent) {
        switch ev.event {
        case "step":
            guard let id = ev.step, let i = setup.steps.firstIndex(where: { $0.id == id }) else { return }
            setup.steps[i].state = ev.state ?? "running"
            setup.steps[i].message = ev.message ?? ""
            setup.log = ""
        case "log":
            setup.log = ev.message ?? ""
        case "error":
            setup.error = ev.error
        default:
            break
        }
    }

    private func setupFinished(status: Int32) {
        setup.running = false
        if status == 0 {
            setup.finished = true
        } else if setup.error == nil {
            setup.error = "Setup failed (exit \(status))"
        }
        Task { await refreshStatus() }
    }

    /// Leaves the welcome screen after a successful setup.
    func finishSetup() {
        setup = SetupProgress()
        Task { await refreshStatus() }
    }
}

/// Splits a byte stream into lines. Used from the pipe's handler queue only.
final class LineReader: @unchecked Sendable {
    private var buffer = Data()

    func feed(_ data: Data) -> [Data] {
        buffer.append(data)
        var lines: [Data] = []
        while let nl = buffer.firstIndex(of: 0x0A) {
            lines.append(buffer[buffer.startIndex..<nl])
            buffer = Data(buffer[buffer.index(after: nl)...])
        }
        return lines
    }
}
