// Package cangjie 是鍵盤排列「倉頡三代」的碼表：由倉頡碼查字、判斷碼能不能再打下去，以及把碼顯示成字根。
//
// 碼表 cj3.tsv 的來源與產生方式見 README.md。
package cangjie

import (
	_ "embed"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// MaxCode 是一個字最多的碼數。
const MaxCode = 5

//go:embed cj3.tsv
var source string

// entry 是一個碼與它的字，常用的在前。
type entry struct {
	code  string
	chars []string
}

// table 依碼的位元組順序排列，查字與字首都用二分搜尋。
var table = sync.OnceValue(func() []entry {
	t, err := parse(source)
	if err != nil {
		panic(err)
	}
	return t
})

// parse 讀「碼<Tab>字」，# 開頭是註解。碼要是 1 到 MaxCode 個小寫字母並由小到大排列，同一個碼的字連在一起。
func parse(text string) ([]entry, error) {
	var out []entry
	last := ""
	for n, line := range strings.Split(text, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		code, char, ok := strings.Cut(line, "\t")
		if !ok || !valid(code) || utf8.RuneCountInString(char) != 1 {
			return nil, fmt.Errorf("cj3.tsv 第 %d 行：格式不是「碼<Tab>字」：%q", n+1, line)
		}
		if code < last {
			return nil, fmt.Errorf("cj3.tsv 第 %d 行：碼 %q 沒有照順序", n+1, code)
		}
		if code != last {
			out = append(out, entry{code: code})
		}
		e := &out[len(out)-1]
		e.chars = append(e.chars, char)
		last = code
	}
	return out, nil
}

func valid(code string) bool {
	if code == "" || len(code) > MaxCode {
		return false
	}
	for i := range len(code) {
		if code[i] < 'a' || code[i] > 'z' {
			return false
		}
	}
	return true
}

func search(code string) int {
	t := table()
	return sort.Search(len(t), func(i int) bool { return t[i].code >= code })
}

// Lookup 回傳碼 code 的字，常用的在前；沒有這個碼時回傳 nil。回傳的切片不可修改。
func Lookup(code string) []string {
	if i := search(code); i < len(table()) && table()[i].code == code {
		return table()[i].chars
	}
	return nil
}

// Viable 回報 code 本身有字，或再打下去還可能有字。
func Viable(code string) bool {
	i := search(code)
	return valid(code) && i < len(table()) && strings.HasPrefix(table()[i].code, code)
}

// Codes 依位元組順序回傳所有的碼，供測試比對兩個引擎的碼表。
func Codes() []string {
	out := make([]string, len(table()))
	for i, e := range table() {
		out[i] = e.code
	}
	return out
}

// radicals 是 a 到 z 的字根。x 是難字鍵，z 是重複字與符號的開頭。
var radicals = strings.Split("日月金木水火土竹戈十大中一弓人心手口尸廿山女田難卜重", "")

// Radicals 把碼換成組字區顯示的字根，hqi 是「竹手戈」。
func Radicals(code string) string {
	var b strings.Builder
	for i := range len(code) {
		b.WriteString(radicals[code[i]-'a'])
	}
	return b.String()
}
