//go:build ignore

// 從倉頡三代補完計劃的碼表產生 core/cangjie/cj3.tsv（倉頡三代鍵盤排列用）。
//
//	go run scripts/cangjie_table.go <Cangjie3-Plus 的 cj3-30000.txt> > core/cangjie/cj3.tsv
//
// 碼表照上游收錄，只重排同一個碼的字：依 data/lm/unigram.tsv 各來源詞頻加總後的單字頻率由高到低，
// 頻率相同時保留上游的順序（z 開頭的符號碼都沒有頻率，順序不變）。一行一個字：碼、Tab、字，依碼排序，
// 罕用字再加一欄 r。
package main

import (
	"bufio"
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// rareBelow：各來源加總後出現不到這麼多次的漢字算罕用字。數字怎麼選的見 core/cangjie/rare-filter.md。
const rareBelow = 10

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "用法：go run scripts/cangjie_table.go cj3-30000.txt > core/cangjie/cj3.tsv")
		os.Exit(2)
	}
	freq := charFrequency("data/lm/unigram.tsv")
	codes, chars := readTable(os.Args[1])
	w := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(w, "# 倉頡三代碼表：碼<Tab>字，同一個碼的常用字在前，罕用字多一欄 r。由 scripts/cangjie_table.go 產生，不要手改；來源與授權見 README.md。")
	for _, code := range codes {
		list := chars[code]
		slices.SortStableFunc(list, func(a, b string) int { return cmp.Compare(freq[b], freq[a]) })
		for _, char := range list {
			mark := ""
			if rare(char, freq[char]) {
				mark = "\tr"
			}
			fmt.Fprintf(w, "%s\t%s%s\n", code, char, mark)
		}
	}
	if err := w.Flush(); err != nil {
		panic(err)
	}
}

// rare 只看漢字：標點、符號、注音符號與假名沒有詞頻，不能當成罕用。
func rare(char string, count float64) bool {
	r := []rune(char)[0]
	return unicode.Is(unicode.Han, r) && unicode.Is(unicode.Lo, r) && count < rareBelow
}

// readTable 讀上游 .cin 格式的碼表（[DATA] 之後每行「碼 空白 字」），回傳排序好的碼與每個碼的字（上游順序、不重複）。
func readTable(path string) ([]string, map[string][]string) {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	chars := map[string][]string{}
	data := false
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		if !data {
			data = line == "[DATA]"
			continue
		}
		if line == "" {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' }) // 全形空白（zxaa）是字
		if len(fields) != 2 || !validCode(fields[0]) || len([]rune(fields[1])) != 1 || fields[1] < "\u0080" {
			panic(fmt.Sprintf("%s:%d 格式不符：%q", path, n, line))
		}
		code, char := fields[0], fields[1]
		if !slices.Contains(chars[code], char) {
			chars[code] = append(chars[code], char)
		}
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}
	if len(chars) == 0 {
		panic(path + " 沒有 [DATA] 或沒有字")
	}
	codes := make([]string, 0, len(chars))
	for code := range chars {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes, chars
}

func validCode(code string) bool {
	if len(code) == 0 || len(code) > 5 {
		return false
	}
	for _, c := range code {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

// charFrequency 把每個詞各來源的次數加總，分給詞裡的每個字。
func charFrequency(path string) map[string]float64 {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	freq := map[string]float64{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		total := 0.0
		for _, v := range fields[1:] {
			if v == "" {
				continue
			}
			n, err := strconv.ParseFloat(v, 64)
			if err != nil {
				panic(fmt.Sprintf("%s：%q 的次數 %q", path, fields[0], v))
			}
			total += n
		}
		for _, r := range fields[0] {
			freq[string(r)] += total
		}
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}
	return freq
}
