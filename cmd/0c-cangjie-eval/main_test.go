package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCodebook(t *testing.T) {
	book := newCodebook()
	for _, c := range []struct{ char, best, plain string }{
		{"午", "xoj", "oj"},
		{"困", "xwd", "wd"},
		{"己", "su", "su"}, // 沒有難字碼，兩種打法都要選字
	} {
		if book.best[c.char] != c.best || book.plain[c.char] != c.plain {
			t.Errorf("%s：得到 %s 與 %s，應為 %s 與 %s", c.char, book.best[c.char], book.plain[c.char], c.best, c.plain)
		}
	}
}

func TestPlan(t *testing.T) {
	texts := func(job []step) (out []string) {
		for _, s := range job {
			out = append(out, s.text)
		}
		return out
	}
	book := newCodebook()
	// 們、的的碼只有一個字；只打到最後一個要量的字
	jobs, total := plan([]string{"們的", "們Ａ自己的"}, book, 0)
	if len(jobs) != 1 || !slices.Equal(texts(jobs[0]), []string{"們", "Ａ", "自", "己"}) {
		t.Errorf("要打的字：%v", jobs)
	}
	if total != (totals{han: 6, typed: 3}) {
		t.Errorf("字數：%+v", total)
	}
	jobs, _ = plan([]string{"我們我們我們我們"}, book, 4)
	n := 0
	for _, s := range slices.Concat(jobs...) {
		if s.wildcard != "" {
			n++
			if want := map[string]string{"我": "h*i", "們": "o*n"}[s.text]; s.wildcard != want {
				t.Errorf("%s：萬用字元 %s，應為 %s", s.text, s.wildcard, want)
			}
		}
	}
	if n != 4 {
		t.Errorf("量了 %d 個萬用字元，應為 4", n)
	}
}

func TestTally(t *testing.T) {
	r := newReport()
	r.best.count("己", "已", "己") // 改對
	r.best.count("已", "已", "己") // 改錯
	r.best.count("刻", "劇", "劇") // 仍要選字
	r.best.count("他", "他", "他")
	sum := newReport()
	sum.add(r)
	sum.add(r)
	b := sum.best
	if b.n != 8 || b.before != 4 || b.after != 4 || b.changed["已→己"] != 2 || len(b.changed) != 1 {
		t.Errorf("得到 %+v", b)
	}
}

func TestReadLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte(" 甲\r\n\n乙\n甲\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readLines([]string{path, path})
	if err != nil || !slices.Equal(got, []string{"甲", "乙"}) {
		t.Errorf("得到 %q、%v", got, err)
	}
}
