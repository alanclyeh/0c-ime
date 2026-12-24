package personal

import (
	"maps"
	"slices"
	"strings"
)

// 倉頡接連送出的字（core/cangjie/association.md 的「學習」）。紀錄放在自己的表，只有倉頡聯想讀：
// 倉頡送出的字沒有分詞，寫進 Bi 會讓單字配對改掉注音的選字。

// cangjiePairLimit 是配對的容量上限；清理時淘汰衰減後最弱的。
const cangjiePairLimit = 20000

// LearnSend 記下倉頡接連送出的字：left 接 sent 記成一組配對；left 是空字串表示沒有可配的字。
// recent 是含這次的最近送出文字，它結尾的整個自訂詞（至少兩個字）記一次使用，供 LastUsed。
func (m *Model) LearnSend(left, sent, recent string) {
	s := m.Store
	r := m.recording()
	if left != "" && !s.Tombstones[sent] && !s.Tombstones[left+sent] { // 分兩次打出忘記過的詞也不再記
		k := pair(left, sent)
		m.Gen++
		noteFloat(r.cangjiePairs, s.CangjiePairs, k)
		s.CangjiePairs[k] += m.P.WPassive
	}
	if m.vocabLen() == 0 {
		return
	}
	runes := []rune(recent)
	for i := range max(0, len(runes)-1) {
		if w := string(runes[i:]); m.IsVocab(w) && !s.Tombstones[w] {
			m.Gen++
			note(r.byWord, s.EvidenceByWord, w)
			s.EvidenceByWord[w] = s.EvidenceByWord[w].add(s.Time, m.P.WPassive)
		}
	}
}

// Follow 回傳倉頡聯想用的機率與學過的配對：prob 是 Prob 再疊上倉頡接連送出的紀錄；
// pairs 列出兩種紀錄裡的每組配對（左詞、詞），各一次。
func (m *Model) Follow() (prob func(left, w string) float64, pairs func(func(left, w string))) {
	s := m.Store
	totals := map[string]float64{}
	for k, c := range s.CangjiePairs {
		left, _, _ := strings.Cut(k, "\t")
		totals[left] += c
	}
	prob = func(left, w string) float64 {
		p := m.Prob(left, w)
		if c := totals[left]; c > 0 {
			return (s.CangjiePairs[pair(left, w)] + m.P.KappaBi*p) / (c + m.P.KappaBi)
		}
		return p
	}
	pairs = func(fn func(left, w string)) {
		each := func(k string) {
			if left, w, ok := strings.Cut(k, "\t"); ok {
				fn(left, w)
			}
		}
		for k := range s.CangjiePairs {
			each(k)
		}
		for k := range s.Bi {
			if _, ok := s.CangjiePairs[k]; !ok {
				each(k)
			}
		}
	}
	return prob, pairs
}

// pruneCangjiePairs 清掉衰減到低於 floor 的配對與超過上限的最弱配對，回報有沒有刪。
func (s *Store) pruneCangjiePairs(floor float64) bool {
	before := len(s.CangjiePairs)
	maps.DeleteFunc(s.CangjiePairs, func(_ string, c float64) bool { return c < floor })
	if over := len(s.CangjiePairs) - cangjiePairLimit; over > 0 {
		keys := slices.SortedFunc(maps.Keys(s.CangjiePairs), func(a, b string) int {
			if d := s.CangjiePairs[a] - s.CangjiePairs[b]; d != 0 {
				if d < 0 {
					return -1
				}
				return 1
			}
			return strings.Compare(a, b)
		})
		for _, k := range keys[:over] {
			delete(s.CangjiePairs, k)
		}
	}
	return len(s.CangjiePairs) != before
}
