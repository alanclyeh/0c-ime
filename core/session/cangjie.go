package session

import (
	"strings"
	"unicode/utf16"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/proto"
)

// 倉頡三代（鍵盤排列選 layout.Cangjie）：字母是倉頡碼，查 core/cangjie 的碼表直接送出字，不經過注音解碼。
// 規則照常見的倉頡輸入法（macOS 內建倉頡、新酷音的倉頡）：
//
//   - 字母 a–z 加進倉頡碼（最多五碼），組字區顯示字根（hqi 是「竹手戈」，StylePending、Unfinished）；
//     加了之後沒有任何字的碼以它開頭時不收、響鈴（Bell，同 #300）。
//   - 碼有字時候選窗列出這個碼的字（常用的在前），反白第一個；空白送出反白的字，數字（或設定的選字鍵）選該頁那一個，
//     方向鍵、PageUp／PageDown 移動反白與翻頁，滑鼠點選同一般候選。碼沒有字時空白響鈴。
//   - 退格刪一碼、Esc 清掉碼；Enter 照字面送出打的字母（同漢語拼音）。
//   - 標點先送出反白的字再照一般規則打標點；其他按鍵在打碼時不收、響鈴。
//   - 字、標點、符號選單與 Emoji 選的字都直接送出（倉頡沒有整句組字）：每個請求結束時組字裡只剩字面文字、
//     沒有候選與倉頡碼，就照符號選單直接送出的路（paletteCommit）送出，輸出簡體字、中英文之間補空格照舊。
//   - 萬用字元 *（同 OpenVanilla）代表零到多個字根：h*i 列出 hi、hqi、hxyi……的字，短碼的字在前。只有 * 時不列字
//     （會列出整張碼表）。用萬用字元選了字時提示這個字的正確字根（「我：竹手戈 hqi」），下次知道怎麼打。
//   - 選字鍵含字母（asdfghjkl;）時字母一律是倉頡碼，改用數字選字。中英混打停用（mixedInputActive 只在標準排列）。
type cangjieState struct {
	code   string   // 打到一半的倉頡碼
	items  []string // 這個碼的字；沒有時候選窗不開
	cursor int      // 反白的字（items 的索引）
}

// cangjieLayout 回報目前是不是倉頡排列。
func (s *Session) cangjieLayout() bool { return layout.IsCangjie(s.layout) }

// cangjiePending 回報是否有打到一半的倉頡碼。
func (s *Session) cangjiePending() bool { return s.cj.code != "" }

// cangjieKey 在倉頡排列處理一個按鍵。consumed 為 false 時照一般規則繼續（標點、符號選單等）。
func (s *Session) cangjieKey(k string) (consumed bool) {
	if !s.cangjieLayout() || s.english {
		return false
	}
	rs := []rune(k)
	letter := len(rs) == 1 && (rs[0] >= 'a' && rs[0] <= 'z' || rs[0] == cangjie.Wildcard)
	if !s.cangjiePending() {
		if !letter || s.cand != nil {
			return false // 候選開著時（符號選單、Emoji）字母照候選的規則
		}
		s.cangjieType(k)
		return true
	}
	size := s.pageSize()
	switch k {
	case " ":
		if len(s.cj.items) == 0 {
			s.bell = true
		} else {
			s.cangjiePick(s.cj.cursor)
		}
		return true
	case proto.KeyEnter:
		code := s.cj.code
		s.cj = cangjieState{}
		s.insertLiteral(code)
		return true
	case proto.KeyBackspace:
		s.cangjieBackspace()
		return true
	case proto.KeyEscape:
		s.cj = cangjieState{}
		return true
	case proto.KeyUp, proto.KeyLeft:
		s.cangjieMove(-1)
		return true
	case proto.KeyDown, proto.KeyRight:
		s.cangjieMove(1)
		return true
	case proto.KeyPageUp:
		s.cangjieMove(-size)
		return true
	case proto.KeyPageDown:
		s.cangjieMove(size)
		return true
	case proto.KeyHome:
		s.cangjieMove(-len(s.cj.items))
		return true
	case proto.KeyEnd:
		s.cangjieMove(len(s.cj.items))
		return true
	}
	if letter {
		s.cangjieType(k)
		return true
	}
	if i := s.selectionIndex(k); i >= 0 {
		if id := s.cj.cursor/size*size + i; id < len(s.cj.items) {
			s.cangjiePick(id)
		} else {
			s.bell = true
		}
		return true
	}
	if len(rs) == 1 {
		if _, ok := s.layout.Punct(rs[0]); ok {
			// 標點：先送出反白的字（碼沒有字時丟掉碼），標點照一般規則接在後面。
			if len(s.cj.items) > 0 {
				s.cangjiePick(s.cj.cursor)
			}
			s.cj = cangjieState{}
			return false
		}
	}
	s.bell = true // 打碼時的其他按鍵（Tab、Shift＋字母、不是選字鍵的符號）不收，碼留著
	return true
}

// cangjieType 把字母或萬用字元加進倉頡碼；再打下去也不會有字時不收、響鈴。
func (s *Session) cangjieType(k string) {
	code := s.cj.code + k
	if strings.HasSuffix(s.cj.code, "*") && k == "*" || !cangjie.Viable(code) {
		s.bell = true // 連續兩個 * 跟一個一樣，不收
		return
	}
	s.cangjieSet(code)
}

// cangjieSet 換成碼 code 並查它的字，反白第一個。
func (s *Session) cangjieSet(code string) {
	s.cj = cangjieState{code: code}
	if cangjie.IsPattern(code) {
		s.cj.items = cangjie.Match(code)
	} else if code != "" {
		s.cj.items = cangjie.Lookup(code)
	}
}

func (s *Session) cangjieBackspace() { s.cangjieSet(s.cj.code[:len(s.cj.code)-1]) }

func (s *Session) cangjieMove(by int) {
	if len(s.cj.items) == 0 {
		return
	}
	s.cj.cursor = max(0, min(len(s.cj.items)-1, s.cj.cursor+by))
}

// cangjiePick 把第 id 個字放進組字（請求結束時直接送出），清掉倉頡碼。id 超出範圍時不動作、回 false。
func (s *Session) cangjiePick(id int) bool {
	if id < 0 || id >= len(s.cj.items) {
		return false
	}
	ch, wild := s.cj.items[id], cangjie.IsPattern(s.cj.code)
	s.cj = cangjieState{}
	s.insertLiteral(ch)
	if code := cangjie.CodeOf(ch); wild && code != "" {
		s.notices = append(s.notices, ch+"："+cangjie.Radicals(code)+" "+code)
	}
	return true
}

// cangjieFlush 回報倉頡排列這次請求之後要不要把組字直接送出：組字裡只有字面文字，沒有候選、倉頡碼與未打完的按鍵。
func (s *Session) cangjieFlush() bool {
	return s.cangjieLayout() && !s.english && !s.cangjiePending() && s.cand == nil && len(s.syls) > 0 &&
		s.comp.Empty() && !s.keysPending() && !s.symbolPrefix
}

// cangjieSnapshot 把倉頡碼畫在組字區最後（字根），碼有字時附上候選窗。
func (s *Session) cangjieSnapshot(snap *proto.Snapshot) {
	if !s.cangjiePending() {
		return
	}
	radicals := cangjie.Radicals(s.cj.code)
	snap.Preedit = append(snap.Preedit, proto.Segment{Text: radicals, Style: proto.StylePending, Unfinished: true})
	runes := []rune(snap.Text())
	snap.Cursor.Rune = len(runes)
	snap.Cursor.UTF16 = len(utf16.Encode(runes))
	if len(s.cj.items) == 0 {
		snap.Candidates = nil
		return
	}
	size := s.pageSize()
	page := s.cj.cursor / size
	lo := page * size
	cl := &proto.CandidateList{Page: page, Pages: (len(s.cj.items) + size - 1) / size, Start: len(s.syls), Highlight: s.cj.cursor - lo, Columns: s.candidateColumns()}
	if cl.Columns == 1 {
		cl.Columns = 0
	}
	keys := s.selectionKeys()
	for id := lo; id < min(lo+size, len(s.cj.items)); id++ {
		key := keys[id-lo]
		if key >= 'a' && key <= 'z' {
			key = defaultSelectionKeys[id-lo] // 字母是倉頡碼，改用數字選字
		}
		cl.Items = append(cl.Items, proto.CandidateItem{ID: id, Text: s.cj.items[id], Key: string(key)})
	}
	snap.Candidates = cl
}
