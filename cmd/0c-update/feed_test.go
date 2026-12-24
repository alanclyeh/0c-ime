package main

import "testing"

// useTestFeed 讓需要更新索引的案例在沒有更新來源的平台（macOS）也能跑。
func useTestFeed(t *testing.T) {
	old := DefaultFeed
	DefaultFeed = "https://s3.biggo.com/0c-releases/feeds/public-beta.json"
	t.Cleanup(func() { DefaultFeed = old })
}
