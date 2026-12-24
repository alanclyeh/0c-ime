package sessiontest

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/0c-biggo/0c-ime/core/lexicon"
	"github.com/0c-biggo/0c-ime/core/lm"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/vocab"
)

// Follow 是聯想案例的詞庫：Pinyin 加上幾組很有把握的詞對（我→愛→你→好），與一個過半的長詞（中→中華）。
func Follow() (*lexicon.Mem, *lm.Mem) {
	lex, sys := Pinyin()
	sys.SetBi("我", "愛", 0.9)
	sys.SetBi("愛", "你", 0.9)
	sys.SetBi("你", "好", 0.9)
	sys.SetUni("中", 1e-6)
	sys.SetUni("中華", 0.02)
	return lex, sys
}

// CangjieFollow 是聯想案例的設定。零值是聯想開著、依前文選字開著、神經選字關著。
type CangjieFollow struct {
	Off        bool // 「顯示中文補全提示」關閉
	ContextOff bool // 「依前文選字」關閉
	Neural     bool // 神經選字開著（評分器宣告需要前文）
	Guess      bool
	Simplified bool
	Words      []string // 我的詞彙
	Used       []string // 依序各在不同的整點用過
}

// VocabEntries 是 Words 的詞彙項目；讀音與倉頡補完無關，一律填佔位的音。
func (c CangjieFollow) VocabEntries() []vocab.Entry {
	var entries []vocab.Entry
	for _, w := range c.Words {
		entries = append(entries, vocab.Entry{Text: w, Readings: []string{strings.TrimSpace(strings.Repeat("ㄗˇ ", utf8.RuneCountInString(w)))}})
	}
	return entries
}

// UserJSON 是記著 Used 的個人資料檔。cmd 的測試依賴不能連到 core/personal，所以直接寫 JSON。
func (c CangjieFollow) UserJSON() []byte {
	used := map[string]any{}
	for i, w := range c.Used {
		used[w] = map[string]any{"Short": 1, "Long": 1, "Updated": (i + 1) * 3600}
	}
	b, err := json.Marshal(map[string]any{"Format": 8, "EvidenceByWord": used})
	if err != nil {
		panic(err)
	}
	return b
}

// RunCangjieFollow 用同一份案例檢查倉頡的聯想。畫面比 RunCangjie 多一項：⇥ 後面是快照的 suggestion。
// @confirm 是外殼確認上一次送出的字就在游標前、也會顯示提示（提示只在這時出現），@lost 是外殼發現游標不在那裡了。
func RunCangjieFollow(t *testing.T, open func(*testing.T, CangjieFollow) func(proto.Request) proto.Snapshot) {
	long := strings.Repeat("中", vocab.MaxWordRunes-2)
	for _, c := range []struct {
		name  string
		opt   CangjieFollow
		steps []cangjieStep
	}{
		{"確認後才提示，Tab 接受後接著提示", CangjieFollow{}, []cangjieStep{
			{"h q i Space", "我⏎"}, {"@confirm", "⇥愛"},
			{"Tab", "愛⏎"}, {"@confirm", "⇥你"}, {"Tab", "你⏎"}, {"@confirm", "⇥好"}, {"Tab", "好⏎"},
			{"@confirm", ""}, {"Tab", "↩"},
		}},
		{"神經選字開著時相同", CangjieFollow{Neural: true}, []cangjieStep{
			{"h q i Space @confirm", "我⏎ ⇥愛"}, {"Tab @confirm", "愛⏎ ⇥你"},
		}},
		{"補完一個詞", CangjieFollow{}, []cangjieStep{{"l Space @confirm", "中⏎ ⇥華"}, {"Tab", "華⏎"}}},
		{"Esc 只關掉提示，不交給 App", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm Escape", "我⏎"}, {"Tab", "↩"},
		}},
		{"Esc 之後接著打字仍接得上前文", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm Escape b b p e Space @confirm", "我愛⏎ ⇥你"},
		}},
		{"沒有提示時 Tab、Esc、數字、空白與 Enter 都交給 App", CangjieFollow{}, []cangjieStep{
			{"Tab", "↩"}, {"Escape", "↩"}, {"1", "↩"}, {"Space", "↩"}, {"Enter", "↩"},
		}},
		{"提示時數字、空白與 Enter 收掉提示、交給 App", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm 1", "我⏎ ↩"}, {"Tab", "↩"},
			{"h q i Space @confirm Space", "我⏎ ↩"}, {"Tab", "↩"},
			{"h q i Space @confirm Enter", "我⏎ ↩"}, {"Tab", "↩"},
		}},
		{"字母收掉提示開始打下一個字，刪掉碼後不再出現", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm h", "我⏎ 竹 [1竹] 2丿"}, {"@backspace", ""}, {"Tab", "↩"},
		}},
		{"標點收掉提示照常送出，標點後不提示", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm ,", "我，⏎"}, {"@confirm", ""},
		}},
		{"切換中英、移動游標與選字請求收掉提示", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm @toggle", "我⏎"}, {"@toggle", ""}, {"Tab", "↩"},
			{"h q i Space @confirm @cursor:0", "我⏎"}, {"Tab", "↩"},
			{"h q i Space @confirm @close", "我⏎"}, {"Tab", "↩"},
		}},
		{"外殼發現游標移開", CangjieFollow{}, []cangjieStep{{"h q i Space @confirm @lost", "我⏎"}, {"Tab", "↩"}}},
		{"沒有確認就不提示，確認過期也不提示", CangjieFollow{}, []cangjieStep{
			{"h q i Space", "我⏎"}, {"Tab", "↩"}, {"@confirm", ""},
		}},
		{"私密欄位不提示", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm @private", "我⏎ ↩"},
			{"@privkey:h @privkey:q @privkey:i @privkey:Space @confirm", "我⏎"},
		}},
		{"暫停學習時不提示", CangjieFollow{}, []cangjieStep{
			{"h q i Space @confirm @pause", "我⏎"}, {"Tab", "↩"}, {"h q i Space @confirm", "我⏎"},
		}},
		{"英文模式不提示", CangjieFollow{}, []cangjieStep{{"h q i Space @toggle @confirm", "我⏎"}, {"Tab", "↩"}}},
		{"萬用字元選字後先提示碼，不聯想", CangjieFollow{}, []cangjieStep{
			{"h q * i 1", "我⏎ 我：竹手戈 hqi"}, {"@confirm", ""}, {"Tab", "↩"},
			{"h q i Space @confirm", "我⏎ ⇥愛"},
		}},
		{"猜字選字後先提示碼，不聯想", CangjieFollow{Guess: true}, []cangjieStep{
			{"h q z 1", "我⏎ 我：竹手戈 hqi"}, {"@confirm", ""},
		}},
		{"輸出簡體字時接受的字照樣轉換", CangjieFollow{Simplified: true}, []cangjieStep{{"l Space @confirm Tab", "中华⏎"}}},
		{"外殼沒說會顯示就不提示，Tab 交給 App", CangjieFollow{}, []cangjieStep{{"h q i Space @unshown", "我⏎"}, {"Tab", "↩"}}},
		{"關閉聯想", CangjieFollow{Off: true}, []cangjieStep{{"h q i Space @confirm", "我⏎"}, {"Tab", "↩"}}},
		{"依前文選字關閉時不提示", CangjieFollow{ContextOff: true}, []cangjieStep{{"h q i Space @confirm", "我⏎"}, {"Tab", "↩"}}},
		{"我的詞彙優先，打出兩個字後提示剩下的部分", CangjieFollow{Words: []string{"我愛中華"}}, []cangjieStep{
			{"h q i Space @confirm", "我⏎ ⇥愛"}, {"Tab @confirm", "愛⏎ ⇥中華"},
			{"Tab", "中華⏎"}, {"@confirm", ""},
		}},
		{"兩個字的詞不走詞彙規則", CangjieFollow{Words: []string{"我中"}}, []cangjieStep{{"h q i Space @confirm", "我⏎ ⇥愛"}}},
		{"多個詞都沒用過就不提示", CangjieFollow{Words: []string{"我愛中", "我愛華"}}, []cangjieStep{
			{"h q i Space @confirm Tab @confirm", "我愛⏎"}, {"Tab", "↩"},
		}},
		{"多個詞提示最近用過的", CangjieFollow{Words: []string{"我愛中", "我愛華"}, Used: []string{"我愛中", "我愛華"}}, []cangjieStep{
			{"h q i Space @confirm Tab @confirm", "我愛⏎ ⇥華"},
		}},
		{"詞比八個字長也整個補完", CangjieFollow{Words: []string{"我愛" + long}}, []cangjieStep{
			{"h q i Space @confirm Tab @confirm", "我愛⏎ ⇥" + long}, {"Tab", long + "⏎"},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			handle := open(t, c.opt)
			handle(proto.Request{Type: proto.Context, ContextEnabled: true})
			var offered uint64
			for _, step := range c.steps {
				var commit string
				var snap proto.Snapshot
				for key := range strings.FieldsSeq(step.keys) {
					req := cangjieRequest(key)
					switch op, arg, _ := strings.Cut(key, ":"); op {
					case "@confirm":
						req = proto.Request{Type: proto.Context, On: true, ContextID: offered, ShowHint: true}
					case "@unshown": // 不畫提示的外殼
						req = proto.Request{Type: proto.Context, On: true, ContextID: offered}
					case "@lost":
						req = proto.Request{Type: proto.Context}
					case "@private":
						req = proto.Request{Type: proto.Key, Key: proto.KeyTab, Private: true}
					case "@privkey":
						req = cangjieRequest(arg)
						req.Private = true
					case "@pause":
						req = proto.Request{Type: proto.Pause, On: true}
					}
					snap = handle(req)
					commit += snap.Commit
					if snap.Commit != "" {
						offered = snap.ContextID
					}
				}
				view := cangjieView(commit, snap)
				if snap.Suggestion != "" {
					view = strings.TrimSpace(view + " ⇥" + snap.Suggestion)
				}
				if view != step.want {
					t.Fatalf("%s：\n得到 %s\n應為 %s", step.keys, view, step.want)
				}
			}
		})
	}
}
