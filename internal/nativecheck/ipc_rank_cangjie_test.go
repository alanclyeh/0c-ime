//go:build (nativecheck || nativegolden) && (linux || darwin || windows)

package nativecheck

import (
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
