// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

// Package matrixbot posts new entries to a Matrix room.
package matrixbot

import (
	"fmt"
	"html"
	"log/slog"
	"strings"

	"sss/internal/model"
)

// PushEntries pushes entries to matrix chat using integration settings provided
func PushEntries(feed *model.Feed, entries model.Entries, matrixBaseURL, matrixUsername, matrixPassword, matrixRoomID string) error {
	client := NewClient(matrixBaseURL)
	discovery, err := client.DiscoverEndpoints()
	if err != nil {
		return err
	}

	loginResponse, err := client.Login(discovery.HomeServerInformation.BaseURL, matrixUsername, matrixPassword)
	if err != nil {
		return err
	}

	// Each login creates a new device on the homeserver, so log out to remove it.
	defer func() {
		if err := client.Logout(discovery.HomeServerInformation.BaseURL, loginResponse.AccessToken); err != nil {
			slog.Warn("Unable to log out from Matrix", slog.Any("error", err))
		}
	}()

	textMessage, formattedMessage := formatMessages(feed, entries)

	return client.SendFormattedTextMessage(
		discovery.HomeServerInformation.BaseURL,
		loginResponse.AccessToken,
		matrixRoomID,
		textMessage,
		formattedMessage,
	)
}

// formatMessages returns the plain text and HTML bodies of the message for the given entries.
func formatMessages(feed *model.Feed, entries model.Entries) (textMessage, formattedMessage string) {
	textMessages := make([]string, 0, len(entries))
	formattedTextMessages := make([]string, 0, len(entries))

	for _, entry := range entries {
		textMessages = append(textMessages, fmt.Sprintf(`[%s] %s - %s`, feed.Title, entry.Title, entry.URL))
		formattedTextMessages = append(formattedTextMessages, fmt.Sprintf(
			`<li><strong>%s</strong>: <a href="%s">%s</a></li>`,
			html.EscapeString(feed.Title),
			html.EscapeString(entry.URL),
			html.EscapeString(entry.Title),
		))
	}

	return strings.Join(textMessages, "\n"), "<ul>" + strings.Join(formattedTextMessages, "\n") + "</ul>"
}
