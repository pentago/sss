// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"log/slog"
	"net/http"
	"strings"

	"sss/internal/config"
	"sss/internal/http/request"
	"sss/internal/http/response"
	"sss/internal/reader/fetcher"
	feedHandler "sss/internal/reader/handler"
	"sss/internal/reader/opml"
)

func (h *handler) exportFeeds(w http.ResponseWriter, r *http.Request) {
	feeds, err := h.store.Feeds(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}
	export, err := opml.Serialize(feeds)
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}
	response.NewBuilder(w, r).
		WithHeader("Content-Type", "text/xml; charset=utf-8").
		WithAttachment("feeds.opml").
		WithBodyAsString(export).
		Write()
}

func (h *handler) showImportPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "import", map[string]any{"title": "Import", "menu": "feeds"})
}

func (h *handler) uploadOPML(w http.ResponseWriter, r *http.Request) {
	file, header, err := r.FormFile("file")
	// sss: the handler gets a request copy, so net/http would not remove the temporary files of a large upload (upstream cc92123b).
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		h.render(w, r, "import", map[string]any{"title": "Import", "menu": "feeds", "errorMessage": "Please choose an OPML file."})
		return
	}
	defer file.Close()
	slog.Info("OPML file uploaded", slog.Int64("user_id", request.UserID(r)), slog.String("file_name", header.Filename), slog.Int64("file_size", header.Size))
	result, err := feedHandler.ImportOPML(h.store, request.UserID(r), file)
	h.finishImport(w, r, result, err)
}

func (h *handler) fetchOPML(w http.ResponseWriter, r *http.Request) {
	opmlURL := strings.TrimSpace(r.FormValue("url"))
	if opmlURL == "" {
		response.HTMLRedirect(w, r, route("/import"))
		return
	}
	slog.Info("Fetching OPML file remotely", slog.Int64("user_id", request.UserID(r)), slog.String("opml_file_url", opmlURL))
	rh := fetcher.NewResponseHandler(fetcher.NewRequestBuilder().ExecuteRequest(opmlURL))
	defer rh.Close()
	err := rh.LocalizedError()
	var result *feedHandler.OPMLImportResult
	if err == nil {
		result, err = feedHandler.ImportOPML(h.store, request.UserID(r), rh.Body(config.Opts.HTTPClientMaxBodySize))
	}
	h.finishImport(w, r, result, err)
}

type skippedOPMLFeed struct {
	FeedURL string
	Reason  string
}

func (h *handler) finishImport(w http.ResponseWriter, r *http.Request, result *feedHandler.OPMLImportResult, err error) {
	if err != nil {
		h.render(w, r, "import", map[string]any{"title": "Import", "menu": "feeds", "errorMessage": err.Error()})
		return
	}
	if len(result.Skipped) > 0 {
		skipped := make([]skippedOPMLFeed, 0, len(result.Skipped))
		for _, s := range result.Skipped {
			skipped = append(skipped, skippedOPMLFeed{FeedURL: s.FeedURL, Reason: s.Reason.Error()})
		}
		h.render(w, r, "import", map[string]any{"title": "Import", "menu": "feeds", "skippedFeeds": skipped})
		return
	}
	request.WebSession(r).SetSuccessMessage("Feeds imported. They will be refreshed in the background.")
	response.HTMLRedirect(w, r, route("/feeds"))
}
