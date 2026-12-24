import Foundation

/// 0cj-ime 的身分，和 internal/product/product.go 相同；internal/product/product_test.go 會比對。
enum Product {
    static let name = "0cj"
    static let title = "0cj"
    static let settingsTitle = "0cj 設定"
    static let bundleID = "io.github.alanclyeh.inputmethod.0cj"
    static let agentLabel = "io.github.alanclyeh.0cj.update"

    /// 個人資料、收據與更新狀態。
    static func support(home: URL = FileManager.default.homeDirectoryForCurrentUser) -> URL {
        home.appendingPathComponent("Library/Application Support").appendingPathComponent(name)
    }

    /// 引擎的 socket。
    static func runtime(home: URL = FileManager.default.homeDirectoryForCurrentUser) -> URL {
        home.appendingPathComponent("Library/Caches").appendingPathComponent(name)
    }
}
