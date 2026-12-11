package newznab

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aegisdesign-io/assert"
)

// stopOnFailure ends the test if any assertion so far has failed. The assert
// package reports failures with t.Error, so this guards code that would
// otherwise panic (nil dereference, index out of range) or cascade.
func stopOnFailure(t *testing.T) {
	t.Helper()
	if t.Failed() {
		t.FailNow()
	}
}

func decodeFile(t *testing.T, name string) (*RSS, error) {
	t.Helper()
	Assert := assert.With(t)

	f, err := os.Open(filepath.Join("testdata", name))
	Assert.That(err).IsOk()
	stopOnFailure(t)
	defer f.Close()
	return Decode(f)
}

func TestDecodeDocExample(t *testing.T) {
	Assert := assert.With(t)

	feed, err := decodeFile(t, "search_doc_example.xml")
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(feed.Version).IsEqualTo("2.0")

	ch := feed.Channel
	Assert.That(ch.Title).IsEqualTo("example.com")
	Assert.That(ch.Description).IsEqualTo("example.com API results")
	// atom:link must not clobber the plain RSS link.
	Assert.That(ch.Link).IsEqualTo("http://servername.com/")
	Assert.That(ch.AtomLink).IsEqualTo(&AtomLink{
		Href: "http://servername.com/api",
		Rel:  "self",
		Type: "application/rss+xml",
	})
	Assert.That(ch.Language).IsEqualTo("en-gb")
	Assert.That(ch.WebMaster).IsEqualTo("root@example.com (example.com)")
	Assert.That(ch.Image).IsEqualTo(&Image{
		URL:         "http://servername.com/theme/black/images/banner.jpg",
		Title:       "example.com",
		Link:        "http://servername.com/",
		Description: "Visit example.com - search results",
	})
	Assert.That(ch.Response).IsEqualTo(Response{Offset: 0, Total: 2344})
	Assert.That(len(ch.Items)).IsEqualTo(2)
	stopOnFailure(t)

	music := ch.Items[0]
	wantLink := "http://servername.com/rss/nzb/e9c515e02346086e3a477a5436d7bc8c&i=1&r=18cf9f0a736041465e3bd521d00a90b9"
	Assert.That(music.Title).IsEqualTo("A.Public.Domain.Album.Name")
	Assert.That(music.GUID).IsEqualTo(GUID{
		Value:       "http://servername.com/rss/viewnzb/e9c515e02346086e3a477a5436d7bc8c",
		IsPermaLink: true,
	})
	Assert.That(music.Link).IsEqualTo(wantLink)
	Assert.That(music.Comments).IsEqualTo("http://servername.com/rss/viewnzb/e9c515e02346086e3a477a5436d7bc8c#comments")
	Assert.That(music.PubDate.Time).IsEqualTo(time.Date(2010, 6, 6, 17, 29, 23, 0, time.FixedZone("", 3600)))
	Assert.That(music.Categories).IsEqualTo([]string{"Music > MP3"})
	Assert.That(music.Description).IsEqualTo("A public domain album name")
	Assert.That(music.Enclosure).IsEqualTo(Enclosure{URL: wantLink, Length: 154653309, Type: "application/x-nzb"})
	Assert.That(len(music.Attrs)).IsEqualTo(10)
	Assert.That(music.CategoryIDs()).IsEqualTo([]int{3000, 3010})
	tracks, ok := music.Attr(AttrTracks)
	Assert.That(ok).IsTrue()
	Assert.That(tracks).IsEqualTo("track one|track two|track three")

	tv := ch.Items[1]
	// Single-digit day in pubDate.
	Assert.That(tv.PubDate.Time).IsEqualTo(time.Date(2010, 6, 7, 9, 5, 0, 0, time.UTC))
	season, ok := tv.Attr(AttrSeason)
	Assert.That(ok).IsTrue()
	Assert.That(season).IsEqualTo("1")
	grabs, ok := tv.Grabs()
	Assert.That(ok).IsTrue()
	Assert.That(grabs).IsEqualTo(12)
	posted, ok := tv.UsenetDate()
	Assert.That(ok).IsTrue()
	Assert.That(posted).IsEqualTo(time.Date(2010, 6, 6, 16, 59, 2, 0, time.UTC))
}

// TestDecodeRealIndexerFeed decodes a search response captured from a real
// indexer (API key replaced with a placeholder).
func TestDecodeRealIndexerFeed(t *testing.T) {
	Assert := assert.With(t)

	raw, err := os.ReadFile(filepath.Join("testdata", "search.xml"))
	Assert.That(err).IsOk()
	stopOnFailure(t)

	feed, err := Decode(bytes.NewReader(raw))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	ch := feed.Channel
	Assert.That(ch.Title).IsEqualTo("api.example.com")
	Assert.That(ch.Description).IsEqualTo("newznab API")
	Assert.That(ch.Link).IsEqualTo("http://api.example.com/")
	Assert.That(ch.AtomLink).IsEqualTo(&AtomLink{
		Href: "https://api.example.com/api?apikey=qwertyasdfgzxcvb&t=search&q=the%20odyssey%202026",
		Rel:  "self",
		Type: "application/rss+xml",
	})
	Assert.That(ch.Language).IsEqualTo("en-gb")
	Assert.That(ch.WebMaster).IsEqualTo("info@example.com (newznab)")
	Assert.That(ch.Image).IsNotNil()
	stopOnFailure(t)
	Assert.That(ch.Image.URL).IsEqualTo("https://api.example.com/covers/newznab.png")
	Assert.That(ch.Response).IsEqualTo(Response{Offset: 0, Total: 146})
	Assert.That(len(ch.Items)).IsEqualTo(100)
	stopOnFailure(t)

	// No attribute may be lost in decoding.
	gotAttrs := 0
	for _, it := range ch.Items {
		gotAttrs += len(it.Attrs)
	}
	Assert.That(gotAttrs).IsEqualTo(bytes.Count(raw, []byte("<newznab:attr ")))

	// Invariants that hold for every item in this feed.
	for i, it := range ch.Items {
		t.Run(fmt.Sprintf("item %d", i), func(t *testing.T) {
			Assert := assert.With(t)
			Assert.That(it.Title).IsNotEmpty()
			Assert.That(it.Link).IsNotEmpty()
			Assert.That(it.PubDate.IsZero()).IsFalse()

			guids := it.AttrValues(AttrGUID)
			Assert.That(len(guids)).IsEqualTo(1)
			stopOnFailure(t)
			Assert.That(it.GUID.IsPermaLink).IsTrue()
			Assert.That(it.GUID.Value).HasSuffix("guid=" + guids[0])

			Assert.That(it.Enclosure.Type).IsEqualTo("application/x-nzb")
			Assert.That(it.Enclosure.URL).IsEqualTo(it.Link)
			size, ok := it.Size()
			Assert.That(ok).IsTrue()
			Assert.That(size).IsEqualTo(it.Enclosure.Length)
			Assert.That(len(it.CategoryIDs())).IsEqualTo(2)
		})
	}

	first := ch.Items[0]
	Assert.That(first.Title).IsEqualTo("The.Odyssey.2026.1080p.UHD.BluRay.DTS-HD.MA.5.1.HDR.x265-CAPTCHA")
	Assert.That(first.PubDate.Time).IsEqualTo(time.Date(2026, 12, 6, 4, 54, 40, 0, time.UTC))
	Assert.That(first.Categories).IsEqualTo([]string{"Movies > BluRay"})
	Assert.That(first.CategoryIDs()).IsEqualTo([]int{2000, 2050})

	// Sizes in this feed exceed 32 bits.
	size, ok := ch.Items[1].Size()
	Assert.That(ok).IsTrue()
	Assert.That(size).IsEqualTo(int64(117539245000))

	// A music release mixed into a movie search.
	audio := ch.Items[13]
	Assert.That(audio.Categories).IsEqualTo([]string{"Audio > Lossless"})
	Assert.That(audio.CategoryIDs()).IsEqualTo([]int{3000, 3040})
}

func TestDecodeEmpty(t *testing.T) {
	Assert := assert.With(t)

	feed, err := decodeFile(t, "empty.xml")
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(feed.Channel.Response).IsEqualTo(Response{Offset: 0, Total: 0})
	Assert.That(feed.Channel.Items).IsEmpty()
	// Absent optional elements stay nil.
	Assert.That(feed.Channel.AtomLink).IsNil()
	Assert.That(feed.Channel.Image).IsNil()
}

func TestDecodeErrorResponse(t *testing.T) {
	Assert := assert.With(t)

	feed, err := decodeFile(t, "error.xml")
	Assert.That(feed).IsNil()
	Assert.That(err).IsError()

	var apiErr *Error
	Assert.That(err).IsErrorAs(&apiErr)
	stopOnFailure(t)

	Assert.That(apiErr.Code).IsEqualTo(ErrCodeIncorrectCredentials)
	Assert.That(apiErr.Description).IsEqualTo("Incorrect user credentials")
	Assert.That(err.Error()).IsEqualTo("newznab: error 100: Incorrect user credentials")
}

func TestDecodeInvalid(t *testing.T) {
	tests := map[string]string{
		"unknown root": `<caps><server/></caps>`,
		"empty":        ``,
		"whitespace":   "  \n",
		"malformed":    `<rss version="2.0"><channel><title>x</channel></rss>`,
	}
	for name, doc := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)
			feed, err := Decode(strings.NewReader(doc))
			Assert.That(feed).IsNil()
			Assert.That(err).IsError()

			Assert.That(err).IsNotErrorAs(new(*Error))
			Assert.That(err.Error()).HasPrefix("newznab: ")
		})
	}
}

// TestDecodeWrapsSyntaxError checks that XML errors reach the caller wrapped,
// not flattened to text, so they can be inspected with errors.As.
func TestDecodeWrapsSyntaxError(t *testing.T) {
	Assert := assert.With(t)

	_, err := Decode(strings.NewReader(`<rss version="2.0"><channel><title>x</channel></rss>`))

	var syntaxErr *xml.SyntaxError
	Assert.That(err).IsErrorAs(&syntaxErr)
	stopOnFailure(t)
	Assert.That(syntaxErr.Line).IsEqualTo(1)
	Assert.That(err.Error()).HasPrefix("newznab: decoding rss: ")
}

// TestDecodeAttrNamespace checks that newznab:attr elements are matched by
// namespace URI, not prefix, and that elements in other namespaces with the
// same local name are not mistaken for them.
func TestDecodeAttrNamespace(t *testing.T) {
	Assert := assert.With(t)

	doc := `<rss version="2.0" xmlns:nz="` + NamespaceNewznab + `" xmlns:other="urn:other">
<channel><item>
<nz:attr name="size" value="1"/>
<other:attr name="size" value="2"/>
</item></channel></rss>`
	feed, err := Decode(strings.NewReader(doc))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)
	Assert.That(len(feed.Channel.Items)).IsEqualTo(1)
	stopOnFailure(t)

	Assert.That(feed.Channel.Items[0].Attrs).IsEqualTo([]Attr{{Name: "size", Value: "1"}})
}

// TestDecodeBadPubDate checks that an unparseable pubDate leaves the zero time
// on that item and does not cause the rest of the feed to be lost.
func TestDecodeBadPubDate(t *testing.T) {
	Assert := assert.With(t)

	doc := `<rss version="2.0"><channel>` +
		`<item><title>a</title><pubDate>yesterday</pubDate></item>` +
		`<item><title>b</title><pubDate>Sun, 06 Jun 2010 16:29:23 +0000</pubDate></item>` +
		`</channel></rss>`
	feed, err := Decode(strings.NewReader(doc))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(len(feed.Channel.Items)).IsEqualTo(2)
	stopOnFailure(t)
	Assert.That(feed.Channel.Items[0].PubDate.Time).IsEqualTo(time.Time{})
	Assert.That(feed.Channel.Items[1].PubDate.Time).
		IsEqualTo(time.Date(2010, 6, 6, 16, 29, 23, 0, time.UTC))
}

func TestDecodeHTMLEntities(t *testing.T) {
	Assert := assert.With(t)

	doc := `<rss version="2.0"><channel><item>` +
		`<title>Caf&eacute;&nbsp;Show &amp; Co</title>` +
		`</item></channel></rss>`
	feed, err := Decode(strings.NewReader(doc))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(len(feed.Channel.Items)).IsEqualTo(1)
	stopOnFailure(t)
	Assert.That(feed.Channel.Items[0].Title).IsEqualTo("Caf\u00e9\u00a0Show & Co")
}

func TestDecodeCharsets(t *testing.T) {
	// "Café – x" with é as 0xE9 and an en dash as 0x96 (windows-1252 only).
	body := "<rss version=\"2.0\"><channel><item><title>Caf\xe9 \x96 x</title></item></channel></rss>"
	tests := map[string]struct {
		label string
		want  string
	}{
		"ISO-8859-1":   {"ISO-8859-1", "Caf\u00e9 \u2013 x"},
		"latin1":       {"latin1", "Caf\u00e9 \u2013 x"},
		"windows-1252": {"windows-1252", "Caf\u00e9 \u2013 x"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			Assert := assert.With(t)
			doc := `<?xml version="1.0" encoding="` + tt.label + `"?>` + body
			feed, err := Decode(strings.NewReader(doc))
			Assert.That(err).IsOk()
			Assert.That(feed).IsNotNil()
			stopOnFailure(t)
			Assert.That(len(feed.Channel.Items)).IsEqualTo(1)
			stopOnFailure(t)
			Assert.That(feed.Channel.Items[0].Title).IsEqualTo(tt.want)
		})
	}

	t.Run("utf-8 declared", func(t *testing.T) {
		Assert := assert.With(t)
		doc := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><item><title>Café</title></item></channel></rss>`
		feed, err := Decode(strings.NewReader(doc))
		Assert.That(err).IsOk()
		stopOnFailure(t)
		Assert.That(feed.Channel.Items[0].Title).IsEqualTo("Caf\u00e9")
	})

	t.Run("unsupported", func(t *testing.T) {
		Assert := assert.With(t)
		doc := `<?xml version="1.0" encoding="EBCDIC"?>` + body
		feed, err := Decode(strings.NewReader(doc))
		Assert.That(feed).IsNil()
		Assert.That(err).IsError()
	})
}

// TestCP1252ReaderLarge checks conversion across many Read calls and buffer
// boundaries.
func TestCP1252ReaderLarge(t *testing.T) {
	Assert := assert.With(t)

	in := strings.Repeat("a\xe9\x80", 10000)
	r, err := charsetReader("windows-1252", strings.NewReader(in))
	Assert.That(err).IsOk()
	stopOnFailure(t)
	got, err := io.ReadAll(r)
	Assert.That(err).IsOk()
	Assert.That(string(got)).IsEqualTo(strings.Repeat("a\u00e9\u20ac", 10000))
}
