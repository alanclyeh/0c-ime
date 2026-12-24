// Command 0c-follow-eval 量倉頡聯想（core/follow）在一份純文字上的準確度：每個字之後提示了多少次、
// 提示對了多少次，以及對的都按 Tab 接受時省下多少按鍵。不含個人資料。
//
//	0c-follow-eval -data assets/data -text corpus.txt
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/follow"
	"github.com/0c-biggo/0c-ime/core/zhuyin"
	"github.com/0c-biggo/0c-ime/internal/datapack"
)

type report struct {
	places, shown, right int
	keys, saved          int
}

func main() {
	data := flag.String("data", "assets/data", "字典資料包")
	text := flag.String("text", "", "純文字檔，一行一段")
	flag.Parse()
	if err := run(*data, *text, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "0c-follow-eval:", err)
		os.Exit(1)
	}
}

func run(data, text string, out io.Writer) error {
	b, err := os.ReadFile(text)
	if err != nil {
		return err
	}
	_, sys, err := datapack.OpenCompact(data)
	if err != nil {
		return err
	}
	words, ok := sys.(follow.Words)
	if !ok {
		return fmt.Errorf("%s：語言模型不能列出詞", data)
	}
	// 沒有個人資料時 personal.Model.Prob 就是這個內插（系統配對佔七成）；命令不能連入個人學習。
	prob := func(left, w string) float64 { return 0.7*sys.Bi(left, w) + 0.3*sys.Uni(w) }
	r := measure(string(b), codeLengths(), func(text string, start bool) string {
		return follow.Predict(words, prob, nil, text, start)
	})
	if r.places == 0 {
		return fmt.Errorf("%s：沒有中文字", text)
	}
	fmt.Fprintf(out, "位置\t%d\n提示\t%d\t%.1f%%\n提示正確\t%d\t%.1f%%\n省下按鍵\t%d/%d\t%.1f%%\n",
		r.places, r.shown, percent(r.shown, r.places), r.right, percent(r.right, r.shown), r.saved, r.keys, percent(r.saved, r.keys))
	return nil
}

func percent(n, of int) float64 { return 100 * float64(n) / float64(max(1, of)) }

// codeLengths 是每個字最短的碼長。
func codeLengths() map[string]int {
	short := map[string]int{}
	for _, code := range cangjie.Codes() {
		for _, char := range cangjie.Lookup(code) {
			if n, ok := short[char]; !ok || len(code) < n {
				short[char] = len(code)
			}
		}
	}
	return short
}

// measure 走過每段文字。每個中文字算碼長加一個空白，接受提示算一鍵；省下的按鍵從頭打到尾，接受過的字不再提示。
func measure(text string, short map[string]int, predict func(string, bool) string) report {
	var r report
	for line := range strings.Lines(text) {
		chars := []rune(strings.TrimSpace(line))
		reached := 0 // 接受過的提示已經打到這裡
		for i, c := range chars {
			if !zhuyin.IsHan(c) {
				continue
			}
			r.places++
			cost := short[string(c)] + 1
			r.keys += cost
			if i < reached {
				r.saved += cost
			}
			next := predict(string(chars[max(0, i-follow.MaxText):i+1]), i < follow.MaxText)
			if next == "" {
				continue
			}
			r.shown++
			if !strings.HasPrefix(string(chars[i+1:]), next) {
				continue
			}
			r.right++
			if i+1 >= reached {
				r.saved-- // Tab
				reached = i + 1 + len([]rune(next))
			}
		}
	}
	return r
}
