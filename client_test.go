package newznab

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/aegisdesign-io/assert"
)

const testAPIKey = "0123456789abcdef"

func TestNew(t *testing.T) {
	tests := map[string]struct {
		endpoint string
		want     string
	}{
		"https":          {"https://indexer.example/api", "https://indexer.example/api"},
		"http with port": {"http://localhost:5076/api", "http://localhost:5076/api"},
		"uppercase":      {"HTTPS://indexer.example/api", "https://indexer.example/api"},
		"custom path":    {"https://indexer.example/newznab/api", "https://indexer.example/newznab/api"},
		"query":          {"https://indexer.example/api?r=1", "https://indexer.example/api?r=1"},
		"user info":      {"https://user:pass@indexer.example/api", "https://user:pass@indexer.example/api"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			c, err := New(tc.endpoint, testAPIKey)
			Assert.That(err).IsOk()
			Assert.That(c).IsNotNil()
			stopOnFailure(t)

			Assert.That(c.endpoint.String()).IsEqualTo(tc.want)
			Assert.That(c.apiKey).IsEqualTo(testAPIKey)
		})
	}
}

// TestNewKeepsAPIKey checks that the key is stored as given, not trimmed.
func TestNewKeepsAPIKey(t *testing.T) {
	Assert := assert.With(t)

	c, err := New("https://indexer.example/api", " key ")
	Assert.That(err).IsOk()
	stopOnFailure(t)
	Assert.That(c.apiKey).IsEqualTo(" key ")
}

func TestNewMissingAPIKey(t *testing.T) {
	for name, key := range map[string]string{"empty": "", "blank": " \t\n"} {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			c, err := New("https://indexer.example/api", key)
			Assert.That(c).IsNil()
			Assert.That(err).Wraps(ErrMissingAPIKey)
			Assert.That(err).DoesNotWrap(ErrInvalidEndpoint)
		})
	}
}

func TestNewInvalidEndpoint(t *testing.T) {
	tests := map[string]string{
		"empty":        "",
		"no scheme":    "indexer.example/api",
		"relative":     "/api",
		"ftp":          "ftp://indexer.example/api",
		"no host":      "http:///api",
		"port only":    "http://:80/api",
		"opaque":       "http:indexer.example/api",
		"parse error":  "http://[::1",
		"fragment":     "https://indexer.example/api#top",
		"query t":      "https://indexer.example/api?t=search",
		"query apikey": "https://indexer.example/api?apikey=old",
		"empty apikey": "https://indexer.example/api?apikey=",
		"query o":      "https://indexer.example/api?o=json",
	}
	for name, endpoint := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			c, err := New(endpoint, testAPIKey)
			Assert.That(c).IsNil()
			Assert.That(err).Wraps(ErrInvalidEndpoint)
			Assert.That(err.Error()).HasPrefix("newznab: invalid endpoint")
		})
	}
}

// TestNewWrapsParseError checks that url.Parse errors reach the caller
// wrapped, so they can be inspected with errors.As.
func TestNewWrapsParseError(t *testing.T) {
	Assert := assert.With(t)

	_, err := New("http://[::1", testAPIKey)
	Assert.That(err).Wraps(ErrInvalidEndpoint)

	var urlErr *url.Error
	Assert.That(err).IsErrorAs(&urlErr)
}

// TestNewRedactsEndpoint checks that error messages do not reveal a password
// or API key carried in the endpoint.
func TestNewRedactsEndpoint(t *testing.T) {
	tests := map[string]struct {
		endpoint string
		want     string
	}{
		"scheme": {
			"ftp://user:secret@indexer.example/api",
			`newznab: invalid endpoint "ftp://user:xxxxx@indexer.example/api": scheme must be http or https`,
		},
		"port only": {
			"http://user:secret@:80/api",
			`newznab: invalid endpoint "http://user:xxxxx@:80/api": missing host`,
		},
		"parse error": {
			"http://user:secret@[::1/api",
			`newznab: invalid endpoint: parse "[redacted]": missing ']' in host`,
		},
		"opaque": {
			"http:user:secret@indexer.example/api",
			`newznab: invalid endpoint "[redacted]": missing host`,
		},
		"query apikey": {
			"https://indexer.example/api?apikey=secret&r=1",
			`newznab: invalid endpoint "https://indexer.example/api?apikey=xxxxx&r=1": query must not set "apikey"`,
		},
		"apikey and scheme": {
			"ftp://indexer.example/api?apikey=secret",
			`newznab: invalid endpoint "ftp://indexer.example/api?apikey=xxxxx": scheme must be http or https`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			_, err := New(tc.endpoint, testAPIKey)
			Assert.That(err).Wraps(ErrInvalidEndpoint)
			stopOnFailure(t)

			Assert.That(err.Error()).IsEqualTo(tc.want)
			Assert.That(strings.Contains(err.Error(), "secret")).IsFalse()
		})
	}
}

func ExampleNew() {
	client, err := New("https://indexer.example/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}
	_ = client

	_, err = New("indexer.example", "0123456789abcdef")
	fmt.Println(err)
	// Output:
	// newznab: invalid endpoint "indexer.example": scheme must be http or https
}
