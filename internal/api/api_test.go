package api

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"sss/internal/config"
	"sss/internal/database"
	"sss/internal/model"
	"sss/internal/storage"
)

type testEnv struct {
	srv   *httptest.Server
	store *storage.Storage
	user  *model.User
	token string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	opts, err := config.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	config.Opts = opts

	db, err := database.Open(t.TempDir() + "/db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	store := storage.New(db)

	user, err := store.CreateUser(&model.UserCreationRequest{Username: "alice", Password: "secret123", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	key, err := store.CreateAPIKey(user.ID, "test")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewHandler(store, nil))
	t.Cleanup(srv.Close)
	return &testEnv{srv: srv, store: store, user: user, token: key.Token}
}

func (e *testEnv) do(t *testing.T, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("X-Auth-Token", e.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

// seedFeed creates a category and a feed with two unread entries.
func (e *testEnv) seedFeed(t *testing.T) *model.Feed {
	t.Helper()
	category, err := e.store.CreateCategory(e.user.ID, &model.CategoryCreationRequest{Title: "News"})
	if err != nil {
		t.Fatal(err)
	}
	feed := &model.Feed{UserID: e.user.ID, Category: category, Title: "Feed", FeedURL: "https://example.org/feed.xml", SiteURL: "https://example.org/"}
	for _, title := range []string{"Hello world", "Other"} {
		feed.Entries = append(feed.Entries, &model.Entry{
			Title: title, URL: "https://example.org/" + title, Hash: title, Status: model.EntryStatusUnread,
			Date: time.Now(), Content: "<p>" + title + "</p>",
		})
	}
	if err := e.store.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	return feed
}

func TestAuth(t *testing.T) {
	env := newTestEnv(t)

	tests := []struct {
		name string
		set  func(*http.Request)
		want int
	}{
		{"token", func(r *http.Request) { r.Header.Set("X-Auth-Token", env.token) }, http.StatusOK},
		{"bad token", func(r *http.Request) { r.Header.Set("X-Auth-Token", "nope") }, http.StatusUnauthorized},
		{"basic", func(r *http.Request) { r.SetBasicAuth("alice", "secret123") }, http.StatusOK},
		{"bad basic", func(r *http.Request) { r.SetBasicAuth("alice", "wrong") }, http.StatusUnauthorized},
		{"none", func(*http.Request) {}, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", env.srv.URL+"/v1/me", nil)
			tt.set(req)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}

	config.Opts.DisableLocalAuth = true
	req, _ := http.NewRequest("GET", env.srv.URL+"/v1/me", nil)
	req.SetBasicAuth("alice", "secret123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("basic auth with DISABLE_LOCAL_AUTH: status = %d", resp.StatusCode)
	}
}

func TestCreateCategory(t *testing.T) {
	env := newTestEnv(t)

	resp, body := env.do(t, "POST", "/v1/categories", `{"title":"Tech"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	var category model.Category
	if err := json.Unmarshal(body, &category); err != nil {
		t.Fatal(err)
	}
	if category.ID == 0 || category.Title != "Tech" || category.UserID != env.user.ID {
		t.Fatalf("unexpected category: %+v", category)
	}

	resp, body = env.do(t, "POST", "/v1/categories", `{"title":"Tech"}`)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "error_message") {
		t.Fatalf("duplicate: status = %d: %s", resp.StatusCode, body)
	}
}

func TestListFeedsShape(t *testing.T) {
	env := newTestEnv(t)
	env.seedFeed(t)

	resp, body := env.do(t, "GET", "/v1/feeds", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	var feeds []map[string]any
	if err := json.Unmarshal(body, &feeds); err != nil {
		t.Fatal(err)
	}
	if len(feeds) != 1 {
		t.Fatalf("got %d feeds", len(feeds))
	}
	for _, key := range []string{"id", "user_id", "feed_url", "site_url", "title", "checked_at", "parsing_error_count", "category", "icon", "hide_globally"} {
		if _, ok := feeds[0][key]; !ok {
			t.Errorf("missing key %q in %s", key, body)
		}
	}
	if cat, _ := feeds[0]["category"].(map[string]any); cat["title"] != "News" {
		t.Errorf("category = %v", feeds[0]["category"])
	}
}

func TestEntries(t *testing.T) {
	env := newTestEnv(t)
	feed := env.seedFeed(t)

	var result entriesResponse
	list := func(query string) {
		t.Helper()
		resp, body := env.do(t, "GET", "/v1/entries?"+query, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d: %s", resp.StatusCode, body)
		}
		result = entriesResponse{}
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatal(err)
		}
	}

	list("status=unread&order=id&direction=asc&limit=1")
	if result.Total != 2 || len(result.Entries) != 1 || result.Entries[0].Title != "Hello world" {
		t.Fatalf("unexpected list: total=%d entries=%d", result.Total, len(result.Entries))
	}
	if result.Entries[0].Feed == nil || result.Entries[0].Feed.ID != feed.ID {
		t.Fatalf("entry feed not set: %+v", result.Entries[0].Feed)
	}
	id := result.Entries[0].ID

	list("search=hello")
	if result.Total != 1 {
		t.Fatalf("search total = %d", result.Total)
	}

	resp, body := env.do(t, "PUT", "/v1/entries", `{"entry_ids":[`+itoa(id)+`],"status":"read"}`)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status update = %d: %s", resp.StatusCode, body)
	}
	list("status=read")
	if result.Total != 1 || result.Entries[0].ID != id {
		t.Fatalf("read total = %d", result.Total)
	}

	resp, _ = env.do(t, "PUT", "/v1/entries/"+itoa(id)+"/bookmark", "")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("toggle = %d", resp.StatusCode)
	}
	list("starred=true")
	if result.Total != 1 || !result.Entries[0].Starred {
		t.Fatalf("starred total = %d", result.Total)
	}
	env.do(t, "PUT", "/v1/entries/"+itoa(id)+"/star", "")
	list("starred=true")
	if result.Total != 0 {
		t.Fatalf("starred after untoggle = %d", result.Total)
	}

	resp, body = env.do(t, "GET", "/v1/entries?status=bogus", "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bogus status = %d: %s", resp.StatusCode, body)
	}
}

func TestExportOPML(t *testing.T) {
	env := newTestEnv(t)
	env.seedFeed(t)

	resp, body := env.do(t, "GET", "/v1/export", "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "xml") {
		t.Fatalf("status = %d type = %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	for _, want := range []string{`xmlUrl="https://example.org/feed.xml"`, `text="News"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("export missing %s:\n%s", want, body)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestShareEntry(t *testing.T) {
	env := newTestEnv(t)
	env.seedFeed(t)
	entries, err := env.store.NewEntryQueryBuilder(env.user.ID).GetEntries()
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %d, err = %v", len(entries), err)
	}
	path := "/v1/entries/" + itoa(entries[0].ID) + "/share"

	resp, body := env.do(t, "POST", path, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("share: status = %d: %s", resp.StatusCode, body)
	}
	var shared entryShareResponse
	if err := json.Unmarshal(body, &shared); err != nil || len(shared.ShareCode) != 40 {
		t.Fatalf("share code = %q, err = %v", shared.ShareCode, err)
	}

	// Sharing again returns the same code with 200 instead of creating a new one.
	resp, body = env.do(t, "POST", path, "")
	var again entryShareResponse
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &again) != nil || again != shared {
		t.Fatalf("share again: status = %d: %s", resp.StatusCode, body)
	}

	_, body = env.do(t, "GET", "/v1/entries/"+itoa(entries[0].ID), "")
	var entry model.Entry
	if err := json.Unmarshal(body, &entry); err != nil || entry.ShareCode != shared.ShareCode {
		t.Fatalf("entry share code = %q, err = %v", entry.ShareCode, err)
	}

	if resp, body = env.do(t, "DELETE", path, ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unshare: status = %d: %s", resp.StatusCode, body)
	}
	_, body = env.do(t, "GET", "/v1/entries/"+itoa(entries[0].ID), "")
	if err := json.Unmarshal(body, &entry); err != nil || entry.ShareCode != "" {
		t.Fatalf("entry share code after unshare = %q, err = %v", entry.ShareCode, err)
	}

	// Unknown entries, and entries of other users, are not found.
	other, err := env.store.CreateUser(&model.UserCreationRequest{Username: "bob", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := env.store.FirstCategory(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	otherFeed := &model.Feed{UserID: other.ID, Category: category, Title: "Bob", FeedURL: "https://example.org/bob.xml", SiteURL: "https://example.org/",
		Entries: model.Entries{{Title: "Bob entry", URL: "https://example.org/bob", Hash: "bob", Status: model.EntryStatusUnread, Date: time.Now()}}}
	if err := env.store.CreateFeed(otherFeed); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{math.MaxInt64, otherFeed.Entries[0].ID} {
		for _, method := range []string{"POST", "DELETE"} {
			if resp, _ := env.do(t, method, "/v1/entries/"+itoa(id)+"/share", ""); resp.StatusCode != http.StatusNotFound {
				t.Errorf("%s share of entry %d: status = %d", method, id, resp.StatusCode)
			}
		}
	}
	if code, _, err := env.store.EntryShareCode(other.ID, otherFeed.Entries[0].ID); err != nil || code == "" {
		t.Fatalf("the other user's entry must stay shareable by its owner: %q, %v", code, err)
	}
}

func TestEntryIDsAndRouteScopes(t *testing.T) {
	env := newTestEnv(t)
	first := env.seedFeed(t)
	second := &model.Feed{UserID: env.user.ID, Category: first.Category, Title: "Second", FeedURL: "https://example.org/second.xml", SiteURL: "https://example.org/",
		Entries: model.Entries{{Title: "Third", URL: "https://example.org/third", Hash: "third", Status: model.EntryStatusUnread, Date: time.Now()}}}
	if err := env.store.CreateFeed(second); err != nil {
		t.Fatal(err)
	}

	ids := func(path string) []int64 {
		t.Helper()
		resp, body := env.do(t, "GET", path, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d: %s", path, resp.StatusCode, body)
		}
		var result entryIDsResponse
		if err := json.Unmarshal(body, &result); err != nil {
			t.Fatal(err)
		}
		return result.EntryIDs
	}
	if got := ids("/v1/entries/ids"); len(got) != 3 || got[0] < got[1] || got[1] < got[2] {
		t.Fatalf("default order must be newest ID first: %v", got)
	}
	// Entries published in the same second are still ordered by ID in the requested direction.
	asc := ids("/v1/entries/ids?order=published_at&direction=asc")
	desc := ids("/v1/entries/ids?order=published_at&direction=desc")
	if len(asc) != 3 || len(desc) != 3 || asc[0] > asc[1] || asc[1] > asc[2] || desc[0] < desc[1] || desc[1] < desc[2] {
		t.Fatalf("unstable order: asc=%v desc=%v", asc, desc)
	}
	if got := ids("/v1/entries/ids?feed_id=" + itoa(second.ID)); len(got) != 1 || got[0] != second.Entries[0].ID {
		t.Fatalf("feed_id filter: %v", got)
	}
	if got := ids("/v1/entries/ids?category_id=" + itoa(first.Category.ID) + "&order=category_title&limit=2"); len(got) != 2 {
		t.Fatalf("category_title order with limit: %v", got)
	}
	if got := ids("/v1/entries/ids?search=hello&status=unread&starred=false"); len(got) != 1 {
		t.Fatalf("search filter: %v", got)
	}

	for _, query := range []string{
		"feed_id=0", "feed_id=abc", "category_id=-1", "before_entry_id=0", "after=-1", "starred=maybe", "globally_visible=1",
		"status=", "status=bogus", "order=bogus", "direction=sideways", "starred=true&starred=false", "feed_id=999999", "category_id=999999",
	} {
		if resp, body := env.do(t, "GET", "/v1/entries/ids?"+query, ""); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("ids?%s: status = %d: %s", query, resp.StatusCode, body)
		}
	}

	// The feed or category in the route wins over the query string, which cannot widen the scope.
	for _, query := range []string{"", "?feed_id=0", "?feed_id=" + itoa(second.ID)} {
		_, body := env.do(t, "GET", "/v1/feeds/"+itoa(first.ID)+"/entries"+query, "")
		var result entriesResponse
		if err := json.Unmarshal(body, &result); err != nil || result.Total != 2 {
			t.Errorf("feed route%s: total = %d, err = %v: %s", query, result.Total, err, body)
		}
	}
	_, body := env.do(t, "GET", "/v1/categories/"+itoa(first.Category.ID)+"/entries?category_id=0&feed_id="+itoa(second.ID), "")
	var result entriesResponse
	if err := json.Unmarshal(body, &result); err != nil || result.Total != 1 {
		t.Errorf("category route narrowed by feed_id: total = %d, err = %v: %s", result.Total, err, body)
	}
}

func TestAPIKeyTokenIsShownOnce(t *testing.T) {
	env := newTestEnv(t)

	resp, body := env.do(t, "POST", "/v1/api-keys", `{"description":"second"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: status = %d: %s", resp.StatusCode, body)
	}
	var created model.APIKey
	if err := json.Unmarshal(body, &created); err != nil || len(created.Token) != 64 {
		t.Fatalf("created key = %+v, err = %v", created, err)
	}
	env.token = created.Token
	if resp, body := env.do(t, "GET", "/v1/me", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("the new token must authenticate: status = %d: %s", resp.StatusCode, body)
	}

	resp, body = env.do(t, "GET", "/v1/api-keys", "")
	if resp.StatusCode != http.StatusOK || strings.Contains(string(body), "token") || strings.Contains(string(body), created.Token) {
		t.Fatalf("listing must not return tokens: status = %d: %s", resp.StatusCode, body)
	}
}

func TestRemoveUserIsSynchronous(t *testing.T) {
	env := newTestEnv(t)
	other, err := env.store.CreateUser(&model.UserCreationRequest{Username: "bob", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	resp, body := env.do(t, "DELETE", "/v1/users/"+itoa(other.ID), "")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	if user, err := env.store.UserByID(other.ID); err != nil || user != nil {
		t.Fatalf("the user must be gone once the response is sent: %v, %v", user, err)
	}
}

func TestRefreshUnknownCategory(t *testing.T) {
	env := newTestEnv(t)
	other, err := env.store.CreateUser(&model.UserCreationRequest{Username: "bob", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	category, err := env.store.FirstCategory(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{math.MaxInt64, category.ID} {
		if resp, body := env.do(t, "PUT", "/v1/categories/"+itoa(id)+"/refresh", ""); resp.StatusCode != http.StatusNotFound {
			t.Errorf("refresh of category %d: status = %d: %s", id, resp.StatusCode, body)
		}
	}
}
