package newznab

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aegisdesign-io/assert"
)

func decodeCapsFile(t *testing.T, name string) (*Caps, error) {
	t.Helper()
	Assert := assert.With(t)

	f, err := os.Open(filepath.Join("testdata", name))
	Assert.That(err).IsOk()
	stopOnFailure(t)
	defer f.Close()
	return DecodeCaps(f)
}

func TestCapsURL(t *testing.T) {
	tests := map[string]struct {
		endpoint string
		want     url.Values
	}{
		"plain endpoint": {
			endpoint: "https://user:pass@indexer.example/newznab/api",
			want:     url.Values{"t": {"caps"}, "apikey": {testAPIKey}, "o": {"xml"}},
		},
		"endpoint query kept": {
			endpoint: "https://indexer.example/api?r=1",
			want:     url.Values{"t": {"caps"}, "apikey": {testAPIKey}, "o": {"xml"}, "r": {"1"}},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			c := newTestClient(t, tc.endpoint)
			u := c.capsURL()
			Assert.That(u.Query()).IsEqualTo(tc.want)

			// Everything but the query comes from the endpoint.
			want := *c.endpoint
			u.RawQuery, want.RawQuery = "", ""
			Assert.That(u.String()).IsEqualTo(want.String())
		})
	}
}

func TestDecodeCaps(t *testing.T) {
	Assert := assert.With(t)

	caps, err := decodeCapsFile(t, "caps.xml")
	Assert.That(err).IsOk()
	Assert.That(caps).IsNotNil()
	stopOnFailure(t)

	Assert.That(caps.Server).IsEqualTo(Server{
		Version:   "1.0",
		Title:     "Newznab",
		Strapline: "A great usenet indexer",
		Email:     "info@newznab.com",
		URL:       "http://servername.com/",
		Image:     "http://servername.com/theme/black/images/banner.jpg",
	})
	Assert.That(caps.Limits).IsEqualTo(Limits{Max: 100, Default: 50})
	Assert.That(caps.Retention).IsEqualTo(Retention{Days: 400})
	Assert.That(caps.Registration).IsEqualTo(Registration{Available: true, Open: true})

	Assert.That(caps.Searching).IsEqualTo(Searching{
		Search: SearchCapability{Available: true, SupportedParams: []string{"q"}},
		TVSearch: SearchCapability{Available: true, SupportedParams: []string{
			"q", "rid", "tvdbid", "imdbid", "tvmazeid", "season", "ep",
		}},
		MovieSearch: SearchCapability{Available: true, SupportedParams: []string{"q", "imdbid", "genre"}},
		MusicSearch: SearchCapability{Available: true, SupportedParams: []string{
			"q", "artist", "album", "label", "track", "year", "genre",
		}},
		// Unavailable, with white space around a parameter name.
		BookSearch: SearchCapability{Available: false, SupportedParams: []string{"title", "author"}},
	})

	Assert.That(caps.Categories).IsEqualTo([]Category{
		{ID: 1000, Name: "Console", Subcategories: []Category{
			{ID: 1010, Name: "NDS"},
			{ID: 1020, Name: "PSP"},
		}},
		{ID: 2000, Name: "Movies", Subcategories: []Category{
			{ID: 2010, Name: "Foreign"},
		}},
		{ID: 1000001, Name: "Debian", Description: "Latest Debian stuff"},
		{ID: 1000002, Name: "Mandrake 2010", Subcategories: []Category{
			{ID: 1000003, Name: "Mandrake 2010 HD"},
			{ID: 1000004, Name: "Mandrake 2010 SD"},
		}},
	})

	// The time's location depends on the local zone, so compare it with
	// Equal rather than as part of the struct.
	Assert.That(len(caps.Groups)).IsEqualTo(2)
	stopOnFailure(t)
	Assert.That(caps.Groups[0].Name).IsEqualTo("alt.binaries.teevee")
	Assert.That(caps.Groups[0].Description).IsEqualTo("TV & more")
	Assert.That(caps.Groups[0].LastUpdate.Equal(time.Date(2010, time.June, 22, 8, 23, 38, 0, time.UTC))).IsTrue()
	Assert.That(caps.Groups[1]).IsEqualTo(Group{Name: "alt.binaries.cd.image"})

	Assert.That(caps.Genres).IsEqualTo([]Genre{
		{ID: 1, CategoryID: 3000, Name: "Blues"},
		{ID: 2, CategoryID: 3000, Name: "Jazz"},
	})
	Assert.That(caps.Tags).IsEqualTo([]Tag{{Name: "anime", Description: "Anime"}})
}

func TestDecodeCapsNZEDb(t *testing.T) {
	Assert := assert.With(t)

	caps, err := decodeCapsFile(t, "caps_nzedb.xml")
	Assert.That(err).IsOk()
	Assert.That(caps).IsNotNil()
	stopOnFailure(t)

	Assert.That(caps.Server.Title).IsEqualTo("nZEDb")
	Assert.That(caps.Server.Email).IsEqualTo("info@nZEDb.com")
	Assert.That(caps.Limits).IsEqualTo(Limits{Max: 100, Default: 50})
	Assert.That(caps.Retention).IsEqualTo(Retention{Days: 400})
	Assert.That(caps.Registration).IsEqualTo(Registration{Available: true, Open: true})

	Assert.That(caps.Searching).IsEqualTo(Searching{
		Search: SearchCapability{Available: true, SupportedParams: []string{"q", "group"}},
		TVSearch: SearchCapability{Available: true, SupportedParams: []string{
			"q", "rid", "tvdbid", "vid", "traktid", "tvmazeid", "imdbid", "tmdbid", "season", "ep",
		}},
		MovieSearch: SearchCapability{Available: true, SupportedParams: []string{"q", "imdbid"}},
		// An empty supportedParams gives nil.
		AudioSearch: SearchCapability{Available: false},
	})

	Assert.That(len(caps.Categories)).IsEqualTo(4)
	stopOnFailure(t)
	Assert.That(caps.Categories[2]).IsEqualTo(Category{ID: 1000001, Name: "MotoGP", Description: "Latest MotoGP stuff"})
	Assert.That(caps.Categories[3].Subcategories).IsEqualTo([]Category{
		{ID: 1000003, Name: "Fifa 2010 HD"},
		{ID: 1000004, Name: "Fifa 2010 SD"},
	})

	// Elements the example leaves out are empty.
	Assert.That(caps.Groups).IsEmpty()
	Assert.That(caps.Genres).IsEmpty()
	Assert.That(caps.Tags).IsEmpty()
}

// TestDecodeCapsMinimal checks that every element of the capabilities is
// optional.
func TestDecodeCapsMinimal(t *testing.T) {
	Assert := assert.With(t)

	caps, err := DecodeCaps(strings.NewReader(`<caps/>`))
	Assert.That(err).IsOk()
	Assert.That(caps).IsNotNil()
	stopOnFailure(t)
	Assert.That(*caps).IsEqualTo(Caps{XMLName: xml.Name{Local: "caps"}})
	Assert.That(caps.Searching.Search.Supports("q")).IsFalse()
}

func TestDecodeCapsFlags(t *testing.T) {
	tests := map[string]bool{
		"yes":     true,
		"YES":     true,
		" yes ":   true,
		"true":    true,
		"True":    true,
		"1":       true,
		"no":      false,
		"false":   false,
		"0":       false,
		"":        false,
		"maybe":   false,
		"yes,yes": false,
	}
	for value, want := range tests {
		t.Run(strconv.Quote(value), func(t *testing.T) {
			Assert := assert.With(t)

			doc := `<caps>` +
				`<registration available="` + value + `" open="` + value + `"/>` +
				`<searching><search available="` + value + `"/></searching>` +
				`</caps>`
			caps, err := DecodeCaps(strings.NewReader(doc))
			Assert.That(err).IsOk()
			stopOnFailure(t)
			Assert.That(caps.Registration).IsEqualTo(Registration{Available: want, Open: want})
			Assert.That(caps.Searching.Search.Available).IsEqualTo(want)
		})
	}
}

func TestDecodeCapsSupportedParams(t *testing.T) {
	tests := map[string][]string{
		"q":                  {"q"},
		"q,tvdbid,season,ep": {"q", "tvdbid", "season", "ep"},
		" q , tvdbid ":       {"q", "tvdbid"},
		"q,,tvdbid,":         {"q", "tvdbid"},
		"":                   nil,
		" , ":                nil,
	}
	for value, want := range tests {
		t.Run(strconv.Quote(value), func(t *testing.T) {
			Assert := assert.With(t)

			doc := `<caps><searching><tv-search available="yes" supportedParams="` + value + `"/></searching></caps>`
			caps, err := DecodeCaps(strings.NewReader(doc))
			Assert.That(err).IsOk()
			stopOnFailure(t)
			Assert.That(caps.Searching.TVSearch.SupportedParams).IsEqualTo(want)
		})
	}
}

// TestDecodeCapsIntegers checks that integer attributes decode leniently:
// a value that is not a whole number gives 0 instead of rejecting the
// document.
func TestDecodeCapsIntegers(t *testing.T) {
	tests := map[string]int{
		"100":                  100,
		" 100 ":                100,
		"+7":                   7,
		"-1":                   -1,
		"0":                    0,
		"":                     0,
		"unlimited":            0,
		"50.0":                 0,
		"1e3":                  0,
		"0x10":                 0,
		"100 items":            0,
		"99999999999999999999": 0, // out of range
	}
	for value, want := range tests {
		t.Run(strconv.Quote(value), func(t *testing.T) {
			Assert := assert.With(t)

			doc := `<caps>` +
				`<limits max="` + value + `" default="` + value + `"/>` +
				`<retention days="` + value + `"/>` +
				`<categories><category id="` + value + `" name="Cat">` +
				`<subcat id="` + value + `" name="Sub"/>` +
				`</category></categories>` +
				`<genres><genre id="` + value + `" categoryid="` + value + `" name="Genre"/></genres>` +
				`</caps>`
			caps, err := DecodeCaps(strings.NewReader(doc))
			Assert.That(err).IsOk()
			stopOnFailure(t)
			Assert.That(caps.Limits).IsEqualTo(Limits{Max: want, Default: want})
			Assert.That(caps.Retention).IsEqualTo(Retention{Days: want})
			Assert.That(caps.Categories).IsEqualTo([]Category{
				{ID: want, Name: "Cat", Subcategories: []Category{{ID: want, Name: "Sub"}}},
			})
			Assert.That(caps.Genres).IsEqualTo([]Genre{{ID: want, CategoryID: want, Name: "Genre"}})
		})
	}
}

// TestDecodeCapsBadIntegerKeepsRest checks that a bad integer in one
// element leaves the rest of the document intact.
func TestDecodeCapsBadIntegerKeepsRest(t *testing.T) {
	Assert := assert.With(t)

	doc := `<caps>` +
		`<limits max="lots" default="50"/>` +
		`<retention days="unlimited"/>` +
		`<searching><tv-search available="yes" supportedParams="q,tvdbid"/></searching>` +
		`<categories>` +
		`<category id="n/a" name="Bad"/>` +
		`<category id="5000" name="TV"><subcat id="5040" name="HD"/></category>` +
		`</categories>` +
		`</caps>`
	caps, err := DecodeCaps(strings.NewReader(doc))
	Assert.That(err).IsOk()
	stopOnFailure(t)
	Assert.That(caps.Limits).IsEqualTo(Limits{Max: 0, Default: 50})
	Assert.That(caps.Retention).IsEqualTo(Retention{})
	Assert.That(caps.Searching.TVSearch.Supports("tvdbid")).IsTrue()
	Assert.That(caps.Categories).IsEqualTo([]Category{
		{Name: "Bad"},
		{ID: 5000, Name: "TV", Subcategories: []Category{{ID: 5040, Name: "HD"}}},
	})
	cat, ok := caps.Category(5040)
	Assert.That(ok).IsTrue()
	Assert.That(cat.Name).IsEqualTo("HD")
}

func TestDecodeCapsErrorResponse(t *testing.T) {
	Assert := assert.With(t)

	caps, err := decodeCapsFile(t, "error.xml")
	Assert.That(caps).IsNil()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)
	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
	Assert.That(err.Error()).IsEqualTo("newznab: error 100: Incorrect user credentials")
}

func TestDecodeCapsInvalid(t *testing.T) {
	tests := map[string]struct {
		doc  string
		want string
	}{
		"rss root":   {`<rss version="2.0"><channel/></rss>`, `newznab: unexpected root element "rss"`},
		"empty":      {``, "newznab: empty document"},
		"whitespace": {"  \n", "newznab: empty document"},
		"malformed":  {`<caps><server></caps>`, "newznab: decoding caps: "},
		"malformed registration": {
			`<caps><registration available="yes"><x></registration></caps>`, "newznab: decoding caps: ",
		},
		"malformed search": {
			`<caps><searching><search available="yes"><x></search></searching></caps>`, "newznab: decoding caps: ",
		},
		"malformed limits":    {`<caps><limits max="1"><x></limits></caps>`, "newznab: decoding caps: "},
		"malformed retention": {`<caps><retention days="1"><x></retention></caps>`, "newznab: decoding caps: "},
		"malformed category": {
			`<caps><categories><category id="1"><x></category></categories></caps>`, "newznab: decoding caps: ",
		},
		"malformed genre": {`<caps><genres><genre id="1"><x></genre></genres></caps>`, "newznab: decoding caps: "},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			caps, err := DecodeCaps(strings.NewReader(tc.doc))
			Assert.That(caps).IsNil()
			Assert.That(err).IsError()
			stopOnFailure(t)
			Assert.That(err).IsNotErrorAs(new(*Error))
			Assert.That(err.Error()).HasPrefix(tc.want)
		})
	}
}

// TestDecodeCapsWrapsSyntaxError checks that XML errors reach the caller
// wrapped, so they can be inspected with errors.As.
func TestDecodeCapsWrapsSyntaxError(t *testing.T) {
	Assert := assert.With(t)

	_, err := DecodeCaps(strings.NewReader(`<caps><server></caps>`))

	var syntaxErr *xml.SyntaxError
	Assert.That(err).IsErrorAs(&syntaxErr)
}

func TestSearchCapabilitySupports(t *testing.T) {
	tvSearch := SearchCapability{Available: true, SupportedParams: []string{"q", "tvdbid", "season", "ep"}}
	tests := map[string]struct {
		cap   SearchCapability
		param string
		want  bool
	}{
		"listed":           {tvSearch, "tvdbid", true},
		"case ignored":     {tvSearch, "TVDBID", true},
		"not listed":       {tvSearch, "imdbid", false},
		"empty param":      {tvSearch, "", false},
		"unavailable":      {SearchCapability{SupportedParams: []string{"q"}}, "q", false},
		"no params listed": {SearchCapability{Available: true}, "q", false},
		"zero value":       {SearchCapability{}, "q", false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.With(t).That(tc.cap.Supports(tc.param)).IsEqualTo(tc.want)
		})
	}
}

func TestSearchingMusic(t *testing.T) {
	music := SearchCapability{Available: true, SupportedParams: []string{"artist"}}
	audio := SearchCapability{Available: true, SupportedParams: []string{"q"}}
	off := SearchCapability{Available: false, SupportedParams: []string{"album"}}
	tests := map[string]struct {
		searching Searching
		want      SearchCapability
	}{
		"music-search only": {Searching{MusicSearch: music}, music},
		"audio-search only": {Searching{AudioSearch: audio}, audio},
		"both available":    {Searching{MusicSearch: music, AudioSearch: audio}, music},
		"music unavailable": {Searching{MusicSearch: off, AudioSearch: audio}, audio},
		"audio unavailable": {Searching{AudioSearch: off}, SearchCapability{}},
		"both unavailable":  {Searching{MusicSearch: off, AudioSearch: SearchCapability{}}, off},
		"neither listed":    {Searching{}, SearchCapability{}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.With(t).That(tc.searching.Music()).IsEqualTo(tc.want)
		})
	}
}

func TestCapsCategory(t *testing.T) {
	Assert := assert.With(t)

	caps, err := decodeCapsFile(t, "caps.xml")
	Assert.That(err).IsOk()
	stopOnFailure(t)

	cat, ok := caps.Category(2000)
	Assert.That(ok).IsTrue()
	Assert.That(cat.Name).IsEqualTo("Movies")
	Assert.That(len(cat.Subcategories)).IsEqualTo(1)

	cat, ok = caps.Category(1000004)
	Assert.That(ok).IsTrue()
	Assert.That(cat).IsEqualTo(Category{ID: 1000004, Name: "Mandrake 2010 SD"})

	cat, ok = caps.Category(1000001)
	Assert.That(ok).IsTrue()
	Assert.That(cat.Description).IsEqualTo("Latest Debian stuff")

	cat, ok = caps.Category(5040)
	Assert.That(ok).IsFalse()
	Assert.That(cat).IsEqualTo(Category{})

	var empty Caps
	_, ok = empty.Category(1000)
	Assert.That(ok).IsFalse()
}

func TestClientCaps(t *testing.T) {
	Assert := assert.With(t)

	var query url.Values
	srv := serveFile(t, "caps.xml", &query)
	c := newTestClient(t, srv.URL+"/api")

	caps, err := c.Caps(context.Background())
	Assert.That(err).IsOk()
	Assert.That(caps).IsNotNil()
	stopOnFailure(t)

	Assert.That(query).IsEqualTo(url.Values{"t": {"caps"}, "apikey": {testAPIKey}, "o": {"xml"}})
	Assert.That(caps.Server.Title).IsEqualTo("Newznab")
	Assert.That(caps.Limits).IsEqualTo(Limits{Max: 100, Default: 50})
	Assert.That(caps.Searching.TVSearch.Supports("tvdbid")).IsTrue()
	Assert.That(len(caps.Categories)).IsEqualTo(4)
}

func TestClientCapsAPIError(t *testing.T) {
	body := []byte(`<error code="100" description="Incorrect user credentials (apikey=` + testAPIKey + `)"/>`)
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			Assert := assert.With(t)

			srv := serveNZB(t, status, nil, body, nil, nil)
			c := newTestClient(t, srv.URL+"/api")

			caps, err := c.Caps(context.Background())
			Assert.That(caps).IsNil()
			Assert.That(err).DoesNotWrap(ErrUnexpectedStatus)

			var apiErr *Error
			Assert.That(err).IsErrorAs(&apiErr)
			stopOnFailure(t)
			Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
			Assert.That(err.Error()).IsEqualTo("newznab: error 100: Incorrect user credentials (apikey=xxxxx)")
		})
	}
}

func TestClientCapsUnexpectedStatus(t *testing.T) {
	Assert := assert.With(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL+"/api")

	caps, err := c.Caps(context.Background())
	Assert.That(caps).IsNil()
	Assert.That(err).Wraps(ErrUnexpectedStatus)
	stopOnFailure(t)
	Assert.That(err.Error()).IsEqualTo("newznab: unexpected HTTP status: 502 Bad Gateway")
}

// TestClientCapsUnexpectedDocument checks that a 2xx response that is not a
// capabilities document, such as a search feed or an HTML page, is an error.
func TestClientCapsUnexpectedDocument(t *testing.T) {
	tests := map[string]struct {
		file string
		want string
	}{
		"rss feed": {"search.xml", `newznab: unexpected root element "rss"`},
		"html":     {"", `newznab: unexpected root element "html"`},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)

			var srv *httptest.Server
			if tc.file != "" {
				srv = serveFile(t, tc.file, nil)
			} else {
				srv = serveNZB(t, http.StatusOK, nil, []byte(`<html><body>login</body></html>`), nil, nil)
			}
			c := newTestClient(t, srv.URL+"/api")

			caps, err := c.Caps(context.Background())
			Assert.That(caps).IsNil()
			Assert.That(err).IsError()
			stopOnFailure(t)
			Assert.That(err.Error()).IsEqualTo(tc.want)
		})
	}
}

func TestClientCapsCanceled(t *testing.T) {
	Assert := assert.With(t)

	srv := serveFile(t, "caps.xml", nil)
	c := newTestClient(t, srv.URL+"/api")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	caps, err := c.Caps(ctx)
	Assert.That(caps).IsNil()
	Assert.That(err).Wraps(context.Canceled)
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
	Assert.That(strings.Contains(err.Error(), "apikey=xxxxx")).IsTrue()
}

// TestClientCapsTransportErrorRedacted checks that a failed connection does
// not reveal the API key or the endpoint's password.
func TestClientCapsTransportErrorRedacted(t *testing.T) {
	Assert := assert.With(t)

	srv := httptest.NewServer(http.NotFoundHandler())
	endpoint := strings.Replace(srv.URL, "http://", "http://user:secret@", 1) + "/api"
	srv.Close() // nothing listens any more

	c := newTestClient(t, endpoint)
	caps, err := c.Caps(context.Background())
	Assert.That(caps).IsNil()
	Assert.That(err).IsError()
	stopOnFailure(t)
	Assert.That(strings.Contains(err.Error(), testAPIKey)).IsFalse()
	Assert.That(strings.Contains(err.Error(), "secret")).IsFalse()
}
