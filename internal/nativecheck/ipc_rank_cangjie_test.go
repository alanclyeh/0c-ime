//go:build (nativecheck || nativegolden) && (linux || darwin || windows)

package nativecheck

import (
	"path/filepath"
	"testing"

	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
)

// C 引擎跑 Go 引擎的同一份依前文選字案例，評分器收到的前文也要相同。
func TestCangjieRank(t *testing.T) {
	sessiontest.RunCangjieRank(t, func(t *testing.T, rank sessiontest.CangjieRank) (func(proto.Request) proto.Snapshot, func() []string) {
		const cangjieLayout = 5 << 6
		m := rankModel{Bonus: rank.Bonus, TextMode: true, TextWeight: 2, ContextOff: rank.ContextOff, CangjieGuess: rank.Guess}
		if rank.Failure {
			m.Failure = "error"
		}
		flags := cangjieLayout
		if rank.English {
			flags |= 4 // 英文模式自動補字
		}
		if rank.HideRare {
			flags |= ipcHideRare
		}
		p := basicStyle()
		p.Behavior.CapsLockEnglish = true
		s := styledModelBox(t, sessiontest.Pinyin, flags, m, p)
		return s.send, func() []string {
			var contexts []string
			for _, p := range rankPackets(s) {
				contexts = append(contexts, p.context)
			}
			return contexts
		}
	})
}

// C 引擎跑 Go 引擎的同一份聯想案例。神經選字關著時走沒有評分器的引擎；要改其他設定的案例走有評分器的那條路。
func TestCangjieFollow(t *testing.T) {
	sessiontest.RunCangjieFollow(t, func(t *testing.T, opt sessiontest.CangjieFollow) func(proto.Request) proto.Snapshot {
		const cangjieLayout = 5 << 6
		flags := cangjieLayout
		p := basicStyle()
		if opt.Neural || opt.Off || opt.ContextOff || opt.Guess {
			m := rankModel{TextMode: true, TextWeight: 2, ContextOff: opt.ContextOff, CangjieGuess: opt.Guess, Off: opt.Off, NoScorer: !opt.Neural}
			return styledModelBox(t, sessiontest.Follow, flags, m, p).send
		}
		e := connectEngine(t, startStyledIPC(t, sessionData(t, sessiontest.Follow), flags|ipcNoErrorHint, filepath.Join(t.TempDir(), "user.json"), p, styleBits(p.Behavior, flags)))
		box := &sessionBox{engine: e, id: e.open(proto.ModeZhuyin)}
		if opt.Simplified {
			box.send(proto.Request{Type: proto.OutputSimplified, On: true})
		}
		return box.send
	})
}
