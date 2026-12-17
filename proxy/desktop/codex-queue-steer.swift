import AppKit
import ApplicationServices

struct Request: Decodable {
    let action, thread, path, title: String
    let turn, text: String?
}

struct RolloutRow: Decodable {
    let type: String
    let payload: Payload

    struct Payload: Decodable {
        let id, originator, type, turn_id, root_turn_id: String?
    }
}

func finish(_ status: String, turn: String = "") -> Never {
    let data = try! JSONEncoder().encode(["status": status, "turn": turn])
    FileHandle.standardOutput.write(data)
    exit(0)
}

func currentTurn(_ request: Request) throws -> String? {
    guard request.path.hasPrefix("/"),
          URL(fileURLWithPath: request.path).lastPathComponent.hasSuffix("-\(request.thread).jsonl") else {
        return nil
    }
    let attributes = try FileManager.default.attributesOfItem(atPath: request.path)
    guard attributes[.type] as? FileAttributeType == .typeRegular,
          let owner = attributes[.ownerAccountID] as? NSNumber, owner.uint32Value == getuid(),
          let mode = attributes[.posixPermissions] as? NSNumber, mode.intValue & 0o022 == 0 else {
        return nil
    }
    let file = try FileHandle(forReadingFrom: URL(fileURLWithPath: request.path))
    defer { try? file.close() }
    let decoder = JSONDecoder()
    let first = try file.read(upToCount: 64 * 1024) ?? Data()
    guard let newline = first.firstIndex(of: 10),
          let meta = try? decoder.decode(RolloutRow.self, from: first.prefix(upTo: newline)),
          meta.type == "session_meta", meta.payload.id == request.thread,
          meta.payload.originator == "Codex Desktop" else { return nil }
    let end = try file.seekToEnd()
    let limit: UInt64 = 1024 * 1024
    let from = end > limit ? end - limit : 0
    try file.seek(toOffset: from)
    let tail = try file.read(upToCount: Int(limit)) ?? Data()
    let lines = tail.split(separator: 10, omittingEmptySubsequences: false).dropLast()
    var active: String?
    for line in lines.dropFirst(from == 0 ? 0 : 1) {
        // Avoid decoding the message payloads. Only lifecycle rows can change the active turn.
        guard line.range(of: Data("\"event_msg\"".utf8)) != nil,
              let row = try? decoder.decode(RolloutRow.self, from: line),
              row.type == "event_msg",
              let id = row.payload.turn_id,
              row.payload.root_turn_id == nil || row.payload.root_turn_id == id else { continue }
        switch row.payload.type {
        case "task_started", "turn_started": active = id
        case "task_complete", "turn_complete", "turn_aborted":
            if active == id { active = nil }
        default: break
        }
    }
    return active
}

func attribute(_ node: AXUIElement, _ key: String) -> CFTypeRef? {
    var value: CFTypeRef?
    return AXUIElementCopyAttributeValue(node, key as CFString, &value) == .success ? value : nil
}

func children(_ node: AXUIElement) -> [AXUIElement] {
    attribute(node, "AXChildren") as? [AXUIElement] ?? []
}

func name(_ node: AXUIElement) -> String {
    (attribute(node, "AXTitle") as? String) ?? (attribute(node, "AXDescription") as? String) ?? ""
}

func normalize(_ text: String) -> String {
    text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
}

func hasQueuePreview(_ node: AXUIElement, _ expected: String) -> Bool {
    guard attribute(node, "AXRole") as? String == "AXGroup" else { return false }
    let label = name(node)
    guard label.hasPrefix("预览排队中的") || label.lowercased().hasPrefix("preview queued") else {
        return false
    }
    return children(node).flatMap { [$0] + children($0) }.contains {
        guard let value = attribute($0, "AXValue") as? String else { return false }
        return normalize(value) == expected
    }
}

func focusedWindow(_ app: AXUIElement) -> AXUIElement? {
    guard let window = attribute(app, "AXFocusedWindow"),
          CFGetTypeID(window) == AXUIElementGetTypeID() else { return nil }
    return unsafeBitCast(window, to: AXUIElement.self)
}

func queueButton(_ root: AXUIElement, _ text: String) -> AXUIElement? {
    var stack = [(root, 0)]
    var matches = [AXUIElement]()
    var running = 0
    var visited = 0
    while let (node, depth) = stack.popLast() {
        visited += 1
        if visited > 12000 { return nil }
        if depth > 58 { continue }
        let items = children(node)
        if attribute(node, "AXRole") as? String == "AXButton",
           ["停止", "Stop", "Stop generating"].contains(name(node)),
           attribute(node, "AXEnabled") as? Bool == true { running += 1 }
        if items.contains(where: { hasQueuePreview($0, text) }) {
            matches += items.filter {
                attribute($0, "AXRole") as? String == "AXButton" &&
                    ["引导", "Steer"].contains(name($0)) &&
                    attribute($0, "AXEnabled") as? Bool == true
            }
        }
        stack.append(contentsOf: items.map { ($0, depth + 1) })
    }
    return running == 1 && matches.count == 1 ? matches[0] : nil
}

let input = FileHandle.standardInput.readData(ofLength: 64 * 1024)
guard let request = try? JSONDecoder().decode(Request.self, from: input),
      UUID(uuidString: request.thread) != nil else { finish("unavailable") }
guard AXIsProcessTrusted(),
      let desktop = NSRunningApplication.runningApplications(withBundleIdentifier: "com.openai.codex").first
else { finish("unavailable") }
guard let active = try? currentTurn(request), UUID(uuidString: active) != nil else { finish("inactive") }
if request.action == "probe" { finish("active", turn: active) }
guard request.action == "steer", request.turn == active,
      let text = request.text, !normalize(text).isEmpty,
      let desktopURL = desktop.bundleURL,
      let link = URL(string: "codex://threads/\(request.thread)") else { finish("changed") }

// Dispatch to the existing Desktop UI. The native queue row remains owned by Desktop.
let configuration = NSWorkspace.OpenConfiguration()
configuration.activates = false
configuration.addsToRecentItems = false
var didOpen = false
var completedOpen = false
NSWorkspace.shared.open([link], withApplicationAt: desktopURL, configuration: configuration) { _, error in
    didOpen = error == nil
    completedOpen = true
}
let deadline = Date().addingTimeInterval(3)
while !completedOpen && Date() < deadline {
    RunLoop.current.run(until: Date().addingTimeInterval(0.05))
}
guard didOpen else { finish("unavailable") }
RunLoop.current.run(until: Date().addingTimeInterval(0.35))

let app = AXUIElementCreateApplication(desktop.processIdentifier)
AXUIElementSetMessagingTimeout(app, 0.4)
while Date() < deadline {
    if let win = focusedWindow(app), name(win) == request.title,
       let steer = queueButton(win, normalize(text)) {
        guard (try? currentTurn(request)) == active, let stillFocused = focusedWindow(app),
              CFEqual(win, stillFocused), name(stillFocused) == request.title else { finish("changed") }
        let result = AXUIElementPerformAction(steer, kAXPressAction as CFString)
        finish(result == .success ? "pressed" : "uncertain", turn: active)
    }
    RunLoop.current.run(until: Date().addingTimeInterval(0.15))
}
finish("unavailable")
