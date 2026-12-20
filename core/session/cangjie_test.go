package session_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/session"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
	"github.com/0c-biggo/0c-ime/internal/simplified"
)

func cangjieSession(t *testing.T) *session.Session {
	t.Helper()
	lex, sys := sessiontest.Pinyin()
	s := session.New(personal.NewModel(lex, sys))
	s.SetLayout(layout.Cangjie)
	return s
}

// cangjieType 逐鍵送出，回傳最後一個快照與一路上送出的文字。
func cangjieType(s *session.Session, keys ...string) (proto.Snapshot, string) {
	var snap proto.Snapshot
	var out strings.Builder
	for _, k := range keys {
		snap = s.Handle(proto.Request{Type: proto.Key, Key: k})
		out.WriteString(snap.Commit)
	}
	return snap, out.String()
}

func letters(code string) []string { return strings.Split(code, "") }

func candidateTexts(snap proto.Snapshot) []string {
	if snap.Candidates == nil {
		return nil
	}
	var out []string
	for _, it := range snap.Candidates.Items {
		out = append(out, it.Text)
	}
	return out
}

func TestCangjieTypesCharacters(t *testing.T) {
	s := cangjieSession(t)
	for _, c := range []struct{ code, want string }{
		{"onf", "你"}, {"hqi", "我"}, {"hapi", "的"}, {"oan", "們"}, {"wirm", "國"}, {"yrcru", "說"},
	} {
		snap, out := cangjieType(s, letters(c.code)...)
		if out != "" || !snap.Handled {
			t.Fatalf("%s：打碼時就送出 %q", c.code, out)
		}
		if got := snap.Text(); got != cangjieRadicals(c.code) {
			t.Errorf("%s：組字區 %q", c.code, got)
		}
		if len(snap.Preedit) != 1 || snap.Preedit[0].Style != proto.StylePending || !snap.Preedit[0].Unfinished {
			t.Errorf("%s：字根要是未完成的樣式：%+v", c.code, snap.Preedit)
		}
		if texts := candidateTexts(snap); len(texts) == 0 || texts[0] != c.want || snap.Candidates.Highlight != 0 {
			t.Errorf("%s：候選 %v", c.code, texts)
		}
		snap, out = cangjieType(s, " ")
		if out != c.want || snap.Preedit != nil || snap.Candidates != nil || s.Composing() {
			t.Errorf("%s 空白：送出 %q，快照 %+v", c.code, out, snap)
		}
	}
}

func cangjieRadicals(code string) string {
	r := map[rune]string{'a': "日", 'b': "月", 'c': "金", 'd': "木", 'e': "水", 'f': "火", 'g': "土", 'h': "竹", 'i': "戈", 'j': "十", 'k': "大", 'l': "中", 'm': "一",
		'n': "弓", 'o': "人", 'p': "心", 'q': "手", 'r': "口", 's': "尸", 't': "廿", 'u': "山", 'v': "女", 'w': "田", 'x': "難", 'y': "卜", 'z': "重"}
	var b strings.Builder
	for _, c := range code {
		b.WriteString(r[c])
	}
	return b.String()
}

func TestCangjieSelectsByKeyArrowAndMouse(t *testing.T) {
	s := cangjieSession(t)
	snap, _ := cangjieType(s, "a")
	if got := candidateTexts(snap); !slices.Equal(got, []string{"日", "曰"}) {
		t.Fatalf("a 的候選 %v", got)
	}
	if k := snap.Candidates.Items[1].Key; k != "2" {
		t.Errorf("第二個字的選字鍵 %q", k)
	}
	if _, out := cangjieType(s, "2"); out != "曰" {
		t.Errorf("按 2 送出 %q", out)
	}
	snap, _ = cangjieType(s, "a", proto.KeyDown)
	if snap.Candidates.Highlight != 1 {
		t.Errorf("↓ 之後反白 %d", snap.Candidates.Highlight)
	}
	if _, out := cangjieType(s, " "); out != "曰" {
		t.Errorf("↓ 再空白送出 %q", out)
	}
	cangjieType(s, "h", "q", "i")
	snap = s.Handle(proto.Request{Type: proto.Select, Index: 1})
	if snap.Commit != "牫" {
		t.Errorf("點選第二個送出 %q", snap.Commit)
	}
	cangjieType(s, "h", "q", "i")
	if snap = s.Handle(proto.Request{Type: proto.Select, Index: 9}); snap.Commit != "" || len(snap.Notices) == 0 {
		t.Errorf("點選不存在的候選：%+v", snap)
	}
}

func TestCangjieEditing(t *testing.T) {
	s := cangjieSession(t)
	snap, _ := cangjieType(s, "o", "n", "f", proto.KeyBackspace)
	if snap.Text() != "人弓" || !slices.Contains(candidateTexts(snap), "乞") {
		t.Errorf("退格後 %q %v", snap.Text(), candidateTexts(snap))
	}
	snap, _ = cangjieType(s, proto.KeyBackspace, proto.KeyBackspace)
	if snap.Preedit != nil || s.Composing() {
		t.Errorf("退光後還在組字：%+v", snap)
	}
	// 退光之後的退格交還應用程式。
	if snap, _ = cangjieType(s, proto.KeyBackspace); snap.Handled {
		t.Error("沒有碼時退格不該被吃掉")
	}
	snap, out := cangjieType(s, "o", "n", proto.KeyEscape)
	if out != "" || s.Composing() || snap.Preedit != nil {
		t.Errorf("Esc 沒清掉碼：%q %+v", out, snap)
	}
	if _, out = cangjieType(s, "o", "n", "f", proto.KeyEnter); out != "onf" {
		t.Errorf("Enter 照字面送出 %q", out)
	}
}

func TestCangjieRejectsImpossibleCodes(t *testing.T) {
	s := cangjieSession(t)
	snap, _ := cangjieType(s, "o", "n", "f", "z")
	if !snap.Bell || snap.Text() != "人弓火" {
		t.Errorf("onfz 沒有字要響鈴、碼不變：bell %v %q", snap.Bell, snap.Text())
	}
	snap, _ = cangjieType(s, proto.KeyEscape, "q", "q", "q")
	if snap.Bell || candidateTexts(snap)[0] != "掱" {
		t.Fatalf("qqq：%v", candidateTexts(snap))
	}
	snap, _ = cangjieType(s, proto.KeyEscape, "m", "m", "m", "m", "m", "m")
	if !snap.Bell || len([]rune(snap.Text())) > 5 {
		t.Errorf("第六碼要擋下：%q", snap.Text())
	}
	cangjieType(s, proto.KeyEscape)
	// 碼沒有字時空白響鈴，不送出。
	code := ""
	for _, c := range []string{"x", "xa", "xaa"} { // 難字首：有後續碼但本身沒有字的碼
		if snap, _ = cangjieType(s, letters(c)...); snap.Candidates == nil {
			code = c
			break
		}
		cangjieType(s, proto.KeyEscape)
	}
	if code != "" {
		snap, out := cangjieType(s, " ")
		if out != "" || !snap.Bell {
			t.Errorf("%s 沒有字，空白要響鈴：%q bell %v", code, out, snap.Bell)
		}
	}
}

func TestCangjiePunctuationAndIdleKeys(t *testing.T) {
	s := cangjieSession(t)
	for k, want := range map[string]string{",": "，", ".": "。", ";": "；", "<": "，", "?": "？", "[": "「"} {
		if snap, out := cangjieType(s, k); out != want || !snap.Handled || s.Composing() {
			t.Errorf("沒在打碼時 %q 送出 %q", k, out)
		}
	}
	if _, out := cangjieType(s, "o", "n", "f", ","); out != "你，" {
		t.Errorf("碼後打標點：%q", out)
	}
	for _, k := range []string{"1", "0", "/", "@", "-"} {
		if snap, _ := cangjieType(s, k); snap.Handled {
			t.Errorf("沒在打碼時 %q 要交還應用程式", k)
		}
	}
	snap, out := cangjieType(s, "o", "n", "f", proto.KeyTab)
	if out != "" || !snap.Bell || snap.Text() != "人弓火" {
		t.Errorf("打碼時 Tab 不收：%q %+v", out, snap)
	}
}

func TestCangjieSymbolMenuCommitsDirectly(t *testing.T) {
	s := cangjieSession(t)
	snap, _ := cangjieType(s, "`")
	if snap.Candidates == nil || len(snap.Candidates.Items) == 0 {
		t.Fatalf("` 沒開符號選單：%+v", snap)
	}
	first := snap.Candidates.Items[0]
	snap = s.Handle(proto.Request{Type: proto.Select, Index: first.ID})
	if snap.Commit == "" || s.Composing() {
		t.Errorf("符號選單選字要直接送出：%+v", snap)
	}
}

func TestCangjieEnglishToggleAndCommitRequest(t *testing.T) {
	s := cangjieSession(t)
	cangjieType(s, "o", "n")
	s.Handle(proto.Request{Type: proto.Toggle})
	if s.Composing() {
		t.Fatal("切到英文要清掉倉頡碼")
	}
	if snap, _ := cangjieType(s, "a"); snap.Handled {
		t.Error("英文模式的字母交還應用程式")
	}
	s.Handle(proto.Request{Type: proto.Toggle})
	cangjieType(s, "o", "n", "f")
	// 外殼替使用者結束組字（失焦）：打到一半的碼不送。
	if snap := s.Handle(proto.Request{Type: proto.Commit}); snap.Commit != "" || s.Composing() {
		t.Errorf("失焦送出 %q", snap.Commit)
	}
	cangjieType(s, "o", "n", "f")
	if snap := s.Handle(proto.Request{Type: proto.Cancel}); s.Composing() || snap.Preedit != nil {
		t.Error("Cancel 沒清掉碼")
	}
}

func TestCangjieSimplifiedOutput(t *testing.T) {
	s := cangjieSession(t)
	conv, err := simplified.TW2S()
	if err != nil {
		t.Fatal(err)
	}
	s.Simplified = conv
	if _, out := cangjieType(s, "o", "a", "n", " "); out != "们" {
		t.Errorf("輸出簡體字：們 送出 %q", out)
	}
	if _, out := cangjieType(s, "w", "i", "r", "m", " "); out != "国" {
		t.Errorf("輸出簡體字：國 送出 %q", out)
	}
}

func TestCangjieLetterSelectionKeysFallBackToDigits(t *testing.T) {
	s := cangjieSession(t)
	s.SelectionKeys = "asdfghjkl;"
	snap, _ := cangjieType(s, "a")
	if k := snap.Candidates.Items[1].Key; k != "2" {
		t.Errorf("字母選字鍵在倉頡改用數字：%q", k)
	}
	snap, _ = cangjieType(s, "a") // 字母照舊是碼：aa
	if snap.Text() != "日日" {
		t.Errorf("字母要加進碼：%q", snap.Text())
	}
	if _, out := cangjieType(s, "1"); out != "昌" {
		t.Errorf("數字選字：%q", out)
	}
}

func TestCangjiePaging(t *testing.T) {
	s := cangjieSession(t)
	// 找一個超過一頁的碼。
	var code string
	for _, c := range []string{"za", "zb", "zc"} {
		snap, _ := cangjieType(s, letters(c)...)
		if snap.Candidates != nil && snap.Candidates.Pages > 1 {
			code = c
			break
		}
		cangjieType(s, proto.KeyEscape)
	}
	if code == "" {
		t.Fatal("找不到超過一頁的碼")
	}
	snap, _ := cangjieType(s, proto.KeyPageDown)
	if snap.Candidates.Page != 1 {
		t.Fatalf("PageDown 之後第 %d 頁", snap.Candidates.Page)
	}
	want := snap.Candidates.Items[0].Text
	if _, out := cangjieType(s, "1"); out != want {
		t.Errorf("第二頁按 1 送出 %q，要 %q", out, want)
	}
	cangjieType(s, letters(code)...)
	snap = s.Handle(proto.Request{Type: proto.Page, Index: 1})
	if snap.Candidates.Page != 1 || snap.Candidates.Items[0].Text != want {
		t.Errorf("page 請求：%+v", snap.Candidates)
	}
}

func TestCangjieIdleKeys(t *testing.T) {
	idle := session.IdleKeys(layout.Cangjie, false, "equals")
	for _, k := range "abcdefghijklmnopqrstuvwxyz,.;`" {
		if !strings.ContainsRune(idle, k) {
			t.Errorf("閒置按鍵少了 %q：%q", k, idle)
		}
	}
	for _, k := range "0123456789/-" {
		if strings.ContainsRune(idle, k) {
			t.Errorf("閒置按鍵不該有 %q：%q", k, idle)
		}
	}
}
