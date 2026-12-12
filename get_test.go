package newznab

import (
	"bytes"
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

const testGUID = "6e26d2a6f7174dfe8e40d8726c161fec"

// readTestdata returns the contents of the named testdata file.
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	Assert := assert.With(t)

	body, err := os.ReadFile(filepath.Join("testdata", name))
	Assert.That(err).IsOk()
	stopOnFailure(t)
	return body
}

// serveNZB returns a server that answers every request with body, the
// given status and headers, and records the last request's query in
// *query and the number of requests in *requests. Either may be nil.
func serveNZB(t *testing.T, status int, header http.Header, body []byte, query *url.Values, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if query != nil {
			*query = r.URL.Query()
		}
		if requests != nil {
			requests.Add(1)
		}
		for name, values := range header {
			w.Header()[name] = values
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGetURL(t *testing.T) {
	tests := map[string]struct {
		endpoint string
		want     url.Values
	}{
		"plain": {
			endpoint: "https://user:pass@indexer.example/newznab/api",
			want:     url.Values{"t": {"get"}, "apikey": {testAPIKey}, "o": {"xml"}, "id": {testGUID}},
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			want:     url.Values{"t": {"get"}, "apikey": {testAPIKey}, "o": {"xml"}, "id": {testGUID}, "r": {"1"}},
		},
		"endpoint id replaced": {
			endpoint: "https://indexer.example/api?id=old",
			want:     url.Values{"t": {"get"}, "apikey": {testAPIKey}, "o": {"xml"}, "id": {testGUID}},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			c := newTestClient(t, tc.endpoint)
			u := c.getURL(testGUID)
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

func TestGet(t *testing.T) {
	Assert := assert.With(t)

	nzb := readTestdata(t, "get.nzb")
	header := http.Header{
		"Content-Type":        {"application/x-nzb"},
		"Content-Disposition": {`attachment; filename="The.Odyssey.2026.nzb"`},
		"X-Dnzb-Name":         {"The.Odyssey.2026"},
		"X-Dnzb-Category":     {"Movies > BluRay"},
	}
	var query url.Values
	srv := serveNZB(t, http.StatusOK, header, nzb, &query, nil)
	c := newTestClient(t, srv.URL+"/api")

	var buf bytes.Buffer
	info, err := c.Get(context.Background(), testGUID, &buf)
	Assert.That(err).IsOk()
	Assert.That(info).IsNotNil()
	stopOnFailure(t)

	Assert.That(query).IsEqualTo(url.Values{
		"t":      {"get"},
		"apikey": {testAPIKey},
		"o":      {"xml"},
		"id":     {testGUID},
	})
	Assert.That(buf.Bytes()).IsEqualTo(nzb)
	Assert.That(info.Size).IsEqualTo(int64(len(nzb)))
	Assert.That(info.Filename).IsEqualTo("The.Odyssey.2026.nzb")
	Assert.That(info.ContentType).IsEqualTo("application/x-nzb")
	Assert.That(info.Header.Get("X-DNZB-Name")).IsEqualTo("The.Odyssey.2026")
	Assert.That(info.Header.Get("X-DNZB-Category")).IsEqualTo("Movies > BluRay")
}

// TestGetLarge checks that an NZB larger than the sniffing buffer is copied
// whole.
func TestGetLarge(t *testing.T) {
	Assert := assert.With(t)

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n<nzb>\n")
	for i := 0; b.Len() < 4*maxErrorBody; i++ {
		fmt.Fprintf(&b, "<segment number=\"%d\">%d@example.com</segment>\n", i, i)
	}
	b.WriteString("</nzb>\n")
	nzb := []byte(b.String())

	srv := serveNZB(t, http.StatusOK, nil, nzb, nil, nil)
	c := newTestClient(t, srv.URL+"/api")

	var buf bytes.Buffer
	info, err := c.Get(context.Background(), testGUID, &buf)
	Assert.That(err).IsOk()
	stopOnFailure(t)
	Assert.That(buf.Bytes()).IsEqualTo(nzb)
	Assert.That(info.Size).IsEqualTo(int64(len(nzb)))
	Assert.That(info.Filename).IsEmpty()
}

// TestGetItemID checks that the ID of a search result is sent to the
// client's endpoint.
func TestGetItemID(t *testing.T) {
	Assert := assert.With(t)

	feed, err := decodeFile(t, "search.xml")
	Assert.That(err).IsOk()
	stopOnFailure(t)

	id, ok := feed.Channel.Items[0].ID()
	Assert.That(ok).IsTrue()
	stopOnFailure(t)

	var query url.Values
	srv := serveNZB(t, http.StatusOK, nil, readTestdata(t, "get.nzb"), &query, nil)
	c := newTestClient(t, srv.URL+"/api")

	_, err = c.Get(context.Background(), id, &bytes.Buffer{})
	Assert.That(err).IsOk()
	Assert.That(query.Get("id")).IsEqualTo(testGUID)
	Assert.That(query.Get("apikey")).IsEqualTo(testAPIKey)
}

func TestGetFilename(t *testing.T) {
	tests := map[string]struct {
		disposition string
		want        string
	}{
		"none":            {"", ""},
		"quoted":          {`attachment; filename="a b.nzb"`, "a b.nzb"},
		"unquoted":        {"attachment; filename=a_b.nzb", "a_b.nzb"},
		"rfc 2231":        {"attachment; filename*=UTF-8''caf%C3%A9.nzb", "café.nzb"},
		"no filename":     {"attachment", ""},
		"unix path":       {`attachment; filename="../../etc/x.nzb"`, "x.nzb"},
		"windows path":    {`attachment; filename="..\\..\\x.nzb"`, "x.nzb"},
		"dot dot":         {`attachment; filename=".."`, ""},
		"trailing slash":  {`attachment; filename="dir/"`, ""},
		"invalid":         {`attachment; filename="unterminated`, ""},
		"blank":           {`attachment; filename=" "`, ""},
		"surrounding ws":  {`attachment; filename=" a.nzb "`, "a.nzb"},
		"inline":          {`inline; filename="a.nzb"`, "a.nzb"},
		"dot":             {`attachment; filename="."`, ""},
		"path to dot dot": {`attachment; filename="a/.."`, ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			Assert.That(dispositionFilename(tc.disposition)).IsEqualTo(tc.want)
		})
	}
}

func TestGetMissingID(t *testing.T) {
	for name, id := range map[string]string{"empty": "", "blank": " \t\n"} {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			var requests atomic.Int32
			srv := serveNZB(t, http.StatusOK, nil, nil, nil, &requests)
			c := newTestClient(t, srv.URL+"/api")

			var buf bytes.Buffer
			info, err := c.Get(context.Background(), id, &buf)
			Assert.That(info).IsNil()
			Assert.That(err).Wraps(ErrMissingID)
			Assert.That(int(requests.Load())).IsEqualTo(0)
			Assert.That(buf.Len()).IsEqualTo(0)
		})
	}
}

// TestGetTrimsID checks that the ID is sent without surrounding white space.
func TestGetTrimsID(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveNZB(t, http.StatusOK, nil, readTestdata(t, "get.nzb"), &query, nil)
	c := newTestClient(t, srv.URL+"/api")

	var buf bytes.Buffer
	_, err := c.Get(context.Background(), " "+testGUID+"\n", &buf)
	Assert.That(err).IsOk()
	Assert.That(query.Get("id")).IsEqualTo(testGUID)
}

// TestGetCharsets checks that an NZB is accepted whatever encoding it
// declares, including ones Decode does not support, and copied unchanged.
func TestGetCharsets(t *testing.T) {
	for _, charset := range []string{"UTF-8", "iso-8859-1", "iso-8859-15", "windows-1250", "x-unknown"} {
		t.Run(charset, func(t *testing.T) {
			Assert := assert.With(t)

			nzb := []byte(`<?xml version="1.0" encoding="` + charset + `"?>` + "\n" +
				`<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file subject="caf\xe9"/></nzb>`)
			srv := serveNZB(t, http.StatusOK, http.Header{"Content-Type": {"application/x-nzb"}}, nzb, nil, nil)
			c := newTestClient(t, srv.URL+"/api")

			var buf bytes.Buffer
			info, err := c.Get(context.Background(), testGUID, &buf)
			Assert.That(err).IsOk()
			Assert.That(info).IsNotNil()
			Assert.That(buf.Bytes()).IsEqualTo(nzb)
		})
	}
}

// TestGetAPIErrorRedacted checks that an API key or password quoted in an
// indexer's error description is removed, with a 2xx or a non-2xx status.
func TestGetAPIErrorRedacted(t *testing.T) {
	const password = "s3cret-pass"
	body := []byte(`<error code="100" description="Incorrect user credentials (apikey=` + testAPIKey +
		`, escaped=` + url.QueryEscape(testAPIKey) + `, password=` + password + `)"/>`)
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			Assert := assert.With(t)

			srv := serveNZB(t, status, nil, body, nil, nil)
			u, err := url.Parse(srv.URL + "/api")
			Assert.That(err).IsOk()
			stopOnFailure(t)
			u.User = url.UserPassword("user", password)
			c := newTestClient(t, u.String())

			var buf bytes.Buffer
			_, err = c.Get(context.Background(), testGUID, &buf)
			var apiErr *Error
			Assert.That(err).IsErrorAs(&apiErr)
			stopOnFailure(t)
			Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
			Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
			Assert.That(strings.Contains(err.Error(), url.QueryEscape(testAPIKey))).IsFalse()
			Assert.That(strings.Contains(err.Error(), password)).IsFalse()
			Assert.That(strings.Contains(err.Error(), "xxxxx")).IsTrue()
		})
	}
}

func TestGetAPIError(t *testing.T) {
	body := readTestdata(t, "error.xml")
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			Assert := assert.With(t)

			srv := serveNZB(t, status, http.Header{"Content-Type": {"text/xml"}}, body, nil, nil)
			c := newTestClient(t, srv.URL+"/api")

			var buf bytes.Buffer
			info, err := c.Get(context.Background(), testGUID, &buf)
			Assert.That(info).IsNil()
			Assert.That(buf.Len()).IsEqualTo(0)

			var apiErr *Error
			Assert.That(err).IsErrorAs(&apiErr)
			stopOnFailure(t)
			Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
		})
	}
}

func TestGetErrorCodes(t *testing.T) {
	tests := map[string]struct {
		body string
		code int
	}{
		"no such item":   {`<error code="300" description="No such GUID"/>`, ErrCodeNoSuchItem},
		"request limit":  {`<error code="500" description="Request limit reached"/>`, ErrCodeRequestLimit},
		"download limit": {`<?xml version="1.0"?>` + "\n" + `<error code="501" description="Download limit reached"/>`, ErrCodeDownloadLimit},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			srv := serveNZB(t, http.StatusOK, nil, []byte(tc.body), nil, nil)
			c := newTestClient(t, srv.URL+"/api")

			var buf bytes.Buffer
			_, err := c.Get(context.Background(), testGUID, &buf)
			Assert.That(buf.Len()).IsEqualTo(0)

			var apiErr *Error
			Assert.That(err).IsErrorAs(&apiErr)
			stopOnFailure(t)
			Assert.That(apiErr.Code).IsEqualTo(tc.code)
		})
	}
}

// TestGetMalformedError checks that an <error> document that cannot be
// decoded is reported, not written to w.
func TestGetMalformedError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveNZB(t, http.StatusOK, nil, []byte(`<error code="abc"/>`), nil, nil)
	c := newTestClient(t, srv.URL+"/api")

	var buf bytes.Buffer
	info, err := c.Get(context.Background(), testGUID, &buf)
	Assert.That(info).IsNil()
	Assert.That(err).IsError()
	Assert.That(buf.Len()).IsEqualTo(0)
	var apiErr *Error
	Assert.That(err).IsNotErrorAs(&apiErr)
}

func TestGetUnexpectedResponse(t *testing.T) {
	tests := map[string]struct {
		contentType string
		body        []byte
		want        string
	}{
		"html": {
			contentType: "text/html",
			body:        []byte("<!DOCTYPE html>\n<html><body>Log in</body></html>"),
			want:        `newznab: unexpected response: root element "html", Content-Type "text/html"`,
		},
		"rss": {
			contentType: "application/rss+xml",
			body:        readTestdata(t, "empty.xml"),
			want:        `newznab: unexpected response: root element "rss", Content-Type "application/rss+xml"`,
		},
		"text": {
			contentType: "text/plain",
			body:        []byte("Invalid API key"),
			want:        `newznab: unexpected response: body is not XML, Content-Type "text/plain"`,
		},
		"gzip": {
			body: []byte{0x1f, 0x8b, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xff},
			want: `newznab: unexpected response: body is not XML`,
		},
		"empty": {
			body: nil,
			want: `newznab: unexpected response: body is not XML`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			// Without a Content-Type, net/http would sniff one.
			header := http.Header{"Content-Type": {tc.contentType}}
			if tc.contentType == "" {
				header["Content-Type"] = nil
			}
			srv := serveNZB(t, http.StatusOK, header, tc.body, nil, nil)
			c := newTestClient(t, srv.URL+"/api")

			var buf bytes.Buffer
			info, err := c.Get(context.Background(), testGUID, &buf)
			Assert.That(info).IsNil()
			Assert.That(err).Wraps(ErrUnexpectedResponse)
			Assert.That(buf.Len()).IsEqualTo(0)
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo(tc.want)
		})
	}
}

func TestGetUnexpectedStatus(t *testing.T) {
	Assert := assert.With(t)

	srv := serveNZB(t, http.StatusInternalServerError, http.Header{"Content-Type": {"text/plain"}},
		[]byte("internal error"), nil, nil)
	c := newTestClient(t, srv.URL+"/api")

	var buf bytes.Buffer
	info, err := c.Get(context.Background(), testGUID, &buf)
	Assert.That(info).IsNil()
	Assert.That(err).Wraps(ErrUnexpectedStatus)
	Assert.That(buf.Len()).IsEqualTo(0)
}

// errWrite is returned by failingWriter.
var errWrite = errors.New("disk full")

// failingWriter fails every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestGetWriteError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveNZB(t, http.StatusOK, nil, readTestdata(t, "get.nzb"), nil, nil)
	c := newTestClient(t, srv.URL+"/api")

	info, err := c.Get(context.Background(), testGUID, failingWriter{})
	Assert.That(info).IsNil()
	Assert.That(err).Wraps(errWrite)
	stopOnFailure(t)
	Assert.That(err.Error()).HasPrefix("newznab: copying NZB: ")
}

// TestGetTransportErrorRedacted checks that a failed request does not reveal
// the API key or the endpoint's password.
func TestGetTransportErrorRedacted(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://user:p%40ss@indexer.example/api",
		WithHTTPClient(&http.Client{Transport: blockingTransport{}}))
	info, err := c.Get(context.Background(), testGUID, &bytes.Buffer{})
	Assert.That(info).IsNil()
	Assert.That(err).Wraps(errBlocked)
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
	Assert.That(strings.Contains(err.Error(), "p@ss")).IsFalse()
	Assert.That(strings.Contains(err.Error(), "p%40ss")).IsFalse()
	Assert.That(strings.Contains(err.Error(), testGUID)).IsTrue()
}

// errRead is returned by brokenBody.
var errRead = errors.New("connection reset")

// brokenBody fails every read with errRead.
type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errRead }
func (brokenBody) Close() error             { return nil }

// brokenBodyTransport answers every request with a 200 status and a body
// that fails to read.
type brokenBodyTransport struct{}

func (brokenBodyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Body:       brokenBody{},
		Request:    r,
		Header:     http.Header{},
	}, nil
}

func TestGetReadError(t *testing.T) {
	Assert := assert.With(t)

	c := newTestClient(t, "https://indexer.example/api",
		WithHTTPClient(&http.Client{Transport: brokenBodyTransport{}}))
	var buf bytes.Buffer
	info, err := c.Get(context.Background(), testGUID, &buf)
	Assert.That(info).IsNil()
	Assert.That(err).Wraps(errRead)
	Assert.That(buf.Len()).IsEqualTo(0)
	stopOnFailure(t)
	Assert.That(err.Error()).HasPrefix("newznab: reading NZB: ")
}

func TestGetCanceled(t *testing.T) {
	Assert := assert.With(t)

	srv := serveNZB(t, http.StatusOK, nil, readTestdata(t, "get.nzb"), nil, nil)
	c := newTestClient(t, srv.URL+"/api")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var buf bytes.Buffer
	info, err := c.Get(ctx, testGUID, &buf)
	Assert.That(info).IsNil()
	Assert.That(err).Wraps(context.Canceled)
	Assert.That(buf.Len()).IsEqualTo(0)
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
}

func ExampleClient_Get() {
	// A stand-in for an indexer, which answers searches with a feed and
	// get requests with an NZB.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "get" {
			w.Header().Set("Content-Disposition", `attachment; filename="The.Odyssey.2026.nzb"`)
			http.ServeFile(w, r, filepath.Join("testdata", "get.nzb"))
			return
		}
		http.ServeFile(w, r, filepath.Join("testdata", "search.xml"))
	}))
	defer srv.Close()

	client, err := New(srv.URL+"/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}

	feed, err := client.Search(context.Background(), WithQuery("the odyssey 2026"))
	if err != nil {
		fmt.Println(err)
		return
	}
	id, ok := feed.Channel.Items[0].ID()
	if !ok {
		fmt.Println("no release ID")
		return
	}

	var nzb bytes.Buffer
	info, err := client.Get(context.Background(), id, &nzb)
	var apiErr *Error
	switch {
	case errors.As(err, &apiErr):
		fmt.Println("indexer error:", apiErr.Code, apiErr.Description)
		return
	case err != nil:
		fmt.Println(err)
		return
	}
	fmt.Println(id)
	fmt.Println(info.Filename, info.Size == int64(nzb.Len()))
	// Output:
	// 6e26d2a6f7174dfe8e40d8726c161fec
	// The.Odyssey.2026.nzb true
}
