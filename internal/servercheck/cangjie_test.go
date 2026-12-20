//go:build nativecheck && !windows

package servercheck

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/settings"
)

// 倉頡三代：settings.json 的 keyboard_layout 是 cangjie 時，0c-server（macOS、Linux 外殼連的就是它）
// 在 health 回報 cangjie，字母打倉頡碼、空白送出第一個字、數字選字，標點直接送出。
func TestCangjieLayoutInServer(t *testing.T) {
	binary := serverBinary(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(`{"schema":1,"keyboard_layout":"cangjie","mixed_input":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "cangjie.sock")
	server := serverCommand(binary, "-data", toyData, "-user", filepath.Join(dir, "user.json"), "-socket", sock, "-legacy-socket", "")
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { server.Process.Signal(os.Interrupt); server.Wait() }()
	waitDial(t, sock)
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	call := func(env ipc.Envelope) ipc.Reply {
		t.Helper()
		if err := ipc.WriteFrame(conn, env); err != nil {
			t.Fatal(err)
		}
		var r ipc.Reply
		if err := ipc.ReadFrame(conn, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if health := call(ipc.Envelope{Op: ipc.OpHealth}); health.Info["keyboard_layout"] != "cangjie" {
		t.Fatalf("health 要回報 cangjie：%+v", health.Info)
	}
	open := call(ipc.Envelope{Op: ipc.OpOpen, Version: proto.Version})
	keys := func(ks ...string) *proto.Snapshot {
		t.Helper()
		var snap *proto.Snapshot
		for _, k := range ks {
			r := call(ipc.Envelope{Op: ipc.OpHandle, Session: open.Session, Req: &proto.Request{Type: proto.Key, Key: k}})
			if r.Snapshot == nil {
				t.Fatalf("%q 沒有回應：%+v", k, r)
			}
			snap = r.Snapshot
		}
		return snap
	}
	// 打碼時組字區顯示字根，候選窗列出同碼字；混打設定開著也不作用，字母照樣是倉頡碼。
	snap := keys("h", "q", "i")
	if snap.Text() != "竹手戈" || snap.Candidates == nil || len(snap.Candidates.Items) == 0 || snap.Candidates.Items[0].Text != "我" {
		t.Fatalf("hqi：%+v", snap)
	}
	if snap = keys(" "); snap.Commit != "我" || snap.Text() != "" {
		t.Fatalf("空白要送出「我」：%+v", snap)
	}
	if snap = keys("o", "n", "f", ","); snap.Commit != "你，" {
		t.Fatalf("onf 接著逗號要送出「你，」：%+v", snap)
	}
	if snap = keys("y", "r", "c", "r", "u", "1"); snap.Commit != "說" {
		t.Fatalf("yrcru 按 1 要送出「說」：%+v", snap)
	}
}
