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
	NoLearning bool // 「記住我選的字詞」關閉
	Simplified bool
	Words      []string // 我的詞彙
	Used       []string // 依序各在不同的整點用過
	Saved      bool     // 個人資料裡已有接連送出四次的「好、中」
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
	// Time 晚於 Used 的每個時間：案例裡新學到的比它們都新。
	store := map[string]any{"Format": 8, "EvidenceByWord": used, "Time": 36000, "TimeSet": true}
	if c.Saved {
		store["CangjiePairs"] = map[string]float64{"好\t中": 1}
		delete(store, "TimeSet") // C 引擎開啟時照現在時間衰減；沒設過時間就不衰減
	}
	b, err := json.Marshal(store)
	if err != nil {
		panic(err)
	}
	return b
}

// RunCangjieFollow 用同一份案例檢查倉頡的聯想。畫面比 RunCangjie 多一項：⇥ 後面是快照的 suggestion。
// @confirm 是外殼確認上一次送出的字就在游標前、也會顯示提示（提示只在這時出現），@lost 是外殼發現游標不在那裡了。
// @resume 解除暫停學習，@undo 是 undo_learn，@backspace 是交給應用程式的 backspace 請求。
func RunCangjieFollow(t *testing.T, open func(*testing.T, CangjieFollow) func(proto.Request) proto.Snapshot) {
	long := strings.Repeat("中", vocab.MaxWordRunes-2)
	// 好之後系統沒有任何配對。pairs 連打「好、中」n 次，每次都有外殼確認；sent 是這幾次送出的字。
	const hao, zhong = "v n d Space @confirm ", "l Space @confirm "
	pairs := func(n int) string { return strings.Repeat(hao+zhong, n) }
	sent := func(n int) string { return strings.Repeat("好中", n) }
	// 同碼字與萬用字元的清單，學習前後要一樣。
	const mine = "竹手戈 [1我] 2牫"
	const wild = "竹手＊ [1我] 2牛 3牜 4龵 5乕 6筙 7牡 8牫 9生 0失 1/15"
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
		{"常接著送出的字變成提示，系統沒有這組配對也一樣", CangjieFollow{}, []cangjieStep{
			{"v n d Space @confirm", "好⏎"}, {zhong + pairs(5) + hao, "中" + sent(5) + "好⏎ ⇥中"},
			{"Tab", "中⏎"},
		}},
		{"存下來的配對下次開啟照樣提示", CangjieFollow{Saved: true}, []cangjieStep{{hao, "好⏎ ⇥中"}}},
		{"學習不改同碼字與萬用字元的順序與反白", CangjieFollow{}, []cangjieStep{
			{strings.Repeat(hao+"h q i 2 @confirm ", 6), strings.Repeat("好牫", 6) + "⏎ ⇥好"},
			{hao + "h q i", "好⏎ " + mine}, {"Escape " + hao + "h q *", "好⏎ " + wild},
		}},
		{"沒學過時的同一份清單", CangjieFollow{NoLearning: true}, []cangjieStep{
			{hao + "h q i", "好⏎ " + mine}, {"Escape " + hao + "h q *", "好⏎ " + wild},
		}},
		{"沒有外殼確認的兩次送出不配對", CangjieFollow{}, []cangjieStep{
			{strings.Repeat("v n d Space l Space ", 6) + hao, sent(6) + "好⏎"},
		}},
		{"標點隔開的兩次送出不配對", CangjieFollow{}, []cangjieStep{
			{strings.Repeat(hao+", @confirm "+zhong, 6) + hao, strings.Repeat("好，中", 6) + "好⏎"},
		}},
		{"記住我選的字詞關閉時不學", CangjieFollow{NoLearning: true}, []cangjieStep{
			{pairs(6) + hao, sent(6) + "好⏎"},
		}},
		{"私密欄位不學", CangjieFollow{}, []cangjieStep{
			{strings.Repeat("@privkey:v @privkey:n @privkey:d @privkey:Space @confirm @privkey:l @privkey:Space @confirm ", 6), sent(6) + "⏎"},
			{hao, "好⏎"},
		}},
		{"暫停學習時不學", CangjieFollow{}, []cangjieStep{
			{"@pause " + pairs(6) + "@resume", sent(6) + "⏎"},
			{hao, "好⏎"},
		}},
		{"undo_learn 撤掉最後一次送出學到的配對，四次才提示", CangjieFollow{}, []cangjieStep{
			{pairs(3) + hao, sent(3) + "好⏎"},
			{zhong + "@undo " + hao, "中好⏎"},
			{zhong + hao, "中好⏎ ⇥中"},
		}},
		{"打出整個自訂詞算用過", CangjieFollow{Words: []string{"我愛中", "我愛華"}, Used: []string{"我愛中", "我愛華"}}, []cangjieStep{
			{"h q i Space @confirm Tab @confirm", "我愛⏎ ⇥華"},
			{", @confirm h q i Space @confirm Tab @confirm l Space @confirm", "，我愛中⏎"},
			{", @confirm h q i Space @confirm Tab @confirm", "，我愛⏎ ⇥中"},
		}},
		{"Tab 補完整個自訂詞算用過", CangjieFollow{Words: []string{"我愛中", "好我愛華"}}, []cangjieStep{
			{"h q i Space @confirm Tab @confirm Tab @confirm", "我愛中⏎"},
			// 打到「好我」時提示「愛華」，不接受、照打「愛」：「好我愛華」沒用過，剛補完的「我愛中」較新。
			{hao + "h q i Space @confirm b b p e Space @confirm", "好我愛⏎ ⇥中"},
		}},
		{"交給應用程式的 backspace 請求中斷配對", CangjieFollow{}, []cangjieStep{
			{pairs(3) + hao + "@backspace " + zhong + "v n d Space @confirm", "好中好中好中好中好⏎"},
		}},
		{"undo_learn 中斷配對", CangjieFollow{}, []cangjieStep{
			{pairs(3) + hao + "@undo " + zhong + "v n d Space @confirm", "好中好中好中好中好⏎"},
		}},
		{"沒中斷時第四次就提示", CangjieFollow{}, []cangjieStep{
			{pairs(3) + hao + zhong + "v n d Space @confirm", "好中好中好中好中好⏎ ⇥中"},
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
					case "@resume":
						req = proto.Request{Type: proto.Pause}
					case "@backspace":
						req = proto.Request{Type: proto.Backspace}
					case "@undo":
						req = proto.Request{Type: proto.UndoLearn}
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
