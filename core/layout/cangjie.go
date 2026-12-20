package layout

import "github.com/0c-biggo/0c-ime/core/zhuyin"

// Cangjie 是倉頡三代：字母 a–z 是倉頡碼（字根），由 session 的倉頡鍵盤（core/session/cangjie.go）收成一個碼後
// 查 core/cangjie 的碼表、直接送出字，不經過注音、詞庫與語言模型。
//
// 跟漢語拼音一樣沒有注音鍵：Symbol、Press 都回 false、Readings 沒有讀音。標點同許氏：, . ; 直接打「，。；」，
// Shift 組合與標準排列相同，' 是頓號。
var Cangjie Layout = cangjie{}

type cangjie struct{}

func (cangjie) Name() string { return NameCangjie }

func (cangjie) Symbol(rune) (rune, bool) { return 0, false }

func (cangjie) Press(c zhuyin.Composer, _ rune) (zhuyin.Composer, rune, bool) { return c, 0, false }

func (cangjie) Backspace(c zhuyin.Composer) zhuyin.Composer {
	c = c.Clone()
	c.Backspace()
	return c
}

func (cangjie) Readings(zhuyin.Syllable) []zhuyin.Syllable { return nil }

func (cangjie) Keys(zhuyin.Syllable) string { return "" }

func (cangjie) Punct(key rune) (string, bool) {
	p, ok := hsuPunct[key]
	return p, ok
}

// IsCangjie 回報 l 是不是倉頡排列。
func IsCangjie(l Layout) bool { return l == Cangjie }
