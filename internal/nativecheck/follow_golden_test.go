//go:build nativecheck || nativegolden

package nativecheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/lm"
	"github.com/0c-biggo/0c-ime/core/vocab"
)

// C 引擎的聯想查詢比對固定答案，不連入 Go 引擎，CI 沒有資料包也會跑。詞表與案例同 core/follow 的測試。
func TestFollowFixed(t *testing.T) {
	sys := lm.NewMem()
	for w, p := range map[string]float64{
		"輸": .001, "入": .002, "法": .002, "輸入": .01, "輸入法": .02, "輸入法則": .001, "輸出": .004,
		"我": .003, "們": .001, "我們": .02, "今天": .01, "天": .002, "的": .05, "台": .001, "台A": .05,
		"甲乙丙丁戊己庚辛壬": .01, "甲乙丙丁戊己庚辛癸": .001, lm.BOS: .001, "子": .001, "丑": 1e-7, "子丑": 1e-7, "子寅": .005,
		// 兩個詞搶同一個開頭：最大的那個一個不到一半、一個剛過一半。
		"乙": 1e-6, "乙丙": .002, "乙丁": .009, "乙戊": .01, "己": 1e-6, "己丙": .012, "己丁": .009, "己戊": .002,
	} {
		sys.SetUni(w, p)
	}
	sys.SetBi("我們", "今天", .8)
	sys.SetBi("今天", "的", .2)
	sys.SetBi(lm.BOS, "輸出", .9)
	sys.SetBi(lm.BOS, "甲乙丙丁戊己庚辛癸", .9)
	dir, _ := engineTestPack(t, nil, sys)

	// 詞彙裡的詞，詞頻至少是同字數詞的下限：子丑的詞頻本來遠低於子寅。
	v := vocab.New()
	if _, err := v.Add([]vocab.Entry{{Text: "子丑", Readings: []string{"ㄗˇ ㄔㄡˇ"}}}, vocab.SourceManual, 31); err != nil {
		t.Fatal(err)
	}
	var saved bytes.Buffer
	if err := v.Save(&saved); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "vocab.json")
	if err := os.WriteFile(file, saved.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	cases := []struct{ text, start, want string }{
		{"輸入", "0", "法"}, {"我們", "0", "今天"}, {"我們今", "0", "天"}, {"今天", "0", ""}, {"的", "0", ""},
		{"輸", "1", "出"}, {"輸", "0", "入法"}, {"我們，輸", "0", "出"}, {"我們，", "0", ""}, {"輸入a", "0", ""},
		{"台", "0", ""}, {"", "1", ""}, {"我我我我我我我輸入", "1", "法"},
		{"甲乙丙丁戊己庚辛", "0", "壬"}, {"甲乙丙丁戊己庚辛壬", "0", ""}, {"甲乙丙丁戊己庚辛", "1", "癸"},
		{"子甲乙丙丁戊己庚辛", "1", "壬"}, {"子", "0", "寅"}, {"乙", "0", ""}, {"己", "0", "丙"},
		{"龘輸入", "0", "法"}, // 詞表沒有的字仍算一段
	}
	var commands, want []string
	for _, c := range cases {
		commands, want = append(commands, "follow\t"+c.text+"\t"+c.start), append(want, c.want)
	}
	commands, want = append(commands, "custom\t"+file+"\t", "follow\t子\t0"), append(want, "0", "丑")
	// 我的詞彙補完。兩個字的詞只有一個字可比對，不走這條規則。
	long := strings.Repeat("長", vocab.MaxWordRunes)
	words := vocab.New()
	var entries []vocab.Entry
	for _, w := range []string{"王小明", "王小華", "大王小明", "李大同", "李大同學", "子丑", long} {
		entries = append(entries, vocab.Entry{Text: w, Readings: []string{strings.TrimSpace(strings.Repeat("ㄗˇ ", len([]rune(w))))}})
	}
	if _, err := words.Add(entries, vocab.SourceManual, 31); err != nil {
		t.Fatal(err)
	}
	saved.Reset()
	if err := words.Save(&saved); err != nil {
		t.Fatal(err)
	}
	completions := filepath.Join(t.TempDir(), "vocab.json")
	if err := os.WriteFile(completions, saved.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	commands, want = append(commands, "custom\t"+completions+"\t"), append(want, "0")
	complete := func(text, expected string) {
		commands, want = append(commands, "complete\t"+text+"\t"), append(want, expected)
	}
	used := func(hour int, word string) {
		commands, want = append(commands, "T\t"+strconv.Itoa(hour*3600)+"\t", "F\t我\t"+word), append(want, "0", "0")
	}
	complete("子", "0,")     // 只有一個字
	complete("王", "0,")     // 只有一個字可比對
	complete("我大王", "1,小明") // 只有一個詞符合，沒用過也提示
	complete("王小", "1,")    // 接法不同、都沒用過
	complete("大王小", "1,")   // 較短的後綴也算符合
	complete("王，小明", "0,")  // 標點切開
	complete("王小a", "0,")   // 尾端不是漢字
	complete("王小明", "0,")   // 已經打完
	complete("李大", "1,")    // 「同」與「同學」不同
	complete("李大同", "1,學")  // 打完的詞不算，較長的詞仍可補
	complete(long[:len("長長")], "1,"+long[len("長長"):])
	used(1, "王小華")
	complete("王小", "1,華")
	used(2, "王小明")
	complete("王小", "1,明")
	used(2, "王小華") // 同一小時分不出先後
	complete("王小", "1,")
	used(3, "李大同學")
	complete("李大", "1,同學")

	// 常接著打別的字，提示換成常打的那個，系統沒有這組配對也一樣。
	for range 30 {
		commands, want = append(commands, "F\t我們\t天"), append(want, "0")
	}
	commands, want = append(commands, "follow\t我們\t0"), append(want, "天")
	// 系統沒有的配對，學過幾次就成為提示。
	commands, want = append(commands, "follow\t丑\t0"), append(want, "")
	for range 30 {
		commands, want = append(commands, "F\t丑\t天"), append(want, "0")
	}
	commands, want = append(commands, "follow\t丑\t0"), append(want, "天")
	// 倉頡接連送出的紀錄同樣成為提示。
	for range 30 {
		commands, want = append(commands, "send\t子丑\t天"), append(want, "0")
	}
	commands, want = append(commands, "follow\t子丑\t0"), append(want, "天")
	got := decodeLines(t, []string{"--data", dir}, commands)[1:]
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%q：%q，應為 %q", commands[i], got[i], want[i])
		}
	}
}
