package settings

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/core/fuzzy"
)

// 倉頡三代：不作用的設定反灰、指出原因，值保留；換回標準排列就照舊。
func TestCangjieDisablesWhatItDoesNotUse(t *testing.T) {
	s := Default()
	s.MixedInput, s.Toneless, s.SpaceSelects = true, true, false
	if err := s.Set("keyboard-layout", LayoutCangjie); err != nil {
		t.Fatal(err)
	}
	// 清單另外寫一份，不跟 cangjieUnused 比：漏列或多列都要看得出來。
	unused := map[string]bool{"mixed-input": true, "toneless": true, "space-selects": true, "punctuation": true, "document-context": true,
		"chinese-completion": true, "right-accepts-rewrite": true, "candidate-cursor": true, "advance-after-select": true, "esc-clear": true}
	for _, p := range fuzzy.Pairs() {
		unused["fuzzy-"+p.ID()] = true
	}
	values := map[string]string{}
	for _, it := range s.Items() {
		values[it.Key] = it.Value
		if want := unused[it.Key]; want != it.Disabled && it.Key != "start-mode" && it.Key != "shift-tap-ms" {
			t.Errorf("%s：disabled=%v，應為 %v（%s）", it.Key, it.Disabled, want, it.DisabledReason)
		}
		if unused[it.Key] && (it.DisabledReason != cangjieReason || it.DisabledBy != "keyboard-layout") {
			t.Errorf("%s 的停用原因：%+v", it.Key, it)
		}
	}
	if values["mixed-input"] != "on" || values["toneless"] != "on" || values["space-selects"] != "off" {
		t.Fatalf("停用時保留使用者的值：%v", values)
	}
	if err := s.Set("keyboard-layout", LayoutStandard); err != nil {
		t.Fatal(err)
	}
	if r := s.disabledReason("toneless"); r != "" {
		t.Fatalf("換回標準排列後不打聲調照舊：%q", r)
	}
}

// 只支援標準排列的輸入習慣開著時不能改成倉頡：說明要去換輸入習慣；照著做就選得成。
func TestCangjieRefusedByInputStyleSaysWhatToDo(t *testing.T) {
	s := Default()
	if err := s.ProfileAction("select", "microsoft", ""); err != nil {
		t.Fatal(err)
	}
	err := s.Set("keyboard-layout", LayoutCangjie)
	if err == nil || !strings.Contains(err.Error(), "請先在「輸入習慣」選用「靈犀注音」") || s.KeyboardLayout != LayoutStandard {
		t.Fatalf("%v（排列 %s）", err, s.KeyboardLayout)
	}
	if err := s.ProfileAction("select", "0c", ""); err != nil {
		t.Fatal(err)
	}
	if name := s.ActiveProfile().Name; name != "靈犀注音" {
		t.Fatalf("說明裡的名稱和畫面不同：%s", name)
	}
	if err := s.Set("keyboard-layout", LayoutCangjie); err != nil {
		t.Fatal(err)
	}
}

// 存檔讀回仍是倉頡；候選窗空白鍵的規則不限制排列（同漢語拼音），其他風格規則照樣只支援標準排列。
func TestCangjieRoundTripAndStyles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := Default()
	if err := s.ProfileAction("copy", "0c", "倉頡"); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"style-candidate-space", "select"}, {"keyboard-layout", LayoutCangjie}} {
		if err := s.Set(kv[0], kv[1]); err != nil {
			t.Fatalf("%s=%s：%v", kv[0], kv[1], err)
		}
	}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil || back.ReadOnly() || back.KeyboardLayout != LayoutCangjie || back.ProfileRules().CandidateSpace != "select" {
		t.Fatalf("讀回：%+v %v", back, err)
	}
	if err := back.Set("style-tab", "cycle"); err == nil {
		t.Fatal("倉頡時其他風格規則應被拒絕")
	}
}
