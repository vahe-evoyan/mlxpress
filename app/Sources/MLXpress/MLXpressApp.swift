import AppKit
import SwiftUI

@main
struct MLXpressApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @StateObject private var state = AppState.shared

    var body: some Scene {
        MenuBarExtra {
            MenuContent(state: state)
        } label: {
            MenuBarLabel(state: state)
        }

        Window("MLXpress", id: "main") {
            MainView(state: state)
                .frame(minWidth: 900, minHeight: 560)
        }
        .defaultSize(width: 1100, height: 720)
        .windowToolbarStyle(.unified)
        .defaultLaunchBehavior(.presented)
    }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationWillTerminate(_ notification: Notification) {
        MainActor.assumeIsolated { AppState.shared.stopPullForQuit() }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Debug: MLXPRESS_SNAPSHOT=/path/out.png renders the main window to a PNG
        // (in-process, so it needs no Screen Recording permission).
        if let out = ProcessInfo.processInfo.environment["MLXPRESS_SNAPSHOT"] {
            DispatchQueue.main.asyncAfter(deadline: .now() + 9) {
                guard let w = NSApp.windows.first(where: { $0.isVisible && $0.frame.width > 500 }),
                    let view = w.contentView?.superview ?? w.contentView,
                    let rep = view.bitmapImageRepForCachingDisplay(in: view.bounds)
                else { return }
                view.cacheDisplay(in: view.bounds, to: rep)
                try? rep.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: out))
                // also dump table/outline row counts (sidebars don't always render in snapshots)
                var lines: [String] = []
                func walk(_ v: NSView, _ depth: Int) {
                    if let t = v as? NSTableView {
                        lines.append(
                            "\(type(of: t)) rows=\(t.numberOfRows) frame=\(t.frame) hidden=\(t.isHiddenOrHasHiddenAncestor)"
                        )
                    }
                    for subview in v.subviews { walk(subview, depth + 1) }
                }
                walk(view, 0)
                try? lines.joined(separator: "\n").write(toFile: out + ".txt", atomically: true, encoding: .utf8)
            }
        }
    }

    /// Opening the app again (Finder, Spotlight, Dock) shows the main window.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        MainActor.assumeIsolated { AppState.shared.openMainWindow() }
        return true
    }
}

/// The menu bar label exists for the app's whole lifetime, so it is where we
/// capture `openWindow` for use outside SwiftUI (e.g. the app delegate).
struct MenuBarLabel: View {
    @ObservedObject var state: AppState
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        icon
            .accessibilityLabel("MLXpress")
            .onAppear {
                state.openWindowAction = { openWindow(id: "main") }
            }
    }

    @ViewBuilder private var icon: some View {
        if state.download != nil {
            Image(systemName: "arrow.down.circle")
        } else {
            Image(nsImage: state.status?.serverUp == true ? MenuBarIcon.running : MenuBarIcon.stopped)
        }
    }
}

/// The template "M" from the icon kit (Assets.xcassets/MenuBarIcon). A stopped
/// server shows it dimmed; macOS still tints both for light and dark bars.
@MainActor
enum MenuBarIcon {
    static let running = make(alpha: 1)
    static let stopped = make(alpha: 0.4)

    private static func make(alpha: CGFloat) -> NSImage {
        guard let base = NSImage(named: "MenuBarIcon") else {
            return NSImage(systemSymbolName: "m.circle", accessibilityDescription: "MLXpress")!
        }
        let image = NSImage(size: base.size, flipped: false) { rect in
            base.draw(in: rect, from: .zero, operation: .sourceOver, fraction: alpha)
            return true
        }
        image.isTemplate = true
        return image
    }
}

struct MenuContent: View {
    @ObservedObject var state: AppState
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        Text(statusLine)
        if let def = state.status?.defaultModel, !def.isEmpty {
            Text("Default: \(Fmt.name(def))")
        }
        if let d = state.download {
            Text("↓ \(Fmt.name(d.id)) — \(Int(d.fraction * 100))% · \(Fmt.bytes(Int64(d.speed)))/s")
            Button("Stop Download") { state.cancelPull() }
        }

        Divider()

        Menu("Default Model") {
            ForEach(state.readyModels) { m in
                Button {
                    Task { await state.setDefault(m.id) }
                } label: {
                    if m.serverDefault {
                        Label(m.id, systemImage: "checkmark")
                    } else {
                        Text(m.id)
                    }
                }
                .disabled(m.serverDefault)
            }
        }
        .disabled(state.serverBusy || state.readyModels.isEmpty)

        if state.status?.serverUp == true || state.status?.serverLoaded == true {
            Button("Restart Server") { Task { await state.server("restart") } }
                .disabled(state.serverBusy)
            Button("Stop Server") { Task { await state.server("stop") } }
                .disabled(state.serverBusy)
        } else {
            Button("Start Server") { Task { await state.server("start") } }
                .disabled(state.serverBusy)
        }

        Divider()

        Button("Open MLXpress…") {
            state.openMainWindow()
        }
        .keyboardShortcut("o")
        Button("Quit MLXpress") { NSApp.terminate(nil) }
            .keyboardShortcut("q")
    }

    private var statusLine: String {
        let dot = state.status?.serverUp == true ? "🟢" : (state.status == nil ? "⚪️" : "🔴")
        var s = "\(dot) \(state.serverState)"
        if let v = state.status?.mlxLmVersion, !v.isEmpty { s += " · mlx-lm \(v)" }
        return s
    }
}
