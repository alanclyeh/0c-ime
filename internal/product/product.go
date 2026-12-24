// Package product 是 0cj-ime 在 macOS 上的身分：App、個人資料、排程與輸入來源的名稱。和官方版不同，兩者才能同時安裝。
// Swift、plist、Makefile、Python 與 Rust 各有自己的寫法，由 product_test.go 比對；規格見 platforms/macos/independent-app.md。
package product

const (
	MacName  = "0cj" // 執行檔，以及 Application Support、Caches 底下的目錄
	MacTitle = "0cj" // 選單、通知與系統設定顯示的名稱

	// OfficialMacDataSource 是官方版在 Application Support、Caches 底下的目錄名稱。
	// 只用來在第一次安裝時讀它的個人資料（cmd/0c-update/official_data_mac.go），不寫入、不接手。
	OfficialMacDataSource = "0c"

	MacApp        = MacName + ".app"
	MacExecutable = "Contents/MacOS/" + MacName // 相對於 App

	macDomain             = "io.github.alanclyeh"
	MacBundleID           = macDomain + ".inputmethod." + MacName // 也是輸入來源父項的 ID；macOS 要求含 inputmethod
	MacModeID             = MacBundleID + ".Cangjie"
	MacPackageID          = MacBundleID + ".pkg"
	MacAgentLabel         = macDomain + "." + MacName + ".update"
	MacSettingsID         = macDomain + "." + MacName + ".settings"
	MacSettingsLauncherID = MacSettingsID + "-launcher"
	MacSettingsTitle      = MacTitle + " 設定"
)
