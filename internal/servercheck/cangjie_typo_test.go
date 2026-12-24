//go:build nativecheck && !windows

package servercheck

import (
	"math/rand"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/proto"
)

// corrected 是按錯的鍵不收、響鈴之後補按對的鍵。這時收下的碼就是對的，猜字不該搶走反白，另外計算。
const corrected = "響鈴後補對"

// slips 是模擬的四種手誤：按到隔壁鍵、相鄰兩鍵打反、少按、多按。打不出這種手誤時回傳空字串。
var slips = map[string]func(*rand.Rand, string) string{
	"隔壁鍵": func(r *rand.Rand, code string) string {
		i := r.Intn(len(code))
		return code[:i] + besideKey(r, code[i]) + code[i+1:]
	},
	"對調": func(r *rand.Rand, code string) string {
		if len(code) < 2 {
			return ""
		}
		i := r.Intn(len(code) - 1)
		return code[:i] + code[i+1:i+2] + code[i:i+1] + code[i+2:]
	},
	"少按": func(r *rand.Rand, code string) string {
		i := r.Intn(len(code))
		return code[:i] + code[i+1:]
	},
	"多按": func(r *rand.Rand, code string) string {
		i := r.Intn(len(code))
		extra := code[i : i+1]
		if r.Intn(2) == 0 {
			extra = besideKey(r, code[i])
		}
		return code[:i+1] + extra + code[i+1:]
	},
	corrected: func(r *rand.Rand, code string) string {
		for range 20 {
			i := r.Intn(len(code))
			if wrong := besideKey(r, code[i]); !cangjie.Viable(code[:i] + wrong) {
				return code[:i] + wrong + code[i:]
			}
		}
		return ""
	},
}

// besideKey 照鍵盤隨機取 key 的隔壁鍵，跟引擎的表分開寫。
func besideKey(r *rand.Rand, key byte) string {
	beside := map[byte]string{'q': "wa", 'w': "qeas", 'e': "wrsd", 'r': "etdf", 't': "ryfg", 'y': "tugh", 'u': "yihj", 'i': "uojk", 'o': "ipkl", 'p': "ol",
		'a': "qwsz", 's': "weadzx", 'd': "ersfxc", 'f': "rtdgcv", 'g': "tyfhvb", 'h': "yugjbn", 'j': "uihknm", 'k': "iojlm", 'l': "opk",
		'z': "asx", 'x': "sdzc", 'c': "dfxv", 'v': "fgcb", 'b': "ghvn", 'n': "hjbm", 'm': "jkn"}[key]
	i := r.Intn(len(beside))
	return beside[i : i+1]
}

// 用真的字典與選字模型模擬打錯碼，看得出打錯時，反白的字要夠常是原本想打的字。數字與門檻見 core/cangjie/typo-guess.md。
// 句子取自本 repo 的說明文件，前文都由引擎自己送出、外殼確認。
func TestCangjieTypoModel(t *testing.T) {
	data, neural := cangjieModel(t)
	codes := map[string]string{}
	for _, code := range cangjie.Codes() {
		for _, char := range cangjie.Lookup(code) {
			if old, ok := codes[char]; !ok || strings.ContainsAny(old, "xz") {
				codes[char] = code
			}
		}
	}
	var runs [][]rune // 連續打得出來的漢字
	for _, path := range []string{"../../README.md", "../../CHANGELOG.md", "../../platforms/macos/README.md"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range regexp.MustCompile(`\p{Han}{6,}`).FindAllString(string(raw), -1) {
			runs = append(runs, []rune(run))
		}
	}
	for _, c := range []struct {
		name    string
		context bool
		least   float64
	}{{"依前文", true, 0.90}, {"只看字頻", false, 0.75}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(1))
			client := cangjieServer(t, data, neural, c.context)
			seen, right := map[string]int{}, map[string]int{}
			for range 60 {
				typeWithSlips(t, client, r, runs[r.Intn(len(runs))], codes, func(kind string, ok bool) {
					for _, k := range []string{kind, "全部"} {
						if k == "全部" && kind == corrected {
							continue
						}
						seen[k]++
						if ok {
							right[k]++
						}
					}
				})
			}
			if h := client.health(); h["selection_state"] != "ready" {
				t.Fatalf("模型不在就緒狀態：%+v", h)
			}
			for k, n := range seen {
				t.Logf("%s：%d 次看得出打錯，第一個就對 %.1f%%", k, n, 100*float64(right[k])/float64(n))
			}
			if float64(right[corrected]) < 0.95*float64(seen[corrected]) {
				t.Errorf("響鈴後補按對的鍵，%d 次裡只有 %d 次反白原本的字", seen[corrected], right[corrected])
			}
			if n := seen["全部"]; n < 300 || float64(right["全部"]) < c.least*float64(n) {
				t.Errorf("%d 次裡第一個就對 %d 次，應不低於 %.0f%%", n, right["全部"], 100*c.least)
			}
		})
	}
}

// typeWithSlips 打一段字。第三個字起，每個字先照四種手誤各打一次再清掉，最後打對的碼送出，當成後面的前文。
// 看得出打錯（響鈴，或沒有字而按了空白）時回報手誤的種類與反白的字對不對。
func typeWithSlips(t *testing.T, c *lockClient, r *rand.Rand, text []rune, codes map[string]string, report func(string, bool)) {
	t.Helper()
	id := c.call(ipc.Envelope{Op: ipc.OpOpen, Version: proto.Version}).Session
	defer c.call(ipc.Envelope{Op: ipc.OpClose, Session: id})
	send := func(req proto.Request) *proto.Snapshot {
		t.Helper()
		reply := c.call(ipc.Envelope{Op: ipc.OpHandle, Session: id, Req: &req})
		if !reply.OK || reply.Snapshot == nil {
			t.Fatalf("%+v 得到 %+v", req, reply)
		}
		return reply.Snapshot
	}
	key := func(k string) *proto.Snapshot { return send(proto.Request{Type: proto.Key, Key: k}) }
	send(proto.Request{Type: proto.Context, ContextEnabled: true})
	for i, want := range text {
		code := codes[string(want)]
		if code == "" || !unicode.Is(unicode.Han, want) {
			return
		}
		for _, kind := range []string{"隔壁鍵", "對調", "少按", "多按", corrected} {
			typed := slips[kind](r, code)
			if i < 2 || typed == "" || typed == code {
				continue
			}
			var snap *proto.Snapshot
			wrong := false
			for _, k := range typed {
				snap = key(string(k))
				wrong = wrong || snap.Bell
			}
			if snap.Candidates == nil {
				snap, wrong = key(" "), true
			}
			if wrong {
				list := snap.Candidates
				report(kind, list != nil && list.Items[list.Highlight].Text == string(want))
			}
			if snap = key(proto.KeyEscape); snap.Text() != "" || snap.Commit != "" {
				t.Fatalf("%s 清不掉：%+v", typed, snap)
			}
		}
		var snap *proto.Snapshot
		for _, k := range code {
			snap = key(string(k))
		}
		for page := 1; ; page++ {
			for _, item := range snap.Candidates.Items {
				if item.Text == string(want) {
					snap = send(proto.Request{Type: proto.Select, Index: item.ID})
					break
				}
			}
			if snap.Commit != "" || page >= snap.Candidates.Pages {
				break
			}
			snap = send(proto.Request{Type: proto.Page, Index: page})
		}
		if snap.Commit != string(want) {
			t.Fatalf("%s 送出 %q，應為「%c」", code, snap.Commit, want)
		}
		send(proto.Request{Type: proto.Context, On: true, ContextID: snap.ContextID})
	}
}
