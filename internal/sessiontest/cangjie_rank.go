package sessiontest

import (
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/proto"
)

// CangjieRank 是倉頡依前文選字案例的評分器：候選字加 Bonus 裡的分數，Failure 為真時評分失敗。
type CangjieRank struct {
	Bonus      map[string]float64
	Failure    bool
	English    bool // 英文模式自動補字，字留在組字區
	ContextOff bool // 關閉「依前文選字」
	HideRare   bool // 隱藏罕用字
	Guess      bool // 打錯碼時猜字
}

// CangjieRankChars 是評分器字表裡案例會用到的字，其他字都評不了分。
const CangjieRankChars = "自己已㔾我牫么䇝你，ぁか是世"

type cangjieRankCase struct {
	name     string
	rank     CangjieRank
	steps    []cangjieStep
	contexts string // 評分器依序收到的前文，空白分開
}

// RunCangjieRank 用同一份案例檢查兩個引擎的倉頡依前文選字。keys 除了 RunCangjie 的寫法，@confirm 是外殼確認
// 上一次送出的文字已在游標前，@private 是在私人欄位按下 s，@pause 是暫停學習。open 回傳處理請求的函式，以及評分器收到的前文。
func RunCangjieRank(t *testing.T, open func(*testing.T, CangjieRank) (func(proto.Request) proto.Snapshot, func() []string)) {
	prefer := func(char string, score float64) CangjieRank {
		return CangjieRank{Bonus: map[string]float64{char: score}}
	}
	for _, c := range []cangjieRankCase{
		{"反白移到合前文的字，順序不變", prefer("己", 1.6), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm s u", "尸山 1已 [2己] 3㔾"}, {"Space", "己⏎"},
			{"@confirm s u 1", "已⏎"}, {"@confirm s u ,", "己，⏎"}, {"@confirm s u Up Space", "已⏎"},
		}, "自 自己 自己已 自己已己，"},
		{"沒有前文", prefer("己", 5), []cangjieStep{{"s u", "尸山 [1已] 2己 3㔾"}}, ""},
		{"外殼沒有確認前文", prefer("己", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"s u", "尸山 [1已] 2己 3㔾"},
		}, ""},
		{"分數差太少不移動", prefer("己", 1.4), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm s u", "尸山 [1已] 2己 3㔾"},
		}, "自"},
		{"常用字比前文稍合的罕用字優先", prefer("牫", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm h q i", "竹手戈 [1我] 2牫"},
		}, "自"},
		{"第一個字評不了分就不移動", prefer("么", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm h i", "竹戈 [1鬼] 2么 3䇝"},
		}, "自"},
		{"按鍵交還應用程式後沒有前文", prefer("己", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm Left", "↩"}, {"s u", "尸山 [1已] 2己 3㔾"},
		}, ""},
		{"私人欄位", prefer("己", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm @private u", "尸山 [1已] 2己 3㔾"},
		}, ""},
		{"暫停學習", prefer("己", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm @pause s u", "尸山 [1已] 2己 3㔾"},
		}, ""},
		{"關閉依前文選字", CangjieRank{Bonus: map[string]float64{"己": 5}, ContextOff: true}, []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm s u", "尸山 [1已] 2己 3㔾"},
		}, ""},
		{"英文模式的字不當前文", CangjieRank{Bonus: map[string]float64{"己": 5}, English: true}, []cangjieStep{
			{"@toggle h i @toggle", "hi⏎"}, {"@confirm s u", "尸山 [1已] 2己 3㔾"},
			{"Escape", ""}, {"@capslock:on h i @capslock:off", "hi⏎"}, {"@confirm s u", "尸山 [1已] 2己 3㔾"},
			{"Escape", ""}, {"@mode:on h i @mode:off", "hi⏎"}, {"@confirm s u", "尸山 [1已] 2己 3㔾"},
		}, ""},
		{"評分失敗", CangjieRank{Bonus: map[string]float64{"己": 5}, Failure: true}, []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm s u Space", "已⏎"},
		}, "自"},
		{"關過候選窗再開", prefer("己", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm s u @close", "尸山"}, {"Space", "己⏎"},
		}, "自"},
		{"反白留在第一頁", prefer("か", 5), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm z c", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 0お 1/9"},
		}, ""},
		{"萬用字元重排", prefer("牫", 9), []cangjieStep{
			{"h b u Space", "自⏎"},
			{"@confirm h q * i", "竹手＊戈 [1牫] 2我 3筹 4特 5牴 6牣 7犠 8牳 9㸹 0㹗 1/2"}, {"Space", "牫⏎ 牫：竹手戈 hqi"},
			{"@confirm h q * i 2", "我⏎ 我：竹手戈 hqi"},
		}, "自 自牫"},
		{"反白不移到收起的罕用字", CangjieRank{Bonus: map[string]float64{"牫": 9}, HideRare: true}, []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm h * i", "竹＊戈 [1我] 2么 3的 4鬼 5私 6丢 7箋 8凡 9筏 0兎 1/7"},
		}, "自"},
		{"萬用字元找到很多字時只重排前 16 個", prefer("牫", 9), []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm h * i", "竹＊戈 [1牫] 2我 3么 4的 5鬼 6私 7丢 8箋 9凡 0筏 1/15"},
		}, "自"},
		{"查碼重排", prefer("世", 9), []cangjieStep{
			{"* * g 4", "查ㄕˋ [1是（日一卜人 amyo）] 2世（心廿 pt）"}, {"Escape", ""},
			{"h b u Space", "自⏎"}, {"@confirm * * g 4", "查ㄕˋ [1世（心廿 pt）] 2是（日一卜人 amyo）"}, {"Space", "世⏎ 世：心廿 pt"},
		}, "自"},
		{"猜字依前文排", CangjieRank{Bonus: map[string]float64{"牫": 9}, Guess: true}, []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm h q z", "竹手 [1牫] 2我 3牛 4牜 5龵 6乕 7筙 8牡 9生 0失 1/2"}, {"Space", "牫⏎ 牫：竹手戈 hqi"},
		}, "自"},
		{"評分失敗時猜字只看手誤與字頻", CangjieRank{Bonus: map[string]float64{"牫": 9}, Guess: true, Failure: true}, []cangjieStep{
			{"h b u Space", "自⏎"}, {"@confirm h q z", "竹手 [1我] 2牛 3牜 4龵 5乕 6筙 7牡 8牫 9生 0失 1/2"},
		}, "自"},
	} {
		t.Run(c.name, func(t *testing.T) {
			handle, contexts := open(t, c.rank)
			handle(proto.Request{Type: proto.Context, ContextEnabled: true})
			var offered uint64
			for _, step := range c.steps {
				var commit string
				var snap proto.Snapshot
				for key := range strings.FieldsSeq(step.keys) {
					req := cangjieRequest(key)
					switch key {
					case "@confirm":
						req = proto.Request{Type: proto.Context, On: true, ContextID: offered}
					case "@private":
						req = proto.Request{Type: proto.Key, Key: "s", Private: true}
					case "@pause":
						req = proto.Request{Type: proto.Pause, On: true}
					}
					snap = handle(req)
					commit += snap.Commit
					if snap.Commit != "" {
						offered = snap.ContextID
					}
				}
				if got := cangjieView(commit, snap); got != step.want {
					t.Fatalf("%s：\n得到 %s\n應為 %s", step.keys, got, step.want)
				}
			}
			var got []string
			for _, context := range contexts() { // 打碼途中每一鍵都可能評分，連續相同的只算一次
				if len(got) == 0 || got[len(got)-1] != context {
					got = append(got, context)
				}
			}
			if strings.Join(got, " ") != c.contexts {
				t.Fatalf("評分器收到的前文是 %q，應為 %q", got, c.contexts)
			}
		})
	}
}
