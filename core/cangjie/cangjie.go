// Package cangjie 是鍵盤排列「倉頡三代」的碼表：由倉頡碼或含萬用字元的碼查字、判斷碼能不能再打下去，以及把碼顯示成字根。
//
// 碼表 cj3.tsv 的來源與產生方式見 README.md。
package cangjie

import (
	_ "embed"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// MaxCode 是一個字最多的碼數，也是含萬用字元的碼最多的鍵數。
const MaxCode = 5

// Wildcard 是萬用字元，代表零到多個字根。h*i 找得到 hi、hqi 與 hxyi 的字。
const Wildcard = "*"

//go:embed cj3.tsv
var source string

// rareMark 是碼表裡罕用字那一行的第三欄。
const rareMark = "r"

// entry 是一個碼與它的字，常用的在前。
type entry struct {
	code  string
	chars []string
}

// tables 的 entries 依碼的位元組順序排列，查字與字首都用二分搜尋；rare 是罕用字。
type tables struct {
	entries []entry
	rare    map[string]bool
}

var load = sync.OnceValue(func() tables {
	entries, rare, err := parse(source)
	if err != nil {
		panic(err)
	}
	return tables{entries, rare}
})

func table() []entry { return load().entries }

// parse 讀「碼<Tab>字」，罕用字多一欄 r，# 開頭是註解。碼要是 1 到 MaxCode 個小寫字母並由小到大排列，
// 同一個碼的字連在一起。
func parse(text string) ([]entry, map[string]bool, error) {
	var out []entry
	rare := map[string]bool{}
	last := ""
	for n, line := range strings.Split(text, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		code, char, ok := strings.Cut(line, "\t")
		char, mark, marked := strings.Cut(char, "\t")
		if !ok || !valid(code) || utf8.RuneCountInString(char) != 1 || marked && mark != rareMark {
			return nil, nil, fmt.Errorf("cj3.tsv 第 %d 行：格式不是「碼<Tab>字」：%q", n+1, line)
		}
		if code < last {
			return nil, nil, fmt.Errorf("cj3.tsv 第 %d 行：碼 %q 沒有照順序", n+1, code)
		}
		if code != last {
			out = append(out, entry{code: code})
		}
		e := &out[len(out)-1]
		e.chars = append(e.chars, char)
		last = code
		if marked {
			rare[char] = true
		}
	}
	return out, rare, nil
}

// Rare 回報 char 是不是罕用字（語料裡幾乎沒出現過的漢字，標準見 rare-filter.md）。
func Rare(char string) bool { return load().rare[char] }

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

// Match 回傳符合 pattern（含萬用字元的碼）的字，以及每個字符合的碼。碼短的在前，同一個碼照碼表順序；
// 少用的擴充 A 排在最後，因為碼表只有同碼的常用順序，沒有不同碼之間的。一個字只留第一個符合的碼。
// 只有萬用字元時會是整張碼表，不列。
func Match(pattern string) (chars, codes []string) {
	if strings.Trim(pattern, Wildcard) == "" {
		return nil, nil
	}
	type hit struct {
		char, code string
		rank       int
	}
	var hits []hit
	eachMatch(pattern, func(e entry) bool {
		for _, char := range e.chars {
			rank := len(e.code)
			if r, _ := utf8.DecodeRuneInString(char); unicode.Is(extensionA, r) {
				rank += MaxCode
			}
			hits = append(hits, hit{char, e.code, rank})
		}
		return true
	})
	slices.SortStableFunc(hits, func(a, b hit) int { return a.rank - b.rank })
	seen := map[string]bool{}
	for _, h := range hits {
		if !seen[h.char] {
			seen[h.char] = true
			chars, codes = append(chars, h.char), append(codes, h.code)
		}
	}
	return chars, codes
}

var extensionA = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x3400, Hi: 0x4DBF, Stride: 1}}}

// eachMatch 依碼的順序走過符合 pattern 的碼，visit 回傳 false 時停止。只看開頭與萬用字元前的字根相同的碼。
func eachMatch(pattern string, visit func(entry) bool) {
	prefix, _, _ := strings.Cut(pattern, Wildcard)
	for _, e := range table()[search(prefix):] {
		if !strings.HasPrefix(e.code, prefix) || matches(pattern, e.code) && !visit(e) {
			return
		}
	}
}

func matches(pattern, code string) bool {
	switch {
	case pattern == "":
		return code == ""
	case pattern[:1] == Wildcard:
		return matches(pattern[1:], code) || code != "" && matches(pattern, code[1:])
	}
	return code != "" && code[0] == pattern[0] && matches(pattern[1:], code[1:])
}

// Viable 回報 code 本身有字，或再打下去還可能有字。code 可以含萬用字元，連續兩個跟一個相同，不算能再打。
func Viable(code string) bool {
	if strings.Contains(code, Wildcard) {
		if len(code) > MaxCode || strings.Contains(code, Wildcard+Wildcard) {
			return false
		}
		if len(code) < MaxCode && !strings.HasSuffix(code, Wildcard) {
			code += Wildcard
		}
		found := false
		eachMatch(code, func(entry) bool { found = true; return false })
		return found
	}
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

// Chars 依碼表順序回傳所有的字，不重複，供測試比對兩個引擎的碼表。
func Chars() []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range table() {
		for _, char := range e.chars {
			if !seen[char] {
				seen[char] = true
				out = append(out, char)
			}
		}
	}
	return out
}

// codes 是每個字的所有碼，好打的在前：難字鍵 x 開頭的排最後，再來短的在前，一樣長時照碼的位元組順序。
var codes = sync.OnceValue(func() map[string][]string {
	out := map[string][]string{}
	for _, e := range table() {
		for _, char := range e.chars {
			out[char] = append(out[char], e.code)
		}
	}
	for _, list := range out {
		slices.SortStableFunc(list, func(a, b string) int { return codeRank(a) - codeRank(b) })
	}
	return out
})

func codeRank(code string) int {
	if code[0] == 'x' {
		return len(code) + MaxCode
	}
	return len(code)
}

// CodesOf 回傳 char 的所有碼，好打的在前；碼表沒有這個字時回傳 nil。回傳的切片不可修改。
func CodesOf(char string) []string { return codes()[char] }

// Radicals 把碼換成組字區顯示的字根，hqi 是「竹手戈」，h*i 是「竹＊戈」。
func Radicals(code string) string {
	var b strings.Builder
	for i := range len(code) {
		if code[i:i+1] == Wildcard {
			b.WriteString("＊")
			continue
		}
		b.WriteString(radicals[code[i]-'a'])
	}
	return b.String()
}
