// Package cangjietest 是倉頡三代（鍵盤排列 cangjie）的共用情境：Go 引擎（core/session）與 C 引擎
// （internal/nativecheck）跑同一份 sessions.json，逐步比對快照，兩邊的行為因此保持一致。
//
// sessions.json 由 core/session 的 TestCangjieScenarios 以 -update-cangjie 從 Go 引擎產生；改了行為要重新產生並檢查 diff。
package cangjietest

import (
	_ "embed"
	"encoding/json"

	"github.com/0c-biggo/0c-ime/core/proto"
)

// Setup 的 Flags 沿用 C 測試驅動程式 decode 的 s 指令旗標。
const (
	PageSize9  = 8       // 候選每頁 9 個
	Simplified = 1 << 30 // 輸出簡體字
)

type Setup struct {
	Flags   int    `json:"flags,omitempty"`
	Keys    string `json:"keys,omitempty"`    // 選字鍵，空的是 1234567890
	Columns int    `json:"columns,omitempty"` // 候選窗欄數
}

type Step struct {
	Req  proto.Request `json:"req"`
	Want View          `json:"want"`
}

type Case struct {
	Name  string `json:"name"`
	Setup Setup  `json:"setup"`
	Steps []Step `json:"steps"`
}

type Segment struct {
	Text       string `json:"text"`
	Style      string `json:"style"`
	Unfinished bool   `json:"unfinished,omitempty"`
}

type Item struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Key  string `json:"key,omitempty"`
}

type List struct {
	Page      int    `json:"page"`
	Pages     int    `json:"pages"`
	Start     int    `json:"start"`
	Length    int    `json:"length"`
	Highlight int    `json:"highlight"`
	Columns   int    `json:"columns,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Items     []Item `json:"items"`
}

// View 是快照裡倉頡會影響的部分：送出的文字、組字區、游標、候選、響鈴與提示。
type View struct {
	Handled bool      `json:"handled"`
	Commit  string    `json:"commit,omitempty"`
	Preedit []Segment `json:"preedit,omitempty"`
	Cursor  int       `json:"cursor"`
	UTF16   int       `json:"utf16"`
	Bell    bool      `json:"bell,omitempty"`
	List    *List     `json:"list,omitempty"`
	Notices []string  `json:"notices,omitempty"`
}

func ViewOf(s proto.Snapshot) View {
	v := View{Handled: s.Handled, Commit: s.Commit, Cursor: s.Cursor.Rune, UTF16: s.Cursor.UTF16, Bell: s.Bell, Notices: s.Notices}
	for _, g := range s.Preedit {
		v.Preedit = append(v.Preedit, Segment{g.Text, g.Style, g.Unfinished})
	}
	if c := s.Candidates; c != nil && len(c.Items) > 0 {
		v.List = &List{Page: c.Page, Pages: c.Pages, Start: c.Start, Length: c.Length, Highlight: c.Highlight, Columns: c.Columns, Kind: c.Kind}
		for _, it := range c.Items {
			v.List.Items = append(v.List.Items, Item{it.ID, it.Text, it.Key})
		}
	}
	return v
}

//go:embed sessions.json
var sessions []byte

// Cases 讀出 sessions.json 的情境。
func Cases() ([]Case, error) {
	var out []Case
	err := json.Unmarshal(sessions, &out)
	return out, err
}
