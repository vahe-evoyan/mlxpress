import AppKit
import SwiftUI

struct DiscoverView: View {
    @ObservedObject var state: AppState
    @State private var selection: String?

    var body: some View {
        Group {
            if let e = state.searchError {
                ContentUnavailableView("Search failed", systemImage: "wifi.exclamationmark", description: Text(e))
            } else if state.results.isEmpty && !state.searching {
                ContentUnavailableView.search(text: state.query)
            } else {
                List(state.results, selection: $selection) { r in
                    ResultRow(result: r).tag(r.id)
                }
                .listStyle(.inset)
                .overlay {
                    if state.searching && state.results.isEmpty { ProgressView() }
                }
                .safeAreaInset(edge: .bottom) { Color.clear.frame(height: state.download == nil ? 0 : 90) }
            }
        }
        .navigationTitle("Discover")
        .navigationSubtitle("MLX builds on Hugging Face, most downloaded first")
        .searchable(text: $state.query, placement: .toolbar, prompt: "Search models, e.g. qwen coder 4bit")
        .onSubmit(of: .search) { Task { await state.search() } }
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                ServerToolbarControl(state: state)
            }
        }
        .inspector(isPresented: Binding(get: { selection != nil }, set: { if !$0 { selection = nil } })) {
            Group {
                if let id = selection {
                    ModelInspector(state: state, id: id)
                }
            }
            .inspectorColumnWidth(min: 320, ideal: 380, max: 480)
        }
    }
}

struct ResultRow: View {
    var result: SearchResult

    var body: some View {
        HStack(spacing: DS.Space.m) {
            ModelGlyph(id: result.id, size: 32)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(Fmt.name(result.id)).lineLimit(1)
                HStack(spacing: DS.Space.s) {
                    Text(Fmt.org(result.id))
                    Label(Fmt.count(result.downloads), systemImage: "arrow.down.circle")
                    Label(Fmt.date(result.lastModified), systemImage: "calendar")
                }
                .labelStyle(.titleAndIcon)
                .font(.dsCaption)
                .foregroundStyle(.secondary)
            }
            Spacer()
            if result.gated {
                Image(systemName: "lock.fill").foregroundStyle(.secondary)
                    .help("Gated: accept the terms on Hugging Face first")
            }
            if result.local {
                if result.partial {
                    Tag(text: "Incomplete", tone: .caution)
                } else {
                    Tag(text: "In Library", tone: .positive, icon: "checkmark")
                }
            }
        }
        .padding(.vertical, DS.Space.xs)
    }
}

struct ModelInspector: View {
    @ObservedObject var state: AppState
    var id: String
    @State private var confirmRisky = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                HStack(spacing: DS.Space.m) {
                    ModelGlyph(id: id, size: 52)
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        Text(Fmt.name(id)).font(.dsTitle).lineLimit(2).textSelection(.enabled)
                        Link(destination: URL(string: "https://huggingface.co/\(id)")!) {
                            Label(Fmt.org(id), systemImage: "arrow.up.right.square")
                        }
                        .font(.dsCaption)
                    }
                }

                if let info = state.infos[id] {
                    verdict(info)
                    primaryAction(info)
                    facts(info)
                    Text(
                        "Downloads go to the Hugging Face cache, are added to OpenCode and tested automatically. Restart OpenCode to see new models."
                    )
                    .font(.dsCaption)
                    .foregroundStyle(.secondary)
                } else if let e = state.infoErrors[id] {
                    Label(e, systemImage: "exclamationmark.triangle").foregroundStyle(Tone.critical.color)
                } else {
                    HStack(spacing: DS.Space.s) {
                        ProgressView().controlSize(.small)
                        Text("Checking size and compatibility…").foregroundStyle(.secondary)
                    }
                }
            }
            .padding(DS.Space.l)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .task(id: id) { await state.loadInfo(id) }
    }

    /// The two questions that matter, answered up front.
    private func verdict(_ i: ModelInfo) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            SupportTag(info: i)
            FitTag(info: i)
            if i.gated {
                Tag(text: "Gated — accept terms on Hugging Face", tone: .caution, icon: "lock.fill")
            }
        }
    }

    private var downloadingThis: Bool { state.download?.id == id }
    private var otherDownload: Bool { state.download != nil && !downloadingThis }

    @ViewBuilder
    private func primaryAction(_ i: ModelInfo) -> some View {
        let risky = (i.supportKnown && !i.supported) || i.fit == "no"
        VStack(alignment: .leading, spacing: DS.Space.s) {
            if downloadingThis {
                ProgressView(value: state.download?.fraction ?? 0)
                Button("Stop Download", systemImage: "stop.fill") { state.cancelPull() }
                    .buttonStyle(.glass)
            } else if i.local && !i.partial {
                Label("In your library", systemImage: "checkmark.circle.fill")
                    .foregroundStyle(Tone.positive.color)
                if !i.inOpencode {
                    Button("Add to OpenCode", systemImage: "plus") {
                        Task { await state.setOpenCode(id, true) }
                    }
                    .buttonStyle(.glassProminent)
                }
            } else {
                Button {
                    if risky { confirmRisky = true } else { state.pull(id) }
                } label: {
                    Label(
                        i.partial ? "Resume Download" : "Download · \(Fmt.bytes(i.size))",
                        systemImage: "arrow.down.circle.fill"
                    )
                    .frame(maxWidth: .infinity)
                }
                .buttonStyle(.glassProminent)
                .tint(risky ? Tone.caution.color : .accentColor)
                .controlSize(.large)
                .disabled(otherDownload)
                if otherDownload {
                    Text("Another download is running.").font(.dsCaption).foregroundStyle(.secondary)
                }
            }
        }
        .alert("Download anyway?", isPresented: $confirmRisky) {
            Button("Download") { state.pull(id) }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text(riskText(i))
        }
    }

    private func facts(_ i: ModelInfo) -> some View {
        Card(padding: DS.Space.m) {
            Grid(alignment: .leading, horizontalSpacing: DS.Space.m, verticalSpacing: DS.Space.s) {
                FactRow(label: "Size") { Text("\(Fmt.bytes(i.size)) · \(i.files) files") }
                FactRow(label: "Architecture") {
                    Text(i.modelType.isEmpty ? "—" : i.modelType).font(.body.monospaced())
                }
                FactRow(label: "Quantization") { Text(i.bits > 0 ? "\(i.bits)-bit" : "—") }
                FactRow(label: "Context") {
                    Text(i.context > 0 ? i.context.formatted() + " tokens" : "—")
                }
                FactRow(label: "Updated") { Text(Fmt.date(i.lastModified)) }
            }
            .font(.callout)
        }
    }

    private func riskText(_ i: ModelInfo) -> String {
        var parts: [String] = []
        if i.supportKnown && !i.supported {
            parts.append(
                "Your mlx-lm can't run the \(i.modelType) architecture yet, so the server will fail to load it until mlx-lm is upgraded."
            )
        }
        if i.fit == "no" {
            parts.append("The weights alone need about \(Fmt.bytes(i.size)) of memory, more than this Mac can spare.")
        }
        return parts.joined(separator: "\n\n")
    }
}
