package cangjie

import (
	"slices"
	"strings"
	"testing"
)

func TestLookupCommonCharacters(t *testing.T) {
	// 倉頡三代常用字的碼（與第五代相同的字照舊；三代與五代不同的字見下一個測試）。
	for code, want := range map[string]string{
		"onf":  "你",
		"hqi":  "我",
		"hapi": "的",
		"a":    "日",
		"oh":   "入",
	} {
		got := Lookup(code)
		if want == "" {
			continue
		}
		if len(got) == 0 || got[0] != want {
			t.Errorf("Lookup(%q) = %v，第一個要是 %q", code, got, want)
		}
	}
}

func TestOrderPrefersCommonCharacter(t *testing.T) {
	// 同碼的字依詞頻排序：日比曰常用，昌比昍常用。
	for code, first := range map[string]string{"a": "日", "aa": "昌"} {
		if got := Lookup(code); len(got) < 2 || got[0] != first {
			t.Errorf("Lookup(%q) = %v，第一個要是 %q", code, got, first)
		}
	}
}

func TestPrefix(t *testing.T) {
	for _, c := range []struct {
		prefix string
		want   bool
	}{{"o", true}, {"on", true}, {"onf", true}, {"hap", true}, {"", false}, {"abcdef", false}, {"A", false}, {"zzzzz", false}} {
		if got := HasPrefix(c.prefix); got != c.want {
			t.Errorf("HasPrefix(%q) = %v，要 %v", c.prefix, got, c.want)
		}
	}
	if Lookup("hap") != nil && slices.Contains(Lookup("hap"), "的") {
		t.Error("hap 不是「的」的完整碼")
	}
}

func TestEveryCodeIsValidAndUnique(t *testing.T) {
	once.Do(load)
	seen := map[string]bool{}
	total := 0
	for _, code := range codes {
		if !Valid(code) || seen[code] {
			t.Fatalf("碼 %q 重複或不合法", code)
		}
		seen[code] = true
		list := chars[code]
		total += len(list)
		for i, c := range list {
			if slices.Contains(list[:i], c) {
				t.Fatalf("碼 %q 的字 %q 重複", code, c)
			}
		}
	}
	// 上游 cj3-30000.txt 有 33,675 筆，去掉同碼同字的重複後仍應大致相同。
	if len(codes) < 30000 || total < 33000 {
		t.Fatalf("碼表太小：%d 個碼、%d 個字", len(codes), total)
	}
}

func TestRadicals(t *testing.T) {
	if got := Radicals("hqi"); got != "竹手戈" {
		t.Errorf("Radicals(hqi) = %q", got)
	}
	if got := Radicals(strings.Repeat("z", 2)); got != "重重" {
		t.Errorf("Radicals(zz) = %q", got)
	}
}

func TestMatchWildcard(t *testing.T) {
	// * 代表零到多個字根：h*i 有 hi、hqi……，「我」（hqi）在裡面；*qi 也有「我」。
	for _, pattern := range []string{"h*i", "*qi", "hq*", "h*q*i"} {
		if got := Match(pattern); !slices.Contains(got, "我") {
			t.Errorf("Match(%q) 沒有「我」：%v", pattern, got[:min(len(got), 20)])
		}
	}
	// 短碼的字在前：h*i 的第一個字是 hi 的字。
	if got, hi := Match("h*i"), Lookup("hi"); len(hi) > 0 && (len(got) == 0 || got[0] != hi[0]) {
		t.Errorf("Match(h*i) 第一個 = %v，要是 hi 的 %q", got[:min(len(got), 1)], hi[0])
	}
	seen := map[string]bool{}
	for _, ch := range Match("h*i") {
		if seen[ch] {
			t.Errorf("Match(h*i) 重複 %q", ch)
		}
		seen[ch] = true
	}
	for _, pattern := range []string{"*", "**", "hqi", "h*i*xyz", "H*i", ""} {
		if got := Match(pattern); got != nil {
			t.Errorf("Match(%q) = %d 個，要是 nil", pattern, len(got))
		}
	}
}

func TestViableAndCodeOf(t *testing.T) {
	for pattern, want := range map[string]bool{"*": true, "h*": true, "*q": true, "hq": true, "*zzzzz": false, "h*i*q*": false} {
		if got := Viable(pattern); got != want {
			t.Errorf("Viable(%q) = %v，要 %v", pattern, got, want)
		}
	}
	for ch, want := range map[string]string{"我": "hqi", "你": "onf", "日": "a", "A": ""} {
		if got := CodeOf(ch); got != want {
			t.Errorf("CodeOf(%q) = %q，要 %q", ch, got, want)
		}
	}
	if got := Radicals("h*i"); got != "竹＊戈" {
		t.Errorf("Radicals(h*i) = %q", got)
	}
}

func TestMatchPutsExtensionALast(t *testing.T) {
	got := Match("h*i")
	i := slices.IndexFunc(got, func(ch string) bool { r := []rune(ch)[0]; return r >= 0x3400 && r <= 0x4DBF })
	if i < 0 || slices.ContainsFunc(got[i:], func(ch string) bool { r := []rune(ch)[0]; return r < 0x3400 || r > 0x4DBF }) {
		t.Errorf("Match(h*i) 擴充 A 的字要全部在最後：第一個在 %d", i)
	}
	if j := slices.Index(got, "我"); j < 0 || j >= 10 {
		t.Errorf("Match(h*i) 的「我」在第 %d 個，要在第一頁", j)
	}
}
