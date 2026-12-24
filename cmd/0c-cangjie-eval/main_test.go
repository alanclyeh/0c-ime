package main

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/proto"
)

func TestCodebook(t *testing.T) {
	book := newCodebook()
	for _, c := range []struct{ char, best, plain string }{
		{"午", "xoj", "oj"},
		{"困", "xwd", "wd"},
		{"己", "su", "su"}, // 沒有難字碼，兩種打法都要選字
	} {
		if book.best[c.char] != c.best || book.plain[c.char] != c.plain {
			t.Errorf("%s：得到 %s 與 %s，應為 %s 與 %s", c.char, book.best[c.char], book.plain[c.char], c.best, c.plain)
		}
	}
}

func TestPlan(t *testing.T) {
	texts := func(job []step) (out []string) {
		for _, s := range job {
			out = append(out, s.text)
		}
		return out
	}
	book := newCodebook()
	// 們、的的碼只有一個字；只打到最後一個要量的字
	jobs, total := plan([]string{"們的", "們Ａ自己的"}, book, 0)
	if len(jobs) != 1 || !slices.Equal(texts(jobs[0]), []string{"們", "Ａ", "自", "己"}) {
		t.Errorf("要打的字：%v", jobs)
	}
	if total != (totals{han: 6, typed: 3}) {
		t.Errorf("字數：%+v", total)
	}
	jobs, _ = plan([]string{"我們我們我們我們"}, book, 4)
	n := 0
	for _, s := range slices.Concat(jobs...) {
		if s.wildcard != "" {
			n++
			if want := map[string]string{"我": "h*i", "們": "o*n"}[s.text]; s.wildcard != want {
				t.Errorf("%s：萬用字元 %s，應為 %s", s.text, s.wildcard, want)
			}
		}
	}
	if n != 4 {
		t.Errorf("量了 %d 個萬用字元，應為 4", n)
	}
}

func TestTally(t *testing.T) {
	r := newReport()
	r.best.count("己", "已", "己") // 改對
	r.best.count("已", "已", "己") // 改錯
	r.best.count("刻", "劇", "劇") // 仍要選字
	r.best.count("他", "他", "他")
	sum := newReport()
	sum.add(r)
	sum.add(r)
	b := sum.best
	if fixed, broken := b.summary(); fixed != 2 || broken != 2 {
		t.Errorf("改對 %d、改錯 %d", fixed, broken)
	}
	if got := top(map[string]int{"乙": 2, "甲": 1, "丙": 2}, 2); got != "丙 2、乙 2" {
		t.Errorf("top：%s", got)
	}
	if b.n != 8 || b.before != 4 || b.after != 4 || b.changed["已→己"] != 2 || len(b.changed) != 1 {
		t.Errorf("得到 %+v", b)
	}
}

func TestReadLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte(" 甲\r\n\n乙\n甲\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readLines([]string{path, path})
	if err != nil || !slices.Equal(got, []string{"甲", "乙"}) {
		t.Errorf("得到 %q、%v", got, err)
	}
}

// fakeEngine 照碼表回候選。有前文時反白第二個字，用來分辨「第一個字」與「反白的字」。log 記下收到的請求。
func fakeEngine(t *testing.T, conn net.Conn, log *[]string) {
	code, context, id := "", false, uint64(0)
	var items []proto.CandidateItem
	for {
		var req ipc.Envelope
		if ipc.ReadFrame(conn, &req) != nil {
			return
		}
		reply := ipc.Reply{OK: true, Session: 1}
		if r := req.Req; r != nil {
			snap := &proto.Snapshot{}
			switch {
			case r.Type == proto.Context:
				if r.On && r.ContextID != id {
					t.Errorf("確認的 ContextID %d，應為 %d", r.ContextID, id)
				}
				if !r.ContextEnabled {
					context = r.On
					*log = append(*log, map[bool]string{true: "確認", false: "清除"}[r.On])
				}
			case r.Type == proto.Select:
				id++
				snap.Commit, snap.ContextID, code = items[r.Index].Text, id, ""
				*log = append(*log, "送出"+snap.Commit)
			case r.Key == proto.KeyEscape:
				code = ""
				*log = append(*log, "Esc")
			default:
				code += r.Key
				chars := cangjie.Lookup(code)
				if strings.Contains(code, cangjie.Wildcard) {
					chars, _ = cangjie.Match(code)
				}
				items = nil
				for i, char := range chars[:min(len(chars), 9)] {
					items = append(items, proto.CandidateItem{ID: i, Text: char})
				}
				if len(items) > 0 {
					snap.Candidates = &proto.CandidateList{Items: items}
					if context && len(items) > 1 {
						snap.Candidates.Highlight = 1
					}
				}
			}
			reply.Snapshot = snap
		}
		if ipc.WriteFrame(conn, reply) != nil {
			return
		}
	}
}

func TestTypeLine(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	var log []string
	done := make(chan struct{})
	go func() { defer close(done); fakeEngine(t, server, &log) }()
	e := &engine{conn: client}
	r := newReport()
	jobs, _ := plan([]string{"abc他己已午"}, newCodebook(), 0)
	jobs[0][3].wildcard = "o*d" // 他 opd
	if err := e.typeLine(jobs[0], &r); err != nil {
		t.Fatal(err)
	}
	client.Close()
	<-done
	want := []string{
		"清除", "清除", "清除", // 沒有碼的字
		"Esc", "送出他", "確認", // 萬用字元先看再清掉
		"送出己", "確認",
		"送出已", "確認",
		"Esc", "送出午", "確認", // 午先打 oj 看，再打 xoj
	}
	if !slices.Equal(log, want) {
		t.Errorf("請求順序：\n得到 %v\n應為 %v", log, want)
	}
	// su 是「已、己」：第一個字是已，有前文時反白己。
	if b := r.best; b.n != 3 || b.before != 1 || b.after != 1 || b.changed["已→己"] != 1 {
		t.Errorf("避開同碼：%+v", b)
	}
	// oj 是「什、午」：有前文時反白午。
	if p := r.plain; p.n != 4 || p.before != 2 || p.after != 1 {
		t.Errorf("不用難字鍵：%+v", p)
	}
	first, _ := cangjie.Match("o*d")
	wrong := 0
	if first[0] != "他" {
		wrong = 1
	}
	if w := r.wildcard; w.n != 1 || w.after != wrong {
		t.Errorf("萬用字元：%+v", w)
	}
	if len(r.latency) == 0 {
		t.Error("沒有記下按鍵時間")
	}
}

func fake(t *testing.T) (*engine, *[]string, func()) {
	client, server := net.Pipe()
	log := &[]string{}
	done := make(chan struct{})
	go func() { defer close(done); fakeEngine(t, server, log) }()
	return &engine{conn: client}, log, func() { client.Close(); <-done }
}

// 要翻頁才有的符號不送出，清掉碼與前文後往下打。
func TestSymbolBeyondFirstPage(t *testing.T) {
	const code = "za" // ↑ 在這個碼的第 9 個字之後
	if slices.Index(cangjie.Lookup(code), "↑") < 9 {
		t.Fatal("↑ 已在第一頁，換一個符號")
	}
	e, log, stop := fake(t)
	r := newReport()
	err := e.typeLine([]step{{text: "↑", best: code, plain: code}, {text: "們", best: "oan", plain: "oan", han: true}}, &r)
	stop()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Esc", "清除", "送出們", "確認"}; !slices.Equal(*log, want) {
		t.Errorf("得到 %v，應為 %v", *log, want)
	}
}

// 模型不在就緒狀態時要停下來，不能把固定順序當成選字結果。
func TestReady(t *testing.T) {
	for state, ok := range map[string]bool{"ready": true, "loading": false} {
		client, server := net.Pipe()
		go func() {
			var req ipc.Envelope
			if ipc.ReadFrame(server, &req) == nil {
				ipc.WriteFrame(server, ipc.Reply{OK: true, Info: map[string]string{"selection_state": state}})
			}
		}()
		if err := (&engine{conn: client}).ready(); (err == nil) != ok {
			t.Errorf("%s：%v", state, err)
		}
		client.Close()
	}
}
