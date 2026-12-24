//go:build (nativecheck || nativegolden) && (linux || darwin || windows)

package nativecheck

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/bridge/ipc"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/internal/sessiontest"
)

const ipcCangjieLayout = 5 << 6

func savedCangjieMisses(e *engineIPC) map[string]sessiontest.CangjieMiss {
	e.Helper()
	var st struct {
		CangjieMisses map[string]sessiontest.CangjieMiss
	}
	if err := json.Unmarshal(dataRead(e.T, filepath.Dir(e.user), "user.json"), &st); err != nil {
		e.Fatal(err)
	}
	return st.CangjieMisses
}

func TestCangjieMisses(t *testing.T) {
	data := sessionData(t, sessiontest.Pinyin)
	sessiontest.RunCangjieMisses(t, func(t *testing.T, noLearning bool) sessiontest.CangjieMissBox {
		flags := ipcCangjieLayout
		if noLearning {
			flags |= ipcNoLearning
		}
		user := filepath.Join(t.TempDir(), "user.json")
		dataWrite(t, filepath.Dir(user), "user.json", []byte(`{"Format":8}`))
		p := basicStyle()
		e := connectEngine(t, startStyledIPC(t, data, flags|ipcNoErrorHint, user, p, styleBits(p.Behavior, flags)|ipcCangjieGuess))
		s := &sessionBox{engine: e, id: e.open(proto.ModeZhuyin)}
		return sessiontest.CangjieMissBox{Handle: s.send, Misses: func() map[string]sessiontest.CangjieMiss {
			s.engine.advance(s.engine.conn)
			saved := savedCangjieMisses(s.engine)
			// 不學習時引擎不存檔，記憶體裡的清單（設定頁讀的那份）也要比對。
			if listed := s.engine.vocab(proto.VocabRequest{Op: proto.VocabCangjieMisses}).CangjieMisses; len(listed) != len(saved) {
				t.Fatalf("清單 %v 與存檔 %v 不一致", listed, saved)
			}
			return saved
		}, Reset: func() {
			if !s.engine.call(s.engine.conn, ipc.OpResetPersonal).OK {
				t.Fatal("清除學習紀錄失敗")
			}
		}}
	})
}

func missedWords(r *proto.VocabResponse) string {
	var out []string
	for _, m := range r.CangjieMisses {
		out = append(out, fmt.Sprintf("%s %s %s %s %d", m.Text, m.Radicals, m.Code, m.Typed, m.Count))
	}
	return strings.Join(out, "，")
}

const missedStore = `{"Format":8,"Time":1700000000,"TimeSet":true,"CangjieMisses":{
	"你":{"Code":"onf","Typed":"o*f","Count":1,"Right":0,"Updated":20},
	"的":{"Code":"hapi","Typed":"ha*","Count":1,"Right":2,"Updated":30},
	"我":{"Code":"hqi","Typed":"h*i","Count":3,"Right":0,"Updated":10},
	"長":{"Code":"abcdefg","Typed":"","Count":1,"Right":0,"Updated":10},
	"零":{"Code":"hqi","Typed":"","Count":0,"Right":0,"Updated":10},
	"壞":7}}`

func TestCangjieMissesListForgetAndReset(t *testing.T) {
	e := vocabEngine(t, 0, missedStore)
	list := proto.VocabRequest{Op: proto.VocabCangjieMisses}
	if got := missedWords(e.vocab(list)); got != "我 竹手戈 hqi h*i 3，的 竹日心戈 hapi ha* 1，你 人弓火 onf o*f 1" {
		t.Fatalf("次數多的在前，再來是最近的，格式不合的略過：%s", got)
	}
	r := e.vocab(proto.VocabRequest{Op: proto.VocabCangjieForget, Texts: []string{"的", "不在"}})
	if !r.OK || !r.Changed || missedWords(r) != "我 竹手戈 hqi h*i 3，你 人弓火 onf o*f 1" {
		t.Fatalf("%+v", r)
	}
	if saved := savedCangjieMisses(e); len(saved) != 2 || saved["我"].Count != 3 {
		t.Fatalf("移除後要存檔：%v", saved)
	}
	if r := e.vocab(proto.VocabRequest{Op: proto.VocabCangjieForget, Texts: []string{"不在"}}); !r.OK || r.Changed {
		t.Fatalf("沒有可移除的：%+v", r)
	}
	if !e.call(e.conn, ipc.OpResetPersonal).OK {
		t.Fatal("清除學習紀錄失敗")
	}
	if r := e.vocab(list); !r.OK || len(r.CangjieMisses) != 0 || len(savedCangjieMisses(e)) != 0 {
		t.Fatalf("清除學習紀錄後要是空的：%+v", r)
	}
}

// 滿 200 個時丟掉最久沒打錯的字。
func TestCangjieMissesLimit(t *testing.T) {
	misses := map[string]any{}
	for i := range 200 {
		misses[string(rune(0x5000+i))] = map[string]any{"Code": "a", "Typed": "*", "Count": 1, "Right": 0, "Updated": 100 + i}
	}
	raw, err := json.Marshal(map[string]any{"Format": 8, "CangjieMisses": misses})
	if err != nil {
		t.Fatal(err)
	}
	user := filepath.Join(t.TempDir(), "user.json")
	dataWrite(t, filepath.Dir(user), "user.json", raw)
	s := startDataBox(t, sessionData(t, sessiontest.Pinyin), user, ipcCangjieLayout, false)
	s.press("h", "q", "*", "i", " ")
	s.engine.advance(s.engine.conn)
	saved := savedCangjieMisses(s.engine)
	_, oldest := saved[string(rune(0x5000))]
	if len(saved) != 200 || oldest || saved["我"].Count != 1 {
		t.Fatalf("%d 筆，最舊的還在 %v，我 %+v", len(saved), oldest, saved["我"])
	}
}

func TestCangjieMissesLoadDamaged(t *testing.T) {
	e := vocabEngine(t, 0, sessiontest.DamagedCangjieStore)
	if r := e.vocab(proto.VocabRequest{Op: proto.VocabCangjieForget, Texts: []string{"丟"}}); !r.OK || !r.Changed {
		t.Fatalf("%+v", r)
	}
	if got := savedCangjieMisses(e); !maps.Equal(got, sessiontest.KeptCangjieMisses) {
		t.Fatalf("留下 %v", got)
	}
}
