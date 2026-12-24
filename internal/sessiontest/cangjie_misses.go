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

// CangjieMissBox 是一個倉頡排列的輸入框。Misses 回傳目前存檔的常打錯的字。
type CangjieMissBox struct {
	Handle func(proto.Request) proto.Snapshot
	Misses func() map[string]CangjieMiss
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
		{name: "私密欄位不記", steps: []step{
			{"@private:h @private:q @private:* @private:i @private:Space", ""},
			{"h q * i Space", "我 hqi hq*i 1 0"},
			{"@private:h @private:q @private:i @private:Space", "我 hqi hq*i 1 0"},
		}},
		{name: "暫停學習時不記", steps: []step{
			{"@pause h q * i Space", ""},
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
					if key == "@pause" {
						req = proto.Request{Type: proto.Pause, On: true}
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
