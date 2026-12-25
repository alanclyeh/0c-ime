package sessiontest

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/lexicon"
	"github.com/0c-biggo/0c-ime/core/lm"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/zhuyin"
)

// CangjieOptions 是倉頡案例會改的設定，其餘用預設值。
type CangjieOptions struct {
	SelectionKeys  string
	Columns        int
	PageSize9      bool
	PageSize8      bool // 不和 HideRare、Guess 併用
	Simplified     bool
	ShiftHalfwidth bool // Shift＋符號打半形
	AllHalfwidth   bool // 所有符號鍵打半形
	HideRare       bool // 隱藏罕用字
	Guess          bool // 打錯碼時猜字
}

// cangjieStep 依序送出 keys（空白分開），再比對畫面。keys 是一般字元、按鍵名稱（Space 是空白鍵）或 @ 開頭的請求
// （@select:1）。want 是 cangjieView 的寫法，例如「竹手戈 [1我] 2牫」。
type cangjieStep struct{ keys, want string }

type cangjieCase struct {
	name  string
	opt   CangjieOptions
	steps []cangjieStep
}

// cangjieView 把一段按鍵的結果寫成一行：送出的文字加 ⏎、組字區、這一頁的候選（附註加括號，反白的加中括號）、頁碼（超過一頁時）、
// 響鈴 ♪、提示，以及最後一鍵交還應用程式時的 ↩。
func cangjieView(commit string, s proto.Snapshot) string {
	var out []string
	if commit != "" {
		out = append(out, commit+"⏎")
	}
	if text := s.Text(); text != "" {
		out = append(out, text)
	}
	if c := s.Candidates; c != nil {
		for i, it := range c.Items {
			item := it.Key + it.Text
			if it.Note != "" {
				item += "（" + it.Note + "）"
			}
			if i == c.Highlight {
				item = "[" + item + "]"
			}
			out = append(out, item)
		}
		if c.Pages > 1 {
			out = append(out, fmt.Sprintf("%d/%d", c.Page+1, c.Pages))
		}
	}
	if s.Bell {
		out = append(out, "♪")
	}
	out = append(out, s.Notices...)
	if !s.Handled {
		out = append(out, "↩")
	}
	return strings.Join(out, " ")
}

func cangjieRequest(key string) proto.Request {
	op, arg, _ := strings.Cut(key, ":")
	n, _ := strconv.Atoi(arg)
	switch op {
	case "Space":
		return proto.Request{Type: proto.Key, Key: " "}
	case "@select":
		return proto.Request{Type: proto.Select, Index: n}
	case "@page":
		return proto.Request{Type: proto.Page, Index: n}
	case "@cursor":
		return proto.Request{Type: proto.Cursor, To: n}
	case "@toggle":
		return proto.Request{Type: proto.Toggle}
	case "@commit":
		return proto.Request{Type: proto.Commit}
	case "@cancel":
		return proto.Request{Type: proto.Cancel}
	case "@close":
		return proto.Request{Type: proto.Close}
	case "@candidates":
		return proto.Request{Type: proto.Candidates}
	case "@backspace":
		return proto.Request{Type: proto.Backspace}
	case "@mode":
		return proto.Request{Type: proto.Mode, On: arg == "on"}
	case "@capslock":
		return proto.Request{Type: proto.CapsLock, On: arg == "on"}
	}
	return proto.Request{Type: proto.Key, Key: key}
}

// RunCangjie 用同一份案例檢查倉頡鍵盤。Go 引擎（core/session）與 C 引擎（internal/nativecheck）都跑這一份，
// 兩邊的行為因此保持一致。open 建立一個倉頡排列的新輸入框，回傳它處理請求的函式。
func RunCangjie(t *testing.T, open func(*testing.T, CangjieOptions) func(proto.Request) proto.Snapshot) {
	for _, c := range cangjieCases {
		t.Run(c.name, func(t *testing.T) {
			handle := open(t, c.opt)
			for _, step := range c.steps {
				var commit string
				var snap proto.Snapshot
				for key := range strings.FieldsSeq(step.keys) {
					snap = handle(cangjieRequest(key))
					commit += snap.Commit
					checkCangjiePreedit(t, key, snap)
				}
				if got := cangjieView(commit, snap); got != step.want {
					t.Fatalf("%s：\n得到 %s\n應為 %s", step.keys, got, step.want)
				}
			}
		})
	}
}

// checkCangjiePreedit：倉頡的組字區只會有打到一半的碼，要標成未完成（失焦時不送出），游標在最後。
func checkCangjiePreedit(t *testing.T, key string, s proto.Snapshot) {
	t.Helper()
	if n := len([]rune(s.Text())); s.Cursor.Rune != n || s.Cursor.UTF16 != n {
		t.Fatalf("%s：%q 的游標在 %+v", key, s.Text(), s.Cursor)
	}
	if s.Mode == proto.ModeEnglish {
		return
	}
	if s.Text() == "*" && s.Candidates != nil {
		return // 字面的星號，等著符號選單選好一起送出
	}
	for _, seg := range s.Preedit {
		if len(s.Preedit) != 1 || seg.Style != proto.StylePending || !seg.Unfinished {
			t.Fatalf("%s：組字區 %+v", key, s.Preedit)
		}
	}
}

// CangjieLookupWords 是查碼候選案例的詞庫：碼表沒有的字、不只一個字的詞與自動修正用的錯誤讀音都不該列出。
func CangjieLookupWords() (*lexicon.Mem, *lm.Mem) {
	lex, sys := lexicon.NewMem(), lm.NewMem()
	add := func(word string, p float64, correction bool) {
		lex.Add(lexicon.Entry{Surface: word, Reading: zhuyin.ParseReading("ㄕˋ"), PRW: 1, Correction: correction})
		sys.SetUni(word, p)
	}
	for i, char := range []rune("是事市式世示視試室勢適釋") {
		add(string(char), 0.02-0.001*float64(i), false)
	}
	add("😀", 0.03, false)
	add("世事", 0.03, false)
	add("我", 0.03, true)
	return lex, sys
}

// RunCangjieLookup 用同一份案例檢查兩個引擎查碼列出的字與翻頁。open 以 CangjieLookupWords 建立輸入框。
func RunCangjieLookup(t *testing.T, handle func(proto.Request) proto.Snapshot) {
	list := func(s proto.Snapshot) string {
		var out []string
		if s.Candidates != nil {
			for _, it := range s.Candidates.Items {
				out = append(out, it.Text+it.Note)
			}
		}
		return strings.Join(out, " ")
	}
	var snap proto.Snapshot
	for _, step := range []struct{ keys, want string }{
		{"* * g 4", "是日一卜人 amyo 事十中中弓 jlln 市卜中月 ylb 式戈心一 ipm 世心廿 pt 示一一火 mmf 視戈火月山山 ifbuu 試卜口戈心一 yripm 室十一戈土 jmig 勢土戈大尸 giks"},
		{"PageDown", "適卜卜金月 yycb 釋竹木田中十 hdwlj"},
	} {
		for key := range strings.FieldsSeq(step.keys) {
			snap = handle(cangjieRequest(key))
		}
		if got := list(snap); got != step.want {
			t.Errorf("%s：\n得到 %s\n應為 %s", step.keys, got, step.want)
		}
	}
	if snap = handle(cangjieRequest("2")); snap.Commit != "釋" || len(snap.Notices) != 1 {
		t.Errorf("第二頁選字：%q %q", snap.Commit, snap.Notices)
	}
}

var cangjieCases = []cangjieCase{
	{name: "常用字", steps: []cangjieStep{
		{"o n f", "人弓火 [1你]"}, {"Space", "你⏎"},
		{"h q i Space", "我⏎"}, {"h a p i Space", "的⏎"}, {"w i r m Space", "國⏎"},
	}},
	{name: "選字", steps: []cangjieStep{
		{"h q i", "竹手戈 [1我] 2牫"},
		{"2", "牫⏎"},
		{"h q i Down", "竹手戈 1我 [2牫]"}, {"Space", "牫⏎"},
		{"h q i Down Down", "竹手戈 [1我] 2牫"}, // 到底時繞回第一個，同符號選單
		{"@select:1", "牫⏎"},
		{"h q i @select:9", "竹手戈 [1我] 2牫 沒有這個候選"},
		{"5", "竹手戈 [1我] 2牫"}, {"KP2", "牫⏎"},
	}},
	{name: "翻頁", steps: []cangjieStep{
		{"z c", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 0お 1/9"},
		{"PageDown Down", "重金 1か [2が] 3き 4ぎ 5く 6ぐ 7け 8げ 9こ 0ご 2/9"},
		{"Right Right", "重金 [1た] 2だ 3ち 4ぢ 5っ 6つ 7づ 8て 9で 0と 4/9"}, {"Left", "重金 [1さ] 2ざ 3し 4じ 5す 6ず 7せ 8ぜ 9そ 0ぞ 3/9"}, {"End", "重金 1ゑ 2を [3ん] 9/9"}, {"PageDown", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 0お 1/9"}, {"PageUp", "重金 [1ゑ] 2を 3ん 9/9"}, {"Home", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 0お 1/9"},
		{"@page:2", "重金 [1さ] 2ざ 3し 4じ 5す 6ず 7せ 8ぜ 9そ 0ぞ 3/9"}, {"@page:99", "重金 [1さ] 2ざ 3し 4じ 5す 6ず 7せ 8ぜ 9そ 0ぞ 3/9"}, {"3", "し⏎"},
	}},
	{name: "編輯", steps: []cangjieStep{
		{"o n f Backspace", "人弓 [1乞] 2亿 3亇 4㐈"}, {"@backspace", "人 [1人]"}, {"ShiftBackspace", ""},
		{"Backspace", "↩"},
		{"o n f Escape", ""}, {"Escape", "↩"},
		{"o n f Enter", "onf⏎"}, {"Enter", "↩"},
		{"o n f Delete", "人弓火 [1你]"},
	}},
	{name: "打不出字的碼", steps: []cangjieStep{
		{"o n f z", "人弓火 [1你] ♪"}, {"Space", "你⏎"},
		{"m m m m m m", "一一一一 [1㠭] 2亖 ♪"}, {"Escape", ""},
		{"x", "難"}, {"Space", "難 ♪"}, {",", "難 ♪"}, {"Down", "難 ♪"},
	}},
	{name: "萬用字元", steps: []cangjieStep{
		{"h * i", "竹＊戈 [1的] 2我 3鬼 4么 5私 6丢 7箋 8凡 9筏 0牫 1/15"}, {"@select:3", "么⏎ 么：竹戈 hi"},
		{"h q * i", "竹手＊戈 [1我] 2牫 3筹 4特 5牴 6牣 7犠 8牳 9㸹 0㹗 1/2"}, {"2", "牫⏎ 牫：竹手戈 hqi"},
		{"h q * i Space", "我⏎ 我：竹手戈 hqi"},
		{"o * f PageDown", "人＊火 [1伓] 2伱 3燞 4钬 5無 6缹 7儑 8僞 9傺 0僸 2/10"}, {"Down Space", "伱⏎ 伱：人人火 oof"},
		{"h q * i ,", "我，⏎ 我：竹手戈 hqi"},
		{"h q i Space", "我⏎"}, // 直接打碼不提示
	}},
	{name: "只有萬用字元", steps: []cangjieStep{
		{"* q i", "＊手戈 [1我] 2找 3払 4扩 5牫 6螣 7鋨 8涐 9俄 0哦 1/4"}, {"Escape", ""},
		{"h * *", "竹＊ [1的] 2我 3先 4反 5竹 6丿 7白 8乊 9禾 0夂 1/232 ♪"}, {"Escape", ""}, // 只有單獨兩個 * 才是查碼
		{"* Backspace", ""}, {"* Enter", "*⏎"}, {"h * i Enter", "h*i⏎"}, {"KP*", "↩"},
	}},
	{name: "猜字開著時查碼", opt: CangjieOptions{Guess: true}, steps: []cangjieStep{
		{"* * j i 3", "查ㄨㄛˇ [1我（竹手戈 hqi）]"}, {"1", "我⏎ 我：竹手戈 hqi"},
		{"* * z", "查ㄈ"}, {"Escape", ""}, {"o n f z Escape * * j i 3 Space", "我⏎ 我：竹手戈 hqi"}, // 猜過之後照樣查碼
		{"* * 3", "查 ♪"}, {"Space", "查 ♪"}, {"*", "查 ♪"}, {"Escape", ""},
		{"o n f z", "人弓火 [1你] 2㲵 3氣 4氮 ♪"}, {"2", "㲵⏎ 㲵：人弓火月 onfb"},
	}},
	{name: "用注音查碼", steps: []cangjieStep{
		{"*", "＊"}, {"*", "查"}, {"j i", "查ㄨㄛ"}, {"3", "查ㄨㄛˇ [1我（竹手戈 hqi）]"}, {"1", "我⏎ 我：竹手戈 hqi"},
		{"* * 2 k 7 Space", "的⏎ 的：竹日心戈 hapi、竹日心一 hapm"},
		{"* * v u Space", "查ㄒㄧ [1西（一金田 mcw）]"}, {"Enter", "西⏎ 西：一金田 mcw"}, // 一聲是空白
		{"* * i j 3 @select:0", "我⏎ 我：竹手戈 hqi"}, {"* * j i 3 KP1", "我⏎ 我：竹手戈 hqi"},
		{"h q i Space", "我⏎"}, // 之後照常打碼，不提示
	}},
	{name: "查碼的同音字", steps: []cangjieStep{
		{"* * g 4", "查ㄕˋ [1是（日一卜人 amyo）] 2世（心廿 pt）"}, {"Down", "查ㄕˋ 1是（日一卜人 amyo） [2世（心廿 pt）]"},
		{"Space", "世⏎ 世：心廿 pt"},
		{"* * g 4 @close", "查ㄕˋ"}, {"2", "世⏎ 世：心廿 pt"}, // 宿主關過候選窗時重開
	}},
	{name: "查碼的編輯", steps: []cangjieStep{
		{"* * j i 3 Backspace", "查ㄨㄛ"}, {"@backspace", "查ㄨ"}, {"ShiftBackspace", "查"}, {"Backspace", ""}, {"Backspace", "↩"},
		{"* * g 4 Backspace Backspace j i 3 Space", "我⏎ 我：竹手戈 hqi"},
		{"* * j i 3 Escape", ""}, {"* * j Escape", ""}, {"* * Escape", ""}, {"Escape", "↩"},
		{"* * j i 3 Backspace Escape * *", "查"}, {"Escape", ""}, // 上次的注音不留下來
		{"* * j Delete", "查ㄨ"}, {"Escape", ""},
	}},
	{name: "查碼不收的按鍵", steps: []cangjieStep{
		{"* *", "查"}, {"3", "查 ♪"}, {"Space", "查 ♪"}, {"*", "查 ♪"}, {"A", "查 ♪"}, {"Enter", "查 ♪"}, {"Tab", "查 ♪"}, {"Down", "查 ♪"}, {"KP1", "查 ♪"}, {"=", "查 ♪"}, {"`", "查 ♪"},
		{"j i 4", "查ㄨㄛ ♪"}, {"3", "查ㄨㄛˇ [1我（竹手戈 hqi）]"}, // 沒有字的讀音不收聲調
		{"j", "查ㄨㄛˇ [1我（竹手戈 hqi）] ♪"}, {",", "查ㄨㄛˇ [1我（竹手戈 hqi）] ♪"}, {"5", "查ㄨㄛˇ [1我（竹手戈 hqi）]"},
		{"Delete", "查ㄨㄛˇ [1我（竹手戈 hqi）]"}, {"Tab", "查ㄨㄛˇ [1我（竹手戈 hqi）]"}, {"KP*", "查ㄨㄛˇ [1我（竹手戈 hqi）]"},
	}},
	{name: "查碼時切換與失焦", steps: []cangjieStep{
		{"* * j i @toggle", ""}, {"a", "↩"}, {"@toggle", ""}, {"* * j i 3 @commit", ""}, {"* * j i 3 @cancel", ""},
		{"* * j @capslock:on", ""}, {"@capslock:off", ""}, {"h q i Space", "我⏎"},
	}},
	{name: "查碼：每頁九個、選字鍵是字母", opt: CangjieOptions{PageSize9: true, SelectionKeys: "asdfghjkl"}, steps: []cangjieStep{
		{"* * g 4 a", "查ㄕˋ [1是（日一卜人 amyo）] 2世（心廿 pt） ♪"}, {"0", "查ㄕˋ [1是（日一卜人 amyo）] 2世（心廿 pt） ♪"}, {"2", "世⏎ 世：心廿 pt"},
	}},
	{name: "查碼：輸出簡體字", opt: CangjieOptions{Simplified: true}, steps: []cangjieStep{
		{"* * e j i 6", "查ㄍㄨㄛˊ [1國（田戈口一 wirm）]"}, {"Space", "国⏎ 國：田戈口一 wirm"},
	}},
	{name: "字面的星號", steps: []cangjieStep{
		{"* 3", "*3⏎"}, {"* 1 0", "*1⏎ ↩"}, {"* Space", "*⏎"}, {"* ,", "*，⏎"}, {"* (", "*（⏎"}, {"* /", "*/⏎"}, {"* A", "*A⏎"},
		{"* KP3", "*3⏎"}, {"* KP*", "**⏎"}, {"* 1 h q i Space", "*1我⏎"},
		{"* = Escape", "*⏎"}, {"* ` Escape", "*⏎"}, // 符號選單照開，關掉後留下 *
		{"* Down", "＊ ♪"}, {"Escape", ""},
	}},
	{name: "萬用字元打不出字", steps: []cangjieStep{
		{"h q i * z", "竹手戈＊ [1我] 2牫 3犙 4牻 5犥 6犏 7㸻 8㹑 ♪"}, // 碼最多五鍵，之後不會再有字
		{"Backspace Backspace", "竹手 [1牛] 2牜 3龵"}, {"Escape", ""},
		{"m m m m * m", "一一一一＊ [1亖] 2㠭 ♪"},
	}},
	{name: "打錯碼時猜字：有鍵不收", opt: CangjieOptions{Guess: true}, steps: []cangjieStep{
		{"o n f", "人弓火 [1你]"}, // 打對的碼不猜
		{"z", "人弓火 [1你] 2㲵 3氣 4氮 ♪"}, {"2", "㲵⏎ 㲵：人弓火月 onfb"},
		{"o n f z Space", "你⏎"}, {"o n f z ,", "你，⏎"}, // 碼本身的字在前，選它不提示
		{"o n f z Down ,", "㲵，⏎ 㲵：人弓火月 onfb"},
		{"h q x i", "竹手戈 [1我] 2牫 3㦼 4筹"}, {"Space", "我⏎"}, // 響鈴後補對的鍵
		{"m m m m m m m", "一一一一 [1㠭] 2亖 ♪"}, {"Escape", ""},
		{"o n f z q", "人弓火 [1你] ♪"}, {"Escape", ""}, // 錯兩鍵就猜不到
	}},
	{name: "打錯碼時猜字：編輯", opt: CangjieOptions{Guess: true}, steps: []cangjieStep{
		{"o n f z Backspace", "人弓 [1乞] 2亿 3亇 4㐈"}, {"f", "人弓火 [1你]"}, // 刪一碼就忘掉不收的鍵
		{"z @backspace f", "人弓火 [1你]"}, {"Escape", ""}, {"o n f", "人弓火 [1你]"},
		{"z Enter", "onf⏎"}, {"o n f", "人弓火 [1你]"},
		{"z @close", "人弓火"}, {"Down", "人弓火 1你 [2㲵] 3氣 4氮"}, {"Escape", ""},
		{"o n f z @toggle @toggle o n f", "人弓火 [1你]"}, {"z @commit", ""}, {"o n f", "人弓火 [1你]"},
	}},
	{name: "打錯碼時猜字：碼沒有字", opt: CangjieOptions{Guess: true}, steps: []cangjieStep{
		{"x", "難"}, {",", "難 ♪"}, {"Down", "難 ♪"}, // 只有空白列出猜測
		{"Space", "難 [1中] 2女 3金 4木 5尸 6曰 7丿 8臼 9、 0乂 1/4 ♪"}, {"Space", "中⏎ 中：中 l"},
		{"x Space q", "難手"}, {"Escape", ""}, // 接著打字母就照新的碼
		{"x Space Down Space", "女⏎ 女：女 v"},
	}},
	{name: "打錯碼時猜字：萬用字元不猜", opt: CangjieOptions{Guess: true}, steps: []cangjieStep{
		{"h q i * z", "竹手戈＊ [1我] 2牫 3犙 4牻 5犥 6犏 7㸻 8㹑 ♪"}, {"Escape", ""},
		{"o n f z *", "人弓火＊ [1你] 2氣 3氮 4㲵"}, {"Escape", ""}, {"* Down", "＊ ♪"}, {"Escape", ""},
		{"a n y g v q * 2", "闥⏎ 闥：日弓卜土手 anygq"}, // 不收的 * 不影響已經列出的猜測
	}},
	{name: "標點", steps: []cangjieStep{
		{",", "，⏎"}, {".", "。⏎"}, {";", "；⏎"}, {"<", "，⏎"}, {"?", "？⏎"}, {"[", "「⏎"}, {"'", "、⏎"},
		{"o n f ,", "你，⏎"}, {"h q i Down .", "牫。⏎"},
	}},
	{name: "交還應用程式的按鍵", steps: []cangjieStep{
		{"1", "↩"}, {"/", "↩"}, {"@", "↩"}, {"-", "↩"}, {"Space", "↩"}, {"Tab", "↩"}, {"Left", "↩"}, {"A", "↩"}, {"KP1", "↩"},
		{"o Tab", "人 [1人]"}, {"A", "人 [1人]"}, {"/", "人 [1人]"},
	}},
	{name: "符號與 Emoji 選單", steps: []cangjieStep{
		{"`", "[1，] 2、 3。 4？ 5！ 6： 7； 8…… 9—— 0～ 1/7"}, {"4", "？⏎"},
		{"` a", "[1？]"}, {"Escape", ""}, // 選單開著時字母不是倉頡碼
		{"= =", "=⏎"}, {"= 2", "😀⏎"},
		{"o n f =", "人弓火 [1你]"},
	}},
	{name: "切換與失焦", steps: []cangjieStep{
		{"o n @toggle", ""}, {"a", "↩"}, {"@toggle", ""},
		{"o n f @commit", ""}, {"o n f @cancel", ""},
		{"o n f @capslock:on", ""}, {"@capslock:off", ""},
		{"o n f @candidates", "人弓火 [1你]"}, {"@close", "人弓火"}, {"Space", "你⏎"},
		{"h q i @cursor:0", "竹手戈 [1我] 2牫"},
	}},
	{name: "每頁九個", opt: CangjieOptions{PageSize9: true}, steps: []cangjieStep{
		{"z c 0", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 1/10"}, {"PageDown 9", "げ⏎"},
	}},
	{name: "選字鍵是字母", opt: CangjieOptions{SelectionKeys: "asdfghjkl;"}, steps: []cangjieStep{
		{"a", "日 [1日] 2曰"}, {"a", "日日 [1昌] 2昍"}, {"2", "昍⏎"}, {"a ;", "日；⏎"},
	}},
	{name: "多排候選", opt: CangjieOptions{Columns: 5}, steps: []cangjieStep{
		{"z c Right Down", "重金 1ぁ 2あ 3ぃ 4い 5ぅ 6う [7ぇ] 8え 9ぉ 0お 1/9"}, {"Left Up", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 0お 1/9"},
	}},
	{name: "字母選字鍵不影響多排候選", opt: CangjieOptions{SelectionKeys: "1234qweras", Columns: 5}, steps: []cangjieStep{
		{"z c Down", "重金 1ぁ 2あ 3ぃ 4い 5ぅ [6う] 7ぇ 8え 9ぉ 0お 1/9"},
	}},
	{name: "左手兩排選字鍵打碼時仍用數字、每排五個", opt: CangjieOptions{PageSize8: true, SelectionKeys: "qwerasdfzx", Columns: 5}, steps: []cangjieStep{
		{"z c Down", "重金 1ぁ 2あ 3ぃ 4い 5ぅ [6う] 7ぇ 8え 1/11"},
	}},
	{name: "輸出簡體字", opt: CangjieOptions{Simplified: true}, steps: []cangjieStep{
		{"w i r m", "田戈口一 [1國] 2㽣"}, {"Space", "国⏎"},
	}},
	{name: "隱藏罕用字", opt: CangjieOptions{HideRare: true}, steps: []cangjieStep{
		{"h q i", "竹手戈 [1我]"}, {"2", "竹手戈 [1我]"}, {"Tab", "竹手戈 [1我] 2牫"}, {"Tab", "竹手戈 [1我] 2牫"}, {"2", "牫⏎"},
		{"Tab", "↩"}, // 沒在打碼時 Tab 交還應用程式
		{"h q i Tab Space", "我⏎"}, {"h q i Tab Backspace i", "竹手戈 [1我]"}, {"Escape", ""},
		{"e e e", "水水水 [1淼] 2叒"}, {"Down Tab", "水水水 1淼 [2叒] 3渁 4㴇"}, {"@close", "水水水"}, {"Tab", "水水水 [1淼] 2叒 3渁 4㴇"}, {"Escape", ""},
		{"y r p", "卜口心 [1訫] 2㤐 3䚰"}, {"Tab", "卜口心 [1訫] 2㤐 3䚰"}, {"Escape", ""}, // 只有罕用字時照列
		{"z c", "重金 [1ぁ] 2あ 3ぃ 4い 5ぅ 6う 7ぇ 8え 9ぉ 0お 1/9"}, {"Escape", ""},
		{"h q * i", "竹手＊戈 [1我] 2特 3牴 4牣 5犠 6牳"}, {"Tab", "竹手＊戈 [1我] 2特 3牴 4牣 5犠 6牳 7牫 8筹 9㸹 0㹗 1/2"}, {"7", "牫⏎ 牫：竹手戈 hqi"},
	}},
	{name: "隱藏罕用字與猜字同時開", opt: CangjieOptions{HideRare: true, Guess: true}, steps: []cangjieStep{
		{"h q z", "竹手 [1我] 2牛 3牜 4龵 5乕 6筙 7牡 8牫 9生 0失 1/2 ♪"}, {"Tab", "竹手 [1我] 2牛 3牜 4龵 5乕 6筙 7牡 8牫 9生 0失 1/2"}, // 猜測清單不收起罕用字，Tab 不展開
	}},
	{name: "Shift＋符號打半形", opt: CangjieOptions{ShiftHalfwidth: true}, steps: []cangjieStep{
		{",", "，⏎"}, {"<", "↩"}, {"?", "↩"}, {"o n f <", "你<⏎"}, {"o n f ,", "你，⏎"},
	}},
	{name: "所有符號鍵打半形", opt: CangjieOptions{ShiftHalfwidth: true, AllHalfwidth: true}, steps: []cangjieStep{
		{",", "↩"}, {"o n f ,", "你,⏎"}, {"o n f [", "你[⏎"},
	}},
}
