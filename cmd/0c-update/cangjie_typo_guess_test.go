package main

import "testing"

// 「打錯碼時猜字」經 settings --json 給設定程式；引擎載入的值不同時標示待套用，舊引擎沒回報時不猜。
func TestCangjieTypoGuessContractReportsPending(t *testing.T) {
	base := t.TempDir()
	writeSettings(t, base, `{"keyboard_layout":"cangjie","cangjie_typo_guess":false}`)
	for _, tc := range []struct{ runtime, want string }{{"true", "on"}, {"false", "off"}, {"", ""}} {
		v, ok := runningValues(map[string]string{"cangjie_typo_guess": tc.runtime})["cangjie-typo-guess"]
		if v != tc.want || ok != (tc.runtime != "") {
			t.Fatalf("runtime %q: %q %v", tc.runtime, v, ok)
		}
		doc := buildSettingsDoc(base, modelStatusDial(map[string]string{"cangjie_typo_guess": tc.runtime}, true))
		it := item(t, doc, "cangjie-typo-guess")
		if it.Value != "off" || it.Default != "on" || it.Pending != (tc.runtime == "true") || (it.Running != nil) != ok {
			t.Fatalf("pending contract: %+v", it)
		}
	}
}
