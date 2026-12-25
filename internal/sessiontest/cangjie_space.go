package sessiontest

import (
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/proto"
)

// spaceStep 依序送出 keys（寫法同 cangjieStep），第一個請求帶外殼讀到的游標前一個字類別 left（空字串是沒讀），
// private 時每個請求都是私密欄位。commit 是這些請求送出的全部文字；passed 是最後一個按鍵交還應用程式。
type spaceStep struct {
	left, keys, commit string
	passed             bool
}

var cangjieSpaceCases = []struct {
	name                                 string
	latin, digits, private, autocomplete bool
	steps                                []spaceStep
}{
	{"英文之後打中文", true, false, false, false, []spaceStep{{"latin", "h q i Space", " 我", false}}},
	{"中文之後在英文模式打英文", true, false, false, false, []spaceStep{
		{"", "@mode:on", "", false}, {"han", "a", " a", false}, {"latin", "b", "", true}}},
	{"大寫字母", true, false, false, false, []spaceStep{{"", "@mode:on", "", false}, {"han", "A", " A", false}}},
	{"中文模式沒組字時交還的數字", false, true, false, false, []spaceStep{{"han", "5", " 5", false}}},
	{"數字鍵盤", true, true, false, false, []spaceStep{{"han", "KP5", " 5", false}}},
	{"數字之後打中文", true, true, false, false, []spaceStep{{"digit", "h q i Space", " 我", false}}},
	{"只補英文時數字旁不補", true, false, false, false, []spaceStep{
		{"digit", "h q i Space", "我", false}, {"han", "5", "", true}}},
	{"只開數字時英文旁不補", false, true, false, false, []spaceStep{
		{"latin", "h q i Space", "我", false}, {"", "@mode:on", "", false}, {"han", "a", "", true}}},
	{"中文接中文、已有空格或標點", true, true, false, false, []spaceStep{
		{"han", "h q i Space", "我", false}, {"other", "h q i Space", "我", false},
		{"", "@mode:on", "", false}, {"other", "a", "", true}}},
	{"不知道前一個字", true, true, false, false, []spaceStep{
		{"", "h q i Space", "我", false}, {"unheard", "h q i Space", "我", false},
		{"", "@mode:on", "", false}, {"", "a", "", true}}},
	{"上一次的回報不沿用", true, false, false, false, []spaceStep{
		{"latin", "h q i Escape", "", false}, {"", "h q i Space", "我", false}}},
	{"沿用開始組字時的回報", true, false, false, false, []spaceStep{
		{"latin", "h", "", false}, {"han", "q i Space", " 我", false}}},
	{"英文模式的空白、Enter 與標點照舊交還", true, true, false, false, []spaceStep{
		{"", "@mode:on", "", false}, {"han", "Space", "", true}, {"han", "Enter", "", true}, {"han", ",", "", true}}},
	{"英文自動補字留著的字，送出時一起補", true, false, false, true, []spaceStep{
		{"", "@mode:on", "", false}, {"han", "h e l l o", "", false}, {"", "Space", " hello", true}}},
	{"私密欄位", true, true, true, false, []spaceStep{
		{"latin", "h q i Space", "我", false}, {"", "@mode:on", "", false}, {"han", "a", "", true}}},
	{"設定關閉", false, false, false, false, []spaceStep{
		{"latin", "h q i Space", "我", false}, {"", "@mode:on", "", false}, {"han", "a", "", true}}},
}

// RunCangjieSpace 跑「自動加空格」跨越中英切換的案例。
func RunCangjieSpace(t *testing.T, open func(t *testing.T, latin, digits, autocomplete bool) func(proto.Request) proto.Snapshot) {
	for _, c := range cangjieSpaceCases {
		t.Run(c.name, func(t *testing.T) {
			handle := open(t, c.latin, c.digits, c.autocomplete)
			for _, step := range c.steps {
				var commit string
				var snap proto.Snapshot
				for i, key := range strings.Fields(step.keys) {
					r := cangjieRequest(key)
					r.Private = c.private
					if i == 0 {
						r.LeftClass = step.left
					}
					snap = handle(r)
					commit += snap.Commit
				}
				if commit != step.commit || !snap.Handled != step.passed {
					t.Fatalf("%s（游標前 %q）：送出 %q 交還 %v，要 %q %v", step.keys, step.left, commit, !snap.Handled, step.commit, step.passed)
				}
			}
		})
	}
}
