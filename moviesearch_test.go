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

// The shared ID options work with both TVSearch and MovieSearch.
var _ interface {
	TVSearchOption
	MovieSearchOption
} = IDOption(nil)

func TestMovieSearchURL(t *testing.T) {
	// base holds the parameters every movie search sends.
	base := func(extra url.Values) url.Values {
		v := url.Values{"t": {"movie"}, "apikey": {testAPIKey}, "o": {"xml"}}
		for name, values := range extra {
			v[name] = values
		}
		return v
	}
	tests := map[string]struct {
		endpoint string
		opts     []MovieSearchOption
		want     url.Values
	}{
		"no options": {
			opts: nil,
			want: base(nil),
		},
		"common options": {
			opts: []MovieSearchOption{
				WithQuery("a movie"), WithCategories(2030, 2040), WithAttrs(AttrIMDB),
				WithAttrs(AttrIMDBTitle), WithExtended(), WithLimit(10), WithOffset(20),
				WithMaxAge(30), WithDeleteFromCart(),
			},
			want: base(url.Values{
				"q": {"a movie"}, "cat": {"2030,2040"}, "attrs": {"imdb,imdbtitle"},
				"extended": {"1"}, "limit": {"10"}, "offset": {"20"}, "maxage": {"30"},
				"del": {"1"},
			}),
		},
		"IMDb ID padded to seven digits": {
			opts: []MovieSearchOption{WithIMDbID(63350)},
			want: base(url.Values{"imdbid": {"0063350"}}),
		},
		"short IMDb ID padded": {
			opts: []MovieSearchOption{WithIMDbID(1)},
			want: base(url.Values{"imdbid": {"0000001"}}),
		},
		"eight-digit IMDb ID": {
			opts: []MovieSearchOption{WithIMDbID(12345678)},
			want: base(url.Values{"imdbid": {"12345678"}}),
		},
		"TMDB ID": {
			opts: []MovieSearchOption{WithTMDBID(603)},
			want: base(url.Values{"tmdbid": {"603"}}),
		},
		"Trakt ID": {
			opts: []MovieSearchOption{WithTraktID(481)},
			want: base(url.Values{"traktid": {"481"}}),
		},
		"every movie ID": {
			opts: []MovieSearchOption{WithIMDbID(63350), WithTMDBID(10331), WithTraktID(7106)},
			want: base(url.Values{"imdbid": {"0063350"}, "tmdbid": {"10331"}, "traktid": {"7106"}}),
		},
		"genre": {
			opts: []MovieSearchOption{WithGenre("Romance")},
			want: base(url.Values{"genre": {"Romance"}}),
		},
		"genre sent as given": {
			opts: []MovieSearchOption{WithGenre("Science Fiction & Fantasy")},
			want: base(url.Values{"genre": {"Science Fiction & Fantasy"}}),
		},
		"overrides": {
			opts: []MovieSearchOption{
				WithIMDbID(1), WithIMDbID(2), WithTMDBID(3), WithTMDBID(4),
				WithTraktID(5), WithTraktID(6), WithGenre("Drama"), WithGenre("Horror"),
			},
			want: base(url.Values{
				"imdbid": {"0000002"}, "tmdbid": {"4"}, "traktid": {"6"}, "genre": {"Horror"},
			}),
		},
		"all options": {
			opts: []MovieSearchOption{
				WithQuery("night living dead"), WithIMDbID(63350), WithTMDBID(10331),
				WithGenre("Horror"), WithCategories(2040), WithLimit(5),
			},
			want: base(url.Values{
				"q": {"night living dead"}, "imdbid": {"0063350"}, "tmdbid": {"10331"},
				"genre": {"Horror"}, "cat": {"2040"}, "limit": {"5"},
			}),
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			opts:     []MovieSearchOption{WithIMDbID(63350)},
			want:     base(url.Values{"r": {"1"}, "imdbid": {"0063350"}}),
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

			var p movieSearchParams
			for _, opt := range tc.opts {
				opt.applyMovieSearch(&p)
			}
			Assert.That(p.validate()).IsOk()

			u := c.movieSearchURL(&p)
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

func TestMovieSearchInvalidOption(t *testing.T) {
	tests := map[string]struct {
		opt  MovieSearchOption
		want string
	}{
		"blank query":       {WithQuery(" "), "query must not be empty or blank"},
		"zero category":     {WithCategories(0), "category 0 is not positive"},
		"comma attr":        {WithAttrs("imdb,genre"), `attribute name "imdb,genre" contains a comma`},
		"negative limit":    {WithLimit(-1), "limit -1 is negative"},
		"negative offset":   {WithOffset(-1), "offset -1 is negative"},
		"negative max age":  {WithMaxAge(-1), "max age -1 is negative"},
		"zero IMDb ID":      {WithIMDbID(0), "IMDb ID 0 is not positive"},
		"negative IMDb ID":  {WithIMDbID(-5), "IMDb ID -5 is not positive"},
		"zero TMDB ID":      {WithTMDBID(0), "TMDB ID 0 is not positive"},
		"negative TMDB ID":  {WithTMDBID(-4), "TMDB ID -4 is not positive"},
		"zero Trakt ID":     {WithTraktID(0), "Trakt ID 0 is not positive"},
		"negative Trakt ID": {WithTraktID(-6), "Trakt ID -6 is not positive"},
		"empty genre":       {WithGenre(""), "genre must not be empty or blank"},
		"blank genre":       {WithGenre(" \t"), "genre must not be empty or blank"},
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

			feed, err := c.MovieSearch(context.Background(), tc.opt)
			Assert.That(feed).IsNil()
			Assert.That(err).Wraps(ErrInvalidOption)
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo("newznab: invalid option: " + tc.want)
			Assert.That(int(requests.Load())).IsEqualTo(0)
		})
	}
}

func TestMovieSearch(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveFile(t, "moviesearch.xml", &query)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.MovieSearch(context.Background(),
		WithIMDbID(63350), WithGenre("Horror"), WithCategories(2030, 2040), WithExtended())
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(query).IsEqualTo(url.Values{
		"t":        {"movie"},
		"apikey":   {testAPIKey},
		"o":        {"xml"},
		"imdbid":   {"0063350"},
		"genre":    {"Horror"},
		"cat":      {"2030,2040"},
		"extended": {"1"},
	})

	Assert.That(feed.Channel.Response).IsEqualTo(Response{Offset: 0, Total: 2})
	Assert.That(len(feed.Channel.Items)).IsEqualTo(2)
	stopOnFailure(t)

	item := feed.Channel.Items[0]
	Assert.That(item.Title).IsEqualTo("Night.of.the.Living.Dead.1968.720p.BluRay.DTS.x264-TEAM")
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{2000, 2040})
	size, ok := item.Size()
	Assert.That(ok).IsTrue()
	Assert.That(size).IsEqualTo(int64(4294967295))
	for name, want := range map[string]string{
		AttrIMDB:      "0063350",
		AttrIMDBTitle: "Night of the Living Dead",
		AttrIMDBYear:  "1968",
		AttrIMDBScore: "7.8",
		AttrGenre:     "Horror, Thriller",
		AttrTMDBID:    "10331",
		AttrCoverURL:  "http://servername.com/covers/movies/0063350-cover.jpg",
	} {
		got, ok := item.Attr(name)
		Assert.That(ok).IsTrue()
		Assert.That(got).IsEqualTo(want)
	}

	// A release with only the default attributes.
	item = feed.Channel.Items[1]
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{2000, 2030})
	imdb, ok := item.Attr(AttrIMDB)
	Assert.That(ok).IsTrue()
	Assert.That(imdb).IsEqualTo("0063350")
	_, ok = item.Attr(AttrIMDBTitle)
	Assert.That(ok).IsFalse()
}

func TestMovieSearchAPIError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "error.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.MovieSearch(context.Background(), WithIMDbID(63350))
	Assert.That(feed).IsNil()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)
	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
}

func ExampleClient_MovieSearch() {
	// A stand-in for an indexer.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("testdata", "moviesearch.xml"))
	}))
	defer srv.Close()

	client, err := New(srv.URL+"/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}

	feed, err := client.MovieSearch(context.Background(),
		WithIMDbID(63350),
		WithCategories(2000),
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
		imdb, _ := item.Attr(AttrIMDB)
		fmt.Printf("tt%s %s\n", imdb, item.Title)
	}
	// Output:
	// tt0063350 Night.of.the.Living.Dead.1968.720p.BluRay.DTS.x264-TEAM
	// tt0063350 Night.of.the.Living.Dead.1968.DVDRip.XviD-TEAM
}
