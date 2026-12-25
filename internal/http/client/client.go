// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

// Package client provides an HTTP client for calling third-party JSON APIs.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"sss/internal/config"
	"sss/internal/urllib"
	"sss/internal/version"
)

const defaultRequestTimeout = 10 * time.Second

// maxResponseBodySize is the maximum size of a response body after decompression.
const maxResponseBodySize = 1 << 20

// ErrPrivateNetwork is returned when a connection to a private network is blocked.
var ErrPrivateNetwork = errors.New("client: connection to private network is blocked")

// Options holds configuration for creating an HTTP client.
type Options struct {
	Timeout              time.Duration
	BlockPrivateNetworks bool
}

// limitedBodyTransport caps the size of response bodies returned by the wrapped transport.
type limitedBodyTransport struct {
	transport http.RoundTripper
}

// RoundTrip executes the request and limits the response body to maxResponseBodySize.
func (t *limitedBodyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := t.transport.RoundTrip(request)
	if err != nil {
		return nil, err
	}

	response.Body = http.MaxBytesReader(nil, response.Body, maxResponseBodySize)
	return response, nil
}

// NewClientWithOptions creates a new HTTP client with the specified options.
func NewClientWithOptions(opts Options) *http.Client {
	if !opts.BlockPrivateNetworks {
		return &http.Client{
			Timeout:   opts.Timeout,
			Transport: &limitedBodyTransport{transport: http.DefaultTransport},
		}
	}

	dialer := &net.Dialer{
		Timeout: opts.Timeout,
	}

	transport := &http.Transport{
		// Most callers create a client per request, so pooled idle connections would leak until the server closes them.
		DisableKeepAlives: true,
		// The check is performed at connect time on the actual resolved IP, which eliminates TOCTOU / DNS-rebinding vulnerabilities.
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("client: unable to parse address %q: %w", addr, err)
			}

			ips, err := net.LookupIP(host)
			if err != nil {
				return nil, fmt.Errorf("client: unable to resolve host %q: %w", host, err)
			}

			var safeIP net.IP
			for _, ip := range ips {
				if !urllib.IsNonPublicIP(ip) {
					safeIP = ip
					break
				}
			}

			if safeIP == nil {
				return nil, fmt.Errorf("%w: host %q resolves to a non-public IP address", ErrPrivateNetwork, host)
			}

			safeAddr := net.JoinHostPort(safeIP.String(), port)
			return dialer.DialContext(ctx, network, safeAddr)
		},
	}

	return &http.Client{
		Timeout:   opts.Timeout,
		Transport: &limitedBodyTransport{transport: transport},
	}
}

// RequestBuilder builds and executes HTTP requests with the builder pattern.
type RequestBuilder struct {
	err      error
	endpoint string
	method   string
	body     io.Reader
	headers  http.Header
	auth     *basicAuth
	timeout  time.Duration

	secretEndpoint bool
}

type basicAuth struct {
	username string
	password string
}

// NewRequestBuilder creates a new request builder for the given endpoint.
func NewRequestBuilder(endpoint string) *RequestBuilder {
	return &RequestBuilder{
		endpoint: endpoint,
		method:   http.MethodGet,
		headers:  make(http.Header),
	}
}

// WithMethod sets the HTTP method.
func (r *RequestBuilder) WithMethod(method string) *RequestBuilder {
	r.method = method
	return r
}

// WithHeader sets a header value.
func (r *RequestBuilder) WithHeader(key, value string) *RequestBuilder {
	r.headers.Set(key, value)
	return r
}

// WithSecretEndpoint keeps the path and query of the endpoint out of the
// returned errors, for endpoints that embed a secret such as a webhook token.
func (r *RequestBuilder) WithSecretEndpoint() *RequestBuilder {
	r.secretEndpoint = true
	return r
}

// WithBasicAuth sets HTTP basic authentication credentials.
func (r *RequestBuilder) WithBasicAuth(username, password string) *RequestBuilder {
	r.auth = &basicAuth{username: username, password: password}
	return r
}

// WithTimeout overrides the default request timeout.
func (r *RequestBuilder) WithTimeout(timeout time.Duration) *RequestBuilder {
	r.timeout = timeout
	return r
}

// WithJSON marshals payload as JSON, sets the body and Content-Type.
func (r *RequestBuilder) WithJSON(payload any) *RequestBuilder {
	requestBody, err := json.Marshal(payload)
	if err != nil {
		r.err = fmt.Errorf("unable to encode request body: %w", err)
		return r
	}

	return r.WithJSONBody(requestBody)
}

// WithJSONBody sets an already-marshaled JSON body and the Content-Type.
// It is useful when the caller needs the encoded payload for another
// purpose (e.g. computing a signature) to avoid marshaling it twice.
func (r *RequestBuilder) WithJSONBody(body []byte) *RequestBuilder {
	r.body = bytes.NewReader(body)
	r.headers.Set("Content-Type", "application/json")
	return r
}

// Do builds and executes the request.
//
// Private networks are blocked unless explicitly allowed through the
// INTEGRATION_ALLOW_PRIVATE_NETWORKS option.
func (r *RequestBuilder) Do() (*http.Response, error) {
	if r.err != nil {
		return nil, r.err
	}

	// The request is assembled lazily here rather than being stored as a
	// prebuilt *http.Request in the builder: http.NewRequest inspects the
	// body's concrete type (e.g. *bytes.Reader) to populate ContentLength and
	// GetBody. Constructing it only once the body is known yields a correct
	// Content-Length header and lets the client replay the body on redirects.
	req, err := http.NewRequest(r.method, r.endpoint, r.body)
	if err != nil {
		return nil, fmt.Errorf("unable to create request: %w", r.redactURL(err))
	}

	for key, values := range r.headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	req.Header.Set("User-Agent", "sss/"+version.Version)

	if r.auth != nil {
		req.SetBasicAuth(r.auth.username, r.auth.password)
	}

	timeout := defaultRequestTimeout
	if r.timeout > 0 {
		timeout = r.timeout
	}

	clientOptions := Options{
		Timeout:              timeout,
		BlockPrivateNetworks: !config.Opts.IntegrationAllowPrivateNetworks,
	}

	response, err := NewClientWithOptions(clientOptions).Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to send request: %w", r.redactURL(err))
	}

	return response, nil
}

func (r *RequestBuilder) redactURL(err error) error {
	if r.secretEndpoint {
		return urllib.RedactSecretURLInError(err)
	}
	return err
}
