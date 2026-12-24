//go:build nativecheck && !nativegolden

package nativecheck

import (
	"bytes"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/follow"
	"github.com/0c-biggo/0c-ime/core/lexicon"
	"github.com/0c-biggo/0c-ime/core/personal"
	"github.com/0c-biggo/0c-ime/core/vocab"
	"github.com/0c-biggo/0c-ime/internal/datapack"
)

func compareFollow(t *testing.T, args []string, m *personal.Model, texts []string, learned ...[2]string) (shown int) {
	t.Helper()
	var commands, want []string
	for _, pair := range learned {
		m.LearnFollow(pair[0], pair[1])
		commands, want = append(commands, "F\t"+pair[0]+"\t"+pair[1]), append(want, "0")
		// 倉頡接連送出的另外一份紀錄，有些配對與上面重複。
		m.LearnSend(pair[0], pair[1], "")
		m.LearnSend(pair[0], "好", "")
		commands, want = append(commands, "send\t"+pair[0]+"\t"+pair[1], "send\t"+pair[0]+"\t好"), append(want, "0", "0")
	}
	prob, pairs := m.Follow()
	predict := func(text string, start bool) string {
		return follow.Predict(m.LM.(follow.Words), prob, pairs, text, start)
	}
	for _, text := range texts {
		for _, start := range []bool{false, true} {
			commands = append(commands, "follow\t"+text+"\t"+string('0'+rune(btoi(start))))
			want = append(want, predict(text, start))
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
		// 系統沒有的配對也要成為候選。
		learned = append(learned, [2]string{"今天", "氣"}, [2]string{"他", "們"}, [2]string{"的", "龘"}, [2]string{"氣", "輸入"})
	}
	compareFollow(t, modelFiles(t, t.TempDir()), personal.NewModel(lex, sys), texts, learned...)
}

// 我的詞彙補完：兩個引擎對同一份詞彙與使用紀錄的回答相同。
func TestFollowComplete(t *testing.T) {
	lex, sys := testModel(t)
	m := personal.NewModel(lex, sys)
	words := vocab.New()
	var entries []vocab.Entry
	var texts []string
	lex.EachSurface(func(w string, _ []lexicon.Entry) {
		for _, word := range []string{w + "天氣", "今天" + w} {
			n := len([]rune(word))
			entries = append(entries, vocab.Entry{Text: word, Readings: []string{strings.TrimSpace(strings.Repeat("ㄗˇ ", n))}})
			r := []rune(word)
			for i := range r {
				texts = append(texts, string(r[:i+1]), "我"+string(r[:i+1]), "，"+string(r[:i+1]))
			}
		}
	})
	entries = entries[:min(len(entries), vocab.MaxBatchItems)]
	if _, err := words.Add(entries, vocab.SourceManual, 31); err != nil {
		t.Fatal(err)
	}
	m.Vocab = words
	var saved bytes.Buffer
	if err := words.Save(&saved); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "vocab.json")
	if err := os.WriteFile(file, saved.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	commands, want := []string{"custom\t" + file + "\t"}, []string{"0"}
	for i, e := range entries {
		if i%3 != 0 {
			continue
		}
		hour := int64(1+i%5) * 3600
		m.AdvanceTime(hour)
		m.LearnFollow("我", e.Text)
		commands = append(commands, "T\t"+strconv.FormatInt(hour, 10)+"\t", "F\t我\t"+e.Text)
		want = append(want, "0", "0")
	}
	shown := 0
	for _, text := range texts {
		rest, matched := follow.Complete(words.EachHan, m.LastUsed, text)
		commands, want = append(commands, "complete\t"+text+"\t"), append(want, strconv.Itoa(btoi(matched))+","+rest)
		if rest != "" {
			shown++
		}
	}
	got := decodeLines(t, modelFiles(t, t.TempDir()), commands)[1:]
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%q C %q，Go %q", commands[i], got[i], want[i])
		}
	}
	if shown == 0 {
		t.Fatal("沒有任何提示，測不出東西")
	}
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

// 倉頡配對經過衰減、移除、不再學、復原與清理，兩個引擎寫出的個人資料相同。
func TestCangjiePairsSaved(t *testing.T) {
	lex, sys := testModel(t)
	m := personal.NewModel(lex, sys)
	var commands []string
	var want []map[string]float64 // 每個 w 指令當下 Go 的配對
	do := func(command string) { commands = append(commands, command) }
	send := func(left, w string) {
		m.LearnSend(left, w, "")
		do("send\t" + left + "\t" + w)
	}
	advance := func(hours int64) {
		m.AdvanceTime(hours * 3600)
		do("T\t" + strconv.FormatInt(hours*3600, 10) + "\t")
	}
	save := func() {
		want = append(want, maps.Clone(m.Store.CangjiePairs))
		do("w\t\t")
	}
	undoable := func(command string, f func()) *personal.Undo {
		do(command)
		return m.Undoable(f)
	}
	restore := func(u *personal.Undo) {
		if !m.Restore(u) {
			t.Fatal("Go 沒有復原")
		}
		do("Z\t1\t")
	}

	advance(1000)
	send("舊", "的") // 到清理時衰減到門檻以下
	advance(3000)
	for _, p := range [][2]string{{"好", "中"}, {"好", "中"}, {"中", "好"}, {"好中", "文"}, {"很好", "中"}, {"中", "輸入"}, {"天", "氣"}} {
		send(p[0], p[1])
	}
	advance(3100)
	save()

	// 左右接起來含這個詞的配對也刪。
	u := undoable("X+\t好中\t0", func() { m.Unlearn("好中") })
	save()
	restore(u)
	save()
	u = undoable("X+\t好中\t1", func() { m.Forget("好中") })
	save()
	send("好", "中") // 忘記過的詞分兩次打出也不再記
	save()
	restore(u)
	u = undoable("send+\t天\t氣", func() { m.LearnSend("天", "氣", "") })
	advance(3200)
	restore(u)
	u = undoable("send+\t新\t詞", func() { m.LearnSend("新", "詞", "") })
	advance(3300)
	restore(u)
	save()
	m.Forget("輸入")
	do("X\t輸入\t1")
	save()
	// 沒超過上限時只清掉衰減到門檻以下的。
	m.Prune()
	do("p\t\t0")
	save()
	if m.Store.CangjiePairs["舊\t的"] != 0 {
		t.Fatal("Go 沒有清掉久未使用的配對")
	}

	// 超過 20,000 組：淘汰最弱的，同分依鍵排序。
	for i := range 20010 {
		send("甲", string(rune(0x5000+i)))
		if i%1000 == 0 {
			send("甲", string(rune(0x5000+i)))
		}
	}
	m.Prune()
	do("p\t\t0")
	save()
	if n := len(m.Store.CangjiePairs); n != 20000 {
		t.Fatalf("Go 清理後剩 %d 組", n)
	}

	got := decodeLines(t, modelFiles(t, t.TempDir()), commands)[1:]
	n := 0
	for i, command := range commands {
		if command != "w\t\t" {
			continue
		}
		saved, err := personal.LoadStore(strings.NewReader(got[i]))
		if err != nil {
			t.Fatal(err)
		}
		near := func(a, b float64) bool { return math.Abs(a-b) <= 1e-12 }
		if !maps.EqualFunc(saved.CangjiePairs, want[n], near) || len(saved.Bi) != 0 {
			for k, v := range want[n] {
				if !near(saved.CangjiePairs[k], v) {
					t.Errorf("%q：C %v，Go %v", k, saved.CangjiePairs[k], v)
					break
				}
			}
			t.Fatalf("第 %d 次存檔不同：C %d 組，Go %d 組", n+1, len(saved.CangjiePairs), len(want[n]))
		}
		n++
	}
}
