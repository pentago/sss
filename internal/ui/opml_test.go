package ui

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func uploadOPML(t *testing.T, h http.Handler, doc string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "feeds.opml")
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte(doc))
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/upload", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestUploadOPMLReportsSkippedFeeds(t *testing.T) {
	h, store := newAccountTestServer(t)
	cookie := login(t, h)

	const doc = `<opml version="2.0"><body>
<outline type="rss" text="ok" xmlUrl="https://example.org/ok.xml"/>
<outline type="rss" text="bad" xmlUrl="feed://example.org/bad.xml"/>
</body></opml>`
	w := uploadOPML(t, h, doc, cookie)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "feed://example.org/bad.xml: Invalid feed URL.") {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if exists := store.FeedURLExists(1, "https://example.org/ok.xml"); !exists {
		t.Error("the valid feed must be imported")
	}

	const clean = `<opml version="2.0"><body><outline type="rss" text="more" xmlUrl="https://example.org/more.xml"/></body></opml>`
	if w := uploadOPML(t, h, clean, cookie); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/feeds" {
		t.Fatalf("got %d %q", w.Code, w.Header().Get("Location"))
	}
}

func TestToggleStarredOfMissingEntryIsNotFound(t *testing.T) {
	h, _ := newAccountTestServer(t)
	cookie := login(t, h)
	if w := postForm(h, "/entry/star/999999", url.Values{}, cookie); w.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", w.Code)
	}
}
