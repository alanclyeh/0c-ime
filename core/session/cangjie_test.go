package session

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/rerank"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
	"github.com/0c-biggo/0c-ime/internal/simplified"
)

func openCangjie(t *testing.T, opt sessiontest.CangjieOptions) func(proto.Request) proto.Snapshot {
	t.Helper()
	lex, sys := sessiontest.Pinyin()
	s := New(personal.NewModel(lex, sys))
	s.SetLayout(layout.Cangjie)
	s.ZhuyinErrorHint = true
	s.CapsLockEnglish = true
	s.HideRare = opt.HideRare
	s.SelectionKeys = opt.SelectionKeys
	s.CandidateColumns = opt.Columns
	if opt.PageSize9 {
		s.InputStyle.CandidatePageSize = 9
	}
	if opt.Simplified {
		conv, err := simplified.TW2S()
		if err != nil {
			t.Fatal(err)
		}
		s.Simplified = conv
	}
	s.CangjieGuess = opt.Guess
	s.ShiftSymbolHalfwidth, s.AllSymbolsHalfwidth = opt.ShiftHalfwidth, opt.AllHalfwidth
	return s.Handle
}

func TestCangjie(t *testing.T) { sessiontest.RunCangjie(t, openCangjie) }

// IdleKeys 列出的按鍵跟沒在打碼時實際處理的相同：字母與萬用字元都是倉頡碼，數字與 / - @ 交還應用程式。
func TestCangjieIdleKeys(t *testing.T) {
	idle := IdleKeys(layout.Cangjie, true, "equals")
	for k := '!'; k <= '~'; k++ {
		snap := openCangjie(t, sessiontest.CangjieOptions{})(proto.Request{Type: proto.Key, Key: string(k)})
		if listed := strings.ContainsRune(idle, k); snap.Handled != listed {
			t.Errorf("%q：handled=%v，IdleKeys 有沒有列 %v", k, snap.Handled, listed)
		}
	}
}

// 整張碼表的每個碼，猜字開或關時每一鍵的畫面都相同。
func TestCangjieGuessLeavesCorrectCodesAlone(t *testing.T) {
	off, on := openCangjie(t, sessiontest.CangjieOptions{}), openCangjie(t, sessiontest.CangjieOptions{Guess: true})
	for _, code := range cangjie.Codes() {
		for _, k := range code + " " {
			req := proto.Request{Type: proto.Key, Key: string(k)}
			if a, b := off(req), on(req); !reflect.DeepEqual(a, b) {
				t.Fatalf("%s 的 %q：關 %+v，開 %+v", code, k, a, b)
			}
		}
	}
}

// 關閉「打錯注音時提示」時，不收的碼不響鈴。
func TestCangjieErrorHintOff(t *testing.T) {
	lex, sys := sessiontest.Pinyin()
	s := New(personal.NewModel(lex, sys))
	s.SetLayout(layout.Cangjie)
	for _, k := range "onfz" {
		if snap := s.Handle(proto.Request{Type: proto.Key, Key: string(k)}); snap.Bell || !snap.Handled {
			t.Errorf("%q：bell=%v handled=%v", k, snap.Bell, snap.Handled)
		}
	}
	if got := s.View().Text(); got != "人弓火" {
		t.Errorf("z 不該收進來：%q", got)
	}
}

// 每個碼收起罕用字時都還有字可選，已列出的字編號不變；按 Tab 後跟關閉設定時完全相同。
func TestCangjieHideRareKeepsEveryCharacter(t *testing.T) {
	lex, sys := sessiontest.Pinyin()
	open := func(hide bool) *Session {
		s := New(personal.NewModel(lex, sys))
		s.SetLayout(layout.Cangjie)
		s.HideRare = hide
		return s
	}
	items := func(s *Session) (out []string) {
		if s.cand == nil {
			return nil
		}
		for _, c := range s.cand.items {
			out = append(out, c.Entry.Surface)
		}
		return out
	}
	press := func(s *Session, k string) { s.Handle(proto.Request{Type: proto.Key, Key: k}) }
	off, on := open(false), open(true)
	hidden := 0
	for _, code := range cangjie.Codes() {
		press(off, proto.KeyEscape)
		press(on, proto.KeyEscape)
		for _, k := range code {
			press(off, string(k))
			press(on, string(k))
		}
		all, shown := items(off), items(on)
		if len(shown) == 0 || !slices.Equal(shown, all[:len(shown)]) {
			t.Fatalf("%s：列出 %v，關閉時是 %v", code, shown, all)
		}
		if len(shown) < len(all) {
			hidden++
		}
		press(on, proto.KeyTab)
		if got := items(on); !slices.Equal(got, all) {
			t.Fatalf("%s：展開後 %v，關閉時是 %v", code, got, all)
		}
	}
	if hidden == 0 {
		t.Fatal("沒有任何碼收起罕用字")
	}
}

func TestCangjieRank(t *testing.T) {
	sessiontest.RunCangjieRank(t, func(t *testing.T, rank sessiontest.CangjieRank) (func(proto.Request) proto.Snapshot, func() []string) {
		lex, sys := sessiontest.Pinyin()
		s := New(personal.NewModel(lex, sys))
		s.SetLayout(layout.Cangjie)
		s.DocumentContextOff, s.HideRare = rank.ContextOff, rank.HideRare
		s.CangjieGuess = rank.Guess
		s.EnglishAutocomplete, s.CapsLockEnglish = rank.English, true
		chars := map[rune]bool{}
		for _, r := range sessiontest.CangjieRankChars {
			chars[r] = true
		}
		var contexts []string
		s.Rerank = rerank.Options{ContextRunes: rerank.MaxContextRunes, Weight: 1, TextWeight: 2, TextMargin: 1, Chars: chars,
			Scorer: rankFunc(func(r rerank.Request) ([]float64, error) {
				contexts = append(contexts, r.Context)
				if rank.Failure {
					return nil, errors.New("逾時")
				}
				scores := make([]float64, len(r.Candidates))
				for i, c := range r.Candidates {
					scores[i] = rank.Bonus[c.Text]
				}
				return scores, nil
			})}
		return s.Handle, func() []string { return contexts }
	})
}
