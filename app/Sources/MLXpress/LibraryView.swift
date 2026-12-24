import AppKit
import SwiftUI

struct LibraryView: View {
    @ObservedObject var state: AppState
    @Binding var pane: Pane?
    @State private var confirmDelete: LocalModel?

    var body: some View {
        Group {
            if state.local.isEmpty {
                ContentUnavailableView {
                    Label("No models yet", systemImage: "square.stack.3d.up.slash")
                } description: {
                    Text("Find an MLX model that fits this Mac and download it with one click.")
                } actions: {
                    Button("Discover Models") { pane = .discover }
                        .buttonStyle(.glassProminent)
                }
            } else {
                ScrollView {
                    LazyVStack(spacing: DS.Space.m) {
                        ForEach(state.local) { m in
                            ModelCard(state: state, model: m) { confirmDelete = m }
                        }
                    }
                    .padding(DS.Space.xl)
                    .padding(.bottom, 120)  // room for the floating layer
                    .frame(maxWidth: DS.Layout.contentMaxWidth)
                    .frame(maxWidth: .infinity)
                }
            }
        }
        .navigationTitle("Library")
        .navigationSubtitle(subtitle)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button("Refresh", systemImage: "arrow.clockwise") {
                    Task { await state.refreshLocal() }
                }
            }
            ToolbarItem(placement: .primaryAction) {
                ServerToolbarControl(state: state)
            }
        }
        .confirmationDialog(
            "Delete \(confirmDelete.map { Fmt.name($0.id) } ?? "")?",
            isPresented: Binding(get: { confirmDelete != nil }, set: { if !$0 { confirmDelete = nil } }),
            presenting: confirmDelete
        ) { m in
            Button("Delete \(Fmt.bytes(m.size))", role: .destructive) {
                Task { await state.delete(m.id) }
            }
        } message: { _ in
            Text("Removes the files from disk and the model from OpenCode.")
        }
    }

    private var subtitle: String {
        let total = state.local.reduce(Int64(0)) { $0 + $1.size }
        let n = state.local.count
        return "\(n) model\(n == 1 ? "" : "s") · \(Fmt.bytes(total))"
    }
}

struct ModelCard: View {
    @ObservedObject var state: AppState
    var model: LocalModel
    var onDelete: () -> Void

    private var busy: Bool { state.busy.contains(model.id) }
    private var testing: Bool { state.testing.contains(model.id) }
    private var downloadingThis: Bool { state.download?.id == model.id }

    var body: some View {
        Card {
            VStack(alignment: .leading, spacing: DS.Space.m) {
                HStack(spacing: DS.Space.m) {
                    ModelGlyph(id: model.id)
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        Text(Fmt.name(model.id)).font(.dsHeadline).lineLimit(1)
                        Text("\(Fmt.org(model.id)) · \(Fmt.bytes(model.size))")
                            .font(.dsCaption)
                            .foregroundStyle(.secondary)
                    }
                    Spacer(minLength: DS.Space.m)
                    statusTags
                }

                Divider().opacity(0.5)

                HStack(spacing: DS.Space.m) {
                    Toggle(
                        isOn: Binding(
                            get: { model.inOpencode },
                            set: { on in Task { await state.setOpenCode(model.id, on) } }
                        )
                    ) {
                        Text("Available in OpenCode")
                    }
                    .toggleStyle(.switch)
                    .controlSize(.small)
                    .disabled(model.partial || busy)
                    .help("Restart OpenCode after changing")

                    Spacer()

                    if let t = state.tests[model.id] {
                        TestSummary(result: t)
                    }

                    Button {
                        Task { await state.test(model.id) }
                    } label: {
                        if testing {
                            HStack(spacing: DS.Space.xs) {
                                ProgressView().controlSize(.mini)
                                Text("Testing")
                            }
                        } else {
                            Label("Test", systemImage: "checkmark.bubble")
                        }
                    }
                    .disabled(model.partial || testing || state.status?.serverUp != true)
                    .help("Send a chat and a tool call through the MLX server")

                    Menu {
                        Button("Set as Server Default", systemImage: "star") {
                            Task { await state.setDefault(model.id) }
                        }
                        .disabled(model.partial || model.serverDefault)
                        if model.partial {
                            Button("Resume Download", systemImage: "arrow.down.circle") { state.pull(model.id) }
                                .disabled(state.download != nil)
                        }
                        Button("Open on Hugging Face", systemImage: "safari") {
                            NSWorkspace.shared.open(URL(string: "https://huggingface.co/\(model.id)")!)
                        }
                        Button("Copy Model ID", systemImage: "doc.on.doc") {
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(model.id, forType: .string)
                        }
                        Divider()
                        Button("Delete…", systemImage: "trash", role: .destructive, action: onDelete)
                            .disabled(model.serverDefault || downloadingThis)
                    } label: {
                        Image(systemName: "ellipsis")
                    }
                    .menuIndicator(.hidden)
                    .fixedSize()
                }
            }
        }
        .opacity(busy ? 0.6 : 1)
        .animation(.easeInOut(duration: 0.2), value: busy)
    }

    @ViewBuilder
    private var statusTags: some View {
        HStack(spacing: DS.Space.xs) {
            if model.serverDefault {
                Tag(text: "Default", tone: .accent, icon: "star.fill")
            }
            if downloadingThis {
                Tag(text: "Downloading", tone: .info, icon: "arrow.down")
            } else if model.partial {
                Tag(text: "Incomplete", tone: .caution, icon: "exclamationmark.circle")
            }
            if model.inOpencode {
                Tag(text: "OpenCode", tone: .positive, icon: "chevron.left.forwardslash.chevron.right")
            }
        }
    }
}
