package personal

import (
	"testing"

	"github.com/0c-biggo/0c-ime/core/lm"
)

func TestForgottenPairStaysForgotten(t *testing.T) {
	m := NewModel(nil, lm.NewMem())
	m.Store.Tombstones["好中"] = true
	m.LearnSend("好", "中", "好中")
	if n := len(m.Store.CangjiePairs); n != 0 {
		t.Fatalf("忘記過的詞又記了 %d 組配對", n)
	}
}
