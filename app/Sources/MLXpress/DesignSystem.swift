import SwiftUI

// MARK: - MLXpress design system
//
// Principles (following Apple's Liquid Glass guidance):
// • Glass is for the *control layer* that floats above content: sidebar,
//   toolbar (both automatic), and our floating download bar and toasts.
// • Content (model cards, facts, metrics) stays on solid, quiet surfaces so
//   it remains legible; never stack glass on glass.
// • Shapes are concentric: inner radii = outer radius − padding.
// • Color carries meaning only through `Tone`; everything else is neutral.

enum DS {
    enum Space {
        static let xxs: CGFloat = 2
        static let xs: CGFloat = 4
        static let s: CGFloat = 8
        static let m: CGFloat = 12
        static let l: CGFloat = 16
        static let xl: CGFloat = 24
        static let xxl: CGFloat = 32
    }

    enum Radius {
        static let s: CGFloat = 6
        static let m: CGFloat = 10
        static let l: CGFloat = 16
        static let xl: CGFloat = 22
    }

    enum Layout {
        static let contentMaxWidth: CGFloat = 900
        static let floatingMaxWidth: CGFloat = 620
        static let glyph: CGFloat = 40
    }
}

/// Semantic colors. Use these instead of raw colors.
enum Tone {
    case neutral, accent, positive, caution, critical, info

    var color: Color {
        switch self {
        case .neutral: return .secondary
        case .accent: return .accentColor
        case .positive: return .green
        case .caution: return .orange
        case .critical: return .red
        case .info: return .blue
        }
    }
}

extension Font {
    static let dsLargeTitle = Font.system(.largeTitle, design: .rounded).weight(.bold)
    static let dsTitle = Font.system(.title2, design: .rounded).weight(.semibold)
    static let dsHeadline = Font.system(.headline, design: .rounded)
    static let dsBody = Font.body
    static let dsCaption = Font.caption
    static let dsMetric = Font.system(.title3, design: .rounded).weight(.semibold).monospacedDigit()
}

// MARK: - Surfaces

/// Solid content surface (not glass).
struct Card<Content: View>: View {
    var padding: CGFloat = DS.Space.l
    @ViewBuilder var content: Content

    var body: some View {
        content
            .padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous)
                    .fill(Color(nsColor: .controlBackgroundColor))
            )
            .overlay(
                RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous)
                    .strokeBorder(Color.primary.opacity(0.07))
            )
    }
}

/// Floating glass surface for the control layer.
struct GlassPanel<Content: View>: View {
    var tint: Color? = nil
    @ViewBuilder var content: Content

    var body: some View {
        content
            .padding(.horizontal, DS.Space.l)
            .padding(.vertical, DS.Space.m)
            .frame(maxWidth: DS.Layout.floatingMaxWidth)
            .glassEffect(
                tint.map { .regular.tint($0.opacity(0.22)) } ?? .regular,
                in: .rect(cornerRadius: DS.Radius.xl, style: .continuous))
    }
}

// MARK: - Atoms

/// Small tinted capsule label.
struct Tag: View {
    var text: String
    var tone: Tone = .neutral
    var icon: String? = nil

    var body: some View {
        HStack(spacing: DS.Space.xs) {
            if let icon { Image(systemName: icon).imageScale(.small) }
            Text(text)
        }
        .font(.caption.weight(.medium))
        .padding(.horizontal, DS.Space.s)
        .padding(.vertical, 3)
        .background(tone.color.opacity(0.14), in: Capsule())
        .foregroundStyle(tone.color)
    }
}

/// Dot + label, for server state.
struct StatusDot: View {
    var tone: Tone
    var pulsing = false
    @State private var pulse = false

    var body: some View {
        ZStack {
            if pulsing {
                Circle()
                    .fill(tone.color.opacity(0.35))
                    .frame(width: 16, height: 16)
                    .scaleEffect(pulse ? 1 : 0.5)
                    .opacity(pulse ? 0 : 1)
                    .animation(.easeOut(duration: 1.4).repeatForever(autoreverses: false), value: pulse)
            }
            Circle().fill(tone.color).frame(width: 8, height: 8)
        }
        .frame(width: 16, height: 16)
        .onAppear { pulse = pulsing }
    }
}

struct SectionHeader<Trailing: View>: View {
    var title: String
    var subtitle: String? = nil
    @ViewBuilder var trailing: Trailing

    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(title).font(.dsHeadline)
                if let subtitle {
                    Text(subtitle).font(.dsCaption).foregroundStyle(.secondary)
                }
            }
            Spacer()
            trailing
        }
    }
}

extension SectionHeader where Trailing == EmptyView {
    init(title: String, subtitle: String? = nil) {
        self.init(title: title, subtitle: subtitle) { EmptyView() }
    }
}

struct MetricTile: View {
    var title: String
    var value: String
    var icon: String
    var tone: Tone = .neutral

    var body: some View {
        Card(padding: DS.Space.m) {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                Image(systemName: icon)
                    .font(.title3)
                    .foregroundStyle(tone == .neutral ? Color.accentColor : tone.color)
                Text(value).font(.dsMetric).lineLimit(1).minimumScaleFactor(0.7)
                Text(title).font(.dsCaption).foregroundStyle(.secondary)
            }
        }
    }
}

/// Key/value row for fact sheets.
struct FactRow<Value: View>: View {
    var label: String
    @ViewBuilder var value: Value

    var body: some View {
        GridRow(alignment: .firstTextBaseline) {
            Text(label)
                .foregroundStyle(.secondary)
                .gridColumnAlignment(.trailing)
            value.gridColumnAlignment(.leading)
        }
    }
}

/// Colored monogram identifying a model family; same family → same color.
struct ModelGlyph: View {
    var id: String
    var size: CGFloat = DS.Layout.glyph

    var body: some View {
        let hue = Self.hue(for: family)
        RoundedRectangle(cornerRadius: size * 0.28, style: .continuous)
            .fill(
                LinearGradient(
                    colors: [
                        Color(hue: hue, saturation: 0.50, brightness: 0.92),
                        Color(hue: (hue + 0.07).truncatingRemainder(dividingBy: 1), saturation: 0.72, brightness: 0.62),
                    ],
                    startPoint: .topLeading, endPoint: .bottomTrailing)
            )
            .overlay(
                Text(monogram)
                    .font(.system(size: size * 0.40, weight: .bold, design: .rounded))
                    .foregroundStyle(.white)
                    .shadow(color: .black.opacity(0.15), radius: 1, y: 1)
            )
            .overlay(
                RoundedRectangle(cornerRadius: size * 0.28, style: .continuous)
                    .strokeBorder(.white.opacity(0.18))
            )
            .frame(width: size, height: size)
    }

    private var family: String {
        let name = Fmt.name(id).lowercased()
        let letters = name.prefix { $0.isLetter }
        return letters.isEmpty ? name : String(letters)
    }

    private var monogram: String {
        let f = family
        return String(f.prefix(1)).uppercased() + String(f.dropFirst().prefix(1))
    }

    /// Stable hash (String.hashValue is randomized per launch).
    static func hue(for s: String) -> Double {
        var h: UInt32 = 5381
        for u in s.unicodeScalars { h = (h &<< 5) &+ h &+ u.value }
        return Double(h % 360) / 360
    }
}

// MARK: - Model-specific

struct SupportTag: View {
    var info: ModelInfo

    var body: some View {
        if !info.supportKnown {
            Tag(text: "Unknown", tone: .neutral, icon: "questionmark.circle")
        } else if info.supported {
            Tag(text: "Runs on mlx-lm \(versionLabel)", tone: .positive, icon: "checkmark.circle.fill")
        } else {
            Tag(text: "Needs a newer mlx-lm", tone: .critical, icon: "xmark.circle.fill")
        }
    }

    private var versionLabel: String {
        info.supportMsg.components(separatedBy: " ").last { $0.first?.isNumber == true } ?? ""
    }
}

struct FitTag: View {
    var info: ModelInfo

    var body: some View {
        let pct = info.ram > 0 ? Int(Double(info.size) / Double(info.ram) * 100) : 0
        switch info.fit {
        case "ok": Tag(text: "Fits · \(pct)% of RAM", tone: .positive, icon: "memorychip")
        case "tight": Tag(text: "Tight · \(pct)% of RAM", tone: .caution, icon: "memorychip")
        case "no": Tag(text: "Won't fit · \(pct)% of RAM", tone: .critical, icon: "memorychip")
        default: Tag(text: "Memory unknown", tone: .neutral, icon: "memorychip")
        }
    }
}

struct TestSummary: View {
    var result: TestResult

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Tag(
                text: "Chat", tone: result.chatOk ? .positive : .critical,
                icon: result.chatOk ? "checkmark" : "xmark")
            Tag(
                text: "Tool calls", tone: result.toolOk ? .positive : .critical,
                icon: result.toolOk ? "checkmark" : "xmark")
            if result.reasoning {
                Tag(text: "Reasoning", tone: .info, icon: "brain")
            }
            Text("\(Int(result.seconds)) s").font(.dsCaption).foregroundStyle(.secondary)
            if let e = result.error {
                Text(e).font(.dsCaption).foregroundStyle(Tone.critical.color).lineLimit(1).help(e)
            }
        }
    }
}
