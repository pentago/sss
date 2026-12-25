// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

package matrixbot

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"sss/internal/crypto"
	"sss/internal/http/client"
	"sss/internal/urllib"
)

// Client is a Matrix API client.
type Client struct {
	matrixBaseURL string
}

// NewClient returns a Matrix client.
func NewClient(matrixBaseURL string) *Client {
	return &Client{matrixBaseURL: matrixBaseURL}
}

// DiscoverEndpoints fetches the homeserver URL from the server's .well-known/matrix/client document.
//
// Specs: https://spec.matrix.org/v1.8/client-server-api/#getwell-knownmatrixclient
func (c *Client) DiscoverEndpoints() (*DiscoveryEndpointResponse, error) {
	endpointURL, err := url.JoinPath(c.matrixBaseURL, "/.well-known/matrix/client")
	if err != nil {
		return nil, fmt.Errorf("matrix: unable to join base URL and path: %w", err)
	}

	response, err := client.NewRequestBuilder(endpointURL).
		WithHeader("Accept", "application/json").
		Do()
	if err != nil {
		return nil, fmt.Errorf("matrix: unable to send request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode >= 400 {
		return nil, fmt.Errorf("matrix: unexpected response from %s status code is %d", urllib.RedactedURL(endpointURL), response.StatusCode)
	}

	var discoveryEndpointResponse DiscoveryEndpointResponse
	if err := json.NewDecoder(response.Body).Decode(&discoveryEndpointResponse); err != nil {
		return nil, fmt.Errorf("matrix: unable to decode discovery response: %w", err)
	}

	return &discoveryEndpointResponse, nil
}

// Login authenticates with a username and password and returns the access token response.
//
// Specs: https://spec.matrix.org/v1.8/client-server-api/#post_matrixclientv3login
func (c *Client) Login(homeServerURL, matrixUsername, matrixPassword string) (*LoginResponse, error) {
	endpointURL, err := url.JoinPath(homeServerURL, "/_matrix/client/v3/login")
	if err != nil {
		return nil, fmt.Errorf("matrix: unable to join base URL and path: %w", err)
	}

	loginRequest := LoginRequest{
		Type: "m.login.password",
		Identifier: UserIdentifier{
			Type: "m.id.user",
			User: matrixUsername,
		},
		Password: matrixPassword,
	}

	response, err := client.NewRequestBuilder(endpointURL).
		WithMethod(http.MethodPost).
		WithHeader("Accept", "application/json").
		WithJSON(loginRequest).
		Do()
	if err != nil {
		return nil, fmt.Errorf("matrix: unable to send request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode >= 400 {
		return nil, fmt.Errorf("matrix: unexpected response from %s status code is %d", urllib.RedactedURL(endpointURL), response.StatusCode)
	}

	var loginResponse LoginResponse
	if err := json.NewDecoder(response.Body).Decode(&loginResponse); err != nil {
		return nil, fmt.Errorf("matrix: unable to decode login response: %w", err)
	}

	return &loginResponse, nil
}

// Logout invalidates an access token, which also removes the device created by Login.
//
// Specs: https://spec.matrix.org/v1.8/client-server-api/#post_matrixclientv3logout
func (c *Client) Logout(homeServerURL, accessToken string) error {
	endpointURL, err := url.JoinPath(homeServerURL, "/_matrix/client/v3/logout")
	if err != nil {
		return fmt.Errorf("matrix: unable to join base URL and path: %w", err)
	}

	response, err := client.NewRequestBuilder(endpointURL).
		WithMethod(http.MethodPost).
		WithHeader("Accept", "application/json").
		WithHeader("Authorization", "Bearer "+accessToken).
		WithJSON(struct{}{}).
		Do()
	if err != nil {
		return fmt.Errorf("matrix: unable to send request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode >= 400 {
		return fmt.Errorf("matrix: unexpected response from %s status code is %d", urllib.RedactedURL(endpointURL), response.StatusCode)
	}

	return nil
}

// SendFormattedTextMessage posts a message with plain and HTML bodies to a room.
//
// Specs: https://spec.matrix.org/v1.8/client-server-api/#put_matrixclientv3roomsroomidsendeventtypetxnid
func (c *Client) SendFormattedTextMessage(homeServerURL, accessToken, roomID, textMessage, formattedMessage string) error {
	txnID := crypto.GenerateRandomStringHex(10)
	endpointURL, err := url.JoinPath(homeServerURL, "/_matrix/client/v3/rooms/", roomID, "/send/m.room.message/", txnID)
	if err != nil {
		return fmt.Errorf("matrix: unable to join base URL and path: %w", err)
	}

	messageEvent := TextMessageEventRequest{
		MsgType:       "m.text",
		Body:          textMessage,
		Format:        "org.matrix.custom.html",
		FormattedBody: formattedMessage,
	}

	response, err := client.NewRequestBuilder(endpointURL).
		WithMethod(http.MethodPut).
		WithHeader("Accept", "application/json").
		WithHeader("Authorization", "Bearer "+accessToken).
		WithJSON(messageEvent).
		Do()
	if err != nil {
		return fmt.Errorf("matrix: unable to send request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode >= 400 {
		return fmt.Errorf("matrix: unexpected response from %s status code is %d", urllib.RedactedURL(endpointURL), response.StatusCode)
	}

	return nil
}

// HomeServerInformation is the m.homeserver discovery entry.
type HomeServerInformation struct {
	BaseURL string `json:"base_url"`
}

// DiscoveryEndpointResponse is the .well-known/matrix/client response.
type DiscoveryEndpointResponse struct {
	HomeServerInformation HomeServerInformation `json:"m.homeserver"`
}

// UserIdentifier identifies the user in a login request.
type UserIdentifier struct {
	Type string `json:"type"`
	User string `json:"user"`
}

// LoginRequest is a password login request body.
type LoginRequest struct {
	Type       string         `json:"type"`
	Identifier UserIdentifier `json:"identifier"`
	Password   string         `json:"password"`
}

// LoginResponse is the login response holding the access token.
type LoginResponse struct {
	AccessToken string `json:"access_token"`
}

// TextMessageEventRequest is an m.room.message event body.
type TextMessageEventRequest struct {
	MsgType       string `json:"msgtype"`
	Body          string `json:"body"`
	Format        string `json:"format"`
	FormattedBody string `json:"formatted_body"`
}
