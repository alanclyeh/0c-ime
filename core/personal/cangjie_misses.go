package personal

import (
	"encoding/json"
	"math"
	"regexp"
)

// CangjieMiss 是一個常打錯的倉頡字，鍵是字本身。只供使用者查看，不影響候選與排序（core/cangjie/practice.md）。
type CangjieMiss struct {
	Code    string // 正確的碼
	Typed   string // 上次打的碼，可含萬用字元
	Count   int    // 打錯次數
	Right   int    // 上次打錯後連續打對的次數
	Updated int64  // 上次打錯的 Unix 秒
}

type cangjieMisses map[string]CangjieMiss

// UnmarshalJSON 略過型別不對的那一筆，不因此拒絕整份個人資料，同 C 引擎。
func (c *cangjieMisses) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*c = cangjieMisses{}
	for w, v := range raw {
		var x CangjieMiss
		if json.Unmarshal(v, &x) == nil {
			(*c)[w] = x
		}
	}
	return nil
}

const (
	cangjieMissLimit   = 200 // 滿了就丟掉最久沒打錯的
	cangjieMissLearned = 3   // 連續打對幾次就移除
)

// CangjieMissed 記下選了 word 才知道正確的碼是 code，原本打的是 typed。呼叫端負責私人欄位與暫停學習時不呼叫。
func (m *Model) CangjieMissed(word, code, typed string) {
	misses := m.Store.CangjieMisses
	old, ok := misses[word]
	if !ok && len(misses) >= cangjieMissLimit {
		oldest := ""
		for w, x := range misses {
			if oldest == "" || x.Updated < misses[oldest].Updated || x.Updated == misses[oldest].Updated && w < oldest {
				oldest = w
			}
		}
		delete(misses, oldest)
	}
	misses[word] = CangjieMiss{Code: code, Typed: typed, Count: old.Count + 1, Updated: m.now()}
}

// CangjieTyped 記下直接用正確的碼打出 word。不在清單上的字不留紀錄。
func (m *Model) CangjieTyped(word string) {
	x, ok := m.Store.CangjieMisses[word]
	if !ok {
		return
	}
	if x.Right++; x.Right >= cangjieMissLearned {
		delete(m.Store.CangjieMisses, word)
		return
	}
	m.Store.CangjieMisses[word] = x
}

var cangjieCode, cangjieTyped = regexp.MustCompile(`^[a-z]{1,5}$`), regexp.MustCompile(`^[a-z*]{0,6}$`)

// cleanCangjieMisses 在讀檔時略過格式不合的紀錄。
func (s *Store) cleanCangjieMisses() {
	if s.CangjieMisses == nil {
		s.CangjieMisses = map[string]CangjieMiss{}
	}
	for w, x := range s.CangjieMisses {
		if !cangjieCode.MatchString(x.Code) || !cangjieTyped.MatchString(x.Typed) || x.Count < 1 || uint64(x.Count) > math.MaxUint32 || x.Right < 0 || x.Right > math.MaxUint8 || x.Updated < 0 {
			delete(s.CangjieMisses, w)
		}
	}
}
