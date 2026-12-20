// Package cangjie 是倉頡三代鍵盤排列（layout.Cangjie）的碼表：字母碼查字、字首檢查與字根顯示。
//
// 碼表 cj3.tsv 由 scripts/cangjie_table.go 從倉頡三代補完計劃（Cangjie3-Plus）的 cj3-30000.txt 產生，
// 涵蓋中日韓統一表意文字基本區、擴充 A 與 z 開頭的符號；同一個碼的字依 0c 詞頻排序。來源與授權見 README.md。
// C 版核心在建置時由同一個檔案產生查表（Makefile 的 cangjie.inc），兩邊查到的字與順序相同。
package cangjie

import (
	_ "embed"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// MaxCode 是一個字最多的字母數。
const MaxCode = 5

//go:embed cj3.tsv
var table string

var (
	once  sync.Once
	codes []string            // 排序好的碼
	chars map[string][]string // 碼 → 依序的字
)

func load() {
	chars = map[string][]string{}
	for line := range strings.Lines(table) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || line[0] == '#' {
			continue
		}
		code, list, ok := strings.Cut(line, "\t")
		if !ok || !Valid(code) || list == "" {
			panic("cangjie: 碼表格式錯誤：" + line)
		}
		for list != "" {
			_, n := utf8.DecodeRuneInString(list)
			chars[code] = append(chars[code], list[:n])
			list = list[n:]
		}
		codes = append(codes, code)
	}
	if !sort.StringsAreSorted(codes) {
		panic("cangjie: 碼表沒有排序")
	}
}

// Valid 回報 code 是不是 1 到 MaxCode 個小寫字母（不查碼表）。
func Valid(code string) bool {
	if code == "" || len(code) > MaxCode {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < 'a' || code[i] > 'z' {
			return false
		}
	}
	return true
}

// Lookup 回傳碼 code 的字，常用的在前；沒有這個碼時回傳 nil。回傳的切片不可修改。
func Lookup(code string) []string {
	once.Do(load)
	return chars[code]
}

// Codes 依位元組順序回傳所有的碼（測試與 C 引擎對照用）。回傳的切片不可修改。
func Codes() []string {
	once.Do(load)
	return codes
}

// HasPrefix 回報是否有字的碼以 prefix 開頭（prefix 本身是完整的碼也算）。
func HasPrefix(prefix string) bool {
	if !Valid(prefix) {
		return false
	}
	once.Do(load)
	i := sort.SearchStrings(codes, prefix)
	return i < len(codes) && strings.HasPrefix(codes[i], prefix)
}

// Wildcard 是萬用字元：代表零到多個字根（同 OpenVanilla 表格輸入法的 *）。
const Wildcard = '*'

// IsPattern 回報 pattern 是不是 1 到 MaxCode 個小寫字母或萬用字元，且至少有一個萬用字元。
func IsPattern(pattern string) bool {
	if pattern == "" || len(pattern) > MaxCode || !strings.ContainsRune(pattern, Wildcard) {
		return false
	}
	for i := 0; i < len(pattern); i++ {
		if c := pattern[i]; c != Wildcard && (c < 'a' || c > 'z') {
			return false
		}
	}
	return true
}

// match 回報碼 code 是否符合 pattern（* 代表零到多個字母）。
func match(pattern, code string) bool {
	if pattern == "" {
		return code == ""
	}
	if pattern[0] == Wildcard {
		for i := 0; i <= len(code); i++ {
			if match(pattern[1:], code[i:]) {
				return true
			}
		}
		return false
	}
	return code != "" && code[0] == pattern[0] && match(pattern[1:], code[1:])
}

// byLength 是依（碼長、碼）排序的碼：萬用字元查詢與反查都照這個順序，短碼的字在前。
var byLength = sync.OnceValue(func() []string {
	once.Do(load)
	sorted := slices.Clone(codes)
	slices.SortStableFunc(sorted, func(a, b string) int { return len(a) - len(b) })
	return sorted
})

// Match 回傳符合 pattern 的字：短碼的字在前，同一碼照碼表順序，重複的字只留第一個；
// 少用的擴充 A（U+3400–U+4DBF）排在所有其他字之後（碼表只有同碼內的詞頻，沒有跨碼的）。
// pattern 不是 IsPattern 或只有萬用字元（會列出整張碼表）時回傳 nil。
// shortcut: 每次掃整張碼表（約三萬碼），打一個字根約 1ms；慢了再依萬用字元前的字首縮小範圍。
func Match(pattern string) []string {
	if !IsPattern(pattern) || strings.Trim(pattern, string(Wildcard)) == "" {
		return nil
	}
	var out, rare []string
	seen := map[string]bool{}
	for _, code := range byLength() {
		if !match(pattern, code) {
			continue
		}
		for _, ch := range chars[code] {
			if seen[ch] {
				continue
			}
			seen[ch] = true
			if r, _ := utf8.DecodeRuneInString(ch); r >= 0x3400 && r <= 0x4DBF {
				rare = append(rare, ch)
			} else {
				out = append(out, ch)
			}
		}
	}
	return append(out, rare...)
}

// Viable 回報 pattern 再打下去還可能有字：有碼符合 pattern 後面接任意字根。pattern 可以不含萬用字元。
func Viable(pattern string) bool {
	if !strings.ContainsRune(pattern, Wildcard) {
		return HasPrefix(pattern)
	}
	if !IsPattern(pattern) {
		return false
	}
	return slices.ContainsFunc(byLength(), func(code string) bool { return match(pattern+string(Wildcard), code) })
}

// CodeOf 回傳字 ch 最短的碼（同長時依位元組順序第一個），碼表裡沒有這個字時回傳空字串。
func CodeOf(ch string) string {
	for _, code := range byLength() {
		if slices.Contains(chars[code], ch) {
			return code
		}
	}
	return ""
}

// radicals 是 a–z 在倉頡三代的字根名稱（x 是難、z 是重／符號）。
var radicals = [26]string{"日", "月", "金", "木", "水", "火", "土", "竹", "戈", "十", "大", "中", "一", "弓", "人", "心", "手", "口", "尸", "廿", "山", "女", "田", "難", "卜", "重"}

// Radicals 把碼換成組字區顯示的字根（hqi 是「竹手戈」，萬用字元是「＊」）；其他字元原樣保留。
func Radicals(code string) string {
	var b strings.Builder
	for i := 0; i < len(code); i++ {
		if c := code[i]; c >= 'a' && c <= 'z' {
			b.WriteString(radicals[c-'a'])
		} else if c == Wildcard {
			b.WriteString("＊")
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
