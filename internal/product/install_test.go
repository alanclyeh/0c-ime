//go:build !windows

package product

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// makeInstall 在暫時的 HOME 執行 platforms/macos 的 make install。-o app 不建置，ditto 換成假的，不做真的安裝。
func makeInstall(t *testing.T, fake map[string]string) (output string, copied bool, err error) {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("沒有 make")
	}
	home, bin := t.TempDir(), t.TempDir()
	mark := filepath.Join(bin, "copied")
	fake["ditto"] = "touch '" + mark + "'"
	for name, body := range fake {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("make", "-C", "../../platforms/macos", "-o", "app", "install")
	cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	_, statErr := os.Stat(mark)
	return string(out), statErr == nil, err
}

func TestInstallStopsWhileOldEngineRuns(t *testing.T) {
	if _, err := exec.LookPath("pgrep"); err != nil {
		t.Skip("沒有 pgrep")
	}
	// 假的引擎：命令列和外殼啟動 0c-server 時一樣帶著 socket 路徑。
	engine := exec.Command("sleep", "60")
	engine.Args[0] = filepath.Join(t.TempDir(), "Library/Caches", MacName, "engine.sock")
	if err := engine.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { engine.Process.Kill(); engine.Wait() })
	time.Sleep(100 * time.Millisecond) // 等命令列換成新的
	out, copied, err := makeInstall(t, map[string]string{})
	if err == nil || copied || !strings.Contains(out, "引擎還在執行") {
		t.Errorf("引擎執行中應停止：err=%v copied=%v\n%s", err, copied, out)
	}
}

func TestInstallWithoutEngine(t *testing.T) {
	out, copied, err := makeInstall(t, map[string]string{"pgrep": "exit 1"}) // 開發機上可能真的有引擎在跑
	if err != nil || !copied {
		t.Errorf("沒有引擎時應照常安裝：err=%v copied=%v\n%s", err, copied, out)
	}
}
