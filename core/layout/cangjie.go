package layout

import "github.com/0c-biggo/0c-ime/core/zhuyin"

// Cangjie 是倉頡三代：字母是倉頡碼，由 session 的倉頡鍵盤（core/session/cangjie.go）查碼表後直接送出字，
// 不經過注音。跟漢語拼音一樣沒有注音鍵，標點也相同：, . ; 直接打「，。；」。
var Cangjie Layout = cangjie{}

type cangjie struct{ pinyin }

func (cangjie) Name() string { return NameCangjie }

// Keys 沒有對應的按鍵：倉頡依字形取碼，音節打不出來。
func (cangjie) Keys(zhuyin.Syllable) string { return "" }

// CangjieKey 回報 key 在排列 l 是不是倉頡碼：字母，或萬用字元 *。
func CangjieKey(l Layout, key rune) bool {
	return l == Cangjie && (key >= 'a' && key <= 'z' || key == '*')
}
