package product_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/internal/product"
)

// Swift、plist、Makefile、Python 與 Rust 各寫了一份身分。每一條列出該檔案裡一定要有的寫法；
// 合併官方版時身分被改回去，會在這裡指出是哪個檔案。
func TestEveryPlaceUsesTheSameIdentity(t *testing.T) {
	key := func(name, value string) string { return fmt.Sprintf("<key>%s</key><string>%s</string>", name, value) }
	swift := func(name, value string) string { return fmt.Sprintf("static let %s = %q", name, value) }
	strs := []string{
		fmt.Sprintf("%q = %q;", "CFBundleDisplayName", product.MacTitle),
		fmt.Sprintf("%q = %q;", "CFBundleName", product.MacTitle),
		fmt.Sprintf("%q = %q;", product.MacModeID, product.MacTitle),
	}
	for file, wants := range map[string][]string{
		"platforms/macos/Sources/Product.swift": {
			swift("name", product.MacName), swift("title", product.MacTitle), swift("settingsTitle", product.MacSettingsTitle),
			swift("bundleID", product.MacBundleID), swift("agentLabel", product.MacAgentLabel),
		},
		"platforms/macos/Info.plist": {
			key("CFBundleDisplayName", product.MacTitle), key("CFBundleName", product.MacTitle),
			key("CFBundleExecutable", product.MacName), key("CFBundleIdentifier", product.MacBundleID),
			key("InputMethodConnectionName", product.MacBundleID+"_Connection"),
			key("TISInputSourceID", product.MacBundleID), key("TISInputSourceID", product.MacModeID),
			"<key>" + product.MacModeID + "</key><dict>",
			"<key>tsVisibleInputModeOrderedArrayKey</key><array><string>" + product.MacModeID + "</string></array>",
		},
		"platforms/macos/UpdateAgent.plist": {
			key("Label", product.MacAgentLabel), "<array><string>" + product.MacBundleID + "</string></array>",
		},
		"platforms/macos/SettingsLauncher/Info.plist": {
			key("CFBundleDisplayName", product.MacSettingsTitle), key("CFBundleIdentifier", product.MacSettingsLauncherID),
		},
		"platforms/macos/Resources/zh_TW.lproj/InfoPlist.strings": strs,
		"platforms/macos/Resources/en.lproj/InfoPlist.strings":    strs,
		"platforms/macos/Makefile": {
			"NAME := " + product.MacName + "\n", "AGENT_LABEL := " + product.MacAgentLabel + "\n",
		},
		"scripts/package_macos.py": {
			fmt.Sprintf(`PLATFORM / "build/%s"`, product.MacApp), fmt.Sprintf(`"name": %q`, product.MacTitle),
		},
		"scripts/package_macos_pkg.py": {
			fmt.Sprintf("IDENTIFIER = %q", product.MacPackageID), "/Library/Input Methods/" + product.MacApp,
			"Library/Application Support/" + product.MacName + "/bin/0c-update",
		},
		"scripts/build_settings_macos.py": {
			fmt.Sprintf("BUNDLE_ID = %q", product.MacSettingsID), fmt.Sprintf("NAME = %q", product.MacSettingsTitle),
		},
		"platforms/settings/tauri.macos.conf.json": {
			fmt.Sprintf(`"productName": %q`, product.MacSettingsTitle), fmt.Sprintf(`"identifier": %q`, product.MacSettingsID),
		},
		"platforms/settings/src/updater.rs": {
			"user.uid.{uid}." + product.MacSettingsID + ".page.{page}",
			"Library/Input Methods/" + product.MacApp + "/Contents/MacOS/0c-mcp",
		},
		"platforms/settings/src/main.rs": {fmt.Sprintf(`if cfg!(target_os = "macos") { %q }`, product.MacSettingsTitle)},
		"platforms/settings/ui/app.js":   {"case 'no_source':"},
	} {
		text := read(t, file)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s 沒有 %q，和 internal/product 不一致", file, want)
			}
		}
	}
}

// macOS 的外殼、建置與打包不能留下官方版的身分，否則兩個 App 會互相覆蓋或搶同一份資料。
func TestNoOfficialMacIdentityIsLeft(t *testing.T) {
	official := regexp.MustCompile(`com\.biggo\.|org\.zuin\.|\b0c\.app\b|\bZuin\.app\b|Contents/MacOS/0c\b[^-]|(Application Support|Caches)/(0c|Zuin)\b|https://s3\.biggo\.com`)
	files := []string{"platforms/macos/Info.plist", "platforms/macos/UpdateAgent.plist", "platforms/macos/Makefile",
		"platforms/macos/SettingsLauncher/Info.plist", "platforms/macos/SettingsLauncher/Launcher.swift", "platforms/macos/SettingsLauncher/main.swift",
		"scripts/package_macos.py", "scripts/package_macos_pkg.py", "scripts/build_settings_macos.py",
		"platforms/settings/src/main.rs", "platforms/settings/src/updater.rs", "platforms/settings/src/navigate_mac.rs"}
	for _, pattern := range []string{"platforms/macos/Sources/*.swift", "platforms/macos/Resources/*/*.strings", "cmd/0c-update/*.go", "cmd/0c-mcp/*.go", "internal/*/*.go"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(found) == 0 {
			t.Fatalf("%s：%v，找到 %d 個檔案", pattern, err, len(found))
		}
		for _, f := range found {
			rel, _ := filepath.Rel(root, f)
			rel = filepath.ToSlash(rel)
			if strings.HasSuffix(rel, "_test.go") || rel == "internal/product/product_other.go" {
				continue // 測試會拿官方版當對照；Linux 與 Windows 沿用官方來源
			}
			files = append(files, rel)
		}
	}
	for _, file := range files {
		for n, line := range strings.Split(read(t, file), "\n") {
			if m := official.FindString(line + " "); m != "" {
				t.Errorf("%s:%d 留有官方版的身分 %q", file, n+1, m)
			}
		}
	}
}

func TestMacIdentityDiffersFromTheOfficialApp(t *testing.T) {
	if !strings.Contains(product.MacBundleID, ".inputmethod.") {
		t.Errorf("macOS 只把 ID 含 inputmethod 的 App 當成輸入法：%s", product.MacBundleID)
	}
	if !strings.HasPrefix(product.MacModeID, product.MacBundleID+".") {
		t.Errorf("輸入模式要在 bundle ID 底下：%s", product.MacModeID)
	}
	// 官方更新器把所有以 .app/Contents/MacOS/0c 結尾的程序當成自己的外殼。
	if strings.HasSuffix("/"+product.MacExecutable, "/0c") {
		t.Errorf("執行檔不能叫 0c：%s", product.MacExecutable)
	}
}

// 官方版的目錄名稱只給複製個人資料用；其他地方引用它，就可能又和官方版共用檔案。
func TestOfficialDataSourceIsOnlyReadByTheImport(t *testing.T) {
	allowed := map[string]bool{"cmd/0c-update/platform_darwin.go": true, "internal/product/product.go": true}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(f string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(f, ".go") || strings.HasSuffix(f, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(root, f)
			rel = filepath.ToSlash(rel)
			if !allowed[rel] && strings.Contains(read(t, rel), "OfficialMacDataSource") {
				t.Errorf("%s 引用了官方版的目錄名稱", rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

const root = "../.."

func read(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}
