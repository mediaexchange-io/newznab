package newznab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/aegisdesign-io/assert"
)

// The common options work with BookSearch.
var _ BookSearchOption = CommonOption(nil)

func TestBookSearchURL(t *testing.T) {
	// base holds the parameters every book search sends.
	base := func(extra url.Values) url.Values {
		v := url.Values{"t": {"book"}, "apikey": {testAPIKey}, "o": {"xml"}}
		for name, values := range extra {
			v[name] = values
		}
		return v
	}
	tests := map[string]struct {
		endpoint string
		opts     []BookSearchOption
		want     url.Values
	}{
		"no options": {
			opts: nil,
			want: base(nil),
		},
		"common options": {
			opts: []BookSearchOption{
				WithQuery("folk lore"), WithCategories(7010, 7020), WithAttrs(AttrAuthor),
				WithAttrs(AttrBookTitle), WithExtended(), WithLimit(10), WithOffset(20),
				WithMaxAge(30), WithDeleteFromCart(),
			},
			want: base(url.Values{
				"q": {"folk lore"}, "cat": {"7010,7020"}, "attrs": {"author,booktitle"},
				"extended": {"1"}, "limit": {"10"}, "offset": {"20"}, "maxage": {"30"},
				"del": {"1"},
			}),
		},
		"title": {
			opts: []BookSearchOption{WithTitle("Weather and Folk Lore")},
			want: base(url.Values{"title": {"Weather and Folk Lore"}}),
		},
		"author": {
			opts: []BookSearchOption{WithAuthor("Charles Dack")},
			want: base(url.Values{"author": {"Charles Dack"}}),
		},
		"text sent as given": {
			opts: []BookSearchOption{WithTitle(" Pride & Prejudice, Vol. 1 "), WithAuthor("Austen, Jane")},
			want: base(url.Values{"title": {" Pride & Prejudice, Vol. 1 "}, "author": {"Austen, Jane"}}),
		},
		"overrides": {
			opts: []BookSearchOption{
				WithTitle("a"), WithTitle("b"), WithAuthor("c"), WithAuthor("d"),
			},
			want: base(url.Values{"title": {"b"}, "author": {"d"}}),
		},
		"all options": {
			opts: []BookSearchOption{
				WithTitle("Weather and Folk Lore"), WithAuthor("Charles Dack"),
				WithCategories(7020), WithLimit(5),
			},
			want: base(url.Values{
				"title": {"Weather and Folk Lore"}, "author": {"Charles Dack"},
				"cat": {"7020"}, "limit": {"5"},
			}),
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			opts:     []BookSearchOption{WithAuthor("Charles Dack")},
			want:     base(url.Values{"r": {"1"}, "author": {"Charles Dack"}}),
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

			var p bookSearchParams
			for _, opt := range tc.opts {
				opt.applyBookSearch(&p)
			}
			Assert.That(p.validate()).IsOk()

			u := c.bookSearchURL(&p)
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

func TestBookSearchInvalidOption(t *testing.T) {
	tests := map[string]struct {
		opt  BookSearchOption
		want string
	}{
		"blank query":    {WithQuery(" "), "query must not be empty or blank"},
		"zero category":  {WithCategories(0), "category 0 is not positive"},
		"comma attr":     {WithAttrs("author,pages"), `attribute name "author,pages" contains a comma`},
		"negative limit": {WithLimit(-1), "limit -1 is negative"},
		"empty title":    {WithTitle(""), "title must not be empty or blank"},
		"blank title":    {WithTitle(" \t"), "title must not be empty or blank"},
		"empty author":   {WithAuthor(""), "author must not be empty or blank"},
		"blank author":   {WithAuthor("\n"), "author must not be empty or blank"},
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

			feed, err := c.BookSearch(context.Background(), tc.opt)
			Assert.That(feed).IsNil()
			Assert.That(err).Wraps(ErrInvalidOption)
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo("newznab: invalid option: " + tc.want)
			Assert.That(int(requests.Load())).IsEqualTo(0)
		})
	}
}

func TestBookSearch(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveFile(t, "booksearch.xml", &query)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.BookSearch(context.Background(),
		WithTitle("Weather and Folk Lore"), WithAuthor("Charles Dack"),
		WithCategories(7010, 7020), WithExtended())
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(query).IsEqualTo(url.Values{
		"t":        {"book"},
		"apikey":   {testAPIKey},
		"o":        {"xml"},
		"title":    {"Weather and Folk Lore"},
		"author":   {"Charles Dack"},
		"cat":      {"7010,7020"},
		"extended": {"1"},
	})

	Assert.That(feed.Channel.Response).IsEqualTo(Response{Offset: 0, Total: 2})
	Assert.That(len(feed.Channel.Items)).IsEqualTo(2)
	stopOnFailure(t)

	item := feed.Channel.Items[0]
	Assert.That(item.Title).IsEqualTo("A.Public.Domain.Book.Name")
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{7000, 7020})
	size, ok := item.Size()
	Assert.That(ok).IsTrue()
	Assert.That(size).IsEqualTo(int64(144967295))
	for name, want := range map[string]string{
		AttrBookTitle:   "Weather and Folk Lore of Peterborough and District",
		AttrAuthor:      "Charles Dack",
		AttrPublisher:   "Peterborough Natural History Society",
		AttrPublishDate: "Tue, 22 Jun 2010 06:54:22 +0100",
		AttrPages:       "123",
		AttrReview:      "This book is a classic",
		AttrCoverURL:    "http://servername.com/covers/book/12345.jpg",
	} {
		got, ok := item.Attr(name)
		Assert.That(ok).IsTrue()
		Assert.That(got).IsEqualTo(want)
	}

	// A release that names the book's title "title", as the specification's
	// example does, rather than "booktitle".
	item = feed.Channel.Items[1]
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{7000, 7010})
	author, ok := item.Attr(AttrAuthor)
	Assert.That(ok).IsTrue()
	Assert.That(author).IsEqualTo("Charles Dack")
	title, ok := item.Attr("title")
	Assert.That(ok).IsTrue()
	Assert.That(title).IsEqualTo("Weather and Folk Lore of Peterborough and District")
	_, ok = item.Attr(AttrBookTitle)
	Assert.That(ok).IsFalse()
}

func TestBookSearchAPIError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "error.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.BookSearch(context.Background(), WithAuthor("Charles Dack"))
	Assert.That(feed).IsNil()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)
	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
}

func ExampleClient_BookSearch() {
	// A stand-in for an indexer.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("testdata", "booksearch.xml"))
	}))
	defer srv.Close()

	client, err := New(srv.URL+"/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}

	feed, err := client.BookSearch(context.Background(),
		WithAuthor("Charles Dack"),
		WithCategories(7020),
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

	for _, item := range feed.Channel.Items {
		author, _ := item.Attr(AttrAuthor)
		fmt.Printf("%s: %s\n", author, item.Title)
	}
	// Output:
	// Charles Dack: A.Public.Domain.Book.Name
	// Charles Dack: Charles.Dack-Weather.and.Folk.Lore-Magazine-EPUB
}
