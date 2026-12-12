package newznab

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/aegisdesign-io/assert"
)

func TestParseDate(t *testing.T) {
	plus1 := time.FixedZone("", 3600)
	tests := []struct {
		in   string
		want time.Time
	}{
		{"Sun, 06 Jun 2010 17:29:23 +0100", time.Date(2010, 6, 6, 17, 29, 23, 0, plus1)},
		{"Sun, 06 Jun 2010 16:29:23 GMT", time.Date(2010, 6, 6, 16, 29, 23, 0, time.UTC)},
		{"Sun, 6 Jun 2010 17:29:23 +0100", time.Date(2010, 6, 6, 17, 29, 23, 0, plus1)},
		{"Sun, 6 Jun 2010 16:29:23 UTC", time.Date(2010, 6, 6, 16, 29, 23, 0, time.UTC)},
		{"06 Jun 2010 17:29:23 +0100", time.Date(2010, 6, 6, 17, 29, 23, 0, plus1)},
		{"6 Jun 2010 17:29:23 +0100", time.Date(2010, 6, 6, 17, 29, 23, 0, plus1)},
		{"06 Jun 10 17:29 +0100", time.Date(2010, 6, 6, 17, 29, 0, 0, plus1)},
		{"06 Jun 10 16:29 UTC", time.Date(2010, 6, 6, 16, 29, 0, 0, time.UTC)},
		{"  Sun, 06 Jun 2010 17:29:23 +0100\n", time.Date(2010, 6, 6, 17, 29, 23, 0, plus1)},
		// Named zones must not depend on the machine's local zone.
		{"Sun, 06 Jun 2010 16:29:23 PDT", time.Date(2010, 6, 6, 23, 29, 23, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29:23 PST", time.Date(2010, 6, 7, 0, 29, 23, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29:23 EST", time.Date(2010, 6, 6, 21, 29, 23, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29:23 EDT", time.Date(2010, 6, 6, 20, 29, 23, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29:23 CST", time.Date(2010, 6, 6, 22, 29, 23, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29:23 MDT", time.Date(2010, 6, 6, 22, 29, 23, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29:23 UT", time.Date(2010, 6, 6, 16, 29, 23, 0, time.UTC)},
		// Missing seconds.
		{"Sun, 06 Jun 2010 16:29 +0000", time.Date(2010, 6, 6, 16, 29, 0, 0, time.UTC)},
		{"Sun, 06 Jun 2010 16:29 GMT", time.Date(2010, 6, 6, 16, 29, 0, 0, time.UTC)},
		{"06 Jun 2010 16:29 +0000", time.Date(2010, 6, 6, 16, 29, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			Assert := assert.With(t)
			got, err := parseDate(tt.in)
			Assert.That(err).IsOk()
			Assert.That(got).IsEqualTo(tt.want)
		})
	}
}

func TestParseDateInvalid(t *testing.T) {
	for _, in := range []string{"", "yesterday", "2010-06-06T17:29:23Z", "Sun, 06 Jun 2010", "Sun, 06 Jun 2010 16:29:23 XYZ"} {
		t.Run(in, func(t *testing.T) {
			Assert := assert.With(t)
			got, err := parseDate(in)
			Assert.That(err).IsError()
			Assert.That(got).IsEqualTo(time.Time{})
		})
	}
}

func TestTimeUnmarshalEmpty(t *testing.T) {
	Assert := assert.With(t)

	doc := `<rss version="2.0"><channel><item><pubDate>  </pubDate></item><item/></channel></rss>`
	feed, err := Decode(strings.NewReader(doc))
	Assert.That(err).IsOk()
	Assert.That(feed).IsNotNil()
	stopOnFailure(t)

	Assert.That(len(feed.Channel.Items)).IsEqualTo(2)
	for _, it := range feed.Channel.Items {
		Assert.That(it.PubDate.Time).IsEqualTo(time.Time{})
	}
}

func TestTimeUnmarshalAttr(t *testing.T) {
	tests := map[string]time.Time{
		"Tue, 22 Jun 2010 08:23:38 +0000": time.Date(2010, time.June, 22, 8, 23, 38, 0, time.UTC),
		"22 Jun 2010 10:23 CEST":          time.Date(2010, time.June, 22, 8, 23, 0, 0, time.UTC),
		"":                                {},
		"2010-06-22 08:23:38":             {}, // not RFC 822
	}
	for value, want := range tests {
		t.Run(value, func(t *testing.T) {
			Assert := assert.With(t)

			var v struct {
				When Time `xml:"when,attr"`
			}
			err := xml.Unmarshal([]byte(`<x when="`+value+`"/>`), &v)
			Assert.That(err).IsOk()
			Assert.That(v.When.Equal(want)).IsTrue()
			Assert.That(v.When.IsZero()).IsEqualTo(want.IsZero())
		})
	}
}

// TestParseDateLocalZoneIndependent checks that named zones give the same
// instant whatever the process's local zone is.
func TestParseDateLocalZoneIndependent(t *testing.T) {
	Assert := assert.With(t)

	saved := time.Local
	t.Cleanup(func() { time.Local = saved })

	want := time.Date(2010, 6, 6, 23, 29, 23, 0, time.UTC)
	for _, zone := range []string{"UTC", "America/New_York", "America/Los_Angeles", "Europe/Berlin"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skipf("zone database unavailable: %v", err)
		}
		time.Local = loc
		got, err := parseDate("Sun, 06 Jun 2010 16:29:23 PDT")
		Assert.That(err).IsOk()
		Assert.That(got).IsEqualTo(want)
	}
}
