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

func TestTVSearchURL(t *testing.T) {
	// base holds the parameters every TV search sends.
	base := func(extra url.Values) url.Values {
		v := url.Values{"t": {"tvsearch"}, "apikey": {testAPIKey}, "o": {"xml"}}
		for name, values := range extra {
			v[name] = values
		}
		return v
	}
	tests := map[string]struct {
		endpoint string
		opts     []TVSearchOption
		want     url.Values
	}{
		"no options": {
			opts: nil,
			want: base(nil),
		},
		"common options": {
			opts: []TVSearchOption{
				WithQuery("a tv show"), WithCategories(5030, 5040), WithAttrs(AttrSeason),
				WithAttrs(AttrEpisode), WithExtended(), WithLimit(10), WithOffset(20),
				WithMaxAge(30), WithDeleteFromCart(),
			},
			want: base(url.Values{
				"q": {"a tv show"}, "cat": {"5030,5040"}, "attrs": {"season,episode"},
				"extended": {"1"}, "limit": {"10"}, "offset": {"20"}, "maxage": {"30"},
				"del": {"1"},
			}),
		},
		"TVDB ID": {
			opts: []TVSearchOption{WithTVDBID(73739)},
			want: base(url.Values{"tvdbid": {"73739"}}),
		},
		"TVMaze ID": {
			opts: []TVSearchOption{WithTVMazeID(73)},
			want: base(url.Values{"tvmazeid": {"73"}}),
		},
		"TMDB ID": {
			opts: []TVSearchOption{WithTMDBID(1399)},
			want: base(url.Values{"tmdbid": {"1399"}}),
		},
		"IMDb ID padded to seven digits": {
			opts: []TVSearchOption{WithIMDbID(944947)},
			want: base(url.Values{"imdbid": {"0944947"}}),
		},
		"short IMDb ID padded": {
			opts: []TVSearchOption{WithIMDbID(1)},
			want: base(url.Values{"imdbid": {"0000001"}}),
		},
		"eight-digit IMDb ID": {
			opts: []TVSearchOption{WithIMDbID(12345678)},
			want: base(url.Values{"imdbid": {"12345678"}}),
		},
		"Trakt ID": {
			opts: []TVSearchOption{WithTraktID(1390)},
			want: base(url.Values{"traktid": {"1390"}}),
		},
		"rage ID": {
			opts: []TVSearchOption{WithRageID(12345)},
			want: base(url.Values{"rid": {"12345"}}),
		},
		"every show ID": {
			opts: []TVSearchOption{
				WithTVDBID(73739), WithTVMazeID(73), WithTMDBID(1399), WithIMDbID(944947),
				WithTraktID(1390), WithRageID(12345),
			},
			want: base(url.Values{
				"tvdbid": {"73739"}, "tvmazeid": {"73"}, "tmdbid": {"1399"},
				"imdbid": {"0944947"}, "traktid": {"1390"}, "rid": {"12345"},
			}),
		},
		"season and episode": {
			opts: []TVSearchOption{WithSeason("3"), WithEpisode("2")},
			want: base(url.Values{"season": {"3"}, "ep": {"2"}}),
		},
		"season zero sent": {
			opts: []TVSearchOption{WithSeason("0"), WithEpisode("0")},
			want: base(url.Values{"season": {"0"}, "ep": {"0"}}),
		},
		"prefixed season and episode": {
			opts: []TVSearchOption{WithSeason("S13"), WithEpisode("E10")},
			want: base(url.Values{"season": {"S13"}, "ep": {"E10"}}),
		},
		"daily show": {
			opts: []TVSearchOption{WithSeason("2016"), WithEpisode("08/14")},
			want: base(url.Values{"season": {"2016"}, "ep": {"08/14"}}),
		},
		"overrides": {
			opts: []TVSearchOption{
				WithTVDBID(1), WithTVDBID(2), WithTVMazeID(3), WithTVMazeID(4),
				WithTMDBID(5), WithTMDBID(6), WithIMDbID(7), WithIMDbID(8),
				WithTraktID(9), WithTraktID(10), WithRageID(11), WithRageID(12),
				WithSeason("1"), WithSeason("4"), WithEpisode("1"), WithEpisode("7"),
			},
			want: base(url.Values{
				"tvdbid": {"2"}, "tvmazeid": {"4"}, "tmdbid": {"6"}, "imdbid": {"0000008"},
				"traktid": {"10"}, "rid": {"12"}, "season": {"4"}, "ep": {"7"},
			}),
		},
		"all options": {
			opts: []TVSearchOption{
				WithQuery("show"), WithTVDBID(73739), WithTVMazeID(73), WithRageID(12345),
				WithSeason("3"), WithEpisode("2"), WithCategories(5040), WithLimit(5),
			},
			want: base(url.Values{
				"q": {"show"}, "tvdbid": {"73739"}, "tvmazeid": {"73"}, "rid": {"12345"},
				"season": {"3"}, "ep": {"2"}, "cat": {"5040"}, "limit": {"5"},
			}),
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			opts:     []TVSearchOption{WithSeason("1")},
			want:     base(url.Values{"r": {"1"}, "season": {"1"}}),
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

			var p tvSearchParams
			for _, opt := range tc.opts {
				opt.applyTVSearch(&p)
			}
			Assert.That(p.validate()).IsOk()

			u := c.tvSearchURL(&p)
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

func TestTVSearchInvalidOption(t *testing.T) {
	tests := map[string]struct {
		opt  TVSearchOption
		want string
	}{
		"blank query":        {WithQuery(" "), "query must not be empty or blank"},
		"zero category":      {WithCategories(0), "category 0 is not positive"},
		"comma attr":         {WithAttrs("season,episode"), `attribute name "season,episode" contains a comma`},
		"negative limit":     {WithLimit(-1), "limit -1 is negative"},
		"zero TVDB ID":       {WithTVDBID(0), "TVDB ID 0 is not positive"},
		"negative TVDB ID":   {WithTVDBID(-1), "TVDB ID -1 is not positive"},
		"zero TVMaze ID":     {WithTVMazeID(0), "TVMaze ID 0 is not positive"},
		"negative TVMaze ID": {WithTVMazeID(-2), "TVMaze ID -2 is not positive"},
		"zero TMDB ID":       {WithTMDBID(0), "TMDB ID 0 is not positive"},
		"negative TMDB ID":   {WithTMDBID(-4), "TMDB ID -4 is not positive"},
		"zero IMDb ID":       {WithIMDbID(0), "IMDb ID 0 is not positive"},
		"negative IMDb ID":   {WithIMDbID(-5), "IMDb ID -5 is not positive"},
		"zero Trakt ID":      {WithTraktID(0), "Trakt ID 0 is not positive"},
		"negative Trakt ID":  {WithTraktID(-6), "Trakt ID -6 is not positive"},
		"zero rage ID":       {WithRageID(0), "TVRage ID 0 is not positive"},
		"negative rage ID":   {WithRageID(-3), "TVRage ID -3 is not positive"},
		"empty season":       {WithSeason(""), "season must not be empty or blank"},
		"blank season":       {WithSeason(" "), "season must not be empty or blank"},
		"empty episode":      {WithEpisode(""), "episode must not be empty or blank"},
		"blank episode":      {WithEpisode("\t"), "episode must not be empty or blank"},
		"episode alone":      {WithEpisode("2"), "episode requires a season"},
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

			feed, err := c.TVSearch(context.Background(), tc.opt)
			Assert.That(feed).IsNil()
			Assert.That(err).Wraps(ErrInvalidOption)
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo("newznab: invalid option: " + tc.want)
			Assert.That(int(requests.Load())).IsEqualTo(0)
		})
	}
}

func TestTVSearch(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveFile(t, "tvsearch.xml", &query)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.TVSearch(context.Background(),
		WithTVDBID(73739), WithSeason("3"), WithEpisode("2"), WithCategories(5030, 5040))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(query).IsEqualTo(url.Values{
		"t":      {"tvsearch"},
		"apikey": {testAPIKey},
		"o":      {"xml"},
		"tvdbid": {"73739"},
		"season": {"3"},
		"ep":     {"2"},
		"cat":    {"5030,5040"},
	})

	Assert.That(feed.Channel.Response).IsEqualTo(Response{Offset: 0, Total: 2})
	Assert.That(len(feed.Channel.Items)).IsEqualTo(2)
	stopOnFailure(t)

	item := feed.Channel.Items[0]
	Assert.That(item.Title).IsEqualTo("A.Public.Domain.Show.S03E02.720p.HDTV.x264-TEAM")
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{5000, 5040})
	for name, want := range map[string]string{
		AttrSeason:   "3",
		AttrEpisode:  "2",
		AttrTVDBID:   "73739",
		AttrTVMazeID: "73",
		AttrTMDBID:   "1399",
		AttrIMDBID:   "tt0944947",
		AttrTraktID:  "1390",
		AttrTVTitle:  "A Public Domain Show",
	} {
		got, ok := item.Attr(name)
		Assert.That(ok).IsTrue()
		Assert.That(got).IsEqualTo(want)
	}
	_, ok := item.Attr(AttrRageID)
	Assert.That(ok).IsFalse()

	// An older release still carries a TVRage ID.
	rageID, ok := feed.Channel.Items[1].Attr(AttrRageID)
	Assert.That(ok).IsTrue()
	Assert.That(rageID).IsEqualTo("12345")
}

func TestTVSearchAPIError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "error.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.TVSearch(context.Background(), WithTVDBID(73739))
	Assert.That(feed).IsNil()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)
	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
}

func ExampleClient_TVSearch() {
	// A stand-in for an indexer.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("testdata", "tvsearch.xml"))
	}))
	defer srv.Close()

	client, err := New(srv.URL+"/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}

	feed, err := client.TVSearch(context.Background(),
		WithTVDBID(73739),
		WithSeason("3"),
		WithEpisode("2"),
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
		season, _ := item.Attr(AttrSeason)
		episode, _ := item.Attr(AttrEpisode)
		fmt.Printf("S%sE%s %s\n", season, episode, item.Title)
	}
	// Output:
	// S3E2 A.Public.Domain.Show.S03E02.720p.HDTV.x264-TEAM
	// S3E2 A.Public.Domain.Show.S03E02.XviD-TEAM
}
