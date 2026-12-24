package autoupdate

import (
	"testing"
	"time"
)

// 沒有更新來源的版本照常跑排程（引擎靠它常駐），但不當成連線失敗：不退避、不記歷史、不通知，也不說已是最新。
func TestNoSourceIsNotAFailure(t *testing.T) {
	p := &fakePlatform{installed: "0.9.6-dev.2", running: "0.9.6-dev.2", fetchErr: ErrNoSource,
		cond: Conditions{Idle: time.Hour, IdleKnown: true}}
	co, clk := newCoordinator(t, p)
	for i := 0; i < 3; i++ {
		s := run(t, co)
		if s.CheckFailures != 0 || len(s.History) != 0 || !s.NextCheck.After(clk.now()) {
			t.Fatalf("第 %d 次：失敗 %d、歷史 %v、下次 %v", i+1, s.CheckFailures, s.History, s.NextCheck)
		}
		if v := ViewOf(s, p.installed); v.State != CheckNoSource || v.Error != ErrNoSource.Error() {
			t.Fatalf("第 %d 次：%+v", i+1, v)
		}
		clk.t = s.NextCheck.Add(time.Minute)
	}
	if len(p.calls) != 3 || len(p.notices) != 0 {
		t.Fatalf("呼叫 %v、通知 %v", p.calls, p.notices)
	}

	// 換成有更新來源的版本後，訊息要消失。
	p.fetchErr, p.feed = nil, feedFor("0.9.6-dev.2", "core", 100)
	if s := run(t, co); s.LastError != "" || ViewOf(s, p.installed).State != CheckUpToDate {
		t.Fatalf("有來源後：%+v", ViewOf(s, p.installed))
	}
}
