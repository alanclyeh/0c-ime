//go:build !darwin

package product

// Linux 與 Windows 仍沿用官方版的名稱與更新來源。
const (
	Title     = "靈犀注音"
	LongTitle = "靈犀注音（0c）"
	// Kind 是說明文字裡的輸入法種類。
	Kind = "注音輸入法"
	// Short 是句子裡指稱自家操作習慣的簡稱；前後的空格是中英文之間的間隔，單獨使用時去掉。
	Short = "靈犀"
	// Feed 是正式發布的已簽章索引（S3 bucket 0c-releases，公開路徑 https://s3.biggo.com/0c-releases/<key>）。
	Feed = "https://s3.biggo.com/0c-releases/feeds/public-beta.json"
)

// 0c-release-2026-09：2026-09-29 產生的正式發行金鑰。
var ReleaseKeys = []string{"p8+04oez+UEucOQTdHmA7sjI1Pixh5Q4VtepvVBqlb0="}
