package personal

import (
	"testing"

	"github.com/0c-biggo/0c-ime/core/lexicon"
	"github.com/0c-biggo/0c-ime/core/lm"
)

// 倉頡學到的配對只改倉頡聯想的機率，注音選字用的機率與證據不變；移除詞、清理時一起刪。
func TestCangjiePairsStayOutOfZhuyin(t *testing.T) {
	sys := lm.NewMem()
	sys.SetUni("好", .01)
	sys.SetUni("中", .01)
	m := NewModel(lexicon.NewMem(), sys)
	before := m.Prob("好", "中")
	for range 8 {
		m.LearnSend("好", "中", "好中")
	}
	if got := m.Prob("好", "中"); got != before || m.HasAdaptation() || m.Evidence("好", "中") != 0 {
		t.Fatalf("注音讀得到倉頡配對：%v → %v", before, got)
	}
	prob, _ := m.Follow()
	if got := prob("好", "中"); got <= .5 {
		t.Fatalf("聯想沒有學到：%v", got)
	}
	m.Unlearn("中")
	if len(m.Store.CangjiePairs) != 0 {
		t.Fatalf("移除後留下 %v", m.Store.CangjiePairs)
	}
	// 分幾次送出打成的詞：左右接起來含它的配對也刪。
	m.LearnSend("好", "中", "好中")
	m.LearnSend("很好", "中文", "")
	m.LearnSend("中", "好", "")
	m.Forget("好中")
	if len(m.Store.CangjiePairs) != 1 || m.Store.CangjiePairs["中\t好"] == 0 {
		t.Fatalf("不再學後是 %v", m.Store.CangjiePairs)
	}
	m.LearnSend("好", "中", "好中")
	m.AdvanceTime(3600)
	m.AdvanceTime(3600 + 100*24*3600)
	m.Prune()
	if len(m.Store.CangjiePairs) != 0 {
		t.Fatalf("久未使用仍留著 %v", m.Store.CangjiePairs)
	}
}
