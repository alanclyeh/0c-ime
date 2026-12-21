//go:build nativecheck || nativegolden

package nativecheck

import (
	"fmt"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
)

// 編進 C 引擎的碼表與 Go 的 core/cangjie 相同：每個碼、碼的每個開頭，以及表外的碼，查到的字與能不能再打都一樣。
func TestCangjieTableMatchesGo(t *testing.T) {
	codes := map[string]bool{"zzzzz": true, "hqiaa": true, "abcdef": true}
	for _, code := range cangjie.Codes() {
		for n := range len(code) {
			codes[code[:n+1]] = true
		}
		codes[code+"x"] = true
	}
	var commands, want []string
	for code := range codes {
		commands = append(commands, "cangjie\t"+code+"\t")
		viable := "0"
		if cangjie.Viable(code) {
			viable = "1"
		}
		want = append(want, viable+"\t"+strings.Join(cangjie.Lookup(code), ""))
	}
	got := decodeLines(t, modelFiles(t, t.TempDir()), commands)[1:]
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s C %q，Go %q", commands[i], got[i], want[i])
		}
	}
}

// C 引擎跑 Go 引擎的同一份案例，每一步的畫面都要相同。
func TestCangjie(t *testing.T) {
	sessiontest.RunCangjie(t, func(t *testing.T, opt sessiontest.CangjieOptions) func(proto.Request) proto.Snapshot {
		flags := btoi(opt.PageSize9)<<3 | btoi(opt.ShiftHalfwidth)<<21 | btoi(opt.AllHalfwidth)<<22 | btoi(opt.Simplified)<<30
		return openProbe(t, sessiontest.Pinyin, fmt.Sprintf("s\t5\t%d,0,%d,%s", flags, opt.Columns, opt.SelectionKeys)).send
	})
}
