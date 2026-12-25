// 實機試打：在文字編輯的一個暫存檔裡送實體按鍵事件，檢查已安裝的 0cj。說明見 README.md。
// 只用一個視窗。每次送鍵前確認前景是那個視窗，不是就停下來。不重試。
import AppKit
import ApplicationServices
import Carbon

let textEdit = "com.apple.TextEdit"
let inputMode = "io.github.alanclyeh.inputmethod.0cj.Cangjie"
let home = FileManager.default.homeDirectoryForCurrentUser
let support = home.appendingPathComponent("Library/Application Support/0cj")
let settingsFile = support.appendingPathComponent("settings.json")
let userFile = support.appendingPathComponent("user.json")
let work = FileManager.default.temporaryDirectory.appendingPathComponent("0cj-live-\(getpid())")
let document = work.appendingPathComponent("0cj-live.txt")
// 原本的設定與詞庫先複製到這裡，全部放回後才刪掉；程式被強制結束時可以手動救回。
let backup = support.appendingPathComponent("live-test-backup")

func wait(_ s: Double) { RunLoop.current.run(until: Date(timeIntervalSinceNow: s)) }

// MARK: 輸入法、引擎、個人資料

func inputSource(_ id: String) -> TISInputSource? {
    (TISCreateInputSourceList([kTISPropertyInputSourceID as String: id] as CFDictionary, false)?.takeRetainedValue() as? [TISInputSource])?.first
}
func currentSource() -> TISInputSource { TISCopyCurrentKeyboardInputSource().takeRetainedValue() }

@discardableResult
func run(_ path: String, _ arguments: [String]) -> Int32 {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: path)
    p.arguments = arguments
    p.standardOutput = FileHandle.nullDevice
    do { try p.run() } catch { return -1 }
    p.waitUntilExit()
    return p.terminationStatus
}

let engine = "Input Methods/0cj.app/Contents/MacOS/0c-server"

/// 停掉 0cj 自己的引擎並等它存完檔結束；外殼會在下一個按鍵重新啟動它。
@discardableResult
func stopEngine() -> Bool {
    run("/usr/bin/pkill", ["-f", engine])
    for _ in 0..<100 {
        if run("/usr/bin/pgrep", ["-f", engine]) != 0 { return true }
        wait(0.1)
    }
    return false
}

var originals: [URL: Data?] = [:]
var previousSource: TISInputSource?
var startedTextEdit = false
var opened = false
var restored: Bool?

/// 我們的文件是否還開著。
func documentOpen() -> Bool {
    NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).contains { running in
        let windows = attribute(AXUIElementCreateApplication(running.processIdentifier), "AXWindows") as? [AXUIElement] ?? []
        return windows.contains { (attribute($0, "AXDocument") as? String)?.hasSuffix(document.lastPathComponent) == true }
    }
}

/// 不論通過、失敗或中斷都要跑：先放回資料與輸入法，再關自己開的文件。回傳是否全部做到。
@discardableResult
func restore() -> Bool {
    if let done = restored { return done }
    restored = false
    var ok = true
    if !originals.isEmpty {
        if !stopEngine() { print("引擎沒有結束"); ok = false }
        for (url, data) in originals {
            do {
                if let data { try data.write(to: url, options: .atomic) }
                else if FileManager.default.fileExists(atPath: url.path) { try FileManager.default.removeItem(at: url) }
            } catch { print("放不回 \(url.path)：\(error)"); ok = false }
        }
        // 寫檔期間若有按鍵叫起引擎，它讀到的可能是測試資料：強制結束，不讓它存檔。
        run("/usr/bin/pkill", ["-KILL", "-f", engine])
        if ok { try? FileManager.default.removeItem(at: backup) }
        else { print("原本的檔案留在 \(backup.path)，請手動複製回去。") }
    }
    if let s = previousSource { TISSelectInputSource(s) }
    if opened {
        let script = "tell application \"TextEdit\" to close (every document whose name is \"\(document.lastPathComponent)\") saving no"
        var error: NSDictionary?
        NSAppleScript(source: script)?.executeAndReturnError(&error)
        wait(1)
        if documentOpen() { print("測試文件沒有關掉（需要「自動化」權限控制文字編輯）：\(error?[NSAppleScript.errorMessage] ?? "")"); ok = false }
        else if startedTextEdit { NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).first?.terminate() }
    }
    try? FileManager.default.removeItem(at: work)
    restored = ok
    return ok
}

func abort_(_ message: String) -> Never {
    print("中止：\(message)")
    restore()
    exit(2)
}

var userSettings: [String: Any] = [:]

/// 以使用者的設定為底，蓋上案例需要的值，並重啟引擎。
func apply(_ overrides: [String: Any]) {
    var merged = userSettings
    let base: [String: Any] = [
        "keyboard_layout": "cangjie", "selection": "neural", "document_context": true, "chinese_completion": true,
        "toggle_key": "both", "shift_tap_ms": 300, "personal_learning": true, "english_autocomplete": true,
        "cangjie_hide_rare": true, "cangjie_typo_guess": true, "space_selects": true, "selection_keys": "1234567890",
        "punctuation": false, "shift_symbol_halfwidth": false, "all_symbols_halfwidth": false, "output_simplified": false,
        "cjk_latin_space": false, "cjk_digit_space": false, "start_mode": "zhuyin", "mode_memory": "shared",
    ]
    for (k, v) in base.merging(overrides, uniquingKeysWith: { _, new in new }) { merged[k] = v }
    merged.removeValue(forKey: "input_profile")
    try! JSONSerialization.data(withJSONObject: merged, options: .prettyPrinted).write(to: settingsFile, options: .atomic)
    if !stopEngine() { abort_("引擎沒有結束") }
    // 第一個按鍵讓外殼啟動引擎；打一碼再取消，等字典和模型載好。
    key(0)
    wait(4)
    key(53)
    wait(0.5)
    // 中英狀態記在外殼，重啟引擎不會重設：打出來是英文就按一次右 Shift 切回中文。
    clear()
    type("h")
    let english = text() == "h"
    clear()
    if english { type("W W RS W") }
}

// MARK: 文字編輯

func attribute(_ element: AXUIElement, _ name: String) -> AnyObject? {
    var value: AnyObject?
    AXUIElementCopyAttributeValue(element, name as CFString, &value)
    return value
}

var app: NSRunningApplication!

func ourWindow() -> AXUIElement? {
    guard NSWorkspace.shared.frontmostApplication?.bundleIdentifier == textEdit,
          let focused = attribute(AXUIElementCreateApplication(app.processIdentifier), "AXFocusedWindow") else { return nil }
    let window = focused as! AXUIElement
    guard let url = (attribute(window, "AXDocument") as? String).flatMap(URL.init(string:)),
          url.lastPathComponent == document.lastPathComponent else { return nil }
    return window
}

func textArea() -> AXUIElement {
    var queue = ourWindow().map { [$0] } ?? []
    while !queue.isEmpty {
        let e = queue.removeFirst()
        if attribute(e, "AXRole") as? String == "AXTextArea" { return e }
        queue += attribute(e, "AXChildren") as? [AXUIElement] ?? []
    }
    abort_("前景不是測試視窗")
}

func text() -> String { attribute(textArea(), "AXValue") as? String ?? "" }

// MARK: 按鍵

let codes: [Character: CGKeyCode] = [
    "a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9, "b": 11, "q": 12, "w": 13,
    "e": 14, "r": 15, "y": 16, "t": 17, "1": 18, "2": 19, "3": 20, "8": 28, "o": 31, "u": 32, "[": 33, "i": 34, "p": 35,
    "l": 37, "j": 38, "'": 39, "k": 40, ";": 41, ",": 43, "/": 44, "n": 45, "m": 46, ".": 47,
]
let source = CGEventSource(stateID: .hidSystemState)

func post(_ code: CGKeyCode, _ down: Bool, _ flags: CGEventFlags) {
    if down { guard ourWindow() != nil else { abort_("前景不是測試視窗") } }
    let event = CGEvent(keyboardEventSource: source, virtualKey: code, keyDown: down)!
    event.flags = flags
    event.post(tap: .cghidEventTap)
}

func key(_ code: CGKeyCode, _ flags: CGEventFlags = []) {
    post(code, true, flags)
    wait(0.02)
    post(code, false, flags)
    wait(0.12)
}

/// 單按一側 Shift；bit 是裝置相關的左右旗標。
func tapShift(_ code: CGKeyCode, _ bit: UInt64) {
    post(code, true, [.maskShift, CGEventFlags(rawValue: bit)])
    wait(0.08)
    post(code, false, [])
    wait(0.4)
}

/// 空白分隔的記號：SP、TAB、ESC、RS／LS（單按右／左 Shift）、S:x（左 Shift＋x）、W（等一秒），其他逐字送。
func type(_ keys: String) {
    for token in keys.split(separator: " ").map(String.init) {
        switch token {
        case "SP": key(49)
        case "TAB": key(48)
        case "ESC": key(53)
        case "W": wait(1)
        case "RS": tapShift(60, 0x4)
        case "LS": tapShift(56, 0x2)
        default:
            if token.hasPrefix("S:") {
                key(codes[token.last!]!, [.maskShift, CGEventFlags(rawValue: 0x2)])
            } else {
                for c in token {
                    guard let code = codes[c] else { abort_("沒有 \(c) 的鍵碼") }
                    key(code)
                }
            }
        }
    }
}

/// 清空文件。游標前沒有字，聯想與依前文選字也就從頭開始。
func clear() {
    key(53)
    AXUIElementSetAttributeValue(textArea(), "AXValue" as CFString, "" as CFString)
    wait(0.3)
    if !text().isEmpty { abort_("清不掉測試文件") }
}

func clickBelowText() {
    var position = CGPoint.zero, size = CGSize.zero
    let area = textArea()
    AXValueGetValue(attribute(area, "AXPosition") as! AXValue, .cgPoint, &position)
    AXValueGetValue(attribute(area, "AXSize") as! AXValue, .cgSize, &size)
    let point = CGPoint(x: position.x + size.width / 2, y: position.y + min(size.height, 300) - 20)
    for kind in [CGEventType.leftMouseDown, .leftMouseUp] {
        CGEvent(mouseEventSource: source, mouseType: kind, mouseCursorPosition: point, mouseButton: .left)!.post(tap: .cghidEventTap)
        wait(0.05)
    }
    wait(0.4)
}

// MARK: 案例

var failed: [String] = []
var passed = 0

func report(_ name: String, _ ok: Bool, _ detail: String) {
    print("\(ok ? "通過" : "失敗")  \(name)  \(detail)")
    if ok { passed += 1 } else { failed.append(name) }
    fflush(stdout)
}

func check(_ name: String, _ keys: String, _ want: String) {
    clear()
    type(keys)
    wait(0.5)
    let got = text()
    report(name, got == want, got == want ? got.debugDescription : "預期 \(want.debugDescription)，實際 \(got.debugDescription)")
}

// MARK: 執行

setvbuf(stdout, nil, _IOLBF, 0) // 導到檔案時也逐行輸出
guard AXIsProcessTrusted() else { print("這個終端機沒有「輔助使用」權限"); exit(2) }
guard let mode = inputSource(inputMode) else { print("0cj 沒有啟用"); exit(2) }
if FileManager.default.fileExists(atPath: backup.path) {
    print("上次沒有放回原本的檔案。請把 \(backup.path) 裡的檔案複製回 \(support.path)，刪掉這個資料夾後再跑。")
    exit(2)
}
// 先讓引擎存檔結束，備份到的詞庫才是最新的。
guard stopEngine() else { print("引擎沒有結束"); exit(2) }
guard let settingsData = try? Data(contentsOf: settingsFile),
      let parsed = try? JSONSerialization.jsonObject(with: settingsData) as? [String: Any] else { print("讀不到 0cj 的設定"); exit(2) }
userSettings = parsed
var userData: Data?
if FileManager.default.fileExists(atPath: userFile.path) {
    do { userData = try Data(contentsOf: userFile) } catch { print("讀不到個人詞庫：\(error)"); exit(2) }
}
do {
    try FileManager.default.createDirectory(at: backup, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
    try settingsData.write(to: backup.appendingPathComponent("settings.json"))
    try userData?.write(to: backup.appendingPathComponent("user.json"))
} catch {
    // 原檔還沒被動過，不留下不完整的備份。
    try? FileManager.default.removeItem(at: backup)
    print("備份失敗：\(error)")
    exit(2)
}
print("原本的設定與詞庫備份在 \(backup.path)")
if let info = NSDictionary(contentsOf: home.appendingPathComponent("Library/Input Methods/0cj.app/Contents/Info.plist")) {
    print("測試的版本：\(info["ZCBuildVersion"] ?? info["CFBundleShortVersionString"] ?? "?")")
}

var signals: [DispatchSourceSignal] = []
signal(SIGPIPE, SIG_IGN)
for s in [SIGINT, SIGTERM, SIGHUP] {
    signal(s, SIG_IGN)
    let handler = DispatchSource.makeSignalSource(signal: s, queue: .main)
    // 已經在還原就忽略，不然會在寫回檔案前結束。
    handler.setEventHandler { if restored == nil { abort_("收到中斷") } }
    handler.resume()
    signals.append(handler)
}

originals[settingsFile] = .some(settingsData)
originals[userFile] = .some(userData)
if userData != nil { do { try FileManager.default.removeItem(at: userFile) } catch { abort_("清不掉詞庫：\(error)") } }
try! FileManager.default.createDirectory(at: work, withIntermediateDirectories: true)
try! Data().write(to: document)
previousSource = currentSource()
// 先切輸入法再開文件：視窗取得焦點時才會接上輸入法。
TISSelectInputSource(mode)
wait(1)
startedTextEdit = NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).isEmpty
let windowsBefore = NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).first.map {
    (attribute(AXUIElementCreateApplication($0.processIdentifier), "AXWindows") as? [AXUIElement])?.count ?? 0
} ?? 0
opened = true
let opener = Process()
opener.executableURL = URL(fileURLWithPath: "/usr/bin/open")
opener.arguments = ["-b", textEdit, document.path]
try! opener.run()
opener.waitUntilExit()
wait(2)
guard let running = NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).first else { abort_("文字編輯沒有啟動") }
app = running
app.activate(options: [])
wait(1)

apply([:])
func finish() -> Never {
    app = NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).first
    let ok = restore()
    wait(1)
    let now = NSRunningApplication.runningApplications(withBundleIdentifier: textEdit).first.map {
        $0.isTerminated ? 0 : (attribute(AXUIElementCreateApplication($0.processIdentifier), "AXWindows") as? [AXUIElement])?.count ?? 0
    } ?? 0
    report("視窗數沒有增加", now <= windowsBefore, "開始 \(windowsBefore)，結束 \(now)")
    report("原本的設定、詞庫、輸入法都放回", ok, ok ? "" : "見上面的訊息")
    print("\n通過 \(passed)，失敗 \(failed.count)")
    if !failed.isEmpty { print("失敗項目：\(failed.joined(separator: "、"))") }
    if CommandLine.arguments.contains("--smoke") { print("--smoke 只跑一項，不能當發行驗證。") }
    exit(failed.isEmpty ? 0 : 1)
}

check("基本打字", "hqi SP onf SP vnd SP", "我你好")
// --smoke：只確認打得進字、視窗數不變、結束後收得乾淨。
if CommandLine.arguments.contains("--smoke") { finish() }
check("同碼字第二個", "a 2", "曰")
check("萬用字元 h*i", "h S:8 i 2", "我")
check("注音查碼 **ji3", "S:8 S:8 j i 3 1", "我")
check("隱藏罕用字按 Tab", "h q i TAB 2", "牫")
check("打錯碼猜字 hqj", "h q j SP 1", "我")
// 停掉引擎讓它存檔再讀。之後打對「我」三次這筆紀錄就會移除，所以在這裡檢查。
stopEngine()
let misses = (try? Data(contentsOf: userFile))
    .flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }?["CangjieMisses"] as? [String: Any]
report("常打錯的字有記錄", misses?["我"] != nil, misses?["我"] != nil ? "有「我」" : "沒有「我」")
apply([:])
check("全形標點", ", . ; ' [ S:/", "，。；、「？")
check("依前文選字：他自己", "opd SP hbu SP su SP", "他自己")
check("依前文選字：主任", "yg SP omg SP", "主任")
check("聯想按 Tab 接受", "wk SP W TAB", "因為")
check("聯想按 Esc 收起", "wk SP W ESC TAB", "因\t")

clear()
type("wk SP W")
clickBelowText()
type("TAB")
wait(0.5)
report("聯想點別處收起", text() == "因\t", text().debugDescription)

// 送出延遲：從放開空白鍵到文件裡出現字。
var delays: [Double] = []
var missing = 0
for _ in 0..<20 {
    clear()
    type("h q i")
    let start = Date()
    post(49, true, [])
    post(49, false, [])
    while text() != "我", Date().timeIntervalSince(start) < 1 { usleep(2000) }
    delays.append(Date().timeIntervalSince(start) * 1000)
    if text() != "我" { missing += 1 }
    wait(0.15)
}
delays.sort()
report("送出延遲 p95 低於 100 ms", missing == 0 && delays[18] < 100, String(format: "中位數 %.0f ms，p95 %.0f ms，最大 %.0f ms，沒出字 %d 次", delays[10], delays[18], delays[19], missing))

// 右 Shift：自動送出的 Shift 事件，系統回報的按住狀態與時間不準，幾秒內的第二下會被當成重複事件丟掉。
// 所以每次切換之間隔久一點；「快速切過去再切回來」由 make test-controller-recovery 測（test-live 會一起跑）。
apply([:])
check("右 Shift：切英文再切回", "W W RS W abc W W RS W hqi SP", "abc我")
check("左 Shift：切英文再切回", "W W LS W abc W W LS W hqi SP", "abc我")

apply(["cjk_latin_space": true])
check("自動加空格", "hqi SP W W RS W abc W W RS W hqi SP", "我 abc 我")

finish()
