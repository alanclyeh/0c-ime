package session

import (
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/core/proto"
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
