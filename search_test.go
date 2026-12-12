package newznab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aegisdesign-io/assert"
)

// newTestClient returns a Client for endpoint, failing the test on error.
func newTestClient(t *testing.T, endpoint string, opts ...Option) *Client {
	t.Helper()
	Assert := assert.With(t)

	c, err := New(endpoint, testAPIKey, opts...)
	Assert.That(err).IsOk()
	stopOnFailure(t)
	return c
}

// serveFile returns a server that answers every request with the named
// testdata file and records the last request's query in *query.
func serveFile(t *testing.T, name string, query *url.Values) *httptest.Server {
	t.Helper()
	Assert := assert.With(t)

	body, err := os.ReadFile(filepath.Join("testdata", name))
	Assert.That(err).IsOk()
	stopOnFailure(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if query != nil {
			*query = r.URL.Query()
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSearchURL(t *testing.T) {
	// base holds the parameters every search sends.
	base := func(extra url.Values) url.Values {
		v := url.Values{"t": {"search"}, "apikey": {testAPIKey}, "o": {"xml"}}
		for name, values := range extra {
			v[name] = values
		}
		return v
	}
	tests := map[string]struct {
		endpoint string
		opts     []SearchOption
		want     url.Values
	}{
		"no options": {
			opts: nil,
			want: base(nil),
		},
		"query": {
			opts: []SearchOption{WithQuery("linux iso")},
			want: base(url.Values{"q": {"linux iso"}}),
		},
		"query override": {
			opts: []SearchOption{WithQuery("first"), WithQuery("second")},
			want: base(url.Values{"q": {"second"}}),
		},
		"query special characters": {
			opts: []SearchOption{WithQuery("a&b=c?d#e+f Ünïcödé")},
			want: base(url.Values{"q": {"a&b=c?d#e+f Ünïcödé"}}),
		},
		"categories": {
			opts: []SearchOption{WithCategories(5030, 5040)},
			want: base(url.Values{"cat": {"5030,5040"}}),
		},
		"categories accumulate": {
			opts: []SearchOption{WithCategories(5030), WithCategories(5040, 2000)},
			want: base(url.Values{"cat": {"5030,5040,2000"}}),
		},
		"no categories": {
			opts: []SearchOption{WithCategories()},
			want: base(nil),
		},
		"groups accumulate": {
			opts: []SearchOption{WithGroups("alt.binaries.teevee"), WithGroups("alt.binaries.hdtv")},
			want: base(url.Values{"group": {"alt.binaries.teevee,alt.binaries.hdtv"}}),
		},
		"attrs accumulate": {
			opts: []SearchOption{WithAttrs(AttrGrabs, AttrPoster), WithAttrs(AttrUsenetDate)},
			want: base(url.Values{"attrs": {"grabs,poster,usenetdate"}}),
		},
		"extended": {
			opts: []SearchOption{WithExtended()},
			want: base(url.Values{"extended": {"1"}}),
		},
		"limit and offset": {
			opts: []SearchOption{WithLimit(50), WithOffset(100)},
			want: base(url.Values{"limit": {"50"}, "offset": {"100"}}),
		},
		"limit override": {
			opts: []SearchOption{WithLimit(50), WithLimit(25)},
			want: base(url.Values{"limit": {"25"}}),
		},
		"zero values not sent": {
			opts: []SearchOption{WithLimit(50), WithLimit(0), WithOffset(0), WithMaxAge(0)},
			want: base(nil),
		},
		"max age": {
			opts: []SearchOption{WithMaxAge(7)},
			want: base(url.Values{"maxage": {"7"}}),
		},
		"delete from cart": {
			opts: []SearchOption{WithDeleteFromCart()},
			want: base(url.Values{"del": {"1"}}),
		},
		"all options": {
			opts: []SearchOption{
				WithQuery("show"), WithCategories(5040), WithGroups("a.b.c"),
				WithAttrs(AttrSize), WithExtended(), WithLimit(10), WithOffset(20),
				WithMaxAge(30), WithDeleteFromCart(),
			},
			want: base(url.Values{
				"q": {"show"}, "cat": {"5040"}, "group": {"a.b.c"}, "attrs": {"size"},
				"extended": {"1"}, "limit": {"10"}, "offset": {"20"}, "maxage": {"30"},
				"del": {"1"},
			}),
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			opts:     []SearchOption{WithQuery("x")},
			want:     base(url.Values{"r": {"1"}, "q": {"x"}}),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			endpoint := tc.endpoint
			if endpoint == "" {
				endpoint = "https://user:pass@indexer.example/newznab/api"
			}
			c := newTestClient(t, endpoint)

			var p searchParams
			for _, opt := range tc.opts {
				opt.applySearch(&p)
			}
			Assert.That(p.validate()).IsOk()

			u := c.searchURL(&p)
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

// TestSearchURLDoesNotModifyEndpoint checks that building a request URL
// leaves the client's endpoint untouched.
func TestSearchURLDoesNotModifyEndpoint(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://indexer.example/api?r=1")
	_ = c.searchURL(&searchParams{commonParams: commonParams{query: "x", querySet: true, limit: 5}})
	Assert.That(c.endpoint.String()).IsEqualTo("https://indexer.example/api?r=1")
}

func TestSearchInvalidOption(t *testing.T) {
	tests := map[string]struct {
		opt  SearchOption
		want string
	}{
		"empty query":     {WithQuery(""), "query must not be empty or blank"},
		"blank query":     {WithQuery(" \t"), "query must not be empty or blank"},
		"zero category":   {WithCategories(5040, 0), "category 0 is not positive"},
		"negative cat":    {WithCategories(-1), "category -1 is not positive"},
		"blank group":     {WithGroups("a.b.c", " "), "group name must not be empty or blank"},
		"comma group":     {WithGroups("a.b,c.d"), `group name "a.b,c.d" contains a comma`},
		"empty attr":      {WithAttrs(""), "attribute name must not be empty or blank"},
		"comma attr":      {WithAttrs("size,grabs"), `attribute name "size,grabs" contains a comma`},
		"negative limit":  {WithLimit(-1), "limit -1 is negative"},
		"negative offset": {WithOffset(-5), "offset -5 is negative"},
		"negative maxage": {WithMaxAge(-7), "max age -7 is negative"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				requests.Add(1)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL+"/api")

			feed, err := c.Search(context.Background(), tc.opt)
			Assert.That(feed).IsNil()
			Assert.That(err).Wraps(ErrInvalidOption)
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo("newznab: invalid option: " + tc.want)
			Assert.That(int(requests.Load())).IsEqualTo(0)
		})
	}
}

func TestSearch(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveFile(t, "search.xml", &query)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.Search(context.Background(),
		WithQuery("some show"), WithCategories(5030, 5040), WithLimit(100))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(feed.Channel.Response).IsEqualTo(Response{Offset: 0, Total: 146})
	Assert.That(len(feed.Channel.Items)).IsEqualTo(100)

	Assert.That(query).IsEqualTo(url.Values{
		"t":      {"search"},
		"apikey": {testAPIKey},
		"o":      {"xml"},
		"q":      {"some show"},
		"cat":    {"5030,5040"},
		"limit":  {"100"},
	})
}

func TestSearchEmptyResult(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "empty.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.Search(context.Background(), WithQuery("nothing"))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)
	Assert.That(feed.Channel.Items).IsEmpty()
}

func TestSearchAPIError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "error.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.Search(context.Background(), WithQuery("x"))
	Assert.That(feed).IsNil()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)
	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
}

func TestSearchUnexpectedStatus(t *testing.T) {
	Assert := assert.With(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.Search(context.Background(), WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).Wraps(ErrUnexpectedStatus)
	stopOnFailure(t)
	Assert.That(err.Error()).IsEqualTo("newznab: unexpected HTTP status: 502 Bad Gateway")
}

// TestSearchAPIErrorWithErrorStatus checks that a Newznab error sent with a
// non-2xx status, as some indexers and proxies send it, is returned as an
// *Error rather than ErrUnexpectedStatus.
func TestSearchAPIErrorWithErrorStatus(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "error.xml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			Assert := assert.With(t)

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(status)
				_, _ = w.Write(body)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL+"/api")

			feed, err := c.Search(context.Background(), WithQuery("x"))
			Assert.That(feed).IsNil()
			Assert.That(err).DoesNotWrap(ErrUnexpectedStatus)

			var apiErr *Error
			Assert.That(err).IsErrorAs(&apiErr)
			stopOnFailure(t)
			Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
		})
	}
}

// TestSearchUnexpectedStatusOtherXML checks that a non-2xx response whose
// body is XML but not a Newznab error is still ErrUnexpectedStatus.
func TestSearchUnexpectedStatusOtherXML(t *testing.T) {
	Assert := assert.With(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xhtml+xml")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`<html><body>maintenance</body></html>`))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.Search(context.Background(), WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).Wraps(ErrUnexpectedStatus)
	var apiErr *Error
	Assert.That(err).IsNotErrorAs(&apiErr)
}

func TestSearchCanceled(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "search.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	feed, err := c.Search(ctx, WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).Wraps(context.Canceled)
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
	Assert.That(strings.Contains(err.Error(), "apikey=xxxxx")).IsTrue()

	var urlErr *url.Error
	Assert.That(err).IsErrorAs(&urlErr)
}

// TestSearchTransportErrorRedacted checks that a failed connection does not
// reveal the API key or the endpoint's password.
func TestSearchTransportErrorRedacted(t *testing.T) {
	Assert := assert.With(t)

	srv := httptest.NewServer(http.NotFoundHandler())
	endpoint := strings.Replace(srv.URL, "http://", "http://user:secret@", 1) + "/api"
	srv.Close() // refuse connections

	c := newTestClient(t, endpoint)
	feed, err := c.Search(context.Background(), WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).IsError()
	stopOnFailure(t)
	Assert.That(err.Error()).HasPrefix("newznab: ")
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
	Assert.That(strings.Contains(err.Error(), "secret")).IsFalse()
}

// errBlocked is returned by blockingTransport.
var errBlocked = errors.New("blocked")

// blockingTransport fails every request with an error that quotes the full
// request URL, as custom transports often do.
type blockingTransport struct{}

func (blockingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("%w: %s", errBlocked, r.URL)
}

// TestSearchTransportErrorTextRedacted checks that the API key and the
// endpoint's password are removed from the text of the error a transport
// returns, not only from the URL of the *url.Error around it.
func TestSearchTransportErrorTextRedacted(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://user:p%40ss@indexer.example/api",
		WithHTTPClient(&http.Client{Transport: blockingTransport{}}))
	feed, err := c.Search(context.Background(), WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).Wraps(errBlocked)
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
	Assert.That(strings.Contains(err.Error(), "p@ss")).IsFalse()
	Assert.That(strings.Contains(err.Error(), "p%40ss")).IsFalse()
	Assert.That(strings.Contains(err.Error(), "blocked: ")).IsTrue()

	var urlErr *url.Error
	Assert.That(err).IsErrorAs(&urlErr)
}

// TestSearchBadRedirectRedacted checks that a redirect whose Location header
// fails to parse, and which echoes the API key, does not reveal it.
func TestSearchBadRedirectRedacted(t *testing.T) {
	Assert := assert.With(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://%zz/?"+r.URL.RawQuery)
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.Search(context.Background(), WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).IsError()
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), "Location")).IsTrue()
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
}

func TestSearchNilContext(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://indexer.example/api")
	var ctx context.Context // nil
	feed, err := c.Search(ctx, WithQuery("x"))
	Assert.That(feed).IsNil()
	Assert.That(err).IsError()
}

// countingTransport counts requests and answers them with an empty feed.
type countingTransport struct {
	requests atomic.Int32
}

func (rt *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.requests.Add(1)
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Body:       http.NoBody,
		Request:    r,
		Header:     http.Header{},
	}, nil
}

func TestWithHTTPClient(t *testing.T) {
	Assert := assert.With(t)

	rt := new(countingTransport)
	hc := &http.Client{Transport: rt}
	c := newTestClient(t, "https://indexer.example/api", WithHTTPClient(hc))
	Assert.That(c.httpClient == hc).IsTrue()

	_, err := c.Search(context.Background(), WithQuery("x"))
	// The transport's empty body is not a feed.
	Assert.That(err).IsError()
	Assert.That(int(rt.requests.Load())).IsEqualTo(1)
}

func TestWithHTTPClientNil(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://indexer.example/api", WithHTTPClient(nil))
	Assert.That(c.httpClient == http.DefaultClient).IsTrue()
}

func TestNewDefaultHTTPClient(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://indexer.example/api")
	Assert.That(c.httpClient == http.DefaultClient).IsTrue()
}

func ExampleClient_Search() {
	// A stand-in for an indexer.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("testdata", "search_doc_example.xml"))
	}))
	defer srv.Close()

	client, err := New(srv.URL+"/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}

	feed, err := client.Search(context.Background(),
		WithQuery("a tv show"),
		WithCategories(5030, 5040),
		WithLimit(50),
	)
	var apiErr *Error
	switch {
	case errors.As(err, &apiErr):
		fmt.Println("indexer error:", apiErr.Code, apiErr.Description)
		return
	case err != nil:
		fmt.Println(err)
		return
	}

	fmt.Printf("%d of %d matches\n", len(feed.Channel.Items), feed.Channel.Response.Total)
	for _, item := range feed.Channel.Items {
		fmt.Println(item.Title)
	}
	// Output:
	// 2 of 2344 matches
	// A.Public.Domain.Album.Name
	// A.Public.Domain.Show.S01E01.XviD-TEAM
}

// TestSearchAPIErrorRedacted checks that an API key quoted in an indexer's
// error description is removed, with a 2xx or a non-2xx status.
func TestSearchAPIErrorRedacted(t *testing.T) {
	body := []byte(`<error code="100" description="Incorrect user credentials (apikey=` + testAPIKey + `)"/>`)
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			Assert := assert.With(t)

			srv := serveNZB(t, status, nil, body, nil, nil)
			c := newTestClient(t, srv.URL+"/api")

			_, err := c.Search(context.Background())
			var apiErr *Error
			Assert.That(err).IsErrorAs(&apiErr)
			stopOnFailure(t)
			Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
			Assert.That(err.Error()).IsEqualTo("newznab: error 100: Incorrect user credentials (apikey=xxxxx)")
		})
	}
}
