package cangjie

import "strings"

// 改一鍵的分數，越大越可能是手誤：按到隔壁鍵與相鄰兩鍵打反最常見，其次是多按、少按，最後是按到不相鄰的鍵。
// SlipExtra 也是不收的鍵的分數。跟單字頻率的對數相加，兩個引擎用同一組數字。
const (
	slipNear  = -0.5
	SlipExtra = -1
	slipMiss  = -2
	slipFar   = -4
)

// Guess 是改一鍵就能打出的字、它的碼，以及手誤的分數。
type Guess struct {
	Char, Code string
	Slip       float64
}

// Near 回傳把 keys 換一鍵、少一鍵、多一鍵或對調相鄰兩鍵後有的字，照碼表順序，不含 keys 本身的字。
// 一個字有好幾個碼時只留最可能的。keys 是照打的字母，含被拒收的鍵，不含萬用字元。
func Near(keys string) []Guess {
	var out []Guess
	at := map[string]int{}
	for _, e := range table() {
		score, ok := slip(keys, e.code)
		if !ok {
			continue
		}
		for _, char := range e.chars {
			if i, seen := at[char]; !seen {
				at[char] = len(out)
				out = append(out, Guess{char, e.code, score})
			} else if score > out[i].Slip {
				out[i].Code, out[i].Slip = e.code, score
			}
		}
	}
	return out
}

// slip 回傳想打 code 卻打成 keys 的分數。兩者相同或差超過一鍵時 ok 是 false。
func slip(keys, code string) (score float64, ok bool) {
	for keys != "" && code != "" && keys[0] == code[0] {
		keys, code = keys[1:], code[1:]
	}
	switch len(keys) - len(code) {
	case 1:
		return SlipExtra, keys[1:] == code
	case -1:
		return slipMiss, keys == code[1:]
	case 0:
		if keys == "" {
			return 0, false
		}
		if keys[1:] == code[1:] {
			if neighbors(keys[0], code[0]) {
				return slipNear, true
			}
			return slipFar, true
		}
		return slipNear, keys[0] == code[1] && keys[1] == code[0] && keys[2:] == code[2:]
	}
	return 0, false
}

// qwerty 是字母鍵的三排，下一排比上一排往右錯開半鍵。
var qwerty = [...]string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}

// neighbors 回報兩個不同的字母鍵是不是相鄰。
func neighbors(a, b byte) bool {
	ra, ca := place(a)
	rb, cb := place(b)
	switch rb - ra {
	case 0:
		return ca-cb == 1 || cb-ca == 1
	case 1:
		return ca == cb || ca == cb+1
	case -1:
		return cb == ca || cb == ca+1
	}
	return false
}

func place(key byte) (row, col int) {
	for row, keys := range qwerty {
		if col := strings.IndexByte(keys, key); col >= 0 {
			return row, col
		}
	}
	return -2, 0
}
