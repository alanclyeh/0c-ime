package main

import "testing"

// 「隱藏罕用字」經 settings --json 給設定程式；引擎載入的值不同時標示待套用，引擎沒回報時（其他排列、舊引擎）不猜。
func TestCangjieHideRareContractReportsPending(t *testing.T) {
	base := t.TempDir()
	writeSettings(t, base, `{"keyboard_layout":"cangjie","cangjie_hide_rare":false}`)
	for _, tc := range []struct{ runtime, want string }{{"true", "on"}, {"false", "off"}, {"", ""}} {
		info := map[string]string{"keyboard_layout": "cangjie", "cangjie_hide_rare": tc.runtime}
		v, ok := runningValues(info)["cangjie-hide-rare"]
		if v != tc.want || ok != (tc.runtime != "") {
			t.Fatalf("runtime %q: %q %v", tc.runtime, v, ok)
		}
		it := item(t, buildSettingsDoc(base, modelStatusDial(info, true)), "cangjie-hide-rare")
		if it.Value != "off" || it.Default != "on" || it.Disabled || it.Pending != (tc.runtime == "true") || (it.Running != nil) != ok {
			t.Fatalf("pending contract: %+v", it)
		}
	}
	if o, err := parseSetArgs([]string{"cangjie-hide-rare", "off", "-apply", "-json"}); err != nil || len(o.pairs) != 1 || !o.apply {
		t.Fatalf("%+v %v", o, err)
	}
}
