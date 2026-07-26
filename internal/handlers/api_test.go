package handlers

import (
	"errors"
	"strings"
	"testing"
	"time"

	"sub2api-guard-bridge/internal/config"
	"sub2api-guard-bridge/internal/profile"
	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/store"
)

func TestRecordKeepsUpstreamErrorsInHitsMode(t *testing.T) {
	events, err := store.New("", 10, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	app := appruntime.NewApp(config.Config{
		MaxInflight:        1,
		RecordMode:         "hits",
		RecordPreviewRunes: 20,
	}, events, "a-unique-admin-token")
	api := NewAPI(app)

	api.record("/v1/chat/completions", "model", "profile", "prompt", profile.Verdict{}, false, false, time.Millisecond, errors.New("upstream status 401"))
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		items := events.List(store.Query{Limit: 10})
		if len(items) == 1 {
			if items[0].OK || items[0].Safety != "error" || !strings.Contains(items[0].Error, "401") {
				t.Fatalf("unexpected event: %#v", items[0])
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("error event was not recorded")
}
