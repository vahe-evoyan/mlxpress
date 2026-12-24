import AppKit
import SwiftUI

/// First-run welcome: installs MLX-LM through `mlxpress setup` and shows each step.
struct SetupView: View {
    @ObservedObject var state: AppState

    private var setup: SetupProgress { state.setup }
    private var metalFailed: Bool { setup.steps.first { $0.id == "metal" }?.state == "failed" }
    private var uvMissing: Bool { setup.steps.first { $0.id == "uv" }?.state == "failed" }

    var body: some View {
        VStack(spacing: DS.Space.xl) {
            VStack(spacing: DS.Space.s) {
                Image(nsImage: NSApp.applicationIconImage)
                    .resizable()
                    .frame(width: 96, height: 96)
                Text("Welcome to MLXpress").font(.dsLargeTitle)
                Text(
                    "Run open models on this Mac's GPU and use them from OpenCode. First, MLXpress installs MLX-LM, Apple's runtime for these models. It takes a few minutes and needs no administrator password."
                )
                .font(.callout)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 460)
            }

            Card {
                VStack(alignment: .leading, spacing: DS.Space.m) {
                    ForEach(setup.steps) { step in
                        StepRow(step: step)
                    }
                    if setup.running, !setup.log.isEmpty {
                        Text(setup.log)
                            .font(.caption.monospaced())
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
            }
            .frame(maxWidth: 480)

            if let error = setup.error {
                VStack(spacing: DS.Space.s) {
                    Text(error)
                        .font(.callout)
                        .foregroundStyle(Tone.critical.color)
                        .multilineTextAlignment(.center)
                        .textSelection(.enabled)
                    if uvMissing {
                        HStack(spacing: DS.Space.s) {
                            Text("brew install uv").font(.callout.monospaced()).textSelection(.enabled)
                            Button("Copy") {
                                NSPasteboard.general.clearContents()
                                NSPasteboard.general.setString("brew install uv", forType: .string)
                            }
                            .buttonStyle(.borderless)
                        }
                    }
                }
                .frame(maxWidth: 480)
            } else if setup.finished, metalFailed {
                Text(
                    "MLX can't use a GPU on this Mac, so models won't run here. You can still browse and download them."
                )
                .font(.callout)
                .foregroundStyle(Tone.caution.color)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 480)
            }

            actions
        }
        .padding(DS.Space.xxl)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .frame(minWidth: 620, minHeight: 560)
    }

    @ViewBuilder private var actions: some View {
        if setup.running {
            ProgressView().controlSize(.small)
        } else if setup.finished {
            Button("Get Started") { state.finishSetup() }
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .keyboardShortcut(.defaultAction)
        } else {
            Button(setup.error == nil ? "Set Up MLXpress" : "Try Again") { state.runSetup() }
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .keyboardShortcut(.defaultAction)
        }
    }
}

private struct StepRow: View {
    var step: SetupStep

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
            icon.frame(width: 18)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(step.title).font(.callout.weight(.semibold))
                if !step.message.isEmpty {
                    Text(step.message)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                        .truncationMode(.middle)
                        .textSelection(.enabled)
                }
            }
            Spacer(minLength: 0)
        }
    }

    @ViewBuilder private var icon: some View {
        switch step.state {
        case "running": ProgressView().controlSize(.mini)
        case "ok": Image(systemName: "checkmark.circle.fill").foregroundStyle(Tone.positive.color)
        case "skipped": Image(systemName: "minus.circle").foregroundStyle(.secondary)
        case "failed": Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(Tone.caution.color)
        default: Image(systemName: "circle").foregroundStyle(.tertiary)
        }
    }
}
