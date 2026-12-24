package cangjie

import (
	"slices"
	"strings"
	"testing"
)

func TestLookup(t *testing.T) {
	for code, want := range map[string]string{
		"a": "日", "oh": "入", "onf": "你", "hqi": "我", "hapi": "的", "yrcru": "說",
	} {
		if got := Lookup(code); len(got) == 0 || got[0] != want {
			t.Errorf("Lookup(%q) = %v，第一個字應為 %s", code, got, want)
		}
	}
	for _, code := range []string{"", "qqqqq", "HQI", "hqi ", "hqiaaa", "日"} {
		if got := Lookup(code); got != nil {
			t.Errorf("Lookup(%q) = %v，應該沒有字", code, got)
		}
	}
}

// 「面」的第三代碼是 mwyl，第五代是 mwsl。查得到 mwsl 表示拿錯了碼表。
func TestThirdGenerationCodes(t *testing.T) {
	if !slices.Contains(Lookup("mwyl"), "面") || slices.Contains(Lookup("mwsl"), "面") {
		t.Errorf("mwyl = %v、mwsl = %v", Lookup("mwyl"), Lookup("mwsl"))
	}
}

// 同一個碼的字依字頻排列，不是上游的順序。
func TestCommonCharacterFirst(t *testing.T) {
	for code, want := range map[string][]string{"a": {"日", "曰"}, "hqi": {"我", "牫"}} {
		if got := Lookup(code); !slices.Equal(got, want) {
			t.Errorf("Lookup(%q) = %v，應為 %v", code, got, want)
		}
	}
}

func TestViable(t *testing.T) {
	for code, want := range map[string]bool{
		"h": true, "hq": true, "hqi": true, "yrcr": true,
		"": false, "onfz": false, "hqiaaa": false, "H": false, "1": false,
	} {
		if got := Viable(code); got != want {
			t.Errorf("Viable(%q) = %v", code, got)
		}
	}
}

func TestTableIsComplete(t *testing.T) {
	total := 0
	for _, e := range table() {
		total += len(e.chars)
		for i, ch := range e.chars {
			if slices.Contains(e.chars[:i], ch) {
				t.Errorf("碼 %s 的 %s 重複", e.code, ch)
			}
		}
	}
	if len(table()) != 30364 || total != 33675 {
		t.Errorf("碼表有 %d 個碼、%d 筆字，應為 30364、33675", len(table()), total)
	}
}

func TestParseRejectsBadLines(t *testing.T) {
	for _, text := range []string{"a", "a\t", "a\t日曰", "A\t日", "abcdef\t日", "a\t日\t", "a\t日\tx", "a\t日\tr\t", "b\t月\na\t日"} {
		if _, _, err := parse(text); err == nil {
			t.Errorf("parse(%q) 應回報錯誤", text)
		}
	}
}

// 語料裡常見的字、人名與地名用字不算罕用，Big5 沒有的也一樣；標點、符號與假名也不算。
func TestRare(t *testing.T) {
	for _, char := range []string{"牫", "㴇", "訫"} {
		if !Rare(char) {
			t.Errorf("%s 應是罕用字", char)
		}
	}
	for _, char := range []string{"我", "堃", "喆", "瑄", "珉", "峯", "邨", "鱲", "，", "ぁ", "ㄅ"} {
		if Rare(char) {
			t.Errorf("%s 不該是罕用字", char)
		}
	}
}

func TestRadicals(t *testing.T) {
	if len(radicals) != 26 {
		t.Fatalf("字根有 %d 個", len(radicals))
	}
	if got := Radicals("hqi"); got != "竹手戈" {
		t.Errorf("Radicals(hqi) = %q", got)
	}
}

func TestMatch(t *testing.T) {
	for _, pattern := range []string{"h*i", "*qi", "hq*", "h*q*i", "hqi*", "*hqi"} {
		chars, codes := Match(pattern)
		i := slices.Index(chars, "我")
		if i < 0 || codes[i] != "hqi" {
			t.Errorf("Match(%q) 應找到 hqi 的「我」", pattern)
		}
		for i := range chars {
			if !slices.Contains(Lookup(codes[i]), chars[i]) || !matches(pattern, codes[i]) {
				t.Fatalf("Match(%q)：%s 的碼 %s 不符", pattern, chars[i], codes[i])
			}
			if slices.Contains(chars[:i], chars[i]) {
				t.Fatalf("Match(%q)：%s 重複", pattern, chars[i])
			}
		}
	}
	for _, pattern := range []string{"*", "", "xxx*z"} {
		if chars, _ := Match(pattern); chars != nil {
			t.Errorf("Match(%q) 有 %d 個字", pattern, len(chars))
		}
	}
}

// 氐有 hpm 與 hvpi 兩個碼，列出的是符合的那一個，兩個都符合時列短的。
func TestMatchGivesTheMatchingCode(t *testing.T) {
	for pattern, want := range map[string]string{"hp*": "hpm", "hv*": "hvpi", "h*": "hpm"} {
		chars, codes := Match(pattern)
		if i := slices.Index(chars, "氐"); i < 0 || codes[i] != want {
			t.Errorf("Match(%q)：氐應為 %s", pattern, want)
		}
	}
}

// 碼短的在前，擴充 A 在最後。
func TestMatchOrder(t *testing.T) {
	chars, codes := Match("h*i")
	rare := false
	for i := range chars {
		r := []rune(chars[i])[0]
		ext := r >= 0x3400 && r <= 0x4DBF
		if rare && !ext {
			t.Fatalf("擴充 A 之後還有 %s", chars[i])
		}
		if i > 0 && rare == ext && len(codes[i]) < len(codes[i-1]) {
			t.Fatalf("%s 的碼 %s 比前一個短", chars[i], codes[i])
		}
		rare = ext
	}
	if !rare {
		t.Fatal("這個例子應含擴充 A")
	}
}

func TestViableWithWildcard(t *testing.T) {
	for code, want := range map[string]bool{
		"*": true, "h*": true, "*q": true, "h*i": true, "hq*i": true, "abac*": true,
		"**": false, "h**": false, "h*i**": false, "*zzzz": false, "hqi*aa": false,
	} {
		if got := Viable(code); got != want {
			t.Errorf("Viable(%q) = %v", code, got)
		}
	}
	if got := Radicals("h*i"); got != "竹＊戈" {
		t.Errorf("Radicals(h*i) = %q", got)
	}
}

func BenchmarkMatch(b *testing.B) {
	for _, pattern := range []string{"h*i", "*i"} {
		b.Run(pattern, func(b *testing.B) {
			for b.Loop() {
				Match(pattern)
			}
		})
	}
}

// 由字找到的每個碼打回去都有那個字，難字鍵 x 開頭的排最後，其餘短的在前。
func TestCodesOf(t *testing.T) {
	total := 0
	for _, char := range Chars() {
		list := CodesOf(char)
		total += len(list)
		for i, code := range list {
			if !slices.Contains(Lookup(code), char) {
				t.Errorf("%s 的碼 %s 查不到它", char, code)
			}
			if i > 0 && list[i-1][0] == 'x' && code[0] != 'x' {
				t.Errorf("%s：%v 的 x 開頭沒有排最後", char, list)
			}
		}
	}
	rows := 0
	for _, code := range Codes() {
		rows += len(Lookup(code))
	}
	if total != rows {
		t.Errorf("由字找到 %d 個碼，碼表有 %d 筆", total, rows)
	}
	for char, want := range map[string]string{
		"我": "hqi", "的": "hapi hapm", "鬼": "hi xhi", "於": "ysoy ysoim", "枦": "dhs dis dms xdhs xdms", "a": "",
	} {
		if got := strings.Join(CodesOf(char), " "); got != want {
			t.Errorf("%s：%s，應為 %s", char, got, want)
		}
	}
}
