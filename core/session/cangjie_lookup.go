package session

import (
	"strings"
	"unicode/utf8"

	"github.com/0c-biggo/0c-ime/core/cangjie"
	"github.com/0c-biggo/0c-ime/core/layout"
	"github.com/0c-biggo/0c-ime/core/proto"
	"github.com/0c-biggo/0c-ime/core/zhuyin"
)

// 倉頡查碼：忘記整個字怎麼拆時，按 ** 再用標準排列打注音，候選是同音的字，旁邊附上倉頡碼。
//
//   - 組字區顯示「查」與注音。打完聲調（一聲是空白）才列候選，因為數字鍵也是注音鍵。沒有字的讀音不收聲調並響鈴。
//   - 候選照萬用字元的規則排列（cangjieSort）。讀音只查系統詞庫，不看也不記個人資料。
//   - 數字、空白與 Enter 選字，選了照常送出並提示它所有的碼。
//   - Backspace 從候選回到注音，再刪注音，沒有注音時離開。Esc 直接離開。

// cangjieLookup 是查碼時 cjCode 的值。連續兩個萬用字元不是能查的碼，所以不會跟打碼混淆。
const cangjieLookup = cangjie.Wildcard + cangjie.Wildcard

func (s *Session) startLookup() {
	s.cjComp, s.cjReading = zhuyin.Composer{}, ""
	s.setCangjie(cangjieLookup)
}

// lookupText 是查碼時組字區顯示的文字。
func (s *Session) lookupText() string {
	if s.cjReading != "" {
		return "查" + string(s.cjReading)
	}
	return "查" + s.cjComp.String()
}

// lookupChars 回傳讀音 cjReading 在碼表裡有的字。還沒打完聲調時沒有字。
func (s *Session) lookupChars() []string {
	if s.cjReading == "" {
		return nil
	}
	var chars []string
	for _, e := range s.model.Lex.Exact([]zhuyin.Syllable{s.cjReading}) {
		if !e.Correction && utf8.RuneCountInString(e.Surface) == 1 && cangjie.CodesOf(e.Surface) != nil {
			chars = append(chars, e.Surface)
		}
	}
	return chars
}

// lookupNotes 是候選旁的附註：每個字最好打的一個碼。
func lookupNotes(chars []string) []string {
	notes := make([]string, len(chars))
	for i, char := range chars {
		notes[i] = codeText(cangjie.CodesOf(char)[0])
	}
	return notes
}

// codeText 把碼寫成「竹手戈 hqi」，好幾個碼用頓號分開。
func codeText(codes ...string) string {
	out := make([]string, len(codes))
	for i, code := range codes {
		out[i] = cangjie.Radicals(code) + " " + code
	}
	return strings.Join(out, "、")
}

func (s *Session) eraseLookup() {
	if s.cjReading != "" {
		s.cjReading = ""
	} else if !s.cjComp.Backspace() {
		s.setCangjie("")
		return
	}
	s.setCangjie(cangjieLookup)
}

// pressLookup 收一個注音鍵，不是注音鍵或打不出字的聲調回傳 false。
func (s *Session) pressLookup(key rune) bool {
	next, sym, ok := layout.Standard.Press(s.cjComp, key)
	if !ok {
		return false
	}
	if zhuyin.ClassOf(sym) != zhuyin.Tone {
		s.cjComp = next
		return true
	}
	done := next.Clone() // 注音留著，Backspace 從候選回來時接著改
	s.cjReading, _ = done.Add(sym)
	s.setCangjie(cangjieLookup)
	if s.cand == nil {
		s.cjReading = ""
		return false
	}
	return true
}

// lookupKey 在查碼時處理一個按鍵。回傳 false 時照一般規則繼續：候選開著時的方向鍵、翻頁與選字鍵。
func (s *Session) lookupKey(k string) bool {
	open := s.cand != nil
	switch {
	case k == proto.KeyBackspace, k == proto.KeyShiftBackspace:
		s.eraseLookup()
	case k == proto.KeyEscape:
		s.setCangjie("")
	case k == proto.KeyDelete, k == proto.KeyShiftDelete: // 注音的後面沒有東西可刪
	case open && (k == " " || k == proto.KeyEnter):
		s.selectCandidate(s.cand.cursor)
	case open && (len(k) != 1 || s.selectionIndex(k) >= 0):
		return false
	case open || len(k) != 1 || !s.pressLookup(rune(k[0])):
		s.bell = s.ZhuyinErrorHint
	}
	return true
}
