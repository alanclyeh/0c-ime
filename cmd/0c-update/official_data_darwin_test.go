//go:build darwin

package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/internal/product"
	"github.com/0c-biggo/0c-ime/internal/settings"
	"github.com/0c-biggo/0c-ime/internal/update"
)

// shortHome 把 HOME 換到路徑短的暫存目錄：Unix socket 路徑最多 103 位元組。
func shortHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("/private/tmp", "zc-od-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HOME", home)
	return home
}

// fakeDrainEngine 在 HOME 下 name 的端點回答 health 與 drain；收到 drain 就關掉端點。回傳收到 drain 的次數。
func fakeDrainEngine(t *testing.T, home, name string, info map[string]string, onDrain func()) *atomic.Int32 {
	t.Helper()
	dir := filepath.Join(home, "Library/Caches", name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "engine.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	drains := new(atomic.Int32)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			var request ipc.Envelope
			if ipc.ReadFrame(conn, &request) == nil {
				if request.Op == ipc.OpDrain {
					drains.Add(1)
					listener.Close()
					if onDrain != nil {
						onDrain()
					}
				}
				ipc.WriteFrame(conn, ipc.Reply{OK: true, Info: info})
			}
			conn.Close()
		}
	}()
	return drains
}

func TestStopOfficialEngine(t *testing.T) {
	t.Run("no socket", func(t *testing.T) {
		shortHome(t)
		if err := stopOfficialEngine(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("composing", func(t *testing.T) {
		home := shortHome(t)
		drains := fakeDrainEngine(t, home, product.OfficialMacDataSource, map[string]string{"composing": "1", "pid": "2147483647"}, nil)
		if err := stopOfficialEngine(); err == nil || drains.Load() != 0 {
			t.Fatalf("err=%v drains=%d", err, drains.Load())
		}
	})
	t.Run("drains and waits for exit", func(t *testing.T) {
		home := shortHome(t)
		writer := exec.Command("/bin/sleep", "30")
		if err := writer.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { writer.Process.Kill() })
		var exited atomic.Bool
		info := map[string]string{"composing": "0", "pid": strconv.Itoa(writer.Process.Pid)}
		drains := fakeDrainEngine(t, home, product.OfficialMacDataSource, info, func() {
			go func() {
				time.Sleep(500 * time.Millisecond)
				exited.Store(true)
				writer.Process.Kill()
				writer.Wait()
			}()
		})
		if err := stopOfficialEngine(); err != nil || drains.Load() != 1 || !exited.Load() {
			t.Fatalf("err=%v drains=%d exited=%v", err, drains.Load(), exited.Load())
		}
	})
}

// install() 給複製用的是真的 stopOfficialEngine：官方版在組字時什麼都不複製，也不留記號。
func TestInstallCopiesNothingWhileTheOfficialEngineIsComposing(t *testing.T) {
	home := shortHome(t)
	writeTestFile(t, filepath.Join(officialSupportDir(), "settings.json"), `{"schema":2}`)
	fakeDrainEngine(t, home, product.OfficialMacDataSource, map[string]string{"composing": "1", "pid": "2147483647"}, nil)
	installUnverifiableBundle(t)
	for _, name := range []string{"settings.json", officialDataDone} {
		if _, err := os.Lstat(filepath.Join(basePath(), name)); !os.IsNotExist(err) {
			t.Fatalf("%s written while the official engine was composing: %v", name, err)
		}
	}
}

// installUnverifiableBundle 跑 install() 到 InstallMac：bundle 沒有發行清單，一定失敗，不會換掉任何 App。
func installUnverifiableBundle(t *testing.T) {
	t.Helper()
	bundle := t.TempDir()
	server := filepath.Join(bundle, update.MacApp, "Contents/MacOS/0c-server")
	writeTestFile(t, server, "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(server, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := install(bundle, &update.Release{}); err == nil {
		t.Fatal("an unverifiable bundle was installed")
	}
}

// install() 本身的接線：0cj 引擎交接成功才複製，而且在任何東西寫進 0cj 資料目錄之前。
func TestInstallCopiesOfficialDataBeforeWritingSettings(t *testing.T) {
	for _, composing := range []string{"0", "1"} {
		home := shortHome(t)
		official := `{"schema":2}`
		writeTestFile(t, filepath.Join(officialSupportDir(), "settings.json"), official)
		// 有官方版的設定時照抄，不補寫中英切換鍵。
		writeTestFile(t, receiptPath(), `{"version":"0.2.0"}`)
		if composing == "1" {
			fakeDrainEngine(t, home, product.MacName, map[string]string{"composing": "1", "pid": "2147483647"}, nil)
		}
		installUnverifiableBundle(t)
		b, err := os.ReadFile(filepath.Join(basePath(), "settings.json"))
		if composing == "0" && string(b) != official {
			t.Fatalf("settings = %q %v", b, err)
		}
		if composing == "1" && !os.IsNotExist(err) {
			t.Fatalf("wrote settings while the 0cj engine was composing: %q %v", b, err)
		}
	}
}

// 沒有官方版資料時，不論從哪一版安裝，沒有記下切換鍵就寫「左右 Shift」；有記下的不動（issue #65）。
func TestInstallWritesBothShift(t *testing.T) {
	for _, tc := range []struct{ receipt, saved, want string }{
		{"", "", settings.ToggleBoth},
		{`{"version":"0.9.5"}`, "", settings.ToggleBoth},
		{`{"version":"0.9.5"}`, `{"toggle_key":"right"}`, settings.ToggleRight},
	} {
		shortHome(t)
		if tc.receipt != "" {
			writeTestFile(t, receiptPath(), tc.receipt)
		}
		path := filepath.Join(basePath(), settings.FileName)
		if tc.saved != "" {
			writeTestFile(t, path, tc.saved)
		}
		installUnverifiableBundle(t)
		if s, err := settings.Load(path); err != nil || s.ToggleKey != tc.want {
			t.Fatalf("%+v: toggle_key=%q %v", tc, s.ToggleKey, err)
		}
	}
}
