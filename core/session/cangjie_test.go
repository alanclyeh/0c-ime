package session

import (
	"errors"
	"maps"
	"reflect"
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
	s.Handle(proto.Request{Type: proto.Key, Key: proto.KeyEscape})
	for _, k := range "**ji4" { // 查碼不收的聲調也一樣
		if snap := s.Handle(proto.Request{Type: proto.Key, Key: string(k)}); snap.Bell || !snap.Handled {
			t.Errorf("查碼 %q：bell=%v handled=%v", k, snap.Bell, snap.Handled)
		}
	}
	if got := s.View().Text(); got != "查ㄨㄛ" {
		t.Errorf("聲調不該收進來：%q", got)
	}
}

func TestCangjieLookupWords(t *testing.T) {
	lex, sys := sessiontest.CangjieLookupWords()
	s := New(personal.NewModel(lex, sys))
	s.SetLayout(layout.Cangjie)
	sessiontest.RunCangjieLookup(t, s.Handle)
}

func TestCangjieRank(t *testing.T) {
	sessiontest.RunCangjieRank(t, func(t *testing.T, rank sessiontest.CangjieRank) (func(proto.Request) proto.Snapshot, func() []string) {
		lex, sys := sessiontest.Pinyin()
		s := New(personal.NewModel(lex, sys))
		s.SetLayout(layout.Cangjie)
		s.DocumentContextOff = rank.ContextOff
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

func TestCangjieMisses(t *testing.T) {
	sessiontest.RunCangjieMisses(t, func(t *testing.T, noLearning bool) sessiontest.CangjieMissBox {
		lex, sys := sessiontest.Pinyin()
		s := New(personal.NewModel(lex, sys))
		s.SetLayout(layout.Cangjie)
		s.NoLearning, s.CangjieGuess = noLearning, true
		return sessiontest.CangjieMissBox{Handle: s.Handle, Misses: func() map[string]sessiontest.CangjieMiss {
			out := map[string]sessiontest.CangjieMiss{}
			for w, m := range s.model.Store.CangjieMisses {
				out[w] = sessiontest.CangjieMiss{Code: m.Code, Typed: m.Typed, Count: m.Count, Right: m.Right}
			}
			return out
		}, Reset: func() {
			s.model.ResetStore()
			s.ForgetLearning()
		}}
	})
}

func TestCangjieMissesLoadDamaged(t *testing.T) {
	st, err := personal.LoadStore(strings.NewReader(sessiontest.DamagedCangjieStore))
	if err != nil {
		t.Fatal(err)
	}
	delete(st.CangjieMisses, "丟")
	got := map[string]sessiontest.CangjieMiss{}
	for w, m := range st.CangjieMisses {
		got[w] = sessiontest.CangjieMiss{Code: m.Code, Typed: m.Typed, Count: m.Count, Right: m.Right}
	}
	if !maps.Equal(got, sessiontest.KeptCangjieMisses) {
		t.Fatalf("留下 %v", got)
	}
}

func TestCangjieFollow(t *testing.T) {
	sessiontest.RunCangjieFollow(t, func(t *testing.T, opt sessiontest.CangjieFollow) func(proto.Request) proto.Snapshot {
		lex, sys := sessiontest.Follow()
		s := New(personal.NewModel(lex, sys))
		s.SetLayout(layout.Cangjie)
		s.CangjieFollow, s.CangjieGuess, s.DocumentContextOff = !opt.Off, opt.Guess, opt.ContextOff
		if opt.Neural {
			s.Rerank = rerank.Options{ContextRunes: rerank.MaxContextRunes}
		}
		if opt.Simplified {
			conv, err := simplified.TW2S()
			if err != nil {
				t.Fatal(err)
			}
			s.Simplified = conv
		}
		return s.Handle
	})
}
