import AppKit

// Headless host substitutes only: the production controller and IPC code run unchanged.
protocol IMKTextInput: AnyObject {
    func bundleIdentifier() -> String!
    func overrideKeyboard(withKeyboardNamed: String!)
    func insertText(_ text: Any!, replacementRange: NSRange)
    func selectedRange() -> NSRange
    func markedRange() -> NSRange
    func attributedSubstring(from: NSRange) -> NSAttributedString!
    func attributes(forCharacterIndex: Int, lineHeightRectangle: UnsafeMutablePointer<NSRect>!) -> [AnyHashable: Any]!
    func firstRect(forCharacterRange: NSRange, actualRange: NSRangePointer!) -> NSRect
    func windowLevel() -> Int32
    func setMarkedText(_ text: Any!, selectionRange: NSRange, replacementRange: NSRange)
}
class IMKInputController: NSObject {
    private let textClient: IMKTextInput
    init(client: IMKTextInput) { textClient = client; super.init() }
    func client() -> IMKTextInput! { textClient }
    func recognizedEvents(_ sender: Any!) -> Int { 0 }
    func handle(_ event: NSEvent!, client sender: Any!) -> Bool { false }
    func menu() -> NSMenu! { nil }
    func activateServer(_ sender: Any!) {}
    func deactivateServer(_ sender: Any!) {}
    func commitComposition(_ sender: Any!) {}
    func hidePalettes() {}
    func inputControllerWillClose() {}
}
final class CandidatePanel {
    static var hints: [String] = []
    var choose: ((Int) -> Void)?
    var level = NSWindow.Level.popUpMenu
    /// 畫面上的 Tab 補全提示（倉頡聯想）；收起面板就沒有。
    static var suggestion: String?
    func orderOut(_ sender: Any?) { Self.suggestion = nil }
    static var compositions: [String] = []
    /// 每次畫出的候選頁與反白（#283）：看方向鍵有沒有真的進到候選窗。
    static var candidates: [(page: Int, highlight: Int)] = []
    /// 最近一次畫出的候選（倉頡）：看打的碼有沒有列出要的字。
    static var items: [Snapshot.Candidate] = []
    /// 最近一次畫出的提示（萬用字元選字後的「我：竹手戈 hqi」）。
    static var notices: [String] = []
    func show(_ snapshot: Snapshot, at: NSRect, composition: Bool = false) {
        Self.items = snapshot.candidates?.items ?? []
        Self.suggestion = snapshot.suggestion.flatMap { $0.isEmpty ? nil : $0 }
        Self.notices = snapshot.visibleNotices
        if composition { Self.compositions.append(snapshot.text) }
        if let list = snapshot.candidates { Self.candidates.append((list.page, list.highlight)) }
    }
    func showHint(_ text: String, at: NSRect, for duration: TimeInterval = 1) { Self.hints.append(text) }
}
final class RetireMonitor { static let shared = RetireMonitor(); func noteKey() {} }
final class ShellStats {
    static let shared = ShellStats()
    var floating: [(String?, Bool)] = []
    func noteKey() {}
    func noteActivate() {}
    func noteDeactivate() {}
    func noteFloating(bundle: String?, field: Bool) { floating.append((bundle, field)) }
    func mark() -> TimeInterval { 0 }
    func noteStall(_ source: String, since: TimeInterval) {}
}
final class ModelStatusMonitor {
    static let shared = ModelStatusMonitor()
    var labels: [String] { [] }
    func refresh() {}
    func refreshForMenu() {}
}
final class UpdateMenuMonitor {
    struct Status { var outputSimplified: Bool? }
    static let shared = UpdateMenuMonitor()
    static let menuRefreshInterval: TimeInterval = 2
    var status: Status?
    func refreshForMenu() {}
    func append(to: NSMenu, target: AnyObject, action: Selector) {}
    func setSimplified(_ on: Bool) {}
    func perform(_ item: Int) {}
    static func selectedItem(from: Any?) -> Int? { nil }
}
final class UpdateAgentMonitor {
    enum Status { case requiresApproval, enabled, missing }
    static let shared = UpdateAgentMonitor()
    var status: Status?
    func refreshStatus(minimumInterval: TimeInterval) {}
    static func openSettings() {}
}
/// 測試的 Shift 是合成事件，不能讀這台 Mac 真正的鍵盤：前 2 秒內有人按過修飾鍵時，兩次單按會被算成同一個時間，
/// 第二次當成 Chromium 重複送的按下而不切換。這裡固定成沒有人碰鍵盤，單按的時間就照事件自己的時間算。
enum IdleKeyboard {
    static func flagsState(_: CGEventSourceStateID) -> CGEventFlags { [] }
    /// 實體鍵盤單按時，處理按下事件的當下 Shift 還按著。
    static var shiftHeld = false
    static func keyState(_: CGEventSourceStateID, key: CGKeyCode) -> Bool { shiftHeld && (key == 56 || key == 60) }
    static func secondsSinceLastEventType(_: CGEventSourceStateID, eventType: CGEventType) -> CFTimeInterval { .infinity }
}
/// 無頭測試收不到全域滑鼠事件：只數還掛著的監看，點擊由測試直接呼叫控制器的 hintClicked。
enum TestMouseMonitor {
    static var live = 0
    static func add(matching: NSEvent.EventTypeMask, handler: @escaping (NSEvent) -> Void) -> Any? { live += 1; return NSObject() }
    static func remove(_ monitor: Any) { live -= 1 }
}
enum ControllerTestHost {
    static var socketPath = CommandLine.arguments[1]
    static func session(inputAllowed: @escaping () -> Bool) -> EngineSession {
        EngineSession(connection: EngineConnection(path: socketPath), inputAllowed: inputAllowed)
    }
}
final class TextClient: IMKTextInput {
    var marked = ""
    var inserted: [String] = []
    var markedLength: Int { marked.utf16.count }
    var insertedLength: Int { inserted.reduce(0) { $0 + $1.utf16.count } }
    func bundleIdentifier() -> String! { "test.controller" }
    func overrideKeyboard(withKeyboardNamed: String!) {}
    func insertText(_ text: Any!, replacementRange: NSRange) {
        inserted.append((text as? String) ?? (text as? NSAttributedString)?.string ?? "")
        marked = ""
    }
    func selectedRange() -> NSRange { NSRange(location: 0, length: 0) }
    func markedRange() -> NSRange { NSRange(location: markedLength == 0 ? NSNotFound : 0, length: markedLength) }
    func attributedSubstring(from: NSRange) -> NSAttributedString! { nil }
    func attributes(forCharacterIndex: Int, lineHeightRectangle: UnsafeMutablePointer<NSRect>!) -> [AnyHashable: Any]! { [:] }
    func firstRect(forCharacterRange: NSRange, actualRange: NSRangePointer!) -> NSRect { .zero }
    func windowLevel() -> Int32 { 0 }
    func setMarkedText(_ text: Any!, selectionRange: NSRange, replacementRange: NSRange) {
        marked = (text as? NSAttributedString)?.string ?? ""
    }
}
