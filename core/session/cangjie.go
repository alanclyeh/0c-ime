package session

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/decode"
	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/rerank"
	"github.com/0c-biggo/0c-ime/core/zhuyin"
)

// 倉頡三代鍵盤（鍵盤排列選 layout.Cangjie）：字母是倉頡碼，查碼表得到字就直接送出，不經過注音、解碼與學習。
//
//   - 字母加進碼 cjCode，組字區顯示字根。碼有字時立刻開候選（同一個碼的字，常用的在前），沿用一般候選的
//     反白、翻頁、滑鼠與多排規則。加上這個字母就不可能有字時不收，並照「打錯注音時提示」響鈴。
//   - 有已確認的前文與評分器時依前文選字（cangjieRank）：同一個碼的字順序不變，只把反白移到最合前文的字，
//     選字鍵因此永遠是同一個字；萬用字元的字依單字頻率排列，前 16 個再依前文重排。
//   - 看得出打錯時猜字（CangjieGuess）：有鍵不收，或碼沒有字而按了空白，就列出改一鍵能打出的字，選了才送出，
//     並提示它的碼。打對的碼不猜，含萬用字元的碼也不猜。
//   - HideRare 時先不列罕用字，按 Tab 才接在後面，反白與已列出的不變；換了碼就恢復。碼只有罕用字時照列。
//   - 空白送出反白的字；數字選字。選字鍵設成字母時字母仍是倉頡碼，改用數字。
//   - 標點先送出反白的字，再照一般規則打標點。碼還沒有字時不收，免得打好的碼不見。
//   - * 是萬用字元，代表零到多個字根。只有 * 時不列候選；選了字就提示它的碼（「我：竹手戈 hqi」），
//     下次可以直接打。只有 * 時接著打數字或標點，* 就是字面的星號，先放進組字再照一般規則處理那一鍵（5*3）；
//     只要一個 * 時按空白或 Enter，或用數字鍵盤的 *。
//   - ** 用注音查碼（cangjie_lookup.go）。
//   - Backspace 刪一碼、Esc 清掉碼、Enter 照字面送出字母（同漢語拼音）。
//   - 聯想（CangjieFollow）：外殼確認剛送出的字在游標前、也表明會顯示提示（show_hint）之後，有我的詞彙可補完或有把握（core/follow）才在快照的 suggestion 提示
//     一個字詞。Tab 送出它，Esc 只收掉它，其他請求先收掉它再照原規則處理。這次送出提示過碼時不聯想。
//   - 學習：外殼確認過的接連兩次送出記成一組配對（learnCangjie），只給聯想用，同碼字的順序與注音選字不讀。
//   - 倉頡沒有整句組字：每個請求結束時，選好的字、標點與符號都直接送出（cangjieDone）。

// cangjiePending 回報是否有打到一半的倉頡碼。
func (s *Session) cangjiePending() bool { return s.cjCode != "" }

// setCangjie 把碼換成 code 並開它的候選，空字串表示結束打碼。typed 不是空字串時由照打的鍵猜字。
func (s *Session) setCangjie(code, typed string) {
	s.cjCode, s.cjTyped, s.cjRare, s.cand = code, typed, nil, nil
	var chars, notes []string
	highlight := 0
	switch {
	case code == cangjieLookup: // 查碼不收罕用字：查的多半正是少用字
		chars = s.cangjieSort(s.lookupChars(), nil)
		notes = lookupNotes(chars)
	case strings.Contains(code, cangjie.Wildcard):
		chars, _ = cangjie.Match(code)
		chars, s.cjRare = s.splitRare(s.cangjieByFrequency(chars, nil))
		chars = s.cangjieRerank(chars, nil)
	case typed != "":
		chars = s.cangjieGuess(cangjie.Lookup(code), typed)
	default:
		chars, s.cjRare = s.splitRare(cangjie.Lookup(code))
		highlight = s.cangjieHighlight(chars)
	}
	if len(chars) > 0 {
		s.openSymbols(chars, s.cursor, 0, false)
		s.cand.cursor, s.cand.notes = highlight, notes
	}
}

// splitRare 把 chars 分成要列出的與先收起的罕用字，兩邊都保留原來的順序。全是罕用字時全部列出。
func (s *Session) splitRare(chars []string) (shown, rare []string) {
	if !s.HideRare {
		return chars, nil
	}
	for _, char := range chars {
		if cangjie.Rare(char) {
			rare = append(rare, char)
		} else {
			shown = append(shown, char)
		}
	}
	if shown == nil {
		return chars, nil
	}
	return shown, rare
}

// cangjieRank 把 chars 的單字頻率與評分器只看前文的分數（rerank.ModeText）相加，字表外的字是負無限大。
// 沒有前文、評分器或評分失敗時回傳 nil。權重同注音的單音節。
func (s *Session) cangjieRank(chars []string) []float64 {
	opt := s.Rerank
	context := s.neuralContext()
	if opt.Scorer == nil || opt.TextWeight <= 0 || context == "" {
		return nil
	}
	req := rerank.Request{AllowPartial: opt.AllowPartial, Mode: rerank.ModeText, Revision: s.rev + 1, Context: context,
		Reading: []zhuyin.Syllable{"ㄧ"}} // 文字評分不看讀音，只用來表示一個字
	total := make([]float64, len(chars))
	var at []int
	for i, char := range chars {
		total[i] = math.Inf(-1)
		if r := []rune(char); opt.Chars != nil && !opt.Chars[r[0]] {
			continue
		}
		at = append(at, i)
		req.Candidates = append(req.Candidates, decode.Hypothesis{Text: char, LogScore: math.Log(s.model.LM.Uni(char)),
			Segments: []decode.Seg{{Word: char, Start: 0, End: 1}}})
	}
	if len(at) < 2 || !opt.Supports(req) {
		return nil
	}
	scores, err := opt.Scorer.Score(req)
	if err != nil || len(scores) != len(at) {
		return nil
	}
	for i, score := range scores {
		if math.IsNaN(score) || math.IsInf(score, 0) {
			return nil
		}
		total[at[i]] = req.Candidates[i].LogScore + opt.TextWeight*score
	}
	return total
}

// cangjieMargin 是反白離開第一個字要領先的分數，比注音單音節的門檻高：空白會送出反白的字，習慣直接按空白的人
// 只在前文明顯不合時才會看到反白移動。
const cangjieMargin = 3

// cangjieHighlight 回傳同一個碼的字裡要反白的那一個。只在第一頁裡選，沒有明顯更合前文的就是第一個。
func (s *Session) cangjieHighlight(chars []string) int {
	total := s.cangjieRank(chars[:min(len(chars), s.pageSize(), rerank.MaxCandidates)])
	best := 0
	for i := range total {
		if total[i] > total[best] {
			best = i
		}
	}
	if best == 0 || math.IsInf(total[0], -1) || total[best]-total[0] <= cangjieMargin {
		return 0
	}
	return best
}

// cangjieByFrequency 把萬用字元找到或猜到的字依單字頻率排列。slip 是猜字時手誤的分數。分數相同時照原來的順序。
func (s *Session) cangjieByFrequency(chars []string, slip map[string]float64) []string {
	score := make(map[string]float64, len(chars))
	for _, char := range chars {
		score[char] = slip[char] + math.Log(s.model.LM.Uni(char))
	}
	chars = slices.Clone(chars)
	descending(chars, score)
	return chars
}

// cangjieRerank 把排好的字的前 16 個再依前文重排，評分器字表外的字排在這 16 個的最後。
func (s *Session) cangjieRerank(chars []string, slip map[string]float64) []string {
	top := chars[:min(len(chars), rerank.MaxCandidates)]
	if total := s.cangjieRank(top); total != nil {
		score := map[string]float64{}
		for i, char := range top {
			score[char] = slip[char] + total[i]
		}
		descending(top, score)
	}
	return chars
}

func (s *Session) cangjieSort(chars []string, slip map[string]float64) []string {
	return s.cangjieRerank(s.cangjieByFrequency(chars, slip), slip)
}

func descending(chars []string, score map[string]float64) {
	slices.SortStableFunc(chars, func(a, b string) int { return cmp.Compare(score[b], score[a]) })
}

// cangjieTyped 回傳再打 k 之後照打的鍵，taken 表示 k 收進了碼。空字串表示不猜：沒有打錯、設定關閉，或有萬用字元。
// 碼最多五鍵，照打的鍵超過六個就不可能只差一鍵，忘掉先前不收的鍵。
func (s *Session) cangjieTyped(k string, taken bool) string {
	if !s.CangjieGuess || strings.Contains(s.cjCode+k, cangjie.Wildcard) {
		return ""
	}
	typed := s.cjTyped
	if typed == s.cjCode {
		typed = "" // 按空白猜過，但還沒有不收的鍵
	}
	switch {
	case taken && (typed == "" || len(typed) > cangjie.MaxCode):
		return ""
	case typed == "" || len(typed) > cangjie.MaxCode:
		return s.cjCode + k
	}
	return typed + k
}

// cangjieGuess 列出碼本身的字 chars 與由照打的鍵 typed 猜到的字，一起依手誤、字頻與前文排。
// 碼本身的字算多按了不收的鍵，所以響鈴後補按對的鍵仍打得出來。
func (s *Session) cangjieGuess(chars []string, typed string) []string {
	slip := map[string]float64{}
	for _, char := range chars {
		slip[char] = cangjie.SlipExtra
	}
	chars = slices.Clone(chars)
	for _, g := range cangjie.Near(typed) {
		if _, own := slip[g.Char]; !own {
			chars = append(chars, g.Char)
			slip[g.Char] = g.Slip
		}
	}
	return s.cangjieSort(chars, slip)
}

// eraseCangjie 刪一碼。查碼時刪注音。
func (s *Session) eraseCangjie() {
	if s.cjCode == cangjieLookup {
		s.eraseLookup()
		return
	}
	s.setCangjie(s.cjCode[:len(s.cjCode)-1], "")
}

// endCangjie 在選了候選 char 後結束打碼。用萬用字元找到或猜到的字提示它的碼，並記進常打錯的字；其他的字算直接打對。
// 查碼的字提示所有的碼，不記也不算打對。
func (s *Session) endCangjie(char string) {
	if s.cjCode == cangjieLookup {
		s.cangjieNotice(char, cangjie.CodesOf(char)...)
		s.cjCode, s.cjTyped = "", ""
		return
	}
	code, typed := "", s.cjCode // 正確的碼（空字串表示打對了）與實際打的鍵
	if s.cjTyped != "" && !slices.Contains(cangjie.Lookup(s.cjCode), char) {
		for _, g := range cangjie.Near(s.cjTyped) {
			if g.Char == char {
				code, typed = g.Code, s.cjTyped
				break
			}
		}
	}
	if strings.Contains(s.cjCode, cangjie.Wildcard) {
		chars, codes := cangjie.Match(s.cjCode)
		if i := slices.Index(chars, char); i >= 0 {
			code = codes[i]
		}
	}
	if code != "" {
		s.cangjieNotice(char, code)
	}
	if s.cjCode != "" && !s.paused && !s.private && !s.localBlocked && !s.learningCleared && !s.NoLearning {
		if code != "" {
			s.model.CangjieMissed(char, code, typed)
		} else {
			s.model.CangjieTyped(char)
		}
	}
	s.cjCode, s.cjTyped, s.cjRare = "", "", nil
}

func (s *Session) cangjieNotice(char string, codes ...string) {
	s.notices = append(s.notices, char+"："+codeText(codes...))
	s.codeShown = true
}

// cangjieKey 在倉頡鍵盤處理一個按鍵。回傳 false 時照一般規則繼續：沒在打碼時的標點與符號選單，
// 以及候選開著時的方向鍵、翻頁與選字鍵。
func (s *Session) cangjieKey(k string) bool {
	if s.english {
		return false
	}
	letter := len(k) == 1 && layout.CangjieKey(s.layout, rune(k[0]))
	if !s.cangjiePending() && (!letter || s.cand != nil) {
		return false
	}
	if s.cand == nil {
		s.setCangjie(s.cjCode, s.cjTyped) // 宿主關過候選窗（proto.Close）時重開
	}
	if s.cjCode == cangjieLookup {
		return s.lookupKey(k)
	}
	_, keypad := proto.KeypadChar(k)
	switch {
	case letter:
		if code := s.cjCode + k; code == cangjieLookup {
			s.startLookup()
		} else if cangjie.Viable(code) {
			s.setCangjie(code, s.cangjieTyped(k, true))
		} else {
			if typed := s.cangjieTyped(k, false); typed != "" {
				s.setCangjie(s.cjCode, typed)
			}
			s.bell = s.ZhuyinErrorHint
		}
	case k == proto.KeyBackspace, k == proto.KeyShiftBackspace:
		s.eraseCangjie()
	case k == proto.KeyEscape:
		s.setCangjie("", "")
	case k == proto.KeyEnter:
		code := s.cjCode
		s.setCangjie("", "")
		s.insertLiteral(code)
	case k == proto.KeyDelete, k == proto.KeyShiftDelete: // 碼的後面沒有東西可刪
	case s.cjCode == cangjie.Wildcard && (len(k) == 1 || keypad):
		s.setCangjie("", "")
		s.insertLiteral(cangjie.Wildcard)
		return k == " "
	case s.cand == nil:
		if k == " " && s.CangjieGuess && !strings.Contains(s.cjCode, cangjie.Wildcard) {
			s.setCangjie(s.cjCode, s.cjCode) // 列出猜測，再按一次空白才送出
		}
		s.bell = s.ZhuyinErrorHint
	case k == proto.KeyTab && len(s.cjRare) > 0:
		for _, char := range s.cjRare {
			s.cand.items = append(s.cand.items, rawCandidate(char))
		}
		s.cjRare = nil
	case k == " ":
		s.selectCandidate(s.cand.cursor)
	default:
		if s.selectionIndex(k) < 0 && len(k) == 1 {
			if _, punct := s.layout.Punct(rune(k[0])); punct {
				s.selectCandidate(s.cand.cursor)
			}
		}
		return false
	}
	return true
}

// cangjieDone 回報倉頡鍵盤這次請求之後要不要送出組字：組字裡只剩選好的字與符號，沒有候選與打到一半的按鍵。
func (s *Session) cangjieDone() bool {
	return s.layout == layout.Cangjie && !s.english && len(s.syls) > 0 && s.cand == nil &&
		!s.keysPending() && !s.symbolPrefix && s.mixed.raw == ""
}
