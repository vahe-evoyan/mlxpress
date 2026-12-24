import Foundation
import Testing

@testable import MLXpress

@Test func decodesEngineContracts() throws {
    let list = Data(
        #"[{"id":"org/v1.2","size":5000000000,"partial":false,"in_opencode":true,"server_default":false}]"#.utf8)
    let models = try Engine.decoder.decode([LocalModel].self, from: list)
    #expect(
        models == [
            LocalModel(id: "org/v1.2", size: 5_000_000_000, partial: false, inOpencode: true, serverDefault: false)
        ])

    let result = Data(
        #"{"id":"org/v1.2","ok":false,"chat_ok":true,"tool_ok":false,"reply":"ready","reasoning":false,"seconds":1.2,"error":"no tool"}"#
            .utf8)
    let smoke = try Engine.decoder.decode(TestResult.self, from: result)
    #expect(smoke.chatOk && !smoke.toolOk)
    #expect(smoke.error == "no tool")
}

@Test @MainActor func deliversFinalEventBeforeExit() async throws {
    let script = #"""
        printf '%s\n' '{"event":"start","id":"org/m","total":250}'
        printf '%s' '{"event":"err'
        printf '%s' 'or","id":"org/m","error":"disk full"}'
        exit 7
        """#
    var events: [PullEvent] = []
    let status = try await withCheckedThrowingContinuation { continuation in
        do {
            try Engine.stream(
                PullEvent.self, ["-c", script], executable: URL(fileURLWithPath: "/bin/sh"),
                receive: { events.append($0) },
                finished: { continuation.resume(returning: $0) }
            )
        } catch {
            continuation.resume(throwing: error)
        }
    }
    #expect(status == 7)
    #expect(events.map(\.event) == ["start", "error"])
    #expect(events.first?.total == 250)
    #expect(events.last?.error == "disk full")
}

@Test func displayValues() {
    #expect(Fmt.name("org/m.v2") == "m.v2")
    #expect(Fmt.org("org/m.v2") == "org")
    #expect(Fmt.name("standalone") == "standalone")
    #expect(Fmt.org("standalone").isEmpty)
    #expect(Fmt.eta(left: 3600, speed: 1) == "1h 00m")
    #expect(Fmt.eta(left: 100, speed: 0) == "—")
    #expect(DownloadState(id: "m", done: 10, total: 0).fraction == 0)
    #expect(DownloadState(id: "m", done: 105, total: 100).fraction == 1)
}
