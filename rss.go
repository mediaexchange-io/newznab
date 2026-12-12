package newznab

import (
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// XML namespaces used in Newznab RSS feeds.
const (
	// NamespaceNewznab is the namespace of the newznab:response and
	// newznab:attr extension elements.
	NamespaceNewznab = "http://www.newznab.com/DTD/2010/feeds/attributes/"

	// NamespaceAtom is the Atom namespace, used by the channel's
	// self-referencing atom:link element.
	NamespaceAtom = "http://www.w3.org/2005/Atom"
)

// RSS is the root element of a Newznab search response.
type RSS struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Channel Channel  `xml:"channel"`
}

// Channel holds the feed metadata and the result items.
type Channel struct {
	// AtomLink must be declared before Link: encoding/xml matches a tag
	// without a namespace (such as "link") against elements in any
	// namespace and uses the first matching field, so declaring Link first
	// would let <atom:link/> overwrite it.
	AtomLink *AtomLink `xml:"http://www.w3.org/2005/Atom link"`

	Title       string `xml:"title"`
	Description string `xml:"description"`
	Link        string `xml:"link"`
	Language    string `xml:"language"`
	WebMaster   string `xml:"webMaster"`
	Category    string `xml:"category"`
	Image       *Image `xml:"image"`

	// Response carries the paging information for the result set.
	Response Response `xml:"http://www.newznab.com/DTD/2010/feeds/attributes/ response"`

	Items []Item `xml:"item"`
}

// AtomLink is the channel's atom:link element, typically a self reference to
// the feed URL.
type AtomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

// Image is the RSS channel image.
type Image struct {
	URL         string `xml:"url"`
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	Width       int    `xml:"width"`
	Height      int    `xml:"height"`
}

// Response is the newznab:response element describing which subset of the
// total result set the feed contains.
type Response struct {
	// Offset is the zero-based index of the first item in this feed.
	Offset int `xml:"offset,attr"`
	// Total is the total number of matches for the query.
	Total int `xml:"total,attr"`
}

// Item is a single release in the result set.
type Item struct {
	// Title is the release name.
	Title string `xml:"title"`
	// GUID identifies the item; its value is the id used by the details,
	// getnfo and get functions (or a URL containing it).
	GUID GUID `xml:"guid"`
	// Link is the NZB download URL.
	Link string `xml:"link"`
	// Comments is the URL of the item's comments page.
	Comments string `xml:"comments"`
	// PubDate is the date the item was added to the indexer, not the date
	// it was posted to Usenet (see Item.UsenetDate).
	PubDate Time `xml:"pubDate"`
	// Categories holds the human-readable category names, such as
	// "TV > XviD". Numeric category IDs are available from CategoryIDs.
	Categories  []string  `xml:"category"`
	Description string    `xml:"description"`
	Enclosure   Enclosure `xml:"enclosure"`
	// Attrs holds the newznab:attr elements in document order. A name may
	// appear more than once (category usually does).
	Attrs []Attr `xml:"http://www.newznab.com/DTD/2010/feeds/attributes/ attr"`
}

// GUID is an item's unique identifier.
type GUID struct {
	Value       string `xml:",chardata"`
	IsPermaLink bool   `xml:"isPermaLink,attr"`
}

// Enclosure describes the NZB file attached to an item.
type Enclosure struct {
	URL string `xml:"url,attr"`
	// Length is the size in bytes.
	Length int64 `xml:"length,attr"`
	// Type is the MIME type, normally "application/x-nzb".
	Type string `xml:"type,attr"`
}

// Attr is a newznab:attr name/value pair.
type Attr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

// Decode reads a Newznab search response from r.
//
// If the document is a Newznab error response (an <error> root element),
// Decode returns a nil *RSS and an error of type *Error. Any other root
// element than <rss> or <error> is reported as an error.
func Decode(r io.Reader) (*RSS, error) {
	return decodeDocument[RSS](r, "rss")
}

// decodeDocument reads an XML document from r whose root element is named
// root, decoding it into a new T. A Newznab error response (an <error> root
// element) is returned as an error of type *Error, and any other root element
// as an error.
func decodeDocument[T any](r io.Reader, root string) (*T, error) {
	d := xml.NewDecoder(r)
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charsetReader
	for {
		tok, err := d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errors.New("newznab: empty document")
			}
			return nil, fmt.Errorf("newznab: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case root:
			v := new(T)
			if err := d.DecodeElement(v, &start); err != nil {
				return nil, fmt.Errorf("newznab: decoding %s: %w", root, err)
			}
			return v, nil
		case "error":
			apiErr := new(Error)
			if err := d.DecodeElement(apiErr, &start); err != nil {
				return nil, fmt.Errorf("newznab: decoding error response: %w", err)
			}
			return nil, apiErr
		default:
			return nil, fmt.Errorf("newznab: unexpected root element %q", start.Name.Local)
		}
	}
}

// cp1252 maps bytes 0x80-0x9F of windows-1252 to Unicode. Zero entries are
// undefined in windows-1252 and are passed through as the C1 control of the
// same value, as ISO-8859-1 would.
var cp1252 = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// charsetReader is the xml.Decoder CharsetReader. It handles the single-byte
// encodings seen in indexer feeds: ISO-8859-1 (and its aliases) and
// windows-1252. Per the HTML standard, ISO-8859-1 labels are decoded as
// windows-1252, which is a superset in practice. UTF-8 and US-ASCII need no
// conversion.
func charsetReader(label string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	case "iso-8859-1", "iso8859-1", "iso_8859-1", "latin1", "latin-1", "l1",
		"windows-1252", "cp1252", "x-cp1252":
		return &cp1252Reader{r: bufio.NewReader(input)}, nil
	}
	return nil, fmt.Errorf("unsupported charset %q", label)
}

// cp1252Reader converts a windows-1252 byte stream to UTF-8.
type cp1252Reader struct {
	r   *bufio.Reader
	buf []byte // converted bytes not yet returned
}

func (c *cp1252Reader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(c.buf) == 0 {
			// Block only when nothing has been produced yet.
			if n > 0 && c.r.Buffered() == 0 {
				break
			}
			b, err := c.r.ReadByte()
			if err != nil {
				if n > 0 {
					return n, nil
				}
				return 0, err
			}
			if b < 0x80 {
				p[n] = b
				n++
				continue
			}
			r := rune(b)
			if b <= 0x9F && cp1252[b-0x80] != 0 {
				r = cp1252[b-0x80]
			}
			c.buf = utf8.AppendRune(c.buf[:0], r)
		}
		m := copy(p[n:], c.buf)
		c.buf = c.buf[m:]
		n += m
	}
	return n, nil
}
