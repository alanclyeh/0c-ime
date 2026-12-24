package follow

import (
	"testing"

	"github.com/0c-biggo/0c-ime/core/lm"
)

func toy(t *testing.T) (*lm.Mem, func(left, w string) float64) {
	t.Helper()
	m := lm.NewMem()
	for w, p := range map[string]float64{
		"輸": .001, "入": .002, "法": .002, "輸入": .01, "輸入法": .02, "輸入法則": .001, "輸出": .004,
		"我": .02, "們": .001, "我們": .02, "今天": .01, "天": .002, "的": .05, "台": .001, "台A": .05,
		"乙": 1e-6, "乙丙": .002, "乙丁": .009, "乙戊": .01, "己": 1e-6, "己丙": .012, "己丁": .009, "己戊": .002,
		"甲乙丙丁戊己庚辛壬": .01, "甲乙丙丁戊己庚辛癸": .001,
	} {
		m.SetUni(w, p)
	}
	m.SetBi("我們", "今天", .8)
	m.SetBi("今天", "的", .2)
	m.SetBi(lm.BOS, "輸出", .9)
	m.SetBi(lm.BOS, "甲乙丙丁戊己庚辛癸", .9)
	return m, func(left, w string) float64 { return .7*m.Bi(left, w) + .3*m.Uni(w) }
}

func TestPredict(t *testing.T) {
	m, prob := toy(t)
	for _, c := range []struct {
		name, text string
		start      bool
		want       string
	}{
		{"補完一個詞", "輸入", false, "法"},
		{"接下一個詞", "我們", false, "今天"},
		{"補完和接詞用同一套把握", "我們今", false, "天"},
		{"配對的機率不到一半", "今天", false, ""},
		{"沒有把握", "的", false, ""},
		{"前面是標點", "輸", true, "出"},
		{"前面不是標點", "輸", false, "入法"},
		{"標點之後重新開始", "我們，輸", false, "出"},
		{"最後是標點", "我們，", false, ""},
		{"最後是英文", "輸入a", false, ""},
		{"接著的不是漢字", "台", false, ""},
		{"沒有前文", "", true, ""},
		{"最大的詞不到一半", "乙", false, ""},
		{"最大的詞過了一半", "己", false, "丙"},
		{"詞表沒有的字仍算一段", "龘輸入", false, "法"},
		{"只看最後八個字", "我我我我我我我輸入", true, "法"},
		{"八個字以內能補完長詞", "甲乙丙丁戊己庚辛", false, "壬"},
		{"超過八個字的詞看不到開頭", "甲乙丙丁戊己庚辛壬", false, ""},
		{"句首的配對", "甲乙丙丁戊己庚辛", true, "癸"},
		{"截掉開頭後不算句首", "子甲乙丙丁戊己庚辛", true, "壬"},
	} {
		if got := Predict(m, prob, nil, c.text, c.start); got != c.want {
			t.Errorf("%s：%q 之後是 %q，應為 %q", c.name, c.text, got, c.want)
		}
	}
}

// 個人常接的字詞也要能蓋過系統的機率：prob 換了，結果就跟著換。
func TestPredictUsesGivenProbability(t *testing.T) {
	m, prob := toy(t)
	m.SetBi("我們", "輸入", .01)
	got := Predict(m, func(left, w string) float64 {
		if left == "我們" && w == "輸入" {
			return .95
		}
		return prob(left, w) * .05
	}, nil, "我們", false)
	if got != "輸入" {
		t.Fatalf("%q", got)
	}
}

func TestComplete(t *testing.T) {
	used := map[string]int64{}
	words := []string{"王小明", "王小華", "大王小明", "王小明星"}
	each := func(fn func(string)) {
		for _, w := range words {
			fn(w)
		}
	}
	last := func(w string) int64 {
		if at, ok := used[w]; ok {
			return at
		}
		return -1
	}
	check := func(name, text, rest string, matched bool) {
		t.Helper()
		if got, ok := Complete(each, last, text); got != rest || ok != matched {
			t.Errorf("%s：%q 得到 %q %v，應為 %q %v", name, text, got, ok, rest, matched)
		}
	}
	check("只有一個字可比對", "王", "", false)
	check("前面是別的字也算", "我大王", "小明", true)
	check("接法不同又都沒用過", "王小", "", true)
	check("標點之後重新開始", "王，小明", "", false)
	check("尾端不是漢字", "王小a", "", false)
	check("打完的詞不算", "王小明", "星", true)
	used["王小華"] = 1
	check("提示用過的", "王小", "華", true)
	used["王小明"], used["大王小明"] = 2, 2
	check("最近的幾個詞接法相同", "大王小", "明", true)
	used["王小明星"] = 2
	check("最近的幾個詞接法不同", "王小", "", true)
}

// 學過、系統沒有的配對也是候選；系統有的配對不能因為學過就算兩次。
func TestPredictPairs(t *testing.T) {
	m, _ := toy(t)
	m.SetBi("的", "我", .3)
	prob := func(left, w string) float64 {
		switch {
		case left == "": // 尾端這個字本身
			return 1
		case w == "我":
			return .4
		}
		return 0
	}
	// 另一半的機率在沒列出的詞，所以 0.4 不到一半。
	pairs := func(add func(left, w string)) { add("的", "我") }
	if got := Predict(m, prob, pairs, "的", false); got != "" {
		t.Errorf("系統已有的配對算了兩次：%q", got)
	}
	learned := func(left, w string) float64 {
		switch {
		case left == "":
			return 1
		case left == "的" && w == "法":
			return .9
		}
		return 0
	}
	pairs = func(add func(left, w string)) { add("的", "法"); add("今天", "法") }
	if got := Predict(m, learned, pairs, "的", false); got != "法" {
		t.Errorf("學過的配對沒有提示：%q", got)
	}
}
