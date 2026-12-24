package main

import "testing"

func TestMeasure(t *testing.T) {
	short := map[string]int{"輸": 5, "入": 2, "法": 4}
	next := map[string]string{"輸": "入法", "輸入": "法", "法": "輸"}
	got := measure("輸入法。\n入a\n", short, func(text string, _ bool) string {
		if r := []rune(text); len(r) > 0 && string(r[len(r)-1]) == "法" {
			return next["法"]
		}
		return next[text]
	})
	// 「輸」之後按 Tab 打完「入法」：省 3＋5 鍵，多按 1 鍵。「輸入」之後的提示也對，但已經打過。
	want := report{places: 4, shown: 3, right: 2, keys: 6 + 3 + 5 + 3, saved: 7}
	if got != want {
		t.Fatalf("%+v，應為 %+v", got, want)
	}
}
