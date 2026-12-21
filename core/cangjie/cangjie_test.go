package cangjie

import (
	"slices"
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
	for _, text := range []string{"a", "a\t", "a\t日曰", "A\t日", "abcdef\t日", "b\t月\na\t日"} {
		if _, err := parse(text); err == nil {
			t.Errorf("parse(%q) 應回報錯誤", text)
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
