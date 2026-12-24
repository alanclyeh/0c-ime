package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/internal/userlock"
)

type officialDirs struct{ source, dest string }

// newOfficialDirs 建一個有三個個人資料檔與不該複製之檔案的官方版目錄；dest 尚未建立。
func newOfficialDirs(t *testing.T) officialDirs {
	t.Helper()
	root := t.TempDir()
	d := officialDirs{filepath.Join(root, "official"), filepath.Join(root, "mine")}
	for _, name := range []string{"settings.json", "user.json", "vocab.json", "api.json", "api-token.json", "install-receipt.json", "user.json.tmp", "backups/a", "update/state.json", "models/m"} {
		writeTestFile(t, filepath.Join(d.source, name), "official "+name)
	}
	return d
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// snapshot 回傳目錄下每個檔案的內容；目錄不存在時是空的。
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			return nil
		}
		content, _ := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		b.WriteString(filepath.ToSlash(rel) + "=" + string(content) + ";")
		return nil
	})
	return b.String()
}

func runImport(d officialDirs, stop func() error) string {
	var out bytes.Buffer
	if stop == nil {
		stop = func() error { return nil }
	}
	copyOfficialData(&out, d.source, d.dest, stop)
	return out.String()
}

const (
	allCopied = "official-data-imported=;settings.json=official settings.json;user.json=official user.json;vocab.json=official vocab.json;"
	noRetry   = "重新執行安裝"
)

func TestOfficialDataIsCopiedOnceAndOnlyPersonalFiles(t *testing.T) {
	d := newOfficialDirs(t)
	before := snapshot(t, d.source)
	// 0cj 的引擎可能已經建了目錄與鎖檔。
	writeTestFile(t, filepath.Join(d.dest, "engine.lock"), "1")
	out := runImport(d, nil)
	if got := snapshot(t, d.dest); got != "engine.lock=1;"+allCopied {
		t.Fatalf("dest = %s (%s)", got, out)
	}
	if !strings.Contains(out, "vocab.json") || snapshot(t, d.source) != before {
		t.Fatalf("message %q or source changed", out)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(d.dest, "user.json"))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v %v", info, err)
		}
	}
	// 清掉學習紀錄後重裝，不把官方版的舊資料帶回來。
	os.Remove(filepath.Join(d.dest, "user.json"))
	runImport(d, func() error { t.Fatal("stopped the official engine again"); return nil })
	if _, err := os.Stat(filepath.Join(d.dest, "user.json")); !os.IsNotExist(err) {
		t.Fatalf("copied again: %v", err)
	}
}

func TestOfficialDataNeverOverwrites(t *testing.T) {
	for _, name := range []string{"settings.json", "user.json", "vocab.json"} {
		d := newOfficialDirs(t)
		writeTestFile(t, filepath.Join(d.dest, name), "mine")
		out := runImport(d, func() error { t.Fatal("no need to stop the official engine"); return nil })
		if got, want := snapshot(t, d.dest), "official-data-imported=;"+name+"=mine;"; got != want || !strings.Contains(out, "已有個人資料") {
			t.Fatalf("dest = %s (%s)", got, out)
		}
	}
}

func TestOfficialDataIsRetriedWhenTheOldEngineCannotStop(t *testing.T) {
	d := newOfficialDirs(t)
	out := runImport(d, func() error { return errors.New("請先完成組字") })
	if snapshot(t, d.dest) != "" || !strings.Contains(out, "請先完成組字") || !strings.Contains(out, noRetry) {
		t.Fatalf("dest = %s (%s)", snapshot(t, d.dest), out)
	}
	runImport(d, nil)
	if got := snapshot(t, d.dest); got != allCopied {
		t.Fatalf("retry: %s", got)
	}
}

func TestOfficialDataWaitsForTheWriterLock(t *testing.T) {
	d := newOfficialDirs(t)
	lock, err := userlock.TryLock(d.source)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if out := runImport(d, nil); snapshot(t, d.dest) != "" || !strings.Contains(out, noRetry) {
		t.Fatalf("copied while the lock is held: %s", out)
	}
}

func TestOfficialDataListsFilesAfterTheOldEngineSaved(t *testing.T) {
	d := officialDirs{filepath.Join(t.TempDir(), "official"), filepath.Join(t.TempDir(), "mine")}
	if err := os.MkdirAll(d.source, 0o700); err != nil {
		t.Fatal(err)
	}
	runImport(d, func() error { writeTestFile(t, filepath.Join(d.source, "user.json"), "saved on exit"); return nil })
	if got, want := snapshot(t, d.dest), "official-data-imported=;user.json=saved on exit;"; got != want {
		t.Fatalf("dest = %s", got)
	}
}

func TestOfficialDataWithNothingToCopy(t *testing.T) {
	for _, create := range []bool{false, true} {
		d := officialDirs{filepath.Join(t.TempDir(), "official"), filepath.Join(t.TempDir(), "mine")}
		if create {
			writeTestFile(t, filepath.Join(d.source, "api.json"), "x")
		}
		if out := runImport(d, nil); out != "" || snapshot(t, d.dest) != "official-data-imported=;" {
			t.Fatalf("create=%v dest = %s (%s)", create, snapshot(t, d.dest), out)
		}
	}
}

func TestOfficialDataDoesNotFollowLinks(t *testing.T) {
	link := func(t *testing.T, target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Skip(err)
		}
	}
	// 最後一個檔是連結：前面已複製的也不留下，修好後可以重試。
	d := newOfficialDirs(t)
	vocab := filepath.Join(d.source, "vocab.json")
	os.Remove(vocab)
	link(t, filepath.Join(d.source, "user.json"), vocab)
	if out := runImport(d, nil); snapshot(t, d.dest) != "" || !strings.Contains(out, noRetry) {
		t.Fatalf("file link: %s (%s)", snapshot(t, d.dest), out)
	}
	os.Remove(vocab)
	writeTestFile(t, vocab, "official vocab.json")
	runImport(d, nil)
	if got := snapshot(t, d.dest); got != allCopied {
		t.Fatalf("retry: %s", got)
	}

	// 官方版目錄或 0cj 目錄本身是連結。
	d = newOfficialDirs(t)
	linked := officialDirs{d.source + "-link", d.dest}
	link(t, d.source, linked.source)
	if out := runImport(linked, nil); snapshot(t, d.dest) != "" || !strings.Contains(out, noRetry) {
		t.Fatalf("source link: %s", out)
	}
	link(t, d.source, d.dest)
	before := snapshot(t, d.source)
	if out := runImport(d, nil); snapshot(t, d.source) != before || !strings.Contains(out, noRetry) {
		t.Fatalf("dest link: %s", out)
	}
}

func TestOfficialDataFinishesAnInterruptedCopy(t *testing.T) {
	d := newOfficialDirs(t)
	// 上次放到一半：settings.json 已就位，其餘還在備妥目錄；之後 0cj 自己寫了 user.json。
	writeTestFile(t, filepath.Join(d.dest, "settings.json"), "official settings.json")
	writeTestFile(t, filepath.Join(d.dest, "user.json"), "mine")
	for _, name := range []string{"settings.json", "user.json", "vocab.json"} {
		writeTestFile(t, filepath.Join(d.dest, officialDataNext, name), "official "+name)
	}
	runImport(d, func() error { t.Fatal("the files are already staged"); return nil })
	want := "official-data-imported=;settings.json=official settings.json;user.json=mine;vocab.json=official vocab.json;"
	if got := snapshot(t, d.dest); got != want {
		t.Fatalf("dest = %s", got)
	}

	// 上次複製到一半就中斷：殘留的暫存目錄丟掉重來。
	d = newOfficialDirs(t)
	writeTestFile(t, filepath.Join(d.dest, officialDataTemp, "user.json"), "half")
	runImport(d, nil)
	if got := snapshot(t, d.dest); got != allCopied {
		t.Fatalf("after a partial copy: %s", got)
	}
}
