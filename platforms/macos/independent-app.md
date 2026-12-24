# 獨立成 0cj-ime App

狀態：AY 在 2026-12-24 要求先記錄規格，再實作。標「預設」的項目由 Claude 選定，還可以改。標「待 AY 決定」的項目，實作先用建議值，裝到 Mac 前要確認。內容以 main 3d44544（0.9.6）為準。

## 目標

倉頡版用自己的名稱、App 身分和更新來源。官方版更新時不會蓋掉它，兩個 App 也能同時安裝。

只處理 macOS。Linux 和 Windows 仍沿用官方的名稱、路徑與更新來源（預設）。在這兩個平台自行建置並開啟自動更新，仍會換回沒有倉頡的官方版。

## 現況

Mac 上的試用版和官方版共用下表的每一項，所以系統把兩者當成同一個 App，只能留一個。更新來源也指向官方，更新一次就會失去倉頡。

## 身分

| 項目 | 官方版 | 0cj-ime |
|---|---|---|
| 顯示名稱 | 靈犀注音 | 0cj（AY 2026-12-24 決定） |
| App 與執行檔 | `0c.app`、`0c` | `0cj.app`、`0cj` |
| bundle ID | `com.biggo.inputmethod.0c` | `io.github.alanclyeh.inputmethod.0cj` |
| 輸入模式 ID | bundle ID 加 `.Bopomofo` | bundle ID 加 `.Cangjie` |
| 個人資料 | `~/Library/Application Support/0c` | `~/Library/Application Support/0cj` |
| 引擎連線 | `~/Library/Caches/0c` | `~/Library/Caches/0cj` |
| 背景排程 | `com.biggo.0c.update` | `io.github.alanclyeh.0cj.update` |
| 設定程式 | `com.biggo.0c.settings` | `io.github.alanclyeh.0cj.settings` |
| 設定啟動器 | `靈犀注音設定（0c）.app` | `0cj 設定.app` |

- Go 的值集中在 `internal/product`。Swift 的值集中在 `platforms/macos/Sources/Product.swift`。plist、Makefile、Python 與 Rust 各有自己的寫法，由一個測試逐一比對，漏改就失敗。
- App 內部的 `0c-server`、`0c-update`、`0c-mcp`，以及 Go 模組路徑都不改名。它們不影響系統身分，不改可以減少日後合併官方修正時的衝突。
- 外殼執行檔一定要改名。官方更新器會列出所有以 `.app/Contents/MacOS/0c` 結尾的程序，並把別處的當成自己的舊版。
- 移除 macOS 上接手舊名 `Zuin` 的程式。那些檔案屬於官方版，0cj-ime 不搬、不連、不刪。

## 更新來源

1. 第一階段沒有更新來源。0cj-ime 不連官方索引，也不信任官方的簽章公鑰。背景排程仍會執行，因為它負責讓引擎常駐。按「檢查更新」時說明目前沒有更新來源。
2. 第二階段用自己的 GitHub Release 發布套件和已簽章的索引。更新器沿用現有的簽章、雜湊、防倒退與回復機制，只換網址和公鑰。

第二階段要 AY 決定簽章私鑰放在哪裡。私鑰外洩，別人就能推送假更新。私鑰遺失，已安裝的版本就收不到更新，要手動重裝。建議放在 AY 的 Mac 鑰匙圈，由 AY 或 Claude 在 Mac 上發布。放進 GitHub Actions 可以全自動，但能改工作流程的人也能用它簽章。索引有到期日，過期後更新器會拒絕它，所以要定期重簽。

## 個人資料

複製，不搬移（AY 2026-12-24 決定）。在 AY 的 Mac 上實際複製前仍要先問。

| 檔案 | 做法 |
|---|---|
| `settings.json` | 複製，保留倉頡排列與其他設定 |
| `user.json` | 複製，保留學過的選字 |
| `vocab.json` | 複製，保留自訂詞與片語 |
| 個人詞庫 API 的設定與權杖 | 不複製，需要時重新開啟，避免兩個 App 搶同一個埠 |
| 下載的神經模型（`models/`） | 不複製。它是可以重新下載的公開模型，不是個人資料 |
| 收據、備份、更新狀態、快取 | 不複製，它們屬於原本的 App |

`0c-update install` 在 0cj 自己的引擎退出後、新引擎啟動前複製（`cmd/0c-update/official_data_mac.go`）。

- 複製前先請官方版的引擎存檔並退出。它正在組字、沒有回應，或寫入者鎖仍被拿著時，這次不複製。
- 目的資料夾已有上表三個檔案的任何一個時不覆寫。只有空資料夾或 `engine.lock` 不算。
- 從確認目的資料夾沒有資料到放好為止，都拿著它的寫入者鎖。0cj 的引擎正拿著鎖時，這次不複製。
- 任何一個檔的格式比本版支援的新時，這次不複製。
- 來源或目的的資料夾、要複製的檔案是連結時不跟隨。
- 三個檔案全部複製完才放進目的資料夾。中途失敗不留下一半；放到一半中斷，下次安裝接著放。
- 新檔權限是 0600，新資料夾是 0700。
- 複製完成、沒有東西可複製，或目的已有資料時，寫下 `official-data-imported`，之後的安裝不再複製。
- 還沒寫下這個記號，或 `settings.json` 是複製來的時候，安裝不會補寫右 Shift 切換鍵。
- 複製失敗不影響安裝。安裝程式印出原因。重試方法：完成官方版正在組的字，並在用 0cj 打字或改設定之前重新執行安裝。0cj 一旦存了自己的資料就不會再複製。來源或目的是連結、或類型不對時，改把那個路徑換成實際的檔案或資料夾。
- 複製發生在放入 App 之前。之後安裝若失敗，已複製的資料和記號會留下，下次安裝成功也不會再複製。
- 複製後兩邊各自學習，不同步。原始檔案一律不改。

## 安裝與還原

安裝要等 AY 同意。步驟如下：

1. 備份現有的 App 和個人資料。
2. 安裝 `0cj.app`。舊的 `0c.app` 留在原處。
3. AY 在系統詢問時按「允許」。新的 bundle ID 對 macOS 是新的輸入法，這一步省不掉。
4. 選單列出現「0cj」後，實際試打並檢查設定頁。
5. 用滿意後，再決定 `0c.app` 要換回官方版或移除。

還原時，在選單列切回原本的輸入法即可。再執行 0cj-ime 自己的 `0c-update uninstall`，它只處理 `0cj.app`。

## 授權

以下是閱讀條款的整理，不是法律意見。

- 程式是 AGPL-3.0-only。可以改名後散布。散布時要保留原著作權與授權聲明、標明改過與修改日期，並提供對應的完整原始碼。這個 repo 是公開的，發布時附上對應的 commit。
- 圖示是 CC BY-SA 4.0。改過的圖示要署名 Funmula Co., Limited、標明改過，並沿用同一授權。
- 條款沒有授權使用商標。App 名稱不用「靈犀注音」，只在來源說明中提到它。
- README 開頭寫明這是修改版、改了什麼、從哪個版本改來，以及和官方無關。

## 風險

| 風險 | 處理 |
|---|---|
| macOS 沒有立刻登記新的輸入法，需要重新登入 | 安裝程式會先試著直接啟用。不行時才請 AY 選時間登出。AY 希望盡量不要重新登入 |
| 沒有 Apple 開發者憑證，App 是 ad-hoc 簽章 | 自己的 Mac 可以用 `0c-update install` 安裝。別人下載會被 Gatekeeper 擋下，公開散布前要另外處理 |
| 兩個輸入法同時常駐，各載入一份引擎與模型 | 安裝時量記憶體用量。確認後移除舊的 App |
| 合併官方修正時，身分字串可能被改回 | 比對測試會失敗 |
| 兩個 App 都開個人詞庫 API 會搶同一個埠 | 不複製 API 設定 |

## 工作拆分

| 項目 | 內容 | 狀態 |
|---|---|---|
| [#21](https://github.com/alanclyeh/0cj-ime/issues/21) | macOS 身分改成 0cj-ime，加上比對測試，移除 `Zuin` 接手程式 | 可以開始 |
| [#23](https://github.com/alanclyeh/0cj-ime/issues/23) | 停用官方更新來源與公鑰，介面說明沒有更新來源 | 可以開始 |
| [#24](https://github.com/alanclyeh/0cj-ime/issues/24) | 設定程式的畫面文字、說明連結與官方客服信箱改成 0cj-ime | 已實作，尚未在 Mac 上驗證 |
| [#25](https://github.com/alanclyeh/0cj-ime/issues/25) | 第一次安裝時複製個人資料 | 已實作，尚未在 Mac 上驗證 |
| [#26](https://github.com/alanclyeh/0cj-ime/issues/26) | 用 GitHub Release 發布自己的已簽章更新 | 等私鑰的決定 |
| [#27](https://github.com/alanclyeh/0cj-ime/issues/27) | 安裝到 Mac、試打、演練還原 | 等 AY 同意 |

## 驗收

- 同時放著 `0c.app` 和 `0cj.app` 時，任一方的安裝、回復與移除都不動另一方的檔案、程序、輸入來源和排程。
- 0cj-ime 不連 `s3.biggo.com`，也不接受官方金鑰簽的索引。
- 改掉任一處身分值時，比對測試會失敗並指出檔案。
- `make -C platforms/macos test` 和雲端既有測試通過。
