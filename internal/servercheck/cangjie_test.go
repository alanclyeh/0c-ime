//go:build nativecheck && !windows

package servercheck

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/settings"
)

// settings.json 選倉頡三代時，桌面外殼連的 0c-server 在 health 回報 cangjie，並照倉頡碼打字。
// 規則本身由 internal/sessiontest 的共用案例檢查，這裡只看設定有沒有接到引擎。
func TestCangjieInServer(t *testing.T) {
	for _, hint := range []bool{true, false} {
		guess := !hint // 兩個開關的值相反，接錯看得出來
		// socket 路徑有長度上限，macOS 的 t.TempDir() 會超過。
		dir, err := os.MkdirTemp("", "zc")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		// 候選窗空白鍵的規則不限制排列，其他自訂風格規則不能和倉頡並存。
		s := settings.Default()
		s.MixedInput, s.Toneless, s.ZhuyinErrorHint, s.CangjieTypoGuess, s.CangjieHideRare = true, true, hint, guess, hint
		if err := s.ProfileAction("copy", "0c", "倉頡"); err != nil {
			t.Fatal(err)
		}
		for _, kv := range [][2]string{{"style-candidate-space", "select"}, {"keyboard-layout", settings.LayoutCangjie}} {
			if err := s.Set(kv[0], kv[1]); err != nil {
				t.Fatalf("%s=%s：%v", kv[0], kv[1], err)
			}
		}
		if err := settings.Save(filepath.Join(dir, settings.FileName), s); err != nil {
			t.Fatal(err)
		}
		sock := filepath.Join(dir, "c.sock")
		startServer(t, serverBinary(t), "-data", toyData, "-user", filepath.Join(dir, "user.json"), "-socket", sock, "-legacy-socket", "")
		waitDial(t, sock)
		c := dialClient(t, sock)
		if h := c.health(); h["keyboard_layout"] != "cangjie" || h["cangjie_hide_rare"] != strconv.FormatBool(hint) {
			t.Fatalf("health：%+v", h)
		}
		id := c.call(ipc.Envelope{Op: ipc.OpOpen, Version: proto.Version}).Session
		var snap *proto.Snapshot
		keys := func(ks ...string) *proto.Snapshot {
			t.Helper()
			for _, k := range ks {
				r := c.call(ipc.Envelope{Op: ipc.OpHandle, Session: id, Req: &proto.Request{Type: proto.Key, Key: k}})
				if !r.OK || r.Snapshot == nil {
					t.Fatalf("%q：%+v", k, r)
				}
				snap = r.Snapshot
			}
			return snap
		}
		if s := keys("h", "q", "i"); s.Text() != "竹手戈" || s.Candidates == nil || s.Candidates.Items[0].Text != "我" {
			t.Fatalf("hqi：%+v", s)
		}
		if n := len(keys().Candidates.Items); n != map[bool]int{true: 1, false: 2}[hint] {
			t.Fatalf("「隱藏罕用字」%v 時 hqi 列出 %d 個字", hint, n)
		}
		if s := keys(" "); s.Commit != "我" || s.Text() != "" {
			t.Fatalf("空白送出「我」：%+v", s)
		}
		if s := keys("o", "n", "f", ","); s.Commit != "你，" {
			t.Fatalf("標點先送出反白的字：%+v", s)
		}
		if s := keys("z", "q"); s.Bell != hint || s.Commit != "" {
			t.Fatalf("打不出字的碼照「打錯注音時提示」（%v）響鈴：%+v", hint, s)
		}
		// 「打錯碼時猜字」接到引擎：onfz 的 z 不收，開著時多列出 onfb 的字。
		if h := c.health(); h["cangjie_typo_guess"] != strconv.FormatBool(guess) {
			t.Fatalf("health：%+v", h)
		}
		if s := keys(proto.KeyEscape, "o", "n", "f", "z"); s.Candidates == nil || len(s.Candidates.Items) > 1 != guess {
			t.Fatalf("打錯碼時猜字（%v）：%+v", guess, s.Candidates)
		}
		keys(proto.KeyEscape)
		// 引擎若不接受倉頡加這項風格規則，會把設定檔當成唯讀，切換簡體就存不進去。
		c.call(ipc.Envelope{Op: ipc.OpHandle, Session: id, Req: &proto.Request{Type: proto.OutputSimplified, On: true}})
		if saved, err := settings.Load(filepath.Join(dir, settings.FileName)); err != nil || !saved.OutputSimplified {
			t.Fatalf("切換簡體沒有存檔：%v", err)
		}
	}
}

// 升級上來的設定檔沒有「隱藏罕用字」欄位時，引擎要跟設定程式顯示的一樣，預設開。
func TestCangjieHideRareDefaultsOnInServer(t *testing.T) {
	dir, err := os.MkdirTemp("", "zc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(`{"schema":1,"keyboard_layout":"cangjie"}`), 0600); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "c.sock")
	startServer(t, serverBinary(t), "-data", toyData, "-user", filepath.Join(dir, "user.json"), "-socket", sock, "-legacy-socket", "")
	waitDial(t, sock)
	if h := dialClient(t, sock).health(); h["cangjie_hide_rare"] != "true" {
		t.Fatalf("health：%+v", h)
	}
}
