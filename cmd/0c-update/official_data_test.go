package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/vocab"
	"github.com/0c-biggo/0c-ime/internal/settings"
	"github.com/0c-biggo/0c-ime/internal/update"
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
		if e.IsDir() || e.Name() == userlock.FileName {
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
	allCopied = "official-data-imported=settings.json\nuser.json\nvocab.json;settings.json=official settings.json;user.json=official user.json;vocab.json=official vocab.json;"
	noRetry   = "重新執行安裝"
)

func TestOfficialDataIsCopiedOnceAndOnlyPersonalFiles(t *testing.T) {
	d := newOfficialDirs(t)
	before := snapshot(t, d.source)
	// 0cj 的引擎可能已經建了目錄與鎖檔。
	writeTestFile(t, filepath.Join(d.dest, "engine.lock"), "1")
	out := runImport(d, nil)
	if got := snapshot(t, d.dest); got != allCopied {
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
	if got, want := snapshot(t, d.dest), "official-data-imported=user.json;user.json=saved on exit;"; got != want {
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
	// 連結不會自己消失：訊息要指出那個路徑和處理方式，不是叫人完成組字。
	wrongType := func(out, path string) bool {
		return strings.Contains(out, path+" 不是") && strings.Contains(out, "不是連結") && strings.Contains(out, noRetry) && !strings.Contains(out, "組")
	}
	if out := runImport(d, nil); snapshot(t, d.dest) != "" || !wrongType(out, vocab) {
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
	if out := runImport(linked, nil); snapshot(t, d.dest) != "" || !wrongType(out, linked.source) {
		t.Fatalf("source link: %s", out)
	}
	link(t, d.source, d.dest)
	before := snapshot(t, d.source)
	if out := runImport(d, nil); snapshot(t, d.source) != before || !wrongType(out, d.dest) {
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
	// settings.json 是上次放進去的同一個檔（硬連結）。
	os.Remove(filepath.Join(d.dest, "settings.json"))
	if err := os.Link(filepath.Join(d.dest, officialDataNext, "settings.json"), filepath.Join(d.dest, "settings.json")); err != nil {
		t.Fatal(err)
	}
	out := runImport(d, func() error { t.Fatal("the files are already staged"); return nil })
	want := "official-data-imported=settings.json\nvocab.json;settings.json=official settings.json;user.json=mine;vocab.json=official vocab.json;"
	if got := snapshot(t, d.dest); got != want {
		t.Fatalf("dest = %s", got)
	}
	if !strings.Contains(out, "已從官方版複製個人資料：settings.json、vocab.json。") || !strings.Contains(out, "0cj 已有自己的 user.json") {
		t.Fatalf("message = %s", out)
	}

	// 上次複製到一半就中斷：殘留的暫存目錄丟掉重來。
	d = newOfficialDirs(t)
	writeTestFile(t, filepath.Join(d.dest, officialDataTemp, "user.json"), "half")
	runImport(d, nil)
	if got := snapshot(t, d.dest); got != allCopied {
		t.Fatalf("after a partial copy: %s", got)
	}
}

// 0cj 的引擎拿著自己的寫入者鎖時不放任何檔、不留記號；接著放的路徑也一樣。
func TestOfficialDataWaitsForTheDestWriterLock(t *testing.T) {
	for _, staged := range []bool{false, true} {
		d := newOfficialDirs(t)
		if staged {
			writeTestFile(t, filepath.Join(d.dest, officialDataNext, "user.json"), "official user.json")
		} else if err := os.MkdirAll(d.dest, 0o700); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, d.dest)
		lock, err := userlock.TryLock(d.dest)
		if err != nil {
			t.Fatal(err)
		}
		if out := runImport(d, nil); snapshot(t, d.dest) != before || !strings.Contains(out, noRetry) {
			t.Fatalf("staged=%v: %s (%s)", staged, snapshot(t, d.dest), out)
		}
		lock.Release()
		runImport(d, nil)
		if _, err := os.Stat(filepath.Join(d.dest, "user.json")); err != nil {
			t.Fatalf("staged=%v retry: %v", staged, err)
		}
	}
}

// 停官方版引擎的期間 0cj 的引擎存了自己的資料：拿到鎖後重新確認，不混入官方版的檔。
func TestOfficialDataRechecksDestUnderTheLock(t *testing.T) {
	d := newOfficialDirs(t)
	out := runImport(d, func() error { writeTestFile(t, filepath.Join(d.dest, "user.json"), "mine"); return nil })
	if got := snapshot(t, d.dest); got != "official-data-imported=;user.json=mine;" || !strings.Contains(out, "已有個人資料") {
		t.Fatalf("dest = %s (%s)", got, out)
	}
}

// 放好檔案之後仍拿著鎖；清理失敗不算複製失敗。
func TestOfficialDataHoldsTheLockThroughPublishAndToleratesCleanupFailure(t *testing.T) {
	remove := removeStaged
	t.Cleanup(func() { removeStaged = remove })
	d := newOfficialDirs(t)
	held := false
	removeStaged = func(string) error { held = userlock.Held(d.dest); return errors.New("busy") }
	out := runImport(d, nil)
	if !held || !strings.Contains(out, "已從官方版複製") || strings.Contains(out, noRetry) || userlock.Held(d.dest) {
		t.Fatalf("held=%v out=%s", held, out)
	}
}

func TestOfficialDataRefusesNewerFormats(t *testing.T) {
	for _, tc := range []struct{ name, newer, current string }{
		{"settings.json", `{"schema":99}`, fmt.Sprintf(`{"schema":%d}`, settings.SchemaVersion)},
		{"user.json", `{"Format":99}`, fmt.Sprintf(`{"Format":%d}`, update.UserStoreFormat)},
		{"vocab.json", `{"format":99}`, fmt.Sprintf(`{"format":%d}`, vocab.Format)},
	} {
		d := newOfficialDirs(t)
		writeTestFile(t, filepath.Join(d.source, tc.name), tc.newer)
		before := snapshot(t, d.source)
		out := runImport(d, nil)
		if snapshot(t, d.dest) != "" || snapshot(t, d.source) != before || !strings.Contains(out, "較新格式："+tc.name) {
			t.Fatalf("%s: dest=%s (%s)", tc.name, snapshot(t, d.dest), out)
		}
		writeTestFile(t, filepath.Join(d.source, tc.name), tc.current)
		if out := runImport(d, nil); !strings.Contains(out, "已從官方版複製") {
			t.Fatalf("%s current format: %s", tc.name, out)
		}
	}
}

// 中斷後接著放之前也檢查格式：換回較舊的 0cj 重裝時，不把讀不懂的檔放進去。
func TestOfficialDataRefusesNewerFormatsWhenResuming(t *testing.T) {
	d := newOfficialDirs(t)
	writeTestFile(t, filepath.Join(d.dest, officialDataNext, "user.json"), `{"Format":99}`)
	before := snapshot(t, d.dest)
	out := runImport(d, func() error { t.Fatal("the files are already staged"); return nil })
	if got := snapshot(t, d.dest); got != before || !strings.Contains(out, "較新格式：user.json") {
		t.Fatalf("dest = %s (%s)", got, out)
	}
}

// 順序：0cj 引擎退出 → 複製 → 保留右 Shift。複製來的 settings.json 一個位元組都不改。
func TestMacDataHandOverOrder(t *testing.T) {
	keep := func(d officialDirs) func() {
		return func() {
			if err := os.MkdirAll(d.dest, 0o700); err != nil {
				t.Fatal(err)
			}
			if _, err := keepToggleKeyUnlessImported(d.dest, filepath.Join(d.dest, settings.FileName)); err != nil {
				t.Fatal(err)
			}
		}
	}
	d := newOfficialDirs(t)
	writeTestFile(t, filepath.Join(d.source, "settings.json"), `{"schema":2}`)
	var steps []string
	err := handOverMacData(func() error { steps = append(steps, "drain"); return nil },
		func() { steps = append(steps, "copy"); runImport(d, nil) },
		func() { steps = append(steps, "shift"); keep(d)() })
	if got := strings.Join(steps, " "); err != nil || got != "drain copy shift" {
		t.Fatalf("steps = %q %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(d.dest, "settings.json")); string(b) != `{"schema":2}` {
		t.Fatalf("copied settings changed: %s", b)
	}

	fail := errors.New("composing")
	err = handOverMacData(func() error { return fail },
		func() { t.Fatal("copied before the drain succeeded") }, func() { t.Fatal("wrote before the drain succeeded") })
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
}

func TestKeepToggleKeyAfterImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source map[string]string
		stop   error
		writes bool
	}{
		{"copy still pending", map[string]string{"settings.json": "{}"}, errors.New("composing"), false},
		{"settings came from official", map[string]string{"settings.json": "{}"}, nil, false},
		{"official had no settings", map[string]string{"user.json": "{}"}, nil, true},
		{"nothing to copy", nil, nil, true},
	} {
		d := officialDirs{filepath.Join(t.TempDir(), "official"), filepath.Join(t.TempDir(), "mine")}
		for name, content := range tc.source {
			writeTestFile(t, filepath.Join(d.source, name), content)
		}
		runImport(d, func() error { return tc.stop })
		if err := os.MkdirAll(d.dest, 0o700); err != nil {
			t.Fatal(err)
		}
		wrote, err := keepToggleKeyUnlessImported(d.dest, filepath.Join(d.dest, settings.FileName))
		if err != nil || wrote != tc.writes {
			t.Fatalf("%s: wrote=%v %v", tc.name, wrote, err)
		}
		if s, err := settings.Load(filepath.Join(d.dest, settings.FileName)); wrote && (err != nil || s.ToggleKey != settings.ToggleBoth) {
			t.Fatalf("%s: toggle_key=%q %v", tc.name, s.ToggleKey, err)
		}
	}
}
