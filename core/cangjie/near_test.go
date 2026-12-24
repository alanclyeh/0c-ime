package cangjie

import (
	"slices"
	"testing"
)

func near(t *testing.T, keys, char string) (Guess, bool) {
	t.Helper()
	i := slices.IndexFunc(Near(keys), func(g Guess) bool { return g.Char == char })
	if i < 0 {
		return Guess{}, false
	}
	return Near(keys)[i], true
}

// 我是 hqi。四種打錯都猜得到，隔壁鍵與對調比多按可能，多按比少按可能，不相鄰的鍵最不可能。
func TestNear(t *testing.T) {
	for _, c := range []struct {
		name, keys string
		want       float64
	}{
		{"隔壁鍵，同一排", "hwi", slipNear}, {"隔壁鍵，上一排", "yqi", slipNear}, {"隔壁鍵，下一排", "hai", slipNear}, {"頭一鍵", "jqi", slipNear},
		{"對調", "qhi", slipNear}, {"對調後兩鍵", "hiq", slipNear},
		{"多按", "hqwi", SlipExtra}, {"多按同一鍵", "hqii", SlipExtra}, {"少按", "hi", slipMiss}, {"少按頭一鍵", "qi", slipMiss},
		{"不相鄰的鍵", "hpi", slipFar},
	} {
		if g, ok := near(t, c.keys, "我"); !ok || g.Slip != c.want || g.Code != "hqi" {
			t.Errorf("%s %s：%+v %v，分數應為 %v", c.name, c.keys, g, ok, c.want)
		}
	}
	for _, keys := range []string{"hqi", "h", "wwi", "ihq", "hqiab"} {
		if g, ok := near(t, keys, "我"); ok {
			t.Errorf("%s 不是差一鍵：%+v", keys, g)
		}
	}
}

// 一個字只列一次，留最可能的碼。
func TestNearKeepsLikeliestCode(t *testing.T) {
	codes := map[string][]string{}
	for _, code := range Codes() {
		for _, char := range Lookup(code) {
			codes[char] = append(codes[char], code)
		}
	}
	checked := 0
	for _, keys := range []string{"hqo", "yyyy", "mmm", "abc", "onfz", "z"} {
		seen := map[string]bool{}
		for _, g := range Near(keys) {
			if seen[g.Char] {
				t.Fatalf("%s 重複列出 %s", keys, g.Char)
			}
			seen[g.Char] = true
			for _, code := range codes[g.Char] {
				if score, ok := slip(keys, code); ok && score > g.Slip {
					t.Errorf("%s %s：%s 比 %s 可能", keys, g.Char, code, g.Code)
				}
			}
			checked += len(codes[g.Char]) - 1
		}
	}
	if checked == 0 {
		t.Fatal("沒有測到有好幾個碼的字")
	}
}

func TestNeighbors(t *testing.T) {
	want := map[byte]string{'q': "aw", 'g': "bfhtvy", 'p': "lo", 'm': "jkn", 'z': "asx", 'l': "kop"}
	for key, keys := range want {
		got := ""
		for other := byte('a'); other <= 'z'; other++ {
			if other != key && neighbors(key, other) {
				got += string(other)
			}
			if neighbors(key, other) != neighbors(other, key) {
				t.Errorf("%c 與 %c 不對稱", key, other)
			}
		}
		if got != keys {
			t.Errorf("%c 的隔壁鍵是 %q，應為 %q", key, got, keys)
		}
	}
}
