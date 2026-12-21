//go:build nativecheck && !windows

package servercheck

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/settings"
)

// settings.json 選倉頡三代時，桌面外殼連的 0c-server 在 health 回報 cangjie，並照倉頡碼打字。
// 規則本身由 internal/sessiontest 的共用案例檢查，這裡只看設定有沒有接到引擎。
func TestCangjieInServer(t *testing.T) {
	for _, hint := range []bool{true, false} {
		// socket 路徑有長度上限，macOS 的 t.TempDir() 會超過。
		dir, err := os.MkdirTemp("", "zc")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		file := fmt.Sprintf(`{"schema":1,"keyboard_layout":"cangjie","mixed_input":true,"toneless":true,"zhuyin_error_hint":%v}`, hint)
		if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
		sock := filepath.Join(dir, "c.sock")
		startServer(t, serverBinary(t), "-data", toyData, "-user", filepath.Join(dir, "user.json"), "-socket", sock, "-legacy-socket", "")
		waitDial(t, sock)
		c := dialClient(t, sock)
		if h := c.health(); h["keyboard_layout"] != "cangjie" {
			t.Fatalf("health：%+v", h)
		}
		id := c.call(ipc.Envelope{Op: ipc.OpOpen, Version: proto.Version}).Session
		keys := func(ks ...string) (snap *proto.Snapshot) {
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
		if s := keys(" "); s.Commit != "我" || s.Text() != "" {
			t.Fatalf("空白送出「我」：%+v", s)
		}
		if s := keys("o", "n", "f", ","); s.Commit != "你，" {
			t.Fatalf("標點先送出反白的字：%+v", s)
		}
		if s := keys("z", "q"); s.Bell != hint || s.Commit != "" {
			t.Fatalf("打不出字的碼照「打錯注音時提示」（%v）響鈴：%+v", hint, s)
		}
	}
}
