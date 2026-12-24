// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

// Package telegrambot posts new entries to a Telegram chat.
package telegrambot

import (
	"fmt"
	"html"
	"log/slog"
	"strconv"

	"sss/internal/config"
	"sss/internal/model"
	"sss/internal/urllib"
)

// PushEntry sends one entry to a Telegram chat, optionally with link buttons.
func PushEntry(feed *model.Feed, entry *model.Entry, botToken, chatID string, topicID *int64, disableWebPagePreview, disableNotification bool, disableButtons bool) error {
	message := &MessageRequest{
		ChatID:                chatID,
		Text:                  formatMessage(feed, entry),
		ParseMode:             HTMLFormatting,
		DisableWebPagePreview: disableWebPagePreview,
		DisableNotification:   disableNotification,
	}

	if topicID != nil {
		message.MessageThreadID = *topicID
	}

	if !disableButtons {
		var markupRow []*InlineKeyboardButton

		baseURL := config.Opts.BaseURL
		entryPath := "/unread/entry/" + strconv.FormatInt(entry.ID, 10)

		sssEntryURL, err := urllib.JoinBaseURLAndPath(baseURL, entryPath)
		if err != nil {
			slog.Error("Unable to create entry URL", slog.Any("error", err))
		} else {
			sssEntryURLButton := InlineKeyboardButton{Text: "Go to sss", URL: sssEntryURL}
			markupRow = append(markupRow, &sssEntryURLButton)
		}

		articleURLButton := InlineKeyboardButton{Text: "Go to article", URL: entry.URL}
		markupRow = append(markupRow, &articleURLButton)

		if entry.CommentsURL != "" {
			commentURLButton := InlineKeyboardButton{Text: "Comments", URL: entry.CommentsURL}
			markupRow = append(markupRow, &commentURLButton)
		}

		message.ReplyMarkup = &InlineKeyboard{}
		message.ReplyMarkup.InlineKeyboard = append(message.ReplyMarkup.InlineKeyboard, markupRow)
	}

	client := NewClient(botToken, chatID)
	return client.SendMessage(message)
}

// formatMessage returns the HTML text of the message for the given entry.
func formatMessage(feed *model.Feed, entry *model.Entry) string {
	return fmt.Sprintf(
		`<b>%s</b> - <a href="%s">%s</a>`,
		html.EscapeString(feed.Title),
		html.EscapeString(entry.URL),
		html.EscapeString(entry.Title),
	)
}
