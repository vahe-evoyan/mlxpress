import AppKit
import SwiftUI

struct ServerView: View {
    @ObservedObject var state: AppState

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.xl) {
                hero
                metrics
                defaultModel
                files
            }
            .padding(DS.Space.xl)
            .padding(.bottom, 120)
            .frame(maxWidth: DS.Layout.contentMaxWidth)
            .frame(maxWidth: .infinity)
        }
        .navigationTitle("Server")
        .navigationSubtitle(state.status?.serverUrl ?? "")
    }

    private var hero: some View {
        Card(padding: DS.Space.xl) {
            HStack(spacing: DS.Space.l) {
                ZStack {
                    Circle().fill(state.serverTone.color.opacity(0.15)).frame(width: 64, height: 64)
                    Image(systemName: state.status?.serverUp == true ? "bolt.fill" : "bolt.slash.fill")
                        .font(.system(size: 26, weight: .semibold))
                        .foregroundStyle(state.serverTone.color)
                        .symbolEffect(.pulse, isActive: state.serverBusy)
                }
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(state.serverState).font(.dsTitle)
                    Text(
                        state.status?.serverUp == true
                            ? "OpenCode can reach your local models at \(state.status?.serverUrl ?? "")/v1"
                            : "Start the server to use local models from OpenCode."
                    )
                    .foregroundStyle(.secondary)
                }
                Spacer()
                GlassEffectContainer(spacing: DS.Space.s) {
                    HStack(spacing: DS.Space.s) {
                        if state.status?.serverUp == true {
                            Button("Restart", systemImage: "arrow.clockwise") { Task { await state.server("restart") } }
                                .buttonStyle(.glass)
                            Button("Stop", systemImage: "stop.fill") { Task { await state.server("stop") } }
                                .buttonStyle(.glass)
                        } else {
                            Button("Start", systemImage: "play.fill") { Task { await state.server("start") } }
                                .buttonStyle(.glassProminent)
                        }
                    }
                }
                .disabled(state.serverBusy)
                .controlSize(.large)
            }
        }
    }

    private var metrics: some View {
        let s = state.status
        let total = state.local.reduce(Int64(0)) { $0 + $1.size }
        return Grid(horizontalSpacing: DS.Space.m, verticalSpacing: DS.Space.m) {
            GridRow {
                MetricTile(title: "mlx-lm", value: s?.mlxLmVersion ?? "—", icon: "cpu")
                MetricTile(title: "Memory", value: s.map { Fmt.bytes($0.ram) } ?? "—", icon: "memorychip")
                MetricTile(title: "Disk free", value: s.map { Fmt.bytes($0.diskFree) } ?? "—", icon: "internaldrive")
                MetricTile(title: "\(state.local.count) models", value: Fmt.bytes(total), icon: "square.stack.3d.up")
            }
        }
    }

    private var defaultModel: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            SectionHeader(
                title: "Default model",
                subtitle: "Loaded when the server starts. Any downloaded model can still be requested by name.")
            Card {
                HStack(spacing: DS.Space.m) {
                    if let d = state.status?.defaultModel, !d.isEmpty {
                        ModelGlyph(id: d, size: 32)
                    }
                    Picker(
                        "Default model",
                        selection: Binding(
                            get: { state.status?.defaultModel ?? "" },
                            set: { id in
                                guard !id.isEmpty, id != state.status?.defaultModel else { return }
                                Task { await state.setDefault(id) }
                            }
                        )
                    ) {
                        ForEach(state.readyModels) { m in
                            Text(m.id).tag(m.id)
                        }
                        if let d = state.status?.defaultModel, !state.readyModels.contains(where: { $0.id == d }) {
                            Text(d).tag(d)
                        }
                    }
                    .labelsHidden()
                    .disabled(state.serverBusy)
                    Text("Changing it restarts the server.")
                        .font(.dsCaption)
                        .foregroundStyle(.secondary)
                }
            }
        }
    }

    private var files: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            SectionHeader(title: "Files")
            Card(padding: DS.Space.m) {
                Grid(alignment: .leading, horizontalSpacing: DS.Space.m, verticalSpacing: DS.Space.s) {
                    pathRow("Server log", state.status?.logPath, open: true)
                    pathRow("Launch agent", state.status?.plistPath)
                    pathRow("OpenCode config", state.status?.opencodeConfig)
                    pathRow("Model cache", state.status?.hubDir)
                }
                .font(.callout)
            }
        }
    }

    private func pathRow(_ label: String, _ path: String?, open: Bool = false) -> some View {
        FactRow(label: label) {
            HStack(spacing: DS.Space.s) {
                Text(abbreviate(path ?? "—"))
                    .font(.callout.monospaced())
                    .textSelection(.enabled)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: DS.Space.s)
                if let path, !path.isEmpty {
                    if open {
                        Button("Open") { NSWorkspace.shared.open(URL(fileURLWithPath: path)) }
                            .controlSize(.small)
                    }
                    Button {
                        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
                    } label: {
                        Image(systemName: "folder")
                    }
                    .controlSize(.small)
                    .help("Show in Finder")
                }
            }
        }
    }

    private func abbreviate(_ p: String) -> String {
        p.replacingOccurrences(of: NSHomeDirectory(), with: "~")
    }
}
