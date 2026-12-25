// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"bufio"
	"io"

	"github.com/mmcdole/gofeed"
)

// Feed formats reported by discovery.
const (
	FormatRSS     = "rss"
	FormatAtom    = "atom"
	FormatJSON    = "json"
	FormatUnknown = "unknown"
)

// DetectFeedFormat guesses the feed format of r and rewinds it. RDF is reported as rss.
func DetectFeedFormat(r io.ReadSeeker) string {
	defer r.Seek(0, io.SeekStart)
	// sss: gofeed only looks at the first 4096 bytes, so skip leading whitespace first.
	r.Seek(skipWhitespace(r), io.SeekStart)
	switch gofeed.DetectFeedType(r) {
	case gofeed.FeedTypeRSS:
		return FormatRSS
	case gofeed.FeedTypeAtom:
		return FormatAtom
	case gofeed.FeedTypeJSON:
		return FormatJSON
	}
	return FormatUnknown
}

// skipWhitespace returns the offset of the first byte of r that is not ASCII whitespace.
func skipWhitespace(r io.ReadSeeker) int64 {
	r.Seek(0, io.SeekStart)
	br := bufio.NewReader(r)
	var n int64
	for {
		c, err := br.ReadByte()
		if err != nil || (c != ' ' && c != '\t' && c != '\r' && c != '\n') {
			return n
		}
		n++
	}
}
