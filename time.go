package newznab

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"
)

// dateLayouts are the RFC 822/1123 variants seen in Newznab feeds, tried in
// order. Named zones are rewritten to numeric offsets before parsing (see
// zoneOffsets), so every layout ends in a numeric offset. The "2" day verb
// accepts one or two digits.
var dateLayouts = []string{
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04 -0700", // no seconds
	"2 Jan 2006 15:04:05 -0700",   // no weekday
	"2 Jan 2006 15:04 -0700",
	"Mon, 2 Jan 06 15:04:05 -0700", // two-digit year
	"Mon, 2 Jan 06 15:04 -0700",
	"2 Jan 06 15:04:05 -0700",
	"2 Jan 06 15:04 -0700",
}

// zoneOffsets maps the zone names allowed by RFC 822, plus a few common in
// practice, to numeric offsets. time.Parse cannot be trusted with names: it
// resolves them against the local zone and treats unknown ones as UTC+0.
var zoneOffsets = map[string]string{
	"UT": "+0000", "UTC": "+0000", "GMT": "+0000", "Z": "+0000",
	"EST": "-0500", "EDT": "-0400",
	"CST": "-0600", "CDT": "-0500",
	"MST": "-0700", "MDT": "-0600",
	"PST": "-0800", "PDT": "-0700",
	"BST": "+0100", "CET": "+0100", "CEST": "+0200",
}

// parseDate parses an RFC 822 style date as used by RSS and by date-valued
// newznab attributes. Surrounding whitespace is ignored. A zone name not in
// zoneOffsets is an error rather than a guess.
func parseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	norm := s
	if i := strings.LastIndexByte(s, ' '); i >= 0 {
		if off, ok := zoneOffsets[strings.ToUpper(s[i+1:])]; ok {
			norm = s[:i+1] + off
		}
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, norm); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("newznab: unrecognized date %q", s)
}

// Time is a time.Time that decodes from the RFC 822 date formats used in RSS,
// in an element or an attribute. An empty value, or one that cannot be
// parsed, decodes to the zero time so that one malformed date does not cause
// the whole document to be rejected.
type Time struct {
	time.Time
}

// UnmarshalXML implements xml.Unmarshaler.
func (t *Time) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var s string
	if err := d.DecodeElement(&s, &start); err != nil {
		return err
	}
	t.Time, _ = parseDate(s) // zero time on error
	return nil
}

// UnmarshalXMLAttr implements xml.UnmarshalerAttr, for dates carried in
// attributes, such as a group's lastupdate in the capabilities. As with
// elements, an empty value or one that cannot be parsed gives the zero time.
func (t *Time) UnmarshalXMLAttr(attr xml.Attr) error {
	t.Time, _ = parseDate(attr.Value) // zero time on error
	return nil
}
