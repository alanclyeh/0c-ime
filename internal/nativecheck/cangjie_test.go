//go:build nativecheck || nativegolden

package nativecheck

import (
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/cangjie"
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
