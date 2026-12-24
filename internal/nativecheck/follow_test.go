//go:build nativecheck && !nativegolden

package nativecheck

import (
	"os"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/follow"
	"github.com/0c-biggo/0c-ime/core/lexicon"
	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/internal/datapack"
)

func compareFollow(t *testing.T, args []string, m *personal.Model, texts []string, learned ...[2]string) (shown int) {
	t.Helper()
	var commands, want []string
	for _, pair := range learned {
		m.LearnFollow(pair[0], pair[1])
		commands, want = append(commands, "F\t"+pair[0]+"\t"+pair[1]), append(want, "0")
	}
	for _, text := range texts {
		for _, start := range []bool{false, true} {
			commands = append(commands, "follow\t"+text+"\t"+string('0'+rune(btoi(start))))
			want = append(want, follow.Predict(m.LM.(follow.Words), m.Prob, text, start))
		}
	}
	got := decodeLines(t, args, commands)[1:]
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%q C %q，Go %q", commands[i], got[i], want[i])
		}
		if want[i] != "" && want[i] != "0" {
			shown++
		}
	}
	return shown
}

func TestFollow(t *testing.T) {
	lex, sys := testModel(t)
	var texts []string
	lex.EachSurface(func(w string, _ []lexicon.Entry) {
		r := []rune(w)
		for n := range r {
			texts = append(texts, string(r[:n+1]), "今天"+string(r[:n+1]), "，"+string(r[:n+1]))
		}
	})
	texts = append(texts, "", "a", "，", "今天a", "今天天氣今天天氣今天", "𠀀", "今天𠀀")
	if compareFollow(t, modelFiles(t, t.TempDir()), personal.NewModel(lex, sys), texts) == 0 {
		t.Fatal("沒有任何提示，測不出東西")
	}
	// 個人學到的配對兩邊算法相同。
	var learned [][2]string
	for range 20 {
		learned = append(learned, [2]string{"今天", "氣"}, [2]string{"他", "們"})
	}
	compareFollow(t, modelFiles(t, t.TempDir()), personal.NewModel(lex, sys), texts, learned...)
}

// 用完整資料包走過 repo 的說明文字，每個字之後兩個引擎的提示都相同。
func TestFollowPack(t *testing.T) {
	dir := os.Getenv("ZC_NATIVE_DATA")
	if dir == "" {
		t.Skip("未指定完整資料包")
	}
	pack, err := datapack.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, line := range strings.Split(string(b), "\n") {
		r := []rune(strings.ReplaceAll(line, "\t", " "))
		for i := range r {
			if i%3 == 0 {
				texts = append(texts, string(r[max(0, i-12):i+1]))
			}
		}
	}
	if compareFollow(t, []string{"--data", dir}, personal.NewModel(pack.Lex, pack.LM), texts) == 0 {
		t.Fatal("沒有任何提示，測不出東西")
	}
}
