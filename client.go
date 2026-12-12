package newznab

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Errors returned by New. They are wrapped with details, so test for them
// with errors.Is.
var (
	// ErrInvalidEndpoint reports an endpoint that is not an absolute http or
	// https URL with a host.
	ErrInvalidEndpoint = errors.New("newznab: invalid endpoint")

	// ErrMissingAPIKey reports an empty or blank API key.
	ErrMissingAPIKey = errors.New("newznab: missing API key")
)

// Client talks to a single Newznab-compatible indexer.
type Client struct {
	// endpoint is the indexer's API endpoint, an absolute http or https URL
	// such as https://indexer.example/api. It has no fragment and none of
	// the reservedParams. Requests set their parameters (t, apikey, ...) on
	// a copy of it, replacing any parameter of the same name.
	endpoint *url.URL

	// apiKey authenticates requests through the apikey query parameter.
	apiKey string

	// httpClient sends requests. It is never nil.
	httpClient *http.Client
}

// Option configures a Client. Pass options to New.
type Option func(*Client)

// WithHTTPClient makes the Client send requests with hc instead of
// http.DefaultClient, for example to set a timeout, a proxy or a custom
// transport. A nil hc is ignored.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// New returns a Client for the Newznab API at endpoint, authenticating with
// apiKey and configured by opts, which are applied in order.
//
// endpoint is the full URL of the API, including its path, such as
// https://indexer.example/api. It is used as given: New does not append
// /api, because indexers and proxies do not all serve the API at that path.
// Its scheme must be http or https, it must name a host, and it must not have
// a fragment. User info and query parameters are kept, but the query must not
// set t, apikey or o, which every request sets itself: pass the key as apiKey.
// Error messages show the endpoint with any password and API key redacted.
//
// apiKey must not be empty or blank. The API documentation lists CAPS and
// REGISTER as needing no key, but every other function requires one.
//
// Requests are sent with http.DefaultClient unless WithHTTPClient is given.
//
// New does not contact the indexer.
func New(endpoint, apiKey string, opts ...Option) (*Client, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, ErrMissingAPIKey
	}

	u, err := url.Parse(endpoint)
	if err != nil {
		// A *url.Error quotes the URL it could not parse: replace it with a
		// redacted copy.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = &url.Error{Op: urlErr.Op, URL: redact(endpoint), Err: urlErr.Err}
		}
		return nil, fmt.Errorf("%w: %w", ErrInvalidEndpoint, err)
	}
	invalid := func(reason string) error {
		return fmt.Errorf("%w %q: %s", ErrInvalidEndpoint, redact(endpoint), reason)
	}
	// url.Parse lowercases the scheme.
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, invalid("scheme must be http or https")
	}
	// Host keeps the port, so it is not empty for http://:80/api.
	if u.Hostname() == "" {
		return nil, invalid("missing host")
	}
	if u.Fragment != "" {
		return nil, invalid("must not have a fragment")
	}
	query := u.Query()
	for _, name := range reservedParams {
		if query.Has(name) {
			return nil, invalid(fmt.Sprintf("query must not set %q", name))
		}
	}

	c := &Client{endpoint: u, apiKey: apiKey, httpClient: http.DefaultClient}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// reservedParams are the query parameters every request sets, which an
// endpoint must not set.
var reservedParams = []string{"t", "apikey", "o"}

// redact returns endpoint in a form safe to put in an error message. In a URL
// that parses, the password and the value of every apikey parameter become
// "xxxxx". Any other endpoint that might hold either, because it contains "@"
// or "apikey", is replaced entirely.
func redact(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Opaque != "" {
		if strings.Contains(endpoint, "@") || strings.Contains(endpoint, "apikey") {
			return "[redacted]"
		}
		return endpoint
	}
	if query := u.Query(); query.Has("apikey") {
		query.Set("apikey", "xxxxx")
		u.RawQuery = query.Encode()
	}
	return u.Redacted()
}
