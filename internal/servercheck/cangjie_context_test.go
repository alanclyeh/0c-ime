//go:build nativecheck && !windows

package servercheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/settings"
)

// cangjieLine 是 testdata/cases/cangjie_context_cases.tsv 的一列，欄位說明見同目錄的 README.md。
type cangjieLine struct {
	id        string
	codes     []string
	want, off string
}

func cangjieLines(t *testing.T) (lines []cangjieLine) {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/cases/cangjie_context_cases.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
		f := strings.Split(row, "\t")
		if len(f) != 4 {
			t.Fatalf("欄數不對：%q", row)
		}
		c := cangjieLine{f[0], strings.Fields(f[1]), f[2], f[3]}
		if n := len(c.codes); len([]rune(c.want)) != n || len([]rune(c.off)) != n {
			t.Fatalf("%s：碼與字數不同", c.id)
		}
		lines = append(lines, c)
	}
	return lines
}

// cangjieServer 啟動倉頡三代的 0c-server。neural 是放 0c-neural 與 select 的目錄，空字串表示沒有模型。
func cangjieServer(t *testing.T, data, neural string, context bool) *lockClient {
	t.Helper()
	dir, err := os.MkdirTemp("", "zc") // socket 路徑有長度上限，見 TestCangjieInServer
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if neural != "" { // 模型從資料包旁邊的 neural 目錄找
		for name, target := range map[string]string{"data": data, "neural": neural} {
			if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		data = filepath.Join(dir, "data")
	}
	file := fmt.Sprintf(`{"schema":1,"keyboard_layout":"cangjie","selection":"neural","document_context":%v}`, context)
	if err := os.WriteFile(filepath.Join(dir, settings.FileName), []byte(file), 0600); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "c.sock")
	startServer(t, serverBinary(t), "-data", data, "-user", filepath.Join(dir, "user.json"), "-socket", sock, "-legacy-socket", "")
	waitDial(t, sock)
	c := dialClient(t, sock)
	if neural != "" {
		for deadline := time.Now().Add(10 * time.Second); c.health()["selection_state"] != "ready"; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("模型沒有就緒：%+v", c.health())
			}
		}
	}
	return c
}

// typeCangjie 照使用者的打法打一句：每個碼打完就送出反白的字，並由外殼確認文字已在游標前。回傳每次反白的字。
// 反白的字不對時記下來，再改選 want 裡的字，後面的字才有正確的前文。
func typeCangjie(t *testing.T, c *lockClient, line cangjieLine) string {
	t.Helper()
	id := c.call(ipc.Envelope{Op: ipc.OpOpen, Version: proto.Version}).Session
	send := func(req proto.Request) *proto.Snapshot {
		t.Helper()
		r := c.call(ipc.Envelope{Op: ipc.OpHandle, Session: id, Req: &req})
		if !r.OK || r.Snapshot == nil {
			t.Fatalf("%s：%+v 得到 %+v", line.id, req, r)
		}
		return r.Snapshot
	}
	send(proto.Request{Type: proto.Context, ContextEnabled: true})
	var got strings.Builder
	for i, want := range []rune(line.want) {
		var snap *proto.Snapshot
		for _, k := range line.codes[i] {
			snap = send(proto.Request{Type: proto.Key, Key: string(k)})
		}
		if snap.Commit == "" { // 標點沒有候選，已經送出
			list := snap.Candidates
			if list == nil {
				t.Fatalf("%s：%s 沒有候選", line.id, line.codes[i])
			}
			got.WriteString(list.Items[list.Highlight].Text)
			pick := -1
			for _, item := range list.Items {
				if item.Text == string(want) {
					pick = item.ID
				}
			}
			if pick < 0 {
				t.Fatalf("%s：%s 的第一頁沒有「%c」：%+v", line.id, line.codes[i], want, list.Items)
			}
			snap = send(proto.Request{Type: proto.Select, Index: pick})
		} else {
			got.WriteString(snap.Commit)
		}
		if snap.Commit != string(want) {
			t.Fatalf("%s：%s 送出 %q，應為「%c」", line.id, line.codes[i], snap.Commit, want)
		}
		send(proto.Request{Type: proto.Context, On: true, ContextID: snap.ContextID})
	}
	return got.String()
}

// 沒有前文評分時，同碼的字照碼表順序反白。這裡沒有模型，設定本身的作用由 TestCangjieContextModel 檢查。含萬用字元的句子要真的字頻，留給 TestCangjieContextModel。
func TestCangjieContextTableOrder(t *testing.T) {
	c := cangjieServer(t, toyData, "", false)
	for _, line := range cangjieLines(t) {
		if strings.Contains(strings.Join(line.codes, ""), "*") {
			continue
		}
		if got := typeCangjie(t, c, line); got != line.off {
			t.Errorf("%s：\n得到 %s\n應為 %s", line.id, got, line.off)
		}
	}
}

// cangjieModel 回傳真的資料包，以及放 0c-neural 與 select 的目錄。環境變數沒有指定時略過測試。
func cangjieModel(t *testing.T) (string, string) {
	t.Helper()
	data, worker, model := os.Getenv("ZC_NATIVE_DATA"), os.Getenv("ZUIN_TEST_NEURAL_WORKER"), os.Getenv("ZUIN_TEST_NEURAL_PACKAGE")
	if data == "" || worker == "" || model == "" {
		t.Skip("未指定 ZC_NATIVE_DATA、ZUIN_TEST_NEURAL_WORKER 與 ZUIN_TEST_NEURAL_PACKAGE")
	}
	for _, path := range []*string{&data, &worker, &model} { // 符號連結的目標要用絕對路徑
		abs, err := filepath.Abs(*path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(abs); err != nil {
			t.Fatal(err)
		}
		*path = abs
	}
	neural := t.TempDir()
	for name, target := range map[string]string{"0c-neural": worker, "select": model} {
		if err := os.Symlink(target, filepath.Join(neural, name)); err != nil {
			t.Fatal(err)
		}
	}
	return data, neural
}

// 用真的字典、選字模型與 0c-neural 打同一批句子，「依前文選字」開與關各一次。
func TestCangjieContextModel(t *testing.T) {
	data, neural := cangjieModel(t)
	for _, context := range []bool{true, false} {
		c := cangjieServer(t, data, neural, context)
		for _, line := range cangjieLines(t) {
			want := line.off
			if context {
				want = line.want
			}
			if got := typeCangjie(t, c, line); got != want {
				t.Errorf("%s（依前文選字 %v）：\n得到 %s\n應為 %s", line.id, context, got, want)
			}
			// 沒有評分時退回碼表順序，看起來像選錯字。模型停止或連續逾時在這裡指出，偶發逾時仍是 ready。
			if h := c.health(); h["selection_state"] != "ready" {
				t.Fatalf("%s：打完後模型不在就緒狀態：%+v", line.id, h)
			}
		}
	}
}
