import Foundation

enum Fmt {
    static func bytes(_ n: Int64) -> String {
        let d = Double(n)
        switch n {
        case 1_000_000_000...: return String(format: "%.1f GB", d / 1e9)
        case 1_000_000...: return String(format: "%.0f MB", d / 1e6)
        case 1_000...: return String(format: "%.0f kB", d / 1e3)
        default: return "\(n) B"
        }
    }

    static func count(_ n: Int) -> String {
        switch n {
        case 1_000_000...: return String(format: "%.1fM", Double(n) / 1e6)
        case 1_000...: return String(format: "%.1fk", Double(n) / 1e3)
        default: return "\(n)"
        }
    }

    static func eta(left: Int64, speed: Double) -> String {
        guard speed > 0, left > 0 else { return "—" }
        let s = Int(Double(left) / speed)
        if s >= 3600 { return String(format: "%dh %02dm", s / 3600, (s % 3600) / 60) }
        return String(format: "%dm %02ds", s / 60, s % 60)
    }

    static func date(_ iso: String) -> String { String(iso.prefix(10)) }

    static func org(_ id: String) -> String {
        guard let i = id.firstIndex(of: "/") else { return "" }
        return String(id[..<i])
    }

    static func name(_ id: String) -> String {
        guard let i = id.firstIndex(of: "/") else { return id }
        return String(id[id.index(after: i)...])
    }
}
