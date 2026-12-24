package sessiontest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/proto"
)

// CangjieMiss 是個人資料 CangjieMisses 的一筆，時間由各引擎自己檢查。
type CangjieMiss struct {
	Code, Typed  string
	Count, Right int
}

// CangjieMissBox 是一個倉頡排列、開著「打錯碼時猜字」的輸入框。Misses 回傳目前存檔的常打錯的字，Reset 清除學習紀錄。
type CangjieMissBox struct {
	Handle func(proto.Request) proto.Snapshot
	Misses func() map[string]CangjieMiss
	Reset  func()
}

// RunCangjieMisses 用同一份按鍵檢查兩個引擎記下的常打錯的字（core/cangjie/practice.md）。
func RunCangjieMisses(t *testing.T, open func(t *testing.T, noLearning bool) CangjieMissBox) {
	// 記的是選到的字，不是第一個候選。
	t.Run("選第二個候選", func(t *testing.T) {
		box := open(t, false)
		var word string
		for key := range strings.FieldsSeq("h q * i 2") {
			word = box.Handle(cangjieRequest(key)).Commit
		}
		misses := box.Misses()
		if m := misses[word]; word == "" || word == "我" || len(misses) != 1 || m.Typed != "hq*i" || m.Count != 1 {
			t.Fatalf("選了 %q，記下 %v", word, misses)
		}
	})
	type step struct{ keys, want string }
	for _, c := range []struct {
		name       string
		noLearning bool
		steps      []step
	}{
		{name: "再打錯次數加一並記最近打的碼", steps: []step{
			{"h q * Space", "我 hqi hq* 1 0"}, {"h q * i Space", "我 hqi hq*i 2 0"},
		}},
		{name: "連續打對三次就移除", steps: []step{
			{"h q * i Space", "我 hqi hq*i 1 0"},
			{"h q i Space", "我 hqi hq*i 1 1"}, {"h q i Space", "我 hqi hq*i 1 2"}, {"h q i Space", ""},
		}},
		{name: "中間又打錯就重新算", steps: []step{
			{"h q * i Space h q i Space h q i Space", "我 hqi hq*i 1 2"}, {"h q * i Space", "我 hqi hq*i 2 0"},
			{"h q i Space h q i Space", "我 hqi hq*i 2 2"},
		}},
		{name: "用標點與數字鍵送出也算", steps: []step{
			{"h q * i ,", "我 hqi hq*i 1 0"}, {"h q i 1", "我 hqi hq*i 1 1"}, {"h q i ,", "我 hqi hq*i 1 2"},
		}},
		{name: "打對的字與沒選字都不記", steps: []step{
			{"h q i Space o n f Space", ""}, {"h q * i Escape", ""}, {"h q * i Enter", ""}, {"* 1", ""},
		}},
		{name: "打別的字不影響", steps: []step{
			{"h q * i Space o n f Space", "我 hqi hq*i 1 0"},
		}},
		{name: "查碼選到的字不記也不算打對", steps: []step{
			{"* * j i 3 1", ""}, {"h q * i Space * * j i 3 1", "我 hqi hq*i 1 0"},
		}},
		{name: "猜字選到的字記照打的鍵", steps: []step{
			{"o n f z 2", "㲵 onfb onfz 1 0"}, {"o n f b Space", "㲵 onfb onfz 1 1"},
			{"o n f z 2", "㲵 onfb onfz 2 0"},
		}},
		{name: "碼沒有字時猜字也記", steps: []step{
			{"x Space Space", "中 l x 1 0"},
		}},
		{name: "響鈴後補對的鍵或選碼本身的字不記", steps: []step{
			{"h q x i Space o n f z Space", ""},
		}},
		{name: "猜字在私密欄位不記", steps: []step{
			{"@private:o @private:n @private:f @private:z @private:2", ""},
		}},
		{name: "猜字在暫停學習時不記", steps: []step{
			{"@pause o n f b Space o n f z 2", ""},
		}},
		{name: "猜字在關閉記住我選的字詞時不記", noLearning: true, steps: []step{
			{"o n f z 2", ""},
		}},
		{name: "打碼途中清除學習紀錄，這個字不記", steps: []step{
			{"o n f z @reset 2", ""}, {"h q * i @reset Space", ""},
			{"o n f z 2", "㲵 onfb onfz 1 0"}, // 下一段組字照常記
		}},
		{name: "打碼途中暫停又恢復，這個字不記", steps: []step{
			{"o n f z @pause @resume 2", ""}, {"h q * i @pause @resume Space", ""},
			{"o n f z 2", "㲵 onfb onfz 1 0"},
		}},
		{name: "私密欄位不記", steps: []step{
			{"@private:h @private:q @private:* @private:i @private:Space", ""},
			{"h q * i Space", "我 hqi hq*i 1 0"},
			{"@private:h @private:q @private:i @private:Space", "我 hqi hq*i 1 0"},
		}},
		{name: "暫停學習時不記", steps: []step{
			{"@pause h q * i Space", ""}, {"h q * i Space o n f z 2", ""}, // 送出後的下一段組字也不記
		}},
		{name: "關閉記住我選的字詞時不記", noLearning: true, steps: []step{
			{"h q * i Space", ""},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			box := open(t, c.noLearning)
			for _, step := range c.steps {
				for key := range strings.FieldsSeq(step.keys) {
					req := cangjieRequest(strings.TrimPrefix(key, "@private:"))
					req.Private = strings.HasPrefix(key, "@private:")
					switch key {
					case "@pause", "@resume":
						req = proto.Request{Type: proto.Pause, On: key == "@pause"}
					case "@reset":
						box.Reset()
						continue
					}
					box.Handle(req)
				}
				var got []string
				for word, m := range box.Misses() {
					got = append(got, fmt.Sprintf("%s %s %s %d %d", word, m.Code, m.Typed, m.Count, m.Right))
				}
				slices.Sort(got)
				if strings.Join(got, "，") != step.want {
					t.Fatalf("%s：\n得到 %s\n應為 %s", step.keys, strings.Join(got, "，"), step.want)
				}
			}
		})
	}
}

// DamagedCangjieStore 是有幾筆損壞紀錄的個人資料：兩個引擎都只略過壞的那幾筆，沒有的欄位（或 null）是零值。
// 「丟」供 C 引擎移除一筆來觸發存檔。
const DamagedCangjieStore = `{"Format":8,"CangjieMisses":{
	"我":{"Code":"hqi","Typed":"h*i","Count":3,"Right":1,"Updated":10},
	"缺":{"Code":"a","Count":1},
	"空":{"Code":"a","Typed":null,"Count":1,"Right":null,"Updated":null},
	"丟":{"Code":"a","Count":1},
	"壞":7, "虛":null,
	"數":{"Code":"a","Count":1.5},
	"型":{"Code":"a","Typed":7,"Count":1},
	"右":{"Code":"a","Count":1,"Right":"1"},
	"滿":{"Code":"a","Count":1,"Right":256},
	"大":{"Code":"a","Count":4294967296},
	"時":{"Code":"a","Count":1,"Updated":-1},
	"零":{"Code":"a"},
	"碼":{"Count":1}}}`

// KeptCangjieMisses 是 DamagedCangjieStore 讀進來、移除「丟」之後留下的紀錄。
var KeptCangjieMisses = map[string]CangjieMiss{
	"我": {Code: "hqi", Typed: "h*i", Count: 3, Right: 1},
	"缺": {Code: "a", Count: 1},
	"空": {Code: "a", Count: 1},
}
