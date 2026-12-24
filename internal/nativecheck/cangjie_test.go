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

// 編進 C 引擎的碼表與 Go 的 core/cangjie 相同：每個碼、碼的每個開頭、表外的碼，以及含萬用字元的碼，
// 查到的字與能不能再打都一樣。
func TestCangjieTableMatchesGo(t *testing.T) {
	codes := map[string]bool{"zzzzz": true, "hqiaa": true, "abcdef": true}
	for _, code := range cangjie.Codes() {
		for n := range len(code) {
			codes[code[:n+1]] = true
		}
		codes[code+"x"] = true
	}
	// 最多兩個字根的所有寫法、每個字根組合的頭尾，再加上連續兩個 *。
	letters := "abcdefghijklmnopqrstuvwxyz"
	for _, a := range letters {
		for _, b := range letters {
			for _, form := range []string{"*%c", "%c*", "*%c*", "%c*%c", "*%c%c", "%c%c*", "*%c*%c", "%c*%c*", "%c**%c"} {
				codes[fmt.Sprintf(form, []any{a, b}[:strings.Count(form, "%")]...)] = true
			}
		}
	}
	for _, code := range []string{"*", "**", "h*q*i", "hq*ia", "abac*", "abcde*"} {
		codes[code] = true
	}
	var commands, want []string
	for code := range codes {
		commands = append(commands, "cangjie\t"+code+"\t")
		viable := "0"
		if cangjie.Viable(code) {
			viable = "1"
		}
		found := strings.Join(cangjie.Lookup(code), "")
		if strings.Contains(code, cangjie.Wildcard) {
			chars, hits := cangjie.Match(code)
			for i := range chars {
				found += chars[i] + hits[i]
			}
		}
		want = append(want, viable+"\t"+found)
	}
	got := decodeLines(t, modelFiles(t, t.TempDir()), commands)[1:]
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s C %q，Go %q", commands[i], got[i], want[i])
		}
	}
}

// 由字找碼：碼表裡每個字的碼與順序兩邊相同，表外的字沒有碼。
func TestCangjieCodesMatchGo(t *testing.T) {
	var commands, want []string
	for _, char := range append(cangjie.Chars(), "a", "😀", "我們") {
		commands = append(commands, "cangjie_codes\t"+char+"\t")
		line := ""
		for _, code := range cangjie.CodesOf(char) {
			line += code + " "
		}
		want = append(want, line)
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

func TestCangjieLookupWords(t *testing.T) {
	sessiontest.RunCangjieLookup(t, openProbe(t, sessiontest.CangjieLookupWords, "s\t5\t0,0,0,1234567890").send)
}
