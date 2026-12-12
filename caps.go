package newznab

import (
	"context"
	"encoding/xml"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Caps is the root element of a capabilities response (t=caps). It describes
// the indexer: its limits and retention, which search functions it offers
// and the parameters each accepts, and the categories, groups, genres and
// tags it knows.
//
// Every element is optional; an element the indexer leaves out decodes to
// its zero value.
type Caps struct {
	XMLName      xml.Name     `xml:"caps"`
	Server       Server       `xml:"server"`
	Limits       Limits       `xml:"limits"`
	Retention    Retention    `xml:"retention"`
	Registration Registration `xml:"registration"`
	Searching    Searching    `xml:"searching"`

	// Categories holds the top-level categories, each with its
	// subcategories. IDs are the standard Newznab category IDs (such as
	// 5000 for TV and 5040 for TV > HD) or site-specific ones (100000 and
	// up). Pass them to WithCategories.
	Categories []Category `xml:"categories>category"`

	// Groups holds the Usenet groups the indexer covers, for WithGroups.
	Groups []Group `xml:"groups>group"`

	// Genres holds the indexer's genres, for WithGenreIDs.
	Genres []Genre `xml:"genres>genre"`

	// Tags holds the tags the indexer applies to releases. The Newznab
	// specification does not define them, but several indexers send them.
	Tags []Tag `xml:"tags>tag"`
}

// Server describes the indexer.
type Server struct {
	// Version is the version of the Newznab API the indexer implements.
	Version   string `xml:"version,attr"`
	Title     string `xml:"title,attr"`
	Strapline string `xml:"strapline,attr"`
	Email     string `xml:"email,attr"`
	// URL is the indexer's home page.
	URL string `xml:"url,attr"`
	// Image is the URL of the indexer's banner image.
	Image string `xml:"image,attr"`
}

// Limits gives the number of items a search returns. A value the indexer
// leaves out, or sends as something other than a whole number, is 0.
type Limits struct {
	// Max is the most items a search returns, whatever WithLimit asks for.
	Max int
	// Default is the number of items a search returns without WithLimit.
	Default int
}

// UnmarshalXML implements xml.Unmarshaler, reading the max and default
// attributes leniently (see lenientInt).
func (l *Limits) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		Max     lenientInt `xml:"max,attr"`
		Default lenientInt `xml:"default,attr"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*l = Limits{Max: int(raw.Max), Default: int(raw.Default)}
	return nil
}

// Retention gives how long the indexer keeps releases.
type Retention struct {
	// Days is the age, in days, of the oldest releases the indexer keeps.
	// It is 0 if the indexer leaves it out or sends something other than a
	// whole number.
	Days int
}

// UnmarshalXML implements xml.Unmarshaler, reading the days attribute
// leniently (see lenientInt).
func (r *Retention) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		Days lenientInt `xml:"days,attr"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*r = Retention{Days: int(raw.Days)}
	return nil
}

// Registration tells whether users can register with the indexer.
type Registration struct {
	// Available reports whether the indexer supports registration.
	Available bool
	// Open reports whether registration is open to new users.
	Open bool
}

// UnmarshalXML implements xml.Unmarshaler, reading the available and open
// attributes as yes/no flags.
func (r *Registration) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		Available string `xml:"available,attr"`
		Open      string `xml:"open,attr"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*r = Registration{Available: parseFlag(raw.Available), Open: parseFlag(raw.Open)}
	return nil
}

// Searching tells which search functions the indexer offers and which
// parameters each accepts. A function the indexer does not list is
// reported as not available.
type Searching struct {
	// Search is the search function (Client.Search).
	Search SearchCapability `xml:"search"`
	// TVSearch is the TV search function (Client.TVSearch).
	TVSearch SearchCapability `xml:"tv-search"`
	// MovieSearch is the movie search function (Client.MovieSearch).
	MovieSearch SearchCapability `xml:"movie-search"`
	// AudioSearch is the name the nZEDb specification gives the music
	// search function (Client.MusicSearch). Use Music, which checks both
	// names.
	AudioSearch SearchCapability `xml:"audio-search"`
	// MusicSearch is the music search function (Client.MusicSearch). Use
	// Music, which also checks AudioSearch.
	MusicSearch SearchCapability `xml:"music-search"`
	// BookSearch is the book search function (Client.BookSearch).
	BookSearch SearchCapability `xml:"book-search"`
}

// Music returns the capability of the music search function, which
// indexers list as music-search or, following the nZEDb specification,
// audio-search: MusicSearch if it is available, else AudioSearch if it is,
// else MusicSearch.
func (s Searching) Music() SearchCapability {
	if !s.MusicSearch.Available && s.AudioSearch.Available {
		return s.AudioSearch
	}
	return s.MusicSearch
}

// SearchCapability tells whether a search function is available and which
// parameters it accepts.
type SearchCapability struct {
	// Available reports whether the indexer offers the function.
	Available bool

	// SupportedParams holds the names of the query parameters the function
	// accepts, such as "q", "tvdbid" and "season", in the indexer's order.
	// They are the names sent in the request, not the option names: for
	// example WithTVDBID sends tvdbid and WithEpisode sends ep. It is nil
	// if the indexer lists none.
	SupportedParams []string
}

// UnmarshalXML implements xml.Unmarshaler, reading the available attribute
// as a yes/no flag and supportedParams as a comma-separated list.
func (s *SearchCapability) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		Available       string `xml:"available,attr"`
		SupportedParams string `xml:"supportedParams,attr"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*s = SearchCapability{
		Available:       parseFlag(raw.Available),
		SupportedParams: splitList(raw.SupportedParams),
	}
	return nil
}

// Supports reports whether the function is available and lists param, a
// query parameter name such as "imdbid", among its supported parameters.
// The comparison ignores case.
func (s SearchCapability) Supports(param string) bool {
	if !s.Available {
		return false
	}
	return slices.ContainsFunc(s.SupportedParams, func(p string) bool {
		return strings.EqualFold(p, param)
	})
}

// Category is a category or, in a top-level category's Subcategories, a
// subcategory.
type Category struct {
	// ID is the category ID, as passed to WithCategories. It is 0 if the
	// indexer leaves it out or sends something other than a whole number.
	ID          int
	Name        string
	Description string
	// Subcategories holds the subcategories of a top-level category.
	Subcategories []Category
}

// UnmarshalXML implements xml.Unmarshaler, reading the id attribute
// leniently (see lenientInt).
func (c *Category) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		ID            lenientInt `xml:"id,attr"`
		Name          string     `xml:"name,attr"`
		Description   string     `xml:"description,attr"`
		Subcategories []Category `xml:"subcat"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*c = Category{
		ID:            int(raw.ID),
		Name:          raw.Name,
		Description:   raw.Description,
		Subcategories: raw.Subcategories,
	}
	return nil
}

// Category returns the category or subcategory with the given ID, and false
// if the indexer lists none.
func (c *Caps) Category(id int) (Category, bool) {
	for _, cat := range c.Categories {
		if cat.ID == id {
			return cat, true
		}
		for _, sub := range cat.Subcategories {
			if sub.ID == id {
				return sub, true
			}
		}
	}
	return Category{}, false
}

// Group is a Usenet group the indexer covers.
type Group struct {
	// Name is the group's name, such as alt.binaries.teevee.
	Name        string `xml:"name,attr"`
	Description string `xml:"description,attr"`
	// LastUpdate is when the indexer last updated the group. It is the
	// zero time if the indexer does not say, or sends a date in a format
	// that is not RFC 822.
	LastUpdate Time `xml:"lastupdate,attr"`
}

// Genre is a genre of releases in one category. An ID the indexer leaves
// out, or sends as something other than a whole number, is 0.
type Genre struct {
	// ID is the genre's ID, as passed to WithGenreIDs.
	ID int
	// CategoryID is the ID of the category the genre belongs to.
	CategoryID int
	Name       string
}

// UnmarshalXML implements xml.Unmarshaler, reading the id and categoryid
// attributes leniently (see lenientInt).
func (g *Genre) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		ID         lenientInt `xml:"id,attr"`
		CategoryID lenientInt `xml:"categoryid,attr"`
		Name       string     `xml:"name,attr"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*g = Genre{ID: int(raw.ID), CategoryID: int(raw.CategoryID), Name: raw.Name}
	return nil
}

// Tag is a tag the indexer applies to releases.
type Tag struct {
	Name        string `xml:"name,attr"`
	Description string `xml:"description,attr"`
}

// lenientInt is an int attribute that decodes leniently: surrounding white
// space is ignored, and an empty value or one that is not a whole number in
// the range of int (such as "unlimited" or "50.0") gives 0, so that one bad
// value does not cause the whole document to be rejected.
type lenientInt int

// UnmarshalXMLAttr implements xml.UnmarshalerAttr.
func (n *lenientInt) UnmarshalXMLAttr(attr xml.Attr) error {
	v, err := strconv.Atoi(strings.TrimSpace(attr.Value))
	if err != nil {
		v = 0
	}
	*n = lenientInt(v)
	return nil
}

// parseFlag reports whether s is a true flag value: "yes", as the
// specification uses, or "true" or "1", as some indexers send. Case and
// surrounding white space are ignored; any other value is false.
func parseFlag(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "true", "1":
		return true
	}
	return false
}

// splitList splits a comma-separated list, trimming white space from each
// entry and dropping empty ones. It returns nil if no entry is left.
func splitList(s string) []string {
	var list []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			list = append(list, part)
		}
	}
	return list
}

// DecodeCaps reads a Newznab capabilities response from r.
//
// If the document is a Newznab error response (an <error> root element),
// DecodeCaps returns a nil *Caps and an error of type *Error. Any other root
// element than <caps> or <error> is reported as an error.
func DecodeCaps(r io.Reader) (*Caps, error) {
	return decodeDocument[Caps](r, "caps")
}

// Caps runs the Newznab capabilities function (t=caps), which describes the
// indexer, and returns the decoded capabilities.
//
// Clients use it to learn which search functions the indexer offers and
// which parameters each accepts, its limits, and the IDs of its
// categories, groups and genres:
//
//	caps, err := client.Caps(ctx)
//	if err != nil {
//		return err
//	}
//	if caps.Searching.TVSearch.Supports("tvdbid") {
//		feed, err = client.TVSearch(ctx, newznab.WithTVDBID(73739))
//	}
//
// The specification does not require an API key for this function, but
// Caps sends the client's key like every other function, as some indexers
// and proxies require it.
//
// Errors are reported as by Search: a Newznab error from the indexer is an
// *Error, whatever the HTTP status it comes with; any other non-2xx
// response is ErrUnexpectedStatus. Error messages never include the API key
// or the endpoint's password.
func (c *Client) Caps(ctx context.Context) (*Caps, error) {
	resp, err := c.send(ctx, c.capsURL())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	caps, err := DecodeCaps(resp.Body)
	return caps, c.scrubAPIError(err)
}

// capsURL returns the request URL for the capabilities function.
func (c *Client) capsURL() *url.URL {
	return c.requestURL(c.newQuery("caps"))
}
