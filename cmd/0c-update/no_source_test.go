package main

import (
	"testing"
	"time"

	"github.com/0c-biggo/0c-ime/internal/autoupdate"
)

func TestOutcomeBodySaysThereIsNoSource(t *testing.T) {
	s := &autoupdate.State{Stage: autoupdate.StageIdle, LastError: autoupdate.ErrNoSource.Error()}
	if got := outcomeBody(s, nil, "0.9.6-dev.2", time.Now()); got != "這個版本目前沒有更新來源，要手動安裝新版。" {
		t.Fatal(got)
	}
}
