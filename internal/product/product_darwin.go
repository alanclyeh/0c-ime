package product

const (
	Title     = MacTitle
	LongTitle = MacTitle
	// Feed 空白表示沒有更新來源：官方索引的版本沒有倉頡，裝上就會失去它。自己的索引上線後才填。
	Feed = ""
)

// ReleaseKeys 不含官方公鑰，所以官方簽的索引一律不接受。
var ReleaseKeys []string
