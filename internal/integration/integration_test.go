// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package integration

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"sss/internal/config"
	"sss/internal/model"
)

func TestPushEntriesOnlyEnabled(t *testing.T) {
	opts, err := config.Parse([]string{"INTEGRATION_ALLOW_PRIVATE_NETWORKS=1"})
	if err != nil {
		t.Fatal(err)
	}
	prev := config.Opts
	config.Opts = opts
	t.Cleanup(func() { config.Opts = prev })

	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
	}))
	defer srv.Close()

	feed := &model.Feed{ID: 1, Title: "F", Category: &model.Category{ID: 1}}
	entries := model.Entries{{ID: 1, Title: "E", URL: "https://example.org/e"}}
	ui := &model.Integration{
		DiscordEnabled:     true,
		DiscordWebhookLink: srv.URL + "/discord",
		SlackEnabled:       false,
		SlackWebhookLink:   srv.URL + "/slack",
		WebhookEnabled:     true,
		WebhookURL:         srv.URL + "/webhook",
		NtfyEnabled:        true, // feed.NtfyEnabled is false: must not fire
		NtfyURL:            srv.URL + "/ntfy",
		NtfyTopic:          "t",
	}
	PushEntries(feed, entries, ui)

	feed.WebhookURL = srv.URL + "/feed-webhook"
	PushEntries(feed, entries, ui)

	want := map[string]int{"/discord": 2, "/webhook": 1, "/feed-webhook": 1}
	if len(hits) != len(want) {
		t.Fatalf("hits = %v, want %v", hits, want)
	}
	for k, v := range want {
		if hits[k] != v {
			t.Errorf("hits = %v, want %v", hits, want)
		}
	}
}

func TestPushEntriesRoutesGotifyPerFeed(t *testing.T) {
	opts, err := config.Parse([]string{"INTEGRATION_ALLOW_PRIVATE_NETWORKS=1"})
	if err != nil {
		t.Fatal(err)
	}
	prev := config.Opts
	config.Opts = opts
	t.Cleanup(func() { config.Opts = prev })

	tokens := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens <- r.Header.Get("X-Gotify-Key")
		w.Write([]byte(`{"id":1}`))
	}))
	t.Cleanup(server.Close)

	entries := model.Entries{&model.Entry{Title: "Example", URL: "https://example.org/post"}}
	for _, tt := range []struct {
		name         string
		enabled      bool
		feed         model.Feed
		defaultToken string
		want         string
	}{
		{name: "account default", enabled: true, feed: model.Feed{GotifyEnabled: true}, defaultToken: "default", want: "default"},
		{name: "feed override", enabled: true, feed: model.Feed{GotifyEnabled: true, GotifyToken: "feed"}, defaultToken: "default", want: "feed"},
		{name: "feed token without an account default", enabled: true, feed: model.Feed{GotifyEnabled: true, GotifyToken: "feed"}, want: "feed"},
		{name: "no token configured", enabled: true, feed: model.Feed{GotifyEnabled: true}},
		{name: "feed off with account fallback", enabled: true, defaultToken: "default"},
		{name: "feed off with an override", enabled: true, feed: model.Feed{GotifyToken: "feed"}, defaultToken: "default"},
		{name: "integration disabled", feed: model.Feed{GotifyEnabled: true, GotifyToken: "feed"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			PushEntries(&tt.feed, entries, &model.Integration{
				GotifyEnabled: tt.enabled, GotifyURL: server.URL, GotifyToken: tt.defaultToken,
			})
			select {
			case sent := <-tokens:
				if tt.want == "" || sent != tt.want {
					t.Fatalf("unexpected Gotify request: token = %q, want %q", sent, tt.want)
				}
			default:
				if tt.want != "" {
					t.Fatalf("no Gotify request sent with token %q", tt.want)
				}
			}
			if len(tokens) != 0 {
				t.Fatal("sent more than one message")
			}
		})
	}
}
