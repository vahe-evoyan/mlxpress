import AppKit
import SwiftUI

enum Pane: String, Hashable, CaseIterable, Identifiable {
    case library, discover, server
    var id: String { rawValue }

    var title: String {
        switch self {
        case .library: return "Library"
        case .discover: return "Discover"
        case .server: return "Server"
        }
    }

    var icon: String {
        switch self {
        case .library: return "square.stack.3d.up"
        case .discover: return "sparkle.magnifyingglass"
        case .server: return "server.rack"
        }
    }
}

/// The app lives in the menu bar; while the main window is open it becomes a
/// regular app so it shows in the Dock and in Cmd+Tab.
@MainActor
enum WindowPresence {
    static func show() {
        if NSApp.activationPolicy() != .regular {
            NSApp.setActivationPolicy(.regular)
        }
        NSApp.activate()
    }

    static func hide() {
        NSApp.setActivationPolicy(.accessory)
    }
}

struct MainView: View {
    @ObservedObject var state: AppState
    @State private var pane: Pane? =
        Pane(rawValue: ProcessInfo.processInfo.environment["MLXPRESS_PANE"] ?? "") ?? .library

    var body: some View {
        if state.needsSetup {
            SetupView(state: state)
                .onAppear { WindowPresence.show() }
                .onDisappear { WindowPresence.hide() }
        } else {
            library
        }
    }

    private var library: some View {
        NavigationSplitView {
            List(selection: $pane) {
                ForEach(Pane.allCases) { p in
                    Label(p.title, systemImage: p.icon)
                        .badge(p == .library ? state.local.count : 0)
                        .tag(p)
                }
            }
            .navigationSplitViewColumnWidth(min: 190, ideal: 210, max: 260)
            .safeAreaInset(edge: .bottom) {
                SidebarServerFooter(state: state) { pane = .server }
                    .padding(DS.Space.m)
            }
        } detail: {
            Group {
                switch pane ?? .library {
                case .library: LibraryView(state: state, pane: $pane)
                case .discover: DiscoverView(state: state)
                case .server: ServerView(state: state)
                }
            }
            .id(pane ?? .library)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .overlay(alignment: .bottom) {
                FloatingLayer(state: state)
                    .padding(.bottom, DS.Space.l)
                    .padding(.horizontal, DS.Space.l)
            }
        }
        .onAppear { WindowPresence.show() }
        .onDisappear { WindowPresence.hide() }
        .task { await state.refreshLocal() }
    }
}

// MARK: - Sidebar footer

struct SidebarServerFooter: View {
    @ObservedObject var state: AppState
    var open: () -> Void

    var body: some View {
        Button(action: open) {
            HStack(spacing: DS.Space.s) {
                StatusDot(tone: state.serverTone, pulsing: state.status?.serverUp == true)
                VStack(alignment: .leading, spacing: 1) {
                    Text(state.serverState).font(.caption.weight(.semibold))
                    if let d = state.status?.defaultModel, !d.isEmpty {
                        Text(Fmt.name(d)).font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                    }
                }
                Spacer(minLength: 0)
            }
            .padding(DS.Space.s)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .glassEffect(.regular.interactive(), in: .rect(cornerRadius: DS.Radius.m, style: .continuous))
        .help("Server status — click for details")
    }
}

// MARK: - Floating control layer (glass)

struct FloatingLayer: View {
    @ObservedObject var state: AppState

    var body: some View {
        GlassEffectContainer(spacing: DS.Space.s) {
            VStack(spacing: DS.Space.s) {
                if let b = state.banner {
                    Toast(banner: b) { state.banner = nil }
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                }
                if let d = state.download {
                    DownloadPanel(download: d) { state.cancelPull() }
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
        }
        .animation(.spring(duration: 0.35), value: state.banner)
        .animation(.spring(duration: 0.35), value: state.download?.id)
    }
}

struct DownloadPanel: View {
    var download: DownloadState
    var stop: () -> Void

    var body: some View {
        GlassPanel {
            HStack(spacing: DS.Space.m) {
                ModelGlyph(id: download.id, size: 30)
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    HStack(alignment: .firstTextBaseline) {
                        Text(Fmt.name(download.id)).font(.callout.weight(.semibold)).lineLimit(1)
                        Spacer()
                        Text(detail).font(.caption).foregroundStyle(.secondary).monospacedDigit()
                    }
                    ProgressView(value: download.fraction)
                        .progressViewStyle(.linear)
                        .tint(.accentColor)
                    if !download.note.isEmpty {
                        Text(download.note).font(.caption2).foregroundStyle(Tone.caution.color)
                    }
                }
                Button(action: stop) {
                    Image(systemName: "stop.fill")
                }
                .buttonStyle(.glass)
                .help("Stop download (resumes next time)")
            }
        }
    }

    private var detail: String {
        guard download.total > 0 else { return "Starting…" }
        return
            "\(Int(download.fraction * 100))% · \(Fmt.bytes(download.done)) of \(Fmt.bytes(download.total)) · \(Fmt.bytes(Int64(download.speed)))/s · \(Fmt.eta(left: download.total - download.done, speed: download.speed))"
    }
}

struct Toast: View {
    var banner: Banner
    var close: () -> Void

    var body: some View {
        GlassPanel(tint: banner.isError ? Tone.critical.color : nil) {
            HStack(alignment: .top, spacing: DS.Space.m) {
                Image(systemName: banner.isError ? "exclamationmark.triangle.fill" : "checkmark.seal.fill")
                    .foregroundStyle(banner.isError ? Tone.critical.color : Tone.positive.color)
                    .font(.title3)
                Text(banner.text)
                    .font(.callout)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Button(action: close) { Image(systemName: "xmark") }
                    .buttonStyle(.borderless)
                    .foregroundStyle(.secondary)
            }
        }
    }
}

// MARK: - Toolbar server control (shared by panes)

struct ServerToolbarControl: View {
    @ObservedObject var state: AppState

    var body: some View {
        Menu {
            if state.status?.serverUp == true {
                Button("Restart Server", systemImage: "arrow.clockwise") { Task { await state.server("restart") } }
                Button("Stop Server", systemImage: "stop.fill") { Task { await state.server("stop") } }
            } else {
                Button("Start Server", systemImage: "play.fill") { Task { await state.server("start") } }
            }
        } label: {
            HStack(spacing: DS.Space.xs) {
                if state.serverBusy {
                    ProgressView().controlSize(.mini)
                } else {
                    StatusDot(tone: state.serverTone)
                }
                Text(state.status?.serverUp == true ? "Running" : (state.status == nil ? "…" : "Stopped"))
            }
        }
        .disabled(state.serverBusy)
        .help(state.serverState)
    }
}
