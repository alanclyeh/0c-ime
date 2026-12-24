package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/0c-biggo/0c-ime/internal/autoupdate"
	"github.com/0c-biggo/0c-ime/internal/update"
)

// macOS 版沒有自己的更新來源以前，不查任何索引，也不信任官方的簽章公鑰。
func TestMacHasNoUpdateSource(t *testing.T) {
	if DefaultFeed != "" || len(update.TrustedKeys()) != 0 {
		t.Fatalf("來源 %q、公鑰 %d 把", DefaultFeed, len(update.TrustedKeys()))
	}
	if _, err := (&system{base: t.TempDir()}).Fetch(context.Background(), 0); !errors.Is(err, autoupdate.ErrNoSource) {
		t.Fatalf("Fetch：%v", err)
	}
	if err := installOnline(DefaultFeed, "public-beta"); !errors.Is(err, autoupdate.ErrNoSource) {
		t.Fatalf("installOnline：%v", err)
	}
}

// 新版更新器裝上前的自我測試不能因為沒有來源就失敗，否則排程永遠用舊的更新器。
func TestSelftestPassesWithoutUpdateSource(t *testing.T) {
	r := runSelftest(context.Background(), selftestEnv{
		base:      t.TempDir(),
		installed: func() (string, error) { return "0.9.6-dev.2", nil },
		shell:     func() string { return "" },
		fetch: func(context.Context, string, uint64) (*update.SignedFeed, error) {
			t.Fatal("不該查索引")
			return nil, nil
		},
		now: time.Now,
	})
	if r.Result != selftestPass {
		t.Fatalf("%+v", r)
	}
}
