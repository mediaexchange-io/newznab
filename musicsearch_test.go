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

// The common options work with MusicSearch.
var _ MusicSearchOption = CommonOption(nil)

func TestMusicSearchURL(t *testing.T) {
	// base holds the parameters every music search sends.
	base := func(extra url.Values) url.Values {
		v := url.Values{"t": {"music"}, "apikey": {testAPIKey}, "o": {"xml"}}
		for name, values := range extra {
			v[name] = values
		}
		return v
	}
	tests := map[string]struct {
		endpoint string
		opts     []MusicSearchOption
		want     url.Values
	}{
		"no options": {
			opts: nil,
			want: base(nil),
		},
		"common options": {
			opts: []MusicSearchOption{
				WithQuery("groovy"), WithCategories(3010, 3040), WithAttrs(AttrArtist),
				WithAttrs(AttrAlbum), WithExtended(), WithLimit(10), WithOffset(20),
				WithMaxAge(30), WithDeleteFromCart(),
			},
			want: base(url.Values{
				"q": {"groovy"}, "cat": {"3010,3040"}, "attrs": {"artist,album"},
				"extended": {"1"}, "limit": {"10"}, "offset": {"20"}, "maxage": {"30"},
				"del": {"1"},
			}),
		},
		"artist": {
			opts: []MusicSearchOption{WithArtist("Bob Smith")},
			want: base(url.Values{"artist": {"Bob Smith"}}),
		},
		"album": {
			opts: []MusicSearchOption{WithAlbum("Groovy Tunes")},
			want: base(url.Values{"album": {"Groovy Tunes"}}),
		},
		"label": {
			opts: []MusicSearchOption{WithLabel("Epic Music")},
			want: base(url.Values{"label": {"Epic Music"}}),
		},
		"track": {
			opts: []MusicSearchOption{WithTrack("track one")},
			want: base(url.Values{"track": {"track one"}}),
		},
		"text sent as given": {
			opts: []MusicSearchOption{WithArtist("Simon & Garfunkel"), WithAlbum(" Bookends, Live ")},
			want: base(url.Values{"artist": {"Simon & Garfunkel"}, "album": {" Bookends, Live "}}),
		},
		"year": {
			opts: []MusicSearchOption{WithYear(2011)},
			want: base(url.Values{"year": {"2011"}}),
		},
		"earliest and latest years": {
			opts: []MusicSearchOption{WithYear(1000), WithYear(9999)},
			want: base(url.Values{"year": {"9999"}}),
		},
		"genre ID": {
			opts: []MusicSearchOption{WithGenreIDs(7)},
			want: base(url.Values{"genre": {"7"}}),
		},
		"genre IDs appended": {
			opts: []MusicSearchOption{WithGenreIDs(1, 2), WithGenreIDs(30)},
			want: base(url.Values{"genre": {"1,2,30"}}),
		},
		"no genre IDs": {
			opts: []MusicSearchOption{WithGenreIDs()},
			want: base(nil),
		},
		"overrides": {
			opts: []MusicSearchOption{
				WithArtist("a"), WithArtist("b"), WithAlbum("c"), WithAlbum("d"),
				WithLabel("e"), WithLabel("f"), WithTrack("g"), WithTrack("h"),
				WithYear(1999), WithYear(2000),
			},
			want: base(url.Values{
				"artist": {"b"}, "album": {"d"}, "label": {"f"}, "track": {"h"}, "year": {"2000"},
			}),
		},
		"all options": {
			opts: []MusicSearchOption{
				WithArtist("Bob Smith"), WithAlbum("Groovy Tunes"), WithLabel("Epic Music"),
				WithTrack("track two"), WithYear(2011), WithGenreIDs(4), WithCategories(3010),
				WithLimit(5),
			},
			want: base(url.Values{
				"artist": {"Bob Smith"}, "album": {"Groovy Tunes"}, "label": {"Epic Music"},
				"track": {"track two"}, "year": {"2011"}, "genre": {"4"}, "cat": {"3010"},
				"limit": {"5"},
			}),
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			opts:     []MusicSearchOption{WithArtist("Bob Smith")},
			want:     base(url.Values{"r": {"1"}, "artist": {"Bob Smith"}}),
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

			var p musicSearchParams
			for _, opt := range tc.opts {
				opt.applyMusicSearch(&p)
			}
			Assert.That(p.validate()).IsOk()

			u := c.musicSearchURL(&p)
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

func TestMusicSearchInvalidOption(t *testing.T) {
	tests := map[string]struct {
		opt  MusicSearchOption
		want string
	}{
		"blank query":       {WithQuery(" "), "query must not be empty or blank"},
		"zero category":     {WithCategories(0), "category 0 is not positive"},
		"comma attr":        {WithAttrs("artist,album"), `attribute name "artist,album" contains a comma`},
		"negative limit":    {WithLimit(-1), "limit -1 is negative"},
		"empty artist":      {WithArtist(""), "artist must not be empty or blank"},
		"blank artist":      {WithArtist(" \t"), "artist must not be empty or blank"},
		"empty album":       {WithAlbum(""), "album must not be empty or blank"},
		"blank album":       {WithAlbum(" "), "album must not be empty or blank"},
		"empty label":       {WithLabel(""), "label must not be empty or blank"},
		"blank label":       {WithLabel("\n"), "label must not be empty or blank"},
		"empty track":       {WithTrack(""), "track must not be empty or blank"},
		"blank track":       {WithTrack("  "), "track must not be empty or blank"},
		"zero year":         {WithYear(0), "year 0 is not a four-digit year"},
		"three-digit year":  {WithYear(999), "year 999 is not a four-digit year"},
		"five-digit year":   {WithYear(10000), "year 10000 is not a four-digit year"},
		"negative year":     {WithYear(-2011), "year -2011 is not a four-digit year"},
		"zero genre ID":     {WithGenreIDs(1, 0), "genre ID 0 is not positive"},
		"negative genre ID": {WithGenreIDs(-3), "genre ID -3 is not positive"},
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

			feed, err := c.MusicSearch(context.Background(), tc.opt)
			Assert.That(feed).IsNil()
			Assert.That(err).Wraps(ErrInvalidOption)
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo("newznab: invalid option: " + tc.want)
			Assert.That(int(requests.Load())).IsEqualTo(0)
		})
	}
}

func TestMusicSearch(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveFile(t, "musicsearch.xml", &query)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.MusicSearch(context.Background(),
		WithArtist("Bob Smith"), WithAlbum("Groovy Tunes"), WithYear(2011),
		WithCategories(3010, 3040), WithExtended())
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(query).IsEqualTo(url.Values{
		"t":        {"music"},
		"apikey":   {testAPIKey},
		"o":        {"xml"},
		"artist":   {"Bob Smith"},
		"album":    {"Groovy Tunes"},
		"year":     {"2011"},
		"cat":      {"3010,3040"},
		"extended": {"1"},
	})

	Assert.That(feed.Channel.Response).IsEqualTo(Response{Offset: 0, Total: 2})
	Assert.That(len(feed.Channel.Items)).IsEqualTo(2)
	stopOnFailure(t)

	item := feed.Channel.Items[0]
	Assert.That(item.Title).IsEqualTo("A.Public.Domain.Album.Name")
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{3000, 3010})
	size, ok := item.Size()
	Assert.That(ok).IsTrue()
	Assert.That(size).IsEqualTo(int64(144967295))
	for name, want := range map[string]string{
		AttrArtist:    "Bob Smith",
		AttrAlbum:     "Groovy Tunes",
		AttrPublisher: "Epic Music",
		AttrYear:      "2011",
		AttrGenre:     "Rock",
		AttrTracks:    "track one|track two|track three",
		AttrCoverURL:  "http://servername.com/covers/music/12345.jpg",
		AttrReview:    "This is a review of the album",
	} {
		got, ok := item.Attr(name)
		Assert.That(ok).IsTrue()
		Assert.That(got).IsEqualTo(want)
	}

	// A release with only the default attributes.
	item = feed.Channel.Items[1]
	Assert.That(item.CategoryIDs()).IsEqualTo([]int{3000, 3040})
	artist, ok := item.Attr(AttrArtist)
	Assert.That(ok).IsTrue()
	Assert.That(artist).IsEqualTo("Bob Smith")
	_, ok = item.Attr(AttrAlbum)
	Assert.That(ok).IsFalse()
}

func TestMusicSearchAPIError(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "error.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	feed, err := c.MusicSearch(context.Background(), WithArtist("Bob Smith"))
	Assert.That(feed).IsNil()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)
	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
}

func ExampleClient_MusicSearch() {
	// A stand-in for an indexer.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("testdata", "musicsearch.xml"))
	}))
	defer srv.Close()

	client, err := New(srv.URL+"/api", "0123456789abcdef")
	if err != nil {
		fmt.Println(err)
		return
	}

	feed, err := client.MusicSearch(context.Background(),
		WithArtist("Bob Smith"),
		WithAlbum("Groovy Tunes"),
		WithCategories(3000),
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
		artist, _ := item.Attr(AttrArtist)
		fmt.Printf("%s: %s\n", artist, item.Title)
	}
	// Output:
	// Bob Smith: A.Public.Domain.Album.Name
	// Bob Smith: Bob.Smith-Groovy.Tunes-WEB-FLAC-2011-TEAM
}
