import Foundation

/// One resident helper. The only transport between WebKit's host and the agent
/// is a pair of anonymous pipes. Never log request bodies, results, or stderr.
@MainActor
final class AgentPipe {
    typealias Reply = (Any?, String?) -> Void
    var onEvent: ((String, Any) -> Void)?
    var onFailure: ((String) -> Void)?

    private var child: Process?
    private var input: FileHandle?
    private var pending: [String: Reply] = [:]
    private let writer = DispatchQueue(label: "com.circle.desktop.pipe.write")
    private var generation = UUID()
    private var sequence: UInt64 = 0
    private static let maxBytes = 64 * 1024 * 1024
    // Match the Go helper's inbound line limit, including the newline.
    private static let maxRequestBytes = 2 * 1024 * 1024

    func start(reconnectingTo origin: String? = nil) throws {
        guard child == nil else { return }
        let helpers = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers")
        let process = Process(), requests = Pipe(), responses = Pipe()
        process.executableURL = helpers.appendingPathComponent("circle")
        var environment = ProcessInfo.processInfo.environment
        // Never allow a development storage override in the macOS bundle.
        environment.removeValue(forKey: "CIRCLE_HOME")
        environment["CIRCLE_RECONNECT_ORIGIN"] = origin
        environment["CIRCLE_RELAY_PATH"] = helpers.appendingPathComponent("relay").path
        process.environment = environment
        process.standardInput = requests
        process.standardOutput = responses
        process.standardError = FileHandle.nullDevice
        try process.run()
        child = process
        input = requests.fileHandleForWriting
        let current = generation, source = responses.fileHandleForReading
        let maxBytes = Self.maxBytes
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var buffer = Data()
            // Scan each chunk once, even when a large image spans many reads.
            while true {
                let chunk = source.availableData
                if chunk.isEmpty { break }
                var start = chunk.startIndex
                for end in chunk.indices where chunk[end] == 10 {
                    buffer.append(contentsOf: chunk[start..<end])
                    start = chunk.index(after: end)
                    guard !buffer.isEmpty else { continue }
                    guard buffer.count <= maxBytes else { break }
                    let message = buffer
                    buffer = Data()
                    DispatchQueue.main.async { [weak self] in
                        self?.receive(message, generation: current)
                    }
                }
                buffer.append(contentsOf: chunk[start...])
                if buffer.count > maxBytes { break }
            }
            DispatchQueue.main.async { [weak self] in
                self?.failed(generation: current)
            }
        }
    }

    func call(_ method: String, params: [String: Any], reply: @escaping Reply) {
        guard let input, child?.isRunning == true else {
            reply(nil, "The local agent is offline.")
            return
        }
        guard !method.isEmpty, method.utf8.count <= 100, pending.count < 64 else {
            reply(nil, "The local agent cannot accept this request right now.")
            return
        }
        sequence += 1
        let id = String(sequence), current = generation
        let request: [String: Any] = ["id": id, "method": method, "params": params]
        guard JSONSerialization.isValidJSONObject(request),
              var bytes = try? JSONSerialization.data(withJSONObject: request),
              bytes.count < Self.maxRequestBytes else {
            reply(nil, "The request is too large or could not be encoded.")
            return
        }
        bytes.append(10)
        pending[id] = reply
        writer.async { [weak self, bytes] in
            do { try input.write(contentsOf: bytes) }
            catch {
                DispatchQueue.main.async { [weak self] in
                    self?.failed(generation: current)
                }
            }
        }
        // Never replay a timed-out decision. The agent may already have acted.
        DispatchQueue.main.asyncAfter(deadline: .now() + 600) { [weak self] in
            self?.pending.removeValue(forKey: id)?(nil, "No response yet. Check Activity before trying again.")
        }
    }

    private func receive(_ bytes: Data, generation current: UUID) {
        guard current == generation else { return }
        guard let message = (try? JSONSerialization.jsonObject(with: bytes)) as? [String: Any] else {
            failed(generation: current)
            return
        }
        if let event = message["event"] as? String {
            onEvent?(event, message["data"] ?? NSNull())
            return
        }
        guard let id = message["id"] as? String, let reply = pending.removeValue(forKey: id) else { return }
        if let error = message["error"], !(error is NSNull), error as? String != "" {
            let text = (error as? String) ?? ((error as? [String: Any])?["message"] as? String)
            reply(nil, text ?? "The agent could not complete this request.")
        } else {
            reply(message["result"] ?? NSNull(), nil)
        }
    }

    private func failed(generation current: UUID) {
        guard current == generation else { return }
        stop()
        onFailure?("The local agent stopped. Reopen it and check Activity before repeating a decision.")
    }

    func stop() {
        generation = UUID()
        let pipe = input
        input = nil
        writer.async { try? pipe?.close() }
        if let child, child.isRunning { child.terminate() }
        child = nil
        let callbacks = Array(pending.values)
        pending.removeAll()
        callbacks.forEach { $0(nil, "Connection closed. Check Activity before trying again.") }
    }
}
