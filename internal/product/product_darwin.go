package product

const (
	Title     = MacTitle
	LongTitle = MacTitle
	// Kind 是說明文字裡的輸入法種類。
	Kind = "中文輸入法"
	// Short 是句子裡指稱自家操作習慣的簡稱；前後的空格是中英文之間的間隔，單獨使用時去掉。
	Short = " " + MacTitle + " "
	// Feed 空白表示沒有更新來源：官方索引的版本沒有倉頡，裝上就會失去它。自己的索引上線後才填。
	Feed = ""
)

// ReleaseKeys 不含官方公鑰，所以官方簽的索引一律不接受。
var ReleaseKeys []string
