// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"errors"
	"fmt"
	"io"

	"sss/internal/model"
	"sss/internal/reader/opml"
	"sss/internal/storage"
	"sss/internal/urllib"
	"sss/internal/validator"
)

// ErrNoFeeds is returned when an OPML document contains no feeds.
var ErrNoFeeds = errors.New("This file contains no feeds.")

var errInvalidFeedURL = errors.New("Invalid feed URL.")

// OPMLImportResult summarizes an OPML import.
type OPMLImportResult struct {
	Created  int
	Existing int
	Skipped  []SkippedFeed
}

// SkippedFeed is a feed of the OPML document that was not imported because it is invalid.
type SkippedFeed struct {
	FeedURL string
	Reason  error
}

// ImportOPML creates the feeds of an OPML document the user isn't subscribed
// to yet, creating missing categories by title. Invalid feeds are skipped and reported.
func ImportOPML(store *storage.Storage, userID int64, r io.Reader) (*OPMLImportResult, error) {
	feeds, err := opml.Parse(r)
	if err != nil {
		return nil, err
	}
	if len(feeds) == 0 {
		return nil, ErrNoFeeds
	}

	result := &OPMLImportResult{}
	for _, feed := range feeds {
		if store.FeedURLExists(userID, feed.FeedURL) {
			result.Existing++
			continue
		}

		// Validate before resolving the category, so that a skipped feed does not leave an empty category behind.
		if err := validateOPMLFeed(feed); err != nil {
			result.Skipped = append(result.Skipped, SkippedFeed{FeedURL: feed.FeedURL, Reason: err})
			continue
		}

		category, err := opmlCategory(store, userID, feed.Category.Title)
		if err != nil {
			return nil, err
		}

		feed.UserID = userID
		feed.Category = category
		if err := store.CreateFeed(feed); err != nil {
			return nil, fmt.Errorf("Unable to create the feed %q: %w", feed.FeedURL, err)
		}
		result.Created++
	}
	return result, nil
}

func validateOPMLFeed(feed *model.Feed) error {
	if !urllib.IsAbsoluteURL(feed.FeedURL) {
		return errInvalidFeedURL
	}
	return validator.ValidateFeedSettings(&model.FeedCreationRequest{
		FeedURL:                     feed.FeedURL,
		UserAgent:                   feed.UserAgent,
		Crawler:                     feed.Crawler,
		IgnoreEntryUpdates:          feed.IgnoreEntryUpdates,
		Disabled:                    feed.Disabled,
		NoMediaPlayer:               feed.NoMediaPlayer,
		IgnoreHTTPCache:             feed.IgnoreHTTPCache,
		AllowSelfSignedCertificates: feed.AllowSelfSignedCertificates,
		FetchViaProxy:               feed.FetchViaProxy,
		HideGlobally:                feed.HideGlobally,
		DisableHTTP2:                feed.DisableHTTP2,
		ScraperRules:                feed.ScraperRules,
		RewriteRules:                feed.RewriteRules,
		BlocklistRules:              feed.BlocklistRules,
		KeeplistRules:               feed.KeeplistRules,
		BlockFilterEntryRules:       feed.BlockFilterEntryRules,
		KeepFilterEntryRules:        feed.KeepFilterEntryRules,
		URLRewriteRules:             feed.URLRewriteRules,
	})
}

// opmlCategory returns the category named title, creating it if needed; an
// empty title means the user's first category (storage.ErrNoCategory if none).
func opmlCategory(store *storage.Storage, userID int64, title string) (*model.Category, error) {
	if title == "" {
		return store.FirstCategory(userID)
	}
	category, err := store.CategoryByTitle(userID, title)
	if err != nil || category != nil {
		return category, err
	}
	return store.CreateCategory(userID, &model.CategoryCreationRequest{Title: title})
}
