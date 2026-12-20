package session_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"testing"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/session"
	"github.com/0c-biggo/0c-ime/internal/cangjietest"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
	"github.com/0c-biggo/0c-ime/internal/simplified"
)

var updateCangjie = flag.Bool("update-cangjie", false, "從 Go 引擎重新產生 internal/cangjietest/sessions.json")

const cangjieScenarioFile = "../../internal/cangjietest/sessions.json"

// cangjieScenarios 是 Go 與 C 引擎共用的倉頡情境（internal/cangjietest）。字串裡每個字元是一個按鍵；
// 其他請求用 req。詞庫同 C 測試的亂數詞庫（sessiontest.GoldenSession）。
func cangjieScenarios() []cangjietest.Case {
	keys := func(s string) []proto.Request {
		var out []proto.Request
		for _, r := range s {
			out = append(out, proto.Request{Type: proto.Key, Key: string(r)})
		}
		return out
	}
	key := func(k string) []proto.Request { return []proto.Request{{Type: proto.Key, Key: k}} }
	req := func(r proto.Request) []proto.Request { return []proto.Request{r} }
	mk := func(name string, setup cangjietest.Setup, parts ...[]proto.Request) cangjietest.Case {
		c := cangjietest.Case{Name: name, Setup: setup}
		for _, p := range parts {
			for _, r := range p {
				c.Steps = append(c.Steps, cangjietest.Step{Req: r})
			}
		}
		return c
	}
	none := cangjietest.Setup{}
	return []cangjietest.Case{
		mk("常用字", none, keys("onf "), keys("hqi "), keys("hapi "), keys("oan "), keys("wirm "), keys("yrcru ")),
		mk("選字鍵、方向鍵與滑鼠", none, keys("a2"), keys("a"), key(proto.KeyDown), keys(" "),
			keys("hqi"), req(proto.Request{Type: proto.Select, Index: 1}),
			keys("hqi"), req(proto.Request{Type: proto.Select, Index: 9}), key(proto.KeyEscape)),
		mk("退格、Esc 與 Enter", none, keys("onf"), key(proto.KeyBackspace), key(proto.KeyBackspace),
			key(proto.KeyBackspace), key(proto.KeyBackspace),
			keys("onf"), key(proto.KeyEscape), keys("onf"), key(proto.KeyEnter),
			keys("onf"), req(proto.Request{Type: proto.Backspace}), req(proto.Request{Type: proto.Backspace}), keys(" ")),
		mk("沒有字的碼", none, keys("onfz"), key(proto.KeyEscape), keys("qqq "), keys("yrcrua"), key(proto.KeyEscape),
			keys("x "), key(proto.KeyEscape)),
		mk("標點與閒置按鍵", none, keys(",.;<?['\\"), keys("onf,"), keys("hqi."), keys("x,"),
			keys("10/@-"), key(proto.KeyEnter), keys(" "), key(proto.KeyLeft),
			keys("onf"), key(proto.KeyTab), key(proto.KeyEscape)),
		mk("大寫字母", none, keys("oA"), key(proto.KeyEscape), keys("A")),
		mk("符號選單", none, keys("`1")),
		mk("中英切換與失焦", none, keys("on"), req(proto.Request{Type: proto.Toggle}), keys("a"),
			req(proto.Request{Type: proto.Toggle}), keys("onf"), req(proto.Request{Type: proto.Commit}),
			keys("onf"), req(proto.Request{Type: proto.Cancel}),
			keys("onf"), req(proto.Request{Type: proto.Candidates}), req(proto.Request{Type: proto.Close}), keys("onf ")),
		mk("翻頁", none, keys("zd"), key(proto.KeyPageDown), key(proto.KeyPageDown), key(proto.KeyPageUp),
			key(proto.KeyEnd), key(proto.KeyHome), key(proto.KeyRight), key(proto.KeyUp),
			req(proto.Request{Type: proto.Page, Index: 2}), keys("3"),
			keys("zd"), req(proto.Request{Type: proto.Page, Index: 99}), req(proto.Request{Type: proto.Select, Index: 85})),
		mk("每頁九個", cangjietest.Setup{Flags: cangjietest.PageSize9}, keys("zd"), key(proto.KeyPageDown), keys("9"),
			keys("zd0"), key(proto.KeyEscape)),
		mk("字母選字鍵改用數字", cangjietest.Setup{Keys: "asdfghjkl;"}, keys("a"), keys("2"), keys("hqi;")),
		mk("五欄候選", cangjietest.Setup{Columns: 5}, keys("a"), key(proto.KeyRight), keys(" ")),
		// 萬用字元：h*i 列出 hi、hqi……的字；選「我」（滑鼠）後提示正確字根。只有 *、連打 * 與沒有字的樣式響鈴。
		mk("萬用字元", none, keys("h*i"), req(proto.Request{Type: proto.Select, Index: slices.Index(cangjie.Match("h*i"), "我")}),
			keys("*qi "), keys("*"), keys(" "), keys("*"), key(proto.KeyBackspace), key(proto.KeyBackspace),
			keys("o*f"), key(proto.KeyBackspace), key(proto.KeyBackspace), keys("nf"), key(proto.KeyEnter),
			keys("h*izzz"), key(proto.KeyEscape), keys("hqi ")),
		mk("輸出簡體字", cangjietest.Setup{Flags: cangjietest.Simplified}, keys("oan "), keys("wirm "), keys("yrcru ")),
	}
}

func cangjieScenarioSession(t *testing.T, setup cangjietest.Setup) *session.Session {
	t.Helper()
	lex, sys, _ := sessiontest.GoldenSession()
	s := session.New(personal.NewModel(lex, sys))
	s.SetLayout(layout.Cangjie)
	s.ZhuyinErrorHint = true
	s.CapsLockEnglish = true
	s.SelectionKeys = setup.Keys
	s.CandidateColumns = setup.Columns
	if setup.Flags&cangjietest.PageSize9 != 0 {
		s.InputStyle.CandidatePageSize = 9
	}
	if setup.Flags&cangjietest.Simplified != 0 {
		conv, err := simplified.TW2S()
		if err != nil {
			t.Fatal(err)
		}
		s.Simplified = conv
	}
	return s
}

// TestCangjieScenarios 跑共用情境。C 引擎在 internal/nativecheck 的 TestCangjieScenarios 跑同一份檔案。
func TestCangjieScenarios(t *testing.T) {
	cases := cangjieScenarios()
	for i := range cases {
		s := cangjieScenarioSession(t, cases[i].Setup)
		for j := range cases[i].Steps {
			cases[i].Steps[j].Want = cangjietest.ViewOf(s.Handle(cases[i].Steps[j].Req))
		}
	}
	data, err := json.MarshalIndent(cases, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if *updateCangjie {
		if err := os.WriteFile(cangjieScenarioFile, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	stored, err := os.ReadFile(cangjieScenarioFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, data) {
		want, _ := cangjietest.Cases()
		for i := range cases {
			for j := range cases[i].Steps {
				if i >= len(want) || j >= len(want[i].Steps) {
					t.Fatalf("%s 第 %d 步：sessions.json 沒有這一步，請以 -update-cangjie 重新產生", cases[i].Name, j+1)
				}
				got, _ := json.Marshal(cases[i].Steps[j].Want)
				exp, _ := json.Marshal(want[i].Steps[j].Want)
				if !bytes.Equal(got, exp) {
					t.Fatalf("%s 第 %d 步 %+v：\n得到 %s\n預期 %s", cases[i].Name, j+1, cases[i].Steps[j].Req, got, exp)
				}
			}
		}
		t.Fatal("sessions.json 與情境不同，請以 -update-cangjie 重新產生並檢查 diff")
	}
}

// 用萬用字元選了字時提示正確字根；直接打碼選字時不提示。
func TestCangjieWildcardShowsCode(t *testing.T) {
	s := cangjieScenarioSession(t, cangjietest.Setup{})
	for _, k := range "h*i" {
		s.Handle(proto.Request{Type: proto.Key, Key: string(k)})
	}
	snap := s.Handle(proto.Request{Type: proto.Select, Index: slices.Index(cangjie.Match("h*i"), "我")})
	if snap.Commit != "我" || !slices.Contains(snap.Notices, "我：竹手戈 hqi") {
		t.Fatalf("選「我」：送出 %q、提示 %q", snap.Commit, snap.Notices)
	}
	for _, k := range "hqi" {
		s.Handle(proto.Request{Type: proto.Key, Key: string(k)})
	}
	if snap := s.Handle(proto.Request{Type: proto.Key, Key: " "}); snap.Commit != "我" || len(snap.Notices) != 0 {
		t.Fatalf("hqi 空白：送出 %q、提示 %q", snap.Commit, snap.Notices)
	}
}
