package personal

import (
	"bytes"
	"fmt"
	"maps"
	"strings"
	"testing"
)

func TestCangjieMissesKeepNewest(t *testing.T) {
	now := int64(1000)
	m := NewModel(nil, nil)
	m.Now = func() int64 { return now }
	for i := range cangjieMissLimit {
		now++
		m.CangjieMissed(fmt.Sprintf("字%d", i), "hqi", "h*i")
	}
	now++
	m.CangjieMissed("字0", "hqi", "h*i") // 已在清單上，不擠掉別的字
	if len(m.Store.CangjieMisses) != cangjieMissLimit || m.Store.CangjieMisses["字0"].Count != 2 {
		t.Fatalf("%d 筆，%+v", len(m.Store.CangjieMisses), m.Store.CangjieMisses["字0"])
	}
	now++
	m.CangjieMissed("新", "hqi", "h*i")
	_, oldest := m.Store.CangjieMisses["字1"]
	_, kept := m.Store.CangjieMisses["字0"]
	if len(m.Store.CangjieMisses) != cangjieMissLimit || oldest || !kept {
		t.Fatalf("滿了要丟掉最久沒打錯的：字1 %v，字0 %v", oldest, kept)
	}
}

func TestCangjieMissesSaveAndSkipBroken(t *testing.T) {
	m := NewModel(nil, nil)
	m.Now = func() int64 { return 1700000000 }
	m.CangjieMissed("我", "hqi", "h*i")
	var buf bytes.Buffer
	if err := m.Store.Save(&buf); err != nil {
		t.Fatal(err)
	}
	s, err := LoadStore(&buf)
	if err != nil || !maps.Equal(s.CangjieMisses, m.Store.CangjieMisses) || s.CangjieMisses["我"].Updated != 1700000000 {
		t.Fatalf("%v %+v", err, s)
	}
	s, err = LoadStore(strings.NewReader(`{"Format":8,"CangjieMisses":{"我":{"Code":"hqi","Typed":"h*i","Count":1},"壞":{"Code":"太長的碼","Count":1},"零":{"Code":"hqi"}}}`))
	if err != nil || len(s.CangjieMisses) != 1 {
		t.Fatalf("%v %+v", err, s)
	}
	if s, err = LoadStore(strings.NewReader(`{"Format":8,"CangjieMisses":null}`)); err != nil || s.CangjieMisses == nil {
		t.Fatalf("%v %+v", err, s)
	}
}
