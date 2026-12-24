package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 「打錯碼時猜字」預設開（舊的設定檔沒有這一欄時也是），關閉後存得回來，其他排列時照樣保留。
func TestCangjieTypoGuessDefaultsOnAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(`{"schema":1,"keyboard_layout":"cangjie"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || !s.CangjieTypoGuess {
		t.Fatalf("缺欄位時要是開：%v", err)
	}
	for _, kv := range [][2]string{{"cangjie-typo-guess", "off"}, {"keyboard-layout", LayoutStandard}} {
		if err := s.Set(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), `"cangjie_typo_guess": false`) {
		t.Fatalf("存檔：%s", b)
	}
	if back, err := Load(path); err != nil || back.CangjieTypoGuess {
		t.Fatalf("讀回要是關：%v", err)
	}
	if err := s.Set("cangjie-typo-guess", "maybe"); err == nil {
		t.Fatal("只收 on 與 off")
	}
}

// 只有倉頡三代列出這一項；命令列在其他排列時仍可以設定。
func TestCangjieTypoGuessListedOnlyForCangjie(t *testing.T) {
	for _, layout := range []string{LayoutStandard, LayoutETen, LayoutHsu, LayoutPinyin, LayoutXiaohe, LayoutCangjie} {
		s := Default()
		if err := s.Set("keyboard-layout", layout); err != nil {
			t.Fatal(err)
		}
		listed := false
		for _, it := range s.Items() {
			if it.Key == "cangjie-typo-guess" {
				listed = true
				if it.Disabled || it.Value != "on" || it.Default != "on" {
					t.Errorf("%+v", it)
				}
			}
		}
		if listed != (layout == LayoutCangjie) {
			t.Errorf("%s：有沒有列出是 %v", layout, listed)
		}
		if v, ok := s.Value("cangjie-typo-guess"); !ok || v != "on" {
			t.Errorf("%s：命令列讀到 %q %v", layout, v, ok)
		}
	}
}
