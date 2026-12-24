import Foundation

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
        do {
            try Engine.stream(SetupEvent.self, ["setup"], receive: handleSetup) { status in
                self.setupFinished(status: status)
            }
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
