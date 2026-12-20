//go:build (nativecheck || nativegolden) && (linux || darwin || windows)

package nativecheck

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/internal/cangjietest"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
)

// 倉頡三代在 C 引擎（macOS、Linux 的 0c-server）跑 Go 引擎產生的同一份情境（internal/cangjietest），
// 每一步的送出文字、組字區、游標、候選、響鈴與提示都要相同。
func TestCangjieScenarios(t *testing.T) {
	cases, err := cangjietest.Cases()
	if err != nil || len(cases) == 0 {
		t.Fatalf("sessions.json：%v", err)
	}
	_, sys, words := sessiontest.GoldenSession()
	data, _ := engineTestPack(t, words, sys)
	steps := 0
	for _, c := range cases {
		setup := fmt.Sprintf("s\t5\t%d,0,%d,%s", c.Setup.Flags, c.Setup.Columns, c.Setup.Keys)
		p := openDataProbe(t, data, setup)
		for i, step := range c.Steps {
			got, _ := json.Marshal(cangjietest.ViewOf(p.send(step.Req)))
			want, _ := json.Marshal(step.Want)
			if string(got) != string(want) {
				t.Fatalf("%s 第 %d 步 %+v：\nC  %s\nGo %s", c.Name, i+1, step.Req, got, want)
			}
			steps++
		}
	}
	t.Logf("%d 個情境、%d 步與 Go 引擎相同", len(cases), steps)
}

// C 引擎編進去的碼表（Makefile 從 core/cangjie/cj3.tsv 產生 cangjie.inc）與 Go 的 core/cangjie 逐碼相同，
// 不在表裡的碼查不到，前綴判斷也相同。
func TestCangjieTableMatchesGo(t *testing.T) {
	_, sys, words := sessiontest.GoldenSession()
	data, _ := engineTestPack(t, words, sys)
	p := openDataProbe(t, data, "s\t5\t0")
	check := func(code string) {
		t.Helper()
		got := p.query("cangjie\t" + code + "\t")
		prefix := "0"
		if cangjie.HasPrefix(code) {
			prefix = "1"
		}
		if want := strings.Join(cangjie.Lookup(code), "") + "\t" + prefix; got != want {
			t.Fatalf("%q：C %q，Go %q", code, got, want)
		}
	}
	codes := cangjie.Codes()
	if len(codes) < 30000 {
		t.Fatalf("只有 %d 個碼", len(codes))
	}
	prefixes := map[string]bool{}
	for _, code := range codes {
		check(code)
		for n := 1; n < len(code); n++ {
			prefixes[code[:n]] = true
		}
		for _, k := range "az" {
			prefixes[code+string(k)] = true // 第六碼與表外的碼
		}
	}
	for code := range prefixes {
		check(code)
	}
	for _, code := range []string{"A", "a1", "", "abcdefg", "日"} {
		check(code)
	}
	t.Logf("%d 個碼、%d 個前綴與表外的碼相同", len(codes), len(prefixes))
}
