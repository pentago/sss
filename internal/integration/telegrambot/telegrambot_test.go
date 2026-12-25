// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package telegrambot

import (
	"testing"

	"sss/internal/model"
)

func TestFormatMessage(t *testing.T) {
	testCases := []struct {
		name      string
		feedTitle string
		entry     *model.Entry
		expected  string
	}{
		{"plain text", "Feed", &model.Entry{Title: "Entry", URL: "https://example.org/entry"},
			`<b>Feed</b> - <a href="https://example.org/entry">Entry</a>`},
		{"entry title with special characters", "Feed", &model.Entry{Title: `Q&A: why <div> is "bad" and 'slow'`, URL: "https://example.org/entry"},
			`<b>Feed</b> - <a href="https://example.org/entry">Q&amp;A: why &lt;div&gt; is &#34;bad&#34; and &#39;slow&#39;</a>`},
		{"feed title with markup", "<b>Feed</b>", &model.Entry{Title: "Entry", URL: "https://example.org/entry"},
			`<b>&lt;b&gt;Feed&lt;/b&gt;</b> - <a href="https://example.org/entry">Entry</a>`},
		{"entry URL breaking out of the attribute", "Feed", &model.Entry{Title: "Entry", URL: `https://example.org/a?x="><img src=x>`},
			`<b>Feed</b> - <a href="https://example.org/a?x=&#34;&gt;&lt;img src=x&gt;">Entry</a>`},
		{"entry URL with query parameters", "Feed", &model.Entry{Title: "Entry", URL: "https://example.org/?a=1&b=2"},
			`<b>Feed</b> - <a href="https://example.org/?a=1&amp;b=2">Entry</a>`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			feed := &model.Feed{Title: testCase.feedTitle}
			if got := formatMessage(feed, testCase.entry); got != testCase.expected {
				t.Errorf("expected %q, got %q", testCase.expected, got)
			}
		})
	}
}
