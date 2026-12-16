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
