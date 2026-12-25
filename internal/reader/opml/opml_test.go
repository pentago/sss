package opml

import (
	"errors"
	"strings"
	"testing"

	"sss/internal/model"
)

func TestParse(t *testing.T) {
	data := `<?xml version="1.0" encoding="ISO-8859-1"?>
<opml version="2.0" xmlns:sss="https://github.com/pentago/sss/opml">
<head><title>x</title></head>
<body>
  <outline text="Top" xmlUrl="https://top/feed" />
  <outline text="Cat &amp; Dogs">
    <outline title="A" text="ignored" xmlUrl="https://a/feed" htmlUrl="https://a/" sss:crawler="true" sss:userAgent="UA"/>
    <outline text="Nested"><outline xmlUrl="https://b/feed"/></outline>
  </outline>
  <outline text="Empty"/>
</body></opml>`
	feeds, err := Parse(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(feeds) != 3 {
		t.Fatalf("got %d feeds", len(feeds))
	}
	if f := feeds[0]; f.Title != "Top" || f.SiteURL != "https://top/feed" || f.Category.Title != "" {
		t.Errorf("top: %+v", f)
	}
	if f := feeds[1]; f.Title != "A" || f.Category.Title != "Cat & Dogs" || !f.Crawler || f.UserAgent != "UA" {
		t.Errorf("a: %+v", f)
	}
	if f := feeds[2]; f.Title != "https://b/feed" || f.Category.Title != "Nested" {
		t.Errorf("b: %+v", f)
	}

	if _, err := Parse(strings.NewReader(`<opml><body><outline xmlns:sss="https://github.com/pentago/sss/opml" xmlUrl="x" sss:crawler="maybe"/></body></opml>`)); err == nil {
		t.Error("expected invalid bool error")
	}
}

func TestSerializeRoundTrip(t *testing.T) {
	in := []*model.Feed{
		{Title: "B", FeedURL: "https://b/feed", SiteURL: "https://b/", Category: &model.Category{Title: "Z"}, DisableHTTP2: true, RewriteRules: "add_image_title"},
		{Title: "A", FeedURL: "https://a/feed", SiteURL: "https://a/", Category: &model.Category{Title: "Y"}},
	}
	out, err := Serialize(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `sss:disableHTTP2="true"`) || !strings.Contains(out, `type="rss"`) {
		t.Error(out)
	}
	feeds, err := Parse(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(feeds) != 2 || feeds[0].Title != "A" || feeds[1].Category.Title != "Z" || !feeds[1].DisableHTTP2 || feeds[1].RewriteRules != "add_image_title" {
		t.Errorf("round trip: %+v %+v", feeds[0], feeds[1])
	}
}

func TestParseTrimsWhitespace(t *testing.T) {
	data := `<?xml version="1.0" encoding="utf-8"?>
<opml version="2.0"><body>
<outline text="  My Category  ">
<outline title="  Feed 1  " xmlUrl="  http://example.org/feed1/  " htmlUrl="  http://example.org/1  "/>
<outline title="   " xmlUrl="&#10;http://example.org/feed2/&#9;"/>
</outline>
</body></opml>`
	feeds, err := Parse(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(feeds) != 2 {
		t.Fatalf("got %d feeds", len(feeds))
	}
	if f := feeds[0]; f.Title != "Feed 1" || f.FeedURL != "http://example.org/feed1/" || f.SiteURL != "http://example.org/1" || f.Category.Title != "My Category" {
		t.Errorf("feed 1: %+v", f)
	}
	if f := feeds[1]; f.Title != "http://example.org/feed2/" || f.FeedURL != "http://example.org/feed2/" || f.SiteURL != "http://example.org/feed2/" || f.Category.Title != "My Category" {
		t.Errorf("feed 2: %+v", f)
	}
}

func TestParseInvalidDocument(t *testing.T) {
	for _, tc := range []struct{ name, data, wantMessage string }{
		{"empty document", "", "opml: invalid document: no opml element found"},
		{"plain text", "not xml", "opml: invalid document: no opml element found"},
		{"malformed XML", `<opml version="2.0"><body><outline xmlUrl="https://example.org/feed.xml"`, ""},
		{"wrong root element", `<rss version="2.0"><channel></channel></rss>`, ""},
		{"invalid sss attribute", `<opml version="2.0" xmlns:sss="https://github.com/pentago/sss/opml"><body><outline xmlUrl="https://example.org/feed.xml" sss:crawler="maybe"/></body></opml>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tc.data))
			if !errors.Is(err, ErrInvalidDocument) {
				t.Fatalf("expected ErrInvalidDocument, got %v", err)
			}
			if tc.wantMessage != "" && err.Error() != tc.wantMessage {
				t.Fatalf("message = %q, want %q", err.Error(), tc.wantMessage)
			}
		})
	}
}
