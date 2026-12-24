// Package follow 從剛送出的文字猜接下來的字，給逐字送出的鍵盤（倉頡）當聯想。
//
// 送出的文字沒有分詞，所以把每一種切法都算進去：尾端可能是一個詞的開頭（「輸入」接「法」），也可能剛好在
// 詞的邊界，接下一個詞。每種切法依語言模型的機率加權，接下來的字超過全部的一半才提示。C 引擎的
// core/native/follow.c 用同樣的規則。個人學過、系統沒有的配對也是接下一個詞的候選。
package follow

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/0c-biggo/0c-ime/core/lm"
	"github.com/0c-biggo/0c-ime/core/zhuyin"
)

// MaxText 是用到的前文字數，也是詞與提示的最長字數。
const MaxText = 8

// minShare 是提示的字要佔的比例，必須至少一半：每一步的字才會是唯一的多數。
const minShare = 0.5

// Words 是查詢用到的語言模型。
type Words interface {
	lm.Successors
	// Bi 是系統的 P(w | left)，沒有這組配對回傳 0。
	Bi(left, w string) float64
	Has(w string) bool
	// Prefixed 列出以 prefix 開頭、比 prefix 長的詞。
	Prefixed(prefix string, fn func(w string))
}

// ending 是切在某個位置的一種切法：最後一個詞，以及切成這樣的機率。
type ending struct {
	word string
	mass float64
}

// rest 是一個詞還沒打的部分與它的機率。
type rest struct {
	text string
	mass float64
}

// Complete 用我的詞彙補完：text 尾端至少兩個連續漢字是某個詞的開頭時，回傳剩下的部分。each 列出詞彙，
// used 回傳詞最近一次使用的時間，沒用過是 -1。matched 表示有詞符合，這時不再用其他來源：
// 最近用過的那些詞接法不同（多個詞都沒用過也算）就分不出來，rest 是空字串。
func Complete(each func(func(word string)), used func(word string) int64, text string) (rest string, matched bool) {
	var starts []int // text 尾端漢字段裡，每個至少兩字的後綴起點，長的在前
	for at, previous := len(text), -1; at > 0; {
		r, size := utf8.DecodeLastRuneInString(text[:at])
		if !zhuyin.IsHan(r) {
			break
		}
		at -= size
		if previous >= 0 {
			starts = append(starts, at)
		}
		previous = at
	}
	if len(starts) == 0 {
		return "", false
	}
	slices.Reverse(starts)
	best, split := int64(0), false
	each(func(w string) {
		for _, at := range starts {
			typed := text[at:]
			if len(w) <= len(typed) || !strings.HasPrefix(w, typed) {
				continue
			}
			switch r, u := w[len(typed):], used(w); {
			case !matched || u > best:
				rest, best, split = r, u, false
			case u == best && r != rest:
				split = true
			}
			matched = true
			break
		}
	})
	if split {
		rest = ""
	}
	return rest, matched
}

// Predict 回傳 text 之後最有把握的字詞，沒有把握時是空字串。prob 是 P(w | left)。
// pairs 列出個人學過的配對（nil 表示沒有）：系統沒有的配對也是接下一個詞的候選。start 表示 text 前面是句首或標點。
func Predict(words Words, prob func(left, w string) float64, pairs func(func(left, w string)), text string, start bool) string {
	chars := []rune(text)
	for i := len(chars); i > 0; i-- {
		if !zhuyin.IsHan(chars[i-1]) {
			chars, start = chars[i:], true
			break
		}
	}
	if len(chars) > MaxText {
		chars, start = chars[len(chars)-MaxText:], false
	}
	n := len(chars)
	if n == 0 {
		return ""
	}
	first := ending{mass: 1}
	if start {
		first.word = lm.BOS
	}
	ends := make([][]ending, n+1)
	ends[0] = []ending{first}
	for i := 1; i <= n; i++ {
		for k := range i {
			w := string(chars[k:i])
			if i-k > 1 && !words.Has(w) {
				continue
			}
			mass := 0.0
			for _, left := range ends[k] {
				mass += left.mass * prob(left.word, w)
			}
			if mass > 0 {
				ends[i] = append(ends[i], ending{w, mass})
			}
		}
	}

	var rests []rest
	total := 0.0
	for i := range n {
		typed := string(chars[i:])
		words.Prefixed(typed, func(w string) {
			mass := 0.0
			for _, left := range ends[i] {
				mass += left.mass * prob(left.word, w)
			}
			total += mass
			rests = append(rests, rest{w[len(typed):], mass})
		})
	}
	for _, left := range ends[n] {
		total += left.mass
		words.Successors(left.word, func(w string, _ float64) {
			rests = append(rests, rest{w, left.mass * prob(left.word, w)})
		})
	}
	if pairs != nil {
		pairs(func(word, w string) {
			for _, left := range ends[n] {
				if left.word == word && words.Bi(word, w) == 0 { // 系統有的配對上面已經列過
					rests = append(rests, rest{w, left.mass * prob(word, w)})
				}
			}
		})
	}
	return majority(rests, total*minShare)
}

// majority 從第一個字起，逐字選出機率合計超過 floor 的字。
func majority(rests []rest, floor float64) string {
	at := 0
	word := ""
	for range MaxText {
		// 加權的多數決：超過一半的字只可能有一個，走一遍就找得到，再核對實際的合計。
		var best string
		lead := 0.0
		for _, r := range rests {
			switch c := char(r.text[at:]); {
			case c == best:
				lead += r.mass
			case r.mass > lead:
				best, lead = c, r.mass-lead
			default:
				lead -= r.mass
			}
		}
		mass, kept := 0.0, rests[:0]
		for _, r := range rests {
			if best != "" && char(r.text[at:]) == best {
				mass += r.mass
				kept = append(kept, r)
			}
		}
		if mass <= floor {
			break
		}
		rests = kept
		at += len(best)
		word = rests[0].text[:at]
	}
	return word
}

// char 是 s 的第一個字；結束或不是漢字時是空字串。
func char(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || !zhuyin.IsHan(r) {
		return ""
	}
	return s[:n]
}
