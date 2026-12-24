package settings

import (
	"path/filepath"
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
	unused := map[string]bool{"mixed-input": true, "toneless": true, "punctuation": true,
		"right-accepts-rewrite": true, "candidate-cursor": true, "advance-after-select": true}
	for _, p := range fuzzy.Pairs() {
		unused["fuzzy-"+p.ID()] = true
	}
	// 空白選字與 Esc 清碼在倉頡固定是開的：畫成開啟、不能改，設定檔的值保留。聯想的開關可以改。
	fixed := map[string]bool{"space-selects": true, "esc-clear": true}
	values := map[string]string{}
	for _, it := range s.Items() {
		values[it.Key] = it.Value
		if fixed[it.Key] {
			if !it.Disabled || it.Effective != "on" || it.DisabledBy != "keyboard-layout" || it.DisabledReason != cangjieFixedReason {
				t.Errorf("%s 應顯示固定開啟：%+v", it.Key, it)
			}
			continue
		}
		if it.Key == "chinese-completion" && it.Description != cangjieCompletionDescription {
			t.Errorf("倉頡的聯想開關說明：%q", it.Description)
		}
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

// 「隱藏罕用字」預設開，只在倉頡三代時列出；值存得回 settings.json。
func TestCangjieHideRare(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	s, err := Load(path)
	if err != nil || !s.CangjieHideRare {
		t.Fatalf("預設開啟：%+v %v", s, err)
	}
	for _, l := range []string{LayoutStandard, LayoutETen, LayoutHsu, LayoutPinyin, LayoutXiaohe, LayoutCangjie} {
		if err := s.Set("keyboard-layout", l); err != nil {
			t.Fatal(err)
		}
		listed := false
		for _, it := range s.Items() {
			if it.Key != "cangjie-hide-rare" {
				continue
			}
			listed = true
			if it.Disabled || it.Value != "on" || it.Default != "on" {
				t.Errorf("%s：%+v", l, it)
			}
		}
		if listed != (l == LayoutCangjie) {
			t.Errorf("%s：有沒有列出 %v", l, listed)
		}
	}
	for _, value := range []string{"off", "on"} {
		if err := s.Set("cangjie-hide-rare", value); err != nil {
			t.Fatal(err)
		}
		if err := Save(path, s); err != nil {
			t.Fatal(err)
		}
		if s, err = Load(path); err != nil || s.CangjieHideRare != (value == "on") {
			t.Fatalf("%s 讀回：%v %v", value, s.CangjieHideRare, err)
		}
	}
}

// 「依前文選字」關著時引擎不記送出的字，聯想開關反灰、指向那一項。
func TestCangjieCompletionNeedsDocumentContext(t *testing.T) {
	s := Default()
	s.DocumentContext = false
	if err := s.Set("keyboard-layout", LayoutCangjie); err != nil {
		t.Fatal(err)
	}
	for _, it := range s.Items() {
		if it.Key == "chinese-completion" && (!it.Disabled || it.DisabledReason != cangjieContextReason || it.DisabledBy != "document-context") {
			t.Fatalf("聯想開關：%+v", it)
		}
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
